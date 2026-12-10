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

    @Volatile
    private var crashFile: File? = null
    private var ticks = 0
    private var sinceCompact = 0
    private const val REPEAT_MS = 30_000L
    private val seen = HashMap<String, Long>()
    private val hidden = HashMap<String, Int>()

    fun install(root: File) {
        val dir = File(root, "logs")
        dir.mkdirs()
        val target = File(dir, "client.log")
        val crash = File(dir, "crash.txt")
        synchronized(lock) {
            file = target
            crashFile = crash
            lines.clear()
            sinceCompact = 0
            if (target.isFile) {
                val stored = target.readLines(Charsets.UTF_8).map { clean(it) }.filter { it.isNotEmpty() }
                val tail = if (stored.size > LIMIT) stored.takeLast(LIMIT) else stored
                lines.addAll(tail)
            }
            if (crash.isFile) {
                val prior = clean(runCatching { crash.readText(Charsets.UTF_8) }.getOrDefault(""))
                if (prior.isNotEmpty()) lines.addFirst(clean("$prior previo"))
                crash.delete()
            }
        }
        keepNewest(SHIP_BACKLOG)
    }

    const val SHIP_BACKLOG = 400

    fun hookCrash(post: (String) -> Boolean) {
        if (!crashHooked.compareAndSet(false, true)) return
        val previous = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { thread, error ->
            try {
                val line = event("crash", "hilo=${thread.name} ${describe(error)}")
                val crash = crashFile
                if (crash != null && line.isNotEmpty()) runCatching { crash.writeText(line, Charsets.UTF_8) }
                val sent = AtomicBoolean(false)
                val sender = Thread({ sent.set(runCatching { post(line) }.getOrDefault(false)) }, "trace-crash")
                sender.isDaemon = true
                sender.start()
                sender.join(2500)
                if (sent.get() && crash != null) crash.delete()
            } catch (_: Throwable) {
            }
            previous?.uncaughtException(thread, error)
        }
    }

    private fun describe(error: Throwable): String {
        val parts = ArrayList<String>(3)
        var current: Throwable? = error
        while (current != null && parts.size < 3) {
            val stack = current.stackTrace
            val top = stack.firstOrNull()
            val own = stack.firstOrNull { it.className.startsWith("com.homeschoolvzla") }
            val part = StringBuilder(current.javaClass.simpleName)
            current.message?.take(60)?.let { part.append(" \"").append(it).append('"') }
            if (top != null) part.append(" ").append(frame(top))
            if (own != null && own !== top) part.append(" app=").append(frame(own))
            parts.add(part.toString())
            val cause = current.cause
            current = if (cause === current) null else cause
        }
        return parts.joinToString(" <- ")
    }

    private fun frame(at: StackTraceElement): String =
        at.className.substringAfterLast('.') + "." + at.methodName + ":" + at.lineNumber

    fun event(action: String, detail: String = ""): String {
        val text = clean(listOf(action, detail).filter { it.isNotBlank() }.joinToString(" "))
        if (text.isEmpty()) return ""
        var line = LocalTime.now().format(clock) + " " + text
        synchronized(lock) {
            val at = System.currentTimeMillis()
            val last = seen[text]
            if (action != "crash" && last != null && at - last < REPEAT_MS) {
                hidden[text] = (hidden[text] ?: 0) + 1
                return line
            }
            if (seen.size > 300) {
                seen.clear()
                hidden.clear()
            }
            seen[text] = at
            hidden.remove(text)?.let { line += " (+$it iguales)" }
            appendLocked(line)
        }
        wake()
        return line
    }

    // A stale backlog would keep the server hours behind, so only the newest lines wait to ship.
    fun keepNewest(max: Int) {
        synchronized(lock) {
            val extra = lines.size - max
            if (extra <= 0) return
            repeat(extra) { lines.removeFirst() }
            lines.addFirst(LocalTime.now().format(clock) + " logs omitidas=$extra")
            compactLocked()
        }
        wake()
    }

    private fun appendLocked(line: String) {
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
