package com.call4paper.app

import com.call4paper.app.data.auth.Advice
import com.call4paper.app.data.auth.SessionState
import com.call4paper.app.data.auth.adviceFor
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class AdviceTest {
    private val day = 24 * 60 * 60 * 1000L
    private val now = 1_800_000_000_000L

    private fun guest(askedAt: Long) = adviceFor(SessionState.GUEST, askedAt, now)

    @Test fun `a guest is welcomed once, then reminded every week`() {
        assertEquals(Advice.WELCOME, guest(0))
        assertNull(guest(now))
        assertNull(guest(now - 7 * day + 1))
        assertEquals(Advice.WEEKLY, guest(now - 7 * day))
        assertEquals(Advice.WEEKLY, guest(now - 90 * day))
    }

    @Test fun `a wrong clock does not silence the reminder for years`() =
        assertEquals(Advice.WEEKLY, guest(now + 900 * day))

    @Test fun `who has an account is left alone`() {
        for (session in listOf(SessionState.SIGNED_IN, SessionState.UNVERIFIED))
            for (askedAt in listOf(0L, now - 90 * day)) assertNull(adviceFor(session, askedAt, now))
    }
}
