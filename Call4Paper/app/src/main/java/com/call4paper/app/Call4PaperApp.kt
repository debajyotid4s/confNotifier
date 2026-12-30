package com.call4paper.app

import android.app.Application
import com.call4paper.app.data.local.TokenManager
import com.call4paper.app.data.messaging.Notifier
import com.call4paper.app.data.reminders.ReminderWorker
import com.call4paper.app.di.AppScope
import dagger.hilt.android.HiltAndroidApp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltAndroidApp
class Call4PaperApp : Application() {
    @Inject lateinit var tokens: TokenManager
    @Inject @AppScope lateinit var scope: CoroutineScope

    override fun onCreate() {
        super.onCreate()
        Notifier.createChannels(this)
        ReminderWorker.schedule(this)
        scope.launch { tokens.dropOldStorage() }
    }
}
