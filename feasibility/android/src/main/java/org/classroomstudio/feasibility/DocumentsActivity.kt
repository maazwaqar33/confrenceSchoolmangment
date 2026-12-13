package org.classroomstudio.feasibility

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.launch

private data class DocumentConnection(val client: DocumentsClient, val profile: String, val teacher: Boolean)

class DocumentsActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = true
            isAppearanceLightNavigationBars = true
        }
        setContent {
            MaterialTheme(colorScheme = lightColorScheme(primary = Color(0xFF2563EB),
                background = Color(0xFFF8FAFC), onBackground = Color(0xFF0F172A))) {
                DocumentsScreen()
            }
        }
    }

    @Composable
    private fun DocumentsScreen() {
        val cache = remember { PdfCache(applicationContext) }
        val scope = rememberCoroutineScope()
        var address by remember { mutableStateOf("https://10.0.2.2:18448") }
        var token by remember { mutableStateOf("") }
        var classId by remember { mutableStateOf("") }
        var link by remember { mutableStateOf<DocumentConnection?>(null) }
        var catalog by remember { mutableStateOf<List<CachedPdf>>(emptyList()) }
        var saved by remember { mutableStateOf<List<CachedPdf>>(emptyList()) }
        var selection by remember { mutableStateOf<CachedPdf?>(null) }
        var selectionId by rememberSaveable { mutableStateOf<String?>(null) }
        var page by rememberSaveable { mutableStateOf(1) }
        var rendered by remember { mutableStateOf<RenderedPdfPage?>(null) }
        var session by remember { mutableStateOf<String?>(null) }
        var following by remember { mutableStateOf(false) }
        var message by remember { mutableStateOf("Offline") }
        var busy by remember { mutableStateOf(false) }

        DisposableEffect(cache) {
            onDispose { cache.close() }
        }
        DisposableEffect(lifecycle) {
            val observer = LifecycleEventObserver { _, event ->
                if (event == Lifecycle.Event.ON_STOP && following) {
                    following = false
                    message = "Lesson paused. Downloads are available."
                }
            }
            lifecycle.addObserver(observer)
            onDispose { lifecycle.removeObserver(observer) }
        }
        LaunchedEffect(cache) {
            saved = cache.saved()
            val previous = saved.firstOrNull { it.id == selectionId } ?: return@LaunchedEffect
            try {
                rendered = renderPdfPage(applicationContext, cache.open(previous), page)
                selection = previous
                message = "Viewing offline"
            } catch (_: TimeoutCancellationException) {
                message = "The PDF viewer did not respond. Open the download again."
            } catch (_: IOException) {
                message = "The cached page could not be opened."
            }
        }

        fun runAction(action: suspend () -> Unit) {
            if (busy) return
            busy = true
            scope.launch {
                try {
                    action()
                } catch (_: TimeoutCancellationException) {
                    message = "The PDF viewer did not respond. Try opening the document again."
                } catch (error: CancellationException) {
                    throw error
                } catch (error: IllegalArgumentException) {
                    message = error.message ?: "Check the classroom details."
                } catch (error: IOException) {
                    message = error.message?.takeIf {
                        it.startsWith("Clear downloads") || it.startsWith("Download limit") ||
                            it.startsWith("Download this PDF") || it.startsWith("This PDF")
                    } ?: "Could not complete the request. Check the local connection or use a download."
                } catch (_: Exception) {
                    message = "Could not open classroom documents."
                } finally {
                    busy = false
                }
            }
        }

        suspend fun show(document: CachedPdf, target: Int) {
            val cached = saved.firstOrNull { it == document }
            val connection = link
            val file = when {
                cached != null -> cache.open(cached)
                connection != null -> {
                    message = "Downloading ${document.name}"
                    cache.download(connection.client, document).also { saved = cache.saved() }
                }
                else -> throw IOException("Download this PDF again.")
            }
            val result = renderPdfPage(applicationContext, file, target)
            selection = document
            selectionId = document.id
            page = target
            rendered = result
        }

        val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
            val current = link
            if (uri != null && current?.teacher == true) {
                runAction {
                    message = "Uploading PDF"
                    current.client.uploadPdf(applicationContext, uri)
                    catalog = current.client.catalog(current.profile)
                    message = "PDF shared with the classroom"
                }
            }
        }

        LaunchedEffect(link, session, following) {
            val connection = link ?: return@LaunchedEffect
            val active = session ?: return@LaunchedEffect
            if (!following) return@LaunchedEffect
            var revision = -1L
            var retry = 0
            while (retry < 4) {
                try {
                    connection.client.pages(active).conflate().collect { event ->
                        if (event.revision <= revision) return@collect
                        revision = event.revision
                        message = "Following the classroom lesson"
                        if (event.id.isNotEmpty()) {
                            var document = (catalog + saved).firstOrNull { it.id == event.id }
                            if (document == null) {
                                catalog = connection.client.catalog(connection.profile)
                                document = catalog.firstOrNull { it.id == event.id }
                            }
                            if (document != null) {
                                try {
                                    show(document, event.page)
                                    message = "Following the classroom lesson"
                                } catch (_: TimeoutCancellationException) {
                                    message = "The selected page could not be opened."
                                } catch (_: IOException) {
                                    message = "The selected page could not be opened."
                                }
                            }
                        }
                        retry = 0
                    }
                    break
                } catch (error: CancellationException) {
                    throw error
                } catch (error: LessonEnded) {
                    message = error.message.orEmpty()
                    following = false
                    break
                } catch (_: Exception) {
                    retry++
                    if (retry == 4) {
                        message = "Lesson offline. Downloads are available."
                        following = false
                    } else {
                        message = "Reconnecting to the lesson"
                        delay(retry * 1_000L)
                    }
                }
            }
        }

        Scaffold { insets ->
            Column(
                modifier = Modifier.fillMaxSize().padding(insets).verticalScroll(rememberScrollState())
                    .padding(20.dp).widthIn(max = 840.dp).fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text("Documents", color = Color(0xFF172554), style = MaterialTheme.typography.headlineMedium)
                Text(message, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                val current = link
                if (current == null && selection == null) {
                    OutlinedTextField(address, { address = it }, label = { Text("HTTPS server") },
                        singleLine = true, enabled = !busy, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(classId, { classId = it }, label = { Text("Classroom ID") },
                        singleLine = true, enabled = !busy, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(token, { token = it }, label = { Text("Access token") },
                        visualTransformation = PasswordVisualTransformation(), singleLine = true,
                        enabled = !busy, modifier = Modifier.fillMaxWidth())
                    Button(enabled = !busy && token.isNotBlank() && classId.toLongOrNull()?.let { it > 0 } == true,
                        onClick = {
                            val credential = token
                            token = ""
                            runAction {
                                message = "Connecting to the classroom"
                                val client = DocumentsClient(address, credential, classId)
                                val (profile, teacher) = client.profile()
                                cache.assertProfile(profile)
                                catalog = client.catalog(profile)
                                link = DocumentConnection(client, profile, teacher)
                                message = "Connected"
                            }
                        }) { Text("Connect") }
                }
                if (current != null) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(enabled = !busy, onClick = {
                            following = false
                            session = null
                            link = null
                            catalog = emptyList()
                            message = "Offline. Downloads are available."
                        }) { Text("Work offline") }
                        if (current.teacher) {
                            Button(enabled = !busy, onClick = { picker.launch(arrayOf("application/pdf")) }) {
                                Text("Upload PDF")
                            }
                        } else {
                            OutlinedButton(enabled = !busy, onClick = {
                                if (following) {
                                    following = false
                                    message = "Connected"
                                } else {
                                    runAction {
                                        session = current.client.activeSession()
                                        following = true
                                        message = "Joining the lesson"
                                    }
                                }
                            }) { Text(if (following) "Stop following" else "Follow lesson") }
                        }
                    }
                }

                val document = selection
                val image = rendered
                if (document != null && image != null) {
                    Text(document.name, style = MaterialTheme.typography.titleLarge)
                    Text("Page ${page} of ${image.pageCount}")
                    if (!following) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            TextButton(enabled = !busy && page > 1,
                                onClick = { runAction { show(document, page - 1) } }) { Text("Previous") }
                            TextButton(enabled = !busy && page < image.pageCount,
                                onClick = { runAction { show(document, page + 1) } }) { Text("Next") }
                            TextButton(enabled = !busy, onClick = {
                                selection = null
                                selectionId = null
                                rendered = null
                            }) { Text("Close PDF") }
                        }
                    }
                    if (current?.teacher == true) {
                        Button(enabled = !busy, onClick = {
                            runAction {
                                current.client.sendPage(current.client.activeSession(), document, page)
                                message = "Page sent to the classroom"
                            }
                        }) { Text("Present this page") }
                    }
                    Image(image.bitmap.asImageBitmap(), contentDescription = "${document.name}, page ${page}",
                        modifier = Modifier.fillMaxWidth().heightIn(max = 760.dp))
                } else {
                    Text(if (current == null) "Downloaded PDFs" else "Classroom PDFs",
                        style = MaterialTheme.typography.titleMedium)
                    val visible = if (current == null) saved else catalog
                    if (visible.isEmpty()) {
                        Text(if (current == null) "No PDFs downloaded." else "No documents have been shared.")
                    }
                    visible.forEach { row ->
                        Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color.White)) {
                            Column(Modifier.padding(12.dp)) {
                                Text(row.name, style = MaterialTheme.typography.titleSmall)
                                Text("Version ${row.version}")
                                TextButton(enabled = !busy && !following, onClick = {
                                    runAction {
                                        show(row, 1)
                                        message = if (current == null) "Viewing offline" else "Available offline"
                                    }
                                }) { Text(if (row in saved) "Open PDF" else "Download and open") }
                            }
                        }
                    }
                    if (current == null && saved.isNotEmpty()) {
                        TextButton(enabled = !busy, onClick = {
                            runAction {
                                cache.clearDownloads()
                                saved = emptyList()
                                message = "Downloads cleared"
                            }
                        }) { Text("Clear downloads") }
                    }
                }
            }
        }
    }
}
