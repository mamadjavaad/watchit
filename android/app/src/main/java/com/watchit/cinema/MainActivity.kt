package com.watchit.cinema

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private sealed interface Route {
    data object Home : Route
    data class Search(val query: String) : Route
    data class Detail(val url: String) : Route
    data class Player(val launch: ExoPlayerLaunch) : Route
    data object Settings : Route
}

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        WatchItCore.init(filesDir.absolutePath, cacheDir.absolutePath)

        setContent {
            val scope = rememberCoroutineScope()
            val snackbarHostState = remember { SnackbarHostState() }

            var appSettings by remember { mutableStateOf(AppSettings()) }
            var cacheStats by remember { mutableStateOf(CacheStats()) }
            var updateInfo by remember { mutableStateOf<UpdateInfo?>(null) }
            var updateChecking by remember { mutableStateOf(false) }
            var updateError by remember { mutableStateOf<String?>(null) }
            var updateDismissed by remember { mutableStateOf(false) }
            var splashMinElapsed by remember { mutableStateOf(false) }
            val theme = resolveTheme(appSettings)

            var homePage by remember { mutableStateOf<HomePage?>(null) }
            var homeLoading by remember { mutableStateOf(true) }
            var homeError by remember { mutableStateOf<String?>(null) }
            var watchHistory by remember { mutableStateOf<List<HistoryEntry>>(emptyList()) }

            var searchQuery by remember { mutableStateOf("") }
            var searchResults by remember { mutableStateOf<List<SearchItem>>(emptyList()) }
            var searchLoading by remember { mutableStateOf(false) }
            var searchError by remember { mutableStateOf<String?>(null) }
            var searchJob by remember { mutableStateOf<Job?>(null) }

            val detailCache = remember { mutableMapOf<String, MediaDetail>() }
            var detailLoading by remember { mutableStateOf(false) }
            var detailError by remember { mutableStateOf<String?>(null) }

            var quickPlayLoading by remember { mutableStateOf(false) }
            var quickPlayError by remember { mutableStateOf<String?>(null) }

            val backStack = remember { mutableStateListOf<Route>(Route.Home) }
            val currentRoute = backStack.lastOrNull() ?: Route.Home

            fun showToast(msg: String) {
                scope.launch {
                    snackbarHostState.currentSnackbarData?.dismiss()
                    snackbarHostState.showSnackbar(msg)
                }
            }

            fun copyToClipboard(text: String, toast: String) {
                val cm = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                cm.setPrimaryClip(ClipData.newPlainText("WatchIt", text))
                showToast(toast)
            }

            fun openExternalUrl(url: String) {
                if (url.isBlank()) return
                try {
                    startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
                } catch (_: Exception) {
                    showToast("خطا در باز کردن لینک")
                }
            }

            fun checkUpdates(userTriggered: Boolean) {
                if (updateChecking) return
                updateChecking = true
                updateError = null
                scope.launch {
                    try {
                        val res = WatchItCore.checkUpdate()
                        updateInfo = res
                        updateError = null
                        if (userTriggered) {
                            if (res.updateAvailable) {
                                updateDismissed = false
                                showToast("نسخه جدید ${res.latestVersion} منتشر شده!")
                            } else {
                                showToast("برنامه به‌روز است ✓")
                            }
                        }
                    } catch (e: Exception) {
                        updateError = e.message ?: "خطا در بررسی آپدیت"
                        if (userTriggered) {
                            showToast("خطا در بررسی آپدیت")
                        }
                    } finally {
                        updateChecking = false
                    }
                }
            }

            fun loadHome(forceRefresh: Boolean) {
                homeLoading = true
                homeError = null
                scope.launch {
                    try {
                        homePage = WatchItCore.fetchHome(forceRefresh)
                        homeError = null
                    } catch (e: Exception) {
                        homeError = e.message ?: "خطا در دریافت صفحه اصلی"
                    } finally {
                        homeLoading = false
                    }
                }
            }

            fun openDetail(url: String, forceRefresh: Boolean = false) {
                if (url.isBlank()) return
                if ((currentRoute as? Route.Detail)?.url != url) {
                    backStack.add(Route.Detail(url))
                }
                if (!forceRefresh && detailCache.containsKey(url)) {
                    detailLoading = false
                    detailError = null
                    return
                }
                detailLoading = true
                detailError = null
                scope.launch {
                    try {
                        val d = WatchItCore.fetchDetail(url, forceRefresh)
                        detailCache[url] = d
                        detailCache[d.url] = d
                        detailError = null
                    } catch (e: Exception) {
                        detailError = e.message ?: "خطا در دریافت صفحه"
                    } finally {
                        detailLoading = false
                    }
                }
            }

            fun startQuickPlay(pageUrl: String, fallbackTitle: String) {
                if (pageUrl.isBlank()) return
                quickPlayLoading = true
                quickPlayError = null
                val placeholder = ExoPlayerLaunch(
                    title = fallbackTitle,
                    pageUrl = pageUrl,
                    imageUrl = "",
                    posterUrl = "",
                    isSeries = false,
                    seasonTitle = "",
                    playlist = emptyList(),
                    playlistIdx = 0,
                    startPositionSec = 0.0,
                    options = emptyList(),
                    activeOptIdx = 0,
                )
                if (currentRoute is Route.Player) {
                    backStack[backStack.lastIndex] = Route.Player(placeholder)
                } else {
                    backStack.add(Route.Player(placeholder))
                }

                scope.launch {
                    try {
                        val qp = WatchItCore.quickPlay(pageUrl)
                        quickPlayLoading = false
                        quickPlayError = null
                        val resolved = ExoPlayerLaunch(
                            title = qp.title.ifBlank { fallbackTitle },
                            pageUrl = qp.pageUrl.ifBlank { pageUrl },
                            imdbId = qp.imdbId,
                            imageUrl = qp.imageUrl,
                            posterUrl = qp.posterUrl,
                            isSeries = qp.isSeries,
                            seasonTitle = qp.seasonTitle,
                            playlist = qp.playlist,
                            playlistIdx = qp.playlistIdx,
                            startPositionSec = 0.0,
                            options = qp.options,
                            activeOptIdx = qp.activeIdx,
                        )
                        if (backStack.lastOrNull() is Route.Player) {
                            backStack[backStack.lastIndex] = Route.Player(resolved)
                        }
                    } catch (e: Exception) {
                        quickPlayLoading = false
                        quickPlayError = e.message ?: "خطا در دریافت لینک پخش"
                    }
                }
            }

            fun startPlaylistPlay(items: List<DownloadItem>, idx: Int, title: String, seasonTitle: String) {
                val item = items.getOrNull(idx) ?: return
                val det = (currentRoute as? Route.Detail)?.let { detailCache[it.url] }
                quickPlayLoading = false
                quickPlayError = null
                val launch = ExoPlayerLaunch(
                    title = title,
                    pageUrl = det?.url.orEmpty(),
                    imdbId = det?.imdbId.orEmpty(),
                    imageUrl = det?.bannerUrl?.ifBlank { det.posterUrl }.orEmpty(),
                    posterUrl = det?.posterUrl.orEmpty(),
                    isSeries = det?.isSeries ?: seasonTitle.isNotBlank(),
                    seasonTitle = seasonTitle,
                    playlist = items,
                    playlistIdx = idx,
                    startPositionSec = 0.0,
                    options = emptyList(),
                    activeOptIdx = 0,
                )
                backStack.add(Route.Player(launch))
            }

            fun resumeFromHistory(entry: HistoryEntry) {
                if (entry.streamUrl.isBlank()) {
                    if (entry.pageUrl.isNotBlank()) openDetail(entry.pageUrl)
                    return
                }
                val item = DownloadItem(
                    label = entry.episodeLabel.ifBlank { entry.title },
                    quality = entry.quality,
                    encoder = "",
                    size = "",
                    url = entry.streamUrl,
                    isFolder = false,
                    audioKind = entry.audioKind,
                )
                val resumePos = if (entry.duration > 15 && entry.position >= entry.duration - 5) 0.0 else entry.position
                quickPlayLoading = false
                quickPlayError = null
                val launch = ExoPlayerLaunch(
                    title = entry.title,
                    pageUrl = entry.pageUrl,
                    imageUrl = entry.imageUrl,
                    posterUrl = entry.posterUrl,
                    isSeries = entry.isSeries,
                    seasonTitle = entry.seasonTitle,
                    playlist = listOf(item),
                    playlistIdx = 0,
                    startPositionSec = resumePos,
                    options = emptyList(),
                    activeOptIdx = 0,
                )
                backStack.add(Route.Player(launch))
            }

            LaunchedEffect(Unit) {
                appSettings = WatchItCore.getSettings()
                cacheStats = WatchItCore.getCacheStats()
                watchHistory = WatchItCore.getHistory()
                loadHome(false)
            }

            LaunchedEffect(Unit) {
                delay(1250)
                splashMinElapsed = true
                delay(1500)
                checkUpdates(false)
            }

            BackHandler(enabled = backStack.size > 1) {
                if (backStack.size > 1) {
                    quickPlayLoading = false
                    quickPlayError = null
                    backStack.removeAt(backStack.lastIndex)
                }
            }

            WatchItTheme(theme) {
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Rtl) {
                    Scaffold(
                        containerColor = ColBg,
                        snackbarHost = {
                            SnackbarHost(snackbarHostState) { data ->
                                Snackbar(
                                    containerColor = ColDrawer,
                                    contentColor = ColText,
                                    shape = RoundedCornerShape(16.dp),
                                    modifier = Modifier.padding(12.dp),
                                ) {
                                    androidx.compose.material3.Text(
                                        data.visuals.message,
                                        fontFamily = VazirmatnFontFamily,
                                    )
                                }
                            }
                        },
                    ) { innerPadding ->
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(ColBg)
                                .then(
                                    if (currentRoute is Route.Player) Modifier
                                    else Modifier.padding(bottom = innerPadding.calculateBottomPadding())
                                ),
                        ) {
                            when (currentRoute) {
                                is Route.Player -> {
                                    PlayerScreen(
                                        launch = currentRoute.launch,
                                        quickPlayLoading = quickPlayLoading,
                                        quickPlayError = quickPlayError,
                                        theme = theme,
                                        settings = appSettings,
                                        onUpdateSubSettings = { sz, col ->
                                            appSettings = appSettings.copy(subSize = sz, subColor = col)
                                            scope.launch { WatchItCore.saveSubtitleSettings(sz, col) }
                                        },
                                        onRetryQuickPlay = {
                                            startQuickPlay(currentRoute.launch.pageUrl, currentRoute.launch.title)
                                        },
                                        onOpenDetailFromError = { url ->
                                            quickPlayLoading = false
                                            quickPlayError = null
                                            if (backStack.size > 1) backStack.removeAt(backStack.lastIndex)
                                            openDetail(url)
                                        },
                                        onHistorySync = { entry ->
                                            scope.launch {
                                                watchHistory = WatchItCore.upsertHistory(entry)
                                            }
                                        },
                                        onCopy = ::copyToClipboard,
                                        onToast = ::showToast,
                                        onClose = {
                                            quickPlayLoading = false
                                            quickPlayError = null
                                            if (backStack.size > 1) backStack.removeAt(backStack.lastIndex)
                                        },
                                    )
                                }

                                else -> {
                                    Column(modifier = Modifier.fillMaxSize()) {
                                        if (currentRoute !is Route.Detail && currentRoute !is Route.Settings) {
                                            WatchItHeaderBar(
                                                searchQuery = searchQuery,
                                                onSearchChange = { q ->
                                                    searchQuery = q
                                                    searchJob?.cancel()
                                                    val trimmed = q.trim()
                                                    if (trimmed.isEmpty()) {
                                                        if (currentRoute is Route.Search && backStack.size > 1) {
                                                            backStack.removeAt(backStack.lastIndex)
                                                        }
                                                    } else {
                                                        if (currentRoute !is Route.Search) {
                                                            backStack.add(Route.Search(trimmed))
                                                        } else {
                                                            backStack[backStack.lastIndex] = Route.Search(trimmed)
                                                        }
                                                        searchLoading = true
                                                        searchError = null
                                                        searchJob = scope.launch {
                                                            delay(360)
                                                            try {
                                                                searchResults = WatchItCore.search(trimmed)
                                                                searchError = null
                                                            } catch (e: Exception) {
                                                                searchError = e.message ?: "خطا در جستجو"
                                                            } finally {
                                                                searchLoading = false
                                                            }
                                                        }
                                                    }
                                                },
                                                onLogoClick = {
                                                    backStack.clear()
                                                    backStack.add(Route.Home)
                                                },
                                                onSettingsClick = {
                                                    if (currentRoute !is Route.Settings) {
                                                        backStack.add(Route.Settings)
                                                        scope.launch { cacheStats = WatchItCore.getCacheStats() }
                                                    }
                                                },
                                                preset = theme.preset,
                                                hasUpdate = updateInfo?.updateAvailable == true,
                                            )
                                        }

                                        Box(modifier = Modifier.weight(1f)) {
                                            when (currentRoute) {
                                                is Route.Home -> HomeScreen(
                                                    home = homePage,
                                                    loading = homeLoading,
                                                    error = homeError,
                                                    watchHistory = watchHistory,
                                                    theme = theme,
                                                    updateInfo = updateInfo,
                                                    updateDismissed = updateDismissed,
                                                    onDownloadUpdate = { url -> openExternalUrl(url) },
                                                    onDismissUpdate = { updateDismissed = true },
                                                    onRetry = { loadHome(true) },
                                                    onOpenDetail = { openDetail(it) },
                                                    onQuickPlay = { url, title -> startQuickPlay(url, title) },
                                                    onResumeHistory = { resumeFromHistory(it) },
                                                    onRemoveHistory = { key ->
                                                        scope.launch {
                                                            watchHistory = WatchItCore.removeHistory(key)
                                                            showToast("از لیست ادامه تماشا حذف شد")
                                                        }
                                                    },
                                                )

                                                is Route.Search -> SearchScreen(
                                                    query = currentRoute.query,
                                                    results = searchResults,
                                                    loading = searchLoading,
                                                    error = searchError,
                                                    theme = theme,
                                                    onOpenDetail = { openDetail(it) },
                                                )

                                                is Route.Detail -> DetailScreen(
                                                    pageUrl = currentRoute.url,
                                                    detail = detailCache[currentRoute.url],
                                                    loading = detailLoading,
                                                    error = detailError,
                                                    theme = theme,
                                                    onBack = {
                                                        if (backStack.size > 1) {
                                                            backStack.removeAt(backStack.lastIndex)
                                                        } else {
                                                            backStack.clear()
                                                            backStack.add(Route.Home)
                                                        }
                                                    },
                                                    onRetry = { openDetail(currentRoute.url, true) },
                                                    onOpenDetail = { openDetail(it) },
                                                    onPlay = ::startPlaylistPlay,
                                                    onCopy = ::copyToClipboard,
                                                )

                                                is Route.Settings -> SettingsScreen(
                                                    current = appSettings,
                                                    cacheStats = cacheStats,
                                                    theme = theme,
                                                    appVersion = WatchItCore.appVersion(),
                                                    updateInfo = updateInfo,
                                                    updateChecking = updateChecking,
                                                    updateError = updateError,
                                                    onCheckUpdate = { checkUpdates(true) },
                                                    onOpenUrl = ::openExternalUrl,
                                                    onUpdateTheme = { next ->
                                                        appSettings = next
                                                        scope.launch { WatchItCore.saveSettings(next) }
                                                    },
                                                    onUpdateSubtitle = { sz, col ->
                                                        appSettings = appSettings.copy(subSize = sz, subColor = col)
                                                        scope.launch { WatchItCore.saveSubtitleSettings(sz, col) }
                                                    },
                                                    onUpdateCacheLimit = { mb ->
                                                        appSettings = appSettings.copy(cacheLimitMb = mb)
                                                        scope.launch {
                                                            WatchItCore.saveCacheLimitMb(mb)
                                                            cacheStats = WatchItCore.getCacheStats()
                                                        }
                                                    },
                                                    onClearCache = {
                                                        scope.launch {
                                                            WatchItCore.clearMediaCache()
                                                            cacheStats = WatchItCore.getCacheStats()
                                                            showToast("حافظه کش پاک شد")
                                                        }
                                                    },
                                                    onReset = {
                                                        scope.launch {
                                                            appSettings = WatchItCore.resetSettings()
                                                            cacheStats = WatchItCore.getCacheStats()
                                                            showToast("تنظیمات به حالت پیش‌فرض بازگشت")
                                                        }
                                                    },
                                                    onBack = {
                                                        if (backStack.size > 1) {
                                                            backStack.removeAt(backStack.lastIndex)
                                                        } else {
                                                            backStack.clear()
                                                            backStack.add(Route.Home)
                                                        }
                                                    },
                                                )

                                                is Route.Player -> Unit
                                            }
                                        }
                                    }
                                }
                            }

                            val homeReady = !homeLoading || homePage != null || homeError != null
                            WatchItSplashOverlay(
                                visible = !splashMinElapsed || !homeReady,
                                showSpinner = splashMinElapsed && !homeReady,
                            )
                        }
                    }
                }
            }
        }
    }
}
