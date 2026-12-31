package com.call4paper.app

import com.call4paper.app.data.auth.AuthRepository
import com.call4paper.app.data.auth.SessionManager
import com.call4paper.app.data.auth.SessionState
import com.call4paper.app.data.bookmarks.BookmarkRepository
import com.call4paper.app.data.local.BookmarkDao
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.local.TokenManager
import com.call4paper.app.data.messaging.PushRegistrar
import com.call4paper.app.data.remote.ApiService
import com.call4paper.app.di.NetworkModule
import com.google.firebase.auth.FirebaseUser
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import okhttp3.mockwebserver.SocketPolicy
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.Collections

/** The real HTTP client and session code against a small backend. Firebase and Android are faked. */
class SessionTest {
    private val server = MockWebServer()
    private val asked: MutableList<String> = Collections.synchronizedList(mutableListOf())

    // The backend: the one token it accepts now, the bookmarks, and how it answers a sign-in.
    private var valid = "token-1"
    private var loginAnswer = 200
    private var whileSigningIn = {}
    private var up = true
    private val profile = """{"id":"u","username":"QuietFalcon42","email":"a@example.org","created_at":"2027-01-01T00:00:00Z"}"""
    private val saved = Collections.synchronizedSet(sortedSetOf(1))

    // The phone.
    private var token: String? = null
    private var user: FirebaseUser? = null
    private var unsent = emptySet<String>()
    private var name: String? = null
    private val local = sortedSetOf<Int>()

    private lateinit var api: ApiService
    private lateinit var session: SessionManager
    private lateinit var bookmarks: BookmarkRepository
    private val auth = mockk<AuthRepository>(relaxed = true)

    @Before fun setUp() {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                val line = "${request.method} ${request.path}"
                asked += line
                val signedIn = request.getHeader("Authorization") == "Bearer $valid"
                val id = request.path!!.substringAfterLast('/').toIntOrNull()
                return when {
                    !up -> MockResponse().setSocketPolicy(SocketPolicy.DISCONNECT_AFTER_REQUEST)
                    line == "POST /auth/login" -> {
                        whileSigningIn()
                        if (loginAnswer == 200) MockResponse().setBody("""{"token":"$valid","user":$profile}""")
                        else MockResponse().setResponseCode(loginAnswer).setBody("""{"detail":"no"}""")
                    }
                    line.startsWith("GET /conferences") -> MockResponse().setBody("[]")
                    !signedIn -> MockResponse().setResponseCode(401)
                    line == "GET /me/bookmarks" -> MockResponse().setBody(saved.joinToString(",", "[", "]") { """{"id":$it,"name":"C$it"}""" })
                    line.startsWith("POST /me/bookmarks/") ->
                        if (id == 404) MockResponse().setResponseCode(404) else { saved += id!!; MockResponse().setResponseCode(201).setBody("""{"ok":true}""") }
                    line.startsWith("DELETE /me/bookmarks/") -> { saved -= id!!; MockResponse().setResponseCode(204) }
                    line == "GET /me" -> MockResponse().setBody(profile)
                    line == "DELETE /me" || line == "POST /auth/logout" -> MockResponse().setBody("""{"ok":true}""")
                    else -> MockResponse().setResponseCode(500)
                }
            }
        }
        server.start()

        val tokens = mockk<TokenManager>()
        every { tokens.currentToken } answers { token }
        every { tokens.save(any()) } answers { token = firstArg() }
        every { tokens.clear() } answers { token = null }
        every { auth.currentUser } answers { user }
        coEvery { auth.freshIdToken(any()) } returns "firebase-token"
        coEvery { auth.signOut() } answers { user = null }
        val settings = mockk<Settings>()
        every { settings.unsentBookmarks } answers { unsent }
        every { settings.unsentBookmarks = any() } answers { unsent = firstArg() }
        every { settings.username } answers { name }
        every { settings.username = any() } answers { name = firstArg() }
        val dao = mockk<BookmarkDao>(relaxed = true)
        coEvery { dao.add(any()) } answers { local += firstArg<List<com.call4paper.app.data.local.BookmarkEntity>>().map { it.conferenceId } }
        coEvery { dao.remove(any()) } answers { local -= firstArg<Int>() }
        coEvery { dao.clear() } answers { local.clear() }
        coEvery { dao.replaceAll(any()) } answers { local.clear(); local += firstArg<Collection<Int>>() }

        user = firebaseUser(verified = true)
        val push = mockk<PushRegistrar>(relaxed = true)
        session = SessionManager(auth, tokens, push, settings, { api }, CoroutineScope(Dispatchers.Unconfined))
        api = NetworkModule.createApi(NetworkModule.provideOkHttp(tokens) { session }, server.url("/").toString())
        bookmarks = BookmarkRepository(api, dao, settings, session)
    }

    @After fun tearDown() = server.shutdown()

    private fun firebaseUser(verified: Boolean) = mockk<FirebaseUser>().also { every { it.isEmailVerified } returns verified }

    private fun logins() = asked.count { it == "POST /auth/login" }

    @Test fun `the app knows who is signed in without the network`() {
        up = false
        assertEquals(SessionState.SIGNED_IN, session.state.value)
        user = firebaseUser(verified = false)
        session.refresh()
        assertEquals(SessionState.UNVERIFIED, session.state.value)
        user = null
        session.refresh()
        assertEquals(SessionState.GUEST, session.state.value)
        assertTrue(asked.isEmpty())
    }

    @Test fun `an expired token is renewed once for all requests`() = runBlocking {
        token = "expired"
        List(8) { async(Dispatchers.IO) { api.getBookmarks() } }.awaitAll().forEach { assertEquals(1, it.size) }
        assertEquals("token-1", token)
        assertEquals(1, logins())
    }

    @Test fun `without a token the first request gets one, the public list needs none`() = runBlocking {
        api.getConferences(0)
        assertEquals(listOf("GET /conferences?offset=0&limit=100"), asked.toList())
        assertEquals(1, api.getBookmarks().size)
        assertEquals(1, logins())
    }

    @Test fun `a dead network or a broken server never signs the user out`() = runBlocking {
        token = "expired"
        loginAnswer = 503
        assertFalse(bookmarks.sync())
        up = false
        assertFalse(bookmarks.sync())
        assertEquals(SessionState.SIGNED_IN, session.state.value)
        up = true
        loginAnswer = 200
        assertTrue(bookmarks.sync())
    }

    @Test fun `the session ends when the backend refuses the account`() = runBlocking {
        token = "expired"
        loginAnswer = 403
        assertFalse(bookmarks.sync())
        assertEquals(SessionState.GUEST, session.state.value)
        assertNull(token)
        assertNull(user)
    }

    @Test fun `a guest's bookmark is saved after the sign-in, even if the email had to be confirmed first`() = runBlocking {
        user = null
        session.refresh()
        assertFalse(bookmarks.set(7, true))
        assertTrue("a guest has no bookmarks", local.isEmpty())
        user = firebaseUser(verified = false)
        session.refresh()
        assertTrue(bookmarks.sync())
        assertTrue("nothing is sent before the address is confirmed", asked.isEmpty())
        user = firebaseUser(verified = true)
        session.refresh()
        assertTrue(bookmarks.sync())
        assertEquals(setOf(1, 7), saved.toSet())
        assertEquals(setOf(1, 7), local.toSet())
        assertTrue(unsent.isEmpty())
    }

    @Test fun `bookmarks changed without a connection are sent later`() = runBlocking {
        assertTrue(bookmarks.sync())
        up = false
        assertFalse(bookmarks.set(5, true))
        assertFalse(bookmarks.set(1, false))
        assertFalse(bookmarks.set(6, true))
        assertFalse(bookmarks.set(6, false))
        assertEquals("the tap counts at once", setOf(5), local.toSet())
        up = true
        assertTrue(bookmarks.sync())
        assertEquals(setOf(5), saved.toSet())
        assertEquals(setOf(5), local.toSet())
    }

    @Test fun `a conference that was removed meanwhile does not block the others`() = runBlocking {
        unsent = linkedSetOf("+404", "+8")
        assertTrue(bookmarks.sync())
        assertEquals(setOf(1, 8), local.toSet())
        assertTrue(unsent.isEmpty())
    }

    @Test fun `signing out works offline, deleting does not pretend to`() = runBlocking {
        token = valid
        unsent = setOf("+9")
        up = false
        assertTrue(runCatching { session.deleteAccount() }.isFailure)
        assertEquals("nothing was deleted, so the user stays", SessionState.SIGNED_IN, session.state.value)
        session.close()
        assertEquals(SessionState.GUEST, session.state.value)
        assertNull(token)
        assertTrue(unsent.isEmpty())
        coVerify { auth.signOut() }
    }

    @Test fun `the account has the name the backend gave it, until the sign-out`() = runBlocking {
        assertNull(session.username.value)
        bookmarks.sync()
        assertEquals("QuietFalcon42", session.username.value)
        assertEquals("kept for the next start", "QuietFalcon42", name)
        session.loadName()
        assertFalse("known already", "GET /me" in asked)
        session.close()
        assertNull(session.username.value)
        assertNull(name)
    }

    @Test fun `a phone that signed in before names were kept asks for it`() = runBlocking {
        token = valid
        up = false
        session.loadName()
        assertNull(session.username.value)
        assertEquals(SessionState.SIGNED_IN, session.state.value)
        up = true
        session.loadName()
        assertEquals("QuietFalcon42", session.username.value)
        assertEquals("no new sign-in", 0, logins())
    }

    @Test fun `signing out during a sign-in leaves nothing behind`() = runBlocking {
        whileSigningIn = { runBlocking { session.clear() } }
        bookmarks.sync()
        assertNull(token)
        assertNull(name)
        assertEquals(SessionState.GUEST, session.state.value)
    }

    @Test fun `deleting the account signs out`() = runBlocking {
        session.deleteAccount()
        assertTrue("DELETE /me" in asked)
        assertEquals(SessionState.GUEST, session.state.value)
    }
}
