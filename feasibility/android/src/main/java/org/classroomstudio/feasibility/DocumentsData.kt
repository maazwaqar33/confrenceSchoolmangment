package org.classroomstudio.feasibility

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Room
import androidx.room.RoomDatabase
import java.io.File
import java.io.IOException
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.BufferedSink
import org.json.JSONArray
import org.json.JSONObject

private const val MAX_PDF_BYTES = 20L * 1024 * 1024
private const val MAX_CACHE_BYTES = 40L * 1024 * 1024
private const val MAX_CACHE_ITEMS = 32
private val digestPattern = Regex("[0-9a-f]{64}")

@Entity(tableName = "downloaded_documents")
data class CachedPdf(
    @PrimaryKey val id: String,
    val name: String,
    val version: Int,
    val size: Long,
    val digest: String,
    val profile: String,
)

@Dao
interface CachedPdfDao {
    @Query("SELECT * FROM downloaded_documents ORDER BY name, version DESC")
    suspend fun all(): List<CachedPdf>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun put(document: CachedPdf)

    @Query("DELETE FROM downloaded_documents")
    suspend fun clear()
}

@Database(entities = [CachedPdf::class], version = 1, exportSchema = false)
abstract class PdfCacheDatabase : RoomDatabase() {
    abstract fun documents(): CachedPdfDao
}

class PdfCache(context: Context) {
    private val database = Room.databaseBuilder(context.applicationContext, PdfCacheDatabase::class.java,
        "classroom-pdf-cache.db").build()
    private val root = File(context.filesDir, "pdf-cache")
    private val writes = Mutex()

    fun close() = database.close()

    private fun file(document: CachedPdf): File {
        require(digestPattern.matches(document.digest) && document.id.toLongOrNull()?.let { it > 0 } == true)
        return File(root, "${document.id}-${document.digest}.pdf")
    }

    suspend fun saved(): List<CachedPdf> = withContext(Dispatchers.IO) {
        writes.withLock { database.documents().all().filter { file(it).length() == it.size } }
    }

    suspend fun assertProfile(profile: String) {
        if (saved().any { it.profile != profile }) {
            throw IOException("Clear downloads before switching accounts or classroom servers.")
        }
    }

    suspend fun clearDownloads() = withContext(Dispatchers.IO) {
        writes.withLock {
            database.documents().clear()
            root.listFiles()?.filter { it.isFile }?.forEach { it.delete() }
        }
    }

    suspend fun download(client: DocumentsClient, document: CachedPdf): File = withContext(Dispatchers.IO) {
        writes.withLock {
            val entries = database.documents().all()
            if (entries.any { it.profile != document.profile }) {
                throw IOException("Clear downloads before switching accounts or classroom servers.")
            }
            val destination = file(document)
            val existing = entries.firstOrNull { it.id == document.id }
            if (existing == document && destination.length() == document.size) return@withLock destination
            val retained = entries.filter { it.id != document.id }
            if (retained.size >= MAX_CACHE_ITEMS || retained.sumOf { it.size } + document.size > MAX_CACHE_BYTES) {
                throw IOException("Download limit reached. Clear downloads to free space.")
            }
            if (!root.isDirectory && !root.mkdirs()) throw IOException("Could not open private document storage.")
            // Remove abandoned files left by a previous interrupted download.
            val committed = entries.map { file(it).name }.toSet()
            root.listFiles()?.filter { it.isFile && it.name !in committed }?.forEach { it.delete() }
            val staged = File.createTempFile("download-", ".tmp", root)
            try {
                client.copyPdf(document, staged)
                Files.move(staged.toPath(), destination.toPath(), StandardCopyOption.ATOMIC_MOVE,
                    StandardCopyOption.REPLACE_EXISTING)
                database.documents().put(document)
                if (existing != null && existing.digest != document.digest) file(existing).delete()
                destination
            } finally {
                staged.delete()
            }
        }
    }

    fun open(document: CachedPdf): File {
        val saved = file(document)
        if (!saved.isFile || saved.length() != document.size) throw IOException("Download this PDF again.")
        return saved
    }
}

data class LessonPage(val id: String, val page: Int, val revision: Long)

class DocumentsClient(address: String, private val token: String, val classroomId: String) {
    private val base = requireNotNull(address.trim().toHttpUrlOrNull()?.takeIf {
        it.isHttps && it.encodedPath == "/" && it.query == null && it.fragment == null &&
            it.username.isEmpty() && it.password.isEmpty()
    }) { "Enter the trusted HTTPS server address." }
    private val http = OkHttpClient.Builder()
        .followRedirects(false)
        .followSslRedirects(false)
        .callTimeout(15, TimeUnit.SECONDS)
        .build()

    private fun url(vararg route: String): HttpUrl = base.newBuilder()
        .addPathSegments("api/v1").apply { route.forEach(::addPathSegment) }.build()

    private fun request(url: HttpUrl) = Request.Builder().url(url).header("Authorization", "Bearer ${token.trim()}")

    private fun successful(response: Response): Response {
        if (response.isSuccessful) return response
        throw IOException(when (response.code) {
            401 -> "Sign in again with a current token."
            403, 404 -> "This classroom or session is unavailable."
            else -> "The classroom server could not complete the request."
        })
    }

    private suspend fun json(url: HttpUrl): JSONObject = withContext(Dispatchers.IO) {
        http.newCall(request(url).build()).execute().use { JSONObject(successful(it).body?.string().orEmpty()) }
    }

    suspend fun profile(): Pair<String, Boolean> {
        val account = json(url("auth", "me"))
        val role = account.getString("role")
        if (role != "teacher" && role != "student") throw IOException("A teacher or student account is required.")
        return Pair("${base}#${account.getString("id")}", role == "teacher")
    }

    suspend fun catalog(profile: String): List<CachedPdf> = withContext(Dispatchers.IO) {
        val result = mutableListOf<CachedPdf>()
        val catalog = url("classrooms", classroomId, "documents")
        repeat(4) {
            val next = catalog.newBuilder().apply {
                if (result.isNotEmpty()) addQueryParameter("after", result.last().id)
            }.build()
            val page = http.newCall(request(next).build()).execute().use {
                JSONArray(successful(it).body?.string().orEmpty())
            }
            for (index in 0 until page.length()) {
                val item = page.getJSONObject(index)
                val id = item.getString("id")
                val digest = item.getString("sha256")
                val size = item.getLong("size")
                if (id.toLongOrNull()?.let { it > 0 } != true || !digestPattern.matches(digest) ||
                    size !in 1..MAX_PDF_BYTES) throw IOException("Invalid document metadata.")
                result += CachedPdf(id, item.getString("name"), item.getInt("version"), size, digest, profile)
            }
            if (page.length() < 50) return@withContext result
        }
        result
    }

    fun copyPdf(document: CachedPdf, destination: File) {
        val target = url("classrooms", classroomId, "documents", document.id, "content")
        val digest = MessageDigest.getInstance("SHA-256")
        http.newCall(request(target).build()).execute().use { response ->
            val body = successful(response).body ?: throw IOException("The download had no data.")
            if (body.contentType()?.toString() != "application/pdf") throw IOException("Expected a PDF download.")
            body.byteStream().use { input ->
                destination.outputStream().use { output ->
                    var written = 0L
                    val bytes = ByteArray(32 * 1024)
                    while (true) {
                        val count = input.read(bytes)
                        if (count < 0) break
                        written += count
                        if (written > document.size) throw IOException("Download exceeded its expected size.")
                        digest.update(bytes, 0, count)
                        output.write(bytes, 0, count)
                    }
                    if (written != document.size || digest.digest().joinToString("") { "%02x".format(it) } != document.digest) {
                        throw IOException("Download integrity check failed.")
                    }
                }
            }
        }
    }

    suspend fun activeSession(): String = json(url("classrooms", classroomId, "sessions", "active")).getString("id")

    suspend fun uploadPdf(context: Context, uri: Uri, requestKey: String = UUID.randomUUID().toString()) =
        withContext(Dispatchers.IO) {
            val resolver = context.contentResolver
            val name = resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
                if (cursor.moveToFirst()) cursor.getString(0) else null
            } ?: throw IOException("The selected PDF has no file name.")
            val target = url("classrooms", classroomId, "documents").newBuilder().addQueryParameter("name", name).build()
            val content = object : RequestBody() {
                override fun contentType() = "application/pdf".toMediaType()

                override fun writeTo(sink: BufferedSink) {
                    val input = resolver.openInputStream(uri) ?: throw IOException("Could not open the selected PDF.")
                    input.use {
                        var size = 0L
                        val bytes = ByteArray(32 * 1024)
                        while (true) {
                            val count = it.read(bytes)
                            if (count < 0) break
                            size += count
                            if (size > MAX_PDF_BYTES) throw IOException("Choose a PDF up to 20 MiB.")
                            sink.write(bytes, 0, count)
                        }
                    }
                }
            }
            http.newCall(request(target).header("Idempotency-Key", requestKey).post(content).build())
                .execute().use { successful(it) }
            Unit
        }

    suspend fun sendPage(session: String, document: CachedPdf, page: Int) = withContext(Dispatchers.IO) {
        val target = url("classrooms", classroomId, "sessions", session, "document-page")
        val body = JSONObject().put("document_id", document.id).put("page", page).toString()
        http.newCall(request(target).put(body.toRequestBody("application/json".toMediaType())).build())
            .execute().use { successful(it) }
        Unit
    }

    fun pages(session: String): Flow<LessonPage> = callbackFlow {
        val target = url("classrooms", classroomId, "sessions", session, "document-events")
        val socket = http.newWebSocket(request(target).build(), object : WebSocketListener() {
            override fun onMessage(webSocket: WebSocket, text: String) {
                try {
                    val event = JSONObject(text)
                    trySend(LessonPage(event.optString("document_id"), event.optInt("page"), event.getLong("revision")))
                } catch (_: Exception) {
                    close(IOException("The session sent an invalid page update."))
                }
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                close(if (code == 1008) LessonEnded() else IOException("The lesson connection ended."))
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                webSocket.close(code, null)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                close(if (response?.code in listOf(401, 403, 404)) LessonEnded() else IOException("The lesson connection was lost.", t))
            }
        })
        awaitClose { socket.cancel() }
    }
}

class LessonEnded : IOException("This lesson ended or your classroom access changed.")
