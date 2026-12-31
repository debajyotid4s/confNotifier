package com.call4paper.app.ui.account

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings as SystemSettings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.call4paper.app.BuildConfig
import com.call4paper.app.R
import com.call4paper.app.data.auth.Profile
import com.call4paper.app.data.auth.SessionState
import com.call4paper.app.feature.auth.PasswordField
import com.call4paper.app.feature.auth.SignInChoices
import com.call4paper.app.ui.components.EmptyPanel
import com.call4paper.app.ui.components.MainButton
import com.call4paper.app.ui.components.Notice
import com.call4paper.app.ui.components.PageList
import com.call4paper.app.ui.components.PageTitle
import com.call4paper.app.ui.components.Panel
import com.call4paper.app.ui.components.TextAction
import com.call4paper.app.ui.theme.colors
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

private val MONTH = DateTimeFormatter.ofPattern("MMMM yyyy", Locale.ENGLISH)

@Composable
fun AccountScreen(session: SessionState, onEmail: () -> Unit, onTerms: () -> Unit, vm: AccountViewModel = hiltViewModel()) {
    val state by vm.state.collectAsStateWithLifecycle()
    val username by vm.username.collectAsStateWithLifecycle()
    LifecycleResumeEffect(session) {
        vm.refresh()
        vm.loadName()
        onPauseOrDispose {}
    }
    PageList {
        item { PageTitle(if (session == SessionState.SIGNED_IN) "Signed in" else "Guest", "Account") }
        when (session) {
            SessionState.GUEST -> item {
                Panel(padding = PaddingValues(24.dp)) {
                    Text("Sign in or create an account", style = MaterialTheme.typography.titleLarge)
                    Text(
                        "You need one only for bookmarks and reminders. Everything else works without it.",
                        style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft
                    )
                    SignInChoices(onEmail, onTerms)
                }
            }
            SessionState.UNVERIFIED -> item {
                EmptyPanel("Confirm your email", "Open the link we sent to ${state.profile?.email.orEmpty()} to finish signing up. If it is not in your inbox, look in the spam folder.", "Continue", onEmail)
            }
            SessionState.SIGNED_IN -> state.profile?.let { item { ProfilePanel(it, username) } }
        }
        item { NotificationSwitch(state.notifications, session == SessionState.SIGNED_IN, vm::setNotifications) }
        item {
            Panel(padding = PaddingValues(0.dp)) {
                Column {
                    Item("Terms and privacy", onClick = onTerms)
                    if (session == SessionState.SIGNED_IN) {
                        HorizontalDivider(color = colors.line)
                        Item(if (state.signingOut) "Signing out" else "Sign out", onClick = vm::signOut)
                        HorizontalDivider(color = colors.line)
                        Item("Delete the account", danger = true, onClick = vm::askToDelete)
                    }
                }
            }
        }
        item { Text("Call4Paper ${BuildConfig.VERSION_NAME}", style = MaterialTheme.typography.bodySmall, color = colors.inkFaint) }
    }
    if (state.confirming) DeleteDialog(state, vm)
}

@Composable
private fun ProfilePanel(profile: Profile, username: String?) {
    Panel {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            Box(Modifier.size(52.dp).background(colors.accentSoft, CircleShape), contentAlignment = Alignment.Center) {
                Text((username ?: profile.email).take(1).uppercase(), style = MaterialTheme.typography.headlineSmall, color = colors.accent)
            }
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                username?.let { Text(it, style = MaterialTheme.typography.titleLarge) }
                Text(profile.email, style = MaterialTheme.typography.bodyMedium, color = if (username == null) colors.ink else colors.inkSoft)
                profile.createdAt?.let {
                    val since = Instant.ofEpochMilli(it).atZone(ZoneId.systemDefault()).format(MONTH)
                    Text("Member since $since", style = MaterialTheme.typography.bodySmall, color = colors.inkFaint)
                }
            }
        }
    }
}

@Composable
private fun NotificationSwitch(on: Boolean, signedIn: Boolean, onChange: (Boolean) -> Unit) {
    val ctx = LocalContext.current
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { allowed ->
        onChange(true)
        // Refused for good: Android shows no dialog any more, only its settings can change it.
        if (!allowed) ctx.openNotificationSettings()
    }
    fun change(value: Boolean) {
        val allowed = androidx.core.app.NotificationManagerCompat.from(ctx).areNotificationsEnabled()
        when {
            !value || allowed -> onChange(value)
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU -> ask.launch(Manifest.permission.POST_NOTIFICATIONS)
            else -> { onChange(true); ctx.openNotificationSettings() }
        }
    }
    Panel(Modifier.toggleable(on, role = Role.Switch, onValueChange = ::change)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                Text("Notifications", style = MaterialTheme.typography.titleSmall)
                Text(
                    if (signedIn) "Every day the next deadlines, and every night after 9 those of your bookmarks"
                    else "Every day the next deadlines",
                    style = MaterialTheme.typography.bodySmall, color = colors.inkSoft
                )
            }
            Switch(on, onCheckedChange = null)
        }
    }
}

private fun Context.openNotificationSettings() {
    val app = Intent(SystemSettings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null))
    try {
        startActivity(
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) app
            else Intent(SystemSettings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(SystemSettings.EXTRA_APP_PACKAGE, packageName)
        )
    } catch (e: ActivityNotFoundException) {
        startActivity(app)
    }
}

@Composable
private fun Item(text: String, danger: Boolean = false, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick).heightIn(min = 56.dp).padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(text, Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge, color = if (danger) colors.bad else colors.ink)
        Icon(painterResource(R.drawable.ic_right), null, tint = colors.inkFaint)
    }
}

@Composable
private fun DeleteDialog(state: AccountUiState, vm: AccountViewModel) {
    val activity = LocalContext.current
    val usesPassword = state.profile?.usesPassword == true
    var password by remember { mutableStateOf("") }
    fun delete() = vm.delete(activity, password.takeIf { usesPassword })
    AlertDialog(
        onDismissRequest = vm::cancelDelete,
        containerColor = colors.card,
        title = { Text("Delete the account?", style = MaterialTheme.typography.headlineSmall) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    "Your bookmarks, your sign-in and everything the server stores about you are deleted at once. Nobody can bring them back.",
                    style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft
                )
                if (usesPassword) PasswordField("Your password", password, { password = it }, ImeAction.Done, KeyboardActions(onDone = { delete() }))
                else Text("Google asks you to sign in once more first.", style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft)
                state.error?.let { Notice(it, colors.bad, colors.badSoft) }
            }
        },
        confirmButton = {
            MainButton("Delete", ::delete, enabled = !usesPassword || password.isNotEmpty(), busy = state.deleting)
        },
        dismissButton = { TextAction("Keep it", colors.ink, vm::cancelDelete) }
    )
}
