package com.call4paper.app.di

import com.call4paper.app.BuildConfig
import com.google.firebase.auth.FirebaseAuth
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import javax.inject.Qualifier
import javax.inject.Singleton

/** Work that must finish even when the screen that started it is gone. */
@Qualifier
@Retention(AnnotationRetention.BINARY)
annotation class AppScope

@Module
@InstallIn(SingletonComponent::class)
object AppModule {
    @Provides @Singleton
    fun provideFirebaseAuth(): FirebaseAuth = FirebaseAuth.getInstance().apply {
        // Only a debug build with -PauthEmulator has one: see the README.
        if (BuildConfig.DEBUG && BuildConfig.AUTH_EMULATOR.isNotEmpty()) {
            val (host, port) = BuildConfig.AUTH_EMULATOR.split(':')
            useEmulator(host, port.toInt())
        }
    }

    @Provides @Singleton @AppScope
    fun provideScope(): CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
}
