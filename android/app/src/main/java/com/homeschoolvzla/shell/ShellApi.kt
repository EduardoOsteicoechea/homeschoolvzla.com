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
    private val client = OkHttpClient.Builder()
        .cookieJar(jar)
        .dns(ShellDns)
        .connectTimeout(20, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .writeTimeout(60, TimeUnit.SECONDS)
        .followRedirects(false)
        .followSslRedirects(false)
        .retryOnConnectionFailure(true)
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
                Trace.event("ink-room", "post ${response.code} b=${body.length}")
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
        val token = csrfToken() ?: return null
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

    fun refresh(): Boolean {
        val csrf = csrfToken() ?: return false
        return postJson("/api/auth/refresh", "{}", csrf).ok
    }

    fun clearSession() {
        jar.clear()
    }

    fun csrfToken(): String? {
        val result = get("/api/auth/csrf")
        if (!result.ok) return null
        return runCatching { JSONObject(result.body).optString("csrf") }.getOrNull()?.takeIf { it.isNotBlank() }
    }

    fun replay(store: LocalStore, queueFile: File): Boolean {
        val job = runCatching { JSONObject(queueFile.readText(Charsets.UTF_8)) }.getOrNull() ?: return false
        val method = job.optString("method").uppercase()
        val httpPath = job.optString("path")
        val localPath = job.optString("localPath")
        if (method !in setOf("PUT", "POST", "PATCH", "DELETE", "GET")) return false
        if (!httpPath.startsWith("/") || httpPath.startsWith("//") || httpPath.contains("://")) return false
        val bytes = store.readBytes(localPath) ?: return false
        val csrf = if (method == "GET") null else csrfToken()
        if (csrf.isNullOrBlank() && method != "GET") return false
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
            return execute(builder.post(multipart).build()).ok
        }
        val type = if (kind == "doc") jsonType else bytesType
        val request = when (method) {
            "GET" -> builder.get().build()
            "DELETE" -> builder.delete().build()
            "PUT" -> builder.put(bytes.toRequestBody(type)).build()
            "PATCH" -> builder.patch(bytes.toRequestBody(type)).build()
            else -> builder.post(bytes.toRequestBody(type)).build()
        }
        return execute(request).ok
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
    fun run(): QueueReport {
        val waiting = store.queueFiles()
        if (!api.healthOk()) {
            Trace.event("queue-run", "offline pending=${waiting.size}")
            return QueueReport(online = false, sent = 0, failed = 0, pending = waiting.size)
        }
        var sent = 0
        var failed = 0
        for (file in waiting) {
            val ok = runCatching { api.replay(store, file) }.getOrDefault(false)
            if (ok) {
                if (file.delete()) sent += 1 else failed += 1
            } else {
                failed += 1
            }
            Trace.event("queue-job", "ok=$ok left=${waiting.size - sent}")
        }
        Trace.event("queue-run", "sent=$sent failed=$failed")
        return QueueReport(online = true, sent = sent, failed = failed, pending = failed)
    }
}

data class QueueReport(val online: Boolean, val sent: Int, val failed: Int, val pending: Int)
