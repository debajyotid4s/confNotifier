package com.call4paper.app

import android.app.Application
import com.call4paper.app.data.local.TokenManager
import com.call4paper.app.data.messaging.Notifier
import com.call4paper.app.data.reminders.BookmarkReminder
import com.call4paper.app.di.AppScope
import dagger.hilt.android.HiltAndroidApp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltAndroidApp
class Call4PaperApp : Application() {
    @Inject lateinit var tokens: TokenManager
    @Inject lateinit var reminder: dagger.Lazy<BookmarkReminder>
    @Inject @AppScope lateinit var scope: CoroutineScope

    override fun onCreate() {
        super.onCreate()
        Notifier.createChannels(this)
        // Not on the main thread: these open the settings, the database and the Keystore.
        scope.launch { reminder.get().schedule() }
        scope.launch { tokens.dropOldStorage() }
    }
}
