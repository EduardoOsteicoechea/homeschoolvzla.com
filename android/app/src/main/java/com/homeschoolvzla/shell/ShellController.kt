package com.homeschoolvzla.shell

import android.content.Context
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

data class RegionReading(
    val key: String,
    val prompt: String,
    val answer: String,
    val correct: Boolean,
    val narration: String,
    val score: Int,
    val image: String,
    val steps: String = "",
    val cuento: String = "",
)

class ShellController(
    private val store: LocalStore,
    private val api: ShellApi,
    private val sheets: SheetStore,
    private val queue: UploadQueue,
) {
    fun readPack(): PackView {
        val text = store.readText("ui/pack.json") ?: return PackView(null, missing = true)
        return try {
            PackView(UiPack.parse(text).root, missing = false)
        } catch (_: PackParseException) {
            PackView(null, missing = true)
        }
    }

    fun login(email: String, password: String): LoginResult {
        if (email.isBlank() || password.isEmpty()) return LoginResult.Fail(Copy.LOGIN_BLANK)
        val token = api.csrfToken() ?: return LoginResult.Fail(Copy.LOGIN_FAIL)
        val body = JSONObject().put("email", email.trim()).put("password", password).toString()
        val posted = api.postJson("/api/auth/login", body, token)
        if (!posted.ok) return LoginResult.Fail(Copy.LOGIN_FAIL)
        val live = currentProfile() ?: return LoginResult.Fail(Copy.LOGIN_FAIL)
        api.sessionBack()
        val pull = pullCopies()
        return sessionFrom(live, pull.partial, offline = false) ?: LoginResult.Fail(Copy.LOGIN_FAIL)
    }

    fun peekSaved(): LoginResult? = savedSession()

    fun queuedUploads(): Int = store.queueFiles().size

    fun deepSeekBalance(): String {
        val result = api.get("/api/eoschool/curriculum/homework/deepseek-balance")
        if (!result.ok) return "—"
        val obj = runCatching { JSONObject(result.body) }.getOrNull() ?: return "—"
        val total = obj.optString("total").trim()
        if (total.isEmpty()) return "—"
        return listOf(total, obj.optString("currency").trim()).filter { it.isNotEmpty() }.joinToString(" ")
    }

    fun restoreSession(): LoginResult? {
        val live = currentProfile()
        if (live != null) {
            val pull = pullCopies()
            return sessionFrom(live, pull.partial, offline = false)
        }
        if (api.sessionLost) {
            forgetSession()
            return null
        }
        return savedSession()
    }

    // Keeps local ink and the upload queue; only the saved profile goes, so the app asks for the password.
    fun forgetSession() {
        store.delete("docs/users/session.json")
    }

    fun logout() {
        val csrf = api.csrfToken()
        if (csrf != null) api.postJson("/api/auth/logout", "{}", csrf)
        api.clearSession()
        store.delete("docs/users/session.json")
    }

    private fun currentProfile(): String? {
        val me = api.get("/api/auth/me")
        if (me.ok) {
            store.importText("docs/users/session.json", me.body)
            return me.body
        }
        if (me.code != 401) return null
        if (!api.refresh()) return null
        val again = api.get("/api/auth/me")
        if (!again.ok) return null
        store.importText("docs/users/session.json", again.body)
        return again.body
    }

    private fun savedSession(): LoginResult? {
        val raw = store.readText("docs/users/session.json") ?: return null
        return sessionFrom(raw, partial = false, offline = true)
    }

    private fun sessionFrom(raw: String, partial: Boolean, offline: Boolean): LoginResult? {
        val obj = runCatching { JSONObject(raw) }.getOrNull() ?: return null
        val role = obj.optString("role")
        if (role.isBlank()) return null
        return LoginResult.Session(role, obj.optString("email"), partial, offline)
    }

    fun refreshPack(): PackRefresh {
        val current = readPack()
        if (!api.healthOk()) {
            return PackRefresh(current.root, current.missing, Copy.PACK_KEPT)
        }
        val response = api.get("/api/android/ui")
        if (!response.ok) {
            val notice = if (current.missing) Copy.NO_PACK else Copy.PACK_FAIL
            return PackRefresh(current.root, current.missing, notice)
        }
        return try {
            val envelope = JSONObject(response.body)
            val remoteVersion = UiPack.versionOf(envelope)
            val document = envelope.getJSONObject("document")
            val docVersion = UiPack.versionOf(document)
            val comparable = remoteVersion.ifBlank { docVersion }
            val savedVersion = store.readText("ui/pack.json")?.let { UiPack.savedVersion(it) }
            val normalized = JSONObject()
                .put("version", comparable)
                .put("root", document.getJSONObject("root"))
            val parsed = try {
                UiPack.parse(normalized.toString())
            } catch (_: PackParseException) {
                val notice = if (current.missing) Copy.NO_PACK else Copy.PACK_INVALID
                return PackRefresh(current.root, current.missing, notice)
            }
            val same = comparable.isNotBlank() && savedVersion == comparable && current.root != null
            if (same) return PackRefresh(current.root, missing = false, Copy.PACK_SAME)
            store.importText("ui/pack.json", normalized.toString())
            PackRefresh(parsed.root, missing = false, Copy.PACK_UPDATED)
        } catch (_: Exception) {
            val notice = if (current.missing) Copy.NO_PACK else Copy.PACK_FAIL
            PackRefresh(current.root, current.missing, notice)
        }
    }

    fun guardar(fields: Map<String, String>): String {
        return try {
            val obj = JSONObject()
            for ((key, value) in fields) {
                if (key.isNotBlank()) obj.put(key, value)
            }
            store.writeDoc("form", "values", obj.toString())
            Copy.SAVED
        } catch (_: Exception) {
            Copy.SAVE_FAIL
        }
    }

    fun abrir(student: String?, day: String?, section: String?): HojaResult {
        if (student.isNullOrBlank() || day.isNullOrBlank() || section.isNullOrBlank()) {
            return HojaResult.noop()
        }
        return try {
            if (!api.healthOk()) return localHoja(student, day, section, Copy.SHEET_LOCAL, Copy.SHEET_MISSING)
            val response = api.getQuery(
                "/api/eoschool/curriculum/homework",
                mapOf("studentKey" to student, "planDay" to day, "section" to section),
            )
            if (!response.ok) return localHoja(student, day, section, Copy.SHEET_LOCAL, Copy.SHEET_FAIL)
            val written = sheets.importHomework(student, day, section, response.body)
            val files = written.ifEmpty { sheets.localBackgrounds(student, day, section) }
            HojaResult(
                backgrounds = files,
                notice = Copy.SHEET_SAVED,
                pdfReady = sheets.pageFile(student, day, section).isFile,
                student = student,
                day = day,
                section = section,
            )
        } catch (_: Exception) {
            HojaResult(emptyList(), Copy.SHEET_FAIL, pdfReady = false, student = student, day = day, section = section)
        }
    }

    fun openPdf(context: Context, student: String, day: String, section: String): PdfOpen {
        return sheets.openPdf(context, student, day, section)
    }

    fun loadComparison(area: String): ComparisonLoad {
        val safe = runCatching { LocalStore.safeSegment(area) }.getOrNull()
            ?: return ComparisonLoad(null, "No se pudo abrir esa materia.")
        val path = "docs/comparison/$safe.json"
        val remote = runCatching {
            api.getQuery("/api/eoschool/curriculum/comparison", mapOf("area" to area))
        }.getOrNull()
        if (remote != null && remote.ok) {
            val parsed = ComparisonJson.parse(remote.body)
            if (parsed != null) {
                store.importText(path, remote.body)
                return ComparisonLoad(parsed, "")
            }
        }
        val cached = store.readText(path)?.let { ComparisonJson.parse(it) }
        if (cached != null) return ComparisonLoad(cached, "Sin respuesta del sitio. Se muestra la copia guardada.")
        return ComparisonLoad(null, "No se pudo cargar la comparación.")
    }

    fun fetch(path: String, query: Map<String, String>, local: String): String {
        val remote = runCatching {
            if (query.isEmpty()) api.get(path) else api.getQuery(path, query)
        }.getOrNull()
        if (remote != null && remote.ok && remote.body.isNotBlank()) {
            store.importText(local, remote.body)
            return remote.body
        }
        return store.readText(local).orEmpty()
    }

    fun fetchBytes(path: String, query: Map<String, String>, local: String): Boolean {
        val bytes = runCatching { api.getBytes(path, query) }.getOrNull()
        if (bytes != null && bytes.isNotEmpty()) {
            store.importBytes(local, bytes)
            return true
        }
        return store.readBytes(local) != null
    }

    fun queueBody(method: String, httpPath: String, local: String, body: String) {
        store.importText(local, body)
        store.queueJob(
            JSONObject()
                .put("kind", "doc")
                .put("method", method)
                .put("path", httpPath)
                .put("localPath", local),
        )
    }

    fun queuePhoto(local: String, bytes: ByteArray, student: String, day: String, section: String) {
        store.importBytes(local, bytes)
        val dayId = if (day.startsWith("d")) day else "d$day"
        store.queueJob(
            JSONObject()
                .put("kind", "photo")
                .put("method", "POST")
                .put("path", "/api/eoschool/curriculum/activities/photo")
                .put("localPath", local)
                .put("studentKey", student)
                .put("dayId", dayId)
                .put("sectionId", section),
        )
    }

    fun localInk(student: String, day: String, section: String): Boolean {
        return sheets.hasLocalInk(student, day, section)
    }

    fun refreshBackground(student: String, day: String, section: String): Boolean {
        val remote = runCatching {
            api.getQuery(
                "/api/eoschool/curriculum/homework",
                mapOf("studentKey" to student, "planDay" to day, "section" to section),
            )
        }.getOrNull() ?: return false
        if (!remote.ok) return false
        sheets.importBackground(student, day, section, remote.body)
        return true
    }

    fun downloadHomework(student: String, day: String, section: String): String {
        val remote = runCatching {
            api.getQuery(
                "/api/eoschool/curriculum/homework",
                mapOf("studentKey" to student, "planDay" to day, "section" to section),
            )
        }.getOrNull()
        Trace.event("download", "d=$day s=$section code=${remote?.code ?: 0} b=${remote?.body?.length ?: 0}")
        if (remote != null && remote.ok) {
            val saved = try {
                sheets.importHomework(student, day, section, remote.body)
            } catch (err: Throwable) {
                Trace.event("import-err", "d=$day s=$section ${err.javaClass.simpleName}")
                null
            }
            return if (saved != null) "Clase guardada en el teléfono." else "No se pudo guardar la clase en el teléfono."
        }
        val id = "${LocalStore.safeSegment(student)}_${LocalStore.safeSegment(day)}_${LocalStore.safeSegment(section)}"
        val cached = store.readText(store.docPath("homework_view", id)) ?: return "No se pudo descargar la clase."
        if (sheets.localBackgrounds(student, day, section).isEmpty()) {
            runCatching { sheets.importHomework(student, day, section, cached) }
        }
        return "Sin red. Se muestra la copia."
    }

    fun refreshUnits(student: String, day: String, section: String): Boolean {
        if (day != "49") return false
        val remote = runCatching {
            api.getQuery(
                "/api/eoschool/curriculum/homework/units",
                mapOf("studentKey" to student, "planDay" to day, "section" to section),
            )
        }.getOrNull() ?: return false
        if (!remote.ok) return false
        val rows = JSONObject(remote.body).optJSONArray("units") ?: return false
        var changed = false
        for (i in 0 until rows.length()) {
            val row = rows.optJSONObject(i) ?: continue
            val id = row.optString("id")
            val rev = row.optInt("rev")
            val sheet = row.optInt("sheet")
            if (id.isEmpty() || rev <= sheets.localUnitRev(student, day, section, id)) continue
            val one = runCatching {
                api.getQuery(
                    "/api/eoschool/curriculum/homework/unit",
                    mapOf("studentKey" to student, "planDay" to day, "section" to section, "id" to id),
                )
            }.getOrNull() ?: continue
            if (!one.ok) continue
            val svg = JSONObject(one.body).optString("svg")
            if (svg.isBlank()) continue
            sheets.replaceUnit(student, day, section, id, sheet, rev, svg)
            changed = true
        }
        return changed
    }

    fun activityQuestions(student: String, day: String, section: String): List<ActivityQuestion> {
        return sheets.activityQuestions(student, day, section)
    }

    fun criteria(): String {
        val res = api.get("/api/eoschool/curriculum/review-criteria?grade=3er-grado")
        return if (res.ok) res.body else ""
    }

    fun putCriteria(json: String): String {
        val csrf = api.csrfToken() ?: return ""
        val res = api.putJson("/api/eoschool/curriculum/review-criteria", json, csrf)
        return if (res.ok) res.body else ""
    }

    fun classCriteriaList(): String {
        val res = api.get("/api/eoschool/curriculum/review-class-criteria")
        return if (res.ok) res.body else ""
    }

    fun classCriteria(day: String, section: String): String {
        val res = api.get("/api/eoschool/curriculum/review-class-criteria?day=$day&section=$section")
        return if (res.ok) res.body else ""
    }

    fun putClassCriteria(day: String, section: String, lines: List<String>): String {
        val csrf = api.csrfToken() ?: return ""
        val number = day.toIntOrNull() ?: return ""
        val array = JSONArray()
        lines.map { it.trim() }.filter { it.isNotEmpty() }.forEach { array.put(it) }
        val body = JSONObject().put("day", number).put("section", section).put("lines", array).toString()
        val res = api.putJson("/api/eoschool/curriculum/review-class-criteria", body, csrf)
        return if (res.ok) res.body else ""
    }

    fun activitySheets(student: String, day: String, section: String): List<Int> {
        return sheets.activitySheets(student, day, section)
    }

    fun startClassReview(student: String, day: String, section: String, pages: List<ByteArray>): String? {
        val csrf = api.csrfToken() ?: return null
        val body = MultipartBody.Builder().setType(MultipartBody.FORM)
            .addFormDataPart("studentKey", student)
            .addFormDataPart("planDay", day)
            .addFormDataPart("section", section)
        pages.forEachIndexed { index, bytes ->
            body.addFormDataPart("images", "hoja-${index + 1}.png", bytes.toRequestBody("image/png".toMediaType()))
        }
        val res = api.postMultipart("/api/eoschool/curriculum/homework/review", csrf, body.build())
        if (!res.ok) return null
        val id = runCatching { JSONObject(res.body).optString("id") }.getOrNull().orEmpty()
        return id.ifBlank { null }
    }

    fun startRegionReview(
        student: String,
        day: String,
        section: String,
        page: String,
        region: String,
        png: ByteArray,
    ): String? {
        val csrf = api.csrfToken() ?: return null
        val body = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("studentKey", student)
            .addFormDataPart("planDay", day)
            .addFormDataPart("section", section)
            .addFormDataPart("page", page)
            .addFormDataPart("region", region)
            .addFormDataPart("image", "pregunta.png", png.toRequestBody("image/png".toMediaType()))
            .build()
        val res = api.postMultipart("/api/eoschool/curriculum/homework/review-region", csrf, body)
        if (!res.ok) return null
        val id = runCatching { JSONObject(res.body).optString("id") }.getOrNull().orEmpty()
        return id.ifBlank { null }
    }

    fun reviewStatus(id: String): JSONObject? {
        val res = api.get("/api/eoschool/curriculum/homework/review?id=$id")
        if (!res.ok) return null
        return runCatching { JSONObject(res.body) }.getOrNull()
    }

    fun cancelReview(id: String) {
        val csrf = api.csrfToken() ?: return
        api.postJson(
            "/api/eoschool/curriculum/homework/review-cancel",
            JSONObject().put("id", id).toString(),
            csrf,
        )
    }

    fun regionReading(obj: JSONObject, key: String): RegionReading {
        val correct = obj.optBoolean("correct")
        val score = if (obj.has("score")) obj.optInt("score") else if (correct) 100 else 0
        return RegionReading(
            key = key,
            prompt = obj.optString("prompt"),
            answer = obj.optString("answer"),
            correct = correct,
            narration = obj.optString("narration"),
            score = score,
            image = obj.optString("image"),
            steps = obj.optString("workflow"),
            cuento = obj.optString("cuento"),
        )
    }

    fun sheetCount(student: String, day: String, section: String): Int {
        return sheets.localBackgrounds(student, day, section).size.coerceAtLeast(1)
    }

    fun sheetIndexes(student: String, day: String, section: String): List<Int> {
        return sheets.sheetIndexes(student, day, section)
    }

    fun sheetKind(student: String, day: String, section: String, index: Int): String {
        return sheets.sheetKind(student, day, section, index)
    }

    fun sheetText(student: String, day: String, section: String, index: Int, ink: Boolean): String {
        val name = if (ink) "ink-$index.svg" else "background-$index.svg"
        val rel = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}/$name"
        return store.readText(rel).orEmpty()
    }

    fun inkFile(student: String, day: String, section: String, index: Int): File {
        val rel = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}/ink-$index.svg"
        return store.file(rel)
    }

    fun sendLogs(lines: List<String>): Boolean {
        var sent = false
        for (line in lines) {
            if (!api.postLog(line)) return sent
            sent = true
        }
        return sent
    }

    fun sendAnswer(student: String, day: Int, section: String, sheet: Int, id: String, svg: String, merge: Boolean = true): Boolean {
        val body = JSONObject()
            .put("studentKey", student)
            .put("planDay", day)
            .put("section", section)
            .put("sheet", sheet)
            .put("id", id)
            .put("svg", svg)
            .put("merge", merge)
            .toString()
        val local = "docs/answer_put/${LocalStore.safeSegment(student)}_${day}_${LocalStore.safeSegment(section)}_${LocalStore.safeSegment(id)}.json"
        val csrf = api.csrfToken()
        if (csrf != null && api.putJson("/api/eoschool/curriculum/homework/answer", body, csrf).ok) {
            return true
        }
        queueBody("PUT", "/api/eoschool/curriculum/homework/answer", local, body)
        queue.run()
        return false
    }

    fun fetchHoja(student: String, day: String, section: String): Pair<Int, String> {
        val res = api.getQuery(
            "/api/eoschool/curriculum/homework/answer",
            mapOf("studentKey" to student, "planDay" to day, "section" to section, "id" to "hoja"),
        )
        if (!res.ok) return 0 to ""
        val obj = runCatching { org.json.JSONObject(res.body) }.getOrNull() ?: return 0 to ""
        return obj.optInt("sheet") to obj.optString("svg")
    }

    fun fetchAnswer(student: String, day: String, section: String, id: String): String {
        val res = api.getQuery(
            "/api/eoschool/curriculum/homework/answer",
            mapOf("studentKey" to student, "planDay" to day, "section" to section, "id" to id),
        )
        if (!res.ok) return ""
        return runCatching { JSONObject(res.body).optString("svg") }.getOrDefault("")
    }

    fun fetchInkSnap(student: String, day: String, section: String, sheet: Int): String {
        val res = api.getQuery(
            "/api/eoschool/curriculum/homework/ink",
            mapOf(
                "studentKey" to student,
                "planDay" to day,
                "section" to section,
                "sheet" to sheet.toString(),
                "snap" to "1",
            ),
        )
        if (!res.ok) return ""
        return runCatching { org.json.JSONObject(res.body).optString("svg") }.getOrDefault("")
    }

    fun joinInk(
        student: String,
        day: String,
        section: String,
        sheet: Int,
        onMessage: (org.json.JSONObject) -> Unit,
        onMissed: () -> Unit,
    ): InkJoin {
        val path = "/api/eoschool/curriculum/homework/ink?studentKey=" +
            java.net.URLEncoder.encode(student, "UTF-8") +
            "&planDay=$day&section=" +
            java.net.URLEncoder.encode(section, "UTF-8") +
            "&sheet=$sheet"
        val join = InkJoin(api, path, onMessage, onMissed)
        join.start()
        return join
    }

    fun listenAnswers(student: String, day: String, section: String, onNote: (String, Int, Int) -> Unit): () -> Unit {
        val planDay = day.toIntOrNull() ?: return {}
        val stop = java.util.concurrent.atomic.AtomicBoolean(false)
        val current = java.util.concurrent.atomic.AtomicReference<okhttp3.Call>()
        val worker = Thread {
            val query = "/api/eoschool/curriculum/homework/units/events?studentKey=" +
                java.net.URLEncoder.encode(student, "UTF-8") +
                "&planDay=$planDay&section=" +
                java.net.URLEncoder.encode(section, "UTF-8")
            while (!stop.get()) {
                runCatching { queue.run() }
                val call = api.openEvents(query)
                current.set(call)
                try {
                    call.execute().use { response ->
                        if (!response.isSuccessful) return@use
                        val reader = response.body?.charStream()?.buffered() ?: return@use
                        while (!stop.get()) {
                            val line = reader.readLine() ?: break
                            if (!line.startsWith("data:")) continue
                            val note = runCatching { JSONObject(line.removePrefix("data:").trim()) }.getOrNull() ?: continue
                            if (note.optString("kind") != "answer") continue
                            val id = note.optString("unitId")
                            if (id.isBlank()) continue
                            onNote(id, note.optInt("sheet"), note.optInt("rev"))
                        }
                    }
                } catch (_: Exception) {
                }
                if (stop.get()) break
                try {
                    Thread.sleep(2000)
                } catch (_: InterruptedException) {
                    break
                }
            }
        }
        worker.isDaemon = true
        worker.name = "answer-events"
        worker.start()
        return {
            stop.set(true)
            current.get()?.cancel()
            worker.interrupt()
        }
    }

    fun encolar(): String {
        val report = queue.run()
        if (!report.online) return Copy.QUEUE_OFFLINE
        if (report.sent == 0 && report.failed == 0) return Copy.QUEUE_EMPTY
        if (report.failed > 0) return Copy.QUEUE_LEFT
        return Copy.QUEUE_DONE
    }

    fun saveImage(id: String, bytes: ByteArray) {
        sheets.saveImage(id, bytes)
    }

    private fun pullCopies(): Pull {
        var partial = false
        val me = api.get("/api/auth/me")
        if (!me.ok || !saveUser(me.body)) partial = true
        val students = api.get("/api/eoschool/curriculum/students")
        val keys = if (students.ok) {
            store.importText("docs/students/list.json", students.body)
            studentKeys(students.body)
        } else {
            partial = true
            emptyList()
        }
        val tutors = api.get("/api/eoschool/curriculum/tutors")
        if (tutors.ok) {
            store.importText("docs/eoschool_curriculum_tutor_assignments/list.json", tutors.body)
        } else {
            partial = true
        }
        for (key in keys) {
            val safe = runCatching { LocalStore.safeSegment(key) }.getOrNull()
            if (safe == null) {
                partial = true
                continue
            }
            val progress = api.getQuery(
                "/api/eoschool/curriculum/progress",
                mapOf("studentKey" to key),
            )
            if (!progress.ok) {
                partial = true
                continue
            }
            store.importText("docs/eoschool_curriculum_progress/$safe.json", progress.body)
        }
        return Pull(partial)
    }

    private fun saveUser(raw: String): Boolean {
        val obj = runCatching { JSONObject(raw) }.getOrNull() ?: return false
        val id = obj.optString("id").ifBlank { obj.optString("email") }
        val safe = runCatching { LocalStore.safeSegment(id) }.getOrNull() ?: return false
        store.importText("docs/users/$safe.json", raw)
        return true
    }

    private fun studentKeys(raw: String): List<String> {
        val obj = runCatching { JSONObject(raw) }.getOrNull() ?: return emptyList()
        val array = obj.optJSONArray("students") ?: return emptyList()
        val keys = mutableListOf<String>()
        for (index in 0 until array.length()) {
            val row = array.optJSONObject(index) ?: continue
            val key = row.optString("studentKey")
            if (key.isNotBlank()) keys.add(key)
        }
        return keys
    }

    private fun localHoja(student: String, day: String, section: String, whenFound: String, whenMissing: String): HojaResult {
        val files = runCatching { sheets.localBackgrounds(student, day, section) }.getOrDefault(emptyList())
        val pdf = runCatching { sheets.pageFile(student, day, section).isFile }.getOrDefault(false)
        return if (files.isEmpty() && !pdf) {
            HojaResult(emptyList(), whenMissing, pdfReady = false, student = student, day = day, section = section)
        } else {
            HojaResult(files, whenFound, pdfReady = pdf, student = student, day = day, section = section)
        }
    }

}

data class PackView(val root: UiNode?, val missing: Boolean)

data class PackRefresh(val root: UiNode?, val missing: Boolean, val notice: String)

sealed interface LoginResult {
    data class Fail(val notice: String) : LoginResult
    data class Session(val role: String, val email: String, val partial: Boolean, val offline: Boolean) : LoginResult
}

data class Pull(val partial: Boolean)

data class HojaResult(
    val backgrounds: List<File>,
    val notice: String?,
    val pdfReady: Boolean,
    val student: String?,
    val day: String?,
    val section: String?,
) {
    companion object {
        fun noop() = HojaResult(emptyList(), null, pdfReady = false, student = null, day = null, section = null)
    }
}
