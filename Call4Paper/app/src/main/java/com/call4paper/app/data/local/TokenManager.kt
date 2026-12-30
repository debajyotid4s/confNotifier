package com.call4paper.app.data.local

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import android.util.Log
import dagger.hilt.android.qualifiers.ApplicationContext
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "TokenManager"
private const val KEYSTORE = "AndroidKeyStore"
private const val KEY_ALIAS = "call4paper_token"
private const val TOKEN = "token"
private const val IV_BYTES = 12

/**
 * Keeps the backend token across app starts, encrypted with a key that never leaves the
 * phone's Keystore. The token is only a copy: when it cannot be read or saved, the
 * session gets a new one from the backend.
 */
@Singleton
class TokenManager @Inject constructor(@ApplicationContext private val ctx: Context) {
    private val prefs by lazy { ctx.getSharedPreferences("session", Context.MODE_PRIVATE) }
    private var loaded = false
    private var token: String? = null

    /** Reads the Keystore the first time: not for the main thread. */
    val currentToken: String?
        @Synchronized get() {
            if (!loaded) {
                token = prefs.getString(TOKEN, null)?.let(::decrypt)
                loaded = true
            }
            return token
        }

    @Synchronized
    fun save(value: String) {
        token = value
        loaded = true
        prefs.edit().putString(TOKEN, encrypt(value)).apply()
    }

    @Synchronized
    fun clear() {
        token = null
        loaded = true
        prefs.edit().remove(TOKEN).apply()
    }

    /** Removes what versions up to 0.2.0 stored with a library that is no longer maintained. */
    fun dropOldStorage() {
        for (file in listOf("auth_enc_prefs", "auth_plain_prefs")) ctx.deleteSharedPreferences(file)
        try {
            keyStore().deleteEntry("call4paper_master_key")
        } catch (e: Exception) {
            Log.w(TAG, "old key not removed", e)
        }
    }

    private fun encrypt(value: String): String? = try {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key()) }
        Base64.encodeToString(cipher.iv + cipher.doFinal(value.toByteArray()), Base64.NO_WRAP)
    } catch (e: Exception) {
        Log.w(TAG, "token not saved", e)
        null
    }

    private fun decrypt(saved: String): String? = try {
        val bytes = Base64.decode(saved, Base64.NO_WRAP)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply {
            init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, bytes, 0, IV_BYTES))
        }
        String(cipher.doFinal(bytes, IV_BYTES, bytes.size - IV_BYTES))
    } catch (e: Exception) {
        Log.w(TAG, "saved token unreadable", e)
        null
    }

    private fun keyStore() = KeyStore.getInstance(KEYSTORE).apply { load(null) }

    private fun key(): SecretKey =
        keyStore().getKey(KEY_ALIAS, null) as? SecretKey
            ?: KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE).run {
                init(
                    KeyGenParameterSpec.Builder(KEY_ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                        .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                        .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                        .build()
                )
                generateKey()
            }
}
