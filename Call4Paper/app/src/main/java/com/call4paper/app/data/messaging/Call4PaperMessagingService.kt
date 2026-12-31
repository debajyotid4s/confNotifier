package com.call4paper.app.data.messaging

import com.call4paper.app.BuildConfig
import com.call4paper.app.data.auth.SessionManager
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.update.announcedRelease
import com.call4paper.app.di.AppScope
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import dagger.hilt.android.AndroidEntryPoint
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import javax.inject.Inject

@AndroidEntryPoint
class Call4PaperMessagingService : FirebaseMessagingService() {
    @Inject lateinit var session: SessionManager
    @Inject lateinit var push: PushRegistrar
    @Inject lateinit var notifier: Notifier
    @Inject lateinit var settings: Settings

    // Not tied to the service, which Android may destroy before the request is done.
    @Inject @AppScope lateinit var scope: CoroutineScope

    /** Firebase replaced this phone's token. */
    override fun onNewToken(token: String) {
        push.startOver()
        scope.launch { session.syncPush() }
    }

    /**
     * Called for the daily push while the app is open, otherwise Android shows it itself; and
     * always for the news of a new version.
     */
    override fun onMessageReceived(msg: RemoteMessage) {
        if (!settings.notificationsOn) return // turned off, but not yet known to the sender
        if (msg.data["type"] == "update") {
            announcedRelease(msg.data, BuildConfig.VERSION_NAME)?.let(notifier::showUpdate)
            return
        }
        val body = msg.notification?.body ?: return
        notifier.showDaily(msg.notification?.title ?: "Call4Paper", body, pushLink(msg.data["conference_id"], msg.data["screen"]))
    }
}
