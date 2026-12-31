package com.call4paper.app.navigation

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.call4paper.app.data.auth.Advice
import com.call4paper.app.data.auth.SessionManager
import com.call4paper.app.data.auth.SessionState
import com.call4paper.app.data.auth.adviceFor
import com.call4paper.app.data.bookmarks.BookmarkRepository
import com.call4paper.app.data.conferences.ConferenceRepository
import com.call4paper.app.data.conferences.SyncState
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.messaging.Notifier
import com.call4paper.app.data.network.NetworkMonitor
import com.call4paper.app.data.update.Release
import com.call4paper.app.data.update.UpdateChecker
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import retrofit2.HttpException
import javax.inject.Inject

/** Why the ways to sign in slide up: a guest tapped a bookmark, or it is time for the weekly reminder. */
enum class SignInReason { BOOKMARK, WEEKLY }

/** What every screen shares: the list, the bookmarks, who is signed in, and messages. */
@HiltViewModel
class AppViewModel @Inject constructor(
    private val sessions: SessionManager,
    private val repository: ConferenceRepository,
    private val bookmarks: BookmarkRepository,
    private val updates: UpdateChecker,
    private val settings: Settings,
    private val notifier: Notifier,
    network: NetworkMonitor
) : ViewModel() {
    private fun <T> Flow<T>.shown(first: T): StateFlow<T> = stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), first)

    val session: StateFlow<SessionState> = sessions.state
    val sync: StateFlow<SyncState> = repository.sync
    /** Null until the saved list has been read: the start screen stays until then. */
    val conferences: StateFlow<List<ConferenceEntity>?> =
        combine(repository.conferences, sync) { list, sync ->
            list.takeIf { it.isNotEmpty() || sync.updatedAt > 0 || sync.problem != null }
        }.shown(null)

    val bookmarked: StateFlow<Set<Int>> = bookmarks.ids.shown(emptySet())
    val bookmarksLoading: StateFlow<Boolean> = bookmarks.loading
    val update: StateFlow<Release?> = updates.available

    private val _messages = Channel<String>(Channel.BUFFERED)
    val messages: Flow<String> = _messages.receiveAsFlow()

    /** Emits when it is time to ask Android for the notification permission. */
    private val _permissionRequests = Channel<Unit>(Channel.CONFLATED)
    val permissionRequests: Flow<Unit> = _permissionRequests.receiveAsFlow()

    /** Android's question is on the screen. */
    private var askingForNotifications = false

    /** Null: a guest is not being asked to sign in. */
    var askingToSignIn by mutableStateOf<SignInReason?>(null)
        private set

    private val advice get() = adviceFor(session.value, settings.signInAskedAt, System.currentTimeMillis())

    /** The app was never opened before: it starts with the welcome screen. */
    val isNew: Boolean get() = advice == Advice.WELCOME

    /** Something the backend should know could not be sent. */
    private var bookmarksBehind = false

    init {
        viewModelScope.launch {
            sessions.state.collect { state ->
                if (state == SessionState.SIGNED_IN) {
                    askingToSignIn = null
                    syncBookmarks()
                } else bookmarks.clear()
            }
        }
        // Whoever has just signed in or out needs no advice for a week.
        viewModelScope.launch { sessions.state.drop(1).collect { asked() } }
        viewModelScope.launch {
            sessions.ended.collect { _messages.send("You were signed out. Sign in again to see your bookmarks.") }
        }
        viewModelScope.launch {
            network.available.collect {
                repository.refresh()
                if (bookmarksBehind) syncBookmarks()
            }
        }
        viewModelScope.launch {
            combine(sessions.state, bookmarks.ids) { state, ids -> state == SessionState.SIGNED_IN && ids.isNotEmpty() }
                .distinctUntilChanged().filter { it }.collect { askForNotifications(times = 2) }
        }
    }

    /**
     * Notifications are on by default, but Android wants the user's word: the app asks for it
     * at the first start, and after a "no" once more when there are bookmarks to remind of.
     * From then on only the switch asks.
     */
    fun askForNotifications(times: Int = 1) {
        if (askingForNotifications || settings.notificationAsks >= times || !settings.notificationsOn || notifier.allowed) return
        askingForNotifications = true
        settings.notificationAsks++
        _permissionRequests.trySend(Unit)
    }

    fun notificationsAnswered() {
        askingForNotifications = false
    }

    /** The app came to the front. */
    fun onStart() {
        repository.refresh()
        viewModelScope.launch { sessions.syncPush() }
        viewModelScope.launch { updates.check() }
        if (askingToSignIn == null && advice == Advice.WEEKLY) askingToSignIn = SignInReason.WEEKLY
    }

    /** The guest has been asked: the next reminder comes in a week. */
    fun asked() {
        settings.signInAskedAt = System.currentTimeMillis()
    }

    /** The user pulled the list down. */
    fun refresh() {
        repository.refresh(force = true)
        viewModelScope.launch { syncBookmarks() }
    }

    private suspend fun syncBookmarks() {
        bookmarksBehind = !bookmarks.sync()
    }

    fun bookmark(id: Int, on: Boolean) {
        val signedIn = session.value == SessionState.SIGNED_IN
        if (!signedIn) askToSignIn()
        viewModelScope.launch {
            if (!bookmarks.set(id, on) && signedIn) {

                bookmarksBehind = true
                _messages.send("Saved on this phone. It is sent when the server answers.")
            }
        }
    }

    /** [forget]: the guest does not want to sign in, so the bookmark they tapped is dropped. */
    fun closeSignIn(forget: Boolean) {
        askingToSignIn = null
        asked()
        if (forget) bookmarks.forgetUnsent()
    }

    fun askToSignIn() {
        askingToSignIn = SignInReason.BOOKMARK
    }

    fun say(message: String) {
        _messages.trySend(message)
    }

    fun closeUpdate(release: Release) = updates.dismiss(release)

    fun conference(id: Int): Flow<ConferenceEntity?> = repository.conference(id)

    /** For a conference that is not in the saved list. Returns why it cannot be shown, or null when it can. */
    suspend fun fetchOne(id: Int): String? = try {
        repository.fetchOne(id)
        null
    } catch (e: CancellationException) {
        throw e
    } catch (e: HttpException) {
        if (e.code() == 404) "This conference is no longer listed." else "The server has a problem. Try again in a minute."
    } catch (e: Exception) {
        "There is no connection."
    }
}
