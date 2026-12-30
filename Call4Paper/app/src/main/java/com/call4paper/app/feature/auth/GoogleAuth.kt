package com.call4paper.app.feature.auth

import android.content.Context
import android.util.Log
import androidx.credentials.CredentialManager
import androidx.credentials.GetCredentialRequest
import androidx.credentials.exceptions.GetCredentialCancellationException
import com.call4paper.app.BuildConfig
import com.google.android.libraries.identity.googleid.GetSignInWithGoogleOption
import com.google.android.libraries.identity.googleid.GoogleIdTokenCredential

private const val TAG = "GoogleAuth"

/**
 * Shows Google's "Sign in with Google" dialog and returns the ID token for Firebase, or
 * null when the user closed it. [activity] must be the activity on screen.
 */
suspend fun getGoogleIdToken(activity: Context): String? {
    val option = GetSignInWithGoogleOption.Builder(BuildConfig.WEB_CLIENT_ID).build()
    val request = GetCredentialRequest.Builder().addCredentialOption(option).build()
    return try {
        val result = CredentialManager.create(activity).getCredential(activity, request)
        GoogleIdTokenCredential.createFrom(result.credential.data).idToken
    } catch (e: GetCredentialCancellationException) {
        Log.i(TAG, "Google sign-in closed: ${e.message}")
        null
    }
}
