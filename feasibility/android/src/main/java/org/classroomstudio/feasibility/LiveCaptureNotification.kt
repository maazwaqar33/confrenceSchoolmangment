package org.classroomstudio.feasibility

import android.app.Activity
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import androidx.core.app.NotificationCompat

internal const val LIVE_SCREEN_NOTIFICATION_ID = 62

internal fun Activity.liveCaptureNotification(): Notification {
    val channel = "classroom-live-screen"
    val manager = requireNotNull(getSystemService(NotificationManager::class.java))
    manager.createNotificationChannel(NotificationChannel(channel, "Classroom screen sharing", NotificationManager.IMPORTANCE_LOW))
    val show = PendingIntent.getActivity(this, 62, Intent(this, javaClass).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    return NotificationCompat.Builder(this, channel)
        .setSmallIcon(R.drawable.ic_classroom)
        .setContentTitle("Classroom screen sharing")
        .setContentText("Open Classroom Studio to view or stop sharing.")
        .setContentIntent(show)
        .setOngoing(true)
        .build()
}
