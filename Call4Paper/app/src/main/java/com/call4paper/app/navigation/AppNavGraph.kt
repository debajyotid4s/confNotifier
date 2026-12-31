package com.call4paper.app.navigation

import android.Manifest
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.annotation.DrawableRes
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Density
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavController
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import androidx.navigation.navDeepLink
import com.call4paper.app.R
import com.call4paper.app.data.auth.SessionState
import com.call4paper.app.data.messaging.BOOKMARKS_LINK
import com.call4paper.app.data.messaging.CONFERENCE_LINK
import com.call4paper.app.data.messaging.UPCOMING_LINK
import com.call4paper.app.feature.auth.EmailScreen
import com.call4paper.app.feature.auth.SignInSheet
import com.call4paper.app.feature.auth.WelcomeScreen
import com.call4paper.app.ui.account.AccountScreen
import com.call4paper.app.ui.account.LegalScreen
import com.call4paper.app.ui.bookmarks.BookmarksScreen
import com.call4paper.app.ui.calendar.CalendarScreen
import com.call4paper.app.ui.components.LocalToday
import com.call4paper.app.ui.components.Notice
import com.call4paper.app.ui.conference.ConferenceScreen
import com.call4paper.app.ui.openWebsite
import com.call4paper.app.ui.theme.colors
import com.call4paper.app.ui.upcoming.UpcomingScreen
import java.time.Duration
import java.time.LocalDate
import java.time.LocalDateTime
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.map

private enum class Tab(val route: String, val label: String, @DrawableRes val icon: Int) {
    CALENDAR("calendar", "Calendar", R.drawable.ic_calendar),
    UPCOMING("upcoming", "Upcoming", R.drawable.ic_list),
    BOOKMARKS("bookmarks", "Bookmarks", R.drawable.ic_bookmark),
    ACCOUNT("account", "Account", R.drawable.ic_account)
}

private const val WELCOME = "welcome"
private const val CONFERENCE = "conference/{id}"
private const val EMAIL = "email"
private const val LEGAL = "legal"

/** Every tab keeps its place, and Back from any of them leads to the calendar. */
private fun NavController.openTab(tab: Tab) = navigate(tab.route) {
    popUpTo(Tab.CALENDAR.route) { saveState = true }
    launchSingleTop = true
    restoreState = true
}

/** From the welcome screen, or the email screen on top of it, into the app. Back does not return there. */
private fun NavController.leaveWelcome() = navigate(Tab.CALENDAR.route) {
    popUpTo(WELCOME) { inclusive = true }
    launchSingleTop = true
}

/** [opensLink]: a notification opened the app, so its conference comes first and the welcome waits. */
@Composable
fun AppNavGraph(vm: AppViewModel, opensLink: Boolean) {
    val nav = rememberNavController()
    val start = rememberSaveable { if (vm.isNew && !opensLink) WELCOME else Tab.CALENDAR.route }
    val ctx = LocalContext.current
    val snackbar = remember { SnackbarHostState() }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { vm.notificationsAnswered() }

    // The app can stay open past midnight.
    var today by remember { mutableStateOf(LocalDate.now()) }
    LaunchedEffect(today) {
        delay(Duration.between(LocalDateTime.now(), today.plusDays(1).atStartOfDay()).toMillis().coerceAtLeast(0) + 1000)
        today = LocalDate.now()
    }
    LifecycleResumeEffect(Unit) {
        today = LocalDate.now()
        onPauseOrDispose {}
    }
    LifecycleStartEffect(Unit) {
        vm.onStart()
        onStopOrDispose {}
    }
    LaunchedEffect(Unit) { vm.messages.collect { snackbar.showSnackbar(it) } }
    LaunchedEffect(Unit) {
        vm.permissionRequests.collect {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) permission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    val session by vm.session.collectAsStateWithLifecycle()
    val list by vm.conferences.collectAsStateWithLifecycle()
    val conferences = list ?: return

    val bookmarked by vm.bookmarked.collectAsStateWithLifecycle()
    val sync by vm.sync.collectAsStateWithLifecycle()
    val route = nav.currentBackStackEntryAsState().value?.destination?.route
    val open: (Int) -> Unit = { id -> nav.navigate("conference/$id") }
    val inApp = Tab.entries.any { it.route == route }
    LaunchedEffect(inApp) { if (inApp) vm.askForNotifications() }

    CompositionLocalProvider(LocalToday provides today) {
        Scaffold(
            contentWindowInsets = WindowInsets.safeDrawing,
            containerColor = colors.paper,
            snackbarHost = { SnackbarHost(snackbar) },
            bottomBar = { if (inApp) BottomBar(route) { nav.openTab(it) } }
        ) { padding ->
            NavHost(
                nav, startDestination = start, Modifier.padding(padding).consumeWindowInsets(padding),
                enterTransition = { fadeIn(tween(140)) }, exitTransition = { fadeOut(tween(70)) }
            ) {
                composable(WELCOME) {
                    LaunchedEffect(session) { if (session == SessionState.SIGNED_IN) nav.leaveWelcome() }
                    WelcomeScreen(
                        onEmail = { nav.navigate(EMAIL) }, onTerms = { nav.navigate(LEGAL) },
                        onGuest = { vm.asked(); nav.leaveWelcome() }
                    )
                }
                composable(Tab.CALENDAR.route) {
                    val update by vm.update.collectAsStateWithLifecycle()
                    CalendarScreen(conferences, bookmarked, sync, vm::refresh, open, vm::bookmark) {
                        update?.let { release ->
                            item {
                                Notice(
                                    "Version ${release.version} is out.", colors.accent, colors.accentSoft, action = "Get it",
                                    onAction = { if (!ctx.openWebsite(release.page)) vm.say("This phone has no browser") },
                                    onClose = { vm.closeUpdate(release) }
                                )
                            }
                        }
                    }
                }
                composable(Tab.UPCOMING.route, deepLinks = listOf(navDeepLink { uriPattern = UPCOMING_LINK })) {
                    UpcomingScreen(conferences, bookmarked, sync, vm::refresh, open, vm::bookmark)
                }
                composable(Tab.BOOKMARKS.route, deepLinks = listOf(navDeepLink { uriPattern = BOOKMARKS_LINK })) {
                    val loading by vm.bookmarksLoading.collectAsStateWithLifecycle()
                    BookmarksScreen(
                        conferences, bookmarked, session == SessionState.SIGNED_IN, loading, sync, vm::refresh, open, vm::bookmark,
                        onSignIn = { if (session == SessionState.UNVERIFIED) nav.navigate(EMAIL) else vm.askToSignIn() },
                        onFind = { nav.openTab(Tab.UPCOMING) }
                    )
                }
                composable(Tab.ACCOUNT.route) {
                    AccountScreen(session, onEmail = { nav.navigate(EMAIL) }, onTerms = { nav.navigate(LEGAL) })
                }
                composable(
                    CONFERENCE,
                    arguments = listOf(navArgument("id") { type = NavType.IntType }),
                    deepLinks = listOf(navDeepLink { uriPattern = "$CONFERENCE_LINK{id}" })
                ) { entry ->
                    val id = entry.arguments?.getInt("id") ?: 0
                    ConferenceRoute(id, vm, id in bookmarked, onBack = { nav.popBackStack() })
                }
                composable(EMAIL) {
                    LaunchedEffect(session) {
                        if (session == SessionState.SIGNED_IN) {
                            if (nav.previousBackStackEntry?.destination?.route == WELCOME) nav.leaveWelcome()
                            else nav.popBackStack(EMAIL, inclusive = true)
                        }
                    }
                    EmailScreen(onBack = { nav.popBackStack() })
                }
                composable(LEGAL) { LegalScreen(onBack = { nav.popBackStack() }) }
            }
        }
        vm.askingToSignIn?.let { reason -> SignInSheet(
            weekly = reason == SignInReason.WEEKLY,
            onEmail = { vm.closeSignIn(forget = false); nav.navigate(EMAIL) },
            onTerms = { vm.closeSignIn(forget = false); nav.navigate(LEGAL) },
            onDismiss = { vm.closeSignIn(forget = true) }
        ) }
    }
}

@Composable
private fun ConferenceRoute(id: Int, vm: AppViewModel, bookmarked: Boolean, onBack: () -> Unit) {
    val sync by vm.sync.collectAsStateWithLifecycle()
    // null: the database has not answered yet. A list of none: it has no such conference.
    val found by remember(id) { vm.conference(id).map { listOfNotNull(it) } }.collectAsStateWithLifecycle(initialValue = null)
    val missing = found?.isEmpty() == true
    var problem by remember(id) { mutableStateOf<String?>(null) }
    var tries by remember(id) { mutableIntStateOf(0) }
    LaunchedEffect(id, tries, sync.refreshing, missing) {
        if (missing && !sync.refreshing) problem = vm.fetchOne(id)
    }
    ConferenceScreen(
        found?.firstOrNull(), problem, bookmarked, sync,
        onRefresh = { problem = null; tries++; vm.refresh() },
        onBack = onBack, onBookmark = { vm.bookmark(id, it) }, onMessage = vm::say
    )
}

@Composable
private fun BottomBar(route: String?, onTab: (Tab) -> Unit) {
    // Large text grows less here: four labels must fit next to each other on a narrow phone.
    val density = LocalDensity.current
    val limited = Density(density.density, density.fontScale.coerceAtMost(1.15f))
    CompositionLocalProvider(LocalDensity provides limited) {
        Column {
            HorizontalDivider(color = colors.line)
            NavigationBar(containerColor = colors.paper) {
                for (tab in Tab.entries) NavigationBarItem(
                    selected = tab.route == route,
                    onClick = { onTab(tab) },
                    icon = { Icon(painterResource(tab.icon), null) },
                    label = { Text(tab.label, style = MaterialTheme.typography.labelSmall, maxLines = 1, softWrap = false) },
                    colors = NavigationBarItemDefaults.colors(
                        selectedIconColor = colors.accent, selectedTextColor = colors.accent, indicatorColor = colors.accentSoft,
                        unselectedIconColor = colors.inkSoft, unselectedTextColor = colors.inkSoft
                    )
                )
            }
        }
    }
}
