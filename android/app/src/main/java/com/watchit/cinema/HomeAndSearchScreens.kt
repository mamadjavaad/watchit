package com.watchit.cinema

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronLeft
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun HomeScreen(
    home: HomePage?,
    loading: Boolean,
    error: String?,
    watchHistory: List<HistoryEntry>,
    theme: ThemeState,
    updateInfo: UpdateInfo? = null,
    updateDismissed: Boolean = false,
    onDownloadUpdate: (String) -> Unit = {},
    onDismissUpdate: () -> Unit = {},
    onRetry: () -> Unit,
    onOpenDetail: (String) -> Unit,
    onQuickPlay: (String, String) -> Unit,
    onResumeHistory: (HistoryEntry) -> Unit,
    onRemoveHistory: (String) -> Unit,
) {
    val preset = theme.preset
    val emptyCatalog = home == null || (home.hero.isEmpty() && home.sections.isEmpty())

    if (loading && emptyCatalog) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                WatchItSpinner(color = preset.accent, strokeWidth = 3.dp)
                Spacer(Modifier.height(12.dp))
                Text(
                    "در حال بارگذاری...",
                    color = ColTextMuted,
                    fontFamily = VazirmatnFontFamily,
                    fontSize = 14.sp,
                )
            }
        }
        return
    }

    if ((error != null && home == null) || (home != null && emptyCatalog)) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(24.dp),
            contentAlignment = Alignment.Center,
        ) {
            Surface(
                shape = RoundedCornerShape(16.dp),
                color = ColSurface,
                border = BorderStroke(1.dp, ColCrimson.copy(alpha = 0.5f)),
            ) {
                Column(
                    modifier = Modifier.padding(22.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        text = if (error != null) "خطا در اتصال به سایت" else "محتوایی دریافت نشد",
                        color = ColText,
                        fontFamily = VazirmatnFontFamily,
                        fontWeight = FontWeight.Bold,
                        fontSize = 16.sp,
                    )
                    Spacer(Modifier.height(8.dp))
                    Text(
                        text = error ?: "عنوانی از سایت دریافت نشد. اتصال خود را بررسی کنید.",
                        color = ColTextMuted,
                        fontFamily = VazirmatnFontFamily,
                        fontSize = 12.5.sp,
                        textAlign = TextAlign.Center,
                    )
                    Spacer(Modifier.height(16.dp))
                    AccentPillButton(
                        label = "تلاش مجدد",
                        icon = Icons.Rounded.Refresh,
                        primary = true,
                        preset = preset,
                        onClick = onRetry,
                    )
                }
            }
        }
        return
    }

    if (home == null) return

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(24.dp),
    ) {
        if (home.hero.isNotEmpty()) {
            item(key = "hero") {
                HeroBannerPager(
                    heroes = home.hero,
                    preset = preset,
                    onOpenDetail = onOpenDetail,
                    onQuickPlay = onQuickPlay,
                )
            }
        }

        if (updateInfo != null && updateInfo.updateAvailable && !updateDismissed) {
            item(key = "update_banner") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp)
                        .clip(RoundedCornerShape(14.dp))
                        .background(ColSurface)
                        .border(1.dp, preset.accent.copy(alpha = 0.55f), RoundedCornerShape(14.dp))
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text(
                        text = "نسخه جدید ${updateInfo.latestVersion} منتشر شد",
                        color = ColText,
                        fontFamily = VazirmatnFontFamily,
                        fontWeight = FontWeight.SemiBold,
                        fontSize = 12.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Box(
                        modifier = Modifier
                            .height(30.dp)
                            .clip(RoundedCornerShape(15.dp))
                            .background(presetBrush(preset))
                            .clickable {
                                onDownloadUpdate(updateInfo.downloadUrl.ifBlank { updateInfo.releaseUrl })
                            }
                            .padding(horizontal = 12.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = "دانلود",
                            color = preset.onAccent,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 11.5.sp,
                        )
                    }
                    Icon(
                        Icons.Rounded.Close,
                        contentDescription = "بستن",
                        tint = ColTextMuted,
                        modifier = Modifier
                            .size(20.dp)
                            .clickable(onClick = onDismissUpdate),
                    )
                }
            }
        }

        if (watchHistory.isNotEmpty()) {
            item(key = "continue") {
                ContinueWatchingRail(
                    entries = watchHistory,
                    preset = preset,
                    onResume = onResumeHistory,
                    onRemove = onRemoveHistory,
                )
            }
        }

        items(home.sections, key = { it.id + it.title }) { sec ->
            Column {
                Text(
                    text = sec.title,
                    color = ColText,
                    fontFamily = VazirmatnFontFamily,
                    fontWeight = FontWeight.Bold,
                    fontSize = 18.sp,
                    modifier = Modifier.padding(horizontal = 16.dp),
                )
                Spacer(Modifier.height(12.dp))
                LazyRow(
                    contentPadding = PaddingValues(horizontal = 16.dp),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    items(sec.items, key = { it.url }) { card ->
                        MediaPosterCard(card = card, preset = preset, onClick = { onOpenDetail(card.url) })
                    }
                }
            }
        }

        item { Spacer(Modifier.navigationBarsPadding()) }
    }
}

@Composable
private fun HeroBannerPager(
    heroes: List<HeroItem>,
    preset: AccentPreset,
    onOpenDetail: (String) -> Unit,
    onQuickPlay: (String, String) -> Unit,
) {
    val pagerState = rememberPagerState(pageCount = { heroes.size })
    val scope = rememberCoroutineScope()

    LaunchedEffect(heroes.size, pagerState.currentPage) {
        if (heroes.size > 1) {
            delay(7000)
            val next = (pagerState.currentPage + 1) % heroes.size
            pagerState.animateScrollToPage(next)
        }
    }

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(300.dp),
    ) {
        HorizontalPager(
            state = pagerState,
            modifier = Modifier.fillMaxSize(),
        ) { page ->
            val hero = heroes[page]
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clickable { onOpenDetail(hero.url) },
            ) {
                TopAlignedAsyncImage(
                    url = hero.bannerUrl,
                    contentDescription = hero.title,
                    alignYBias = -0.78f,
                    modifier = Modifier.fillMaxSize(),
                )
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(
                            Brush.verticalGradient(
                                0.0f to Color(0x550F0F0F),
                                0.24f to Color.Transparent,
                                0.52f to Color(0x360F0F0F),
                                0.84f to Color(0xCC0F0F0F),
                                1.0f to ColBg,
                            )
                        ),
                )
                Column(
                    modifier = Modifier
                        .align(Alignment.BottomStart)
                        .fillMaxWidth()
                        .padding(horizontal = 18.dp, vertical = 18.dp),
                ) {
                    if (hasMeta(hero.rating) || hasMeta(hero.year)) {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (hasMeta(hero.rating)) {
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(50))
                                        .background(preset.accent.copy(alpha = 0.28f))
                                        .padding(horizontal = 9.dp, vertical = 3.dp),
                                ) {
                                    Text(
                                        text = "IMDb ${hero.rating}",
                                        color = Color.White,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 11.sp,
                                    )
                                }
                            }
                            if (hasMeta(hero.year)) {
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(50))
                                        .background(Color(0x28FFFFFF))
                                        .padding(horizontal = 9.dp, vertical = 3.dp),
                                ) {
                                    Text(
                                        text = hero.year,
                                        color = Color.White,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 11.sp,
                                    )
                                }
                            }
                        }
                        Spacer(Modifier.height(8.dp))
                    }
                    Text(
                        text = hero.title,
                        color = Color.White,
                        fontFamily = VazirmatnFontFamily,
                        fontWeight = FontWeight.Bold,
                        fontSize = 23.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(12.dp))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            AccentPillButton(
                                label = "تماشا کنید",
                                icon = Icons.Rounded.PlayArrow,
                                primary = true,
                                preset = preset,
                                onClick = { onQuickPlay(hero.url, hero.title) },
                            )
                            AccentPillButton(
                                label = "جزئیات بیشتر",
                                icon = null,
                                primary = false,
                                preset = preset,
                                onClick = { onOpenDetail(hero.url) },
                            )
                        }
                        if (heroes.size > 1) {
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(5.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                repeat(heroes.size) { i ->
                                    val active = i == pagerState.currentPage
                                    Box(
                                        modifier = Modifier
                                            .size(width = if (active) 20.dp else 6.dp, height = 6.dp)
                                            .clip(CircleShape)
                                            .background(if (active) preset.accent else Color(0x55FFFFFF))
                                            .clickable { scope.launch { pagerState.animateScrollToPage(i) } },
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        if (heroes.size > 1) {
            // Refined circular glass edge buttons
            Box(
                modifier = Modifier
                    .align(Alignment.CenterStart)
                    .padding(start = 10.dp)
                    .size(34.dp)
                    .clip(CircleShape)
                    .background(Color(0x8A12141C), CircleShape)
                    .border(1.dp, Color(0x36FFFFFF), CircleShape)
                    .clickable {
                        scope.launch {
                            val prev = (pagerState.currentPage - 1 + heroes.size) % heroes.size
                            pagerState.animateScrollToPage(prev)
                        }
                    },
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Rounded.ChevronRight, contentDescription = "قبلی", tint = Color.White, modifier = Modifier.size(18.dp))
            }

            Box(
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .padding(end = 10.dp)
                    .size(34.dp)
                    .clip(CircleShape)
                    .background(Color(0x8A12141C), CircleShape)
                    .border(1.dp, Color(0x36FFFFFF), CircleShape)
                    .clickable {
                        scope.launch {
                            val next = (pagerState.currentPage + 1) % heroes.size
                            pagerState.animateScrollToPage(next)
                        }
                    },
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Rounded.ChevronLeft, contentDescription = "بعدی", tint = Color.White, modifier = Modifier.size(18.dp))
            }
        }
    }
}

@Composable
private fun ContinueWatchingRail(
    entries: List<HistoryEntry>,
    preset: AccentPreset,
    onResume: (HistoryEntry) -> Unit,
    onRemove: (String) -> Unit,
) {
    Column {
        Text(
            text = "ادامه تماشا",
            color = ColText,
            fontFamily = VazirmatnFontFamily,
            fontWeight = FontWeight.Bold,
            fontSize = 18.sp,
            modifier = Modifier.padding(horizontal = 16.dp),
        )
        Spacer(Modifier.height(12.dp))
        LazyRow(
            contentPadding = PaddingValues(horizontal = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            items(entries, key = { it.key + ":" + it.streamUrl }) { entry ->
                val thumb = entry.imageUrl.ifBlank { entry.posterUrl }
                val ctxText = buildString {
                    val s = entry.seasonTitle.trim()
                    val ep = entry.episodeLabel.trim()
                    when {
                        s.isNotEmpty() && ep.isNotEmpty() -> append(if (ep.contains(s)) ep else "$s · $ep")
                        ep.isNotEmpty() -> append(ep)
                        s.isNotEmpty() -> append(s)
                        entry.quality.isNotBlank() -> append(entry.quality.trim())
                    }
                }
                val remText = when {
                    entry.duration > 0 -> {
                        val rem = entry.duration - entry.position
                        when {
                            rem <= 5 -> "پخش کامل"
                            rem < 60 -> "کمتر از ۱ دقیقه مانده"
                            else -> "${((rem + 30) / 60).toInt()} دقیقه مانده"
                        }
                    }
                    entry.position > 1 -> "ادامه تماشا"
                    else -> "شروع تماشا"
                }
                val frac = if (entry.duration > 0 && entry.position > 0) {
                    (entry.position / entry.duration).toFloat().coerceIn(0f, 1f)
                } else if (entry.position > 1) 0.05f else 0f

                Box(
                    modifier = Modifier
                        .width(248.dp)
                        .height(140.dp)
                        .clip(RoundedCornerShape(14.dp))
                        .background(ColSurface)
                        .border(1.dp, ColBorderHi, RoundedCornerShape(14.dp))
                        .clickable { onResume(entry) },
                ) {
                    TopAlignedAsyncImage(
                        url = thumb,
                        contentDescription = entry.title,
                        alignYBias = -0.62f,
                        modifier = Modifier.fillMaxSize(),
                    )
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(
                                Brush.verticalGradient(
                                    0.25f to Color.Transparent,
                                    0.62f to Color(0x990A0A0E),
                                    1.0f to Color(0xEB0A0A0E),
                                )
                            ),
                    )

                    // Center play badge
                    Box(
                        modifier = Modifier
                            .align(Alignment.Center)
                            .padding(bottom = 12.dp)
                            .size(40.dp)
                            .clip(CircleShape)
                            .background(Color(0x990E0E12))
                            .border(1.2.dp, Color(0x66FFFFFF), CircleShape),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(
                            Icons.Rounded.PlayArrow,
                            contentDescription = "ادامه",
                            tint = Color.White,
                            modifier = Modifier.size(22.dp),
                        )
                    }

                    // Top-start context badge (in RTL = top-right)
                    if (ctxText.isNotEmpty()) {
                        Box(
                            modifier = Modifier
                                .align(Alignment.TopStart)
                                .padding(top = 8.dp, start = 8.dp, end = 44.dp)
                                .clip(RoundedCornerShape(12.dp))
                                .background(Color(0xCC0C0C12))
                                .border(1.dp, Color(0x28FFFFFF), RoundedCornerShape(12.dp))
                                .padding(horizontal = 8.dp, vertical = 3.dp),
                        ) {
                            Text(
                                text = ctxText,
                                color = ColText,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 10.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }

                    // Top-end delete (X) button (in RTL = top-left)
                    Box(
                        modifier = Modifier
                            .align(Alignment.TopEnd)
                            .padding(8.dp)
                            .size(28.dp)
                            .clip(CircleShape)
                            .background(Color(0xCC0E0E12))
                            .border(1.dp, Color(0x38FFFFFF), CircleShape)
                            .clickable { onRemove(entry.key) },
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(
                            Icons.Rounded.Close,
                            contentDescription = "حذف",
                            tint = Color.White,
                            modifier = Modifier.size(14.dp),
                        )
                    }

                    // Bottom title + timestamp + progress bar
                    Column(
                        modifier = Modifier
                            .align(Alignment.BottomStart)
                            .fillMaxWidth()
                            .padding(horizontal = 10.dp, vertical = 9.dp),
                    ) {
                        Text(
                            text = entry.title,
                            color = ColText,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Bold,
                            fontSize = 13.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Spacer(Modifier.height(2.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(
                                text = remText,
                                color = ColTextMuted,
                                fontFamily = VazirmatnFontFamily,
                                fontSize = 10.5.sp,
                                maxLines = 1,
                            )
                            Text(
                                text = if (entry.duration > 0) "${formatDuration(entry.position)} / ${formatDuration(entry.duration)}"
                                else formatDuration(entry.position),
                                color = ColTextMuted,
                                fontSize = 10.5.sp,
                                maxLines = 1,
                            )
                        }
                        Spacer(Modifier.height(5.dp))
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(4.dp)
                                .clip(RoundedCornerShape(2.dp))
                                .background(Color(0x3DFFFFFF)),
                        ) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth(frac)
                                    .height(4.dp)
                                    .clip(RoundedCornerShape(2.dp))
                                    .background(if (preset.useGradient) preset.hover else preset.accent),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun MediaPosterCard(
    card: MediaCard,
    preset: AccentPreset,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .width(136.dp)
            .clickable(onClick = onClick),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(0.675f)
                .clip(RoundedCornerShape(12.dp))
                .background(ColSurface)
                .border(1.dp, ColBorder, RoundedCornerShape(12.dp)),
        ) {
            TopAlignedAsyncImage(
                url = card.posterUrl,
                contentDescription = card.title,
                alignYBias = -0.35f,
                modifier = Modifier.fillMaxSize(),
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(56.dp)
                    .align(Alignment.BottomCenter)
                    .background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xD90C0C0F)))),
            )
            Row(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(6.dp),
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                if (card.isDubbed) SmallOverlayBadge("دوبله", ColText)
                if (card.isHardsub) SmallOverlayBadge("زیرنویس", ColTextMuted)
            }
            if (hasMeta(card.rating)) {
                Box(modifier = Modifier.align(Alignment.BottomEnd).padding(6.dp)) {
                    SmallOverlayBadge("★ ${card.rating}", ColGold)
                }
            }
        }
        Spacer(Modifier.height(7.dp))
        Text(
            text = card.title,
            color = ColText,
            fontFamily = VazirmatnFontFamily,
            fontWeight = FontWeight.SemiBold,
            fontSize = 13.sp,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        val sub = card.subtitle.ifBlank { card.genres.take(2).joinToString(" · ") }
        if (sub.isNotBlank()) {
            Text(
                text = sub,
                color = ColTextMuted,
                fontFamily = VazirmatnFontFamily,
                fontSize = 11.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun SmallOverlayBadge(text: String, textCol: Color) {
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(50))
            .background(Color(0xD00F0F12))
            .border(1.dp, textCol.copy(alpha = 0.28f), RoundedCornerShape(50))
            .padding(horizontal = 7.dp, vertical = 2.dp),
    ) {
        Text(
            text = text,
            color = textCol,
            fontFamily = VazirmatnFontFamily,
            fontWeight = FontWeight.SemiBold,
            fontSize = 9.5.sp,
            maxLines = 1,
        )
    }
}

@Composable
fun SearchScreen(
    query: String,
    results: List<SearchItem>,
    loading: Boolean,
    error: String?,
    theme: ThemeState,
    onOpenDetail: (String) -> Unit,
) {
    if (loading && results.isEmpty()) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            WatchItSpinner(color = theme.preset.accent, strokeWidth = 3.dp)
        }
        return
    }
    if (error != null && results.isEmpty()) {
        Box(modifier = Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
            Text(error, color = ColCrimson, fontFamily = VazirmatnFontFamily, textAlign = TextAlign.Center)
        }
        return
    }
    if (results.isEmpty()) {
        Box(modifier = Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
            Text(
                "نتیجه‌ای برای «$query» یافت نشد.",
                color = ColTextMuted,
                fontFamily = VazirmatnFontFamily,
                fontSize = 14.sp,
            )
        }
        return
    }

    LazyVerticalGrid(
        columns = GridCells.Adaptive(minSize = 128.dp),
        contentPadding = PaddingValues(16.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
        modifier = Modifier.fillMaxSize(),
    ) {
        items(results, key = { it.url }) { it ->
            val card = MediaCard(
                title = it.title.ifBlank { it.titleFa },
                subtitle = it.metaData,
                url = it.url,
                posterUrl = it.posterUrl,
                rating = it.rating,
                year = it.year,
                type = it.type,
                isDubbed = it.isDubbed,
                isHardsub = it.isHardsub,
                genres = emptyList(),
            )
            MediaPosterCard(card = card, preset = theme.preset, onClick = { onOpenDetail(it.url) })
        }
    }
}
