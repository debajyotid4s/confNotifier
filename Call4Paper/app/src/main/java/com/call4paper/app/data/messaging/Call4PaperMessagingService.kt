package com.call4paper.app.data.messaging

import com.call4paper.app.data.auth.SessionManager
import com.call4paper.app.data.auth.SessionState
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

    // Not tied to the service, which Android may destroy before the request is done.
    @Inject @AppScope lateinit var scope: CoroutineScope

    /** Firebase replaced this phone's token. A guest has none registered; signing in does it. */
    override fun onNewToken(token: String) {
        if (session.state.value == SessionState.SIGNED_IN) scope.launch { push.register() }
    }

    /** Called while the app is open; otherwise Android shows the push itself. */
    override fun onMessageReceived(msg: RemoteMessage) {
        val body = msg.notification?.body ?: msg.data["body"] ?: return
        notifier.show(
            conferenceId = msg.data["conference_id"]?.toIntOrNull(),
            title = msg.notification?.title ?: msg.data["title"] ?: "Call4Paper",
            body = body,
            channel = Notifier.channelFor(msg.data["type"])
        )
    }
}
