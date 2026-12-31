package com.call4paper.app

import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import com.call4paper.app.data.messaging.pushLink
import com.call4paper.app.navigation.AppNavGraph
import com.call4paper.app.navigation.AppViewModel
import com.call4paper.app.ui.theme.Call4PaperTheme
import dagger.hilt.android.AndroidEntryPoint

@AndroidEntryPoint
class MainActivity : ComponentActivity() {
    private val app: AppViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        val start = installSplashScreen()
        // A push shown by Android opens the app with the push's data as extras.
        if (intent.data == null) {
            intent.data = pushLink(intent.getStringExtra("conference_id"), intent.getStringExtra("screen"))
        }
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        // The app's own background runs on behind Android's three buttons.
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) window.isNavigationBarContrastEnforced = false
        // Until the saved list has been read, which takes a moment.
        start.setKeepOnScreenCondition { app.conferences.value == null }
        setContent {
            Call4PaperTheme {
                AppNavGraph(app, opensLink = intent.data != null)
            }
        }
    }
}
