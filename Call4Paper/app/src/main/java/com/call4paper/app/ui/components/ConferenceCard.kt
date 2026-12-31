package com.call4paper.app.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.call4paper.app.R
import com.call4paper.app.data.conferences.Status
import com.call4paper.app.data.conferences.SyncProblem
import com.call4paper.app.data.conferences.SyncState
import com.call4paper.app.data.conferences.datesText
import com.call4paper.app.data.conferences.deadlines
import com.call4paper.app.data.conferences.startsText
import com.call4paper.app.data.conferences.status
import com.call4paper.app.data.conferences.text
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.ui.theme.MonoText
import com.call4paper.app.ui.theme.colors
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/** The day the screens show, so that every part of them means the same one. */
val LocalToday = compositionLocalOf<LocalDate> { LocalDate.now() }

/** From this many days on, an open deadline is urgent. */
private const val URGENT_DAYS = 7L

@Composable
fun StatusPill(status: Status) = when (status) {
    is Status.Open ->
        if (status.daysLeft <= URGENT_DAYS) Pill("Closing soon", colors.warn, colors.warnSoft)
        else Pill("Open", colors.good, colors.goodSoft)
    Status.NotAnnounced -> Pill("Not announced", colors.inkSoft, colors.shade)
    Status.Closed -> Pill("Closed", colors.inkSoft, colors.shade)
    Status.Finished -> Pill("Finished", colors.inkSoft, colors.shade)
}

/** What a row under the title says about a conference that takes no papers now. */
@Composable
private fun statusLine(c: ConferenceEntity, status: Status): String = c.startsText(LocalToday.current) ?: when (status) {
    Status.NotAnnounced -> "No deadline announced yet"
    Status.Finished -> "The conference is over"
    else -> "Submission is closed"
}

@Composable
fun ConferenceCard(c: ConferenceEntity, bookmarked: Boolean, onOpen: () -> Unit, onBookmark: (Boolean) -> Unit) {
    val today = LocalToday.current
    val status = c.status(today)
    Panel(onClick = onOpen, padding = PaddingValues(start = 18.dp, top = 14.dp, end = 8.dp, bottom = 8.dp)) {
        Row(Modifier.fillMaxWidth().padding(end = 10.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            SmallLabel(listOfNotNull(c.category, c.city).joinToString(" · "), Modifier.weight(1f), maxLines = 1)
            StatusPill(status)
        }
        Text(c.title, Modifier.padding(end = 10.dp), style = MaterialTheme.typography.titleMedium, maxLines = 3, overflow = TextOverflow.Ellipsis)
        if (status is Status.Open) NextDeadline(status)
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                if (status is Status.Open) c.deadlines().filter { it != status.deadline }.forEach {
                    Fact(it.type.label, it.date.text() + if (it.date < today) ", passed" else "")
                }
                Fact("Conference", c.datesText() ?: "Not announced")
                if (status !is Status.Open) Text(statusLine(c, status), style = MaterialTheme.typography.bodySmall, color = colors.inkSoft)
            }
            BookmarkButton(c.title, bookmarked, onBookmark)
        }
    }
}

/** The date to make next: the first thing to see on a card. */
@Composable
private fun NextDeadline(open: Status.Open) {
    Row(
        Modifier.fillMaxWidth().padding(top = 2.dp, end = 10.dp).background(open.softColor, RoundedCornerShape(10.dp)).padding(horizontal = 14.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            SmallLabel("${open.deadline.type.label} deadline", color = open.color)
            Text(open.deadline.date.text(), style = MonoText.date, color = colors.ink)
        }
        Column(horizontalAlignment = Alignment.End) {
            Text("${open.daysLeft}", style = MonoText.big, color = open.color)
            Text(if (open.daysLeft == 1L) "day left" else "days left", style = MaterialTheme.typography.labelMedium, color = colors.ink)
        }
    }
}

/** A date with its name. The names take the same width, so the dates stand below each other; large text may need more. */
@Composable
private fun Fact(label: String, value: String) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(label, Modifier.widthIn(min = 84.dp).alignByBaseline(), style = MaterialTheme.typography.bodySmall, color = colors.inkSoft, maxLines = 1)
        Text(value, Modifier.weight(1f).alignByBaseline(), style = MonoText.body, color = colors.ink)
    }
}

/** The colour of the days that are left. */
val Status.Open.color: Color
    @Composable get() = if (daysLeft <= URGENT_DAYS) colors.warn else colors.accent

private val Status.Open.softColor: Color
    @Composable get() = if (daysLeft <= URGENT_DAYS) colors.warnSoft else colors.accentSoft

@Composable
private fun BookmarkButton(title: String, bookmarked: Boolean, onBookmark: (Boolean) -> Unit) {
    IconToggleButton(bookmarked, onBookmark) {
        Icon(
            painterResource(if (bookmarked) R.drawable.ic_bookmarked else R.drawable.ic_bookmark),
            contentDescription = "Bookmark $title",
            tint = if (bookmarked) colors.accent else colors.inkFaint
        )
    }
}

private val TIME = DateTimeFormatter.ofPattern("d MMM yyyy, HH:mm", Locale.ENGLISH)

private fun Long.moment() = Instant.ofEpochMilli(this).atZone(ZoneId.systemDefault())

/** Tells the user why the list may be old. Takes no room when all is well. */
fun LazyListScope.syncNotice(sync: SyncState, onRetry: () -> Unit) {
    if (sync.waking || sync.problem != null) item(key = "sync") { SyncNotice(sync, onRetry) }
}

@Composable
private fun SyncNotice(sync: SyncState, onRetry: () -> Unit) {
    val list = if (sync.updatedAt == 0L) "" else " You see the list of ${sync.updatedAt.moment().toLocalDate().text()}."
    when {
        sync.waking -> Notice("Waking up the server, which can take a minute.$list", colors.inkSoft, colors.shade, busy = true)
        sync.problem == SyncProblem.OFFLINE -> Notice("No connection.$list", colors.warn, colors.warnSoft, action = "Try again", onAction = onRetry)
        sync.problem == SyncProblem.SERVER -> Notice("The server has a problem.$list", colors.warn, colors.warnSoft, action = "Try again", onAction = onRetry)
    }
}

@Composable
fun UpdatedLine(sync: SyncState) {
    if (sync.updatedAt > 0) Text(
        "List updated ${sync.updatedAt.moment().format(TIME)}. Always check a date on the conference's own website.",
        Modifier.padding(top = 8.dp), style = MaterialTheme.typography.bodySmall, color = colors.inkFaint
    )
}
