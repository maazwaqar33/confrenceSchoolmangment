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
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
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
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import io.livekit.android.ConnectOptions
import io.livekit.android.LiveKit
import io.livekit.android.events.RoomEvent
import io.livekit.android.events.collect
import io.livekit.android.room.track.Track
import io.livekit.android.room.track.screencapture.ScreenCaptureParams
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

class ProbeActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val projection = requireNotNull(getSystemService(MediaProjectionManager::class.java))
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = true
            isAppearanceLightNavigationBars = true
        }
        setContent {
            MaterialTheme(
                colorScheme = lightColorScheme(
                    primary = Color(0xFF2563EB),
                    background = Color(0xFFF8FAFC),
                    surface = Color.White,
                    onBackground = Color(0xFF0F172A),
                    onSurface = Color(0xFF0F172A),
                ),
            ) {
                MediaProbe { projection.createScreenCaptureIntent() }
            }
        }
    }

    @Composable
    private fun MediaProbe(captureIntent: () -> Intent) {
        val room = remember { LiveKit.create(applicationContext) }
        val scope = rememberCoroutineScope()
        var endpoint by remember { mutableStateOf("wss://10.0.2.2:8443") }
        var token by remember { mutableStateOf("") }
        var connection by remember { mutableStateOf(Connection.Offline) }
        var sharing by remember { mutableStateOf(false) }
        var capturePending by remember { mutableStateOf(false) }
        var message by remember { mutableStateOf<String?>(null) }
        val thumbnailStatus by ClassroomThumbnailService.status.collectAsState()
        val selectedSharing by LiveViewActivity.sharing.collectAsState()

        fun hasScreenGrant(): Boolean = room.localParticipant.permissions?.let { permissions ->
            permissions.canPublish && (permissions.canPublishSources.isEmpty() ||
                Track.Source.SCREEN_SHARE in permissions.canPublishSources)
        } == true

        DisposableEffect(room) {
            onDispose {
                room.disconnect()
                room.release()
            }
        }
        LaunchedEffect(room) {
            room.events.collect { event ->
                when (event) {
                    is RoomEvent.Reconnecting -> connection = Connection.Reconnecting
                    is RoomEvent.Reconnected -> connection = Connection.Connected
                    is RoomEvent.Disconnected -> {
                        connection = Connection.Offline
                        sharing = false
                        if (event.error != null) message = "Connection ended. Join again with a current token."
                    }
                    else -> Unit
                }
            }
        }

        val consent = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val data = result.data
            if (result.resultCode != Activity.RESULT_OK || data == null) {
                capturePending = false
                message = "Screen sharing was declined."
            } else if (connection != Connection.Connected || !hasScreenGrant()) {
                capturePending = false
                message = "Join the room with screen sharing permission."
            } else {
                scope.launch {
                    try {
                        sharing = room.localParticipant.setScreenShareEnabled(
                            true,
                            ScreenCaptureParams(data, notificationId = LIVE_SCREEN_NOTIFICATION_ID,
                                notification = liveCaptureNotification(), onStop = { scope.launch { sharing = false } }),
                        )
                        if (!sharing) message = "Screen sharing could not start."
                    } catch (error: CancellationException) {
                        throw error
                    } catch (_: Exception) {
                        message = "Screen sharing could not start."
                    } finally {
                        capturePending = false
                    }
                }
            }
        }

        Scaffold { insets ->
            Column(
                modifier = Modifier.padding(insets).widthIn(max = 560.dp).fillMaxWidth()
                    .verticalScroll(rememberScrollState()).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text("Classroom Studio", color = Color(0xFF172554), style = MaterialTheme.typography.headlineMedium)
                if (thumbnailStatus.active) {
                    Text(thumbnailStatus.message, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                    Button(onClick = {
                        stopService(Intent(this@ProbeActivity, ClassroomThumbnailService::class.java))
                    }) { Text("Stop sharing thumbnails") }
                }
                Button(enabled = connection == Connection.Offline, onClick = {
                    startActivity(Intent(this@ProbeActivity, DocumentsActivity::class.java))
                }) {
                    Text("Documents lab")
                }
                Button(enabled = connection == Connection.Offline, onClick = {
                    startActivity(Intent(this@ProbeActivity, WhiteboardActivity::class.java))
                }) { Text("Whiteboard lab") }
                Button(enabled = connection == Connection.Offline, onClick = {
                    startActivity(Intent(this@ProbeActivity, QuizActivity::class.java))
                }) { Text("Quiz lab") }
                Button(enabled = connection == Connection.Offline, onClick = {
                    startActivity(Intent(this@ProbeActivity, DeviceStatusActivity::class.java))
                }) {
                    Text("Device status lab")
                }
                Button(enabled = connection == Connection.Offline, onClick = {
                    startActivity(Intent(this@ProbeActivity, LiveViewActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                }) { Text("Live view lab") }
                Text(
                    if (selectedSharing) "Sharing your live screen with the assigned teacher."
                    else "${connection.label} · ${if (sharing) "Sharing screen" else "Screen sharing off"}",
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                )
                OutlinedTextField(
                    value = endpoint,
                    onValueChange = { endpoint = it },
                    label = { Text("Local LiveKit address") },
                    enabled = connection == Connection.Offline,
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = token,
                    onValueChange = { token = it },
                    label = { Text("Room token") },
                    visualTransformation = PasswordVisualTransformation(),
                    enabled = connection == Connection.Offline,
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (connection == Connection.Offline || connection == Connection.Connecting) {
                    Button(enabled = !selectedSharing && connection == Connection.Offline && token.isNotBlank(), onClick = {
                        val url = endpoint.trim()
                        if (!url.startsWith("wss://")) {
                            message = "Enter a secure local address starting with wss://."
                            return@Button
                        }
                        val roomToken = token.trim()
                        token = ""
                        connection = Connection.Connecting
                        message = null
                        scope.launch {
                            try {
                                room.connect(url, roomToken, ConnectOptions(autoSubscribe = false))
                                connection = Connection.Connected
                            } catch (error: CancellationException) {
                                throw error
                            } catch (_: Exception) {
                                connection = Connection.Offline
                                message = "Could not join. Check the local address and room token."
                            }
                        }
                    }) { Text("Join room") }
                } else {
                    Button(enabled = !capturePending, onClick = {
                        room.disconnect()
                        connection = Connection.Offline
                        sharing = false
                        message = null
                    }) { Text("Leave room") }
                }
                Button(
                    enabled = !selectedSharing && !capturePending && (sharing || (connection == Connection.Connected && hasScreenGrant())),
                    onClick = {
                        capturePending = true
                        message = null
                        if (sharing) {
                            scope.launch {
                                try {
                                    room.localParticipant.setScreenShareEnabled(false)
                                    sharing = false
                                } catch (error: CancellationException) {
                                    throw error
                                } catch (_: Exception) {
                                    room.disconnect()
                                    connection = Connection.Offline
                                    sharing = false
                                    message = "Room closed to stop sharing."
                                } finally {
                                    capturePending = false
                                }
                            }
                        } else {
                            consent.launch(captureIntent())
                        }
                    },
                ) { Text(if (sharing) "Stop sharing" else "Share screen") }
                message?.let { Text(it, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite }) }
            }
        }
    }
}

private enum class Connection(val label: String) {
    Offline("Offline"),
    Connecting("Connecting"),
    Connected("Connected"),
    Reconnecting("Reconnecting"),
}
