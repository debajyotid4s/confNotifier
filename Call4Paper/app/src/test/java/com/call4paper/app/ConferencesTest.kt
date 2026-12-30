package com.call4paper.app

import com.call4paper.app.data.conferences.ConferenceFilter
import com.call4paper.app.data.conferences.DeadlineType
import com.call4paper.app.data.conferences.StarterList
import com.call4paper.app.data.conferences.Status
import com.call4paper.app.data.conferences.calendarEvents
import com.call4paper.app.data.conferences.datesText
import com.call4paper.app.data.conferences.deadlines
import com.call4paper.app.data.conferences.inMonth
import com.call4paper.app.data.conferences.isOver
import com.call4paper.app.data.conferences.matching
import com.call4paper.app.data.conferences.startsText
import com.call4paper.app.data.conferences.status
import com.call4paper.app.data.conferences.toDate
import com.call4paper.app.data.conferences.toEntity
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.di.NetworkModule
import com.call4paper.app.ui.calendarEntry
import com.call4paper.app.ui.shareText
import com.call4paper.app.ui.webAddress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.time.LocalDate
import java.time.YearMonth

private val TODAY: LocalDate = LocalDate.parse("2027-01-10")

private fun conference(
    id: Int = 1, title: String = "Conf", abstract: String? = null, full: String? = null,
    start: String? = null, end: String? = null, city: String? = null, category: String? = null, organizer: String? = null,
    abstractBefore: String? = null
) = ConferenceEntity(
    id, title, startDate = start, endDate = end, city = city, category = category, organizer = organizer,
    abstractDeadline = abstract, fullPaperDeadline = full, abstractDeadlinePrevious = abstractBefore
)

class StatusTest {
    private fun open(c: ConferenceEntity) = (c.status(TODAY) as Status.Open).let { it.deadline.type to it.daysLeft }

    @Test fun `the next deadline is the first that has not passed`() {
        assertEquals(DeadlineType.ABSTRACT to 5L, open(conference(abstract = "2027-01-15", full = "2027-02-01")))
        assertEquals(DeadlineType.FULL_PAPER to 22L, open(conference(abstract = "2027-01-05", full = "2027-02-01")))
        assertEquals(DeadlineType.FULL_PAPER to 0L, open(conference(abstract = "2027-01-05", full = "2027-01-10")))
        assertEquals(DeadlineType.FULL_PAPER to 2L, open(conference(abstract = "2027-01-20", full = "2027-01-12")))
    }

    @Test fun `without an open deadline`() {
        assertEquals(Status.Closed, conference(full = "2027-01-09", start = "2027-03-01").status(TODAY))
        assertEquals(Status.NotAnnounced, conference(start = "2027-03-01").status(TODAY))
        assertEquals(Status.NotAnnounced, conference().status(TODAY))
        assertEquals(Status.Finished, conference(start = "2027-01-08", end = "2027-01-09").status(TODAY))
        assertEquals("the last day still counts", Status.NotAnnounced, conference(start = "2027-01-08", end = "2027-01-10").status(TODAY))
    }

    @Test fun `over means nothing is left to come`() {
        assertTrue(conference(start = "2027-01-08").isOver(TODAY))
        assertTrue("only a passed deadline is known", conference(full = "2027-01-09").isOver(TODAY))
        assertTrue(!conference(full = "2027-01-09", start = "2027-02-01").isOver(TODAY))
        assertTrue("nothing is known", !conference().isOver(TODAY))
    }

    @Test fun `bad dates never crash`() {
        assertNull("".toDate())
        assertNull("TBA".toDate())
        assertNull("2027-02-30".toDate())
        assertEquals("an end before the start is ignored", "20 Jan 2027", conference(start = "2027-01-20", end = "2027-01-02").datesText())
    }

    @Test fun `only an earlier date counts as extended`() {
        assertEquals("2027-01-02".toDate(), conference(abstract = "2027-01-15", abstractBefore = "2027-01-02").deadlines()[0].extendedFrom)
        assertNull(conference(abstract = "2027-01-15", abstractBefore = "2027-01-20").deadlines()[0].extendedFrom)
    }

    @Test fun `texts`() {
        assertEquals("21–23 Jan 2027", conference(start = "2027-01-21", end = "2027-01-23").datesText())
        assertEquals("31 Mar – 3 Apr 2027", conference(start = "2027-03-31", end = "2027-04-03").datesText())
        assertEquals("30 Dec 2027 – 2 Jan 2028", conference(start = "2027-12-30", end = "2028-01-02").datesText())
        assertNull(conference().datesText())
        assertEquals("Starts in 22 days", conference(start = "2027-02-01").startsText(TODAY))
        assertEquals("Starts tomorrow", conference(start = "2027-01-11").startsText(TODAY))
        assertEquals("On now", conference(start = "2027-01-08", end = "2027-01-11").startsText(TODAY))
        assertNull(conference(start = "2027-01-08", end = "2027-01-09").startsText(TODAY))
    }
}

class FilterTest {
    private val list = listOf(
        conference(1, "Finished", start = "2026-12-01"),
        conference(2, "Later", start = "2027-06-01", city = "Dhaka"),
        conference(3, "Sooner", start = "2027-02-01", city = "Cox’s Bazar", category = "Computing"),
        conference(4, "Open late", full = "2027-04-20", organizer = "KUET", category = "Computing"),
        conference(5, "Open soon", abstract = "2027-01-12", category = "Civil"),
        conference(6, "Unknown"),
        conference(7, "Finished before", start = "2026-10-01")
    )

    private fun ids(filter: ConferenceFilter) = list.matching(filter, TODAY).map { it.id }

    @Test fun `open deadlines first, finished ones only when asked for`() {
        assertEquals(listOf(5, 4, 3, 2, 6), ids(ConferenceFilter()))
        assertEquals(listOf(5, 4, 3, 2, 6, 1, 7), ids(ConferenceFilter(showFinished = true)))
        assertEquals(listOf(5, 4), ids(ConferenceFilter(openOnly = true)))
        assertEquals(listOf(4, 3), ids(ConferenceFilter(field = "Computing")))
    }

    @Test fun `search ignores case, quotes and word order`() {
        assertEquals(listOf(3), ids(ConferenceFilter("coxs bazar")))
        assertEquals(listOf(3), ids(ConferenceFilter("Cox's")))
        assertEquals(listOf(4), ids(ConferenceFilter("  kuet open ")))
        assertEquals(emptyList<Int>(), ids(ConferenceFilter("nothing like it")))
    }
}

class CalendarTest {
    @Test fun `two deadlines on one day are two events with different keys`() {
        val events = listOf(conference(abstract = "2027-04-20", full = "2027-04-20")).calendarEvents()
        assertEquals(2, events.map { it.key }.distinct().size)
        assertEquals(2, events.inMonth(YearMonth.of(2027, 4)).size)
        assertEquals(0, events.inMonth(YearMonth.of(2027, 5)).size)
    }

    @Test fun `a conference across two months is in both, a wrong end date is cut`() {
        val event = listOf(conference(start = "2027-03-31", end = "2027-04-03")).calendarEvents()
        assertEquals(1, event.inMonth(YearMonth.of(2027, 3)).size)
        assertEquals(1, event.inMonth(YearMonth.of(2027, 4)).size)
        assertTrue(LocalDate.parse("2027-04-03") in event[0] && LocalDate.parse("2027-04-04") !in event[0])
        assertEquals("2027-01-15".toDate(), listOf(conference(start = "2027-01-01", end = "2029-01-01")).calendarEvents()[0].until)
    }
}

class OutsideTest {
    @Test fun `only web addresses are opened`() {
        assertEquals("https://x.org", webAddress(" https://x.org "))
        for (bad in listOf(null, "", "x.org", "intent://x", "javascript:alert(1)", "file:///etc")) assertNull(webAddress(bad))
    }

    @Test fun `calendar entry`() {
        assertEquals("Full paper deadline: Conf", calendarEntry(conference(full = "2027-02-01", start = "2027-05-01"), TODAY)?.first)
        assertEquals("Conf", calendarEntry(conference(full = "2027-01-01", start = "2027-05-01"), TODAY)?.first)
        assertNull(calendarEntry(conference(full = "2027-01-01"), TODAY))
    }

    @Test fun `shared text has only what is known`() {
        assertEquals("Conf", shareText(conference()))
        assertEquals("Conf\n1 May 2027, Dhaka\nFull paper deadline: 1 Feb 2027", shareText(conference(full = "2027-02-01", start = "2027-05-01", city = "Dhaka")))
    }
}

class StarterListTest {
    @Test fun `the list inside the app can be read`() {
        val list = NetworkModule.json.decodeFromString<StarterList>(File("src/main/assets/conferences.json").readText())
        assertTrue(list.saved.toDate() != null)
        assertTrue(list.conferences.size > 30)
        list.conferences.map { it.toEntity() }.let { it.calendarEvents(); it.matching(ConferenceFilter("a"), TODAY) }
    }
}
