package org.classroomstudio.feasibility

import android.app.Service
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.pdf.PdfRenderer
import android.os.Bundle
import android.os.Handler
import android.os.HandlerThread
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.ParcelFileDescriptor
import android.os.SharedMemory
import android.system.OsConstants
import androidx.core.graphics.createBitmap
import java.io.File
import java.io.IOException
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout

class PdfPageService : Service() {
    private lateinit var worker: HandlerThread
    private lateinit var endpoint: Messenger

    override fun onCreate() {
        super.onCreate()
        worker = HandlerThread("isolated-pdf").apply { start() }
        endpoint = Messenger(Handler(worker.looper) { message ->
            reply(message)
            true
        })
    }

    override fun onBind(intent: Intent?): IBinder = endpoint.binder

    override fun onDestroy() {
        worker.quitSafely()
        super.onDestroy()
    }

    @Suppress("DEPRECATION")
    private fun reply(request: Message) {
        val response = Message.obtain()
        val descriptor = request.data.getParcelable<ParcelFileDescriptor>("file")
        var memory: SharedMemory? = null
        try {
            checkNotNull(descriptor)
            descriptor.use {
                val owned = ParcelFileDescriptor.dup(it.fileDescriptor)
                val renderer = try { PdfRenderer(owned) } catch (error: Exception) {
                    owned.close()
                    throw error
                }
                renderer.use { pdf ->
                    val index = request.data.getInt("page") - 1
                    if (index !in 0 until pdf.pageCount) throw IOException("Invalid PDF page.")
                    pdf.openPage(index).use { page ->
                        val scale = minOf(1200f / page.width, 1440f / page.height)
                        val width = (page.width * scale).toInt().coerceIn(1, 1200)
                        val height = (page.height * scale).toInt().coerceIn(1, 1440)
                        val bitmap = createBitmap(width, height)
                        try {
                            bitmap.eraseColor(Color.WHITE)
                            page.render(bitmap, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                            val pixels = SharedMemory.create("pdf-page", bitmap.byteCount)
                            memory = pixels
                            val buffer = pixels.mapReadWrite()
                            try { bitmap.copyPixelsToBuffer(buffer) } finally { SharedMemory.unmap(buffer) }
                            check(pixels.setProtect(OsConstants.PROT_READ))
                            response.data = Bundle().apply {
                                putInt("width", width)
                                putInt("height", height)
                                putInt("count", pdf.pageCount)
                                putParcelable("pixels", pixels)
                            }
                        } finally {
                            bitmap.recycle()
                        }
                    }
                }
            }
        } catch (_: Exception) {
            response.data = Bundle().apply { putBoolean("error", true) }
        }
        try {
            request.replyTo.send(response)
        } catch (_: Exception) {
            // The viewer may have closed while rendering.
        } finally {
            memory?.close()
        }
    }
}

data class RenderedPdfPage(val bitmap: Bitmap, val pageCount: Int)

@Suppress("DEPRECATION")
suspend fun renderPdfPage(context: Context, file: File, page: Int): RenderedPdfPage =
    withContext(Dispatchers.Main.immediate) {
        withTimeout(8_000) {
            suspendCancellableCoroutine { pending ->
                val main = Handler(Looper.getMainLooper())
                var bound = false
                lateinit var connection: ServiceConnection
                fun unbind() {
                    if (bound) {
                        bound = false
                        context.unbindService(connection)
                    }
                }
                fun fail() {
                    unbind()
                    if (pending.isActive) pending.resumeWithException(IOException("This PDF page could not be opened."))
                }
                val responses = Messenger(Handler(Looper.getMainLooper()) { message ->
                    val memory = message.data.getParcelable<SharedMemory>("pixels")
                    try {
                        if (pending.isActive) {
                            checkNotNull(memory)
                            val width = message.data.getInt("width")
                            val height = message.data.getInt("height")
                            check(width in 1..1200 && height in 1..1440)
                            val bitmap = createBitmap(width, height)
                            val pixels = memory.mapReadOnly()
                            try { bitmap.copyPixelsFromBuffer(pixels) } finally { SharedMemory.unmap(pixels) }
                            pending.resume(RenderedPdfPage(bitmap, message.data.getInt("count")))
                        }
                    } catch (_: Exception) {
                        fail()
                    } finally {
                        memory?.close()
                        unbind()
                    }
                    true
                })
                connection = object : ServiceConnection {
                    override fun onServiceConnected(name: ComponentName, service: IBinder) {
                        try {
                            ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY).use { descriptor ->
                                val request = Message.obtain().apply {
                                    replyTo = responses
                                    data = Bundle().apply {
                                        putParcelable("file", descriptor)
                                        putInt("page", page)
                                    }
                                }
                                Messenger(service).send(request)
                            }
                        } catch (_: Exception) {
                            fail()
                        }
                    }

                    override fun onServiceDisconnected(name: ComponentName) = fail()
                    override fun onBindingDied(name: ComponentName) = fail()
                    override fun onNullBinding(name: ComponentName) = fail()
                }
                bound = context.bindService(Intent(context, PdfPageService::class.java), connection, Context.BIND_AUTO_CREATE)
                if (!bound) fail()
                pending.invokeOnCancellation { main.post { unbind() } }
            }
        }
    }
