package com.call4paper.app.data.local

import androidx.room.Dao
import androidx.room.Database
import androidx.room.Query
import androidx.room.RoomDatabase
import androidx.room.Transaction
import androidx.room.Upsert
import kotlinx.coroutines.flow.Flow

@Dao
interface ConferenceDao {
    @Query("SELECT * FROM conferences")
    fun observeAll(): Flow<List<ConferenceEntity>>

    @Query("SELECT * FROM conferences WHERE id = :id")
    fun observe(id: Int): Flow<ConferenceEntity?>

    @Query("SELECT COUNT(*) FROM conferences")
    suspend fun count(): Int

    @Upsert
    suspend fun save(items: List<ConferenceEntity>)

    @Query("DELETE FROM conferences")
    suspend fun clear()

    /** The new list instead of the old one: a conference the backend dropped goes too. */
    @Transaction
    suspend fun replaceAll(items: List<ConferenceEntity>) {
        clear()
        save(items)
    }
}

@Dao
interface BookmarkDao {
    @Query("SELECT conferenceId FROM bookmarks")
    fun observeIds(): Flow<List<Int>>

    @Query("SELECT c.* FROM conferences c JOIN bookmarks b ON b.conferenceId = c.id")
    suspend fun conferences(): List<ConferenceEntity>

    @Upsert
    suspend fun add(items: List<BookmarkEntity>)

    @Query("DELETE FROM bookmarks WHERE conferenceId = :id")
    suspend fun remove(id: Int)

    @Query("DELETE FROM bookmarks")
    suspend fun clear()

    @Transaction
    suspend fun replaceAll(ids: Collection<Int>) {
        clear()
        add(ids.map(::BookmarkEntity))
    }
}

@Database(entities = [ConferenceEntity::class, BookmarkEntity::class], version = 3, exportSchema = false)
abstract class AppDatabase : RoomDatabase() {
    abstract fun conferenceDao(): ConferenceDao
    abstract fun bookmarkDao(): BookmarkDao
}
