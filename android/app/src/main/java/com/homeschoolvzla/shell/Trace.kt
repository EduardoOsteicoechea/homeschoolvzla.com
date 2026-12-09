package com.homeschoolvzla.shell

import java.time.LocalTime
import java.time.format.DateTimeFormatter

object Trace {
    private const val LIMIT = 400
    private val lock = Any()
    private val lines = ArrayDeque<String>()
    private val clock = DateTimeFormatter.ofPattern("HH:mm:ss.SSS")

    fun event(action: String, detail: String = "") {
        val text = listOf(action, detail)
            .filter { it.isNotBlank() }
            .joinToString(" ")
            .replace(Regex("[\\r\\n\\t]+"), " ")
            .take(200)
        val line = LocalTime.now().format(clock) + " " + text
        synchronized(lock) {
            if (lines.size >= LIMIT) lines.removeFirst()
            lines.addLast(line)
        }
    }

    fun snapshot(): List<String> = synchronized(lock) { lines.toList() }
}
