package com.call4paper.app.ui.upcoming

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import com.call4paper.app.R
import com.call4paper.app.data.conferences.ConferenceFilter
import com.call4paper.app.data.conferences.SyncState
import com.call4paper.app.data.conferences.isOver
import com.call4paper.app.data.conferences.matching
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.ui.components.ConferenceCard
import com.call4paper.app.ui.components.EmptyPanel
import com.call4paper.app.ui.components.LocalToday
import com.call4paper.app.ui.components.Page
import com.call4paper.app.ui.components.PageTitle
import com.call4paper.app.ui.components.SecondButton
import com.call4paper.app.ui.components.SmallLabel
import com.call4paper.app.ui.components.syncNotice
import com.call4paper.app.ui.components.UpdatedLine
import com.call4paper.app.ui.theme.colors

@Composable
fun UpcomingScreen(
    conferences: List<ConferenceEntity>,
    bookmarked: Set<Int>,
    sync: SyncState,
    onRefresh: () -> Unit,
    onOpen: (Int) -> Unit,
    onBookmark: (Int, Boolean) -> Unit
) {
    val today = LocalToday.current
    var query by rememberSaveable { mutableStateOf("") }
    var field by rememberSaveable { mutableStateOf<String?>(null) }
    var openOnly by rememberSaveable { mutableStateOf(false) }
    var finished by rememberSaveable { mutableStateOf(false) }

    val filter = ConferenceFilter(query, field, openOnly, finished)
    val shown = remember(conferences, filter, today) { conferences.matching(filter, today) }
    // Finished conferences that a search would also find are worth a hint.
    val hidden = remember(conferences, filter, today) {
        if (finished || openOnly) 0 else conferences.matching(filter.copy(showFinished = true), today).size - shown.size
    }
    val fields = remember(conferences, finished, today) {
        conferences.filter { finished || !it.isOver(today) }.mapNotNull { it.category }.distinct().sorted()
    }

    Page(sync.refreshing, onRefresh) {
        item { PageTitle("Conferences in Bangladesh", "Upcoming") }
        syncNotice(sync, onRefresh)
        item { SearchField(query) { query = it } }
        item {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                item { Chip("Open deadline", openOnly) { openOnly = !openOnly } }
                items(fields, key = { it }) { name -> Chip(name, field == name) { field = name.takeIf { it != field } } }
                item { Chip("Show finished", finished) { finished = !finished } }
            }
        }
        item { SmallLabel(if (shown.size == 1) "1 conference" else "${shown.size} conferences") }
        items(shown, key = { it.id }) { c ->
            ConferenceCard(c, c.id in bookmarked, { onOpen(c.id) }, { onBookmark(c.id, it) })
        }
        if (shown.isEmpty() && conferences.isNotEmpty()) item {
            EmptyPanel("No match", "No conference fits this search and these filters.", "Clear them") {
                query = ""; field = null; openOnly = false
            }
        }
        if (hidden > 0 && query.isNotBlank()) item {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
                SecondButton(if (hidden == 1) "Show 1 finished match" else "Show $hidden finished matches", { finished = true })
            }
        }
        item { UpdatedLine(sync) }
    }
}

@Composable
private fun SearchField(query: String, onQuery: (String) -> Unit) {
    val focus = LocalFocusManager.current
    OutlinedTextField(
        query, onQuery, Modifier.fillMaxWidth(),
        placeholder = { Text("Name, university or city", style = MaterialTheme.typography.bodyLarge) },
        leadingIcon = { Icon(painterResource(R.drawable.ic_search), null) },
        trailingIcon = if (query.isEmpty()) null else {
            { IconButton({ onQuery("") }) { Icon(painterResource(R.drawable.ic_close), "Clear the search") } }
        },
        singleLine = true,
        shape = CircleShape,
        textStyle = MaterialTheme.typography.bodyLarge,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        keyboardActions = KeyboardActions(onSearch = { focus.clearFocus() }),
        colors = OutlinedTextFieldDefaults.colors(
            unfocusedContainerColor = colors.card, focusedContainerColor = colors.card,
            unfocusedBorderColor = colors.lineStrong, unfocusedPlaceholderColor = colors.inkFaint, focusedPlaceholderColor = colors.inkFaint,
            unfocusedLeadingIconColor = colors.inkFaint, focusedLeadingIconColor = colors.accent
        )
    )
}

@Composable
private fun Chip(text: String, on: Boolean, onClick: () -> Unit) {
    FilterChip(
        on, onClick, label = { Text(text, style = MaterialTheme.typography.labelMedium) },
        modifier = Modifier.heightIn(min = 48.dp), shape = CircleShape,
        colors = FilterChipDefaults.filterChipColors(
            containerColor = colors.paper, labelColor = colors.ink,
            selectedContainerColor = colors.ink, selectedLabelColor = colors.paper
        ),
        border = FilterChipDefaults.filterChipBorder(true, on, borderColor = colors.lineStrong)
    )
}
