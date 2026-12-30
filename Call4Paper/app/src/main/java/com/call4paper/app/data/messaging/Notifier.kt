package com.call4paper.app.data.messaging

import android.Manifest
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.call4paper.app.MainActivity
import com.call4paper.app.R
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton

/** Shows the app's notifications. */
@Singleton
class Notifier @Inject constructor(@ApplicationContext private val ctx: Context) {
    private val manager = NotificationManagerCompat.from(ctx)

    /** The user lets the app show notifications, in Android's settings. */
    val allowed: Boolean get() = manager.areNotificationsEnabled()

    /** A tap opens the conference, else the list of upcoming ones. */
    fun show(conferenceId: Int?, title: String, body: String, channel: String = DEADLINES) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) return
        val id = conferenceId ?: 0
        val intent = Intent(ctx, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK
            data = pushLink(conferenceId?.toString(), "upcoming")
        }
        val open = PendingIntent.getActivity(ctx, id, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        manager.notify(
            id,
            NotificationCompat.Builder(ctx, channel)
                .setSmallIcon(R.drawable.ic_notification)
                .setColor(ContextCompat.getColor(ctx, R.color.accent))
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(NotificationCompat.BigTextStyle().bigText(body))
                .setContentIntent(open)
                .setAutoCancel(true)
                .build()
        )
    }

    companion object {
        private const val DEADLINES = "deadline_change"
        private const val DIGEST = "daily_digest"
        private const val CONFERENCES = "conference"

        /**
         * The backend names a channel in each push, and Android shows a push itself while
         * the app is closed, so the channels are made when the app starts.
         */
        fun createChannels(ctx: Context) = NotificationManagerCompat.from(ctx).createNotificationChannelsCompat(
            listOf(
                channel(DEADLINES, "Bookmarked deadlines", NotificationManagerCompat.IMPORTANCE_HIGH),
                channel(DIGEST, "Daily digest", NotificationManagerCompat.IMPORTANCE_LOW),
                channel(CONFERENCES, "Conferences", NotificationManagerCompat.IMPORTANCE_DEFAULT)
            )
        )

        private fun channel(id: String, name: String, importance: Int) =
            NotificationChannelCompat.Builder(id, importance).setName(name).build()

        /** The channel for the `type` field of a push. */
        fun channelFor(type: String?): String = when (type) {
            "deadline_change" -> DEADLINES
            "daily_digest", "reminder" -> DIGEST
            else -> CONFERENCES
        }
    }
}
