package org.classroomstudio.feasibility

import android.app.Activity
import android.media.projection.MediaProjectionManager
import android.os.Bundle
import android.os.SystemClock
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import io.livekit.android.ConnectOptions
import io.livekit.android.LiveKit
import io.livekit.android.events.RoomEvent
import io.livekit.android.events.collect
import io.livekit.android.room.Room
import io.livekit.android.room.track.screencapture.ScreenCaptureParams
import java.io.IOException
import java.net.URI
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject

class LiveViewActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.getInsetsController(window, window.decorView).isAppearanceLightStatusBars = true
        val projection = requireNotNull(getSystemService(MediaProjectionManager::class.java))
        setContent {
            MaterialTheme(colorScheme = lightColorScheme(primary = Color(0xFF2563EB), background = Color(0xFFF8FAFC))) {
                LiveViewScreen(projection)
            }
        }
    }

    @Composable
    private fun LiveViewScreen(projection: MediaProjectionManager) {
        val scope = rememberCoroutineScope()
        val client = remember {
            OkHttpClient.Builder().followRedirects(false).followSslRedirects(false)
                .callTimeout(4, TimeUnit.SECONDS).build()
        }
        var address by remember { mutableStateOf("https://127.0.0.1:18449") }
        var token by remember { mutableStateOf("") }
        var endpoint by remember { mutableStateOf<Request?>(null) }
        var waitUntil by remember { mutableStateOf(0L) }
        var offer by remember { mutableStateOf<String?>(null) }
        var consentPending by remember { mutableStateOf<String?>(null) }
        var publishing by remember { mutableStateOf<String?>(null) }
        var room by remember { mutableStateOf<Room?>(null) }
        var joinJob by remember { mutableStateOf<Job?>(null) }
        var message by remember { mutableStateOf("Live screen sharing is off.") }

        fun stop(label: String) {
            val request = endpoint
            val id = publishing ?: consentPending ?: offer
            endpoint = null
            offer = null
            consentPending = null
            publishing = null
            mutableSharing.value = false
            joinJob?.cancel()
            joinJob = null
            room?.disconnect()
            room?.release()
            room = null
            token = ""
            message = label
            if (request != null && id != null) {
                scope.launch {
                    try { send(client, request, "DELETE", id) } catch (_: IOException) { /* Lease expiry closes the room. */ }
                }
            }
        }

        DisposableEffect(Unit) {
            val lifecycle = this@LiveViewActivity.lifecycle
            val observer = LifecycleEventObserver { _, event ->
                if (event == Lifecycle.Event.ON_STOP && publishing == null && consentPending == null) {
                    stop("Live screen sharing is off.")
                }
            }
            lifecycle.addObserver(observer)
            onDispose {
                lifecycle.removeObserver(observer)
                mutableSharing.value = false
                room?.disconnect()
                room?.release()
                client.dispatcher.cancelAll()
                client.connectionPool.evictAll()
            }
        }

        LaunchedEffect(room) {
            val current = room
            current?.events?.collect { event ->
                if (room === current && (event is RoomEvent.Disconnected || event is RoomEvent.Reconnecting)) {
                    stop("Live connection ended. Accept a new request to resume.")
                }
            }
        }

        val consent = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val id = consentPending ?: return@rememberLauncherForActivityResult
            val request = endpoint ?: return@rememberLauncherForActivityResult
            val grant = result.data
            if (result.resultCode != Activity.RESULT_OK || grant == null) {
                stop("Live screen sharing was declined.")
                return@rememberLauncherForActivityResult
            }
            joinJob = scope.launch {
                try {
                    val (code, payload) = send(client, request, "POST", id)
                    if (code != 200) {
                        stop("This live view request is no longer available.")
                        return@launch
                    }
                    val credential = JSONObject(payload)
                    val origin = URI(credential.getString("server_url"))
                    require(origin.scheme == "wss" && origin.host != null && origin.userInfo == null &&
                        origin.query == null && origin.fragment == null && origin.path in listOf("", "/"))
                    publishing = id
                    consentPending = null
                    message = "Connecting live screen sharing…"
                    val connection = LiveKit.create(applicationContext)
                    room = connection
                    connection.connect(origin.toString(), credential.getString("token"), ConnectOptions(autoSubscribe = false))
                    if (publishing != id || room !== connection) return@launch
                    val sharing = connection.localParticipant.setScreenShareEnabled(true, ScreenCaptureParams(
                        grant, notificationId = LIVE_SCREEN_NOTIFICATION_ID, notification = liveCaptureNotification(),
                        onStop = { scope.launch { if (publishing == id) stop("Live screen sharing stopped.") } },
                    ))
                    if (publishing != id || room !== connection) return@launch
                    if (sharing) {
                        mutableSharing.value = true
                        message = "Sharing your live screen with the assigned teacher."
                    } else stop("Android did not start live screen sharing.")
                } catch (cancelled: CancellationException) {
                    throw cancelled
                } catch (_: Exception) {
                    stop("Could not start live screen sharing.")
                }
            }
        }

        LaunchedEffect(endpoint, publishing) {
            val request = endpoint ?: return@LaunchedEffect
            val id = publishing
            try {
                while (isActive) {
                    if (id == null) {
                        if (SystemClock.elapsedRealtime() >= waitUntil) {
                            stop("The wait for a live view request ended.")
                            break
                        }
                        val (code, payload) = send(client, request, "GET", null)
                        when (code) {
                            200 -> offer = JSONObject(payload).getString("id")
                            204, 404 -> offer = null
                            else -> {
                                stop("The device or local class could not be reached.")
                                break
                            }
                        }
                    } else if (send(client, request, "PUT", id).first != 204) {
                        stop("The assigned teacher or class ended live viewing.")
                        break
                    }
                    delay(4_000)
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                stop("Connection lost. Live screen sharing stopped.")
            }
        }

        Scaffold { insets ->
            Column(Modifier.padding(insets).widthIn(max = 560.dp).fillMaxWidth()
                .verticalScroll(rememberScrollState()).padding(20.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text("Teacher live view", style = MaterialTheme.typography.headlineMedium)
                Text(message, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                if (endpoint == null) {
                    OutlinedTextField(value = address, onValueChange = { address = it }, label = { Text("HTTPS server") },
                        modifier = Modifier.fillMaxWidth(), singleLine = true)
                    OutlinedTextField(value = token, onValueChange = { token = it }, label = { Text("Enrolled device token") },
                        modifier = Modifier.fillMaxWidth(), singleLine = true, visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
                    Button(enabled = token.isNotBlank(), onClick = {
                        val url = address.trim().toHttpUrlOrNull()
                        val credential = token.trim()
                        if (url == null || !url.isHttps || url.username.isNotEmpty() || url.password.isNotEmpty() ||
                            url.encodedPath != "/" || url.query != null || url.fragment != null || !deviceTokenPattern.matches(credential)) {
                            message = "Enter the trusted HTTPS address and enrolled device token."
                        } else {
                            endpoint = Request.Builder().url(url.newBuilder().addPathSegments("api/v1/device/live-view").build())
                                .header("Authorization", "Bearer $credential").build()
                            token = ""
                            waitUntil = SystemClock.elapsedRealtime() + 120_000
                            message = "Waiting for a live view request from the assigned teacher."
                        }
                    }) { Text("Wait for teacher request") }
                } else {
                    if (offer != null && publishing == null) {
                        Text("Your assigned teacher requested a live view.")
                        Button(enabled = consentPending == null, onClick = {
                            consentPending = offer
                            consent.launch(projection.createScreenCaptureIntent())
                        }) { Text("Review screen sharing") }
                    }
                    Button(onClick = { stop("Live screen sharing is off.") }) {
                        Text(if (publishing != null) "Stop live screen sharing" else "Cancel live view")
                    }
                }
            }
        }
    }

    private suspend fun send(client: OkHttpClient, base: Request, method: String, id: String?): Pair<Int, String> =
        withContext(Dispatchers.IO) {
            val request = base.newBuilder().method(method,
                if (method == "POST" || method == "PUT") ByteArray(0).toRequestBody() else null)
            if (id != null) request.header("X-Live-View", id)
            client.newCall(request.build()).execute().use { response ->
                val source = response.body?.source()
                if (source?.request(4_097) == true) throw IOException("Live view response is too large")
                response.code to (source?.readUtf8() ?: "")
            }
        }

    companion object {
        private val mutableSharing = MutableStateFlow(false)
        internal val sharing = mutableSharing.asStateFlow()
    }
}
