package com.call4paper.app.di

import android.content.Context
import androidx.room.Room
import com.call4paper.app.data.local.AppDatabase
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object DatabaseModule {
    /** Only copies of what the backend has, so an older database is dropped, not migrated. */
    @Provides @Singleton
    fun provideDb(@ApplicationContext ctx: Context): AppDatabase =
        Room.databaseBuilder(ctx, AppDatabase::class.java, "call4paper.db")
            .fallbackToDestructiveMigration()
            .build()

    @Provides fun provideConferences(db: AppDatabase) = db.conferenceDao()

    @Provides fun provideBookmarks(db: AppDatabase) = db.bookmarkDao()
}
