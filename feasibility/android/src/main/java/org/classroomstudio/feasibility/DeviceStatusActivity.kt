package org.classroomstudio.feasibility

import android.app.Activity
import android.content.Intent
import android.media.projection.MediaProjectionManager
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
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
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody

internal val deviceTokenPattern = Regex("cs_device_[A-Za-z0-9_-]{43}")

class DeviceStatusActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = true
            isAppearanceLightNavigationBars = true
        }
        setContent {
            MaterialTheme(colorScheme = lightColorScheme(
                primary = Color(0xFF2563EB), background = Color(0xFFF8FAFC), onBackground = Color(0xFF0F172A),
            )) { StatusScreen() }
        }
    }

    @Composable
    private fun StatusScreen() {
        val client = remember {
            OkHttpClient.Builder().followRedirects(false).followSslRedirects(false)
                .callTimeout(8, TimeUnit.SECONDS).build()
        }
        var address by remember { mutableStateOf("https://127.0.0.1:18449") }
        var token by remember { mutableStateOf("") }
        var request by remember { mutableStateOf<Request?>(null) }
        var message by remember { mutableStateOf("Check-ins are off.") }
        var preview by remember { mutableStateOf<Pair<String, String>?>(null) }
        val thumbnailStatus by ClassroomThumbnailService.status.collectAsState()
        val consent = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val setup = preview ?: return@rememberLauncherForActivityResult
            preview = null
            val grant = result.data
            if (result.resultCode != Activity.RESULT_OK || grant == null) {
                message = "Screen sharing was declined."
                return@rememberLauncherForActivityResult
            }
            val intent = Intent(this, ClassroomThumbnailService::class.java)
                .putExtra(ClassroomThumbnailService.CONSENT, grant)
                .putExtra(ClassroomThumbnailService.ENDPOINT, setup.first)
                .putExtra(ClassroomThumbnailService.DEVICE_TOKEN, setup.second)
            try {
                ContextCompat.startForegroundService(this, intent)
            } catch (_: IllegalStateException) {
                message = "Android could not start thumbnail sharing."
            } catch (_: SecurityException) {
                message = "Android could not start thumbnail sharing."
            }
        }

        fun validatedDevice(): Pair<HttpUrl, String>? {
            val url = address.trim().toHttpUrlOrNull()
            val credential = token.trim()
            if (url == null || !url.isHttps || url.username.isNotEmpty() || url.password.isNotEmpty() ||
                url.encodedPath != "/" || url.query != null || url.fragment != null) {
                message = "Enter the trusted HTTPS server address."
                return null
            }
            if (!deviceTokenPattern.matches(credential)) {
                message = "Enter a valid enrolled device token."
                return null
            }
            return url to credential
        }

        fun stop() {
            request = null
            client.dispatcher.cancelAll()
            token = ""
            message = "Check-ins are off."
        }

        DisposableEffect(lifecycle) {
            val observer = LifecycleEventObserver { _, event ->
                if (event == Lifecycle.Event.ON_STOP) stop()
            }
            lifecycle.addObserver(observer)
            onDispose {
                lifecycle.removeObserver(observer)
                client.dispatcher.cancelAll()
                client.connectionPool.evictAll()
            }
        }

        LaunchedEffect(request) {
            val checkIn = request ?: return@LaunchedEffect
            while (isActive && request == checkIn) {
                val status = try {
                    withContext(Dispatchers.IO) {
                        client.newCall(checkIn).execute().use { it.code }
                    }
                } catch (_: IOException) {
                    null
                }
                if (request != checkIn) break
                message = when (status) {
                    204 -> "Checked in with the classroom."
                    409 -> "Waiting for an active class."
                    401 -> {
                        request = null
                        "This device credential expired or was revoked."
                    }
                    else -> "Offline. Retrying while this screen is open."
                }
                if (request == null) break
                delay(20_000)
            }
        }

        LaunchedEffect(thumbnailStatus) {
            if (thumbnailStatus.message.isNotEmpty()) message = thumbnailStatus.message
        }

        Scaffold { insets ->
            Column(
                modifier = Modifier.padding(insets).widthIn(max = 560.dp).fillMaxSize()
                    .verticalScroll(rememberScrollState()).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text("Device status", color = Color(0xFF172554), style = MaterialTheme.typography.headlineMedium)
                Text(
                    if (thumbnailStatus.active) thumbnailStatus.message else message,
                    Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                )
                if (thumbnailStatus.active) {
                    Button(onClick = { stopService(Intent(this@DeviceStatusActivity, ClassroomThumbnailService::class.java)) }) {
                        Text("Stop sharing thumbnails")
                    }
                } else if (request == null) {
                    OutlinedTextField(
                        value = address, onValueChange = { address = it },
                        label = { Text("HTTPS server") }, modifier = Modifier.fillMaxWidth(), singleLine = true,
                    )
                    OutlinedTextField(
                        value = token, onValueChange = { token = it },
                        label = { Text("Enrolled device token") }, modifier = Modifier.fillMaxWidth(), singleLine = true,
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    )
                    Button(enabled = preview == null && token.isNotBlank(), onClick = {
                        val (url, credential) = validatedDevice() ?: return@Button
                        val target = url.newBuilder().addPathSegments("api/v1/device/heartbeat").build()
                        request = Request.Builder().url(target).header("Authorization", "Bearer $credential")
                            .post(ByteArray(0).toRequestBody()).build()
                        token = ""
                        message = "Checking in"
                    }) { Text("Start check-ins") }
                    Text("Share a small preview every five seconds until you stop sharing or class ends.")
                    Button(enabled = preview == null && token.isNotBlank(), onClick = {
                        val (url, credential) = validatedDevice() ?: return@Button
                        val endpoint = url.newBuilder().addPathSegments("api/v1/device/thumbnail").build()
                        preview = endpoint.toString() to credential
                        token = ""
                        val manager = requireNotNull(getSystemService(MediaProjectionManager::class.java))
                        consent.launch(manager.createScreenCaptureIntent())
                    }) { Text("Share thumbnails with teacher") }
                } else {
                    Text("The classroom can see this device's recent check-ins while this screen is open.")
                    Button(onClick = { stop() }) { Text("Stop check-ins") }
                }
            }
        }
    }
}
