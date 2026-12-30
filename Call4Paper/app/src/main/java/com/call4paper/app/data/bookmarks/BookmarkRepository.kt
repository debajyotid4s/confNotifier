package com.call4paper.app.data.bookmarks

import android.util.Log
import com.call4paper.app.data.auth.SessionManager
import com.call4paper.app.data.auth.SessionState
import com.call4paper.app.data.local.BookmarkDao
import com.call4paper.app.data.local.BookmarkEntity
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.remote.ApiService
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import retrofit2.HttpException
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "BookmarkRepository"

/** The changes in [unsent] ("+12", "-7") made to [ids]. */
fun applyUnsent(ids: Set<Int>, unsent: Set<String>): Set<Int> {
    val (added, removed) = unsent.partition { it.startsWith("+") }
    return ids + added.map { it.drop(1).toInt() } - removed.map { it.drop(1).toInt() }.toSet()
}

/**
 * The user's bookmarks. A tap counts at once on the phone; the change is kept until the
 * backend has it, so it survives a dead network, a sleeping server, and a sign-in that
 * has to wait for the verification email.
 */
@Singleton
class BookmarkRepository @Inject constructor(
    private val api: ApiService,
    private val dao: BookmarkDao,
    private val settings: Settings,
    private val session: SessionManager
) {
    private val sending = Mutex()

    val ids: Flow<Set<Int>> = dao.observeIds().map { it.toSet() }

    private val _loading = MutableStateFlow(false)
    val loading: StateFlow<Boolean> = _loading.asStateFlow()

    /** Bookmarks or un-bookmarks [id]. For a guest it waits for the sign-in. False when it is not sent yet. */
    suspend fun set(id: Int, on: Boolean): Boolean {
        note(id, on)
        if (session.state.value != SessionState.SIGNED_IN) return false
        if (on) dao.add(listOf(BookmarkEntity(id))) else dao.remove(id)
        return attempt { send() }
    }

    @Synchronized
    private fun note(id: Int, on: Boolean) {
        settings.unsentBookmarks = settings.unsentBookmarks - "+$id" - "-$id" + (if (on) "+$id" else "-$id")
    }

    @Synchronized
    private fun forget(change: String) {
        settings.unsentBookmarks -= change
    }

    /** Sends what is waiting, then takes over the backend's list. False when that failed. */
    suspend fun sync(): Boolean {
        if (session.state.value != SessionState.SIGNED_IN) return true
        _loading.value = true
        val done = attempt {
            // First, so what a guest tapped shows right after the sign-in.
            dao.add(applyUnsent(emptySet(), settings.unsentBookmarks).map(::BookmarkEntity))
            send()
            val saved = api.getBookmarks().map { it.id }.toSet()
            if (session.state.value == SessionState.SIGNED_IN) dao.replaceAll(applyUnsent(saved, settings.unsentBookmarks))
        }
        _loading.value = false
        return done
    }

    private suspend fun send() = sending.withLock {
        for (change in settings.unsentBookmarks) {
            val id = change.drop(1).toInt()
            try {
                if (change.startsWith("+")) api.addBookmark(id) else api.removeBookmark(id)
            } catch (e: HttpException) {
                if (e.code() != 404) throw e // 404: the conference was removed meanwhile
            }
            forget(change)
        }
    }

    /** The guest does not want to sign in after all. */
    fun forgetUnsent() {
        settings.unsentBookmarks = emptySet()
    }

    /** After a sign-out. */
    suspend fun clear() = dao.clear()

    private suspend fun attempt(block: suspend () -> Unit): Boolean = try {
        block()
        true
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Log.w(TAG, "bookmarks not in step with the backend", e)
        false
    }
}
