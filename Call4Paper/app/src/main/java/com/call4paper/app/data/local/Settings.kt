package com.call4paper.app.data.local

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import dagger.hilt.android.qualifiers.ApplicationContext
import java.time.LocalDate
import javax.inject.Inject
import javax.inject.Singleton

/** Small things the app remembers. Nothing secret: see [TokenManager] for that. */
@Singleton
class Settings @Inject constructor(@ApplicationContext ctx: Context) {
    private val prefs: SharedPreferences by lazy { ctx.getSharedPreferences("settings", Context.MODE_PRIVATE) }

    /** The switch on the Account screen: reminders and pushes. */
    var notificationsOn: Boolean
        get() = prefs.getBoolean("notifications_enabled", true)
        set(value) = prefs.edit { putBoolean("notifications_enabled", value) }

    /** How often the app has asked for the notification permission by itself. */
    var notificationAsks: Int
        get() = prefs.getInt("notification_asks", 0)
        set(value) = prefs.edit { putInt("notification_asks", value) }

    /** The name the backend gave the account that is signed in. */
    var username: String?
        get() = prefs.getString("username", null)
        set(value) = prefs.edit { putString("username", value) }

    /** When the app last suggested an account to a guest. 0: never. */
    var signInAskedAt: Long
        get() = prefs.getLong("sign_in_asked_at", 0)
        set(value) = prefs.edit { putLong("sign_in_asked_at", value) }

    /** When this phone last joined the daily summary. 0: it gets none. */
    var summaryJoinedAt: Long
        get() = prefs.getLong("summary_joined_at", 0)
        set(value) = prefs.edit { putLong("summary_joined_at", value) }

    /** When the backend last got this phone's push token. 0: it has none. */
    var pushRegisteredAt: Long
        get() = prefs.getLong("push_registered_at", 0)
        set(value) = prefs.edit { putLong("push_registered_at", value) }

    /** The age of the saved conference list. */
    var listUpdatedAt: Long
        get() = prefs.getLong("list_updated_at", 0)
        set(value) = prefs.edit { putLong("list_updated_at", value) }

    /** Bookmark changes the backend does not have yet: "+12" to add, "-7" to remove. */
    var unsentBookmarks: Set<String>
        get() = prefs.getStringSet("unsent_bookmarks", null)?.toSet().orEmpty()
        set(value) = prefs.edit { putStringSet("unsent_bookmarks", value) }

    /** The bookmarked deadlines as the last nightly notification gave them: "12/ABSTRACT/2027-08-02". */
    var toldDeadlines: Set<String>
        get() = prefs.getStringSet("told_deadlines", null)?.toSet().orEmpty()
        set(value) = prefs.edit { putStringSet("told_deadlines", value) }

    /** The last day the nightly notification had its turn. */
    var lastNight: LocalDate?
        get() = prefs.getString("last_night", null)?.let(LocalDate::parse)
        set(value) = prefs.edit { putString("last_night", value?.toString()) }

    var updateCheckedAt: Long
        get() = prefs.getLong("update_checked_at", 0)
        set(value) = prefs.edit { putLong("update_checked_at", value) }

    /** The newest release on GitHub, as "1.4.0 https://...". */
    var latestRelease: String?
        get() = prefs.getString("latest_release", null)
        set(value) = prefs.edit { putString("latest_release", value) }

    /** The release whose notice the user closed. */
    var dismissedRelease: String?
        get() = prefs.getString("dismissed_release", null)
        set(value) = prefs.edit { putString("dismissed_release", value) }
}
