package com.call4paper.app.data.messaging

import android.Manifest
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.call4paper.app.MainActivity
import com.call4paper.app.R
import com.call4paper.app.data.reminders.Night
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Shows the app's two notifications: every day the next deadlines, which the backend
 * sends to everybody, and every night the user's own bookmarks. Each takes the place of
 * the one before.
 */
@Singleton
class Notifier @Inject constructor(@ApplicationContext private val ctx: Context) {
    private val manager = NotificationManagerCompat.from(ctx)

    /** The user lets the app show notifications, in Android's settings. */
    val allowed: Boolean get() = manager.areNotificationsEnabled()

    /** A push that came while the app is open. Android shows the others itself. */
    fun showDaily(title: String, body: String, link: Uri?) = show(DAILY, title, body, link ?: Uri.parse(UPCOMING_LINK))

    fun showNight(night: Night) =
        show(BOOKMARKS, night.title, night.body, Uri.parse(night.conferenceId?.let { CONFERENCE_LINK + it } ?: BOOKMARKS_LINK))

    /** The channel is the tag too: the backend does the same. */
    private fun show(channel: String, title: String, body: String, link: Uri) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) return
        val intent = Intent(ctx, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK
            data = link
        }
        val open = PendingIntent.getActivity(ctx, 0, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        manager.notify(
            channel, 0,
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
        private const val DAILY = "daily"
        private const val BOOKMARKS = "bookmarks"

        /**
         * The backend names a channel in each push, and Android shows a push itself while
         * the app is closed, so the channels are made when the app starts.
         */
        fun createChannels(ctx: Context) = NotificationManagerCompat.from(ctx).run {
            createNotificationChannelsCompat(
                listOf(
                    channel(DAILY, "The next deadlines, every day", NotificationManagerCompat.IMPORTANCE_DEFAULT),
                    channel(BOOKMARKS, "Your bookmarks, every night", NotificationManagerCompat.IMPORTANCE_HIGH)
                )
            )
            // Those of older versions.
            for (old in listOf("deadline_change", "daily_digest", "conference")) deleteNotificationChannel(old)
        }

        private fun channel(id: String, name: String, importance: Int) =
            NotificationChannelCompat.Builder(id, importance).setName(name).build()
    }
}
