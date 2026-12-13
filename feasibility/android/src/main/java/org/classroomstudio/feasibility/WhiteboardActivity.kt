package org.classroomstudio.feasibility

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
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
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import java.io.IOException
import java.util.UUID
import kotlin.math.roundToInt
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

class WhiteboardActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = true
            isAppearanceLightNavigationBars = true
        }
        setContent {
            MaterialTheme(colorScheme = lightColorScheme(primary = Color(0xFF2563EB),
                secondaryContainer = Color(0xFFDBEAFE), onSecondaryContainer = Color(0xFF172554),
                background = Color(0xFFF8FAFC), onBackground = Color(0xFF0F172A))) {
                WhiteboardScreen()
            }
        }
    }

    @Composable
    private fun WhiteboardScreen() {
        val scope = rememberCoroutineScope()
        var address by remember { mutableStateOf("https://10.0.2.2:18451") }
        var classroom by remember { mutableStateOf("") }
        var token by remember { mutableStateOf("") }
        var client by remember { mutableStateOf<WhiteboardClient?>(null) }
        var session by remember { mutableStateOf<String?>(null) }
        var board by remember { mutableStateOf<List<BoardStroke>>(emptyList()) }
        var ink by remember { mutableStateOf(BoardInk.Navy) }
        var status by remember { mutableStateOf("Offline") }
        var error by remember { mutableStateOf("") }
        var online by remember { mutableStateOf(false) }
        var pending by remember { mutableStateOf<BoardStroke?>(null) }
        var publishing by remember { mutableStateOf<Job?>(null) }

        fun disconnect(message: String) {
            publishing?.cancel()
            publishing = null
            session = null
            client = null
            online = false
            board = emptyList()
            pending = null
            error = ""
            token = ""
            status = message
        }

        fun send(stroke: BoardStroke) {
            val active = client ?: return
            val currentSession = session ?: return
            if (!online || publishing != null) return
            pending = stroke
            error = ""
            publishing = scope.launch {
                try {
                    active.send(currentSession, stroke)
                    pending = null
                } catch (_: BoardAccessEnded) {
                    disconnect("This lesson ended or your classroom access changed.")
                } catch (_: BoardFull) {
                    pending = null
                    error = "The board rejected the stroke. Ask your teacher to clear the board."
                } catch (_: IOException) {
                    if (pending != null) error = "The stroke was not confirmed. Retry to send it again."
                } finally {
                    if (client === active) publishing = null
                }
            }
        }

        DisposableEffect(lifecycle) {
            val observer = LifecycleEventObserver { _, event ->
                if (event == Lifecycle.Event.ON_STOP) disconnect("Offline. Open the board to reconnect.")
            }
            lifecycle.addObserver(observer)
            onDispose { lifecycle.removeObserver(observer) }
        }

        LaunchedEffect(client) {
            val active = client ?: return@LaunchedEffect
            try {
                val currentSession = active.activeSession()
                session = currentSession
                var cursor = 0
                var retryDelay = 500L
                while (client === active) {
                    try {
                        active.events(currentSession, cursor).collect { batch ->
                            if (!batch.reset && batch.after != cursor) throw IOException("Missing board update.")
                            val next = if (batch.reset) mutableListOf() else board.toMutableList()
                            for (event in batch.events) {
                                if (event.stroke == null) next.clear() else next.add(event.stroke)
                                if (event.id == pending?.id) {
                                    pending = null
                                    error = ""
                                }
                            }
                            board = next.toList()
                            cursor = batch.after + batch.events.size
                            if (batch.ready) {
                                online = true
                                status = "Connected"
                                retryDelay = 500L
                            }
                        }
                    } catch (access: BoardAccessEnded) {
                        throw access
                    } catch (_: IOException) {
                        online = false
                        status = "Reconnecting"
                        delay(retryDelay)
                        retryDelay = (2 * retryDelay).coerceAtMost(8_000L)
                    }
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: BoardAccessEnded) {
                disconnect("This lesson ended or your classroom access changed.")
            } catch (_: Exception) {
                disconnect("Could not open the board. Check the server address and classroom access.")
            }
        }

        Scaffold { insets ->
            Column(Modifier.fillMaxSize().padding(insets).verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Column(Modifier.widthIn(max = 960.dp).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("Whiteboard", color = Color(0xFF172554), style = MaterialTheme.typography.headlineMedium)
                    Text(if (online && board.isEmpty()) "$status · Board is empty" else status,
                        Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                    if (error.isNotBlank()) Text(error, color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                    if (client == null) {
                        OutlinedTextField(address, { address = it }, label = { Text("Server address") },
                            modifier = Modifier.fillMaxWidth(), singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri))
                        OutlinedTextField(classroom, { classroom = it }, label = { Text("Classroom ID") },
                            modifier = Modifier.fillMaxWidth(), singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                        OutlinedTextField(token, { token = it }, label = { Text("User access token") },
                            modifier = Modifier.fillMaxWidth(), singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                            visualTransformation = PasswordVisualTransformation())
                        Button(enabled = validBoardID(classroom) && token.isNotBlank(), onClick = {
                            try {
                                client = WhiteboardClient(address, token.trim(), classroom)
                                token = ""
                                error = ""
                                status = "Loading board"
                            } catch (invalid: IllegalArgumentException) {
                                error = invalid.message.orEmpty()
                            }
                        }) { Text("Open whiteboard") }
                    } else {
                        val enabled = online && pending == null && publishing == null
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            for (choice in BoardInk.entries) FilterChip(
                                selected = ink == choice, onClick = { ink = choice }, enabled = enabled,
                                label = { Text(choice.name) })
                            OutlinedButton(onClick = { disconnect("Offline") }) { Text("Leave board") }
                        }
                        if (pending != null && publishing == null) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Button(enabled = online, onClick = { pending?.let(::send) }) { Text("Retry stroke") }
                            OutlinedButton(onClick = { pending = null; error = "" }) { Text("Dismiss retry") }
                        }
                        val available = LocalConfiguration.current.screenHeightDp.dp * 0.75f
                        BoardCanvas(board, ink, enabled, Modifier.align(Alignment.CenterHorizontally)
                            .widthIn(max = available).fillMaxWidth(), ::send)
                    }
                }
            }
        }
    }
}

@Composable
private fun BoardCanvas(board: List<BoardStroke>, ink: BoardInk, enabled: Boolean, modifier: Modifier,
    send: (BoardStroke) -> Unit) {
    val publish by rememberUpdatedState(send)
    val selected by rememberUpdatedState(ink)
    var draft by remember { mutableStateOf<BoardStroke?>(null) }
    val shape = RoundedCornerShape(8.dp)
    Box(modifier.aspectRatio(boardWidth.toFloat() / boardHeight).clip(shape).background(Color.White)
        .border(1.dp, Color(0xFF94A3B8), shape).semantics { contentDescription = "Shared whiteboard drawing area" }) {
        Canvas(Modifier.fillMaxSize()) { board.forEach { drawBoardStroke(it) } }
        Canvas(Modifier.fillMaxSize().pointerInput(enabled) {
            if (!enabled) return@pointerInput
            try {
                awaitEachGesture {
                    val down = awaitFirstDown()
                    down.consume()
                    val id = UUID.randomUUID().toString()
                    val color = selected
                    var points = listOf(down.position.toBoardPoint(size.width, size.height))
                    draft = BoardStroke(id, color, points)
                    do {
                        val event = awaitPointerEvent()
                        val change = event.changes.firstOrNull { it.id == down.id } ?: break
                        if (change.isConsumed) break
                        val next = change.position.toBoardPoint(size.width, size.height)
                        if (points.last() != next) {
                            if (points.size == 96) points = points.filterIndexed { index, _ -> index % 2 == 0 }
                            points = points + next
                            draft = BoardStroke(id, color, points)
                        }
                        change.consume()
                        if (!change.pressed) publish(BoardStroke(id, color, points))
                    } while (change.pressed)
                    draft = null
                }
            } finally {
                draft = null
            }
        }) { draft?.let { drawBoardStroke(it) } }
    }
}

private fun Offset.toBoardPoint(width: Int, height: Int): BoardPoint = BoardPoint(
    (x * boardWidth / width).roundToInt().coerceIn(0, boardWidth),
    (y * boardHeight / height).roundToInt().coerceIn(0, boardHeight),
)

private fun DrawScope.drawBoardStroke(stroke: BoardStroke) {
    val color = when (stroke.ink) {
        BoardInk.Navy -> Color(0xFF172554)
        BoardInk.Blue -> Color(0xFF2563EB)
        BoardInk.Teal -> Color(0xFF0F766E)
        BoardInk.Red -> Color(0xFFDC2626)
    }
    fun offset(point: BoardPoint) = Offset(point.x * size.width / boardWidth, point.y * size.height / boardHeight)
    val first = offset(stroke.points.first())
    val weight = 5f * size.width / boardWidth
    if (stroke.points.size == 1) {
        drawCircle(color, weight / 2, first)
    } else {
        val path = Path().apply {
            moveTo(first.x, first.y)
            for (point in stroke.points.drop(1)) {
                val next = offset(point)
                lineTo(next.x, next.y)
            }
        }
        drawPath(path, color, style = Stroke(width = weight, cap = StrokeCap.Round, join = StrokeJoin.Round))
    }
}
