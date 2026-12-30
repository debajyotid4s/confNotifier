package com.call4paper.app.data.reminders

import android.content.Context
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.call4paper.app.data.conferences.ConferenceRepository
import com.call4paper.app.data.conferences.daysLeftText
import com.call4paper.app.data.conferences.text
import com.call4paper.app.data.local.BookmarkDao
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.messaging.Notifier
import dagger.hilt.EntryPoint
import dagger.hilt.InstallIn
import dagger.hilt.android.EntryPointAccessors
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.withTimeoutOrNull
import java.time.LocalDate
import java.time.LocalTime
import java.util.concurrent.TimeUnit

/** Nobody is woken up by a deadline that is days away. */
private val DAYTIME = LocalTime.of(8, 0)..LocalTime.of(21, 0)

/** WorkManager stops a worker after ten minutes; a sleeping server needs one. */
private const val REFRESH_WAIT_MS = 120_000L

/**
 * Looks a few times a day for bookmarked deadlines to remind of. WorkManager keeps it
 * going after a restart of the phone. Each reminder is shown once.
 */
class ReminderWorker(ctx: Context, params: WorkerParameters) : CoroutineWorker(ctx, params) {
    @EntryPoint
    @InstallIn(SingletonComponent::class)
    interface Needs {
        fun settings(): Settings
        fun bookmarks(): BookmarkDao
        fun conferences(): ConferenceRepository
        fun notifier(): Notifier
    }

    override suspend fun doWork(): Result {
        val needs = EntryPointAccessors.fromApplication(applicationContext, Needs::class.java)
        val settings = needs.settings()
        if (!settings.notificationsOn || !needs.notifier().allowed || LocalTime.now() !in DAYTIME) return Result.success()

        val today = LocalDate.now()
        suspend fun due() = dueReminders(needs.bookmarks().conferences(), settings.sentReminders, today)
        if (due().isEmpty()) return Result.success()
        // A deadline may have been extended since the list was saved.
        withTimeoutOrNull(REFRESH_WAIT_MS) { needs.conferences().refresh().join() }
        for (reminder in due()) {
            needs.notifier().show(
                conferenceId = reminder.conference.id,
                title = "${reminder.deadline.type.label}: ${daysLeftText(reminder.daysLeft).lowercase()}",
                body = "${reminder.conference.title}, ${reminder.deadline.date.text()}"
            )
            settings.sentReminders = settings.sentReminders.stillNeeded(today) + reminder.key
        }
        return Result.success()
    }

    companion object {
        fun schedule(ctx: Context) {
            WorkManager.getInstance(ctx).enqueueUniquePeriodicWork(
                "reminders",
                ExistingPeriodicWorkPolicy.KEEP,
                PeriodicWorkRequestBuilder<ReminderWorker>(4, TimeUnit.HOURS).build()
            )
        }
    }
}
