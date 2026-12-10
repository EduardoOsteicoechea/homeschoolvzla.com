package com.homeschoolvzla.shell

import okhttp3.Call
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.Dns
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.InetAddress
import java.net.UnknownHostException
import java.util.concurrent.TimeUnit

object ShellConfig {
    const val BASE_URL = "https://homeschoolvzla.com"
    const val FALLBACK_IP = "69.57.161.77"
}

// TLS still checks the certificate against the host name, so a remembered or fallback address is only a route.
object ShellDns : Dns {
    @Volatile
    private var last: List<InetAddress> = emptyList()

    override fun lookup(hostname: String): List<InetAddress> {
        try {
            val found = Dns.SYSTEM.lookup(hostname)
            if (hostname == BASE_HOST && found.isNotEmpty()) last = found
            return found
        } catch (error: UnknownHostException) {
            if (hostname != BASE_HOST) throw error
            val known = last
            if (known.isNotEmpty()) return known
            return listOf(InetAddress.getByName(ShellConfig.FALLBACK_IP))
        }
    }

    private val BASE_HOST = ShellConfig.BASE_URL.toHttpUrl().host
}

class PersistentCookieJar(private val file: File) : CookieJar {
    private val cookies = mutableListOf<Cookie>()

    init {
        load()
    }

    override fun saveFromResponse(url: HttpUrl, newCookies: List<Cookie>) {
        synchronized(this) {
            for (cookie in newCookies) {
                cookies.removeAll { it.name == cookie.name && it.domain == cookie.domain && it.path == cookie.path }
                cookies.add(cookie)
            }
            persist()
        }
    }

    override fun loadForRequest(url: HttpUrl): List<Cookie> {
        synchronized(this) {
            val now = System.currentTimeMillis()
            cookies.removeAll { it.expiresAt < now }
            return cookies.filter { it.matches(url) }
        }
    }

    private fun load() {
        val text = runCatching { if (file.isFile) file.readText(Charsets.UTF_8) else return }.getOrNull() ?: return
        val array = runCatching { JSONArray(text) }.getOrNull() ?: return
        for (i in 0 until array.length()) {
            val obj = array.optJSONObject(i) ?: continue
            val cookie = runCatching { cookieFrom(obj) }.getOrNull() ?: continue
            cookies.add(cookie)
        }
    }

    fun clear() {
        synchronized(this) {
            cookies.clear()
            if (file.exists()) file.delete()
        }
    }

    private fun persist() {
        val array = JSONArray()
        for (cookie in cookies) {
            array.put(
                JSONObject()
                    .put("name", cookie.name)
                    .put("value", cookie.value)
                    .put("domain", cookie.domain)
                    .put("path", cookie.path)
                    .put("secure", cookie.secure)
                    .put("httpOnly", cookie.httpOnly)
                    .put("hostOnly", cookie.hostOnly)
                    .put("expiresAt", cookie.expiresAt.toString()),
            )
        }
        file.parentFile?.mkdirs()
        file.writeText(array.toString(), Charsets.UTF_8)
    }

    private fun cookieFrom(obj: JSONObject): Cookie {
        val builder = Cookie.Builder()
            .name(obj.getString("name"))
            .value(obj.getString("value"))
            .path(obj.optString("path", "/"))
            .expiresAt(expiresAt(obj))
        val domain = obj.getString("domain")
        if (obj.optBoolean("hostOnly", true)) builder.hostOnlyDomain(domain) else builder.domain(domain)
        if (obj.optBoolean("secure", true)) builder.secure()
        if (obj.optBoolean("httpOnly", true)) builder.httpOnly()
        return builder.build()
    }

    private fun expiresAt(obj: JSONObject): Long {
        return when (val value = obj.opt("expiresAt")) {
            is Number -> value.toLong()
            is String -> value.toLongOrNull() ?: Long.MAX_VALUE
            else -> Long.MAX_VALUE
        }
    }
}

class ShellApi(filesDir: File) {
    private val base = ShellConfig.BASE_URL.toHttpUrl().also { url ->
        check(url.isHttps) { "La dirección base tiene que ser https." }
    }
    private val jsonType = "application/json; charset=utf-8".toMediaType()
    private val bytesType = "application/octet-stream".toMediaType()
    private val jar = PersistentCookieJar(File(filesDir, "session/cookies.json"))
    private val bare = OkHttpClient.Builder()
        .cookieJar(jar)
        .dns(ShellDns)
        .connectTimeout(20, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .writeTimeout(60, TimeUnit.SECONDS)
        .followRedirects(false)
        .followSslRedirects(false)
        .retryOnConnectionFailure(true)
        .build()
    private val refreshLock = Any()

    @Volatile
    private var refreshedAt = 0L

    @Volatile
    private var refreshFailedAt = 0L

    // True once the server rejected the refresh cookie; offline failures never set it.
    @Volatile
    var sessionLost = false
        private set

    @Volatile
    var onSessionLost: (() -> Unit)? = null

    // The access cookie lives 15 minutes; without this every call after that fails with 401 until the app restarts.
    private val client = bare.newBuilder()
        .addInterceptor { chain ->
            val request = chain.request()
            val response = chain.proceed(request)
            if (response.code != 401 || request.url.encodedPath.startsWith("/api/auth/")) return@addInterceptor response
            if (!refreshShared() || request.header("Upgrade") != null) return@addInterceptor response
            response.close()
            chain.proceed(request)
        }
        .build()
    private val logClient = client.newBuilder()
        .connectTimeout(5, TimeUnit.SECONDS)
        .readTimeout(8, TimeUnit.SECONDS)
        .writeTimeout(8, TimeUnit.SECONDS)
        .build()
    private val csrfLock = Any()
    private var csrfCache: String? = null

    fun openInkSocket(pathAndQuery: String, listener: WebSocketListener): WebSocket {
        val http = url(pathAndQuery)
        val request = Request.Builder()
            .url(http)
            .header("Origin", ShellConfig.BASE_URL)
            .build()
        val sockets = client.newBuilder()
            .readTimeout(0, TimeUnit.MILLISECONDS)
            .pingInterval(20, TimeUnit.SECONDS)
            .build()
        return sockets.newWebSocket(request, listener)
    }

    fun postInk(pathAndQuery: String, body: String): Boolean {
        val request = Request.Builder()
            .url(url(pathAndQuery))
            .header("Origin", ShellConfig.BASE_URL)
            .header("Content-Type", "application/json")
            .post(body.toRequestBody(jsonType))
            .build()
        return try {
            client.newCall(request).execute().use { response ->
                if (!response.isSuccessful) Trace.event("ink-room", "post ${response.code} b=${body.length}")
                response.isSuccessful
            }
        } catch (error: Exception) {
            Trace.event("ink-room", "post-err ${error.javaClass.simpleName}")
            false
        }
    }

    fun openEvents(pathAndQuery: String): Call {
        val request = Request.Builder()
            .url(url(pathAndQuery))
            .header("Accept", "text/event-stream")
            .header("Origin", ShellConfig.BASE_URL)
            .get()
            .build()
        return client.newBuilder().readTimeout(0, TimeUnit.MILLISECONDS).build().newCall(request)
    }

    fun healthOk(): Boolean {
        val call = getCall("/api/health")
        return call.ok
    }

    fun get(path: String): HttpResult = getCall(path)

    fun getQuery(path: String, query: Map<String, String>): HttpResult {
        val builder = base.newBuilder()
        for (part in path.trim('/').split('/')) {
            if (part.isNotEmpty()) builder.addPathSegment(part)
        }
        for ((key, value) in query) builder.addQueryParameter(key, value)
        val request = Request.Builder()
            .url(builder.build())
            .header("Accept", "application/json")
            .header("Origin", ShellConfig.BASE_URL)
            .get()
            .build()
        return execute(request)
    }

    fun getBytes(path: String, query: Map<String, String>): ByteArray? {
        val builder = base.newBuilder()
        for (part in path.trim('/').split('/')) {
            if (part.isNotEmpty()) builder.addPathSegment(part)
        }
        for ((key, value) in query) builder.addQueryParameter(key, value)
        val request = Request.Builder()
            .url(builder.build())
            .header("Accept", "*/*")
            .header("Origin", ShellConfig.BASE_URL)
            .get()
            .build()
        return try {
            client.newCall(request).execute().use { response ->
                if (!response.isSuccessful) null else response.body?.bytes()
            }
        } catch (_: Exception) {
            null
        }
    }

    fun putJson(path: String, json: String, csrf: String): HttpResult {
        val request = Request.Builder()
            .url(url(path))
            .header("Origin", ShellConfig.BASE_URL)
            .header("Referer", ShellConfig.BASE_URL + "/")
            .header("X-CSRF-Token", csrf)
            .header("Accept", "application/json")
            .put(json.toRequestBody(jsonType))
            .build()
        return execute(request)
    }

    fun postLog(line: String): Boolean {
        val text = line.trim().take(400)
        if (text.isEmpty()) return false
        val body = JSONObject().put("lines", JSONArray().put(text)).toString()
        for (attempt in 0..1) {
            val csrf = csrfForLog(force = attempt > 0) ?: return false
            val request = Request.Builder()
                .url(url("/api/android/logs"))
                .header("Origin", ShellConfig.BASE_URL)
                .header("Referer", ShellConfig.BASE_URL + "/")
                .header("X-CSRF-Token", csrf)
                .header("Accept", "application/json")
                .post(body.toRequestBody(jsonType))
                .build()
            val code = try {
                logClient.newCall(request).execute().use { it.code }
            } catch (_: Exception) {
                return false
            }
            if (code in 200..299) return true
            if (code == 401 || code == 403) {
                synchronized(csrfLock) { csrfCache = null }
                continue
            }
            return false
        }
        return false
    }

    private fun csrfForLog(force: Boolean): String? {
        if (!force) {
            synchronized(csrfLock) { csrfCache?.let { return it } }
        }
        val request = Request.Builder()
            .url(url("/api/auth/csrf"))
            .header("Accept", "application/json")
            .header("Origin", ShellConfig.BASE_URL)
            .get()
            .build()
        val token = try {
            logClient.newCall(request).execute().use { response ->
                if (!response.isSuccessful) return null
                runCatching { JSONObject(response.body?.string().orEmpty()).optString("csrf") }.getOrNull()
            }
        } catch (_: Exception) {
            null
        }
        if (token.isNullOrBlank()) return null
        synchronized(csrfLock) { csrfCache = token }
        return token
    }

    fun postJson(path: String, json: String, csrf: String): HttpResult {
        val request = Request.Builder()
            .url(url(path))
            .header("Origin", ShellConfig.BASE_URL)
            .header("Referer", ShellConfig.BASE_URL + "/")
            .header("X-CSRF-Token", csrf)
            .header("Accept", "application/json")
            .post(json.toRequestBody(jsonType))
            .build()
        return execute(request)
    }

    fun postMultipart(path: String, csrf: String, body: MultipartBody): HttpResult {
        val request = Request.Builder()
            .url(url(path))
            .header("Origin", ShellConfig.BASE_URL)
            .header("Referer", ShellConfig.BASE_URL + "/")
            .header("X-CSRF-Token", csrf)
            .header("Accept", "application/json")
            .post(body)
            .build()
        return execute(request)
    }

    fun refresh(): Boolean = refreshShared()

    // One refresh at a time: the server revokes the whole session when a rotated refresh token is reused.
    private fun refreshShared(): Boolean {
        val asked = System.currentTimeMillis()
        synchronized(refreshLock) {
            if (refreshedAt >= asked - 10_000L) return true
            if (refreshFailedAt >= asked - 30_000L) return false
            val code = try {
                val token = bare.newCall(
                    Request.Builder().url(url("/api/auth/csrf")).header("Accept", "application/json")
                        .header("Origin", ShellConfig.BASE_URL).get().build(),
                ).execute().use { response ->
                    if (!response.isSuccessful) null
                    else runCatching { JSONObject(response.body?.string().orEmpty()).optString("csrf") }.getOrNull()
                }
                if (token.isNullOrBlank()) {
                    0
                } else {
                    bare.newCall(
                        Request.Builder().url(url("/api/auth/refresh"))
                            .header("Origin", ShellConfig.BASE_URL)
                            .header("Referer", ShellConfig.BASE_URL + "/")
                            .header("X-CSRF-Token", token)
                            .header("Accept", "application/json")
                            .post("{}".toRequestBody(jsonType)).build(),
                    ).execute().use { it.code }
                }
            } catch (_: Exception) {
                0
            }
            val ok = code in 200..299 || code == 409
            Trace.event("session", "refresh code=$code")
            if (ok) {
                refreshedAt = System.currentTimeMillis()
                sessionLost = false
                synchronized(csrfLock) { csrfCache = null }
            } else {
                refreshFailedAt = System.currentTimeMillis()
            }
            if (code == 401 && !sessionLost) {
                sessionLost = true
                onSessionLost?.invoke()
            }
            return ok
        }
    }

    fun clearSession() {
        jar.clear()
    }

    fun sessionBack() {
        sessionLost = false
        refreshFailedAt = 0L
    }

    fun csrfToken(): String? {
        val result = get("/api/auth/csrf")
        if (!result.ok) return null
        return runCatching { JSONObject(result.body).optString("csrf") }.getOrNull()?.takeIf { it.isNotBlank() }
    }

    fun replay(store: LocalStore, job: JSONObject): Int {
        val method = job.optString("method").uppercase()
        val httpPath = job.optString("path")
        val localPath = job.optString("localPath")
        if (method !in setOf("PUT", "POST", "PATCH", "DELETE", "GET")) return 400
        if (!httpPath.startsWith("/") || httpPath.startsWith("//") || httpPath.contains("://")) return 400
        var bytes = store.readBytes(localPath) ?: return 410
        if (httpPath == "/api/eoschool/curriculum/homework/answer") {
            val doc = runCatching { JSONObject(bytes.toString(Charsets.UTF_8)) }.getOrNull()
            if (doc != null && !doc.has("merge")) bytes = doc.put("merge", true).toString().toByteArray(Charsets.UTF_8)
        }
        val csrf = if (method == "GET") null else csrfToken()
        if (csrf.isNullOrBlank() && method != "GET") return 0
        val builder = Request.Builder()
            .url(url(httpPath))
            .header("Origin", ShellConfig.BASE_URL)
            .header("Referer", ShellConfig.BASE_URL + "/")
            .header("Accept", "application/json")
        if (!csrf.isNullOrBlank()) builder.header("X-CSRF-Token", csrf)
        val kind = job.optString("kind")
        if (kind == "photo") {
            val multipart = MultipartBody.Builder()
                .setType(MultipartBody.FORM)
                .addFormDataPart("studentKey", job.optString("studentKey"))
                .addFormDataPart("dayId", job.optString("dayId"))
                .addFormDataPart("sectionId", job.optString("sectionId"))
                .addFormDataPart("photo", "photo.webp", bytes.toRequestBody("image/webp".toMediaType()))
                .build()
            return execute(builder.post(multipart).build()).code
        }
        val type = if (kind == "doc") jsonType else bytesType
        val request = when (method) {
            "GET" -> builder.get().build()
            "DELETE" -> builder.delete().build()
            "PUT" -> builder.put(bytes.toRequestBody(type)).build()
            "PATCH" -> builder.patch(bytes.toRequestBody(type)).build()
            else -> builder.post(bytes.toRequestBody(type)).build()
        }
        return execute(request).code
    }

    private fun getCall(path: String): HttpResult {
        val request = Request.Builder()
            .url(url(path))
            .header("Accept", "application/json")
            .header("Origin", ShellConfig.BASE_URL)
            .get()
            .build()
        return execute(request)
    }

    private fun execute(request: Request): HttpResult {
        val started = System.currentTimeMillis()
        return try {
            client.newCall(request).execute().use { response ->
                val result = resultOf(response)
                logCall(request, result.code, result.body.length, System.currentTimeMillis() - started)
                result
            }
        } catch (err: Exception) {
            logCall(request, 0, 0, System.currentTimeMillis() - started)
            Trace.event("http-err", "${request.method} ${request.url.encodedPath} ${err.javaClass.simpleName}")
            HttpResult(0, "")
        }
    }

    private fun logCall(request: Request, code: Int, bytes: Int, ms: Long) {
        val path = request.url.encodedPath
        if (path == "/health" || path == "/api/health" || path == "/api/android/logs") return
        val day = request.url.queryParameter("planDay").orEmpty()
        val section = request.url.queryParameter("section").orEmpty()
        val id = request.url.queryParameter("id").orEmpty()
        Trace.event("http", "${request.method} $path $code b=$bytes ms=$ms d=$day s=$section id=$id")
    }

    private fun resultOf(response: Response): HttpResult {
        val body = response.body?.string().orEmpty()
        return HttpResult(response.code, body)
    }

    private fun url(pathAndQuery: String): HttpUrl {
        val raw = pathAndQuery.trim()
        if (!raw.startsWith("/") || raw.startsWith("//") || raw.contains("://")) {
            throw IllegalArgumentException("ruta")
        }
        return (ShellConfig.BASE_URL.trimEnd('/') + raw).toHttpUrl()
    }
}

data class HttpResult(val code: Int, val body: String) {
    val ok: Boolean get() = code in 200..299
}

class UploadQueue(private val store: LocalStore, private val api: ShellApi) {
    private val lock = Any()

    @Volatile
    private var offlineNoted = false

    fun run(): QueueReport = synchronized(lock) { runLocked() }

    private fun runLocked(): QueueReport {
        val waiting = store.queueFiles()
        if (waiting.isEmpty()) return QueueReport(online = true, sent = 0, failed = 0, pending = 0)
        if (!api.healthOk()) {
            if (!offlineNoted) Trace.event("queue-run", "offline pending=${waiting.size}")
            offlineNoted = true
            return QueueReport(online = false, sent = 0, failed = 0, pending = waiting.size)
        }
        offlineNoted = false
        // Jobs are named in write order, so the last one per target carries the newest local file.
        val newest = LinkedHashMap<String, Pair<java.io.File, JSONObject>>()
        var dropped = 0
        for (file in waiting) {
            val job = runCatching { JSONObject(file.readText(Charsets.UTF_8)) }.getOrNull()
            if (job == null) {
                if (file.delete()) dropped += 1
                continue
            }
            val target = job.optString("method") + " " + job.optString("path") + " " + job.optString("localPath")
            val older = newest.remove(target)
            if (older != null && job.optString("kind") != "photo" && older.first.delete()) dropped += 1
            else if (older != null) newest[older.first.name] = older
            newest[target] = file to job
        }
        var sent = 0
        var failed = 0
        for ((file, job) in newest.values) {
            val code = runCatching { api.replay(store, job) }.getOrDefault(0)
            val done = code in 200..299
            val dead = code == 400 || code == 404 || code == 409 || code == 410 || code == 413 || code == 422
            if (done || dead) {
                file.delete()
                if (done) sent += 1 else dropped += 1
            } else {
                failed += 1
            }
            Trace.event("queue-job", "code=$code ${job.optString("method")} ${job.optString("path").take(60)}")
            if (code == 0) break
        }
        Trace.event("queue-run", "sent=$sent failed=$failed dropped=$dropped")
        return QueueReport(online = true, sent = sent, failed = failed, pending = store.queueFiles().size)
    }
}

data class QueueReport(val online: Boolean, val sent: Int, val failed: Int, val pending: Int)
