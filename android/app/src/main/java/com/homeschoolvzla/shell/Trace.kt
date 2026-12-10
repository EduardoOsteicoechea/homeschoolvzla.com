package com.homeschoolvzla.shell

import java.io.File
import java.time.LocalTime
import java.time.format.DateTimeFormatter
import java.util.concurrent.atomic.AtomicBoolean

object Trace {
    private const val LIMIT = 4000
    private const val LINE = 400
    private val lock = Any()
    private val pulse = Object()
    private val lines = ArrayDeque<String>()
    private val clock = DateTimeFormatter.ofPattern("HH:mm:ss.SSS")
    private val crashHooked = AtomicBoolean(false)
    private var file: File? = null
    private var ticks = 0
    private var sinceCompact = 0

    fun install(root: File) {
        val dir = File(root, "logs")
        dir.mkdirs()
        val target = File(dir, "client.log")
        synchronized(lock) {
            file = target
            lines.clear()
            sinceCompact = 0
            if (target.isFile) {
                val stored = target.readLines(Charsets.UTF_8).map { clean(it) }.filter { it.isNotEmpty() }
                val tail = if (stored.size > LIMIT) stored.takeLast(LIMIT) else stored
                lines.addAll(tail)
            }
        }
    }

    fun hookCrash(post: (String) -> Unit) {
        if (!crashHooked.compareAndSet(false, true)) return
        val previous = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { thread, error ->
            val where = error.stackTrace.firstOrNull()
            val at = if (where == null) {
                error.javaClass.simpleName
            } else {
                error.javaClass.simpleName + " " + where.className.substringAfterLast('.') + "." + where.methodName + ":" + where.lineNumber
            }
            val line = event("crash", "hilo=${thread.name} $at")
            runCatching { post(line) }
            previous?.uncaughtException(thread, error)
        }
    }

    fun event(action: String, detail: String = ""): String {
        val text = clean(listOf(action, detail).filter { it.isNotBlank() }.joinToString(" "))
        if (text.isEmpty()) return ""
        val line = LocalTime.now().format(clock) + " " + text
        synchronized(lock) {
            if (lines.size >= LIMIT) lines.removeFirst()
            lines.addLast(line)
            val target = file
            if (target != null) {
                runCatching {
                    target.parentFile?.mkdirs()
                    target.appendText(line + "\n", Charsets.UTF_8)
                }
            }
        }
        wake()
        return line
    }

    fun peek(): String? = synchronized(lock) { lines.firstOrNull() }

    fun waiting(): Int = synchronized(lock) { lines.size }

    fun ackFirst(line: String) {
        synchronized(lock) {
            if (lines.firstOrNull() != line) return
            lines.removeFirst()
            sinceCompact += 1
            if (lines.size <= 20 || sinceCompact >= 20) compactLocked()
        }
    }

    fun wake() {
        synchronized(pulse) {
            ticks += 1
            pulse.notifyAll()
        }
    }

    fun waitPulse(ms: Long) {
        if (ms <= 0) return
        try {
            synchronized(pulse) {
                val seen = ticks
                val started = System.currentTimeMillis()
                var left = ms
                while (ticks == seen && left > 0) {
                    pulse.wait(left)
                    left = ms - (System.currentTimeMillis() - started)
                }
            }
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
    }

    private fun compactLocked() {
        sinceCompact = 0
        val target = file ?: return
        runCatching {
            target.parentFile?.mkdirs()
            if (lines.isEmpty()) target.writeText("") else target.writeText(lines.joinToString("\n", postfix = "\n"))
        }
    }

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
