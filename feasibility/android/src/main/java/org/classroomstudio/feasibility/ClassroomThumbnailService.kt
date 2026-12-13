package org.classroomstudio.feasibility

import android.app.Activity
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.PixelFormat
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.media.ImageReader
import android.media.projection.MediaProjection
import android.media.projection.MediaProjectionManager
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.SystemClock
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.IntentCompat
import androidx.core.graphics.createBitmap
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.Dispatcher
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject

internal class ClassroomThumbnailService : Service() {
    private val scope = CoroutineScope(Dispatchers.Main.immediate + SupervisorJob())
    private val handler = Handler(Looper.getMainLooper())
    private val client = OkHttpClient.Builder().followRedirects(false).followSslRedirects(false)
        .callTimeout(4, TimeUnit.SECONDS).build()
    private var projection: MediaProjection? = null
    private var display: VirtualDisplay? = null
    private var reader: ImageReader? = null
    private val projectionCallback = object : MediaProjection.Callback() {
        override fun onStop() { stopSelf() }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == STOP) {
            stopSelf()
            return START_NOT_STICKY
        }
        if (projection != null) return START_NOT_STICKY
        val grant = intent?.let { IntentCompat.getParcelableExtra(it, CONSENT, Intent::class.java) }
        val endpoint = intent?.getStringExtra(ENDPOINT)
        val token = intent?.getStringExtra(DEVICE_TOKEN)
        if (grant == null || endpoint == null || token == null) {
            stopSelf()
            return START_NOT_STICKY
        }
        try {
            showNotification()
            val manager = requireNotNull(getSystemService(MediaProjectionManager::class.java))
            val capture = requireNotNull(manager.getMediaProjection(Activity.RESULT_OK, grant))
            projection = capture
            capture.registerCallback(projectionCallback, handler)
            reader = ImageReader.newInstance(WIDTH, HEIGHT, PixelFormat.RGBA_8888, 2)
            // Keep the surface detached between samples to avoid continuously rendering a preview.
            display = requireNotNull(capture.createVirtualDisplay(
                "Classroom thumbnail", WIDTH, HEIGHT, resources.configuration.densityDpi,
                DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR, null, null, handler,
            ))
            mutableStatus.value = ThumbnailStatus(true, "Starting classroom thumbnails…")
            scope.launch { share(endpoint, token) }
        } catch (_: IllegalStateException) {
            finishWith("Android could not start thumbnail sharing.")
        } catch (_: SecurityException) {
            finishWith("Android did not allow screen capture.")
        } catch (_: IllegalArgumentException) {
            finishWith("Android could not start thumbnail sharing.")
        }
        return START_NOT_STICKY
    }

    private fun showNotification() {
        val manager = requireNotNull(getSystemService(NotificationManager::class.java))
        manager.createNotificationChannel(NotificationChannel(CHANNEL, "Classroom thumbnails", NotificationManager.IMPORTANCE_LOW))
        val stop = PendingIntent.getService(this, 0, Intent(this, javaClass).setAction(STOP), PendingIntent.FLAG_IMMUTABLE)
        val notification = NotificationCompat.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_classroom).setContentTitle("Classroom screen thumbnails")
            .setContentText("Your teacher can see previews. Use Stop sharing to end capture.")
            .setOngoing(true).addAction(R.drawable.ic_classroom, "Stop sharing", stop).build()
        ServiceCompat.startForeground(this, 61, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION)
    }

    private suspend fun share(endpoint: String, token: String) {
        val request = Request.Builder().url(endpoint).header("Authorization", "Bearer $token").build()
        var lease: String? = null
        var failure = "Thumbnail sharing stopped."
        try {
            lease = withContext(Dispatchers.IO) {
                client.newCall(request.newBuilder().post(ByteArray(0).toRequestBody()).build()).execute().use { response ->
                    if (response.code != 201) null else JSONObject(requireNotNull(response.body).string()).getString("lease")
                }
            }
            if (lease == null) {
                failure = "The device or active class could not be authorized."
                return
            }
            val upload = request.newBuilder().header("X-Preview-Lease", lease).build()
            while (scope.isActive) {
                val start = SystemClock.elapsedRealtime()
                val frame = sample()
                if (frame == null) {
                    failure = "Android stopped delivering screen previews."
                    return
                }
                val status = withContext(Dispatchers.IO) {
                    val bytes = try { compress(frame) } finally { frame.recycle() }
                    if (bytes == null) return@withContext 413
                    val put = upload.newBuilder().put(bytes.toRequestBody("image/jpeg".toMediaType())).build()
                    client.newCall(put).execute().use { it.code }
                }
                if (status != 204) {
                    failure = "The class or device no longer allows thumbnails."
                    return
                }
                mutableStatus.value = ThumbnailStatus(true, "Sharing thumbnails with the assigned teacher.")
                delay((5_000 - (SystemClock.elapsedRealtime() - start)).coerceAtLeast(0))
            }
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: IOException) {
            failure = "Connection lost. Thumbnail sharing stopped."
        } catch (_: Exception) {
            failure = "Thumbnail sharing could not continue."
        } finally {
            finishWith(failure)
            if (lease != null) withContext(NonCancellable + Dispatchers.IO) {
                try {
                    val stop = request.newBuilder().header("X-Preview-Lease", lease).delete().build()
                    // Projection teardown cancels uploads through the original dispatcher.
                    client.newBuilder().dispatcher(Dispatcher()).build().newCall(stop).execute().close()
                } catch (_: IOException) {
                    // The server discards the preview when the short lease expires.
                }
                client.connectionPool.evictAll()
            }
        }
    }

    private suspend fun sample(): Bitmap? {
        val source = reader ?: return null
        val target = display ?: return null
        return try {
            withTimeoutOrNull(2_500) {
                suspendCancellableCoroutine { result ->
                    source.setOnImageAvailableListener({ input ->
                        input.acquireLatestImage()?.use { image ->
                            if (!result.isActive) return@use
                            val plane = image.planes[0]
                            val padded = createBitmap(plane.rowStride / plane.pixelStride, HEIGHT)
                            padded.copyPixelsFromBuffer(plane.buffer)
                            val frame = Bitmap.createBitmap(padded, 0, 0, WIDTH, HEIGHT)
                            if (frame !== padded) padded.recycle()
                            result.resume(frame)
                        }
                    }, handler)
                    target.surface = source.surface
                }
            }
        } finally {
            // onDestroy can release the resources before a cancelled coroutine resumes.
            if (reader === source) source.setOnImageAvailableListener(null, null)
            if (display === target) target.surface = null
        }
    }

    private fun compress(frame: Bitmap): ByteArray? {
        val output = ByteArrayOutputStream(15 * 1024)
        for (quality in listOf(65, 45, 30, 15)) {
            output.reset()
            if (frame.compress(Bitmap.CompressFormat.JPEG, quality, output) && output.size() <= 15 * 1024) {
                return output.toByteArray()
            }
        }
        return null
    }

    private fun finishWith(message: String) {
        mutableStatus.value = ThumbnailStatus(false, message)
        stopSelf()
    }

    override fun onDestroy() {
        mutableStatus.value = mutableStatus.value.copy(active = false)
        scope.cancel()
        client.dispatcher.cancelAll()
        display?.release()
        display = null
        reader?.close()
        reader = null
        projection?.unregisterCallback(projectionCallback)
        projection?.stop()
        projection = null
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        super.onDestroy()
    }

    companion object {
        const val CONSENT = "consent"
        const val ENDPOINT = "endpoint"
        const val DEVICE_TOKEN = "device_token"
        private const val STOP = "stop-thumbnails"
        private const val CHANNEL = "classroom-thumbnails"
        private const val WIDTH = 320
        private const val HEIGHT = 180
        private val mutableStatus = MutableStateFlow(ThumbnailStatus(false, ""))
        val status = mutableStatus.asStateFlow()
    }
}

internal data class ThumbnailStatus(val active: Boolean, val message: String)
