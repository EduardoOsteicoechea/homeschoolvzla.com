package com.homeschoolvzla.shell

import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color

private val Ink = Color(0xFF0B0B0C)
private val Paper = Color(0xFFF4F4F5)
private val White = Color(0xFFFFFFFF)
private val Night = Color(0xFF141416)
private val Muted = Color(0xFF52525B)
private val MutedDark = Color(0xFFA1A1AA)
private val Err = Color(0xFFB91C1C)
private val ErrDark = Color(0xFFF87171)

val LightColors = lightColorScheme(
    primary = Ink,
    onPrimary = Paper,
    background = Paper,
    onBackground = Ink,
    surface = White,
    onSurface = Ink,
    surfaceVariant = Paper,
    onSurfaceVariant = Muted,
    error = Err,
    onError = White,
)

val DarkColors = darkColorScheme(
    primary = Paper,
    onPrimary = Ink,
    background = Ink,
    onBackground = Paper,
    surface = Night,
    onSurface = Paper,
    surfaceVariant = Night,
    onSurfaceVariant = MutedDark,
    error = ErrDark,
    onError = Ink,
)
