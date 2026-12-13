package org.classroomstudio.feasibility

import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONArray
import org.json.JSONObject

internal const val boardWidth = 1600
internal const val boardHeight = 1000
internal data class BoardPoint(val x: Int, val y: Int)
internal enum class BoardInk { Navy, Blue, Teal, Red }
internal data class BoardStroke(val id: String, val ink: BoardInk, val points: List<BoardPoint>)
internal data class BoardUpdate(val revision: Int, val id: String, val stroke: BoardStroke?)
internal data class BoardBatch(val after: Int, val reset: Boolean, val ready: Boolean, val events: List<BoardUpdate>)
internal class BoardAccessEnded : IOException()
internal class BoardFull : IOException()

internal class WhiteboardClient(address: String, private val token: String, private val classroom: String) {
    private val base = requireNotNull(address.trim().toHttpUrlOrNull()?.takeIf {
        it.isHttps && it.encodedPath == "/" && it.query == null && it.fragment == null &&
            it.username.isEmpty() && it.password.isEmpty()
    }) { "Enter a trusted HTTPS server address." }

    private fun url(vararg segments: String): HttpUrl = base.newBuilder()
        .addPathSegments("api/v1/classrooms").addPathSegment(classroom).addPathSegment("sessions")
        .apply { segments.forEach(::addPathSegment) }.build()

    private fun authorized(target: HttpUrl): Request.Builder = Request.Builder().url(target)
        .header("Authorization", "Bearer $token")

    private suspend fun <T> execute(request: Request, parse: (Response) -> T): T = suspendCancellableCoroutine { result ->
        val call = http.newCall(request)
        result.invokeOnCancellation { call.cancel() }
        call.enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) = result.resumeWithException(e)

            override fun onResponse(call: Call, response: Response) {
                result.resumeWith(runCatching {
                    response.use {
                        when (it.code) {
                            401, 403, 404 -> throw BoardAccessEnded()
                            409 -> throw BoardFull()
                            in 200..299 -> parse(it)
                            else -> throw IOException("The server could not complete the whiteboard request.")
                        }
                    }
                })
            }
        })
    }

    suspend fun activeSession(): String = execute(authorized(url("active")).build()) {
        JSONObject(it.body?.string().orEmpty()).getString("id").also { id -> require(validBoardID(id)) }
    }

    suspend fun send(session: String, stroke: BoardStroke) {
        val points = JSONArray(stroke.points.map { JSONObject().put("x", it.x).put("y", it.y) })
        val payload = JSONObject().put("id", stroke.id).put("kind", "stroke")
            .put("color", stroke.ink.name.lowercase()).put("points", points)
        execute(authorized(url(session, "whiteboard", "operations"))
            .post(payload.toString().toRequestBody("application/json".toMediaType())).build()) { }
    }

    fun events(session: String, cursor: Int) = callbackFlow {
        val target = url(session, "whiteboard", "events")
        val socket = http.newWebSocket(Request.Builder().url(target).build(), object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                if (!webSocket.send(JSONObject().put("token", token).put("after", cursor).toString())) {
                    close(IOException("The whiteboard connection was lost."))
                }
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                try {
                    if (trySend(parseBatch(JSONObject(text))).isFailure) {
                        close(IOException("The whiteboard is catching up."))
                    }
                } catch (_: Exception) {
                    close(IOException("The server sent an invalid whiteboard update."))
                }
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                webSocket.close(code, null)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                close(if (code == 1008) BoardAccessEnded() else IOException("The whiteboard connection ended."))
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                close(IOException("The whiteboard connection was lost.", t))
            }
        })
        awaitClose { socket.cancel() }
    }

    private companion object {
        val http = OkHttpClient.Builder()
            .followRedirects(false).followSslRedirects(false)
            .callTimeout(8, TimeUnit.SECONDS).pingInterval(15, TimeUnit.SECONDS).build()

        fun parseBatch(json: JSONObject): BoardBatch {
            val after = json.getInt("after")
            val events = json.getJSONArray("events")
            require(after in 0..4096 && events.length() <= 64 && after + events.length() <= 4096)
            val updates = List(events.length()) { index ->
                val event = events.getJSONObject(index)
                val revision = event.getInt("revision")
                val id = event.getString("id")
                require(revision == after + index + 1)
                val stroke = when (event.getString("kind")) {
                    "clear" -> null
                    "stroke" -> {
                        val ink = BoardInk.entries.first { it.name.equals(event.getString("color"), ignoreCase = true) }
                        val points = event.getJSONArray("points")
                        require(points.length() in 1..96)
                        BoardStroke(id, ink, List(points.length()) { pointIndex ->
                            val point = points.getJSONObject(pointIndex)
                            val x = point.getInt("x")
                            val y = point.getInt("y")
                            require(x in 0..boardWidth && y in 0..boardHeight)
                            BoardPoint(x, y)
                        })
                    }
                    else -> error("Invalid board operation")
                }
                BoardUpdate(revision, id, stroke)
            }
            return BoardBatch(after, json.optBoolean("reset"), json.getBoolean("ready"), updates)
        }
    }
}

internal fun validBoardID(id: String): Boolean = id.toLongOrNull()?.let { it > 0 } == true
