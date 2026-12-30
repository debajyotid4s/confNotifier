package com.call4paper.app.ui

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.CalendarContract
import android.provider.CalendarContract.Events
import com.call4paper.app.data.conferences.Status
import com.call4paper.app.data.conferences.datesText
import com.call4paper.app.data.conferences.deadlines
import com.call4paper.app.data.conferences.end
import com.call4paper.app.data.conferences.start
import com.call4paper.app.data.conferences.status
import com.call4paper.app.data.conferences.text
import com.call4paper.app.data.local.ConferenceEntity
import java.time.LocalDate
import java.time.ZoneOffset

/** Opens another app. False when the phone has none that can do it. */
private fun Context.open(intent: Intent): Boolean = try {
    startActivity(intent)
    true
} catch (e: ActivityNotFoundException) {
    false
}

/** Only web pages: an address comes from a website the scraper read, so it could be anything. */
fun webAddress(text: String?): String? = text?.trim()?.takeIf { it.startsWith("https://", true) || it.startsWith("http://", true) }

fun Context.openWebsite(address: String): Boolean = open(Intent(Intent.ACTION_VIEW, Uri.parse(address)))

/** What the share button sends. */
fun shareText(c: ConferenceEntity): String = listOfNotNull(
    c.title,
    c.datesText()?.let { dates -> listOfNotNull(dates, c.city).joinToString(", ") },
    *c.deadlines().map { "${it.type.label} deadline: ${it.date.text()}" }.toTypedArray(),
    webAddress(c.website)
).joinToString("\n")

fun Context.share(c: ConferenceEntity): Boolean = open(
    Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, shareText(c)), null)
)

/** The day worth a calendar entry: the next deadline, else the conference. Null when all is past. */
fun calendarEntry(c: ConferenceEntity, today: LocalDate): Triple<String, LocalDate, LocalDate>? {
    val open = c.status(today) as? Status.Open
    val from = c.start
    return when {
        open != null -> Triple("${open.deadline.type.label} deadline: ${c.title}", open.deadline.date, open.deadline.date)
        from != null && from >= today -> Triple(c.title, from, c.end ?: from)
        else -> null
    }
}

fun Context.addToCalendar(c: ConferenceEntity, entry: Triple<String, LocalDate, LocalDate>): Boolean {
    // An all-day event is stored in UTC and ends at midnight after its last day.
    fun LocalDate.millis() = atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()
    val (title, from, to) = entry
    return open(
        Intent(Intent.ACTION_INSERT, Events.CONTENT_URI)
            .putExtra(Events.TITLE, title)
            .putExtra(CalendarContract.EXTRA_EVENT_ALL_DAY, true)
            .putExtra(CalendarContract.EXTRA_EVENT_BEGIN_TIME, from.millis())
            .putExtra(CalendarContract.EXTRA_EVENT_END_TIME, to.plusDays(1).millis())
            .putExtra(Events.EVENT_LOCATION, c.city)
            .putExtra(Events.DESCRIPTION, webAddress(c.website))
    )
}
