package com.kesry.snowenglish.ui.nav

import android.net.Uri
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.BarChart
import androidx.compose.material.icons.filled.Bookmarks
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.LibraryBooks
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import com.kesry.snowenglish.data.repo.SessionMode
import com.kesry.snowenglish.ui.AppViewModel
import com.kesry.snowenglish.ui.containerViewModel
import com.kesry.snowenglish.ui.grammar.GrammarDetailScreen
import com.kesry.snowenglish.ui.grammar.GrammarListScreen
import com.kesry.snowenglish.ui.home.HomeScreen
import com.kesry.snowenglish.ui.knowledge.KnowledgeDetailScreen
import com.kesry.snowenglish.ui.knowledge.KnowledgeScreen
import com.kesry.snowenglish.ui.login.LoginScreen
import com.kesry.snowenglish.ui.packs.PacksScreen
import com.kesry.snowenglish.ui.quiz.QuizScreen
import com.kesry.snowenglish.ui.settings.SettingsScreen
import com.kesry.snowenglish.ui.stats.StatsScreen
import com.kesry.snowenglish.ui.study.StudySessionScreen
import com.kesry.snowenglish.ui.wordbook.WordbookScreen

private const val ROUTE_HOME = "home"
private const val ROUTE_PACKS = "packs"
private const val ROUTE_WORDBOOK = "wordbook"
private const val ROUTE_STATS = "stats"
private const val ROUTE_SETTINGS = "settings"
private const val ROUTE_GRAMMAR = "grammar"
private const val ROUTE_GRAMMAR_DETAIL = "grammar/{id}"
private const val ROUTE_QUIZ = "quiz"
private const val ROUTE_STUDY = "study/{mode}"
private const val ROUTE_KNOWLEDGE = "knowledge"
private const val ROUTE_KNOWLEDGE_DETAIL = "knowledge/{id}?title={title}"

private data class TabItem(val route: String, val label: String, val icon: ImageVector)

private val TABS = listOf(
    TabItem(ROUTE_HOME, "首页", Icons.Default.Home),
    TabItem(ROUTE_PACKS, "词库", Icons.Default.LibraryBooks),
    TabItem(ROUTE_WORDBOOK, "单词本", Icons.Default.Bookmarks),
    TabItem(ROUTE_STATS, "统计", Icons.Default.BarChart),
    TabItem(ROUTE_SETTINGS, "我的", Icons.Default.Settings),
)

private val TAB_ROUTES = TABS.map { it.route }.toSet()

/** 应用入口：未登录显示登录页，登录后进入主界面（底部导航 + 各功能页）。 */
@Composable
fun AppRoot() {
    val viewModel: AppViewModel = containerViewModel { AppViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    when {
        !state.ready -> SplashScreen()
        !state.loggedIn -> LoginScreen()
        else -> MainScaffold(
            syncMessage = state.message,
            onClearSyncMessage = viewModel::clearMessage,
        )
    }
}

@Composable
private fun SplashScreen() {
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Text(
                text = "雪英语",
                style = MaterialTheme.typography.headlineMedium,
                fontWeight = FontWeight.Bold,
                color = MaterialTheme.colorScheme.primary,
            )
            Spacer(Modifier.height(12.dp))
            CircularProgressIndicator()
        }
    }
}

@Composable
private fun MainScaffold(
    syncMessage: String?,
    onClearSyncMessage: () -> Unit,
) {
    val navController = rememberNavController()
    val backStackEntry by navController.currentBackStackEntryAsState()
    val currentRoute = backStackEntry?.destination?.route
    val showBottomBar = currentRoute in TAB_ROUTES
    val snackbarHostState = remember { SnackbarHostState() }

    LaunchedEffect(syncMessage) {
        if (syncMessage != null) {
            snackbarHostState.showSnackbar(syncMessage)
            onClearSyncMessage()
        }
    }

    Scaffold(
        bottomBar = {
            if (showBottomBar) {
                SnowBottomBar(
                    currentRoute = currentRoute,
                    onSelect = { route -> navController.navigateTab(route) },
                )
            }
        },
        snackbarHost = { SnackbarHost(snackbarHostState) },
    ) { padding ->
        // 外层 Scaffold 负责系统栏与底部导航的内边距，各页面内部 Scaffold 不再重复处理 insets。
        NavHost(
            navController = navController,
            startDestination = ROUTE_HOME,
            modifier = Modifier.padding(padding),
        ) {
            composable(ROUTE_HOME) {
                HomeScreen(
                    onStartStudy = { mode -> navController.navigate("study/${mode.name}") },
                    onOpenPacks = { navController.navigateTab(ROUTE_PACKS) },
                    onOpenGrammar = { navController.navigate(ROUTE_GRAMMAR) },
                    onOpenWordbook = { navController.navigateTab(ROUTE_WORDBOOK) },
                    onOpenQuiz = { navController.navigate(ROUTE_QUIZ) },
                    onOpenKnowledge = { navController.navigate(ROUTE_KNOWLEDGE) },
                )
            }
            composable(ROUTE_PACKS) { PacksScreen() }
            composable(ROUTE_WORDBOOK) { WordbookScreen() }
            composable(ROUTE_STATS) { StatsScreen() }
            composable(ROUTE_SETTINGS) { SettingsScreen() }
            composable(
                route = ROUTE_STUDY,
                arguments = listOf(navArgument("mode") { type = NavType.StringType }),
            ) { entry ->
                val mode = runCatching {
                    SessionMode.valueOf(entry.arguments?.getString("mode").orEmpty())
                }.getOrDefault(SessionMode.AUTO)
                StudySessionScreen(mode = mode, onExit = { navController.popBackStack() })
            }
            composable(ROUTE_QUIZ) {
                QuizScreen(onExit = { navController.popBackStack() })
            }
            composable(ROUTE_GRAMMAR) {
                GrammarListScreen(
                    onOpen = { id -> navController.navigate("grammar/$id") },
                    onBack = { navController.popBackStack() },
                )
            }
            composable(
                route = ROUTE_GRAMMAR_DETAIL,
                arguments = listOf(navArgument("id") { type = NavType.LongType }),
            ) { entry ->
                GrammarDetailScreen(
                    id = entry.arguments?.getLong("id") ?: 0L,
                    onBack = { navController.popBackStack() },
                )
            }
            composable(ROUTE_KNOWLEDGE) {
                KnowledgeScreen(
                    onOpenDetail = { id, title ->
                        val path = if (title.isBlank()) {
                            "knowledge/$id"
                        } else {
                            "knowledge/$id?title=${Uri.encode(title)}"
                        }
                        navController.navigate(path)
                    },
                    onBack = { navController.popBackStack() },
                )
            }
            composable(
                route = ROUTE_KNOWLEDGE_DETAIL,
                arguments = listOf(
                    navArgument("id") { type = NavType.LongType },
                    navArgument("title") {
                        type = NavType.StringType
                        defaultValue = ""
                    },
                ),
            ) { entry ->
                KnowledgeDetailScreen(
                    importId = entry.arguments?.getLong("id") ?: 0L,
                    title = entry.arguments?.getString("title").orEmpty(),
                    onBack = { navController.popBackStack() },
                )
            }
        }
    }
}

@Composable
private fun SnowBottomBar(
    currentRoute: String?,
    onSelect: (String) -> Unit,
) {
    NavigationBar {
        TABS.forEach { tab ->
            NavigationBarItem(
                selected = currentRoute == tab.route,
                onClick = { onSelect(tab.route) },
                icon = { Icon(tab.icon, contentDescription = tab.label) },
                label = { Text(tab.label) },
            )
        }
    }
}

private fun NavHostController.navigateTab(route: String) {
    navigate(route) {
        popUpTo(graph.findStartDestination().id) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }
}
