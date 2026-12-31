package com.call4paper.app.data.update

import android.util.Log
import com.call4paper.app.BuildConfig
import com.call4paper.app.data.local.Settings
import com.call4paper.app.di.NetworkModule
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import okhttp3.OkHttpClient
import okhttp3.Request
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "UpdateChecker"
private const val LATEST = "https://api.github.com/repos/debajyotid4s/confNotifier/releases/latest"
private const val DAY_MS = 24 * 60 * 60 * 1000L

data class Release(val version: String, val page: String)

@Serializable
private data class GitHubRelease(val tag_name: String, val html_url: String)

/** "1.10.0" is newer than "1.9.2", and "1.4" than "1.3.1". */
fun isNewer(version: String, than: String): Boolean {
    fun parts(v: String) = v.removePrefix("v").substringBefore('-').split('.').map { it.toIntOrNull() ?: 0 }
    val (a, b) = parts(version) to parts(than)
    for (i in 0 until maxOf(a.size, b.size)) {
        val difference = a.getOrElse(i) { 0 } - b.getOrElse(i) { 0 }
        if (difference != 0) return difference > 0
    }
    return false
}

/** The release that a push of the type "update" tells about. Null if this phone has it already. */
fun announcedRelease(push: Map<String, String>, installed: String): Release? {
    val version = push["version"]?.takeIf { isNewer(it, installed) } ?: return null
    return push["link"]?.takeIf { it.startsWith("https://") }?.let { Release(version, it) }
}

/** An APK from GitHub never updates itself, so the app looks once a day for a newer release. */
@Singleton
class UpdateChecker @Inject constructor(
    private val http: OkHttpClient,
    private val settings: Settings
) {
    private val _available = MutableStateFlow(newest())
    val available: StateFlow<Release?> = _available.asStateFlow()

    private fun newest(): Release? = settings.latestRelease?.split(' ')
        ?.let { (version, page) -> Release(version, page) }
        ?.takeIf { isNewer(it.version, BuildConfig.VERSION_NAME) && it.version != settings.dismissedRelease }

    suspend fun check() {
        if (System.currentTimeMillis() - settings.updateCheckedAt < DAY_MS) return
        try {
            val body = withContext(Dispatchers.IO) {
                http.newCall(Request.Builder().url(LATEST).build()).execute().use { it.takeIf { it.isSuccessful }?.body?.string() }
            } ?: return
            val release = NetworkModule.json.decodeFromString<GitHubRelease>(body)
            settings.latestRelease = "${release.tag_name.removePrefix("v")} ${release.html_url}"
            settings.updateCheckedAt = System.currentTimeMillis()
            _available.value = newest()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.w(TAG, "no answer from GitHub", e)
        }
    }

    fun dismiss(release: Release) {
        settings.dismissedRelease = release.version
        _available.value = null
    }
}
