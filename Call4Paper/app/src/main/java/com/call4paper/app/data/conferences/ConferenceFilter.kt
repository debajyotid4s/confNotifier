package com.call4paper.app.data.conferences

import com.call4paper.app.data.local.ConferenceEntity
import java.text.Normalizer
import java.time.LocalDate
import java.util.Locale

/** What the Upcoming screen shows. Finished conferences are left out unless asked for. */
data class ConferenceFilter(
    val query: String = "",
    val field: String? = null,
    val openOnly: Boolean = false,
    val showFinished: Boolean = false
)

/** The conferences that match, the most urgent first and the finished ones last. */
fun List<ConferenceEntity>.matching(filter: ConferenceFilter, today: LocalDate): List<ConferenceEntity> {
    val words = searchable(filter.query).split(' ').filter { it.isNotEmpty() }
    return filter { c ->
        val text = searchable(listOfNotNull(c.title, c.organizer, c.city, c.category).joinToString(" "))
        words.all { it in text } &&
            (filter.field == null || c.category == filter.field) &&
            (!filter.openOnly || c.status(today) is Status.Open) &&
            (filter.showFinished || !c.isOver(today))
    }.sortedWith(byUrgency(today))
}

/** Open deadlines by date, then what is still to come by its start, then what is over, latest first. */
private fun byUrgency(today: LocalDate): Comparator<ConferenceEntity> =
    compareBy<ConferenceEntity> { c ->
        when {
            c.status(today) is Status.Open -> 0
            !c.isOver(today) -> 1
            else -> 2
        }
    }.thenBy { c ->
        val open = (c.status(today) as? Status.Open)?.deadline?.date
        val day = (open ?: c.start ?: c.deadlines().lastOrNull()?.date)?.toEpochDay() ?: Long.MAX_VALUE
        if (c.isOver(today)) -day else day
    }.thenBy { it.title }

/** Lower case, without accents and typographic quotes, so "Coxs", "Cox's" and "Cox’s" are one word. */
private fun searchable(text: String): String =
    Normalizer.normalize(text, Normalizer.Form.NFD)
        .filter { it.isLetterOrDigit() || it.isWhitespace() || it == '-' }
        .lowercase(Locale.ROOT)
