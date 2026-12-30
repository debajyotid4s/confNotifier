package com.call4paper.app

import com.call4paper.app.data.bookmarks.applyUnsent
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.data.reminders.dueReminders
import com.call4paper.app.data.reminders.stillNeeded
import com.call4paper.app.data.update.isNewer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate

class RemindersTest {
    private val deadline = LocalDate.parse("2027-04-20")
    private val conference = ConferenceEntity(1, "Conf", fullPaperDeadline = "2027-04-20")

    /** Runs once a day from [from] days before to [to] days after, and returns the days with a reminder. */
    private fun remindedOn(from: Int, to: Int, skipped: Set<Int> = emptySet()): List<Int> {
        var sent = emptySet<String>()
        return (from downTo -to).filter { left ->
            if (left in skipped) return@filter false
            val due = dueReminders(listOf(conference), sent, deadline.minusDays(left.toLong()))
            sent = sent + due.map { it.key }
            due.isNotEmpty()
        }
    }

    @Test fun `7, 3 and 1 days before, each once`() = assertEquals(listOf(7, 3, 1), remindedOn(20, 5))

    @Test fun `a phone that was off catches up`() {
        assertEquals(listOf(6, 2, 0), remindedOn(20, 5, skipped = setOf(7, 3, 1)))
        assertEquals("one reminder, not three", listOf(1), remindedOn(20, 5, skipped = (2..10).toSet()))
    }

    @Test fun `a moved deadline is reminded of again`() {
        val today = LocalDate.parse("2027-04-19")
        val sent = dueReminders(listOf(conference), emptySet(), today).map { it.key }.toSet()
        val moved = conference.copy(fullPaperDeadline = "2027-04-26")
        assertEquals(7L, dueReminders(listOf(moved), sent, today).single().daysLeft)
    }

    @Test fun `old keys are dropped`() {
        val keys = dueReminders(listOf(conference), emptySet(), deadline).map { it.key }.toSet()
        assertEquals(keys, keys.stillNeeded(deadline))
        assertEquals(emptySet<String>(), keys.stillNeeded(deadline.plusDays(1)))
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
}
