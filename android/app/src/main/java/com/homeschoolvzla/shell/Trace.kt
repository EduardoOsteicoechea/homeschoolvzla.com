package com.homeschoolvzla.shell

import java.io.File
import java.time.LocalTime
import java.time.format.DateTimeFormatter

object Trace {
    private const val LIMIT = 4000
    private const val LINE = 400
    private val lock = Any()
    private val lines = ArrayDeque<String>()
    private val clock = DateTimeFormatter.ofPattern("HH:mm:ss.SSS")
    private var file: File? = null

    fun install(root: File) {
        val dir = File(root, "logs")
        dir.mkdirs()
        val target = File(dir, "client.log")
        synchronized(lock) {
            file = target
            lines.clear()
            if (target.isFile) {
                val stored = target.readLines(Charsets.UTF_8).map { clean(it) }.filter { it.isNotEmpty() }
                val tail = if (stored.size > LIMIT) stored.takeLast(LIMIT) else stored
                lines.addAll(tail)
            }
        }
    }

    fun event(action: String, detail: String = "") {
        val text = clean(listOf(action, detail).filter { it.isNotBlank() }.joinToString(" "))
        if (text.isEmpty()) return
        val line = LocalTime.now().format(clock) + " " + text
        synchronized(lock) {
            if (lines.size >= LIMIT) lines.removeFirst()
            lines.addLast(line)
            val target = file ?: return
            runCatching {
                target.parentFile?.mkdirs()
                target.appendText(line + "\n", Charsets.UTF_8)
            }
        }
    }

    fun pending(max: Int): List<String> = synchronized(lock) {
        if (max <= 0) emptyList() else lines.take(max)
    }

    fun ack(count: Int) {
        if (count <= 0) return
        synchronized(lock) {
            repeat(count.coerceAtMost(lines.size)) { lines.removeFirst() }
            val target = file ?: return
            runCatching {
                target.parentFile?.mkdirs()
                target.writeText(lines.joinToString("\n", postfix = if (lines.isEmpty()) "" else "\n"), Charsets.UTF_8)
            }
        }
    }

    fun snapshot(): List<String> = synchronized(lock) { lines.toList() }

    private fun clean(raw: String): String {
        val out = StringBuilder()
        for (ch in raw) {
            if (ch == '\n' || ch == '\r' || ch == '\t') {
                out.append(' ')
                continue
            }
            if (ch.code < 32) continue
            out.append(ch)
            if (out.length >= LINE) break
        }
        return out.toString().trim()
    }
}
