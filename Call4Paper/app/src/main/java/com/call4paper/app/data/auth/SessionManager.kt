package com.call4paper.app.data.auth

import android.os.Build
import android.util.Log
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.local.TokenManager
import com.call4paper.app.data.messaging.PushRegistrar
import com.call4paper.app.data.remote.ApiService
import com.call4paper.app.data.remote.AuthRequest
import com.call4paper.app.di.AppScope
import com.google.firebase.auth.FirebaseAuthInvalidUserException
import com.google.firebase.auth.FirebaseUser
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import retrofit2.HttpException
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "SessionManager"

/** How long signing out waits for the backend before going on without it. */
private const val LOGOUT_WAIT_MS = 10_000L

/** The answers of the backend that mean "this account cannot sign in", not "try again". */
private val REFUSED = setOf(401, 403, 409)

enum class SessionState { GUEST, UNVERIFIED, SIGNED_IN }

/**
 * Who uses the app. Firebase remembers the user on the phone, so the app knows at once,
 * without the network. The backend's own token lasts a week and is fetched and renewed
 * here when a request needs it, without asking the user again.
 */
@Singleton
class SessionManager @Inject constructor(
    private val auth: AuthRepository,
    private val tokens: TokenManager,
    private val push: PushRegistrar,
    private val settings: Settings,
    // Lazy: the HTTP client behind the API uses this class to get the token.
    private val api: dagger.Lazy<ApiService>,
    @AppScope private val scope: CoroutineScope
) {
    private val renewing = Mutex()
    private val _state = MutableStateFlow(read())
    val state: StateFlow<SessionState> = _state.asStateFlow()

    private val _username = MutableStateFlow(settings.username)

    /** The name of the account. Null for a guest, and until the backend has told it. */
    val username: StateFlow<String?> = _username.asStateFlow()

    private val _ended = MutableSharedFlow<Unit>(extraBufferCapacity = 1, onBufferOverflow = BufferOverflow.DROP_OLDEST)

    /** Emits when the session was ended by somebody else: a password reset, a deleted account. */
    val ended: SharedFlow<Unit> = _ended.asSharedFlow()

    private fun read(): SessionState {
        val user = auth.currentUser
        return when {
            user == null -> SessionState.GUEST
            user.isEmailVerified -> SessionState.SIGNED_IN
            else -> SessionState.UNVERIFIED
        }
    }

    /** Looks again after a sign-in, a sign-up or a verified address. */
    fun refresh() {
        val before = _state.value
        _state.value = read()
        if (_state.value == SessionState.SIGNED_IN && before != SessionState.SIGNED_IN) {
            scope.launch { syncPush() }
        }
    }

    private fun keepName(name: String?) {
        settings.username = name
        _username.value = name
    }

    /** Every sign-in brings the name along. This asks for it when the last one did not keep it. */
    suspend fun loadName() {
        if (_state.value != SessionState.SIGNED_IN || _username.value != null) return
        try {
            val name = api.get().getMe().username
            if (_state.value == SessionState.SIGNED_IN) keepName(name)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.w(TAG, "name not loaded", e)
        }
    }

    /** At every start of the app, and after the notification switch was used. */
    suspend fun syncPush() = push.sync(signedIn = _state.value == SessionState.SIGNED_IN)

    /**
     * A new backend token instead of [refused] (null: there is none yet), or null when it
     * cannot be had now. The session ends only when Firebase or the backend says so, never
     * because the network is down.
     */
    suspend fun renew(refused: String?): String? {
        renewing.withLock {
            val current = tokens.currentToken
            if (current != refused) return current // another request was faster, or signed out
            val user = auth.currentUser?.takeIf { it.isEmailVerified } ?: return null
            try {
                return exchange(user)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Log.w(TAG, "renew failed", e)
                val over = e is FirebaseAuthInvalidUserException || (e is HttpException && e.code() in REFUSED)
                if (!over) return null
            }
        }
        clear()
        _ended.tryEmit(Unit)
        return null
    }

    private suspend fun exchange(user: FirebaseUser): String? {
        val response = api.get().login(
            AuthRequest(
                provider = "firebase",
                id_token = auth.freshIdToken(user),
                phone_model = "${Build.MANUFACTURER} ${Build.MODEL}".trim(),
                device_info = "Android ${Build.VERSION.RELEASE} (${Build.DEVICE})"
            )
        )
        if (auth.currentUser == null) return null // signed out while the backend answered
        tokens.save(response.token)
        keepName(response.user.username)
        return response.token
    }

    /** Signs out everywhere: on the backend when it answers in time, and always here. */
    suspend fun close() {
        if (tokens.currentToken != null) try {
            withTimeoutOrNull(LOGOUT_WAIT_MS) {
                api.get().logout(push.currentToken()?.let { mapOf("fcm_token" to it) } ?: emptyMap())
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.w(TAG, "logout failed on the backend", e)
        }
        settings.unsentBookmarks = emptySet()
        clear()
    }

    /** Deletes the account and everything stored about it, on the backend and here. */
    suspend fun deleteAccount() {
        api.get().deleteMe()
        settings.unsentBookmarks = emptySet()
        clear()
    }

    /** Forgets the user on this phone. Push comes last: it may make Firebase issue a new
     *  push token, which must not find a session to register with. */
    suspend fun clear() {
        auth.signOut()
        tokens.clear()
        keepName(null)
        _state.value = SessionState.GUEST
        push.forget()
        scope.launch { syncPush() } // a guest keeps the daily summary
    }
}
