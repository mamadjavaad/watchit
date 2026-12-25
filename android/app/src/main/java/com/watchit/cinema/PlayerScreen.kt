package com.watchit.cinema

import android.app.Activity
import android.content.pm.ActivityInfo
import android.graphics.Color as AndroidColor
import android.os.Build
import android.provider.OpenableColumns
import android.view.View
import android.view.WindowInsets
import android.view.WindowInsetsController
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.annotation.OptIn
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.Forward10
import androidx.compose.material.icons.rounded.Fullscreen
import androidx.compose.material.icons.rounded.FullscreenExit
import androidx.compose.material.icons.rounded.HighQuality
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Replay10
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material.icons.rounded.SkipPrevious
import androidx.compose.material.icons.rounded.Subtitles
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableDoubleStateOf
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.res.ResourcesCompat
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.PlaybackParameters
import androidx.media3.common.Player
import androidx.media3.common.TrackSelectionOverride
import androidx.media3.common.Tracks
import androidx.media3.common.text.CueGroup
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.exoplayer.trackselection.DefaultTrackSelector
import androidx.media3.ui.CaptionStyleCompat
import androidx.media3.ui.PlayerView
import androidx.media3.ui.SubtitleView
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

data class ExoPlayerLaunch(
    val title: String,
    val pageUrl: String,
    val imdbId: String = "",
    val imageUrl: String,
    val posterUrl: String,
    val isSeries: Boolean,
    val seasonTitle: String,
    val playlist: List<DownloadItem>,
    val playlistIdx: Int,
    val startPositionSec: Double,
    val options: List<QualityOption>,
    val activeOptIdx: Int,
)

private data class TrackOption(
    val group: Tracks.Group,
    val trackIndex: Int,
    val label: String,
    val language: String,
    val selected: Boolean,
)

private fun friendlyLangName(code: String): String {
    return when (code.trim().lowercase().substringBefore('-').substringBefore('_')) {
        "fa", "fas", "per" -> "فارسی"
        "en", "eng" -> "انگلیسی"
        "ar", "ara" -> "عربی"
        "fr", "fre", "fra" -> "فرانسوی"
        "de", "ger", "deu" -> "آلمانی"
        "es", "spa" -> "اسپانیایی"
        "tr", "tur" -> "ترکی"
        "ru", "rus" -> "روسی"
        "ja", "jpn" -> "ژاپنی"
        "ko", "kor" -> "کره‌ای"
        "it", "ita" -> "ایتالیایی"
        "zh", "chi", "zho" -> "چینی"
        "pt", "por" -> "پرتغالی"
        "hi", "hin" -> "هندی"
        "nl", "dut", "nld" -> "هلندی"
        "sv", "swe" -> "سوئدی"
        "pl", "pol" -> "لهستانی"
        "ku", "kur" -> "کردی"
        "ur", "urd" -> "اردو"
        "und", "" -> ""
        else -> code.trim().uppercase()
    }
}

private fun isPersianLangOrLabel(lang: String, label: String): Boolean {
    val l = lang.trim().lowercase().substringBefore('-').substringBefore('_')
    val t = label.lowercase()
    return l == "fa" || l == "fas" || l == "per" ||
        t.contains("persian") || t.contains("farsi") || label.contains("فارسی")
}

private fun isEnglishLangOrLabel(lang: String, label: String): Boolean {
    val l = lang.trim().lowercase().substringBefore('-').substringBefore('_')
    val t = label.lowercase()
    return l == "en" || l == "eng" || t.contains("english") || label.contains("انگلیسی")
}

private data class SubColorSwatch(val id: String, val color: Color, val androidColor: Int)

private val SubtitleSwatches = listOf(
    SubColorSwatch("white", Color(0xFFFFFFFF), AndroidColor.WHITE),
    SubColorSwatch("yellow", Color(0xFFFFD84D), AndroidColor.rgb(255, 216, 77)),
    SubColorSwatch("cyan", Color(0xFF67E8F9), AndroidColor.rgb(103, 232, 249)),
    SubColorSwatch("green", Color(0xFF86EFAC), AndroidColor.rgb(134, 239, 172)),
    SubColorSwatch("orange", Color(0xFFFDBA74), AndroidColor.rgb(253, 186, 116)),
)

@OptIn(UnstableApi::class)
@Composable
fun PlayerScreen(
    launch: ExoPlayerLaunch,
    quickPlayLoading: Boolean,
    quickPlayError: String?,
    theme: ThemeState,
    settings: AppSettings,
    onUpdateSubSettings: (Float, String) -> Unit,
    onRetryQuickPlay: () -> Unit,
    onOpenDetailFromError: (String) -> Unit,
    onHistorySync: (HistoryEntry) -> Unit,
    onCopy: (String, String) -> Unit,
    onToast: (String) -> Unit,
    onClose: () -> Unit,
) {
    val context = LocalContext.current
    val activity = context as? Activity
    val preset = theme.preset
    val scope = rememberCoroutineScope()

    var playlist by remember(launch) { mutableStateOf(launch.playlist) }
    var playlistIdx by remember(launch) { mutableIntStateOf(launch.playlistIdx) }
    var qualityOptions by remember(launch) { mutableStateOf(launch.options) }
    var activeQualityIdx by remember(launch) { mutableIntStateOf(launch.activeOptIdx) }
    var metaImageUrl by remember(launch) { mutableStateOf(launch.imageUrl) }
    var metaPosterUrl by remember(launch) { mutableStateOf(launch.posterUrl) }
    var metaSeasonTitle by remember(launch) { mutableStateOf(launch.seasonTitle) }

    val currentItem = playlist.getOrNull(playlistIdx)

    var showOsd by remember { mutableStateOf(true) }
    var showQualityDialog by remember { mutableStateOf(false) }
    var showTrackDialog by remember { mutableStateOf(false) }
    var showEpisodeDialog by remember { mutableStateOf(false) }
    var trackMenuTab by remember { mutableIntStateOf(0) }
    var isLandscape by remember { mutableStateOf(true) }

    var isPlaying by remember { mutableStateOf(false) }
    var isBuffering by remember { mutableStateOf(true) }
    var playbackEnded by remember { mutableStateOf(false) }
    var autoNextDismissedUrl by remember { mutableStateOf("") }
    var autoNextTriggeredUrl by remember { mutableStateOf("") }
    var playbackError by remember { mutableStateOf<String?>(null) }
    var positionSec by remember { mutableDoubleStateOf(launch.startPositionSec) }
    var durationSec by remember { mutableDoubleStateOf(0.0) }
    var bufferedFrac by remember { mutableFloatStateOf(0f) }
    var activeProxyToken by remember { mutableStateOf("") }
    var pendingResumeMs by remember { mutableLongStateOf(-1L) }
    var isScrubbing by remember { mutableStateOf(false) }
    var scrubFraction by remember { mutableFloatStateOf(0f) }
    var speed by remember { mutableFloatStateOf(1.0f) }
    var subSize by remember(settings.subSize) { mutableFloatStateOf(settings.subSize.coerceIn(0.70f, 1.70f)) }
    var subColor by remember(settings.subColor) { mutableStateOf(settings.subColor.ifBlank { "white" }) }
    var subDelayMs by remember { mutableLongStateOf(0L) }
    var delayedCueText by remember { mutableStateOf("") }
    var delayJob by remember { mutableStateOf<kotlinx.coroutines.Job?>(null) }

    var extSubCues by remember { mutableStateOf<List<ExternalSubCue>>(emptyList()) }
    var extSubName by remember { mutableStateOf("") }
    var extSubActive by remember { mutableStateOf(false) }
    var extSubOffsetMs by remember { mutableLongStateOf(0L) }
    var activeExtSubText by remember { mutableStateOf("") }

    var subTracks by remember { mutableStateOf<List<TrackOption>>(emptyList()) }
    var audioTracks by remember { mutableStateOf<List<TrackOption>>(emptyList()) }
    var autoPickedPersianSub by remember { mutableStateOf(false) }

    var metaImdbId by remember(launch.imdbId) { mutableStateOf(launch.imdbId) }
    var showOnlineSubs by remember { mutableStateOf(false) }
    var onlineSubLoading by remember { mutableStateOf(false) }
    var onlineSubError by remember { mutableStateOf<String?>(null) }
    var onlineSubResults by remember { mutableStateOf<List<OnlineSubResult>>(emptyList()) }
    var onlineSubBusyUrl by remember { mutableStateOf("") }

    // Set landscape + immersive bars when player opens, restore on exit
    DisposableEffect(Unit) {
        val prevOrientation = activity?.requestedOrientation ?: ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        activity?.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        val window = activity?.window
        if (window != null) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                window.insetsController?.let {
                    it.hide(WindowInsets.Type.statusBars() or WindowInsets.Type.navigationBars())
                    it.systemBarsBehavior = WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
                }
            } else {
                @Suppress("DEPRECATION")
                window.decorView.systemUiVisibility = (
                    View.SYSTEM_UI_FLAG_FULLSCREEN
                        or View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                        or View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                    )
            }
        }
        onDispose {
            activity?.requestedOrientation = prevOrientation
            if (window != null) {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    window.insetsController?.show(WindowInsets.Type.statusBars() or WindowInsets.Type.navigationBars())
                } else {
                    @Suppress("DEPRECATION")
                    window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_VISIBLE
                }
            }
        }
    }

    LaunchedEffect(isLandscape) {
        activity?.requestedOrientation = if (isLandscape) {
            ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
        } else {
            ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
        }
    }

    val trackSelector = remember {
        DefaultTrackSelector(context).apply {
            setParameters(
                buildUponParameters()
                    .setPreferredTextLanguage("fa")
                    .setSelectUndeterminedTextLanguage(true)
            )
        }
    }

    val subPickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            try {
                val rawBytes = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                    context.contentResolver.openInputStream(uri)?.use { it.readBytes() }
                }
                if (rawBytes == null || rawBytes.isEmpty()) {
                    onToast("فایل زیرنویس خالی است")
                    return@launch
                }
                var displayName = uri.lastPathSegment.orEmpty().substringAfterLast('/')
                context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
                    if (c.moveToFirst()) {
                        val idx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                        if (idx >= 0) {
                            val n = c.getString(idx)
                            if (!n.isNullOrBlank()) displayName = n
                        }
                    }
                }
                if (displayName.isBlank()) displayName = "external.srt"
                val cues = WatchItCore.parseSubtitle(rawBytes)
                extSubCues = cues
                extSubName = displayName
                extSubActive = true
                extSubOffsetMs = 0L
                trackSelector.setParameters(
                    trackSelector.buildUponParameters()
                        .setTrackTypeDisabled(C.TRACK_TYPE_TEXT, true)
                        .clearOverridesOfType(C.TRACK_TYPE_TEXT)
                )
                onToast("زیرنویس بارگذاری شد: $displayName")
            } catch (e: Exception) {
                onToast(e.message ?: "خطا در خواندن فایل زیرنویس")
            }
        }
    }

    val exoPlayer = remember {
        val httpFactory = DefaultHttpDataSource.Factory()
            .setUserAgent(WatchItCore.userAgent())
            .setAllowCrossProtocolRedirects(true)
            .setConnectTimeoutMs(15_000)
            .setReadTimeoutMs(40_000)
        val loadControl = DefaultLoadControl.Builder()
            .setBufferDurationsMs(15_000, 90_000, 1_500, 2_500)
            .build()
        ExoPlayer.Builder(context)
            .setTrackSelector(trackSelector)
            .setLoadControl(loadControl)
            .setMediaSourceFactory(DefaultMediaSourceFactory(httpFactory))
            .build()
    }

    fun persistProgress(posOverride: Double? = null) {
        val item = playlist.getOrNull(playlistIdx) ?: return
        if (item.url.isBlank()) return
        val dur = if (exoPlayer.duration > 0 && exoPlayer.duration != C.TIME_UNSET) {
            exoPlayer.duration / 1000.0
        } else durationSec
        val pos = posOverride ?: if (exoPlayer.currentPosition >= 0 && !isBuffering) {
            exoPlayer.currentPosition / 1000.0
        } else positionSec
        if (pos <= 0.5 && dur <= 0.0) return

        val key = launch.pageUrl.ifBlank { item.url }
        val entry = HistoryEntry(
            key = key,
            pageUrl = launch.pageUrl,
            title = launch.title.ifBlank { item.label },
            imageUrl = metaImageUrl,
            posterUrl = metaPosterUrl,
            isSeries = launch.isSeries,
            seasonTitle = metaSeasonTitle,
            episodeLabel = if (launch.isSeries || !item.label.equals(launch.title, ignoreCase = true)) item.label else "",
            quality = item.quality,
            audioKind = item.audioKind,
            streamUrl = item.url,
            position = pos.coerceAtLeast(0.0),
            duration = dur.coerceAtLeast(0.0),
            updatedAt = System.currentTimeMillis() / 1000L,
        )
        onHistorySync(entry)
    }

    DisposableEffect(exoPlayer) {
        val listener = object : Player.Listener {
            override fun onPlaybackStateChanged(playbackState: Int) {
                isBuffering = playbackState == Player.STATE_BUFFERING
                playbackEnded = playbackState == Player.STATE_ENDED
                if (playbackState == Player.STATE_READY) {
                    playbackError = null
                    if (exoPlayer.duration > 0 && exoPlayer.duration != C.TIME_UNSET) {
                        durationSec = exoPlayer.duration / 1000.0
                    }
                }
            }

            override fun onIsPlayingChanged(playing: Boolean) {
                isPlaying = playing
                if (!playing && !isBuffering) persistProgress()
            }

            override fun onPlayerError(error: PlaybackException) {
                isBuffering = false
                playbackError = error.localizedMessage ?: "خطا در پخش ویدیو (ممکن است فیلترشکن روشن باشد)"
            }

            override fun onPositionDiscontinuity(
                oldPosition: Player.PositionInfo,
                newPosition: Player.PositionInfo,
                reason: Int,
            ) {
                delayJob?.cancel()
                delayedCueText = ""
            }

            override fun onCues(cueGroup: CueGroup) {
                val txt = cueGroup.cues.mapNotNull { it.text?.toString()?.trim()?.takeIf { s -> s.isNotEmpty() } }.joinToString("\n")
                val delayNow = subDelayMs
                delayJob?.cancel()
                if (delayNow <= 0L || txt.isEmpty()) {
                    delayedCueText = ""
                    return
                }
                val job = scope.launch {
                    delay(delayNow)
                    delayedCueText = txt
                }
                delayJob = job
            }

            override fun onTracksChanged(tracks: Tracks) {
                val rawSubs = mutableListOf<TrackOption>()
                val auds = mutableListOf<TrackOption>()
                for (group in tracks.groups) {
                    for (i in 0 until group.length) {
                        val fmt = group.getTrackFormat(i)
                        val lang = fmt.language.orEmpty()
                        val friendly = friendlyLangName(lang)
                        val t = fmt.label.orEmpty().trim()
                        val lbl = buildString {
                            when {
                                t.isNotEmpty() && friendly.isNotEmpty() && !t.contains(friendly, ignoreCase = true) ->
                                    append("$t ($friendly)")
                                t.isNotEmpty() -> append(t)
                                friendly.isNotEmpty() -> append(friendly)
                                else -> append(if (group.type == C.TRACK_TYPE_TEXT) "زیرنویس ${rawSubs.size + 1}" else "صدا ${auds.size + 1}")
                            }
                        }
                        val opt = TrackOption(group, i, lbl, lang, group.isTrackSelected(i))
                        if (group.type == C.TRACK_TYPE_TEXT) rawSubs.add(opt)
                        else if (group.type == C.TRACK_TYPE_AUDIO) auds.add(opt)
                    }
                }
                // Disambiguate duplicate subtitle labels (e.g. "فارسی ۱", "فارسی ۲")
                val lblCounts = rawSubs.groupingBy { it.label }.eachCount()
                val seenCounts = mutableMapOf<String, Int>()
                val numberedSubs = rawSubs.map { opt ->
                    if ((lblCounts[opt.label] ?: 0) > 1) {
                        val n = (seenCounts[opt.label] ?: 0) + 1
                        seenCounts[opt.label] = n
                        opt.copy(label = "${opt.label} $n")
                    } else opt
                }
                // Sort Persian first, then English, then remaining tracks (preserving group/trackIndex)
                val subs = numberedSubs.sortedBy { opt ->
                    when {
                        isPersianLangOrLabel(opt.language, opt.label) -> 0
                        isEnglishLangOrLabel(opt.language, opt.label) -> 1
                        else -> 2
                    }
                }
                subTracks = subs
                audioTracks = auds

                if (!autoPickedPersianSub && subs.isNotEmpty()) {
                    autoPickedPersianSub = true
                    val fa = subs.firstOrNull {
                        isPersianLangOrLabel(it.language, it.label)
                    } ?: subs.first()
                    if (!fa.selected) {
                        trackSelector.setParameters(
                            trackSelector.buildUponParameters()
                                .setTrackTypeDisabled(C.TRACK_TYPE_TEXT, false)
                                .setOverrideForType(TrackSelectionOverride(fa.group.mediaTrackGroup, fa.trackIndex))
                        )
                    }
                }
            }
        }
        exoPlayer.addListener(listener)
        onDispose {
            persistProgress()
            if (activeProxyToken.isNotBlank()) {
                WatchItCore.stopStreamProxy(activeProxyToken)
                activeProxyToken = ""
            }
            exoPlayer.removeListener(listener)
            exoPlayer.release()
        }
    }

    // Load active stream + hydrate quality options
    LaunchedEffect(currentItem?.url, quickPlayLoading) {
        val item = currentItem ?: return@LaunchedEffect
        if (quickPlayLoading || item.url.isBlank()) return@LaunchedEffect

        playbackError = null
        isBuffering = true
        bufferedFrac = 0f
        extSubCues = emptyList()
        extSubName = ""
        extSubActive = false
        extSubOffsetMs = 0L
        activeExtSubText = ""
        autoPickedPersianSub = false
        showOnlineSubs = false
        onlineSubLoading = false
        onlineSubError = null
        onlineSubResults = emptyList()
        onlineSubBusyUrl = ""
        val startMs = when {
            pendingResumeMs >= 0L -> pendingResumeMs.also { pendingResumeMs = -1L }
            item.url == launch.playlist.getOrNull(launch.playlistIdx)?.url && launch.startPositionSec > 1.0 ->
                (launch.startPositionSec * 1000.0).toLong()
            else -> 0L
        }

        if (activeProxyToken.isNotBlank()) {
            WatchItCore.stopStreamProxy(activeProxyToken)
            activeProxyToken = ""
        }
        val playUrl = try {
            val handle = WatchItCore.startStreamProxy(item.url)
            activeProxyToken = handle.token
            handle.localUrl.ifBlank { item.url }
        } catch (_: Exception) {
            item.url
        }

        exoPlayer.setMediaItem(MediaItem.fromUri(playUrl), startMs)
        exoPlayer.prepare()
        exoPlayer.playWhenReady = true

        if (launch.pageUrl.isNotBlank()) {
            try {
                val res = WatchItCore.getQualityOptions(
                    pageUrl = launch.pageUrl,
                    streamUrl = item.url,
                    epLabel = item.label,
                    quality = item.quality,
                    audioKind = item.audioKind,
                )
                if (res.options.isNotEmpty()) {
                    qualityOptions = res.options
                    activeQualityIdx = res.activeIdx.coerceIn(0, res.options.lastIndex)
                    val opt = qualityOptions[activeQualityIdx]
                    if (opt.playlist.isNotEmpty()) {
                        playlist = opt.playlist
                        playlistIdx = opt.playlistIdx.coerceIn(0, opt.playlist.lastIndex)
                    }
                }
                if (metaImageUrl.isBlank() || metaImdbId.isBlank()) {
                    val d = WatchItCore.fetchDetail(launch.pageUrl)
                    if (metaImageUrl.isBlank()) metaImageUrl = d.bannerUrl.ifBlank { d.posterUrl }
                    if (metaPosterUrl.isBlank()) metaPosterUrl = d.posterUrl
                    if (metaImdbId.isBlank() && d.imdbId.isNotBlank()) metaImdbId = d.imdbId
                }
            } catch (_: Exception) {
            }
        }
    }

    // Periodic external .srt/.vtt cue lookup (supports negative & positive offsets)
    LaunchedEffect(extSubActive, extSubCues, extSubOffsetMs, exoPlayer) {
        if (!extSubActive || extSubCues.isEmpty()) {
            activeExtSubText = ""
            return@LaunchedEffect
        }
        while (true) {
            val posSec = (exoPlayer.currentPosition - extSubOffsetMs) / 1000.0
            val lines = ArrayList<String>(2)
            for (c in extSubCues) {
                if (c.start > posSec) break
                if (posSec <= c.end && !lines.contains(c.text)) {
                    lines.add(c.text)
                }
            }
            activeExtSubText = lines.joinToString("\n")
            delay(120)
        }
    }

    // Periodic progress & position polling
    LaunchedEffect(exoPlayer) {
        var saveTick = 0
        while (true) {
            delay(500)
            if (!isScrubbing && exoPlayer.currentPosition >= 0) {
                positionSec = exoPlayer.currentPosition / 1000.0
            }
            if (exoPlayer.duration > 0 && exoPlayer.duration != C.TIME_UNSET) {
                durationSec = exoPlayer.duration / 1000.0
            }
            val exoBuf = if (durationSec > 0 && exoPlayer.bufferedPosition >= 0) {
                ((exoPlayer.bufferedPosition / 1000.0) / durationSec).toFloat().coerceIn(0f, 1f)
            } else 0f
            val proxyBuf = if (activeProxyToken.isNotBlank()) {
                WatchItCore.getStreamBufferedFraction(activeProxyToken)
            } else 0f
            bufferedFrac = maxOf(exoBuf, proxyBuf).coerceIn(0f, 1f)
            saveTick++
            if (saveTick >= 8) {
                saveTick = 0
                if (isPlaying) persistProgress()
            }
        }
    }

    // Auto-hide OSD while playing
    LaunchedEffect(showOsd, isPlaying, showQualityDialog, showTrackDialog, showEpisodeDialog) {
        if (showOsd && isPlaying && !showQualityDialog && !showTrackDialog && !showEpisodeDialog) {
            delay(3800)
            showOsd = false
        }
    }

    // Reset auto-next state whenever episode changes
    val curStreamUrl = currentItem?.url.orEmpty()
    LaunchedEffect(curStreamUrl) {
        playbackEnded = false
        autoNextDismissedUrl = ""
        autoNextTriggeredUrl = ""
    }

    val hasNextEpisode = playlist.size > 1 && playlistIdx + 1 < playlist.size
    val autoNextWindowSec = if (durationSec > 12.0 && durationSec <= 60.0) 10.0 else 30.0
    val autoNextRemSec = (durationSec - positionSec).coerceAtLeast(0.0)
    val autoNextEligible = hasNextEpisode &&
        curStreamUrl.isNotBlank() &&
        autoNextDismissedUrl != curStreamUrl &&
        playbackError == null &&
        !isBuffering

    val showAutoNextCard = autoNextEligible &&
        !playbackEnded &&
        durationSec > 12.0 &&
        positionSec > 5.0 &&
        autoNextRemSec <= autoNextWindowSec &&
        autoNextRemSec > 0.6

    // Automatically advance to next episode at end of playback
    LaunchedEffect(autoNextEligible, playbackEnded, autoNextRemSec, isPlaying, curStreamUrl) {
        if (autoNextEligible && autoNextTriggeredUrl != curStreamUrl) {
            val reachedEnd = playbackEnded || (isPlaying && durationSec > 12.0 && positionSec > 5.0 && autoNextRemSec <= 0.6)
            if (reachedEnd) {
                autoNextTriggeredUrl = curStreamUrl
                persistProgress(durationSec)
                playlistIdx += 1
            }
        }
    }

    val topTitle = buildString {
        append(launch.title)
        val epLbl = currentItem?.label.orEmpty()
        if (epLbl.isNotBlank() && !epLbl.equals(launch.title, ignoreCase = true)) {
            if (isNotEmpty()) append(" — ")
            append(epLbl)
        }
        val q = currentItem?.quality.orEmpty()
        if (q.isNotBlank() && !contains(q)) append("  [$q]")
    }

    // Player controls intentionally use LTR layout (timeline left-to-right, matching desktop player)
    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black)
                .pointerInput(Unit) {
                    detectTapGestures(
                        onTap = { showOsd = !showOsd },
                        onDoubleTap = { offset ->
                            val deltaMs = if (offset.x < size.width * 0.5f) -10_000L else 10_000L
                            val target = (exoPlayer.currentPosition + deltaMs).coerceAtLeast(0L)
                            exoPlayer.seekTo(target)
                            persistProgress(target / 1000.0)
                            showOsd = true
                        },
                    )
                },
        ) {
            if (!quickPlayLoading && quickPlayError == null) {
                AndroidView(
                    factory = { ctx ->
                        PlayerView(ctx).apply {
                            useController = false
                            player = exoPlayer
                            subtitleView?.apply {
                                val tf = ResourcesCompat.getFont(ctx, R.font.vazirmatn_semibold)
                                val swatch = SubtitleSwatches.firstOrNull { it.id == subColor } ?: SubtitleSwatches.first()
                                setStyle(
                                    CaptionStyleCompat(
                                        swatch.androidColor,
                                        AndroidColor.argb(184, 0, 0, 0),
                                        AndroidColor.TRANSPARENT,
                                        CaptionStyleCompat.EDGE_TYPE_DROP_SHADOW,
                                        AndroidColor.BLACK,
                                        tf,
                                    )
                                )
                                setApplyEmbeddedStyles(false)
                                setApplyEmbeddedFontSizes(false)
                                setFractionalTextSize(SubtitleView.DEFAULT_TEXT_SIZE_FRACTION * subSize)
                            }
                        }
                    },
                    update = { pv ->
                        val tf = ResourcesCompat.getFont(pv.context, R.font.vazirmatn_semibold)
                        val swatch = SubtitleSwatches.firstOrNull { it.id == subColor } ?: SubtitleSwatches.first()
                        pv.subtitleView?.apply {
                            visibility = if (subDelayMs > 0L) View.INVISIBLE else View.VISIBLE
                            setStyle(
                                CaptionStyleCompat(
                                    swatch.androidColor,
                                    AndroidColor.argb(184, 0, 0, 0),
                                    AndroidColor.TRANSPARENT,
                                    CaptionStyleCompat.EDGE_TYPE_DROP_SHADOW,
                                    AndroidColor.BLACK,
                                    tf,
                                )
                            )
                            setApplyEmbeddedStyles(false)
                            setApplyEmbeddedFontSizes(false)
                            setFractionalTextSize(SubtitleView.DEFAULT_TEXT_SIZE_FRACTION * subSize)
                        }
                    },
                    modifier = Modifier.fillMaxSize(),
                )

                val overlaySubText = if (extSubActive && activeExtSubText.isNotBlank()) {
                    activeExtSubText
                } else if (!extSubActive && subDelayMs > 0L && delayedCueText.isNotBlank()) {
                    delayedCueText
                } else ""
                if (overlaySubText.isNotBlank()) {
                    val swatch = SubtitleSwatches.firstOrNull { it.id == subColor } ?: SubtitleSwatches.first()
                    Box(
                        modifier = Modifier
                            .align(Alignment.BottomCenter)
                            .padding(horizontal = 24.dp)
                            .padding(bottom = if (showOsd || !isPlaying) 108.dp else 28.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(Color(0xB8000000))
                            .padding(horizontal = 16.dp, vertical = 8.dp),
                    ) {
                        Text(
                            text = overlaySubText,
                            color = swatch.color,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.SemiBold,
                            fontSize = (18f * subSize).sp,
                            textAlign = TextAlign.Center,
                        )
                    }
                }
            }

            if (quickPlayLoading || (isBuffering && playbackError == null && quickPlayError == null)) {
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = Color(0xE6121214),
                    border = BorderStroke(1.dp, ColBorderHi),
                    modifier = Modifier
                        .align(Alignment.Center)
                        .widthIn(min = 232.dp),
                ) {
                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Rtl) {
                        Column(
                            modifier = Modifier.padding(horizontal = 32.dp, vertical = 20.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.Center,
                        ) {
                            WatchItSpinner(color = preset.accent, strokeWidth = 3.dp, modifier = Modifier.size(32.dp))
                            Spacer(Modifier.height(10.dp))
                            Text(
                                text = if (quickPlayLoading) "در حال دریافت لینک پخش..." else "در حال آماده سازی...",
                                color = ColText,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 13.sp,
                                textAlign = TextAlign.Center,
                                maxLines = 1,
                            )
                        }
                    }
                }
            }

            val errText = quickPlayError ?: playbackError
            if (errText != null) {
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = ColDrawer,
                    border = BorderStroke(1.dp, ColCrimson.copy(alpha = 0.6f)),
                    modifier = Modifier
                        .align(Alignment.Center)
                        .padding(horizontal = 24.dp),
                ) {
                    Column(
                        modifier = Modifier.padding(20.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text(
                            text = if (quickPlayError != null) "خطا در دریافت لینک پخش" else "خطا در پخش ویدیو",
                            color = ColCrimson,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Bold,
                            fontSize = 16.sp,
                        )
                        Spacer(Modifier.height(8.dp))
                        Text(
                            text = errText,
                            color = ColText,
                            fontFamily = VazirmatnFontFamily,
                            fontSize = 12.5.sp,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(16.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            AccentPillButton(
                                label = "تلاش مجدد",
                                icon = Icons.Rounded.Refresh,
                                primary = true,
                                preset = preset,
                                onClick = {
                                    if (quickPlayError != null) {
                                        onRetryQuickPlay()
                                    } else {
                                        playbackError = null
                                        exoPlayer.prepare()
                                        exoPlayer.playWhenReady = true
                                    }
                                },
                            )
                            if (quickPlayError != null && launch.pageUrl.isNotBlank()) {
                                AccentPillButton(
                                    label = "صفحه جزئیات",
                                    icon = null,
                                    primary = false,
                                    preset = preset,
                                    onClick = { onOpenDetailFromError(launch.pageUrl) },
                                )
                            } else if (currentItem?.url?.isNotBlank() == true) {
                                AccentPillButton(
                                    label = "کپی لینک",
                                    icon = Icons.Rounded.ContentCopy,
                                    primary = false,
                                    preset = preset,
                                    onClick = { onCopy(currentItem.url, "لینک پخش کپی شد!") },
                                )
                            }
                        }
                    }
                }
            }

            // OSD Overlay
            AnimatedVisibility(
                visible = showOsd || !isPlaying,
                enter = fadeIn(),
                exit = fadeOut(),
                modifier = Modifier.fillMaxSize(),
            ) {
                Box(modifier = Modifier.fillMaxSize()) {
                    // Top bar
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(Brush.verticalGradient(listOf(Color(0xB8000000), Color.Transparent)))
                            .statusBarsPadding()
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = topTitle,
                            color = Color.White.copy(alpha = 0.92f),
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 14.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        IconButton(
                            onClick = {
                                persistProgress()
                                onClose()
                            },
                        ) {
                            Icon(Icons.Rounded.Close, contentDescription = "بستن", tint = Color.White, modifier = Modifier.size(24.dp))
                        }
                    }

                    // Bottom scrubber & control bar
                    Column(
                        modifier = Modifier
                            .align(Alignment.BottomCenter)
                            .fillMaxWidth()
                            .background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xE0000000))))
                            .navigationBarsPadding()
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.End,
                        ) {
                            val tStr = if (durationSec > 0) "${formatDuration(positionSec)} / ${formatDuration(durationSec)}"
                            else formatDuration(positionSec)
                            Text(tStr, color = Color(0xE6E6EBEF), fontSize = 12.sp)
                        }

                        val frac = if (isScrubbing) scrubFraction
                        else if (durationSec > 0) (positionSec / durationSec).toFloat().coerceIn(0f, 1f) else 0f
                        val bufDisplay = maxOf(bufferedFrac, frac).coerceIn(0f, 1f)

                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(28.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 8.dp)
                                    .height(4.dp)
                                    .clip(RoundedCornerShape(2.dp))
                                    .background(Color(0x47FFFFFF)),
                            ) {
                                if (bufDisplay > 0.004f) {
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth(bufDisplay)
                                            .height(4.dp)
                                            .clip(RoundedCornerShape(2.dp))
                                            .background(Color(0x80FFFFFF)),
                                    )
                                }
                            }
                            Slider(
                                value = frac,
                                onValueChange = {
                                    isScrubbing = true
                                    scrubFraction = it
                                    showOsd = true
                                },
                                onValueChangeFinished = {
                                    isScrubbing = false
                                    if (durationSec > 0) {
                                        val targetMs = (scrubFraction * durationSec * 1000.0).toLong()
                                        exoPlayer.seekTo(targetMs)
                                        positionSec = targetMs / 1000.0
                                        persistProgress(positionSec)
                                    }
                                },
                                colors = SliderDefaults.colors(
                                    thumbColor = preset.hover,
                                    activeTrackColor = preset.hover,
                                    inactiveTrackColor = Color.Transparent,
                                ),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            IconButton(
                                onClick = {
                                    if (exoPlayer.isPlaying) exoPlayer.pause() else exoPlayer.play()
                                    showOsd = true
                                },
                            ) {
                                Icon(
                                    if (isPlaying) Icons.Rounded.Pause else Icons.Rounded.PlayArrow,
                                    contentDescription = "پخش / مکث",
                                    tint = Color.White,
                                    modifier = Modifier.size(28.dp),
                                )
                            }
                            IconButton(
                                onClick = {
                                    val t = (exoPlayer.currentPosition - 10_000L).coerceAtLeast(0L)
                                    exoPlayer.seekTo(t)
                                    persistProgress(t / 1000.0)
                                    showOsd = true
                                },
                            ) {
                                Icon(Icons.Rounded.Replay10, contentDescription = "-10s", tint = Color.White, modifier = Modifier.size(22.dp))
                            }
                            IconButton(
                                onClick = {
                                    val t = exoPlayer.currentPosition + 10_000L
                                    exoPlayer.seekTo(t)
                                    persistProgress(t / 1000.0)
                                    showOsd = true
                                },
                            ) {
                                Icon(Icons.Rounded.Forward10, contentDescription = "+10s", tint = Color.White, modifier = Modifier.size(22.dp))
                            }

                            if (playlist.size > 1) {
                                if (playlistIdx > 0) {
                                    IconButton(
                                        onClick = {
                                            persistProgress()
                                            playlistIdx -= 1
                                            showOsd = true
                                        },
                                    ) {
                                        Icon(Icons.Rounded.SkipPrevious, contentDescription = "قسمت قبل", tint = Color.White)
                                    }
                                }
                                if (playlistIdx + 1 < playlist.size) {
                                    IconButton(
                                        onClick = {
                                            persistProgress()
                                            playlistIdx += 1
                                            showOsd = true
                                        },
                                    ) {
                                        Icon(Icons.Rounded.SkipNext, contentDescription = "قسمت بعد", tint = Color.White)
                                    }
                                }
                            }

                            Spacer(Modifier.weight(1f))

                            if (playlist.size > 1) {
                                Box(
                                    modifier = Modifier
                                        .height(30.dp)
                                        .clip(RoundedCornerShape(15.dp))
                                        .background(if (showEpisodeDialog) presetBrush(preset) else SolidColor(Color(0x28FFFFFF)))
                                        .border(1.dp, if (showEpisodeDialog) Color.Transparent else Color(0x38FFFFFF), RoundedCornerShape(15.dp))
                                        .clickable {
                                            showQualityDialog = false
                                            showTrackDialog = false
                                            showEpisodeDialog = !showEpisodeDialog
                                            showOsd = true
                                        }
                                        .padding(horizontal = 10.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = "قسمت‌ها (${playlist.size})",
                                        color = if (showEpisodeDialog) preset.onAccent else Color.White,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 11.5.sp,
                                        maxLines = 1,
                                    )
                                }
                                Spacer(Modifier.width(8.dp))
                            }

                            val activeOpt = qualityOptions.getOrNull(activeQualityIdx)
                            val qualPillLabel = remember(activeOpt) {
                                val res = when {
                                    activeOpt == null -> ""
                                    activeOpt.resolution == 2160 -> "4K"
                                    activeOpt.resolution > 0 -> "${activeOpt.resolution}p"
                                    else -> activeOpt.shortLabel
                                }
                                val ver = when (activeOpt?.audioKind) {
                                    "dubbed" -> "دوبله"
                                    "hardsub" -> "زیرنویس"
                                    "original" -> "اصلی"
                                    else -> ""
                                }
                                listOf(res, ver).filter { it.isNotBlank() }.joinToString(" · ").ifBlank { "کیفیت" }
                            }
                            Box(
                                modifier = Modifier
                                    .height(30.dp)
                                    .clip(RoundedCornerShape(15.dp))
                                    .background(if (showQualityDialog) presetBrush(preset) else SolidColor(Color(0x28FFFFFF)))
                                    .border(1.dp, if (showQualityDialog) Color.Transparent else Color(0x38FFFFFF), RoundedCornerShape(15.dp))
                                    .clickable {
                                        showTrackDialog = false
                                        showEpisodeDialog = false
                                        showQualityDialog = !showQualityDialog
                                        showOsd = true
                                    }
                                    .padding(horizontal = 11.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(
                                    text = qualPillLabel,
                                    color = if (showQualityDialog) preset.onAccent else Color.White,
                                    fontFamily = VazirmatnFontFamily,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 11.5.sp,
                                    maxLines = 1,
                                )
                            }

                            IconButton(
                                onClick = {
                                    showQualityDialog = false
                                    showEpisodeDialog = false
                                    showTrackDialog = !showTrackDialog
                                    showOsd = true
                                },
                            ) {
                                Icon(
                                    Icons.Rounded.Subtitles,
                                    contentDescription = "زیرنویس و صدا",
                                    tint = if (showTrackDialog) preset.hover else Color.White,
                                    modifier = Modifier.size(22.dp),
                                )
                            }

                            IconButton(onClick = { isLandscape = !isLandscape }) {
                                Icon(
                                    if (isLandscape) Icons.Rounded.FullscreenExit else Icons.Rounded.Fullscreen,
                                    contentDescription = "چرخش",
                                    tint = Color.White,
                                    modifier = Modifier.size(23.dp),
                                )
                            }
                        }
                    }

                    // Episode List Selector Overlay
                    if (showEpisodeDialog && playlist.size > 1) {
                        val listState = rememberLazyListState(
                            initialFirstVisibleItemIndex = (playlistIdx - 2).coerceAtLeast(0),
                        )
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(Color(0x88000000))
                                .clickable { showEpisodeDialog = false },
                            contentAlignment = Alignment.Center,
                        ) {
                            Surface(
                                shape = RoundedCornerShape(16.dp),
                                color = ColDrawer,
                                border = BorderStroke(1.dp, ColBorderHi),
                                modifier = Modifier
                                    .width(320.dp)
                                    .heightIn(max = 360.dp)
                                    .clickable(enabled = false) {},
                            ) {
                                Column(modifier = Modifier.padding(16.dp)) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                    ) {
                                        Text(
                                            text = "${playlist.size} قسمت",
                                            color = ColTextMuted,
                                            fontFamily = VazirmatnFontFamily,
                                            fontSize = 12.sp,
                                        )
                                        Text(
                                            text = "لیست قسمت‌ها",
                                            color = ColText,
                                            fontFamily = VazirmatnFontFamily,
                                            fontWeight = FontWeight.Bold,
                                            fontSize = 15.sp,
                                        )
                                    }
                                    Spacer(Modifier.height(10.dp))
                                    LazyColumn(
                                        state = listState,
                                        verticalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        itemsIndexed(playlist) { idx, ep ->
                                            val active = idx == playlistIdx
                                            val epLbl = ep.label.ifBlank { "قسمت %02d".format(idx + 1) }
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .clip(RoundedCornerShape(10.dp))
                                                    .background(if (active) presetBrush(preset) else SolidColor(Color(0x14FFFFFF)))
                                                    .clickable {
                                                        showEpisodeDialog = false
                                                        if (idx != playlistIdx) {
                                                            persistProgress()
                                                            playlistIdx = idx
                                                            showOsd = true
                                                        }
                                                    }
                                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.SpaceBetween,
                                            ) {
                                                if (active) {
                                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                                        Icon(Icons.Rounded.Check, contentDescription = null, tint = preset.onAccent, modifier = Modifier.size(16.dp))
                                                        Spacer(Modifier.width(6.dp))
                                                        Text(
                                                            text = "در حال پخش",
                                                            color = preset.onAccent.copy(alpha = 0.88f),
                                                            fontFamily = VazirmatnFontFamily,
                                                            fontSize = 11.sp,
                                                        )
                                                    }
                                                } else {
                                                    Spacer(Modifier.width(4.dp))
                                                }
                                                Text(
                                                    text = epLbl,
                                                    color = if (active) preset.onAccent else ColText,
                                                    fontFamily = VazirmatnFontFamily,
                                                    fontWeight = FontWeight.SemiBold,
                                                    fontSize = 13.sp,
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }

                    // Quality & Version Selector Overlay
                    if (showQualityDialog) {
                        val availableVersions = remember(qualityOptions) {
                            val present = qualityOptions.map { it.audioKind.ifBlank { "other" } }.toSet()
                            listOf("dubbed", "hardsub", "original", "other").filter { it in present }
                        }
                        val showVersionTabs = availableVersions.size > 1
                        var selectedVersion by remember(showQualityDialog, activeQualityIdx) {
                            mutableStateOf(
                                qualityOptions.getOrNull(activeQualityIdx)?.audioKind?.ifBlank { "other" }
                                    ?: availableVersions.firstOrNull()
                                    ?: "other"
                            )
                        }
                        val filteredOptions = remember(qualityOptions, showVersionTabs, selectedVersion) {
                            qualityOptions.mapIndexedNotNull { idx, opt ->
                                val k = opt.audioKind.ifBlank { "other" }
                                if (!showVersionTabs || k == selectedVersion) idx to opt else null
                            }
                        }

                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(Color(0x88000000))
                                .clickable { showQualityDialog = false },
                            contentAlignment = Alignment.Center,
                        ) {
                            Surface(
                                shape = RoundedCornerShape(16.dp),
                                color = ColDrawer,
                                border = BorderStroke(1.dp, ColBorderHi),
                                modifier = Modifier
                                    .width(320.dp)
                                    .heightIn(max = 340.dp)
                                    .clickable(enabled = false) {},
                            ) {
                                Column(modifier = Modifier.padding(16.dp)) {
                                    Text(
                                        text = "کیفیت و نسخه پخش",
                                        color = ColText,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 15.sp,
                                    )
                                    if (showVersionTabs) {
                                        Spacer(Modifier.height(10.dp))
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        ) {
                                            availableVersions.forEach { ver ->
                                                val isSel = ver == selectedVersion
                                                val verTitle = when (ver) {
                                                    "dubbed" -> if (availableVersions.size >= 3) "دوبله" else "دوبله فارسی"
                                                    "hardsub" -> if (availableVersions.size >= 3) "زیرنویس" else "زیرنویس چسبیده"
                                                    "original" -> "زبان اصلی"
                                                    else -> "سایر"
                                                }
                                                Box(
                                                    modifier = Modifier
                                                        .weight(1f)
                                                        .height(30.dp)
                                                        .clip(RoundedCornerShape(15.dp))
                                                        .background(if (isSel) presetBrush(preset) else SolidColor(Color(0x18FFFFFF)))
                                                        .border(1.dp, if (isSel) Color.Transparent else ColBorder, RoundedCornerShape(15.dp))
                                                        .clickable { selectedVersion = ver },
                                                    contentAlignment = Alignment.Center,
                                                ) {
                                                    Text(
                                                        text = verTitle,
                                                        color = if (isSel) preset.onAccent else ColText,
                                                        fontFamily = VazirmatnFontFamily,
                                                        fontWeight = FontWeight.SemiBold,
                                                        fontSize = 11.5.sp,
                                                        maxLines = 1,
                                                    )
                                                }
                                            }
                                        }
                                    }
                                    Spacer(Modifier.height(10.dp))
                                    if (filteredOptions.isEmpty()) {
                                        Text("تغییر کیفیت برای این مورد در دسترس نیست.", color = ColTextMuted, fontFamily = VazirmatnFontFamily, fontSize = 12.5.sp)
                                    } else {
                                        LazyColumn(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                            items(filteredOptions, key = { it.first }) { (idx, opt) ->
                                                val active = idx == activeQualityIdx
                                                val displayLabel = if (showVersionTabs) {
                                                    opt.label
                                                        .replace(" — دوبله", "")
                                                        .replace(" — زیرنویس", "")
                                                        .replace(" — زبان اصلی", "")
                                                        .trim()
                                                } else {
                                                    opt.label
                                                }
                                                Row(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .clip(RoundedCornerShape(10.dp))
                                                        .background(if (active) presetBrush(preset) else SolidColor(Color(0x14FFFFFF)))
                                                        .clickable {
                                                            showQualityDialog = false
                                                            if (idx != activeQualityIdx) {
                                                                val resumeMs = exoPlayer.currentPosition.coerceAtLeast(0L)
                                                                val prevUrl = currentItem?.url
                                                                pendingResumeMs = resumeMs
                                                                activeQualityIdx = idx
                                                                if (opt.playlist.isNotEmpty()) {
                                                                    playlist = opt.playlist
                                                                    playlistIdx = opt.playlistIdx.coerceIn(0, opt.playlist.lastIndex)
                                                                }
                                                                persistProgress(resumeMs / 1000.0)
                                                                onToast("تغییر کیفیت به ${opt.shortLabel}")
                                                                // Fallback if playlist didn't change currentItem.url
                                                                if (playlist.getOrNull(playlistIdx)?.url == prevUrl) {
                                                                    pendingResumeMs = -1L
                                                                    scope.launch {
                                                                        if (activeProxyToken.isNotBlank()) {
                                                                            WatchItCore.stopStreamProxy(activeProxyToken)
                                                                            activeProxyToken = ""
                                                                        }
                                                                        val playUrl = try {
                                                                            val handle = WatchItCore.startStreamProxy(opt.item.url)
                                                                            activeProxyToken = handle.token
                                                                            handle.localUrl.ifBlank { opt.item.url }
                                                                        } catch (_: Exception) {
                                                                            opt.item.url
                                                                        }
                                                                        exoPlayer.setMediaItem(MediaItem.fromUri(playUrl), resumeMs)
                                                                        exoPlayer.prepare()
                                                                        exoPlayer.playWhenReady = true
                                                                    }
                                                                }
                                                            }
                                                        }
                                                        .padding(horizontal = 12.dp, vertical = 10.dp),
                                                    verticalAlignment = Alignment.CenterVertically,
                                                ) {
                                                    if (active) {
                                                        Icon(Icons.Rounded.Check, contentDescription = null, tint = preset.onAccent, modifier = Modifier.size(16.dp))
                                                        Spacer(Modifier.width(8.dp))
                                                    }
                                                    Text(displayLabel, color = ColText, fontFamily = VazirmatnFontFamily, fontSize = 13.sp)
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }

                    // Subtitle, Audio & Speed Overlay
                    if (showTrackDialog) {
                        val triggerOnlineSearch: (Boolean) -> Unit = { force ->
                            showOnlineSubs = true
                            if (force || (onlineSubResults.isEmpty() && !onlineSubLoading)) {
                                onlineSubLoading = true
                                onlineSubError = null
                                onlineSubResults = emptyList()
                                val itemNow = currentItem
                                val epHint = listOf(metaSeasonTitle, itemNow?.label.orEmpty(), itemNow?.url.orEmpty())
                                    .filter { it.isNotBlank() }
                                    .joinToString(" ")
                                scope.launch {
                                    try {
                                        val res = WatchItCore.searchOnlineSubtitles(
                                            imdbId = metaImdbId,
                                            title = launch.title,
                                            year = "",
                                            epHint = epHint,
                                            isSeries = launch.isSeries,
                                        )
                                        onlineSubLoading = false
                                        if (res.isEmpty()) {
                                            onlineSubError = "زیرنویسی برای این عنوان پیدا نشد"
                                        } else {
                                            onlineSubResults = res
                                        }
                                    } catch (e: Exception) {
                                        onlineSubLoading = false
                                        onlineSubError = e.message ?: "خطا در جستجوی زیرنویس آنلاین"
                                    }
                                }
                            }
                        }

                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(Color(0x88000000))
                                .clickable {
                                    showTrackDialog = false
                                    showOnlineSubs = false
                                },
                            contentAlignment = Alignment.Center,
                        ) {
                            Surface(
                                shape = RoundedCornerShape(16.dp),
                                color = ColDrawer,
                                border = BorderStroke(1.dp, ColBorderHi),
                                modifier = Modifier
                                    .width(344.dp)
                                    .heightIn(max = 382.dp)
                                    .clickable(enabled = false) {},
                            ) {
                                Column(modifier = Modifier.padding(14.dp)) {
                                    if (showOnlineSubs) {
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .height(28.dp)
                                                    .clip(RoundedCornerShape(14.dp))
                                                    .background(Color(0x16FFFFFF))
                                                    .border(1.dp, ColBorder, RoundedCornerShape(14.dp))
                                                    .clickable { showOnlineSubs = false }
                                                    .padding(horizontal = 12.dp),
                                                contentAlignment = Alignment.Center,
                                            ) {
                                                Text(
                                                    text = "بازگشت",
                                                    color = ColText,
                                                    fontFamily = VazirmatnFontFamily,
                                                    fontWeight = FontWeight.SemiBold,
                                                    fontSize = 11.sp,
                                                )
                                            }
                                            Text(
                                                text = "زیرنویس آنلاین (Subf2m + OpenSub)",
                                                color = ColText,
                                                fontFamily = VazirmatnFontFamily,
                                                fontWeight = FontWeight.Bold,
                                                fontSize = 11.5.sp,
                                                maxLines = 1,
                                            )
                                        }
                                        Spacer(Modifier.height(10.dp))
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .height(1.dp)
                                                .background(ColBorder),
                                        )
                                        Spacer(Modifier.height(10.dp))

                                        when {
                                            onlineSubLoading -> {
                                                Column(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .height(180.dp),
                                                    verticalArrangement = Arrangement.Center,
                                                    horizontalAlignment = Alignment.CenterHorizontally,
                                                ) {
                                                    WatchItSpinner(modifier = Modifier.size(30.dp), color = preset.hover, strokeWidth = 3.dp)
                                                    Spacer(Modifier.height(12.dp))
                                                    Text(
                                                        text = "در حال جستجوی زیرنویس فارسی و انگلیسی...",
                                                        color = ColTextMuted,
                                                        fontFamily = VazirmatnFontFamily,
                                                        fontSize = 12.sp,
                                                        textAlign = TextAlign.Center,
                                                    )
                                                }
                                            }

                                            onlineSubError != null || onlineSubResults.isEmpty() -> {
                                                Column(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .height(180.dp),
                                                    verticalArrangement = Arrangement.Center,
                                                    horizontalAlignment = Alignment.CenterHorizontally,
                                                ) {
                                                    Text(
                                                        text = onlineSubError ?: "زیرنویسی برای این عنوان پیدا نشد",
                                                        color = ColTextMuted,
                                                        fontFamily = VazirmatnFontFamily,
                                                        fontSize = 12.sp,
                                                        textAlign = TextAlign.Center,
                                                    )
                                                    Spacer(Modifier.height(12.dp))
                                                    Box(
                                                        modifier = Modifier
                                                            .height(32.dp)
                                                            .clip(RoundedCornerShape(16.dp))
                                                            .background(presetBrush(preset))
                                                            .clickable { triggerOnlineSearch(true) }
                                                            .padding(horizontal = 18.dp),
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text(
                                                            text = "تلاش مجدد",
                                                            color = preset.onAccent,
                                                            fontFamily = VazirmatnFontFamily,
                                                            fontWeight = FontWeight.SemiBold,
                                                            fontSize = 11.5.sp,
                                                        )
                                                    }
                                                }
                                            }

                                            else -> {
                                                LazyColumn(
                                                    verticalArrangement = Arrangement.spacedBy(6.dp),
                                                    modifier = Modifier.fillMaxWidth(),
                                                ) {
                                                    itemsIndexed(onlineSubResults) { _, res ->
                                                        val isBusy = onlineSubBusyUrl == res.downloadUrl
                                                        Row(
                                                            modifier = Modifier
                                                                .fillMaxWidth()
                                                                .clip(RoundedCornerShape(10.dp))
                                                                .background(if (isBusy) preset.accent.copy(alpha = 0.24f) else Color(0x0EFFFFFF))
                                                                .border(
                                                                    1.dp,
                                                                    if (isBusy) preset.hover else ColBorder,
                                                                    RoundedCornerShape(10.dp),
                                                                )
                                                                .clickable(enabled = onlineSubBusyUrl.isEmpty()) {
                                                                    onlineSubBusyUrl = res.downloadUrl
                                                                    scope.launch {
                                                                        try {
                                                                            val dl = WatchItCore.downloadOnlineSubtitle(res)
                                                                            delayJob?.cancel()
                                                                            delayedCueText = ""
                                                                            extSubCues = dl.cues
                                                                            extSubName = dl.name
                                                                            extSubActive = true
                                                                            extSubOffsetMs = 0L
                                                                            trackSelector.setParameters(
                                                                                trackSelector.buildUponParameters()
                                                                                    .setTrackTypeDisabled(C.TRACK_TYPE_TEXT, true)
                                                                                    .clearOverridesOfType(C.TRACK_TYPE_TEXT)
                                                                            )
                                                                            onlineSubBusyUrl = ""
                                                                            showOnlineSubs = false
                                                                            showTrackDialog = false
                                                                            onToast("زیرنویس آنلاین فعال شد: ${dl.name}")
                                                                        } catch (e: Exception) {
                                                                            onlineSubBusyUrl = ""
                                                                            onToast(e.message ?: "خطا در دانلود زیرنویس")
                                                                        }
                                                                    }
                                                                }
                                                                .padding(horizontal = 10.dp, vertical = 8.dp),
                                                            verticalAlignment = Alignment.CenterVertically,
                                                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                                                        ) {
                                                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                                                Box(
                                                                    modifier = Modifier
                                                                        .clip(RoundedCornerShape(8.dp))
                                                                        .background(
                                                                            if (res.language == "fa") preset.accent.copy(alpha = 0.26f)
                                                                            else Color(0x20FFFFFF),
                                                                        )
                                                                        .padding(horizontal = 7.dp, vertical = 2.dp),
                                                                ) {
                                                                    Text(
                                                                        text = res.langLabel,
                                                                        color = if (res.language == "fa") ColText else ColTextMuted,
                                                                        fontFamily = VazirmatnFontFamily,
                                                                        fontWeight = FontWeight.Bold,
                                                                        fontSize = 10.sp,
                                                                    )
                                                                }
                                                                Spacer(Modifier.height(2.dp))
                                                                Text(
                                                                    text = if (res.provider == "OpenSubtitles") "OpenSub" else res.provider,
                                                                    color = ColTextDim,
                                                                    fontSize = 9.5.sp,
                                                                )
                                                            }
                                                            if (isBusy) {
                                                                WatchItSpinner(modifier = Modifier.size(16.dp), color = preset.hover, strokeWidth = 2.dp)
                                                            }
                                                            Text(
                                                                text = if (isBusy) "در حال دانلود..." else res.release,
                                                                color = ColText,
                                                                fontFamily = VazirmatnFontFamily,
                                                                fontSize = 11.sp,
                                                                maxLines = 2,
                                                                overflow = TextOverflow.Ellipsis,
                                                                textAlign = TextAlign.End,
                                                                modifier = Modifier.weight(1f),
                                                            )
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    } else {
                                    // Pinned 2-tab bar (matching Desktop player popover)
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    ) {
                                        val tab1Active = trackMenuTab == 1
                                        val tab0Active = trackMenuTab == 0
                                        Box(
                                            modifier = Modifier
                                                .weight(1f)
                                                .height(32.dp)
                                                .clip(RoundedCornerShape(16.dp))
                                                .background(if (tab1Active) presetBrush(preset) else SolidColor(Color(0x16FFFFFF)))
                                                .border(1.dp, if (tab1Active) preset.hover else ColBorder, RoundedCornerShape(16.dp))
                                                .clickable { trackMenuTab = 1 },
                                            contentAlignment = Alignment.Center,
                                        ) {
                                            Text(
                                                text = "تنظیمات زیرنویس",
                                                color = if (tab1Active) preset.onAccent else ColTextMuted,
                                                fontFamily = VazirmatnFontFamily,
                                                fontWeight = FontWeight.SemiBold,
                                                fontSize = 11.5.sp,
                                                maxLines = 1,
                                            )
                                        }
                                        Box(
                                            modifier = Modifier
                                                .weight(1f)
                                                .height(32.dp)
                                                .clip(RoundedCornerShape(16.dp))
                                                .background(if (tab0Active) presetBrush(preset) else SolidColor(Color(0x16FFFFFF)))
                                                .border(1.dp, if (tab0Active) preset.hover else ColBorder, RoundedCornerShape(16.dp))
                                                .clickable { trackMenuTab = 0 },
                                            contentAlignment = Alignment.Center,
                                        ) {
                                            Text(
                                                text = "صدا و زیرنویس",
                                                color = if (tab0Active) preset.onAccent else ColTextMuted,
                                                fontFamily = VazirmatnFontFamily,
                                                fontWeight = FontWeight.SemiBold,
                                                fontSize = 11.5.sp,
                                                maxLines = 1,
                                            )
                                        }
                                    }

                                    Spacer(Modifier.height(10.dp))
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .height(1.dp)
                                            .background(ColBorder),
                                    )
                                    Spacer(Modifier.height(10.dp))

                                    LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                        if (trackMenuTab == 0) {
                                            item {
                                                Text(
                                                    text = if (subTracks.isNotEmpty()) "زیرنویس (${subTracks.size})" else "زیرنویس",
                                                    color = ColTextMuted,
                                                    fontFamily = VazirmatnFontFamily,
                                                    fontWeight = FontWeight.Bold,
                                                    fontSize = 12.sp,
                                                    textAlign = TextAlign.End,
                                                    modifier = Modifier.fillMaxWidth(),
                                                )
                                            }
                                            item {
                                                val offSelected = !extSubActive && subTracks.none { it.selected }
                                                TrackRow(
                                                    label = "خاموش",
                                                    selected = offSelected,
                                                    accent = preset.hover,
                                                    onClick = {
                                                        delayJob?.cancel()
                                                        delayedCueText = ""
                                                        extSubActive = false
                                                        trackSelector.setParameters(
                                                            trackSelector.buildUponParameters()
                                                                .setTrackTypeDisabled(C.TRACK_TYPE_TEXT, true)
                                                                .clearOverridesOfType(C.TRACK_TYPE_TEXT)
                                                        )
                                                        showTrackDialog = false
                                                    },
                                                )
                                            }
                                            if (extSubName.isNotBlank()) {
                                                item {
                                                    TrackRow(
                                                        label = "فایل: $extSubName",
                                                        selected = extSubActive,
                                                        accent = preset.hover,
                                                        onClick = {
                                                            delayJob?.cancel()
                                                            delayedCueText = ""
                                                            extSubActive = true
                                                            trackSelector.setParameters(
                                                                trackSelector.buildUponParameters()
                                                                    .setTrackTypeDisabled(C.TRACK_TYPE_TEXT, true)
                                                                    .clearOverridesOfType(C.TRACK_TYPE_TEXT)
                                                            )
                                                            showTrackDialog = false
                                                        },
                                                    )
                                                }
                                            }
                                            itemsIndexed(subTracks) { _, t ->
                                                TrackRow(
                                                    label = t.label,
                                                    selected = !extSubActive && t.selected,
                                                    accent = preset.hover,
                                                    onClick = {
                                                        delayJob?.cancel()
                                                        delayedCueText = ""
                                                        extSubActive = false
                                                        trackSelector.setParameters(
                                                            trackSelector.buildUponParameters()
                                                                .setTrackTypeDisabled(C.TRACK_TYPE_TEXT, false)
                                                                .setOverrideForType(TrackSelectionOverride(t.group.mediaTrackGroup, t.trackIndex))
                                                        )
                                                        showTrackDialog = false
                                                    },
                                                )
                                            }
                                            item {
                                                Row(
                                                    modifier = Modifier.fillMaxWidth(),
                                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                                ) {
                                                    Box(
                                                        modifier = Modifier
                                                            .weight(1f)
                                                            .height(34.dp)
                                                            .clip(RoundedCornerShape(17.dp))
                                                            .background(Color(0x18FFFFFF))
                                                            .border(1.dp, ColBorderHi, RoundedCornerShape(17.dp))
                                                            .clickable {
                                                                showTrackDialog = false
                                                                subPickerLauncher.launch(arrayOf("*/*"))
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text(
                                                            text = "فایل (.srt)",
                                                            color = ColText,
                                                            fontFamily = VazirmatnFontFamily,
                                                            fontWeight = FontWeight.SemiBold,
                                                            fontSize = 11.5.sp,
                                                        )
                                                    }
                                                    Box(
                                                        modifier = Modifier
                                                            .weight(1f)
                                                            .height(34.dp)
                                                            .clip(RoundedCornerShape(17.dp))
                                                            .background(presetBrush(preset))
                                                            .clickable { triggerOnlineSearch(false) },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text(
                                                            text = "جستجوی آنلاین",
                                                            color = preset.onAccent,
                                                            fontFamily = VazirmatnFontFamily,
                                                            fontWeight = FontWeight.SemiBold,
                                                            fontSize = 11.5.sp,
                                                        )
                                                    }
                                                }
                                            }

                                            item {
                                                Spacer(Modifier.height(4.dp))
                                                Text(
                                                    text = "صدا",
                                                    color = ColTextMuted,
                                                    fontFamily = VazirmatnFontFamily,
                                                    fontWeight = FontWeight.Bold,
                                                    fontSize = 12.sp,
                                                    textAlign = TextAlign.End,
                                                    modifier = Modifier.fillMaxWidth(),
                                                )
                                            }
                                            itemsIndexed(audioTracks) { _, t ->
                                                TrackRow(
                                                    label = t.label,
                                                    selected = t.selected,
                                                    accent = preset.hover,
                                                    onClick = {
                                                        trackSelector.setParameters(
                                                            trackSelector.buildUponParameters()
                                                                .setOverrideForType(TrackSelectionOverride(t.group.mediaTrackGroup, t.trackIndex))
                                                        )
                                                        showTrackDialog = false
                                                    },
                                                )
                                            }
                                        } else {
                                            item {
                                                // Size control
                                                Text(
                                                    text = "سایز زیرنویس",
                                                    color = ColTextMuted,
                                                    fontFamily = VazirmatnFontFamily,
                                                    fontWeight = FontWeight.Bold,
                                                    fontSize = 11.5.sp,
                                                    textAlign = TextAlign.End,
                                                    modifier = Modifier.fillMaxWidth(),
                                                )
                                                Spacer(Modifier.height(6.dp))
                                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                                    Box(
                                                        modifier = Modifier
                                                            .width(46.dp)
                                                            .height(32.dp)
                                                            .clip(RoundedCornerShape(16.dp))
                                                            .background(Color(0x1EFFFFFF))
                                                            .clickable {
                                                                val next = ((subSize - 0.10f).coerceIn(0.70f, 1.70f) * 100).toInt() / 100f
                                                                subSize = next
                                                                onUpdateSubSettings(next, subColor)
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text("−", color = ColText, fontSize = 16.sp, fontWeight = FontWeight.Bold)
                                                    }
                                                    Box(
                                                        modifier = Modifier
                                                            .weight(1f)
                                                            .height(32.dp)
                                                            .clip(RoundedCornerShape(16.dp))
                                                            .background(Color(0x14FFFFFF))
                                                            .clickable {
                                                                subSize = 1.0f
                                                                onUpdateSubSettings(1.0f, subColor)
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text("${(subSize * 100).toInt()}%", color = ColText, fontFamily = VazirmatnFontFamily, fontSize = 12.5.sp)
                                                    }
                                                    Box(
                                                        modifier = Modifier
                                                            .width(46.dp)
                                                            .height(32.dp)
                                                            .clip(RoundedCornerShape(16.dp))
                                                            .background(Color(0x1EFFFFFF))
                                                            .clickable {
                                                                val next = ((subSize + 0.10f).coerceIn(0.70f, 1.70f) * 100).toInt() / 100f
                                                                subSize = next
                                                                onUpdateSubSettings(next, subColor)
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text("+", color = ColText, fontSize = 16.sp, fontWeight = FontWeight.Bold)
                                                    }
                                                }

                                                Spacer(Modifier.height(12.dp))

                                                // Color swatches
                                                Text(
                                                    text = "رنگ زیرنویس",
                                                    color = ColTextMuted,
                                                    fontFamily = VazirmatnFontFamily,
                                                    fontWeight = FontWeight.Bold,
                                                    fontSize = 11.5.sp,
                                                    textAlign = TextAlign.End,
                                                    modifier = Modifier.fillMaxWidth(),
                                                )
                                                Spacer(Modifier.height(8.dp))
                                                Row(
                                                    modifier = Modifier.fillMaxWidth(),
                                                    horizontalArrangement = Arrangement.SpaceEvenly,
                                                ) {
                                                    SubtitleSwatches.forEach { sw ->
                                                        val active = subColor == sw.id
                                                        Box(
                                                            modifier = Modifier
                                                                .size(30.dp)
                                                                .clip(CircleShape)
                                                                .border(
                                                                    width = if (active) 2.5.dp else 1.dp,
                                                                    color = if (active) preset.accent else ColBorderHi,
                                                                    shape = CircleShape,
                                                                )
                                                                .background(sw.color, CircleShape)
                                                                .clickable {
                                                                    subColor = sw.id
                                                                    onUpdateSubSettings(subSize, sw.id)
                                                                },
                                                            contentAlignment = Alignment.Center,
                                                        ) {
                                                            if (active) {
                                                                Icon(Icons.Rounded.Check, contentDescription = null, tint = Color(0xE60F0F14), modifier = Modifier.size(15.dp))
                                                            }
                                                        }
                                                    }
                                                }

                                                Spacer(Modifier.height(12.dp))

                                                // Timing offset (-30..+30s for external .srt/.vtt, 0..+10s for embedded)
                                                Text(
                                                    text = "زمان‌بندی زیرنویس",
                                                    color = ColTextMuted,
                                                    fontFamily = VazirmatnFontFamily,
                                                    fontWeight = FontWeight.Bold,
                                                    fontSize = 11.5.sp,
                                                    textAlign = TextAlign.End,
                                                    modifier = Modifier.fillMaxWidth(),
                                                )
                                                Spacer(Modifier.height(6.dp))
                                                val activeDelayMs = if (extSubActive) extSubOffsetMs else subDelayMs
                                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                                    Box(
                                                        modifier = Modifier
                                                            .width(62.dp)
                                                            .height(32.dp)
                                                            .clip(RoundedCornerShape(16.dp))
                                                            .background(Color(0x1EFFFFFF))
                                                            .clickable {
                                                                if (extSubActive) {
                                                                    extSubOffsetMs = (extSubOffsetMs - 500L).coerceIn(-30_000L, 30_000L)
                                                                } else {
                                                                    subDelayMs = (subDelayMs - 500L).coerceIn(0L, 10_000L)
                                                                    if (subDelayMs == 0L) delayedCueText = ""
                                                                }
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text("−0.5s", color = ColText, fontSize = 11.5.sp)
                                                    }
                                                    Box(
                                                        modifier = Modifier
                                                            .weight(1f)
                                                            .height(32.dp)
                                                            .clip(RoundedCornerShape(16.dp))
                                                            .background(Color(0x14FFFFFF))
                                                            .clickable {
                                                                if (extSubActive) {
                                                                    extSubOffsetMs = 0L
                                                                } else {
                                                                    subDelayMs = 0L
                                                                    delayedCueText = ""
                                                                }
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text(String.format("%+.1fs", activeDelayMs / 1000.0), color = ColText, fontSize = 12.5.sp)
                                                    }
                                                    Box(
                                                        modifier = Modifier
                                                            .width(62.dp)
                                                            .height(32.dp)
                                                            .clip(RoundedCornerShape(16.dp))
                                                            .background(Color(0x1EFFFFFF))
                                                            .clickable {
                                                                if (extSubActive) {
                                                                    extSubOffsetMs = (extSubOffsetMs + 500L).coerceIn(-30_000L, 30_000L)
                                                                } else {
                                                                    subDelayMs = (subDelayMs + 500L).coerceIn(0L, 10_000L)
                                                                }
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text("+0.5s", color = ColText, fontSize = 11.5.sp)
                                                    }
                                                }
                                            }
                                        }

                                        item {
                                            Spacer(Modifier.height(6.dp))
                                            Text(
                                                text = "سرعت پخش",
                                                color = ColTextMuted,
                                                fontFamily = VazirmatnFontFamily,
                                                fontWeight = FontWeight.Bold,
                                                fontSize = 12.sp,
                                                textAlign = TextAlign.End,
                                                modifier = Modifier.fillMaxWidth(),
                                            )
                                            Spacer(Modifier.height(6.dp))
                                            Row(horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                                                listOf(0.5f, 0.75f, 1.0f, 1.25f, 1.5f, 2.0f).forEach { sp ->
                                                    val active = kotlin.math.abs(speed - sp) < 0.02f
                                                    Box(
                                                        modifier = Modifier
                                                            .weight(1f)
                                                            .height(30.dp)
                                                            .clip(RoundedCornerShape(15.dp))
                                                            .background(if (active) presetBrush(preset) else SolidColor(Color(0x18FFFFFF)))
                                                            .clickable {
                                                                speed = sp
                                                                exoPlayer.playbackParameters = PlaybackParameters(sp)
                                                            },
                                                        contentAlignment = Alignment.Center,
                                                    ) {
                                                        Text("${sp}x", color = ColText, fontSize = 10.5.sp)
                                                    }
                                                }
                                            }
                                        }
                                    }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // Floating Auto-Next ("قسمت بعدی") Card (visible in last 30s even when OSD hides)
            if (showAutoNextCard && !showQualityDialog && !showTrackDialog && !showEpisodeDialog) {
                val nextEp = playlist.getOrNull(playlistIdx + 1)
                if (nextEp != null) {
                    val secsLeft = kotlin.math.ceil(autoNextRemSec).toInt().coerceAtLeast(1)
                    val progressFrac = (1.0 - autoNextRemSec / autoNextWindowSec).toFloat().coerceIn(0f, 1f)
                    val nextLbl = nextEp.label.ifBlank { "قسمت %02d".format(playlistIdx + 2) }
                    Surface(
                        shape = RoundedCornerShape(14.dp),
                        color = Color(0xF0121216),
                        border = BorderStroke(1.dp, ColBorderHi),
                        modifier = Modifier
                            .align(Alignment.BottomEnd)
                            .navigationBarsPadding()
                            .padding(end = 20.dp, bottom = if (showOsd) 114.dp else 24.dp)
                            .width(292.dp),
                    ) {
                        Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp)) {
                            Text(
                                text = "قسمت بعدی · پخش خودکار تا $secsLeft ثانیه",
                                color = ColTextMuted,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 11.sp,
                                textAlign = TextAlign.End,
                                modifier = Modifier.fillMaxWidth(),
                            )
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = nextLbl,
                                color = ColText,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.Bold,
                                fontSize = 14.sp,
                                textAlign = TextAlign.End,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.fillMaxWidth(),
                            )
                            Spacer(Modifier.height(10.dp))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Box(
                                    modifier = Modifier
                                        .height(32.dp)
                                        .clip(RoundedCornerShape(16.dp))
                                        .background(Color(0x20FFFFFF))
                                        .border(1.dp, ColBorder, RoundedCornerShape(16.dp))
                                        .clickable { autoNextDismissedUrl = curStreamUrl }
                                        .padding(horizontal = 14.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = "لغو",
                                        color = ColText,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 11.5.sp,
                                    )
                                }
                                Box(
                                    modifier = Modifier
                                        .height(32.dp)
                                        .clip(RoundedCornerShape(16.dp))
                                        .background(presetBrush(preset))
                                        .clickable {
                                            autoNextTriggeredUrl = curStreamUrl
                                            persistProgress(durationSec)
                                            playlistIdx += 1
                                        }
                                        .padding(horizontal = 16.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(Icons.Rounded.PlayArrow, contentDescription = null, tint = preset.onAccent, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text(
                                            text = "پخش الان",
                                            color = preset.onAccent,
                                            fontFamily = VazirmatnFontFamily,
                                            fontWeight = FontWeight.Bold,
                                            fontSize = 11.5.sp,
                                        )
                                    }
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(3.dp)
                                    .clip(RoundedCornerShape(2.dp))
                                    .background(Color(0x24FFFFFF)),
                            ) {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth(progressFrac)
                                        .height(3.dp)
                                        .clip(RoundedCornerShape(2.dp))
                                        .background(preset.accent),
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun TrackRow(
    label: String,
    selected: Boolean,
    accent: Color,
    onClick: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(8.dp))
            .background(if (selected) accent.copy(alpha = 0.20f) else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (selected) {
            Icon(Icons.Rounded.Check, contentDescription = null, tint = accent, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(8.dp))
        }
        Text(
            text = label,
            color = ColText,
            fontFamily = VazirmatnFontFamily,
            fontSize = 13.sp,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
