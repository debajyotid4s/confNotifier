package com.call4paper.app.feature.auth

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.colorResource
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.call4paper.app.R
import com.call4paper.app.ui.components.CardShape
import com.call4paper.app.ui.components.MainButton
import com.call4paper.app.ui.components.Notice
import com.call4paper.app.ui.components.PageList
import com.call4paper.app.ui.components.PageTitle
import com.call4paper.app.ui.components.Panel
import com.call4paper.app.ui.components.RoundButton
import com.call4paper.app.ui.components.SecondButton
import com.call4paper.app.ui.components.TextAction
import com.call4paper.app.ui.theme.colors

/** The first screen of a new install. */
@Composable
fun WelcomeScreen(onEmail: () -> Unit, onTerms: () -> Unit, onGuest: () -> Unit) {
    PageList {
        item { Logo() }
        item { PageTitle("Welcome to Call4Paper", "Never miss a paper deadline") }
        item {
            Text(
                "Every academic conference in Bangladesh in one place. With a free account you can bookmark conferences, and every night the app tells you how many days are left.",
                style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft
            )
        }
        item {
            Column(Modifier.padding(top = 8.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                SignInChoices(onEmail, onTerms)
                HorizontalDivider(color = colors.line)
                SecondButton("Continue as a guest", onGuest, Modifier.fillMaxWidth().padding(top = 8.dp))
                Text(
                    "Guests can see everything. You can sign in later.", Modifier.fillMaxWidth(),
                    style = MaterialTheme.typography.bodySmall, color = colors.inkSoft, textAlign = TextAlign.Center
                )
            }
        }
    }
}

/** The app's icon. Its picture has a wide empty edge, which Android cuts off too. */
@Composable
private fun Logo() {
    Box(
        Modifier.padding(top = 12.dp, bottom = 8.dp).size(76.dp).clip(RoundedCornerShape(18.dp)).background(colorResource(R.color.ic_launcher_background)),
        contentAlignment = Alignment.Center
    ) {
        Image(painterResource(R.drawable.ic_launcher_foreground), null, Modifier.requiredSize(120.dp))
    }
}

/** Slides up when a guest taps a bookmark, and once a week as a reminder ([weekly]). */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SignInSheet(weekly: Boolean, onEmail: () -> Unit, onTerms: () -> Unit, onDismiss: () -> Unit) {
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = colors.paper, contentColor = colors.ink
    ) {
        Column(Modifier.padding(horizontal = 24.dp).padding(bottom = 20.dp).navigationBarsPadding(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(if (weekly) "You are browsing as a guest" else "Sign in to bookmark", style = MaterialTheme.typography.headlineMedium, modifier = Modifier.semantics { heading() })
            Text(
                if (weekly) "Sign in or create a free account to bookmark conferences. Every night the app then tells you how many days are left."
                else "The conference is saved as soon as you are signed in. Every night the app then tells you how many days are left.",
                style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft
            )
            SignInChoices(onEmail, onTerms)
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) { TextAction("Not now", colors.inkSoft, onDismiss) }
        }
    }
}

/** The ways to sign in. */
@Composable
fun ColumnScope.SignInChoices(onEmail: () -> Unit, onTerms: () -> Unit, vm: AuthViewModel = hiltViewModel()) {
    val state by vm.state.collectAsStateWithLifecycle()
    val activity = LocalContext.current
    Messages(state)
    MainButton("Continue with Google", { vm.signInWithGoogle(activity) }, Modifier.fillMaxWidth(), busy = state.busy)
    SecondButton("Continue with email", onEmail, Modifier.fillMaxWidth(), enabled = !state.busy)
    Text(
        buildAnnotatedString {
            append("By signing in you agree to our ")
            withStyle(SpanStyle(color = colors.accent)) { append("terms and privacy policy") }
        },
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onTerms).padding(vertical = 14.dp),
        style = MaterialTheme.typography.bodySmall, color = colors.inkSoft, textAlign = TextAlign.Center
    )
}

@Composable
private fun Messages(state: AuthUiState) {
    state.error?.let { Notice(it, colors.bad, colors.badSoft) }
    state.info?.takeIf { it.isNotEmpty() }?.let { Notice(it, colors.inkSoft, colors.shade) }
}

/** Sign in, sign up, and the wait for the verification email. */
@Composable
fun EmailScreen(onBack: () -> Unit, vm: AuthViewModel = hiltViewModel()) {
    val state by vm.state.collectAsStateWithLifecycle()
    // Back from the mail app: the link may have been opened there.
    LifecycleResumeEffect(state.verifying) {
        vm.checkVerified(quiet = true)
        onPauseOrDispose {}
    }
    PageList {
        item { RoundButton(R.drawable.ic_back, "Back", onBack) }
        item {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                state.verifying?.let { Verify(it, state, vm) } ?: Form(state, vm)
            }
        }
    }
}

@Composable
private fun ColumnScope.Verify(address: String, state: AuthUiState, vm: AuthViewModel) {
    PageTitle("One more step", "Confirm your email")
    Panel {
        Text("We sent a link to", style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft)
        Text(address, style = MaterialTheme.typography.titleSmall)
        Text("Open it on any device, then come back here.", style = MaterialTheme.typography.bodyMedium, color = colors.inkSoft)
    }
    Surface(Modifier.fillMaxWidth(), CardShape, colors.warnSoft, colors.ink) {
        Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Not in your inbox?", style = MaterialTheme.typography.titleSmall, color = colors.warn)
            Text("Look in your spam or junk folder. If the email is there, mark it as not spam, then open the link.", style = MaterialTheme.typography.bodyMedium)
        }
    }
    Messages(state)
    MainButton("I opened the link", { vm.checkVerified() }, Modifier.fillMaxWidth(), busy = state.busy)
    SecondButton(
        if (state.wait > 0) "Send again in ${state.wait} s" else "Send the email again", vm::resendVerification,
        Modifier.fillMaxWidth(), enabled = !state.busy && state.wait == 0
    )
    TextAction("Use another address") { vm.useOtherAddress() }
}

@Composable
private fun ColumnScope.Form(state: AuthUiState, vm: AuthViewModel) {
    val focus = LocalFocusManager.current
    val next = KeyboardActions(onNext = { focus.moveFocus(FocusDirection.Down) }, onDone = { focus.clearFocus(); vm.submit() })
    if (state.newAccount) PageTitle("New here", "Create an account") else PageTitle("Welcome back", "Sign in")
    Field("Email", state.email, vm::onEmail, KeyboardOptions(keyboardType = KeyboardType.Email, imeAction = ImeAction.Next), next)
    PasswordField(
        if (state.newAccount) "Password, at least $MIN_PASSWORD characters" else "Password", state.password, vm::onPassword,
        if (state.newAccount) ImeAction.Next else ImeAction.Done, next
    )
    if (state.newAccount) PasswordField("Password again", state.repeated, vm::onRepeated, ImeAction.Done, next)
    Messages(state)
    MainButton(if (state.newAccount) "Create the account" else "Sign in", { focus.clearFocus(); vm.submit() }, Modifier.fillMaxWidth(), busy = state.busy)
    if (state.newAccount) TextAction("I have an account") { vm.switchTo(newAccount = false) }
    else {
        TextAction("Create an account") { vm.switchTo(newAccount = true) }
        TextAction(if (state.wait > 0) "New link in ${state.wait} s" else "I forgot my password", onClick = vm::sendPasswordReset)
    }
}

@Composable
private fun Field(
    label: String, value: String, onValue: (String) -> Unit, options: KeyboardOptions, actions: KeyboardActions,
    transformation: VisualTransformation = VisualTransformation.None, trailing: (@Composable () -> Unit)? = null
) {
    OutlinedTextField(
        value, onValue, Modifier.fillMaxWidth(), label = { Text(label) }, singleLine = true,
        textStyle = MaterialTheme.typography.bodyLarge, shape = RoundedCornerShape(12.dp),
        visualTransformation = transformation, trailingIcon = trailing, keyboardOptions = options, keyboardActions = actions,
        colors = OutlinedTextFieldDefaults.colors(
            unfocusedContainerColor = colors.card, focusedContainerColor = colors.card,
            unfocusedBorderColor = colors.lineStrong, unfocusedLabelColor = colors.inkFaint
        )
    )
}

@Composable
fun PasswordField(label: String, value: String, onValue: (String) -> Unit, action: ImeAction, actions: KeyboardActions) {
    var visible by remember { mutableStateOf(false) }
    Field(
        label, value, onValue, KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = action), actions,
        if (visible) VisualTransformation.None else PasswordVisualTransformation()
    ) {
        IconButton({ visible = !visible }) {
            Icon(painterResource(if (visible) R.drawable.ic_hide else R.drawable.ic_show), if (visible) "Hide the password" else "Show the password")
        }
    }
}
