package com.call4paper.app

import android.content.Context
import androidx.room.Room
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.call4paper.app.data.local.AppDatabase
import com.call4paper.app.data.local.BookmarkEntity
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.local.TokenManager
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith

/** What the phone keeps. Runs on a phone: `./gradlew connectedDebugAndroidTest`. */
@RunWith(AndroidJUnit4::class)
class StorageTest {
    private val ctx: Context = ApplicationProvider.getApplicationContext()
    private val db = Room.inMemoryDatabaseBuilder(ctx, AppDatabase::class.java).build()

    @After fun close() {
        db.close()
        TokenManager(ctx).clear()
    }

    private fun saved() = ctx.getSharedPreferences("session", Context.MODE_PRIVATE).getString("token", null)

    @Test fun tokenSurvivesARestartAndIsNotReadable() {
        TokenManager(ctx).save("secret-token")
        assertEquals("secret-token", TokenManager(ctx).currentToken)
        assertFalse(saved()!!.contains("secret"))
        TokenManager(ctx).clear()
        assertNull(TokenManager(ctx).currentToken)
    }

    @Test fun aDamagedTokenIsDroppedNotACrash() {
        for (bad in listOf("", "x", "bm90IGEgdG9rZW4gYXQgYWxsLCBvbmx5IHRleHQ=")) {
            ctx.getSharedPreferences("session", Context.MODE_PRIVATE).edit().putString("token", bad).commit()
            assertNull(TokenManager(ctx).currentToken)
        }
        TokenManager(ctx).save("new")
        assertEquals("new", TokenManager(ctx).currentToken)
    }

    @Test fun oldEncryptedFilesAreRemoved() {
        ctx.getSharedPreferences("auth_plain_prefs", Context.MODE_PRIVATE).edit().putString("app_token", "old").commit()
        TokenManager(ctx).dropOldStorage()
        assertNull(ctx.getSharedPreferences("auth_plain_prefs", Context.MODE_PRIVATE).getString("app_token", null))
    }

    @Test fun aNewListReplacesTheOldOne() = runBlocking {
        val dao = db.conferenceDao()
        dao.replaceAll(listOf(ConferenceEntity(1, "One"), ConferenceEntity(2, "Two")))
        dao.replaceAll(listOf(ConferenceEntity(2, "Two, renamed"), ConferenceEntity(3, "Three")))
        assertEquals(listOf("Two, renamed", "Three"), dao.observeAll().first().sortedBy { it.id }.map { it.title })
        assertNull(dao.observe(1).first())
    }

    @Test fun bookmarksOutliveAListRefresh() = runBlocking {
        db.conferenceDao().replaceAll(listOf(ConferenceEntity(1, "One"), ConferenceEntity(2, "Two")))
        db.bookmarkDao().add(listOf(BookmarkEntity(2), BookmarkEntity(2)))
        db.conferenceDao().replaceAll(listOf(ConferenceEntity(2, "Two")))
        assertEquals(listOf("Two"), db.bookmarkDao().conferences().map { it.title })
    }

    @Test fun settingsKeepSets() {
        val settings = Settings(ctx)
        val before = settings.unsentBookmarks
        settings.unsentBookmarks = setOf("+1", "-2")
        settings.unsentBookmarks -= "+1"
        assertEquals(setOf("-2"), Settings(ctx).unsentBookmarks)
        settings.unsentBookmarks = before
    }
}
