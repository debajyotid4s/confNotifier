package com.call4paper.app.ui.account

import android.content.Context
import android.util.Log
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.call4paper.app.data.auth.AuthRepository
import com.call4paper.app.data.auth.Profile
import com.call4paper.app.data.auth.SessionManager
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.messaging.Notifier
import com.call4paper.app.di.AppScope
import com.call4paper.app.feature.auth.explain
import com.call4paper.app.feature.auth.getGoogleIdToken
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import retrofit2.HttpException
import java.io.IOException
import javax.inject.Inject

private const val TAG = "AccountViewModel"

data class AccountUiState(
    val profile: Profile? = null,
    /** On in the app and allowed by Android. */
    val notifications: Boolean = false,
    val signingOut: Boolean = false,
    /** The dialog before the account is deleted. */
    val confirming: Boolean = false,
    val deleting: Boolean = false,
    val error: String? = null
)

@HiltViewModel
class AccountViewModel @Inject constructor(
    private val auth: AuthRepository,
    private val session: SessionManager,
    private val settings: Settings,
    private val notifier: Notifier,
    @AppScope private val scope: CoroutineScope
) : ViewModel() {
    private val _state = MutableStateFlow(AccountUiState().current())
    val state: StateFlow<AccountUiState> = _state.asStateFlow()
    val username: StateFlow<String?> = session.username

    /** Each time the screen comes to the front: the permission may have changed in Android's settings. */
    fun refresh() = _state.update { it.current() }

    fun loadName() {
        viewModelScope.launch { session.loadName() }
    }

    private fun AccountUiState.current() =
        copy(profile = auth.profile, notifications = settings.notificationsOn && notifier.allowed)

    fun setNotifications(on: Boolean) {
        settings.notificationsOn = on
        refresh()
        scope.launch { session.syncPush() }
    }

    fun signOut() {
        if (_state.value.signingOut) return
        _state.update { it.copy(signingOut = true) }
        viewModelScope.launch {
            session.close()
            _state.update { AccountUiState() }
        }
    }

    fun askToDelete() = _state.update { it.copy(confirming = true, error = null) }

    fun cancelDelete() {
        if (!_state.value.deleting) _state.update { it.copy(confirming = false, error = null) }
    }

    /** Deletes at once, after the owner has proved who they are with [password], or with Google when it is null. */
    fun delete(activity: Context, password: String?) {
        if (_state.value.deleting) return
        _state.update { it.copy(deleting = true, error = null) }
        viewModelScope.launch {
            val error = try {
                if (confirm(activity, password)) {
                    session.deleteAccount()
                    _state.update { AccountUiState() }
                }
                null
            } catch (e: CancellationException) {
                throw e
            } catch (e: HttpException) {
                Log.w(TAG, "delete refused", e)
                "The server could not delete the account. Try again later."
            } catch (e: IOException) {
                "No connection. Nothing was deleted."
            } catch (e: Exception) {
                Log.w(TAG, "delete failed", e)
                explain(e)
            }
            _state.update { it.copy(deleting = false, error = error) }
        }
    }

    private suspend fun confirm(activity: Context, password: String?): Boolean {
        if (password != null) auth.confirmPassword(password)
        else auth.confirmGoogle(getGoogleIdToken(activity) ?: return false)
        return true
    }
}
