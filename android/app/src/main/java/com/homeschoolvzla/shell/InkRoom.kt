package com.homeschoolvzla.shell

import android.os.Handler
import android.os.Looper
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import java.util.ArrayDeque
import java.util.concurrent.atomic.AtomicBoolean

class InkJoin(
    private val api: ShellApi,
    private val path: String,
    private val onMessage: (JSONObject) -> Unit,
    private val onMissed: () -> Unit,
) {
    @Volatile
    var closed = false
        private set

    private val lock = Any()
    private val out = ArrayDeque<JSONObject>()
    private val pending = HashMap<String, Runnable>()
    private val handler = Handler(Looper.getMainLooper())
    private val fellBack = AtomicBoolean(false)
    private var socket: WebSocket? = null
    private var events: okhttp3.Call? = null
    private var conn = ""
    private var seq = 0

    @Volatile
    private var ready = false

    @Volatile
    private var retryWait = 1000L

    fun start() {
        Thread({ sendLoop() }, "ink-send").apply { isDaemon = true }.start()
        try {
            openSocket()
        } catch (error: Exception) {
            Trace.event("ink-room", "socket-err ${error.javaClass.simpleName}")
            socket = null
            openEvents()
        }
    }

    fun offer(msg: JSONObject) {
        synchronized(lock) {
            if (out.size > 240) {
                val older = out.iterator()
                while (older.hasNext()) {
                    if (older.next().optString("op") == "points") {
                        older.remove()
                        break
                    }
                }
            }
            out.addLast(msg)
        }
    }

    fun offerTracked(msg: JSONObject): Boolean {
        offer(msg)
        val id = when (msg.optString("op")) {
            "erase" -> "erase"
            else -> msg.optString("id")
        }
        if (id.isBlank() || closed) return !closed
        val task = Runnable {
            val still = synchronized(lock) { pending.remove(id) != null }
            if (still && !closed) onMissed()
        }
        synchronized(lock) { pending[id] = task }
        handler.postDelayed(task, 2000)
        return !closed
    }

    val live: Boolean get() = ready && !closed

    // Messages not yet sent plus strokes the server has not acknowledged.
    fun waiting(): Int = synchronized(lock) { out.size + pending.size }

    fun close() {
        closed = true
        handler.removeCallbacksAndMessages(null)
        socket?.close(1000, null)
        events?.cancel()
    }

    private fun sendLoop() {
        var backoff = 400L
        var logged: JSONObject? = null
        while (!closed) {
            val next = synchronized(lock) {
                if (ready && out.isNotEmpty()) mergePoints(out.removeFirst()) else null
            }
            if (next == null) {
                try {
                    Thread.sleep(40)
                } catch (_: InterruptedException) {
                    break
                }
                continue
            }
            val sendOp = next.optString("op")
            if (sendOp != "points" && next !== logged) {
                Trace.event("ink-room", "send op=$sendOp id=${next.optString("id")} pts=${next.optJSONArray("pts")?.length() ?: 0}")
                logged = next
            }
            val liveSocket = socket
            if (liveSocket != null && !fellBack.get()) {
                if (!liveSocket.send(next.toString())) {
                    synchronized(lock) { out.addFirst(next) }
                    openEvents()
                }
                continue
            }
            if (conn.isNotEmpty()) {
                val body = JSONObject(next.toString()).put("conn", conn)
                if (api.postInk(path, body.toString())) {
                    backoff = 400L
                } else {
                    synchronized(lock) { out.addFirst(next) }
                    try {
                        Thread.sleep(backoff)
                    } catch (_: InterruptedException) {
                        break
                    }
                    backoff = (backoff * 2).coerceAtMost(5000L)
                }
                continue
            }
            synchronized(lock) { out.addFirst(next) }
            try {
                Thread.sleep(40)
            } catch (_: InterruptedException) {
                break
            }
        }
    }

    // Caller holds lock. Each POST costs a round trip, so queued points of the same stroke travel together.
    private fun mergePoints(first: JSONObject): JSONObject {
        if (first.optString("op") != "points") return first
        val id = first.optString("id")
        val pts = first.optJSONArray("pts") ?: return first
        while (out.isNotEmpty()) {
            val peek = out.peekFirst() ?: break
            if (peek.optString("op") != "points" || peek.optString("id") != id) break
            val more = peek.optJSONArray("pts") ?: break
            if (pts.length() + more.length() > POINT_BATCH) break
            out.removeFirst()
            for (index in 0 until more.length()) pts.put(more.get(index))
        }
        return first
    }

    private fun openSocket() {
        socket = api.openInkSocket(path, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                Trace.event("ink-room", "open")
                webSocket.send(JSONObject().put("op", "hello").put("seq", seq).toString())
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                take(text)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                Trace.event("ink-room", "fail ${t.javaClass.simpleName} code=${response?.code ?: 0} ${t.message.orEmpty().take(60)}")
                socket = null
                openEvents()
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                socket = null
                if (!closed && !fellBack.get()) openEvents()
            }
        })
    }

    private fun openEvents() {
        if (closed || !fellBack.compareAndSet(false, true)) return
        ready = false
        Thread({
            while (!closed) {
                val call = api.openEvents("$path&seq=$seq")
                events = call
                try {
                    call.execute().use { response ->
                        if (!response.isSuccessful) return@use
                        val reader = response.body?.charStream()?.buffered() ?: return@use
                        while (!closed) {
                            val line = reader.readLine() ?: break
                            if (!line.startsWith("data:")) continue
                            take(line.removePrefix("data:").trim())
                        }
                    }
                } catch (error: Exception) {
                    Trace.event("ink-room", "sse-err ${error.javaClass.simpleName}")
                }
                if (closed) break
                val wait = retryWait
                retryWait = (wait * 2).coerceAtMost(15_000L)
                try {
                    Thread.sleep(wait)
                } catch (_: InterruptedException) {
                    break
                }
                if (closed) break
                ready = false
                fellBack.set(false)
                try {
                    openSocket()
                } catch (error: Exception) {
                    Trace.event("ink-room", "socket-err ${error.javaClass.simpleName}")
                    socket = null
                    openEvents()
                }
                break
            }
        }, "ink-events").apply { isDaemon = true }.start()
    }

    private fun take(raw: String) {
        val msg = runCatching { JSONObject(raw) }.getOrNull() ?: return
        val op = msg.optString("op")
        val next = msg.optInt("seq", 0)
        if (next > seq) seq = next
        if (op != "points") {
            Trace.event("ink-room", "recv op=$op id=${msg.optString("id")} pts=${msg.optJSONArray("pts")?.length() ?: 0} seq=$seq")
        }
        if (op == "hello") {
            conn = msg.optString("conn")
            ready = true
            retryWait = 1000L
        }
        if (op == "ack") clearAck(msg.optString("id"))
        handler.post {
            if (closed) return@post
            try {
                onMessage(msg)
            } catch (error: Exception) {
                Trace.event("ink-room", "apply-err op=$op ${error.javaClass.simpleName}")
            }
        }
    }

    private fun clearAck(id: String) {
        if (id.isBlank()) return
        val task = synchronized(lock) { pending.remove(id) } ?: return
        handler.removeCallbacks(task)
    }

    private companion object {
        const val POINT_BATCH = 48
    }
}
