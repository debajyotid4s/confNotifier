package com.call4paper.app.ui.conference

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.call4paper.app.R
import com.call4paper.app.data.conferences.DeadlineType
import com.call4paper.app.data.conferences.Status
import com.call4paper.app.data.conferences.SyncState
import com.call4paper.app.data.conferences.datesText
import com.call4paper.app.data.conferences.deadlines
import com.call4paper.app.data.conferences.startsText
import com.call4paper.app.data.conferences.status
import com.call4paper.app.data.conferences.text
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.ui.addToCalendar
import com.call4paper.app.ui.calendarEntry
import com.call4paper.app.ui.components.EmptyPanel
import com.call4paper.app.ui.components.LocalToday
import com.call4paper.app.ui.components.MainButton
import com.call4paper.app.ui.components.Notice
import com.call4paper.app.ui.components.Page
import com.call4paper.app.ui.components.Panel
import com.call4paper.app.ui.components.RoundButton
import com.call4paper.app.ui.components.SecondButton
import com.call4paper.app.ui.components.SmallLabel
import com.call4paper.app.ui.components.StatusPill
import com.call4paper.app.ui.components.color
import com.call4paper.app.ui.components.syncNotice
import com.call4paper.app.ui.components.UpdatedLine
import com.call4paper.app.ui.openWebsite
import com.call4paper.app.ui.share
import com.call4paper.app.ui.theme.MonoText
import com.call4paper.app.ui.theme.colors
import com.call4paper.app.ui.webAddress

/** [conference] is null while it is loaded, or when [problem] says why it cannot be shown. */
@Composable
fun ConferenceScreen(
    conference: ConferenceEntity?,
    problem: String?,
    bookmarked: Boolean,
    sync: SyncState,
    onRefresh: () -> Unit,
    onBack: () -> Unit,
    onBookmark: (Boolean) -> Unit,
    onMessage: (String) -> Unit
) {
    val ctx = LocalContext.current
    Page(sync.refreshing, onRefresh) {
        item {
            Row(Modifier.fillMaxWidth()) {
                RoundButton(R.drawable.ic_back, "Back", onBack)
                Spacer(Modifier.weight(1f))
                if (conference != null) RoundButton(R.drawable.ic_share, "Share", { ctx.share(conference) })
            }
        }
        syncNotice(sync, onRefresh)
        if (conference == null) item {
            if (problem == null) Notice("Loading the conference", colors.inkSoft, colors.shade, busy = true)
            else EmptyPanel("Not available", problem, "Try again", onRefresh)
        } else {
            item { Heading(conference) }
            item { Dates(conference) }
            item { Actions(conference, bookmarked, onBookmark, onMessage) }
            conference.description?.takeIf { it.isNotBlank() }?.let { text ->
                item {
                    Column(Modifier.padding(top = 12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        SmallLabel("About")
                        Text(text, style = MaterialTheme.typography.bodyLarge, color = colors.inkSoft)
                    }
                }
            }
            item { UpdatedLine(sync) }
        }
    }
}

@Composable
private fun Heading(c: ConferenceEntity) {
    val today = LocalToday.current
    val status = c.status(today)
    Column(Modifier.padding(top = 8.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            c.category?.let { SmallLabel(it, maxLines = 1); Spacer(Modifier.width(12.dp)) }
            StatusPill(status)
        }
        Text(c.title, style = MaterialTheme.typography.headlineMedium, color = colors.ink, modifier = Modifier.semantics { heading() })
        if (status is Status.Open) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            Text("${status.daysLeft}", style = MonoText.huge, color = status.color)
            Text(
                (if (status.daysLeft == 1L) "day left\n" else "days left\n") + "${status.deadline.type.label.lowercase()} submission",
                style = MaterialTheme.typography.bodyLarge, color = colors.inkSoft
            )
        } else c.startsText(today)?.let { Text(it, style = MaterialTheme.typography.bodyLarge, color = colors.inkSoft) }
    }
}

private val DeadlineType.row get() = "$label deadline"

@Composable
private fun Dates(c: ConferenceEntity) {
    val today = LocalToday.current
    val next = c.status(today) as? Status.Open
    val rows = buildList<Triple<String, String, String?>> {
        c.deadlines().sortedBy { it.type }.forEach { d ->
            val note = listOfNotNull(
                if (d.date < today) "Passed" else null,
                d.extendedFrom?.let { "Extended from ${it.text()}" }
            ).joinToString(". ")
            add(Triple(d.type.row, d.date.text(), note.ifEmpty { null }))
        }
        if (isEmpty()) add(Triple("Deadline", "Not announced", null))
        add(Triple("Conference", c.datesText() ?: "Not announced", null))
        c.city?.let { add(Triple("Place", it, null)) }
        c.organizer?.let { add(Triple("Organizer", it, null)) }
    }
    Panel(padding = PaddingValues(horizontal = 18.dp, vertical = 6.dp)) {
        rows.forEachIndexed { i, (label, value, note) ->
            if (i > 0) HorizontalDivider(color = colors.line)
            Column(Modifier.padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                SmallLabel(label)
                if (next != null && label == next.deadline.type.row) Text(value, style = MonoText.date, color = next.color)
                else Text(value, style = MaterialTheme.typography.bodyLarge, color = colors.ink)
                note?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = colors.inkSoft) }
            }
        }
    }
}

@Composable
private fun Actions(c: ConferenceEntity, bookmarked: Boolean, onBookmark: (Boolean) -> Unit, onMessage: (String) -> Unit) {
    val ctx = LocalContext.current
    val entry = calendarEntry(c, LocalToday.current)
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        MainButton(
            if (bookmarked) "Bookmarked" else "Bookmark", { onBookmark(!bookmarked) }, Modifier.fillMaxWidth(),
            icon = if (bookmarked) R.drawable.ic_bookmarked else R.drawable.ic_bookmark
        )
        webAddress(c.website)?.let { address ->
            SecondButton("Conference website", {
                if (!ctx.openWebsite(address)) onMessage("This phone has no browser to open the website")
            }, Modifier.fillMaxWidth(), icon = R.drawable.ic_open)
        }
        if (entry != null) SecondButton("Add to my calendar", {
            if (!ctx.addToCalendar(c, entry)) onMessage("This phone has no calendar app")
        }, Modifier.fillMaxWidth(), icon = R.drawable.ic_calendar)
    }
}
