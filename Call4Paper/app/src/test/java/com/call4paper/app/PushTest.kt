package com.call4paper.app

import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.messaging.PushRegistrar
import com.call4paper.app.data.remote.ApiService
import com.google.android.gms.tasks.Tasks
import com.google.firebase.messaging.FirebaseMessaging
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import io.mockk.verify
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.IOException

/** Who gets pushes: everybody, until the switch is off. Firebase and the backend are faked. */
class PushTest {
    private var on = true
    private var joinedAt = 0L
    private var registeredAt = 0L
    private val fcm = mockk<FirebaseMessaging>()
    private val api = mockk<ApiService>(relaxed = true)
    private val push = PushRegistrar(
        mockk<Settings>().also {
            every { it.notificationsOn } answers { on }
            every { it.summaryJoinedAt } answers { joinedAt }
            every { it.summaryJoinedAt = any() } answers { joinedAt = firstArg() }
            every { it.pushRegisteredAt } answers { registeredAt }
            every { it.pushRegisteredAt = any() } answers { registeredAt = firstArg() }
        }
    ) { api }

    @Before fun setUp() {
        mockkStatic(FirebaseMessaging::class)
        every { FirebaseMessaging.getInstance() } returns fcm
        every { fcm.token } returns Tasks.forResult("phone")
        every { fcm.subscribeToTopic(any()) } returns Tasks.forResult(null)
        every { fcm.unsubscribeFromTopic(any()) } returns Tasks.forResult(null)
        every { fcm.deleteToken() } returns Tasks.forResult(null)
    }

    @After fun tearDown() = unmockkAll()

    @Test fun `a guest gets the daily summary, and the backend hears nothing of the phone`() = runBlocking {
        push.sync(signedIn = false)
        push.sync(signedIn = false)
        verify(exactly = 1) { fcm.subscribeToTopic("all_users") }
        coVerify(exactly = 0) { api.postDevice(any()) }
    }

    @Test fun `signing in registers the phone once`() = runBlocking {
        push.sync(signedIn = false)
        push.sync(signedIn = true)
        push.sync(signedIn = true)
        coVerify(exactly = 1) { api.postDevice(mapOf("fcm_token" to "phone")) }
        verify(exactly = 1) { fcm.subscribeToTopic(any()) }
    }

    @Test fun `switched off it stays off, and on again it is all back`() = runBlocking {
        push.sync(signedIn = true)
        on = false
        push.sync(signedIn = true)
        push.sync(signedIn = true)
        coVerify(exactly = 1) { api.deleteDevice("phone") }
        verify(exactly = 1) { fcm.unsubscribeFromTopic("all_users") }
        on = true
        push.sync(signedIn = true)
        coVerify(exactly = 2) { api.postDevice(any()) }
        verify(exactly = 2) { fcm.subscribeToTopic(any()) }
    }

    @Test fun `switching off without a connection is repeated until it works`() = runBlocking {
        push.sync(signedIn = true)
        on = false
        coEvery { api.deleteDevice(any()) } throws IOException()
        every { fcm.unsubscribeFromTopic(any()) } returns Tasks.forException(IOException())
        push.sync(signedIn = true)
        assertTrue(registeredAt > 0 && joinedAt > 0)
        coEvery { api.deleteDevice(any()) } returns Unit
        every { fcm.unsubscribeFromTopic(any()) } returns Tasks.forResult(null)
        push.sync(signedIn = true)
        assertEquals(0L, registeredAt)
        assertEquals(0L, joinedAt)
    }

    @Test fun `what was begun but not confirmed is repeated, and undone when switched off`() = runBlocking {
        coEvery { api.postDevice(any()) } throws IOException() // perhaps only the answer was lost
        every { fcm.subscribeToTopic(any()) } returns Tasks.forException(IOException())
        push.sync(signedIn = true)
        push.sync(signedIn = true)
        coVerify(exactly = 2) { api.postDevice(any()) }
        verify(exactly = 2) { fcm.subscribeToTopic(any()) }
        on = false
        push.sync(signedIn = true)
        coVerify(exactly = 1) { api.deleteDevice("phone") }
        verify(exactly = 1) { fcm.unsubscribeFromTopic(any()) }
    }

    @Test fun `after a sign-out the guest joins the summary with a new token`() = runBlocking {
        push.sync(signedIn = true)
        push.forget()
        push.sync(signedIn = false)
        verify(exactly = 1) { fcm.deleteToken() }
        verify(exactly = 2) { fcm.subscribeToTopic(any()) }
        coVerify(exactly = 1) { api.postDevice(any()) }
    }
}
