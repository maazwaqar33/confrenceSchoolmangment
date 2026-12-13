package org.classroomstudio.feasibility

import android.os.Bundle
import android.os.SystemClock
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay

private data class PendingQuiz(val id: String, val answers: List<Int>)

class QuizActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = true
            isAppearanceLightNavigationBars = true
        }
        setContent {
            MaterialTheme(colorScheme = lightColorScheme(primary = Color(0xFF2563EB),
                background = Color(0xFFF8FAFC), onBackground = Color(0xFF0F172A))) {
                QuizScreen()
            }
        }
    }

    @Composable
    private fun QuizScreen() {
        var server by remember { mutableStateOf("https://10.0.2.2:18455") }
        var classroom by remember { mutableStateOf("") }
        var token by remember { mutableStateOf("") }
        var client by remember { mutableStateOf<QuizClient?>(null) }
        var session by remember { mutableStateOf<String?>(null) }
        var quiz by remember { mutableStateOf<StudentQuiz?>(null) }
        var receipt by remember { mutableStateOf<QuizReceipt?>(null) }
        var selected by remember { mutableStateOf<List<Int>>(emptyList()) }
        var pending by remember { mutableStateOf<PendingQuiz?>(null) }
        var deadline by remember { mutableStateOf(0L) }
        var seconds by remember { mutableStateOf(0L) }
        var connected by remember { mutableStateOf(false) }
        var status by remember { mutableStateOf("Offline") }
        var problem by remember { mutableStateOf("") }

        fun leave(message: String) {
            client = null
            session = null
            quiz = null
            receipt = null
            selected = emptyList()
            pending = null
            deadline = 0
            seconds = 0
            connected = false
            status = message
            token = ""
            problem = ""
        }

        DisposableEffect(lifecycle) {
            val observer = LifecycleEventObserver { _, event ->
                if (event == Lifecycle.Event.ON_STOP) leave("Offline. Open quizzes to reconnect.")
            }
            lifecycle.addObserver(observer)
            onDispose { lifecycle.removeObserver(observer) }
        }

        LaunchedEffect(deadline) {
            do {
                seconds = ((deadline - SystemClock.elapsedRealtime() + 999) / 1_000).coerceAtLeast(0)
                if (seconds > 0) delay(250)
            } while (seconds > 0)
        }

        LaunchedEffect(client) {
            val active = client ?: return@LaunchedEffect
            try {
                val currentSession = active.activeSession()
                session = currentSession
                var backoff = 500L
                while (client === active) {
                    try {
                        active.updates(currentSession).collect { snapshot ->
                            val next = snapshot.quiz
                            if (quiz?.id != next?.id) {
                                problem = if (pending == null) "" else "The previous quiz closed before this device confirmed the submission."
                                selected = List(next?.questions?.size ?: 0) { -1 }
                                pending = null
                                receipt = null
                            }
                            quiz = next
                            if (next?.receipt != null) {
                                receipt = next.receipt
                                pending = null
                                problem = ""
                            }
                            deadline = SystemClock.elapsedRealtime() + (next?.durationMs ?: 0)
                            connected = true
                            status = "Connected"
                            backoff = 500L
                        }
                    } catch (ended: QuizAccessEnded) {
                        throw ended
                    } catch (_: IOException) {
                        connected = false
                        status = "Reconnecting"
                        delay(backoff)
                        backoff = (backoff * 2).coerceAtMost(8_000)
                    }
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: QuizAccessEnded) {
                leave("This lesson ended or your classroom access changed.")
            } catch (_: Exception) {
                leave("Could not open quizzes. Check the trusted address and classroom access.")
            }
        }

        LaunchedEffect(client, session, connected, pending) {
            val active = client ?: return@LaunchedEffect
            val currentSession = session ?: return@LaunchedEffect
            val queued = pending ?: return@LaunchedEffect
            if (!connected) return@LaunchedEffect
            var backoff = 500L
            while (pending == queued) {
                try {
                    receipt = active.submit(currentSession, queued.id, queued.answers)
                    pending = null
                    problem = ""
                } catch (_: QuizAccessEnded) {
                    leave("This lesson ended or your classroom access changed.")
                } catch (conflict: QuizConflict) {
                    pending = null
                    problem = if (conflict.code == "quiz_closed") "Submission missed the server deadline."
                    else "The server already accepted a different submission. Reopen the quiz to view its receipt."
                } catch (_: IOException) {
                    problem = "Waiting for the server to confirm your submission."
                    delay(backoff)
                    backoff = (backoff * 2).coerceAtMost(8_000)
                }
            }
        }

        Scaffold { insets ->
            Column(Modifier.fillMaxSize().padding(insets).verticalScroll(rememberScrollState()).padding(16.dp),
                horizontalAlignment = Alignment.CenterHorizontally) {
                Column(Modifier.widthIn(max = 760.dp).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text("Quizzes", color = Color(0xFF172554), style = MaterialTheme.typography.headlineMedium)
                    Text(status, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                    if (problem.isNotEmpty()) Text(problem, Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        color = MaterialTheme.colorScheme.error)
                    if (client == null) {
                        OutlinedTextField(server, { server = it }, label = { Text("Server address") },
                            modifier = Modifier.fillMaxWidth(), singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri))
                        OutlinedTextField(classroom, { classroom = it }, label = { Text("Classroom ID") },
                            modifier = Modifier.fillMaxWidth(), singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                        OutlinedTextField(token, { token = it }, label = { Text("Student access token") },
                            modifier = Modifier.fillMaxWidth(), singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                            visualTransformation = PasswordVisualTransformation())
                        Button(enabled = classroom.toLongOrNull()?.let { it > 0 } == true && token.isNotBlank(), onClick = {
                            try {
                                client = QuizClient(server, token.trim(), classroom)
                                token = ""
                                problem = ""
                                status = "Loading quizzes"
                            } catch (invalid: IllegalArgumentException) {
                                problem = invalid.message.orEmpty()
                            }
                        }) { Text("Open quizzes") }
                    } else {
                        val current = quiz
                        if (current != null) {
                            Text(current.title, style = MaterialTheme.typography.headlineSmall)
                            Text(if (seconds > 0) "Time left · $seconds s" else "Quiz closed")
                            val mark = receipt
                            if (mark != null) {
                                Text(mark.score?.let { "Score $it/${current.questions.size}" } ?: "Submission received",
                                    Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                            } else {
                                val canEdit = pending == null && seconds > 0
                                current.questions.forEachIndexed { index, question ->
                                    Card(Modifier.fillMaxWidth()) {
                                        Column(Modifier.padding(12.dp).selectableGroup()) {
                                            Text("${index + 1}. ${question.prompt}", style = MaterialTheme.typography.titleMedium)
                                            question.options.forEachIndexed { choice, option ->
                                                val chosen = selected.getOrNull(index) == choice
                                                Row(Modifier.fillMaxWidth().heightIn(min = 48.dp).selectable(
                                                    selected = chosen, enabled = canEdit, role = Role.RadioButton,
                                                    onClick = { selected = selected.mapIndexed { i, old -> if (i == index) choice else old } }),
                                                    verticalAlignment = Alignment.CenterVertically,
                                                    horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                                    RadioButton(selected = chosen, onClick = null, enabled = canEdit)
                                                    Text(option)
                                                }
                                            }
                                        }
                                    }
                                }
                                if (pending != null) Text(if (connected) "Confirming submission" else "Submission queued until reconnect",
                                    Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                                Button(enabled = canEdit && selected.size == current.questions.size && selected.all { it >= 0 },
                                    onClick = { pending = PendingQuiz(current.id, selected) }) { Text("Submit answers") }
                            }
                        } else if (connected) Text("Waiting for your teacher to publish a quiz.")
                        OutlinedButton(onClick = { leave("Offline") }) { Text("Leave quizzes") }
                    }
                }
            }
        }
    }
}
