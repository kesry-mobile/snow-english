package com.kesry.snowenglish.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val LightColors = lightColorScheme(
    primary = Color(0xFF2E6BE6),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFDCE6FF),
    onPrimaryContainer = Color(0xFF001A43),
    secondary = Color(0xFF3F7CAC),
    onSecondary = Color.White,
    secondaryContainer = Color(0xFFD7E8F7),
    onSecondaryContainer = Color(0xFF0B2B40),
    tertiary = Color(0xFF2F8F83),
    onTertiary = Color.White,
    tertiaryContainer = Color(0xFFC9F0EA),
    onTertiaryContainer = Color(0xFF06322D),
    background = Color(0xFFF7F9FC),
    onBackground = Color(0xFF1A1C20),
    surface = Color(0xFFF7F9FC),
    onSurface = Color(0xFF1A1C20),
    surfaceVariant = Color(0xFFE8ECF4),
    onSurfaceVariant = Color(0xFF44474F),
    error = Color(0xFFBA1A1A),
    onError = Color.White,
    errorContainer = Color(0xFFFFDAD6),
    onErrorContainer = Color(0xFF410002),
)

private val DarkColors = darkColorScheme(
    primary = Color(0xFFAEC6FF),
    onPrimary = Color(0xFF002E69),
    primaryContainer = Color(0xFF1B4A9C),
    onPrimaryContainer = Color(0xFFDCE6FF),
    secondary = Color(0xFFA6C8E8),
    onSecondary = Color(0xFF0B2B40),
    secondaryContainer = Color(0xFF27475F),
    onSecondaryContainer = Color(0xFFD7E8F7),
    tertiary = Color(0xFF8BD5CA),
    onTertiary = Color(0xFF06322D),
    tertiaryContainer = Color(0xFF1F4A45),
    onTertiaryContainer = Color(0xFFC9F0EA),
    background = Color(0xFF111318),
    onBackground = Color(0xFFE2E2E6),
    surface = Color(0xFF111318),
    onSurface = Color(0xFFE2E2E6),
    surfaceVariant = Color(0xFF2A2E36),
    onSurfaceVariant = Color(0xFFC4C6CF),
    error = Color(0xFFFFB4AB),
    onError = Color(0xFF690005),
    errorContainer = Color(0xFF93000A),
    onErrorContainer = Color(0xFFFFDAD6),
)

/** 雪英语主题：浅色/深色跟随系统（A-13）。 */
@Composable
fun SnowTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    MaterialTheme(
        colorScheme = if (darkTheme) DarkColors else LightColors,
        content = content,
    )
}
