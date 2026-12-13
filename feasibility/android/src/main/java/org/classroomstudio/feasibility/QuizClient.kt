package org.classroomstudio.feasibility

import java.io.IOException
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import okhttp3.Call
import okhttp3.Callback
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

internal data class QuizQuestion(val prompt: String, val options: List<String>)
internal data class QuizReceipt(val score: Int?)
internal data class StudentQuiz(val id: String, val title: String, val questions: List<QuizQuestion>,
    val durationMs: Long, val receipt: QuizReceipt?)
internal data class QuizUpdate(val quiz: StudentQuiz?)
internal class QuizAccessEnded : IOException()
internal class QuizConflict(val code: String) : IOException()

internal class QuizClient(address: String, private val token: String, private val classroom: String) {
    private val base = requireNotNull(address.trim().toHttpUrlOrNull()?.takeIf {
        it.isHttps && it.encodedPath == "/" && it.query == null && it.fragment == null &&
            it.username.isEmpty() && it.password.isEmpty()
    }) { "Enter a trusted HTTPS server address." }

    private fun authorized(vararg segments: String): Request.Builder = Request.Builder().url(base.newBuilder()
        .addPathSegments("api/v1/classrooms").addPathSegment(classroom).addPathSegment("sessions")
        .apply { segments.forEach(::addPathSegment) }.build()).header("Authorization", "Bearer $token")

    private suspend fun request(request: Request): JSONObject = suspendCancellableCoroutine { result ->
        val call = http.newCall(request)
        result.invokeOnCancellation { call.cancel() }
        call.enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) = result.resumeWithException(e)

            override fun onResponse(call: Call, response: Response) {
                result.resumeWith(runCatching {
                    response.use {
                        when (it.code) {
                            401, 403, 404 -> throw QuizAccessEnded()
                            409 -> throw QuizConflict(JSONObject(it.body?.string().orEmpty()).getJSONObject("error").getString("code"))
                            in 200..299 -> JSONObject(it.body?.string().orEmpty())
                            else -> throw IOException("The classroom server could not complete the quiz request.")
                        }
                    }
                })
            }
        })
    }

    suspend fun activeSession(): String = request(authorized("active").build()).getString("id").also {
        require(it.toLongOrNull()?.let { id -> id > 0 } == true)
    }

    suspend fun submit(session: String, quizId: String, answers: List<Int>): QuizReceipt {
        val payload = JSONObject().put("answers", JSONArray(answers)).toString()
        return parseReceipt(request(authorized(session, "quiz", quizId, "submission")
            .put(payload.toRequestBody("application/json".toMediaType())).build()))
    }

    fun updates(session: String) = callbackFlow {
        val socket = http.newWebSocket(authorized(session, "quiz", "events").build(), object : WebSocketListener() {
            override fun onMessage(webSocket: WebSocket, text: String) {
                try {
                    if (trySend(parseUpdate(JSONObject(text))).isFailure) close(IOException("Quiz updates fell behind."))
                } catch (_: Exception) {
                    close(IOException("The server sent an invalid quiz update."))
                }
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                webSocket.close(code, null)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                close(if (code == 1008) QuizAccessEnded() else IOException("The quiz connection ended."))
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                close(if (response?.code in listOf(401, 403, 404)) QuizAccessEnded()
                else IOException("The quiz connection was lost.", t))
            }
        })
        awaitClose { socket.cancel() }
    }

    private companion object {
        val http = OkHttpClient.Builder().followRedirects(false).followSslRedirects(false)
            .callTimeout(8, TimeUnit.SECONDS).pingInterval(15, TimeUnit.SECONDS).build()

        fun parseReceipt(value: JSONObject) = QuizReceipt(if (value.has("score")) value.getInt("score") else null)

        fun parseUpdate(snapshot: JSONObject): QuizUpdate {
            val quiz = snapshot.optJSONObject("quiz") ?: return QuizUpdate(null)
            val serverTime = Instant.parse(snapshot.getString("server_time")).toEpochMilli()
            val deadline = Instant.parse(quiz.getString("closes_at")).toEpochMilli()
            val id = quiz.getString("id")
            require(id.toLongOrNull()?.let { it > 0 } == true)
            val questions = quiz.getJSONArray("questions")
            require(questions.length() in 1..10)
            val public = List(questions.length()) { index ->
                val question = questions.getJSONObject(index)
                val options = question.getJSONArray("options")
                require(options.length() in 2..4)
                QuizQuestion(question.getString("prompt"), List(options.length(), options::getString))
            }
            return QuizUpdate(StudentQuiz(id, quiz.getString("title"), public,
                (deadline - serverTime).coerceIn(0, 3_600_000), quiz.optJSONObject("receipt")?.let(::parseReceipt)))
        }
    }
}
