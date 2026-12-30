package com.call4paper.app.data.conferences

import com.call4paper.app.data.local.ConferenceEntity
import java.time.LocalDate
import java.time.YearMonth

/** Something to mark in the calendar: a deadline (one day), or a conference from [date] to [until]. */
data class CalendarEvent(
    val conference: ConferenceEntity,
    val date: LocalDate,
    val until: LocalDate = date,
    /** Null for the conference itself. */
    val deadline: DeadlineType? = null
) {
    val key: String get() = "${conference.id}/${deadline ?: "days"}"
    operator fun contains(day: LocalDate): Boolean = day in date..until
}

/** No conference lasts this long: a later end date is a mistake and must not fill the calendar. */
private const val MAX_DAYS = 14L

/** Every deadline and conference, by date. */
fun List<ConferenceEntity>.calendarEvents(): List<CalendarEvent> = flatMap { c ->
    val deadlines = c.deadlines().map { CalendarEvent(c, it.date, deadline = it.type) }
    val days = c.start?.let { from -> CalendarEvent(c, from, minOf(c.end ?: from, from.plusDays(MAX_DAYS))) }
    deadlines + listOfNotNull(days)
}.sortedWith(compareBy({ it.date }, { it.conference.title }, { it.deadline }))

/** The events with at least one day in [month]. */
fun List<CalendarEvent>.inMonth(month: YearMonth): List<CalendarEvent> =
    filter { it.date <= month.atEndOfMonth() && it.until >= month.atDay(1) }
