package com.watchit.cinema

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.BiasAlignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage

val ColBg = Color(0xFF0F0F0F)
val ColBgHeader = Color(0xF00F0F0F)
val ColSurface = Color(0xFF181818)
val ColSurfaceHover = Color(0xFF242424)
val ColDrawer = Color(0xFA121214)
val ColBorder = Color(0x14FFFFFF)
val ColBorderHi = Color(0x2EFFFFFF)
val ColGold = Color(0xFFF5C518)
val ColCrimson = Color(0xFFFF4D6D)
val ColText = Color(0xFFF8F8FA)
val ColTextMuted = Color(0xFFA8A8B2)
val ColTextDim = Color(0xFF70707A)

val VazirmatnFontFamily = FontFamily(
    Font(R.font.vazirmatn_regular, FontWeight.Normal),
    Font(R.font.vazirmatn_medium, FontWeight.Medium),
    Font(R.font.vazirmatn_semibold, FontWeight.SemiBold),
    Font(R.font.vazirmatn_bold, FontWeight.Bold),
)

val AudiowideFontFamily = FontFamily(
    Font(R.font.audiowide_regular, FontWeight.Normal),
)

data class AccentPreset(
    val id: String,
    val name: String,
    val useGradient: Boolean,
    val gradStart: Color,
    val gradEnd: Color,
    val accent: Color,
    val hover: Color,
    val glow: Color,
    val secondary: Color,
    val onAccent: Color,
)

val AccentPresets = listOf(
    AccentPreset(
        id = "midnight_indigo",
        name = "Midnight",
        useGradient = true,
        gradStart = Color(0xFF192247),
        gradEnd = Color(0xFF210E17),
        accent = Color(0xFF4660B2),
        hover = Color(0xFF607ED6),
        glow = Color(0xFF253775),
        secondary = Color(0xFF5C1E38),
        onAccent = Color.White,
    ),
    AccentPreset(
        id = "netflix_red",
        name = "Cinema Red",
        useGradient = false,
        gradStart = Color(0xFFE50914),
        gradEnd = Color(0xFFE50914),
        accent = Color(0xFFE50914),
        hover = Color(0xFFFF2A36),
        glow = Color(0xFFE50914),
        secondary = Color(0xFFFF6B4A),
        onAccent = Color.White,
    ),
    AccentPreset(
        id = "f2m_lime",
        name = "Cinema Lime",
        useGradient = false,
        gradStart = Color(0xFF96F207),
        gradEnd = Color(0xFF96F207),
        accent = Color(0xFF96F207),
        hover = Color(0xFFB4FF3D),
        glow = Color(0xFF96F207),
        secondary = Color(0xFF00D4FF),
        onAccent = Color(0xFF0C0E10),
    ),
    AccentPreset(
        id = "fluent_azure",
        name = "Fluent Azure",
        useGradient = false,
        gradStart = Color(0xFF0095FF),
        gradEnd = Color(0xFF0095FF),
        accent = Color(0xFF0095FF),
        hover = Color(0xFF3BB0FF),
        glow = Color(0xFF00A8FF),
        secondary = Color(0xFF6C63FF),
        onAccent = Color.White,
    ),
    AccentPreset(
        id = "cinema_gold",
        name = "Cinema Gold",
        useGradient = false,
        gradStart = Color(0xFFF5B700),
        gradEnd = Color(0xFFF5B700),
        accent = Color(0xFFF5B700),
        hover = Color(0xFFFFD23F),
        glow = Color(0xFFFF9F1C),
        secondary = Color(0xFFFF595E),
        onAccent = Color(0xFF0C0E10),
    ),
    AccentPreset(
        id = "neon_cyan",
        name = "Neon Cyan",
        useGradient = false,
        gradStart = Color(0xFF00D4FF),
        gradEnd = Color(0xFF00D4FF),
        accent = Color(0xFF00D4FF),
        hover = Color(0xFF4CE3FF),
        glow = Color(0xFF00E5FF),
        secondary = Color(0xFF7B42FF),
        onAccent = Color(0xFF0C0E10),
    ),
    AccentPreset(
        id = "rose_crimson",
        name = "Rose Glow",
        useGradient = false,
        gradStart = Color(0xFFF43F5E),
        gradEnd = Color(0xFFF43F5E),
        accent = Color(0xFFF43F5E),
        hover = Color(0xFFFB7185),
        glow = Color(0xFFFF4D79),
        secondary = Color(0xFFA855F7),
        onAccent = Color.White,
    ),
    AccentPreset(
        id = "emerald_mint",
        name = "Emerald",
        useGradient = false,
        gradStart = Color(0xFF10B981),
        gradEnd = Color(0xFF10B981),
        accent = Color(0xFF10B981),
        hover = Color(0xFF34D399),
        glow = Color(0xFF10B981),
        secondary = Color(0xFF06B6D4),
        onAccent = Color(0xFF06130E),
    ),
)

data class ThemeState(
    val preset: AccentPreset,
    val glowScale: Float,
)

fun resolveTheme(s: AppSettings): ThemeState {
    val preset = AccentPresets.firstOrNull { it.id == s.accentId } ?: AccentPresets.first()
    val scale = when (s.glowLevel) {
        "off" -> 0.0f
        "subtle" -> 0.5f
        "vivid" -> 1.45f
        else -> 1.0f
    }
    return ThemeState(preset = preset, glowScale = scale)
}

fun presetBrush(preset: AccentPreset): Brush {
    return if (preset.useGradient) {
        // 149deg CSS diagonal gradient: #192247 -> #210e17
        Brush.linearGradient(
            colors = listOf(preset.gradStart, preset.gradEnd),
            start = Offset(0f, 0f),
            end = Offset(520f, 840f),
        )
    } else {
        SolidColor(preset.accent)
    }
}

@Composable
fun WatchItTheme(theme: ThemeState, content: @Composable () -> Unit) {
    val scheme = darkColorScheme(
        primary = theme.preset.accent,
        onPrimary = theme.preset.onAccent,
        background = ColBg,
        surface = ColSurface,
        onBackground = ColText,
        onSurface = ColText,
        error = ColCrimson,
    )
    MaterialTheme(
        colorScheme = scheme,
        content = content,
    )
}

@Composable
fun TopAlignedAsyncImage(
    url: String,
    contentDescription: String?,
    modifier: Modifier = Modifier,
    alignYBias: Float = -0.76f,
    alpha: Float = 1.0f,
) {
    AsyncImage(
        model = url,
        contentDescription = contentDescription,
        modifier = modifier,
        contentScale = ContentScale.Crop,
        alignment = BiasAlignment(0f, alignYBias),
        alpha = alpha,
    )
}

@Composable
fun AccentPillButton(
    label: String,
    icon: ImageVector?,
    primary: Boolean,
    preset: AccentPreset,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val shape = RoundedCornerShape(50)
    val bgBrush = if (primary) presetBrush(preset) else SolidColor(Color(0xE0222226))
    val borderCol = if (primary && preset.useGradient) Color(0x5C7894E0) else if (primary) Color.Transparent else ColBorderHi
    val textCol = if (primary) preset.onAccent else ColText

    Row(
        modifier = modifier
            .height(42.dp)
            .clip(shape)
            .background(bgBrush, shape)
            .then(
                if (borderCol != Color.Transparent) Modifier.border(1.dp, borderCol, shape) else Modifier
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = textCol, modifier = Modifier.size(18.dp))
            if (label.isNotEmpty()) Spacer(Modifier.width(7.dp))
        }
        if (label.isNotEmpty()) {
            Text(
                text = label,
                color = textCol,
                fontFamily = VazirmatnFontFamily,
                fontWeight = FontWeight.SemiBold,
                fontSize = 13.5.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
fun WatchItHeaderBar(
    searchQuery: String,
    onSearchChange: (String) -> Unit,
    onLogoClick: () -> Unit,
    onSettingsClick: () -> Unit,
    preset: AccentPreset,
) {
    val focusManager = LocalFocusManager.current
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .background(ColBgHeader)
            .statusBarsPadding()
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Gear Settings Button (left side in RTL visually = end/leading depending on layout; keep clean balanced row)
        IconButton(
            onClick = onSettingsClick,
            modifier = Modifier
                .size(38.dp)
                .clip(CircleShape)
                .background(Color(0xFF1A1B22))
                .border(1.dp, ColBorderHi, CircleShape),
        ) {
            Icon(
                Icons.Rounded.Settings,
                contentDescription = "تنظیمات",
                tint = ColTextMuted,
                modifier = Modifier.size(20.dp),
            )
        }

        Spacer(Modifier.width(10.dp))

        // Search pill
        Row(
            modifier = Modifier
                .weight(1f)
                .height(38.dp)
                .clip(RoundedCornerShape(19.dp))
                .background(Color(0xFF19191E))
                .border(1.dp, ColBorderHi, RoundedCornerShape(19.dp))
                .padding(horizontal = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                Icons.Rounded.Search,
                contentDescription = null,
                tint = ColTextMuted,
                modifier = Modifier.size(18.dp),
            )
            Spacer(Modifier.width(8.dp))
            Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                if (searchQuery.isEmpty()) {
                    Text(
                        text = "جستجو...",
                        color = ColTextDim,
                        fontFamily = VazirmatnFontFamily,
                        fontSize = 13.sp,
                        maxLines = 1,
                    )
                }
                BasicTextField(
                    value = searchQuery,
                    onValueChange = onSearchChange,
                    singleLine = true,
                    textStyle = TextStyle(
                        color = ColText,
                        fontFamily = VazirmatnFontFamily,
                        fontSize = 13.5.sp,
                    ),
                    cursorBrush = SolidColor(preset.accent),
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    keyboardActions = KeyboardActions(onSearch = { focusManager.clearFocus() }),
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            if (searchQuery.isNotEmpty()) {
                Icon(
                    Icons.Rounded.Close,
                    contentDescription = "پاک کردن",
                    tint = ColTextMuted,
                    modifier = Modifier
                        .size(18.dp)
                        .clickable { onSearchChange("") },
                )
            }
        }

        Spacer(Modifier.width(12.dp))

        // Floating transparent Sculpted Glass "W" emblem (Home button)
        Image(
            painter = painterResource(R.drawable.ic_brand_watchit),
            contentDescription = "WatchIt",
            contentScale = ContentScale.Fit,
            modifier = Modifier
                .width(54.dp)
                .height(34.dp)
                .clickable(onClick = onLogoClick),
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsBottomSheet(
    current: AppSettings,
    onUpdate: (AppSettings) -> Unit,
    onDismiss: () -> Unit,
) {
    val activePreset = AccentPresets.firstOrNull { it.id == current.accentId } ?: AccentPresets.first()
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ColDrawer,
        contentColor = ColText,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp)
                .padding(bottom = 28.dp),
        ) {
            Text(
                text = "ظاهر و تم برنامه",
                color = ColText,
                fontFamily = VazirmatnFontFamily,
                fontWeight = FontWeight.Bold,
                fontSize = 18.sp,
            )
            Spacer(Modifier.height(14.dp))
            Text(
                text = "رنگ و گرادیانت تم",
                color = ColTextMuted,
                fontFamily = VazirmatnFontFamily,
                fontWeight = FontWeight.Medium,
                fontSize = 13.sp,
            )
            Spacer(Modifier.height(10.dp))

            LazyVerticalGrid(
                columns = GridCells.Fixed(4),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(136.dp),
            ) {
                items(AccentPresets) { p ->
                    val selected = p.id == current.accentId
                    Surface(
                        onClick = { onUpdate(current.copy(accentId = p.id)) },
                        shape = RoundedCornerShape(12.dp),
                        color = ColSurface,
                        border = BorderStroke(
                            width = if (selected) 1.8.dp else 1.dp,
                            color = if (selected) p.hover else ColBorder,
                        ),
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

            Spacer(Modifier.height(16.dp))
            Text(
                text = "شدت نورپس‌زمینه (Glow)",
                color = ColTextMuted,
                fontFamily = VazirmatnFontFamily,
                fontWeight = FontWeight.Medium,
                fontSize = 13.sp,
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
                            .background(if (selected) presetBrush(activePreset) else SolidColor(ColSurface))
                            .border(
                                1.dp,
                                if (selected) activePreset.hover else ColBorder,
                                RoundedCornerShape(18.dp),
                            )
                            .clickable { onUpdate(current.copy(glowLevel = id)) },
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = label,
                            color = if (selected) activePreset.onAccent else ColTextMuted,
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

@Composable
fun WatchItSplashOverlay(
    visible: Boolean,
    showSpinner: Boolean,
) {
    var entered by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { entered = true }

    val logoScale by animateFloatAsState(
        targetValue = if (entered) 1f else 0.86f,
        animationSpec = tween(durationMillis = 550, easing = FastOutSlowInEasing),
        label = "splashScale",
    )
    val logoAlpha by animateFloatAsState(
        targetValue = if (entered) 1f else 0f,
        animationSpec = tween(durationMillis = 520, easing = FastOutSlowInEasing),
        label = "splashAlpha",
    )

    AnimatedVisibility(
        visible = visible,
        exit = fadeOut(animationSpec = tween(360)),
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(
                    Brush.linearGradient(
                        0.0f to Color(0xFF192247),
                        0.97f to Color(0xFF210E17),
                        start = Offset(0f, 0f),
                        end = Offset(1080f, 1920f),
                    )
                ),
            contentAlignment = Alignment.Center,
        ) {
            // Dual ambient studio glow behind the Glass "W" wings
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(
                        Brush.radialGradient(
                            colors = listOf(Color(0x2E4A6CEE), Color.Transparent),
                            center = Offset(320f, 820f),
                            radius = 650f,
                        )
                    )
                    .background(
                        Brush.radialGradient(
                            colors = listOf(Color(0x28E0345C), Color.Transparent),
                            center = Offset(760f, 980f),
                            radius = 650f,
                        )
                    ),
            )

            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Image(
                    painter = painterResource(R.drawable.ic_brand_watchit),
                    contentDescription = "WatchIt",
                    contentScale = ContentScale.Fit,
                    modifier = Modifier
                        .width(196.dp)
                        .height(123.dp)
                        .graphicsLayer {
                            scaleX = logoScale
                            scaleY = logoScale
                            alpha = logoAlpha
                        },
                )
                Spacer(Modifier.height(26.dp))
                Box(
                    modifier = Modifier.height(56.dp),
                    contentAlignment = Alignment.TopCenter,
                ) {
                    androidx.compose.animation.AnimatedVisibility(
                        visible = showSpinner,
                        enter = fadeIn(animationSpec = tween(300)),
                    ) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(26.dp),
                                strokeWidth = 2.6.dp,
                                color = Color(0xFFE8EEFF),
                            )
                            Spacer(Modifier.height(10.dp))
                            Text(
                                text = "در حال بارگذاری...",
                                color = Color(0xD9C6D0EB),
                                fontFamily = VazirmatnFontFamily,
                                fontSize = 12.5.sp,
                            )
                        }
                    }
                }
            }
        }
    }
}

fun hasRTL(s: String): Boolean {
    for (c in s) {
        val code = c.code
        if ((code in 0x0590..0x08FF) || (code in 0xFB50..0xFEFF)) return true
    }
    return false
}

fun hasMeta(s: String): Boolean {
    val t = s.trim()
    if (t.isEmpty()) return false
    when (t.lowercase()) {
        "-", "--", "---", "—", "–", ".", "..", "...", ".-.", "?",
        "n/a", "na", "none", "null", "unknown", "نامشخص", "ندارد", "0", "0%", "0 دقیقه", "0.0" -> return false
    }
    return t.any { it.isLetterOrDigit() }
}

fun formatDuration(sec: Double): String {
    if (sec <= 0.0) return "00:00"
    val total = sec.toInt()
    val h = total / 3600
    val m = (total % 3600) / 60
    val s = total % 60
    return if (h > 0) String.format("%02d:%02d:%02d", h, m, s)
    else String.format("%02d:%02d", m, s)
}
