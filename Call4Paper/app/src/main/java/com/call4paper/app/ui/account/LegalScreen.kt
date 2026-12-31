package com.call4paper.app.ui.account

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.unit.dp
import com.call4paper.app.R
import com.call4paper.app.ui.components.PageList
import com.call4paper.app.ui.components.PageTitle
import com.call4paper.app.ui.components.RoundButton
import com.call4paper.app.ui.components.SectionTitle
import com.call4paper.app.ui.theme.colors

/** Must stay true: change it together with what the app and the backend store. */
private val TERMS = listOf(
    "Call4Paper is free. It collects the dates of academic conferences in Bangladesh from public websites, mostly without a person checking them.",
    "A date can be wrong, missing or out of date. Check it on the conference's own website before you rely on it. We are not responsible for a missed deadline.",
    "Call4Paper does not belong to any of the conferences or universities it lists.",
    "Use one account for yourself, and do not disturb the service for others. We may close an account that does."
)

private val PRIVACY = listOf(
    "Without an account" to "We keep no data about you. The server's log shows the internet address of each request for a few days, as most websites' logs do. Google Firebase gives your phone an identifier, so that it can get the daily notification.",
    "With an account" to "We store your email address, a user name that the server makes up, your bookmarks, and an identifier of your phone that notifications are sent to. At each sign-in we also store the time, your internet address, the phone model and the Android version, to protect accounts. We never see your password.",
    "Crashes" to "When the app crashes, a technical report goes to us through Google Firebase. It contains the phone model and what the app was doing, not your name or email.",
    "Who else is involved" to "Google Firebase handles sign-in, notifications and crash reports. Render runs the server and Neon the database. We do not sell or share your data, and there are no ads and no usage tracking.",
    "Deleting" to "Delete the account on the Account screen, and it is gone at once with everything stored under it.",
    "Questions" to "Open an issue on GitHub at debajyotid4s/confNotifier. It is public, so leave out anything private."
)

@Composable
fun LegalScreen(onBack: () -> Unit) {
    PageList {
        item { RoundButton(R.drawable.ic_back, "Back", onBack) }
        item { PageTitle("1 January 2027", "Terms and privacy") }
        item { SectionTitle("Terms") }
        items(TERMS.size) { Paragraph(null, TERMS[it]) }
        item { SectionTitle("Privacy") }
        items(PRIVACY.size) { Paragraph(PRIVACY[it].first, PRIVACY[it].second) }
    }
}

@Composable
private fun Paragraph(title: String?, text: String) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        title?.let { Text(it, style = MaterialTheme.typography.titleSmall, color = colors.ink) }
        Text(text, style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft)
    }
}
