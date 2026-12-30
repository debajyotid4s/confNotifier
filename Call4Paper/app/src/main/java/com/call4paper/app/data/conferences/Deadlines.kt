package com.call4paper.app.data.conferences

import com.call4paper.app.data.local.ConferenceEntity
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale

enum class DeadlineType(val label: String) {
    ABSTRACT("Abstract"),
    FULL_PAPER("Full paper")
}

/** A submission deadline. [extendedFrom] is the date first announced, when it was earlier. */
data class Deadline(val type: DeadlineType, val date: LocalDate, val extendedFrom: LocalDate? = null)

/** Where a conference stands today. */
sealed interface Status {
    /** Papers can still be submitted: [deadline] is the next one to make. */
    data class Open(val deadline: Deadline, val daysLeft: Long) : Status
    data object NotAnnounced : Status
    data object Closed : Status
    /** The conference itself is over. */
    data object Finished : Status
}

/** A date of the API, "2027-04-20". Null when it is missing or not a date. */
fun String?.toDate(): LocalDate? = this?.let { runCatching { LocalDate.parse(it) }.getOrNull() }

val ConferenceEntity.start: LocalDate? get() = startDate.toDate()
val ConferenceEntity.end: LocalDate? get() = endDate.toDate()?.takeIf { end -> start.let { it == null || end >= it } } ?: start

/** The submission deadlines the conference has announced, soonest first. */
fun ConferenceEntity.deadlines(): List<Deadline> = listOfNotNull(
    deadline(DeadlineType.ABSTRACT, abstractDeadline, abstractDeadlinePrevious),
    deadline(DeadlineType.FULL_PAPER, fullPaperDeadline, fullPaperDeadlinePrevious)
).sortedBy { it.date }

private fun deadline(type: DeadlineType, date: String?, previous: String?): Deadline? =
    date.toDate()?.let { day -> Deadline(type, day, previous.toDate()?.takeIf { it < day }) }

/**
 * Works out the status on the phone, not from the API's `status`: a saved list may be
 * shown days later. Once the abstract deadline has passed, the full paper one counts.
 */
fun ConferenceEntity.status(today: LocalDate): Status {
    if (end?.isBefore(today) == true) return Status.Finished
    val deadlines = deadlines()
    val next = deadlines.firstOrNull { it.date >= today }
    return when {
        next != null -> Status.Open(next, ChronoUnit.DAYS.between(today, next.date))
        deadlines.isEmpty() -> Status.NotAnnounced
        else -> Status.Closed
    }
}

/** Nothing is left to come: no open deadline, and the conference (or its last known date) has passed. */
fun ConferenceEntity.isOver(today: LocalDate): Boolean {
    val lastDay = end ?: deadlines().lastOrNull()?.date ?: return false
    return lastDay < today
}

private val DAY = DateTimeFormatter.ofPattern("d MMM yyyy", Locale.ENGLISH)
private val DAY_OF_YEAR = DateTimeFormatter.ofPattern("d MMM", Locale.ENGLISH)
private val LONG_DAY = DateTimeFormatter.ofPattern("EEEE, d MMMM yyyy", Locale.ENGLISH)

/** "20 Apr 2027" */
fun LocalDate.text(): String = format(DAY)

/** "Tuesday, 20 April 2027" */
fun LocalDate.longText(): String = format(LONG_DAY)

/** "21–23 Jan 2027", or null when the dates are not known. */
fun ConferenceEntity.datesText(): String? {
    val from = start ?: return null
    val to = end ?: from
    return when {
        from == to -> from.text()
        from.year != to.year -> "${from.text()} – ${to.text()}"
        from.month != to.month -> "${from.format(DAY_OF_YEAR)} – ${to.text()}"
        else -> "${from.dayOfMonth}–${to.text()}"
    }
}

/** "Starts in 22 days", or null when it has started or the date is not known. */
fun ConferenceEntity.startsText(today: LocalDate): String? {
    val from = start ?: return null
    val to = end ?: from
    return when (val days = ChronoUnit.DAYS.between(today, from)) {
        0L -> "Starts today"
        1L -> "Starts tomorrow"
        else -> if (days > 1) "Starts in $days days" else if (to >= today) "On now" else null
    }
}

/** "3 days left", for a deadline. */
fun daysLeftText(days: Long): String = when (days) {
    0L -> "Due today"
    1L -> "Due tomorrow"
    else -> "$days days left"
}
