package com.call4paper.app.data.reminders

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.call4paper.app.data.conferences.ConferenceRepository
import com.call4paper.app.data.local.BookmarkDao
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.messaging.Notifier
import com.call4paper.app.di.AppScope
import dagger.hilt.EntryPoint
import dagger.hilt.InstallIn
import dagger.hilt.android.EntryPointAccessors
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "BookmarkReminder"

/** Android gives an alarm about ten seconds. */
private const val QUICK_WAIT_MS = 7_000L

/** A sleeping server needs a minute. */
private const val LONG_WAIT_MS = 120_000L

/**
 * The nightly notification about the bookmarks. The phone makes it itself, so it comes on
 * time and also without a connection.
 */
@Singleton
class BookmarkReminder @Inject constructor(
    @ApplicationContext private val ctx: Context,
    private val settings: Settings,
    private val bookmarks: BookmarkDao,
    private val conferences: ConferenceRepository,
    private val notifier: Notifier
) {
    /** Sets the alarm for the next night. Android forgets it at a restart, so every start of the app does this. */
    fun schedule() {
        val at = nextNight(LocalDateTime.now(), settings.lastNight).atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val alarm = PendingIntent.getBroadcast(
            ctx, 0, Intent(ctx, NightReceiver::class.java).setAction(NightReceiver.NIGHT_HAS_COME),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        ctx.getSystemService(AlarmManager::class.java).setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, alarm)
    }

    /** It is night: tells what the phone knows. When the server is too slow for that, a worker looks again. */
    suspend fun tell() {
        val today = LocalDate.now()
        val done = settings.lastNight == today
        settings.lastNight = today
        schedule()
        if (done || !wanted || bookmarks.conferences().isEmpty()) return
        val fresh = refresh(QUICK_WAIT_MS)
        show()
        if (!fresh) WorkManager.getInstance(ctx).enqueueUniqueWork(
            "reminders", ExistingWorkPolicy.REPLACE,
            OneTimeWorkRequestBuilder<LateRefresh>()
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()).build()
        )
    }

    /** The list came late: corrects tonight's notification if a deadline has moved, else stays quiet. */
    suspend fun correct() {
        if (!refresh(LONG_WAIT_MS) || LocalTime.now() < NIGHT) return // the next night will tell
        show(onlyNews = true)
    }

    private val wanted get() = settings.notificationsOn && notifier.allowed

    private suspend fun refresh(wait: Long): Boolean {
        withTimeoutOrNull(wait) { conferences.refresh(force = true).join() } ?: return false
        return conferences.sync.value.problem == null
    }

    private suspend fun show(onlyNews: Boolean = false) {
        if (!wanted) return
        val told = settings.toldDeadlines
        val night = nightOf(bookmarks.conferences(), told, LocalDate.now()) ?: return
        if (onlyNews && night.told == told) return
        notifier.showNight(night)
        settings.toldDeadlines = night.told
    }
}

/** Refreshes the list once there is a connection and the server is awake. */
class LateRefresh(ctx: Context, params: WorkerParameters) : CoroutineWorker(ctx, params) {
    override suspend fun doWork(): Result {
        needs(applicationContext).reminder().correct()
        return Result.success()
    }
}

/** Wakes the app at night. Also after a restart, an update or a changed clock, which only need a new alarm. */
class NightReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        val needs = needs(ctx)
        if (intent.action != NIGHT_HAS_COME) return needs.reminder().schedule()
        val pending = goAsync()
        needs.scope().launch {
            try {
                needs.reminder().tell()
            } catch (e: Exception) {
                Log.e(TAG, "nightly notification", e)
            } finally {
                pending.finish()
            }
        }
    }

    companion object {
        const val NIGHT_HAS_COME = "com.call4paper.app.NIGHT"
    }
}

@EntryPoint
@InstallIn(SingletonComponent::class)
interface ReminderNeeds {
    fun reminder(): BookmarkReminder
    @AppScope fun scope(): CoroutineScope
}

private fun needs(ctx: Context) = EntryPointAccessors.fromApplication(ctx.applicationContext, ReminderNeeds::class.java)
