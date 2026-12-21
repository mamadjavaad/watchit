package com.watchit.cinema

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.ChevronLeft
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin

private fun formatBytesLabel(bytes: Long): String {
    val mb = bytes / (1024.0 * 1024.0)
    return when {
        mb >= 1024.0 -> String.format("%.2f GB", mb / 1024.0)
        bytes > 0L && mb < 0.1 -> "0.1 MB"
        else -> String.format("%.0f MB", mb)
    }
}

private fun formatLimitMbLabel(limitMb: Int): String {
    return if (limitMb >= 1024 && limitMb % 1024 == 0) "${limitMb / 1024} GB" else "$limitMb MB"
}

private fun normalizeDigitsToAscii(s: String): String = buildString {
    for (ch in s) {
        when (ch) {
            in '0'..'9' -> append(ch)
            in '\u06F0'..'\u06F9' -> append(('0'.code + (ch.code - '\u06F0'.code)).toChar())
            in '\u0660'..'\u0669' -> append(('0'.code + (ch.code - '\u0660'.code)).toChar())
        }
    }
}

private val SettingsSubSwatches = listOf(
    "white" to Color(0xFFFFFFFF),
    "yellow" to Color(0xFFFFD84D),
    "cyan" to Color(0xFF67E8F9),
    "green" to Color(0xFF86EFAC),
    "orange" to Color(0xFFFDBA74),
)

@Composable
fun SettingsScreen(
    current: AppSettings,
    cacheStats: CacheStats,
    theme: ThemeState,
    appVersion: String,
    updateInfo: UpdateInfo?,
    updateChecking: Boolean,
    updateError: String?,
    onCheckUpdate: () -> Unit,
    onOpenUrl: (String) -> Unit,
    onUpdateTheme: (AppSettings) -> Unit,
    onUpdateSubtitle: (Float, String) -> Unit,
    onUpdateCacheLimit: (Int) -> Unit,
    onClearCache: () -> Unit,
    onReset: () -> Unit,
    onBack: () -> Unit,
) {
    val preset = theme.preset
    val focusManager = LocalFocusManager.current
    val limitMb = current.cacheLimitMb.coerceIn(100, 10240)
    var limitInputText by remember(limitMb) { mutableStateOf(limitMb.toString()) }
    var limitInputFocused by remember { mutableStateOf(false) }

    fun commitLimitInput() {
        val parsed = normalizeDigitsToAscii(limitInputText).toIntOrNull()
        val clamped = (parsed ?: limitMb).coerceIn(100, 10240)
        limitInputText = clamped.toString()
        if (clamped != limitMb) {
            onUpdateCacheLimit(clamped)
        }
    }

    val limitBytes = limitMb.toLong() * 1024L * 1024L
    val usedRatio = if (limitBytes > 0L) (cacheStats.usedBytes.toFloat() / limitBytes.toFloat()).coerceIn(0f, 1f) else 0f

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(ColBg),
    ) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 66.dp, bottom = 32.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            item {
                Column(modifier = Modifier.statusBarsPadding().padding(top = 8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "تنظیمات",
                            color = ColText,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Bold,
                            fontSize = 24.sp,
                        )
                        Row(
                            modifier = Modifier
                                .height(32.dp)
                                .clip(RoundedCornerShape(16.dp))
                                .background(Color(0x0DFFFFFF))
                                .border(1.dp, ColBorder, RoundedCornerShape(16.dp))
                                .clickable(onClick = onReset)
                                .padding(horizontal = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                Icons.Rounded.Refresh,
                                contentDescription = null,
                                tint = ColTextMuted,
                                modifier = Modifier.size(14.dp),
                            )
                            Spacer(Modifier.width(5.dp))
                            Text(
                                text = "بازگشت به پیش‌فرض",
                                color = ColTextMuted,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.Medium,
                                fontSize = 11.5.sp,
                                maxLines = 1,
                            )
                        }
                    }
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = "مدیریت حافظه کش پخش آنلاین، ظاهر برنامه و زیرنویس",
                        color = ColTextMuted,
                        fontFamily = VazirmatnFontFamily,
                        fontSize = 12.5.sp,
                    )
                }
            }

            // 1. Streaming Cache Card
            item {
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = ColSurface,
                    border = BorderStroke(1.dp, ColBorderHi),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(modifier = Modifier.padding(18.dp)) {
                        Text(
                            text = "حافظه کش پخش آنلاین",
                            color = ColText,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Bold,
                            fontSize = 16.sp,
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = "پخش آنلاین با کش دیسک هوشمند و دانلود چندکاناله برای کاهش بافرینگ",
                            color = ColTextMuted,
                            fontFamily = VazirmatnFontFamily,
                            fontSize = 12.sp,
                        )
                        Spacer(Modifier.height(14.dp))

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "${formatBytesLabel(cacheStats.usedBytes)} از ${formatLimitMbLabel(limitMb)}",
                                color = ColText,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 12.5.sp,
                            )
                            Text(
                                text = "${cacheStats.entryCount} ویدیو در کش",
                                color = ColTextMuted,
                                fontFamily = VazirmatnFontFamily,
                                fontSize = 12.sp,
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(8.dp)
                                .clip(RoundedCornerShape(4.dp))
                                .background(Color(0x1FFFFFFF)),
                        ) {
                            if (usedRatio > 0.005f) {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth(usedRatio)
                                        .height(8.dp)
                                        .clip(RoundedCornerShape(4.dp))
                                        .background(presetBrush(preset)),
                                )
                            }
                        }

                        Spacer(Modifier.height(14.dp))
                        // Single unified editable cache limit control: [ -100 | <input> MB | +100 ]
                        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(44.dp)
                                    .clip(RoundedCornerShape(14.dp))
                                    .background(Color(0x0EFFFFFF))
                                    .border(
                                        width = if (limitInputFocused) 1.5.dp else 1.dp,
                                        color = if (limitInputFocused) preset.hover else ColBorderHi,
                                        shape = RoundedCornerShape(14.dp),
                                    ),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Box(
                                    modifier = Modifier
                                        .width(70.dp)
                                        .height(44.dp)
                                        .clickable {
                                            focusManager.clearFocus()
                                            val next = (limitMb - 100).coerceAtLeast(100)
                                            limitInputText = next.toString()
                                            onUpdateCacheLimit(next)
                                        },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text("−100", color = ColTextMuted, fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                                }
                                Box(
                                    modifier = Modifier
                                        .width(1.dp)
                                        .height(24.dp)
                                        .background(ColBorder),
                                )
                                Row(
                                    modifier = Modifier
                                        .weight(1f)
                                        .height(44.dp)
                                        .padding(horizontal = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.Center,
                                ) {
                                    BasicTextField(
                                        value = limitInputText,
                                        onValueChange = { raw ->
                                            val digits = normalizeDigitsToAscii(raw).take(5)
                                            limitInputText = digits
                                        },
                                        singleLine = true,
                                        cursorBrush = SolidColor(preset.hover),
                                        textStyle = TextStyle(
                                            color = ColText,
                                            fontWeight = FontWeight.Bold,
                                            fontSize = 15.sp,
                                            textAlign = TextAlign.Center,
                                        ),
                                        keyboardOptions = KeyboardOptions(
                                            keyboardType = KeyboardType.Number,
                                            imeAction = ImeAction.Done,
                                        ),
                                        keyboardActions = KeyboardActions(
                                            onDone = {
                                                commitLimitInput()
                                                focusManager.clearFocus()
                                            },
                                        ),
                                        modifier = Modifier
                                            .width(74.dp)
                                            .onFocusChanged { st ->
                                                val wasFocused = limitInputFocused
                                                limitInputFocused = st.isFocused
                                                if (wasFocused && !st.isFocused) {
                                                    commitLimitInput()
                                                }
                                            },
                                    )
                                    Spacer(Modifier.width(4.dp))
                                    Text("MB", color = ColTextDim, fontWeight = FontWeight.Medium, fontSize = 12.sp)
                                }
                                Box(
                                    modifier = Modifier
                                        .width(1.dp)
                                        .height(24.dp)
                                        .background(ColBorder),
                                )
                                Box(
                                    modifier = Modifier
                                        .width(70.dp)
                                        .height(44.dp)
                                        .clickable {
                                            focusManager.clearFocus()
                                            val next = (limitMb + 100).coerceAtMost(10240)
                                            limitInputText = next.toString()
                                            onUpdateCacheLimit(next)
                                        },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text("+100", color = ColTextMuted, fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                                }
                            }
                        }

                        Spacer(Modifier.height(12.dp))
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(38.dp)
                                .clip(RoundedCornerShape(19.dp))
                                .background(ColCrimson.copy(alpha = 0.14f))
                                .border(1.dp, ColCrimson.copy(alpha = 0.50f), RoundedCornerShape(19.dp))
                                .clickable(onClick = onClearCache),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.Center,
                        ) {
                            Icon(Icons.Rounded.DeleteOutline, contentDescription = null, tint = ColCrimson, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = "پاک کردن حافظه کش",
                                color = ColCrimson,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 12.5.sp,
                            )
                        }
                    }
                }
            }

            // 1.5. GitHub Releases App Updates Card
            item {
                val hasUpdate = updateInfo?.updateAvailable == true
                val relUrl = updateInfo?.releaseUrl?.ifBlank { null } ?: "https://github.com/mamadjavaad/watchit/releases"
                val dlUrl = updateInfo?.downloadUrl?.ifBlank { relUrl } ?: relUrl

                val statusText = when {
                    updateChecking -> "در حال بررسی نسخه‌های جدید در گیت‌هاب..."
                    updateError != null -> "خطا در بررسی: $updateError"
                    hasUpdate -> "نسخه جدید ${updateInfo!!.latestVersion} آماده دانلود است"
                    updateInfo != null -> "برنامه به‌روز است (آخرین نسخه: ${updateInfo.latestVersion})"
                    else -> "برای بررسی آخرین نسخه روی دکمه زیر بزنید"
                }
                val dotColor = when {
                    updateChecking || hasUpdate -> preset.hover
                    updateError != null -> ColCrimson
                    updateInfo != null -> Color(0xFF4ADE80)
                    else -> ColTextDim
                }
                val statusBorder = when {
                    updateChecking || hasUpdate -> preset.accent.copy(alpha = 0.50f)
                    updateError != null -> ColCrimson.copy(alpha = 0.45f)
                    updateInfo != null -> Color(0xFF4ADE80).copy(alpha = 0.30f)
                    else -> ColBorder
                }
                val statusTextColor = when {
                    updateError != null -> ColCrimson
                    updateInfo != null && !hasUpdate -> Color(0xFFBBF7D0)
                    else -> ColText
                }

                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = ColSurface,
                    border = BorderStroke(1.dp, if (hasUpdate) preset.accent.copy(alpha = 0.6f) else ColBorderHi),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(modifier = Modifier.padding(18.dp)) {
                        // Header row: Title + sleek Version Badge Pill
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "به‌روزرسانی برنامه",
                                color = ColText,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.Bold,
                                fontSize = 16.sp,
                            )
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(50))
                                    .background(preset.accent.copy(alpha = 0.16f))
                                    .border(1.dp, preset.accent.copy(alpha = 0.42f), RoundedCornerShape(50))
                                    .padding(horizontal = 10.dp, vertical = 4.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(
                                    text = appVersion,
                                    color = preset.hover,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                )
                            }
                        }

                        Spacer(Modifier.height(12.dp))

                        // Inset Status Box
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(Color(0x0AFFFFFF))
                                .border(1.dp, statusBorder, RoundedCornerShape(12.dp))
                                .padding(horizontal = 12.dp, vertical = 11.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(9.dp),
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(9.dp)
                                        .clip(CircleShape)
                                        .background(dotColor),
                                )
                                Text(
                                    text = statusText,
                                    color = statusTextColor,
                                    fontFamily = VazirmatnFontFamily,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 12.5.sp,
                                )
                            }
                            if (hasUpdate && !updateInfo?.notes.isNullOrBlank()) {
                                Spacer(Modifier.height(6.dp))
                                Text(
                                    text = updateInfo!!.notes.lineSequence().firstOrNull { it.isNotBlank() }.orEmpty(),
                                    color = ColTextMuted,
                                    fontFamily = VazirmatnFontFamily,
                                    fontSize = 11.5.sp,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }

                        Spacer(Modifier.height(14.dp))

                        // Balanced Action Buttons Row
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            AccentPillButton(
                                label = if (updateChecking) "در حال بررسی..." else "بررسی به‌روزرسانی",
                                icon = null,
                                primary = !hasUpdate,
                                preset = preset,
                                onClick = onCheckUpdate,
                                modifier = Modifier.weight(1f),
                            )
                            if (hasUpdate) {
                                AccentPillButton(
                                    label = "دانلود نسخه جدید",
                                    icon = null,
                                    primary = true,
                                    preset = preset,
                                    onClick = { onOpenUrl(dlUrl) },
                                    modifier = Modifier.weight(1f),
                                )
                            } else {
                                AccentPillButton(
                                    label = "صفحه انتشارها",
                                    icon = null,
                                    primary = false,
                                    preset = preset,
                                    onClick = { onOpenUrl(relUrl) },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                        }
                    }
                }
            }

            // 2. Theme & Appearance Card
            item {
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = ColSurface,
                    border = BorderStroke(1.dp, ColBorderHi),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(modifier = Modifier.padding(18.dp)) {
                        Text(
                            text = "ظاهر و تم برنامه",
                            color = ColText,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Bold,
                            fontSize = 16.sp,
                        )
                        Spacer(Modifier.height(12.dp))

                        AccentPresets.chunked(4).forEachIndexed { rIdx, rowPresets ->
                            if (rIdx > 0) Spacer(Modifier.height(10.dp))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                rowPresets.forEach { p ->
                                    val selected = p.id == current.accentId
                                    Surface(
                                        onClick = { onUpdateTheme(current.copy(accentId = p.id)) },
                                        shape = RoundedCornerShape(12.dp),
                                        color = Color(0xFF1F2028),
                                        border = BorderStroke(
                                            width = if (selected) 1.8.dp else 1.dp,
                                            color = if (selected) p.hover else ColBorder,
                                        ),
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Column(
                                            modifier = Modifier.padding(vertical = 8.dp, horizontal = 4.dp),
                                            horizontalAlignment = Alignment.CenterHorizontally,
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(28.dp)
                                                    .clip(CircleShape)
                                                    .background(presetBrush(p)),
                                                contentAlignment = Alignment.Center,
                                            ) {
                                                if (selected) {
                                                    Icon(
                                                        Icons.Rounded.Check,
                                                        contentDescription = null,
                                                        tint = p.onAccent,
                                                        modifier = Modifier.size(16.dp),
                                                    )
                                                }
                                            }
                                            Spacer(Modifier.height(4.dp))
                                            Text(
                                                text = p.name,
                                                color = ColText,
                                                fontSize = 10.sp,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        Spacer(Modifier.height(16.dp))
                        Text(
                            text = "شدت نورپس‌زمینه (Glow)",
                            color = ColTextMuted,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Medium,
                            fontSize = 12.5.sp,
                        )
                        Spacer(Modifier.height(10.dp))
                        val glowModes = listOf(
                            "off" to "خاموش",
                            "subtle" to "ملایم",
                            "cinema" to "سینمایی",
                            "vivid" to "پرقدرت",
                        )
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            glowModes.forEach { (id, label) ->
                                val selected = current.glowLevel == id
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .height(36.dp)
                                        .clip(RoundedCornerShape(18.dp))
                                        .background(if (selected) presetBrush(preset) else SolidColor(Color(0x12FFFFFF)))
                                        .border(1.dp, if (selected) preset.hover else ColBorder, RoundedCornerShape(18.dp))
                                        .clickable { onUpdateTheme(current.copy(glowLevel = id)) },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = label,
                                        color = if (selected) preset.onAccent else ColTextMuted,
                                        fontFamily = VazirmatnFontFamily,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 12.sp,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 3. Default Subtitle Preferences Card
            item {
                val safeSize = current.subSize.coerceIn(0.70f, 1.70f)
                val activeSubColor = SettingsSubSwatches.firstOrNull { it.first == current.subColor }?.second ?: Color.White

                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = ColSurface,
                    border = BorderStroke(1.dp, ColBorderHi),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(modifier = Modifier.padding(18.dp)) {
                        Text(
                            text = "تنظیمات پیش‌فرض زیرنویس",
                            color = ColText,
                            fontFamily = VazirmatnFontFamily,
                            fontWeight = FontWeight.Bold,
                            fontSize = 16.sp,
                        )
                        Spacer(Modifier.height(12.dp))

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Box(
                                modifier = Modifier
                                    .width(46.dp)
                                    .height(36.dp)
                                    .clip(RoundedCornerShape(18.dp))
                                    .background(Color(0x14FFFFFF))
                                    .border(1.dp, ColBorderHi, RoundedCornerShape(18.dp))
                                    .clickable {
                                        val next = (((safeSize - 0.1f) * 10).roundToInt() / 10f).coerceIn(0.70f, 1.70f)
                                        onUpdateSubtitle(next, current.subColor)
                                    },
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("−", color = ColText, fontSize = 18.sp, fontWeight = FontWeight.Bold)
                            }
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .height(36.dp)
                                    .clip(RoundedCornerShape(18.dp))
                                    .background(Color(0x0AFFFFFF))
                                    .border(1.dp, ColBorder, RoundedCornerShape(18.dp)),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("${(safeSize * 100).roundToInt()}%", color = ColText, fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                            }
                            Box(
                                modifier = Modifier
                                    .width(46.dp)
                                    .height(36.dp)
                                    .clip(RoundedCornerShape(18.dp))
                                    .background(Color(0x14FFFFFF))
                                    .border(1.dp, ColBorderHi, RoundedCornerShape(18.dp))
                                    .clickable {
                                        val next = (((safeSize + 0.1f) * 10).roundToInt() / 10f).coerceIn(0.70f, 1.70f)
                                        onUpdateSubtitle(next, current.subColor)
                                    },
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("+", color = ColText, fontSize = 18.sp, fontWeight = FontWeight.Bold)
                            }
                        }

                        Spacer(Modifier.height(14.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            SettingsSubSwatches.forEach { (id, col) ->
                                val selected = current.subColor == id
                                Box(
                                    modifier = Modifier
                                        .size(32.dp)
                                        .clip(CircleShape)
                                        .background(col)
                                        .border(
                                            width = if (selected) 2.5.dp else 1.dp,
                                            color = if (selected) preset.hover else ColBorderHi,
                                            shape = CircleShape,
                                        )
                                        .clickable { onUpdateSubtitle(safeSize, id) },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    if (selected) {
                                        Icon(
                                            Icons.Rounded.Check,
                                            contentDescription = null,
                                            tint = Color(0xDD000000),
                                            modifier = Modifier.size(16.dp),
                                        )
                                    }
                                }
                            }
                        }

                        Spacer(Modifier.height(14.dp))
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(Color(0xB8000000))
                                .border(1.dp, ColBorder, RoundedCornerShape(12.dp))
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = "نمونه زیرنویس فارسی — WatchIt Cinema",
                                color = activeSubColor,
                                fontFamily = VazirmatnFontFamily,
                                fontWeight = FontWeight.SemiBold,
                                fontSize = (14.5f * safeSize).coerceAtMost(24f).sp,
                                textAlign = TextAlign.Center,
                            )
                        }
                    }
                }
            }

            // 4. Orbiting Gradient-Glow Obsidian Creator Signature Pill
            item {
                CreatorSignaturePill(
                    preset = preset,
                    onClick = { onOpenUrl("https://github.com/mamadjavaad") },
                )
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
private fun CreatorSignaturePill(
    preset: AccentPreset,
    onClick: () -> Unit,
) {
    var phaseRad by remember { mutableFloatStateOf(0f) }
    LaunchedEffect(Unit) {
        var lastNanos = 0L
        while (true) {
            withFrameNanos { now ->
                if (lastNanos != 0L) {
                    val dt = ((now - lastNanos) / 1_000_000_000f).coerceIn(0f, 0.1f)
                    phaseRad += dt * 1.35f
                    if (phaseRad > (Math.PI * 2.0).toFloat()) {
                        phaseRad -= (Math.PI * 2.0).toFloat()
                    }
                }
                lastNanos = now
            }
        }
    }

    val gradA = if (preset.useGradient) Color(0xFF4C98FF) else preset.hover
    val gradB = if (preset.useGradient) Color(0xFFEC4886) else preset.secondary

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .padding(top = 6.dp, bottom = 12.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth(0.72f)
                .height(1.dp)
                .background(
                    Brush.horizontalGradient(
                        colors = listOf(
                            Color.Transparent,
                            gradA.copy(alpha = 0.30f),
                            gradB.copy(alpha = 0.30f),
                            Color.Transparent,
                        ),
                    ),
                ),
        )
        Spacer(Modifier.height(20.dp))

        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier.padding(vertical = 8.dp),
        ) {
            Canvas(modifier = Modifier.matchParentSize()) {
                val w = size.width
                val h = size.height
                val cx = w * 0.5f
                val cy = h * 0.5f
                val cosP = cos(phaseRad)
                val sinP = sin(phaseRad)
                val breath = 0.88f + 0.12f * sin(phaseRad * 2f)
                val rx = w * 0.58f
                val ry = h * 0.90f

                val start = Offset(cx - cosP * rx, cy - sinP * ry)
                val end = Offset(cx + cosP * rx, cy + sinP * ry)

                val haloBrush = Brush.linearGradient(
                    colors = listOf(gradA, gradB),
                    start = start,
                    end = end,
                )

                val baseRad = h * 0.5f
                val rings = listOf(
                    Triple(7.dp.toPx(), 0.08f * breath, 0.25f),
                    Triple(3.5.dp.toPx(), 0.15f * breath, 0.38f),
                    Triple(1.5.dp.toPx(), 0.24f * breath, 0.50f),
                )
                for ((expand, rawAlpha, maxAlpha) in rings) {
                    drawRoundRect(
                        brush = haloBrush,
                        topLeft = Offset(-expand, -expand),
                        size = Size(w + expand * 2f, h + expand * 2f),
                        cornerRadius = CornerRadius(baseRad + expand, baseRad + expand),
                        alpha = rawAlpha.coerceIn(0f, maxAlpha),
                    )
                }

                val rimBrush = Brush.linearGradient(
                    colors = listOf(
                        gradA.copy(alpha = 0.95f),
                        Color.White.copy(alpha = 0.85f),
                        gradB.copy(alpha = 0.95f),
                    ),
                    start = start,
                    end = end,
                )
                drawRoundRect(
                    brush = rimBrush,
                    topLeft = Offset.Zero,
                    size = Size(w, h),
                    cornerRadius = CornerRadius(baseRad, baseRad),
                )
            }

            Box(
                modifier = Modifier
                    .padding(1.6.dp)
                    .clip(RoundedCornerShape(50))
                    .background(Color(0xFF0C0C13))
                    .border(0.8.dp, Color(0x16FFFFFF), RoundedCornerShape(50))
                    .clickable(onClick = onClick)
                    .padding(horizontal = 30.dp, vertical = 11.dp),
                contentAlignment = Alignment.Center,
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(
                        text = "Made by mamadjavaad",
                        color = ColText,
                        fontWeight = FontWeight.Bold,
                        fontSize = 13.5.sp,
                    )
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = "github.com/mamadjavaad",
                        color = gradA.copy(alpha = 0.88f),
                        fontWeight = FontWeight.SemiBold,
                        fontSize = 11.sp,
                    )
                }
            }
        }
    }
}
