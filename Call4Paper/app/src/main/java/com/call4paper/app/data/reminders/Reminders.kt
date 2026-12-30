package com.call4paper.app.data.reminders

import com.call4paper.app.data.conferences.Deadline
import com.call4paper.app.data.conferences.deadlines
import com.call4paper.app.data.local.ConferenceEntity
import java.time.LocalDate
import java.time.temporal.ChronoUnit

/** The user is reminded this many days before a deadline. */
val REMINDER_DAYS = listOf(7L, 3L, 1L)

data class Reminder(val conference: ConferenceEntity, val deadline: Deadline, val daysLeft: Long) {
    /** The reminder of [REMINDER_DAYS] this one is, possibly late because the phone was off. */
    private val step = REMINDER_DAYS.last { daysLeft <= it }

    /** A deadline that moves gets its reminders again. */
    val key: String get() = "${deadline.date}/${conference.id}/${deadline.type}/$step"
}

/** The reminders to show today for the [bookmarked] conferences, without those already [sent]. */
fun dueReminders(bookmarked: List<ConferenceEntity>, sent: Set<String>, today: LocalDate): List<Reminder> =
    bookmarked.flatMap { c ->
        c.deadlines().mapNotNull { deadline ->
            val days = ChronoUnit.DAYS.between(today, deadline.date)
            if (days in 0..REMINDER_DAYS.first()) Reminder(c, deadline, days) else null
        }
    }.filter { it.key !in sent }.sortedBy { it.deadline.date }

/** The keys still needed: a deadline that has passed is never reminded of again. */
fun Set<String>.stillNeeded(today: LocalDate): Set<String> =
    filterTo(HashSet()) { it.substringBefore('/') >= today.toString() }
