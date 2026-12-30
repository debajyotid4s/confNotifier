package com.call4paper.app.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedIconButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.call4paper.app.ui.theme.MonoText
import com.call4paper.app.ui.theme.colors
import java.util.Locale

val CardShape = RoundedCornerShape(14.dp)

/**
 * A scrolling screen, no wider than text is easy to read on a tablet. The spinner shows
 * only when the user pulled the page down: a refresh the app started by itself is quiet.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Page(
    refreshing: Boolean,
    onRefresh: () -> Unit,
    listState: LazyListState = rememberLazyListState(),
    content: LazyListScope.() -> Unit
) {
    var pulled by remember { mutableStateOf(false) }
    LaunchedEffect(refreshing) { if (!refreshing) pulled = false }
    PullToRefreshBox(
        isRefreshing = pulled && refreshing, onRefresh = { pulled = true; onRefresh() },
        modifier = Modifier.fillMaxSize().background(colors.paper)
    ) {
        PageList(listState, content)
    }
}

@Composable
fun PageList(listState: LazyListState = rememberLazyListState(), content: LazyListScope.() -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        LazyColumn(
            state = listState,
            modifier = Modifier.widthIn(max = 640.dp).fillMaxSize(),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 16.dp, bottom = 32.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
            content = content
        )
    }
}

@Composable
fun PageTitle(label: String, title: String) {
    Column(Modifier.padding(bottom = 4.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        SmallLabel(label)
        Text(title, style = MaterialTheme.typography.headlineLarge, color = colors.ink, modifier = Modifier.semantics { heading() })
    }
}

/** A label in small capitals. */
@Composable
fun SmallLabel(text: String, modifier: Modifier = Modifier, color: Color = colors.inkFaint, maxLines: Int = Int.MAX_VALUE) {
    Text(
        text.uppercase(Locale.ENGLISH), modifier, color = color, style = MonoText.label,
        maxLines = maxLines, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis
    )
}

@Composable
fun SectionTitle(text: String) {
    Text(
        text, style = MaterialTheme.typography.headlineSmall, color = colors.ink,
        modifier = Modifier.padding(top = 16.dp).semantics { heading() }
    )
}

/** The outlined card everything sits on. */
@Composable
fun Panel(
    modifier: Modifier = Modifier,
    onClick: (() -> Unit)? = null,
    padding: PaddingValues = PaddingValues(18.dp),
    content: @Composable ColumnScope.() -> Unit
) {
    val border = BorderStroke(1.dp, colors.line)
    val inside: @Composable () -> Unit = {
        Column(Modifier.fillMaxWidth().padding(padding), verticalArrangement = Arrangement.spacedBy(8.dp), content = content)
    }
    if (onClick == null) Surface(modifier.fillMaxWidth(), CardShape, colors.card, colors.ink, border = border, content = inside)
    else Surface(onClick, modifier.fillMaxWidth(), shape = CardShape, color = colors.card, contentColor = colors.ink, border = border, content = inside)
}

@Composable
fun Pill(text: String, color: Color, background: Color) {
    Text(
        text, style = MaterialTheme.typography.labelMedium, color = color, maxLines = 1,
        modifier = Modifier.background(background, CircleShape).padding(horizontal = 10.dp, vertical = 5.dp)
    )
}

@Composable
fun MainButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, busy: Boolean = false, @DrawableRes icon: Int? = null) {
    Button(
        onClick, modifier.heightIn(min = 52.dp), enabled = enabled && !busy, shape = CircleShape,
        colors = ButtonDefaults.buttonColors(
            containerColor = colors.ink, contentColor = colors.paper,
            disabledContainerColor = colors.shade, disabledContentColor = colors.inkFaint
        )
    ) { ButtonContent(text, busy, icon) }
}

@Composable
fun SecondButton(
    text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, busy: Boolean = false,
    @DrawableRes icon: Int? = null, color: Color = colors.ink
) {
    OutlinedButton(
        onClick, modifier.heightIn(min = 52.dp), enabled = enabled && !busy, shape = CircleShape,
        border = BorderStroke(1.dp, colors.lineStrong),
        colors = ButtonDefaults.outlinedButtonColors(contentColor = color, disabledContentColor = colors.inkFaint)
    ) { ButtonContent(text, busy, icon) }
}

@Composable
private fun ButtonContent(text: String, busy: Boolean, @DrawableRes icon: Int?) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        if (busy) CircularProgressIndicator(Modifier.size(18.dp), color = colors.inkFaint, strokeWidth = 2.dp)
        else if (icon != null) Icon(painterResource(icon), null, Modifier.size(20.dp))
        Text(text, style = MaterialTheme.typography.labelLarge)
    }
}

@Composable
fun RoundButton(@DrawableRes icon: Int, description: String, onClick: () -> Unit, modifier: Modifier = Modifier, tint: Color = colors.ink) {
    OutlinedIconButton(
        onClick, modifier.size(48.dp), shape = CircleShape, border = BorderStroke(1.dp, colors.lineStrong)
    ) { Icon(painterResource(icon), description, Modifier.size(22.dp), tint = tint) }
}

/** Says what is going on, above the content, which stays visible. */
@Composable
fun Notice(text: String, color: Color, background: Color, busy: Boolean = false, action: String? = null, onAction: () -> Unit = {}, onClose: (() -> Unit)? = null) {
    Surface(Modifier.fillMaxWidth(), CardShape, background, color) {
        Row(
            Modifier.heightIn(min = 52.dp).padding(start = 16.dp, end = 8.dp),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (busy) CircularProgressIndicator(Modifier.size(16.dp), color = color, strokeWidth = 2.dp)
            Text(text, Modifier.weight(1f).padding(vertical = 12.dp), style = MaterialTheme.typography.bodySmall)
            if (action != null) TextAction(action, color, onAction)
            if (onClose != null) TextAction("Close", color, onClose)
        }
    }
}

@Composable
fun TextAction(text: String, color: Color = colors.accent, onClick: () -> Unit) {
    androidx.compose.material3.TextButton(
        onClick, Modifier.heightIn(min = 48.dp), contentPadding = PaddingValues(horizontal = 10.dp),
        colors = ButtonDefaults.textButtonColors(contentColor = color)
    ) { Text(text, style = MaterialTheme.typography.labelMedium) }
}

/** Shown instead of a list that has nothing in it. */
@Composable
fun EmptyPanel(title: String, text: String, action: String? = null, onAction: () -> Unit = {}) {
    Panel(padding = PaddingValues(24.dp)) {
        Text(title, style = MaterialTheme.typography.titleLarge)
        Text(text, style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft)
        if (action != null) SecondButton(action, onAction, Modifier.padding(top = 8.dp))
    }
}
