package com.call4paper.app.data.auth

import android.content.Context
import android.util.Log
import androidx.credentials.ClearCredentialStateRequest
import androidx.credentials.CredentialManager
import com.google.firebase.auth.EmailAuthProvider
import com.google.firebase.auth.FirebaseAuth
import com.google.firebase.auth.FirebaseUser
import com.google.firebase.auth.GoogleAuthProvider
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.tasks.await
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "AuthRepository"

/** The signed-in person, as Firebase keeps them on the phone. */
data class Profile(val email: String, val name: String?, val createdAt: Long?, val usesPassword: Boolean)

/**
 * Firebase Authentication: sign-up, email verification, password reset and every kind
 * of sign-in. [SessionManager] turns the Firebase user into a session of the backend.
 */
@Singleton
class AuthRepository @Inject constructor(
    @ApplicationContext private val ctx: Context,
    private val auth: FirebaseAuth
) {
    val currentUser: FirebaseUser? get() = auth.currentUser

    val profile: Profile?
        get() = currentUser?.let { user ->
            Profile(
                email = user.email.orEmpty(),
                name = user.displayName?.takeIf { it.isNotBlank() },
                createdAt = user.metadata?.creationTimestamp?.takeIf { it > 0 },
                usesPassword = user.providerData.any { it.providerId == EmailAuthProvider.PROVIDER_ID }
            )
        }

    /** Creates the account and mails the verification link. False when the mail was refused. */
    suspend fun signUp(email: String, password: String): Boolean {
        auth.createUserWithEmailAndPassword(email.trim(), password).await()
        return resendVerification()
    }

    suspend fun signIn(email: String, password: String) {
        auth.signInWithEmailAndPassword(email.trim(), password).await()
    }

    suspend fun signInWithGoogle(googleIdToken: String) {
        auth.signInWithCredential(GoogleAuthProvider.getCredential(googleIdToken, null)).await()
    }

    /** Proves that the person holding the phone owns the account, before it is deleted. */
    suspend fun confirmPassword(password: String) {
        val user = checkNotNull(currentUser)
        user.reauthenticate(EmailAuthProvider.getCredential(user.email.orEmpty(), password)).await()
    }

    suspend fun confirmGoogle(googleIdToken: String) {
        checkNotNull(currentUser).reauthenticate(GoogleAuthProvider.getCredential(googleIdToken, null)).await()
    }

    /** Mails the verification link again. False when Firebase refused, usually "too soon". */
    suspend fun resendVerification(): Boolean {
        val user = currentUser ?: return false
        return try {
            user.sendEmailVerification().await()
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.w(TAG, "sendEmailVerification failed", e)
            false
        }
    }

    /** Asks Firebase whether the link in the email was opened. */
    suspend fun reloadAndCheckVerified(): Boolean {
        val user = currentUser ?: return false
        user.reload().await()
        return currentUser?.isEmailVerified == true
    }

    suspend fun sendPasswordReset(email: String) {
        auth.sendPasswordResetEmail(email.trim()).await()
    }

    /** Proof of who is signed in, for the backend. Always fresh, so it shows a verification just made. */
    suspend fun freshIdToken(user: FirebaseUser): String =
        checkNotNull(user.getIdToken(true).await().token)

    /** Signs out here, and lets the next Google sign-in choose an account again. */
    suspend fun signOut() {
        auth.signOut()
        try {
            CredentialManager.create(ctx).clearCredentialState(ClearCredentialStateRequest())
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.w(TAG, "clearCredentialState failed", e)
        }
    }
}
