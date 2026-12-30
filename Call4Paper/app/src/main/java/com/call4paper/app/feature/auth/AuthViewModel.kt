package com.call4paper.app.feature.auth

import android.content.Context
import android.util.Log
import androidx.credentials.exceptions.GetCredentialException
import androidx.credentials.exceptions.NoCredentialException
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.call4paper.app.data.auth.AuthRepository
import com.call4paper.app.data.auth.SessionManager
import com.google.firebase.FirebaseNetworkException
import com.google.firebase.FirebaseTooManyRequestsException
import com.google.firebase.auth.FirebaseAuthInvalidCredentialsException
import com.google.firebase.auth.FirebaseAuthInvalidUserException
import com.google.firebase.auth.FirebaseAuthUserCollisionException
import com.google.firebase.auth.FirebaseAuthWeakPasswordException
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

private const val TAG = "AuthViewModel"

/** For new accounts only: an old account may have a shorter password and must get in. */
const val MIN_PASSWORD = 8
private const val MAIL_WAIT_SECONDS = 60
private val EMAIL = Regex("""[^@\s]+@[^@\s]+\.[^@\s]+""")

data class AuthUiState(
    val newAccount: Boolean = false,
    val email: String = "",
    val password: String = "",
    val repeated: String = "",
    val busy: Boolean = false,
    val error: String? = null,
    val info: String? = null,
    /** The address that still has to be confirmed. */
    val verifying: String? = null,
    /** Seconds until another email can be sent. */
    val wait: Int = 0
)

/**
 * Every way of signing in. It ends when [SessionManager.state] says SIGNED_IN; the
 * screens watch that, not this class.
 */
@HiltViewModel
class AuthViewModel @Inject constructor(
    private val repo: AuthRepository,
    private val session: SessionManager
) : ViewModel() {
    private val _state = MutableStateFlow(AuthUiState(verifying = unverified()))
    val state: StateFlow<AuthUiState> = _state.asStateFlow()
    private var countdown: Job? = null

    private fun unverified(): String? = repo.currentUser?.takeIf { !it.isEmailVerified }?.email

    fun onEmail(value: String) = _state.update { it.copy(email = value, error = null, info = null) }
    fun onPassword(value: String) = _state.update { it.copy(password = value, error = null) }
    fun onRepeated(value: String) = _state.update { it.copy(repeated = value, error = null) }

    /** Changes between signing in and signing up. The address stays. */
    fun switchTo(newAccount: Boolean) =
        _state.update { it.copy(newAccount = newAccount, password = "", repeated = "", error = null, info = null) }

    private fun mistake(): String? = _state.value.run {
        when {
            !EMAIL.matches(email.trim()) -> "Enter a valid email address"
            password.isEmpty() -> "Enter your password"
            newAccount && password.length < MIN_PASSWORD -> "Use at least $MIN_PASSWORD characters for the password"
            newAccount && password != repeated -> "The passwords are not the same"
            else -> null
        }
    }

    /** One step at a time: a second tap while the first one runs does nothing. */
    private fun run(step: suspend () -> Unit) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true, error = null, info = null) }
        viewModelScope.launch {
            try {
                step()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Log.w(TAG, "sign-in step failed", e)
                _state.update { it.copy(error = explain(e)) }
            } finally {
                _state.update { it.copy(busy = false) }
            }
        }
    }

    /** After Firebase accepted the user: in, or first confirm the address. */
    private fun entered(info: String) {
        _state.update { it.copy(password = "", repeated = "", verifying = unverified(), info = if (unverified() == null) null else info) }
        session.refresh()
    }

    fun submit() {
        mistake()?.let { text -> _state.update { it.copy(error = text) }; return }
        val (newAccount, email, password) = _state.value
        run {
            if (newAccount) signUp(email, password) else {
                repo.signIn(email, password)
                entered("This address is not confirmed yet.")
            }
        }
    }

    private suspend fun signUp(email: String, password: String) {
        val mailed = try {
            repo.signUp(email, password)
        } catch (e: FirebaseAuthUserCollisionException) {
            _state.update {
                it.copy(newAccount = false, password = "", repeated = "", info = "This address already has an account. Sign in with its password, or with Google.")
            }
            return
        }
        entered(if (mailed) "" else "The email could not be sent. Try again in a minute.")
        if (mailed) startWait()
    }

    /** [activity] is the activity on screen, which Google's dialog needs. */
    fun signInWithGoogle(activity: Context) = run {
        getGoogleIdToken(activity)?.let {
            repo.signInWithGoogle(it)
            entered("")
        }
    }

    /** [quiet]: the app came back to the front, perhaps from the mail app; the user did not ask. */
    fun checkVerified(quiet: Boolean = false) {
        if (_state.value.verifying == null || (quiet && _state.value.busy)) return
        if (quiet) viewModelScope.launch {
            try {
                if (repo.reloadAndCheckVerified()) entered("")
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Log.i(TAG, "quiet check failed", e)
            }
        } else run {
            if (repo.reloadAndCheckVerified()) entered("")
            else _state.update { it.copy(error = "Not confirmed yet. Open the link in the email, then try again.") }
        }
    }

    fun resendVerification() {
        if (_state.value.wait > 0) return
        run {
            if (repo.resendVerification()) {
                startWait()
                _state.update { it.copy(info = "Sent again. Look in your spam folder too.") }
            } else _state.update { it.copy(error = "The email could not be sent. Try again later.") }
        }
    }

    /** Leaves an address that cannot be confirmed, such as one with a typing mistake. */
    fun useOtherAddress() = run {
        session.clear()
        _state.update { AuthUiState(newAccount = true, busy = true) }
    }

    fun sendPasswordReset() {
        val email = _state.value.email.trim()
        if (_state.value.wait > 0) return
        if (!EMAIL.matches(email)) {
            _state.update { it.copy(error = "Enter your email address first") }
            return
        }
        run {
            try {
                repo.sendPasswordReset(email)
            } catch (e: FirebaseAuthInvalidUserException) {
                Log.i(TAG, "password reset for an unknown address") // not told: it would reveal who has an account
            }
            startWait()
            _state.update { it.copy(info = "If $email has an account, a link to set a new password is on its way. Look in your spam folder too.") }
        }
    }

    private fun startWait() {
        countdown?.cancel()
        countdown = viewModelScope.launch {
            for (left in MAIL_WAIT_SECONDS downTo 0) {
                _state.update { it.copy(wait = left) }
                if (left > 0) delay(1000)
            }
        }
    }
}

/** What to tell the user about a failed sign-in. */
fun explain(e: Exception): String = when (e) {
    is FirebaseAuthWeakPasswordException -> "This password is too easy to guess. Choose another one."
    is FirebaseAuthInvalidUserException, is FirebaseAuthInvalidCredentialsException -> "Wrong email or password"
    is FirebaseTooManyRequestsException -> "Too many tries. Wait a few minutes."
    is FirebaseNetworkException -> "No connection. Try again."
    is NoCredentialException -> "This phone has no Google account. Add one in its settings, or use your email."
    is GetCredentialException -> "Google sign-in did not work. Try again, or use your email."
    else -> "This did not work. Try again."
}
