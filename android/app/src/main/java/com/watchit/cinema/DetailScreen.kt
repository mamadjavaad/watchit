package com.watchit.cinema

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronLeft
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun DetailScreen(
    pageUrl: String,
    detail: MediaDetail?,
    loading: Boolean,
    error: String?,
    theme: ThemeState,
    onBack: () -> Unit,
    onRetry: () -> Unit,
    onOpenDetail: (String) -> Unit,
    onPlay: (items: List<DownloadItem>, idx: Int, title: String, seasonTitle: String) -> Unit,
    onCopy: (text: String, toast: String) -> Unit,
) {
    val preset = theme.preset
    val scope = rememberCoroutineScope()

    val expandedSeasons = remember(pageUrl) { mutableStateMapOf(0 to true) }
    val selectedTiers = remember(pageUrl) { mutableStateMapOf<String, Int>() }
    val folderExpanded = remember(pageUrl) { mutableStateMapOf<String, Boolean>() }
    val folderTiers = remember(pageUrl) { mutableStateMapOf<String, FolderTiersResult>() }
    val folderLoading = remember(pageUrl) { mutableStateMapOf<String, Boolean>() }
    val folderError = remember(pageUrl) { mutableStateMapOf<String, String?>() }

    LaunchedEffect(detail?.url) {
        if (detail != null && detail.seasons.isNotEmpty() && !expandedSeasons.containsKey(0)) {
            expandedSeasons[0] = true
        }
    }

    Box(modifier = Modifier.fillMaxSize()) {
        when {
            loading && detail == null -> {
                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        WatchItSpinner(color = preset.accent, strokeWidth = 3.dp)
                        Spacer(Modifier.height(12.dp))
                        Text("در حال دریافت اطلاعات...", color = ColTextMuted, fontFamily = VazirmatnFontFamily, fontSize = 14.sp)
                    }
                }
            }

            error != null && detail == null -> {
                Box(modifier = Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
                    Surface(
                        shape = RoundedCornerShape(16.dp),
                        color = ColSurface,
                        border = BorderStroke(1.dp, ColCrimson.copy(alpha = 0.5f)),
                    ) {
                        Column(modifier = Modifier.padding(22.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                            Text("خطا در بارگذاری صفحه", color = ColText, fontFamily = VazirmatnFontFamily, fontWeight = FontWeight.Bold, fontSize = 16.sp)
                            Spacer(Modifier.height(8.dp))
                            Text(error, color = ColTextMuted, fontFamily = VazirmatnFontFamily, fontSize = 12.5.sp, textAlign = TextAlign.Center)
                            Spacer(Modifier.height(16.dp))
                            AccentPillButton("تلاش مجدد", Icons.Rounded.Refresh, true, preset, onClick = onRetry)
                        }
                    }
                }
            }

            detail != null -> {
                val d = detail

                fun findPrimaryPlay(): Triple<List<DownloadItem>, Int, String>? {
                    for (g in d.movieGroups) {
                        if (g.items.isNotEmpty()) return Triple(g.items, 0, "")
                    }
                    for (s in d.seasons) {
                        for (g in s.groups) {
                            val firstTier = g.tiers.firstOrNull()
                            if (firstTier != null && firstTier.items.isNotEmpty()) {
                                return Triple(firstTier.items, 0, s.title)
                            }
                        }
                        val firstDirect = s.directTiers.firstOrNull()
                        if (firstDirect != null && firstDirect.items.isNotEmpty()) {
                            return Triple(firstDirect.items, 0, s.title)
                        }
                    }
                    return null
                }

                fun toggleFolder(folder: DownloadItem) {
                    val loaded = folderTiers[folder.url]
                    if (loaded != null && loaded.tiers.isNotEmpty()) {
                        folderExpanded[folder.url] = !(folderExpanded[folder.url] ?: true)
                        return
                    }
                    if (folderLoading[folder.url] == true) return
                    folderExpanded[folder.url] = true
                    folderLoading[folder.url] = true
                    folderError[folder.url] = null
                    scope.launch {
                        try {
                            val res = WatchItCore.fetchFolderTiers(folder.url, folder.label, folder.audioKind)
                            folderLoading[folder.url] = false
                            if (res.tiers.isEmpty()) {
                                folderError[folder.url] = "فایل قابل پخشی در این پوشه یافت نشد."
                            } else {
                                folderTiers[folder.url] = res
                                folderExpanded[folder.url] = true
                            }
                        } catch (e: Exception) {
                            folderLoading[folder.url] = false
                            folderError[folder.url] = e.message ?: "خطا در دریافت پوشه"
                        }
                    }
                }

                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(bottom = 32.dp),
                ) {
                    // 1. Unified Cinema Detail Hero
                    item(key = "hero") {
                        val bannerImg = d.bannerUrl.ifBlank { d.posterUrl }
                        val metaChips = buildList {
                            add(if (d.isSeries) "سریال" else "فیلم")
                            if (hasMeta(d.year)) add(d.year)
                            if (hasMeta(d.rating)) add("IMDb ${d.rating}/10")
                            if (hasMeta(d.runtime)) add(d.runtime)
                            if (hasMeta(d.ageRating)) add(d.ageRating)
                            if (hasMeta(d.satisfaction)) add("رضایت ${d.satisfaction}")
                        }.joinToString("   ·   ")

                        Box(modifier = Modifier.fillMaxWidth()) {
                            TopAlignedAsyncImage(
                                url = bannerImg,
                                contentDescription = d.title,
                                alignYBias = -0.84f,
                                alpha = 0.88f,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(310.dp),
                            )
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(310.dp)
                                    .background(
                                        Brush.verticalGradient(
                                            0.0f to Color(0x660F0F0F),
                                            0.35f to Color(0x730F0F14),
                                            0.78f to Color(0xDB0F0F0F),
                                            1.0f to ColBg,
                                        )
                                    ),
                            )

                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .statusBarsPadding()
                                    .padding(horizontal = 16.dp)
                                    .padding(top = 62.dp, bottom = 12.dp),
                            ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(14.dp),
                        verticalAlignment = Alignment.Top,
                    ) {
                        TopAlignedAsyncImage(
                            url = d.posterUrl,
                            contentDescription = d.title,
                            alignYBias = -0.4f,
                            modifier = Modifier
                                .width(110.dp)
                                .aspectRatio(0.675f)
                                .clip(RoundedCornerShape(14.dp))
                                .border(1.dp, ColBorderHi, RoundedCornerShape(14.dp)),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Box(
                                    modifier = Modifier
                                        .size(7.dp)
                                        .clip(CircleShape)
                                        .background(preset.accent),
                                )
                                Spacer(Modifier.width(7.dp))
                                Text(
                                    text = metaChips,
                                    color = ColTextMuted,
                                    fontFamily = VazirmatnFontFamily,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 11.5.sp,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            Spacer(Modifier.height(8.dp))
                            Text(
                                text = d.title,
                                color = ColText,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.Bold,
                                fontSize = 22.sp,
                                lineHeight = 28.sp,
                            )
                            if (d.genres.isNotEmpty()) {
                                Spacer(Modifier.height(10.dp))
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    verticalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    d.genres.take(6).forEach { g ->
                                        Box(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(50))
                                                .background(Color(0xAD0C0C12))
                                                .border(1.dp, Color(0x2EFFFFFF), RoundedCornerShape(50))
                                                .padding(horizontal = 10.dp, vertical = 4.dp),
                                        ) {
                                            Text(
                                                text = g,
                                                color = ColText,
                                                fontFamily = VazirmatnFontFamily,
                                                fontWeight = FontWeight.SemiBold,
                                                fontSize = 11.sp,
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }

                    if (d.plot.isNotBlank()) {
                        Spacer(Modifier.height(14.dp))
                        Text(
                            text = d.plot,
                            color = Color(0xF5F4F6FA),
                            fontFamily = VazirmatnFontFamily,
                            fontSize = 13.5.sp,
                            lineHeight = 22.sp,
                        )
                    }

                    val primaryPlay = findPrimaryPlay()
                    if (primaryPlay != null) {
                        Spacer(Modifier.height(14.dp))
                        AccentPillButton(
                            label = "تماشا کنید",
                            icon = Icons.Rounded.PlayArrow,
                            primary = true,
                            preset = preset,
                            onClick = { onPlay(primaryPlay.first, primaryPlay.second, d.title, primaryPlay.third) },
                        )
                    }
                }
            }
        }

        // 2. Cast Rail
        if (d.cast.isNotEmpty()) {
            item(key = "cast") {
                Spacer(Modifier.height(14.dp))
                Text(
                    text = "بازیگران",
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
                    items(d.cast, key = { it.name + it.url }) { p ->
                        Surface(
                            shape = RoundedCornerShape(14.dp),
                            color = ColSurface,
                            border = BorderStroke(1.dp, ColBorder),
                            modifier = Modifier.width(116.dp),
                        ) {
                            Column(
                                modifier = Modifier.padding(12.dp),
                                horizontalAlignment = Alignment.CenterHorizontally,
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(66.dp)
                                        .clip(CircleShape)
                                        .background(Color(0xFF22242C))
                                        .border(1.2.dp, ColBorderHi, CircleShape),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = p.name.firstOrNull()?.uppercaseChar()?.toString() ?: "?",
                                        color = ColTextMuted,
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 22.sp,
                                    )
                                    if (p.photoUrl.isNotBlank()) {
                                        TopAlignedAsyncImage(
                                            url = p.photoUrl,
                                            contentDescription = p.name,
                                            alignYBias = -0.35f,
                                            modifier = Modifier.fillMaxSize().clip(CircleShape),
                                        )
                                    }
                                }
                                Spacer(Modifier.height(8.dp))
                                Text(
                                    text = p.name,
                                    color = ColText,
                                    fontFamily = VazirmatnFontFamily,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 12.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    textAlign = TextAlign.Center,
                                )
                                if (p.role.isNotBlank()) {
                                    Text(
                                        text = p.role,
                                        color = ColTextMuted,
                                        fontFamily = VazirmatnFontFamily,
                                        fontSize = 10.5.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        textAlign = TextAlign.Center,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        // 3. Downloads & Online Streaming Section
        item(key = "dl_header") {
            Spacer(Modifier.height(22.dp))
            Text(
                text = "باکس دانلود و پخش آنلاین",
                color = ColText,
                fontFamily = VazirmatnFontFamily,
                fontWeight = FontWeight.Bold,
                fontSize = 18.sp,
                modifier = Modifier.padding(horizontal = 16.dp),
            )
            Spacer(Modifier.height(12.dp))
        }

        if ((!d.isSeries || d.movieGroups.isNotEmpty()) && d.movieGroups.isNotEmpty()) {
            item(key = "movie_downloads") {
                var selectedGroupIdx by remember(d.url) { mutableIntStateOf(0) }
                val safeIdx = selectedGroupIdx.coerceIn(0, d.movieGroups.lastIndex)
                val activeGrp = d.movieGroups[safeIdx]
                Column(modifier = Modifier.padding(horizontal = 16.dp)) {
                    if (d.movieGroups.size > 1) {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            d.movieGroups.forEachIndexed { gIdx, grp ->
                                val active = gIdx == safeIdx
                                val lbl = grp.title.ifBlank { "نسخه ${gIdx + 1}" }
                                Box(
                                    modifier = Modifier
                                        .height(34.dp)
                                        .clip(RoundedCornerShape(17.dp))
                                        .background(if (active) presetBrush(preset) else SolidColor(Color(0xE0222226)))
                                        .border(1.dp, if (active) Color.Transparent else ColBorderHi, RoundedCornerShape(17.dp))
                                        .clickable { selectedGroupIdx = gIdx }
                                        .padding(horizontal = 14.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = lbl,
                                        color = if (active) preset.onAccent else ColText,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 12.sp,
                                        maxLines = 1,
                                    )
                                }
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                    } else if (activeGrp.title.isNotBlank()) {
                        Text(
                            text = activeGrp.title,
                            color = ColTextMuted,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 13.5.sp,
                        )
                        Spacer(Modifier.height(10.dp))
                    }
                    activeGrp.items.forEachIndexed { idx, it ->
                        MovieDownloadCard(
                            item = it,
                            preset = preset,
                            onPlay = { onPlay(activeGrp.items, idx, d.title, "") },
                            onCopy = { onCopy(it.url, "لینک پخش کپی شد!") },
                        )
                        Spacer(Modifier.height(8.dp))
                    }
                    Spacer(Modifier.height(6.dp))
                }
            }
        }

        d.seasons.forEachIndexed { sIdx, sb ->
            item(key = "season:$sIdx:${d.url}") {
                val isExp = expandedSeasons[sIdx] ?: false
                Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 5.dp)) {
                    // Season Accordion Header
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(ColSurface)
                            .border(1.dp, if (isExp) preset.accent.copy(alpha = 0.65f) else ColBorder, RoundedCornerShape(12.dp))
                            .clickable { expandedSeasons[sIdx] = !isExp }
                            .padding(horizontal = 14.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = if (isExp) Icons.Rounded.KeyboardArrowDown else Icons.Rounded.ChevronLeft,
                            contentDescription = null,
                            tint = preset.accent,
                            modifier = Modifier.size(20.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = sb.title,
                            color = ColText,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Bold,
                            fontSize = 14.5.sp,
                            modifier = Modifier.weight(1f),
                        )
                        if (sb.badge.isNotBlank()) {
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(50))
                                    .background(preset.accent.copy(alpha = 0.18f))
                                    .border(1.dp, preset.accent.copy(alpha = 0.45f), RoundedCornerShape(50))
                                    .padding(horizontal = 9.dp, vertical = 3.dp),
                            ) {
                                Text(
                                    text = sb.badge,
                                    color = preset.hover,
                                    fontFamily = VazirmatnFontFamily,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 11.sp,
                                )
                            }
                        }
                    }

                    if (isExp) {
                        Spacer(Modifier.height(10.dp))
                        sb.groups.forEachIndexed { gIdx, grp ->
                            if (grp.tiers.isNotEmpty()) {
                                if (grp.title.isNotBlank()) {
                                    Text(
                                        text = grp.title,
                                        color = ColTextMuted,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 13.5.sp,
                                        modifier = Modifier.padding(bottom = 8.dp),
                                    )
                                }
                                SeriesTierSection(
                                    seriesTitle = d.title,
                                    seasonTitle = sb.title,
                                    tierKey = "s:$sIdx:g:$gIdx",
                                    tiers = grp.tiers,
                                    selectedTiers = selectedTiers,
                                    preset = preset,
                                    onPlay = onPlay,
                                    onCopy = onCopy,
                                )
                                Spacer(Modifier.height(10.dp))
                            }
                        }

                        if (sb.directTiers.isNotEmpty()) {
                            SeriesTierSection(
                                seriesTitle = d.title,
                                seasonTitle = sb.title,
                                tierKey = "s:$sIdx:direct",
                                tiers = sb.directTiers,
                                selectedTiers = selectedTiers,
                                preset = preset,
                                onPlay = onPlay,
                                onCopy = onCopy,
                            )
                            Spacer(Modifier.height(10.dp))
                        }

                        sb.folderLinks.forEachIndexed { fIdx, folder ->
                            val isFExp = folderExpanded[folder.url] ?: false
                            val fLoad = folderLoading[folder.url] == true
                            val fRes = folderTiers[folder.url]
                            val fErr = folderError[folder.url]
                            val cleanSeason = if (sb.title.contains("تا")) {
                                folder.label.trim().removePrefix("دانلود").trim().ifBlank { sb.title }
                            } else sb.title

                            val statusText = when {
                                fLoad -> "در حال دریافت..."
                                fRes != null && fRes.tiers.size > 1 -> "\u200F${fRes.totalEpisodes} قسمت · \u200F${fRes.tiers.size} کیفیت"
                                fRes != null && fRes.totalEpisodes > 0 -> "\u200F${fRes.totalEpisodes} قسمت"
                                else -> "مشاهده قسمت‌ها"
                            }

                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(ColSurface)
                                    .border(1.dp, ColBorderHi, RoundedCornerShape(12.dp))
                                    .clickable { toggleFolder(folder) }
                                    .padding(horizontal = 14.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(
                                    imageVector = if (isFExp && fRes != null) Icons.Rounded.KeyboardArrowDown else Icons.Rounded.ChevronLeft,
                                    contentDescription = null,
                                    tint = preset.accent,
                                    modifier = Modifier.size(18.dp),
                                )
                                Spacer(Modifier.width(8.dp))
                                Text(
                                    text = folder.label,
                                    color = ColText,
                                    fontFamily = VazirmatnFontFamily,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 13.5.sp,
                                    modifier = Modifier.weight(1f),
                                )
                                if (fLoad) {
                                    WatchItSpinner(
                                        color = preset.accent,
                                        strokeWidth = 2.dp,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Spacer(Modifier.width(8.dp))
                                }
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(50))
                                        .background(Color(0x0FFFFFFF))
                                        .border(1.dp, ColBorder, RoundedCornerShape(50))
                                        .padding(horizontal = 9.dp, vertical = 3.dp),
                                ) {
                                    Text(
                                        text = statusText,
                                        color = if (fLoad) preset.hover else ColTextMuted,
                                        fontFamily = VazirmatnFontFamily,
                                        fontSize = 11.sp,
                                    )
                                }
                            }
                            Spacer(Modifier.height(8.dp))

                            if (!fErr.isNullOrBlank()) {
                                Text(
                                    text = fErr,
                                    color = ColCrimson,
                                    fontFamily = VazirmatnFontFamily,
                                    fontSize = 12.sp,
                                    modifier = Modifier.padding(bottom = 8.dp),
                                )
                            }

                            if (isFExp && fRes != null && fRes.tiers.isNotEmpty()) {
                                SeriesTierSection(
                                    seriesTitle = d.title,
                                    seasonTitle = cleanSeason,
                                    tierKey = "f:$sIdx:$fIdx",
                                    tiers = fRes.tiers,
                                    selectedTiers = selectedTiers,
                                    preset = preset,
                                    onPlay = onPlay,
                                    onCopy = onCopy,
                                )
                                Spacer(Modifier.height(10.dp))
                            }
                        }
                    }
                }
            }
        }

        if (d.movieGroups.isEmpty() && d.seasons.isEmpty()) {
            item(key = "dl_empty") {
                Surface(
                    shape = RoundedCornerShape(14.dp),
                    color = ColSurface,
                    border = BorderStroke(1.dp, ColBorder),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp),
                ) {
                    Text(
                        text = "لینک قابل پخشی در باکس دانلود یافت نشد.",
                        color = ColTextMuted,
                        fontFamily = VazirmatnFontFamily,
                        fontSize = 13.5.sp,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.padding(20.dp),
                    )
                }
            }
        }

        // 4. Related / Suggested Rail
        if (d.related.isNotEmpty()) {
            item(key = "related") {
                Spacer(Modifier.height(22.dp))
                Text(
                    text = d.relatedTitle.ifBlank { "پیشنهادی" },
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
                    items(d.related, key = { it.url }) { card ->
                        MediaPosterCard(card = card, preset = preset, onClick = { onOpenDetail(card.url) })
                    }
                }
            }
        }

        item { Spacer(Modifier.navigationBarsPadding()) }
                }
            }
        }

        // Floating Back Pill at top-left (visual end in RTL)
        Row(
            modifier = Modifier
                .align(Alignment.TopEnd)
                .statusBarsPadding()
                .padding(horizontal = 16.dp, vertical = 10.dp)
                .height(38.dp)
                .clip(RoundedCornerShape(19.dp))
                .background(Color(0xBA14151C))
                .border(1.dp, ColBorderHi, RoundedCornerShape(19.dp))
                .clickable(onClick = onBack)
                .padding(horizontal = 13.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "بازگشت",
                color = ColText,
                fontFamily = VazirmatnFontFamily,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
            )
            Spacer(Modifier.width(4.dp))
            Icon(
                Icons.Rounded.ChevronLeft,
                contentDescription = "بازگشت",
                tint = ColText,
                modifier = Modifier.size(18.dp),
            )
        }
    }
}

@Composable
private fun MovieDownloadCard(
    item: DownloadItem,
    preset: AccentPreset,
    onPlay: () -> Unit,
    onCopy: () -> Unit,
) {
    val shape = RoundedCornerShape(12.dp)
    val meta = listOfNotNull(
        item.size.takeIf { hasMeta(it) },
        item.encoder.takeIf { hasMeta(it) },
    ).joinToString(" · ")
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(ColSurface)
            .border(1.dp, ColBorder, shape)
            .clickable(onClick = onPlay)
            .padding(horizontal = 14.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = item.quality.ifBlank { item.label },
                color = ColText,
                fontWeight = FontWeight.Bold,
                fontSize = 13.5.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (meta.isNotBlank()) {
                Spacer(Modifier.height(2.dp))
                Text(
                    text = meta,
                    color = ColTextMuted,
                    fontFamily = VazirmatnFontFamily,
                    fontSize = 11.5.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        Box(
            modifier = Modifier
                .size(34.dp)
                .clip(CircleShape)
                .background(Color(0x16FFFFFF))
                .border(1.dp, ColBorder, CircleShape)
                .clickable(onClick = onCopy),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                Icons.Rounded.ContentCopy,
                contentDescription = "کپی لینک",
                tint = ColTextMuted,
                modifier = Modifier.size(16.dp),
            )
        }
        Box(
            modifier = Modifier
                .height(34.dp)
                .clip(RoundedCornerShape(17.dp))
                .background(presetBrush(preset))
                .clickable(onClick = onPlay)
                .padding(horizontal = 14.dp),
            contentAlignment = Alignment.Center,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    Icons.Rounded.PlayArrow,
                    contentDescription = null,
                    tint = preset.onAccent,
                    modifier = Modifier.size(16.dp),
                )
                Spacer(Modifier.width(4.dp))
                Text(
                    text = "تماشا",
                    color = preset.onAccent,
                    fontFamily = VazirmatnFontFamily,
                    fontWeight = FontWeight.Bold,
                    fontSize = 12.sp,
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SeriesTierSection(
    seriesTitle: String,
    seasonTitle: String,
    tierKey: String,
    tiers: List<QualityTier>,
    selectedTiers: MutableMap<String, Int>,
    preset: AccentPreset,
    onPlay: (items: List<DownloadItem>, idx: Int, title: String, seasonTitle: String) -> Unit,
    onCopy: (text: String, toast: String) -> Unit,
) {
    if (tiers.isEmpty()) return
    val sel = (selectedTiers[tierKey] ?: 0).coerceIn(0, tiers.lastIndex)

    if (tiers.size > 1) {
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            tiers.forEachIndexed { idx, tier ->
                val active = idx == sel
                val shape = RoundedCornerShape(50)
                Box(
                    modifier = Modifier
                        .height(34.dp)
                        .clip(shape)
                        .background(if (active) presetBrush(preset) else SolidColor(Color(0xE0222226)), shape)
                        .border(
                            1.dp,
                            if (active && preset.useGradient) Color(0x667894E0) else if (active) Color.Transparent else ColBorderHi,
                            shape,
                        )
                        .clickable { selectedTiers[tierKey] = idx }
                        .padding(horizontal = 14.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = tier.label,
                        color = if (active) preset.onAccent else ColText,
                        fontFamily = VazirmatnFontFamily,
                        fontWeight = FontWeight.SemiBold,
                        fontSize = 12.sp,
                        maxLines = 1,
                    )
                }
            }
        }
        Spacer(Modifier.height(10.dp))
    }

    val active = tiers[sel]
    val qualRaw = active.quality.ifBlank { active.shortLabel }
    val qualText = if (active.encoder.isNotBlank() && !qualRaw.lowercase().contains(active.encoder.lowercase())) {
        "$qualRaw ${active.encoder}".trim()
    } else qualRaw
    val infoStr = if (qualText.isNotBlank()) {
        "\u200Fکیفیت : \u200E$qualText\u200F   ·   تعداد قسمت : ${active.items.size}"
    } else {
        "\u200Fتعداد قسمت : ${active.items.size}"
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = infoStr,
            color = ColTextDim,
            fontFamily = VazirmatnFontFamily,
            fontSize = 11.5.sp,
            modifier = Modifier.weight(1f),
        )
        Spacer(Modifier.width(8.dp))
        Row(
            modifier = Modifier
                .clip(RoundedCornerShape(50))
                .background(Color(0xE0222226))
                .border(1.dp, ColBorderHi, RoundedCornerShape(50))
                .clickable {
                    val urls = active.items.mapNotNull { it.url.takeIf { u -> u.isNotBlank() } }
                    if (urls.isNotEmpty()) {
                        onCopy(urls.joinToString("\n"), "لینک ${urls.size} قسمت کپی شد!")
                    }
                }
                .padding(horizontal = 10.dp, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Rounded.ContentCopy, contentDescription = null, tint = ColText, modifier = Modifier.size(13.dp))
            Spacer(Modifier.width(5.dp))
            Text(
                text = "کپی لینک‌های فصل",
                color = ColText,
                fontFamily = VazirmatnFontFamily,
                fontWeight = FontWeight.Medium,
                fontSize = 11.sp,
            )
        }
    }

    Spacer(Modifier.height(10.dp))

    // 2-column RTL Episode Grid (each card has Watch + Copy icon)
    val rows = active.items.chunked(2)
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        rows.forEachIndexed { rowIdx, pair ->
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                pair.forEachIndexed { colIdx, ep ->
                    val epIdx = rowIdx * 2 + colIdx
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .height(42.dp)
                            .clip(RoundedCornerShape(12.dp))
                            .background(Color(0xE0202026))
                            .border(1.dp, ColBorderHi, RoundedCornerShape(12.dp)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxSize()
                                .clickable { onPlay(active.items, epIdx, seriesTitle, seasonTitle) }
                                .padding(horizontal = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                Icons.Rounded.PlayArrow,
                                contentDescription = null,
                                tint = if (preset.useGradient) preset.hover else preset.accent,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(Modifier.width(5.dp))
                            Text(
                                text = ep.label,
                                color = ColText,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 12.5.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Box(
                            modifier = Modifier
                                .width(1.dp)
                                .height(22.dp)
                                .background(ColBorder),
                        )
                        Box(
                            modifier = Modifier
                                .width(36.dp)
                                .fillMaxSize()
                                .clickable { onCopy(ep.url, "لینک ${ep.label} کپی شد!") },
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                Icons.Rounded.ContentCopy,
                                contentDescription = "کپی لینک",
                                tint = ColTextMuted,
                                modifier = Modifier.size(14.dp),
                            )
                        }
                    }
                }
                if (pair.size == 1) {
                    Spacer(Modifier.weight(1f))
                }
            }
        }
    }
}
