package com.call4paper.app.ui.calendar

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.call4paper.app.R
import com.call4paper.app.data.conferences.CalendarEvent
import com.call4paper.app.data.conferences.Status
import com.call4paper.app.data.conferences.SyncState
import com.call4paper.app.data.conferences.calendarEvents
import com.call4paper.app.data.conferences.datesText
import com.call4paper.app.data.conferences.inMonth
import com.call4paper.app.data.conferences.longText
import com.call4paper.app.data.conferences.status
import com.call4paper.app.data.conferences.text
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.ui.components.ConferenceCard
import com.call4paper.app.ui.components.LocalToday
import com.call4paper.app.ui.components.Page
import com.call4paper.app.ui.components.PageTitle
import com.call4paper.app.ui.components.Panel
import com.call4paper.app.ui.components.RoundButton
import com.call4paper.app.ui.components.SectionTitle
import com.call4paper.app.ui.components.SmallLabel
import com.call4paper.app.ui.components.syncNotice
import com.call4paper.app.ui.components.TextAction
import com.call4paper.app.ui.components.UpdatedLine
import com.call4paper.app.ui.theme.MonoText
import com.call4paper.app.ui.theme.colors
import java.time.LocalDate
import java.time.YearMonth
import java.time.format.TextStyle
import java.util.Locale

private const val NEXT_DEADLINES = 5
private const val MONTHS_AHEAD = 12L

private fun YearMonth.name(style: TextStyle = TextStyle.FULL) = month.getDisplayName(style, Locale.ENGLISH)

@Composable
fun CalendarScreen(
    conferences: List<ConferenceEntity>,
    bookmarked: Set<Int>,
    sync: SyncState,
    onRefresh: () -> Unit,
    onOpen: (Int) -> Unit,
    onBookmark: (Int, Boolean) -> Unit,
    notices: LazyListScope.() -> Unit = {}
) {
    val today = LocalToday.current
    var month by rememberSaveable { mutableStateOf(YearMonth.from(today)) }
    var day by rememberSaveable { mutableStateOf<LocalDate?>(null) }
    val events = remember(conferences) { conferences.calendarEvents() }
    val inMonth = remember(events, month) { events.inMonth(month) }
    val next = remember(conferences, today) {
        conferences.mapNotNull { c -> (c.status(today) as? Status.Open)?.let { c to it.daysLeft } }.sortedBy { it.second }.take(NEXT_DEADLINES).map { it.first }
    }
    fun show(other: YearMonth) { month = other; day = null }

    Page(sync.refreshing, onRefresh) {
        item { PageTitle("Conferences in Bangladesh", "Calendar") }
        notices()
        syncNotice(sync, onRefresh)
        item {
            Panel(padding = PaddingValues(start = 10.dp, end = 10.dp, top = 12.dp, bottom = 14.dp)) {
                Row(Modifier.fillMaxWidth().padding(start = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("${month.name()} ${month.year}", Modifier.weight(1f), style = MaterialTheme.typography.headlineSmall)
                    if (month != YearMonth.from(today)) TextAction("Today") { show(YearMonth.from(today)) }
                    RoundButton(R.drawable.ic_left, "Previous month", { show(month.minusMonths(1)) })
                    Spacer(Modifier.width(8.dp))
                    RoundButton(R.drawable.ic_right, "Next month", { show(month.plusMonths(1)) })
                }
                MonthGrid(month, day, today, inMonth) { tapped -> day = tapped.takeIf { it != day } }
                Row(Modifier.padding(start = 8.dp), horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                    Legend("Deadline") { Box(Modifier.size(7.dp).background(colors.accent, CircleShape)) }
                    Legend("Conference") { Box(Modifier.size(16.dp, 12.dp).background(colors.accentSoft, RoundedCornerShape(4.dp))) }
                }
            }
        }
        item { MonthRow(YearMonth.from(today), month, events, ::show) }

        // The next deadlines belong to today, so only the current month has them. Below another
        // month they would look like deadlines of that month.
        val picked = day
        val start = picked == null && month == YearMonth.from(today)
        if (start) nextDeadlines(next, bookmarked, onOpen, onBookmark)
        when {
            picked != null -> events(picked.longText(), inMonth.filter { picked in it }, "Nothing on this day.", onOpen)
            start -> events("Still in ${month.name()}", inMonth.filter { it.until >= today }, "Nothing more this month.", onOpen)
            else -> events("In ${month.name()} ${month.year}", inMonth, "No deadline or conference this month.", onOpen)
        }
        item { UpdatedLine(sync) }
    }
}

private fun LazyListScope.events(title: String, shown: List<CalendarEvent>, none: String, onOpen: (Int) -> Unit) {
    item { SectionTitle(title) }
    if (shown.isEmpty()) item { Text(none, style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft) }
    items(shown, key = { "event/${it.key}" }) { EventRow(it, onOpen) }
}

private fun LazyListScope.nextDeadlines(next: List<ConferenceEntity>, bookmarked: Set<Int>, onOpen: (Int) -> Unit, onBookmark: (Int, Boolean) -> Unit) {
    if (next.isEmpty()) return
    item { SectionTitle("Next deadlines") }
    items(next, key = { "next/${it.id}" }) { c ->
        ConferenceCard(c, c.id in bookmarked, { onOpen(c.id) }, { onBookmark(c.id, it) })
    }
}

@Composable
private fun MonthGrid(month: YearMonth, selected: LocalDate?, today: LocalDate, events: List<CalendarEvent>, onDay: (LocalDate) -> Unit) {
    Column {
        Row(Modifier.fillMaxWidth().padding(vertical = 6.dp).clearAndSetSemantics {}) {
            listOf("Mo", "Tu", "We", "Th", "Fr", "Sa", "Su").forEach {
                Text(it, Modifier.weight(1f), style = MonoText.label, color = colors.inkFaint, textAlign = TextAlign.Center)
            }
        }
        val before = month.atDay(1).dayOfWeek.value - 1
        for (week in 0 until (before + month.lengthOfMonth() + 6) / 7) {
            Row(Modifier.fillMaxWidth()) {
                for (column in 0 until 7) {
                    val number = week * 7 + column - before + 1
                    if (number in 1..month.lengthOfMonth()) {
                        val date = month.atDay(number)
                        Day(date, date == selected, date == today, events.filter { date in it }, Modifier.weight(1f)) { onDay(date) }
                    } else Spacer(Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun Day(date: LocalDate, selected: Boolean, isToday: Boolean, events: List<CalendarEvent>, modifier: Modifier, onClick: () -> Unit) {
    val deadline = events.any { it.deadline != null }
    val conference = events.any { it.deadline == null }
    val shape = RoundedCornerShape(10.dp)
    val description = date.longText() + when (events.size) {
        0 -> ""
        1 -> ", 1 event"
        else -> ", ${events.size} events"
    }
    Box(
        modifier.height(48.dp).padding(2.dp).clip(shape)
            .background(if (selected) colors.ink else if (conference) colors.accentSoft else Color.Transparent)
            .then(if (isToday) Modifier.border(1.5.dp, colors.accent, shape) else Modifier)
            .selectable(selected, onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center
    ) {
        Text(
            "${date.dayOfMonth}", Modifier.clearAndSetSemantics {}, style = MonoText.body,
            color = if (selected) colors.paper else if (events.isNotEmpty()) colors.accent else colors.ink
        )
        if (deadline) Box(
            Modifier.align(Alignment.BottomCenter).padding(bottom = 5.dp).size(6.dp)
                .background(if (selected) colors.paper else colors.accent, CircleShape)
        )
    }
}

@Composable
private fun Legend(text: String, mark: @Composable () -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
        mark()
        Text(text, style = MaterialTheme.typography.bodySmall, color = colors.inkSoft)
    }
}

/** The coming year at a glance: a dot marks a month with something in it. */
@Composable
private fun MonthRow(first: YearMonth, open: YearMonth, events: List<CalendarEvent>, onMonth: (YearMonth) -> Unit) {
    LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        items((0..MONTHS_AHEAD).map { first.plusMonths(it) }, key = { it.toString() }) { month ->
            val marked = remember(events, month) { events.inMonth(month).isNotEmpty() }
            val selected = month == open
            Row(
                Modifier.height(48.dp).clip(CircleShape)
                    .background(if (selected) colors.ink else Color.Transparent)
                    .border(1.dp, if (selected) Color.Transparent else colors.line, CircleShape)
                    .selectable(selected) { onMonth(month) }
                    .padding(horizontal = 16.dp),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                val year = if (month.monthValue == 1) " ${month.year}" else ""
                Text(month.name(TextStyle.SHORT) + year, style = MaterialTheme.typography.labelMedium, color = if (selected) colors.paper else colors.ink)
                if (marked) Box(
                    Modifier.size(6.dp).background(if (selected) colors.paper else colors.accent, CircleShape)
                        .semantics { contentDescription = "has events" }
                )
            }
        }
    }
}

@Composable
private fun EventRow(event: CalendarEvent, onOpen: (Int) -> Unit) {
    val c = event.conference
    val passed = event.until < LocalToday.current
    Panel(onClick = { onOpen(c.id) }, padding = PaddingValues(horizontal = 18.dp, vertical = 14.dp)) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            SmallLabel(
                (event.deadline?.let { "${it.label} deadline" } ?: "Conference") + if (passed) " · passed" else "",
                Modifier.weight(1f), color = if (passed) colors.inkFaint else colors.accent
            )
            if (event.deadline == null) Text(c.datesText().orEmpty(), style = MonoText.label, color = colors.inkSoft)
            else Text(event.date.text(), style = MonoText.body, color = if (passed) colors.inkSoft else colors.ink)
        }
        Text(c.title, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
        c.city?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = colors.inkSoft) }
    }
}
