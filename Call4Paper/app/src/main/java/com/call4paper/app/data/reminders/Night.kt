package com.call4paper.app.data.reminders

import com.call4paper.app.data.conferences.Deadline
import com.call4paper.app.data.conferences.Status
import com.call4paper.app.data.conferences.daysLeftText
import com.call4paper.app.data.conferences.deadlines
import com.call4paper.app.data.conferences.status
import com.call4paper.app.data.conferences.text
import com.call4paper.app.data.local.ConferenceEntity
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime

/** When the phone tells about the bookmarks. */
val NIGHT: LocalTime = LocalTime.of(21, 0)

/** How many lines a notification has room for. */
private const val LINES = 6

/**
 * Tonight's notification. It opens [conferenceId], or the bookmarks when it is about
 * several. [told] is what the user knows once it has been shown.
 */
data class Night(val title: String, val body: String, val conferenceId: Int?, val told: Set<String>)

private fun ConferenceEntity.place(deadline: Deadline) = "$id/${deadline.type}/"

/**
 * The open deadlines of the [bookmarked] conferences: first those that moved since they
 * were [told], then the next one of each conference, soonest first. Null when none is open.
 */
fun nightOf(bookmarked: List<ConferenceEntity>, told: Set<String>, today: LocalDate): Night? {
    val open = bookmarked.flatMap { c -> c.deadlines().filter { it.date >= today }.map { c to it } }
    val moved = open.mapNotNull { (c, deadline) ->
        val before = told.firstOrNull { it.startsWith(c.place(deadline)) }?.substringAfterLast('/')?.let(LocalDate::parse)
        if (before == null || before == deadline.date) null
        else "${c.title}: ${deadline.type.label.lowercase()} moved from ${before.text()} to ${deadline.date.text()}"
    }
    val next = bookmarked.mapNotNull { c -> (c.status(today) as? Status.Open)?.let { c to it } }.sortedBy { it.second.daysLeft }
    val (first, soonest) = next.firstOrNull() ?: return null
    val lines = moved + next.map { (c, status) -> "${daysLeftText(status.daysLeft)}: ${c.title}, ${status.deadline.type.label.lowercase()}" }
    return Night(
        title = when {
            moved.size == 1 -> "A bookmarked deadline moved"
            moved.size > 1 -> "${moved.size} bookmarked deadlines moved"
            next.size == 1 -> "${daysLeftText(soonest.daysLeft)}: ${first.title}"
            else -> "Your ${next.size} bookmarks: ${daysLeftText(soonest.daysLeft).replaceFirstChar(Char::lowercase)}"
        },
        body = when {
            moved.isEmpty() && next.size == 1 -> "${soonest.deadline.type.label}, ${soonest.deadline.date.text()}"
            lines.size <= LINES -> lines.joinToString("\n")
            else -> (lines.take(LINES - 1) + "and ${lines.size - LINES + 1} more").joinToString("\n")
        },
        conferenceId = first.id.takeIf { next.size == 1 },
        told = open.map { (c, deadline) -> c.place(deadline) + deadline.date }.toSet()
    )
}

/** The next time to tell. A night that was missed, as by a phone that was off, is made up for before midnight. */
fun nextNight(now: LocalDateTime, lastNight: LocalDate?): LocalDateTime {
    val today = now.toLocalDate()
    return when {
        now.toLocalTime() < NIGHT -> today.atTime(NIGHT)
        lastNight != null && lastNight >= today -> today.plusDays(1).atTime(NIGHT)
        else -> now
    }
}
