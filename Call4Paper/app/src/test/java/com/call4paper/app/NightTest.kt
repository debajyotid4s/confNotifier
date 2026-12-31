package com.call4paper.app

import com.call4paper.app.data.bookmarks.applyUnsent
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.data.reminders.NIGHT
import com.call4paper.app.data.reminders.nextNight
import com.call4paper.app.data.reminders.nightOf
import com.call4paper.app.data.update.Release
import com.call4paper.app.data.update.announcedRelease
import com.call4paper.app.data.update.isNewer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate
import java.time.LocalDateTime

class NightTest {
    private val today = LocalDate.parse("2027-01-10")
    private val far = ConferenceEntity(1, "Far", abstractDeadline = "2027-08-02", fullPaperDeadline = "2027-10-15")
    private val near = ConferenceEntity(2, "Near", abstractDeadline = "2027-01-02", fullPaperDeadline = "2027-01-13")
    private val closed = ConferenceEntity(3, "Closed", fullPaperDeadline = "2027-01-09")
    private val unknown = ConferenceEntity(4, "Unknown")

    private fun night(vararg bookmarked: ConferenceEntity, told: Set<String> = emptySet()) = nightOf(bookmarked.toList(), told, today)

    @Test fun `nothing open, nothing said`() {
        assertNull(night())
        assertNull(night(closed, unknown))
    }

    @Test fun `one bookmark opens itself`() = night(near, closed)!!.run {
        assertEquals("3 days left: Near", title)
        assertEquals("Full paper, 13 Jan 2027", body)
        assertEquals(2, conferenceId)
    }

    @Test fun `several come soonest first and open the bookmarks`() = night(far, unknown, near)!!.run {
        assertEquals("Your 2 bookmarks: 3 days left", title)
        assertEquals("3 days left: Near, full paper\n204 days left: Far, abstract", body)
        assertNull(conferenceId)
    }

    @Test fun `the last days are named`() {
        fun titleOn(day: String) = nightOf(listOf(near, far), emptySet(), LocalDate.parse(day))!!.title
        assertEquals("Your 2 bookmarks: due tomorrow", titleOn("2027-01-12"))
        assertEquals("Your 2 bookmarks: due today", titleOn("2027-01-13"))
        assertEquals("200 days left: Far", nightOf(listOf(near, far), emptySet(), LocalDate.parse("2027-01-14"))!!.title)
    }

    @Test fun `a deadline that moved comes first, once`() {
        val told = night(far, near)!!.told
        assertEquals("unchanged", told, night(far, near, told = told)!!.told)
        val later = far.copy(fullPaperDeadline = "2027-11-01") // not the next one of this conference
        val news = night(later, near, told = told)!!
        assertEquals("A bookmarked deadline moved", news.title)
        assertEquals("Far: full paper moved from 15 Oct 2027 to 1 Nov 2027", news.body.lines().first())
        assertEquals("Your 2 bookmarks: 3 days left", night(later, near, told = news.told)!!.title)
    }

    @Test fun `a long list is cut`() {
        val many = (1..9).map { ConferenceEntity(it, "C$it", abstractDeadline = "2027-02-0$it") }
        val lines = night(*many.toTypedArray())!!.body.lines()
        assertEquals(6, lines.size)
        assertEquals("and 4 more", lines.last())
    }

    @Test fun `every night once, and a missed one is made up for before midnight`() {
        val evening = today.atTime(NIGHT)
        val yesterday = today.minusDays(1)
        assertEquals(evening, nextNight(today.atTime(8, 0), yesterday))
        assertEquals(evening, nextNight(today.atTime(0, 30), null))
        assertEquals(evening.plusDays(1), nextNight(evening, today))
        val late: LocalDateTime = today.atTime(22, 30)
        assertEquals("the phone was off at nine", late, nextNight(late, yesterday))
        assertEquals(evening.plusDays(1), nextNight(late, today))
    }
}

class SmallRulesTest {
    @Test fun `unsent bookmarks win over the backend's list`() {
        assertEquals(setOf(1, 3), applyUnsent(setOf(1, 2), setOf("+3", "-2")))
        assertEquals(setOf(1), applyUnsent(setOf(1), emptySet()))
    }

    @Test fun `versions are compared as numbers`() {
        assertTrue(isNewer("1.10.0", "1.9.2"))
        assertTrue(isNewer("v1.4", "1.3.1"))
        assertFalse(isNewer("1.3.1", "1.3.1"))
        assertFalse(isNewer("0.2.0", "1.3.1"))
        assertFalse(isNewer("nonsense", "1.3.1"))
    }

    @Test fun `a push about a release counts only for an older app, and only with a safe link`() {
        val push = mapOf("type" to "update", "version" to "1.4.0", "link" to "https://github.com/x")
        assertEquals(Release("1.4.0", "https://github.com/x"), announcedRelease(push, "1.3.1"))
        assertEquals(null, announcedRelease(push, "1.4.0"))
        assertEquals(null, announcedRelease(push, "1.5.0"))
        assertEquals(null, announcedRelease(push + ("link" to "intent://x"), "1.3.1"))
        assertEquals(null, announcedRelease(push - "link", "1.3.1"))
        assertEquals(null, announcedRelease(push - "version", "1.3.1"))
    }
}
