package com.call4paper.app.ui.bookmarks

import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import com.call4paper.app.data.conferences.ConferenceFilter
import com.call4paper.app.data.conferences.SyncState
import com.call4paper.app.data.conferences.matching
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.ui.components.ConferenceCard
import com.call4paper.app.ui.components.EmptyPanel
import com.call4paper.app.ui.components.LocalToday
import com.call4paper.app.ui.components.Notice
import com.call4paper.app.ui.components.Page
import com.call4paper.app.ui.components.PageTitle
import com.call4paper.app.ui.components.syncNotice
import com.call4paper.app.ui.theme.colors

@Composable
fun BookmarksScreen(
    conferences: List<ConferenceEntity>,
    bookmarked: Set<Int>,
    signedIn: Boolean,
    loading: Boolean,
    sync: SyncState,
    onRefresh: () -> Unit,
    onOpen: (Int) -> Unit,
    onBookmark: (Int, Boolean) -> Unit,
    onSignIn: () -> Unit,
    onFind: () -> Unit
) {
    val today = LocalToday.current
    val shown = remember(conferences, bookmarked, today) {
        conferences.filter { it.id in bookmarked }.matching(ConferenceFilter(showFinished = true), today)
    }
    Page(sync.refreshing, onRefresh) {
        item { PageTitle("Saved by you", "Bookmarks") }
        syncNotice(sync, onRefresh)
        when {
            !signedIn -> item {
                EmptyPanel(
                    "Keep the conferences you care about",
                    "Sign in to bookmark a conference. Every night the app then tells you how many days are left, and whether the deadline has moved.",
                    "Sign in", onSignIn
                )
            }
            shown.isEmpty() && loading -> item { Notice("Loading your bookmarks", colors.inkSoft, colors.shade, busy = true) }
            shown.isEmpty() -> item {
                EmptyPanel("No bookmarks yet", "Tap the ribbon on a conference to save it here.", "Find a conference", onFind)
            }
            else -> {
                items(shown, key = { it.id }) { c -> ConferenceCard(c, true, { onOpen(c.id) }, { onBookmark(c.id, it) }) }
                item {
                    Row(Modifier.fillMaxWidth()) {
                        Text(
                            "Every night after 9 the app tells you how many days are left.",
                            style = MaterialTheme.typography.bodySmall, color = colors.inkFaint
                        )
                    }
                }
            }
        }
    }
}
