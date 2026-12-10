package com.homeschoolvzla.shell

import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

object Dimens {
    val space = 16.dp
    val gap = 8.dp
    val control = 40.dp
    val button = 40.dp
    val rail = button + gap * 3 + 1.dp
    val icon = 24.dp
    val radius = 4.dp
    val textSm = 12.sp
    val textMd = 14.sp
    val textLg = 16.sp
    val textTitle = 20.sp
}

object Copy {
    const val NO_PACK = "No hay interfaz publicada."
    const val ADMIN_ONLY = "Solo el administrador puede usar esta aplicación."
    const val SESSION_OFFLINE = "Sesión guardada. Sin respuesta del sitio."
    const val SESSION_LOST = "La sesión venció. Entra de nuevo. Tu tinta sigue guardada en el teléfono."
    const val LOGOUT = "Salir"
    const val EMAIL = "Correo"
    const val PASSWORD = "Contraseña"
    const val ENTER = "Entrar"
    const val REFRESH = "Actualizar interfaz"
    const val LOGIN_FAIL = "No se pudo entrar."
    const val LOGIN_BLANK = "Escribe el correo y la contraseña."
    const val ADMIN_OK = "Sesión iniciada."
    const val ADMIN_OFFLINE = "Sesión iniciada. Sin respuesta del sitio para copiar los datos."
    const val ADMIN_PARTIAL = "Sesión iniciada. Algunas copias no se guardaron."
    const val PACK_KEPT = "Sin respuesta del sitio. Se mantiene la interfaz guardada."
    const val PACK_FAIL = "No se pudo actualizar la interfaz. Se mantiene la guardada."
    const val PACK_INVALID = "No se publicó una interfaz válida. Se mantiene la guardada."
    const val PACK_SAME = "La interfaz ya está actualizada."
    const val PACK_UPDATED = "Interfaz actualizada."
    const val SAVED = "Guardado en el dispositivo."
    const val SAVE_FAIL = "No se pudo guardar en el dispositivo."
    const val SHEET_SAVED = "Hoja guardada en el dispositivo."
    const val SHEET_LOCAL = "Sin conexión. Se muestra la hoja guardada."
    const val SHEET_MISSING = "No hay hoja guardada en el dispositivo."
    const val SHEET_FAIL = "No se pudo abrir la hoja."
    const val PDF_APP = "No hay una aplicación para abrir el PDF."
    const val QUEUE_OFFLINE = "No hay conexión con el sitio."
    const val QUEUE_EMPTY = "No hay envíos pendientes."
    const val QUEUE_DONE = "Envíos completados."
    const val QUEUE_LEFT = "Algunos envíos siguen en la cola."
    const val BACKGROUND = "Fondo de la hoja"
}
