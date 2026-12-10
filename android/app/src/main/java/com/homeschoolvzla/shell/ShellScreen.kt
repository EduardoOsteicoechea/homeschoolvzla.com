package com.homeschoolvzla.shell

import android.app.Application
import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.LocalMinimumInteractiveComponentSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.util.UUID

class ShellViewModel(app: Application) : AndroidViewModel(app) {
    private val store = LocalStore(app.filesDir)
    private val api = ShellApi(app.filesDir)
    private val sheets = SheetStore(store)
    private val controller = ShellController(store, api, sheets, UploadQueue(store, api))
    private val gate = Mutex()

    var email by mutableStateOf("")
    var password by mutableStateOf("")
    var notice by mutableStateOf("")
    var updateNote by mutableStateOf("")
    var signedIn by mutableStateOf(false)
    @Volatile private var traceReady = false
    @Volatile private var traceShip = true
    var sessionLabel by mutableStateOf("")
    var role by mutableStateOf("")
    var roleKnown by mutableStateOf(false)
    var lists by mutableIntStateOf(0)
    var inkVersion by mutableIntStateOf(0)
    var studentKey by mutableStateOf("")
    var editor by mutableStateOf<ClassTarget?>(null)
    var freshToken by mutableStateOf("")
    var busy by mutableStateOf(false)
    var pack by mutableStateOf<UiNode?>(null)
    var packMissing by mutableStateOf(true)
    var backgrounds by mutableStateOf<List<File>>(emptyList())
    var areaId by mutableStateOf("len")
    var comparison by mutableStateOf<ComparisonArea?>(null)
    var comparisonNotice by mutableStateOf("")
    var sheetViewer by mutableStateOf<SheetViewer?>(null)
    var classCompare by mutableStateOf<ClassCompare?>(null)
    var regionReading by mutableStateOf<RegionReading?>(null)
    var criteriaText by mutableStateOf("")
    var classCriteriaList by mutableStateOf("")
    var oneClassCriteria by mutableStateOf("")
    var regionReviewNote by mutableStateOf("")
    var reviewOpen by mutableStateOf(false)
    var reviewTitle by mutableStateOf("Revisando la pregunta")
    var reviewStep by mutableStateOf("Preparando la pregunta")
    var reviewDone by mutableIntStateOf(0)
    var reviewTotal by mutableIntStateOf(1)
    var reviewWait by mutableIntStateOf(0)
    private var reviewStop = false
    private var reviewJob = ""
    val fields = mutableStateMapOf<String, String>()

    init {
        Trace.install(app.filesDir)
        Trace.hookCrash { api.postLog(it) }
        api.onSessionLost = { viewModelScope.launch { sessionExpired() } }
        startTraceShip()
        Trace.event("boot", "start")
        when (val cached = controller.peekSaved()) {
            is LoginResult.Session -> applyLogin(cached, clearPassword = false)
            else -> Unit
        }
        viewModelScope.launch {
            gate.withLock {
                val session = withContext(Dispatchers.IO) { controller.restoreSession() }
                if (session != null) {
                    applyLogin(session, clearPassword = false)
                    if (signedIn) loadComparison(areaId)
                }
            }
        }
    }

    fun onEnter() = action("enter") {
        val mail = email
        val secret = password
        val result = withContext(Dispatchers.IO) { controller.login(mail, secret) }
        applyLogin(result, clearPassword = result is LoginResult.Session)
        if (signedIn) loadComparison(areaId)
    }

    fun onLogout() = action("logout") {
        withContext(Dispatchers.IO) { controller.logout() }
        signedIn = false
        traceReady = false
        Trace.wake()
        sessionLabel = ""
        role = ""
        editor = null
        comparison = null
        comparisonNotice = ""
        notice = ""
        password = ""
    }

    private suspend fun sessionExpired() {
        if (!signedIn) return
        Trace.event("session", "lost")
        withContext(Dispatchers.IO) { controller.forgetSession() }
        signedIn = false
        traceReady = false
        sessionLabel = ""
        role = ""
        editor = null
        comparison = null
        comparisonNotice = ""
        password = ""
        notice = Copy.SESSION_LOST
    }

    fun onArea(id: String) = action("area") {
        if (blocked()) return@action
        areaId = id
        loadComparison(id)
    }

    private suspend fun loadComparison(area: String) {
        comparisonNotice = "Cargando…"
        val loaded = withContext(Dispatchers.IO) { controller.loadComparison(area) }
        comparison = loaded.area
        comparisonNotice = loaded.notice
    }

    fun text(path: String): String {
        lists
        return store.readText(path).orEmpty()
    }

    fun doc(collection: String, id: String): String {
        return runCatching { store.docPath(collection, id) }.getOrDefault("")
    }

    fun chooseStudent(key: String) {
        studentKey = key
    }

    fun closeEditor() {
        editor = null
    }

    fun onUpload() = action("upload") {
        notice = withContext(Dispatchers.IO) { controller.encolar() }
    }

    fun pull(path: String, query: Map<String, String>, local: String) = action("pull") {
        if (local.isBlank()) return@action
        val body = withContext(Dispatchers.IO) { controller.fetch(path, query, local) }
        lists += 1
        notice = if (body.isBlank()) "Sin copia en el teléfono." else "Copia guardada."
    }

    fun openComparisonSheet(day: Int, section: String, title: String) = action("compare-sheet") {
        val local = runCatching { store.docPath("compare_sheet", "${day}_$section") }.getOrDefault("")
        if (local.isBlank()) return@action
        val body = withContext(Dispatchers.IO) {
            controller.fetch(
                "/api/eoschool/curriculum/comparison/sheet",
                mapOf("planDay" to day.toString(), "section" to section),
                local,
            )
        }
        val root = runCatching { org.json.JSONObject(body) }.getOrNull()
        val pagesJson = root?.optJSONArray("pages")
        val pages = buildList {
            if (pagesJson == null) return@buildList
            for (i in 0 until pagesJson.length()) {
                val page = pagesJson.optString(i)
                if (page.isNotBlank()) add(page)
            }
        }
        if (pages.isEmpty()) {
            sheetViewer = null
            notice = "No se pudo abrir la hoja."
        } else {
            sheetViewer = SheetViewer(title, pages)
        }
    }

    fun closeComparisonSheet() {
        sheetViewer = null
    }

    fun openClassCompare(day: String, section: String) = action("compare") {
        val title = "Día $day · ${sectionLabel(section)}"
        val local = runCatching { store.docPath("compare_class", "${day}_$section") }.getOrDefault("")
        if (local.isBlank()) {
            classCompare = ClassCompare(title, "Abre una clase primero.")
            return@action
        }
        val body = withContext(Dispatchers.IO) {
            controller.fetch(
                "/api/eoschool/curriculum/comparison",
                mapOf("planDay" to day, "section" to section),
                local,
            )
        }
        classCompare = classCompareFrom(title, body)
    }

    fun closeClassCompare() {
        classCompare = null
    }

    fun loadCriteria() = action("criteria") {
        val body = withContext(Dispatchers.IO) { controller.criteria() }
        if (body.isBlank()) notice = "No se pudieron cargar los criterios."
        else criteriaText = body
    }

    fun saveCriteria(json: String) = action("criteria-save") {
        val body = withContext(Dispatchers.IO) { controller.putCriteria(json) }
        if (body.isBlank()) notice = "No se guardaron los criterios."
        else {
            criteriaText = body
            notice = "Criterios guardados."
        }
    }

    fun loadClassCriteriaList() = action("class-criteria") {
        val body = withContext(Dispatchers.IO) { controller.classCriteriaList() }
        if (body.isBlank()) notice = "No se pudieron cargar los criterios de clase."
        else classCriteriaList = body
    }

    fun loadOneClassCriteria(day: String, section: String) = action("class-criterion") {
        val body = withContext(Dispatchers.IO) { controller.classCriteria(day, section) }
        oneClassCriteria = if (body.isBlank()) """{"day":$day,"section":"$section","lines":[]}""" else body
    }

    fun saveOneClassCriteria(day: String, section: String, lines: List<String>) = action("class-criterion-save") {
        val body = withContext(Dispatchers.IO) { controller.putClassCriteria(day, section, lines) }
        if (body.isBlank()) notice = "No se guardaron los criterios de esta clase."
        else {
            oneClassCriteria = body
            notice = "Criterios de esta clase guardados."
        }
    }

    fun pullSheet(student: String, day: String, section: String, sheet: Int = 1) = action("sheet") {
        notice = try {
            withContext(Dispatchers.IO) { controller.downloadHomework(student, day, section) }
        } catch (err: Throwable) {
            Trace.event("import-err", "d=$day s=$section ${err.javaClass.simpleName}")
            "Se abre la copia del teléfono."
        }
        val indexes = controller.sheetIndexes(student, day, section)
        Trace.event("sheet", "d=$day s=$section p=$sheet indexes=${indexes.joinToString(",")}")
        lists += 1
        editor = ClassTarget(student, day, section, sheet.coerceAtLeast(1))
    }

    fun activitySheets(student: String, day: String, section: String): List<Int> {
        lists
        return controller.activitySheets(student, day, section)
    }

    fun reviewClass(student: String, day: String, section: String, pages: List<ByteArray>) = action("class-review") {
        if (pages.isEmpty()) return@action
        reviewStop = false
        reviewJob = ""
        reviewDone = 0
        reviewTotal = pages.size
        reviewTitle = "Revisando la clase"
        reviewStep = "Armando las hojas"
        reviewWait = 0
        reviewOpen = true
        try {
            val id = withContext(Dispatchers.IO) { controller.startClassReview(student, day, section, pages) }
            if (reviewStop) return@action
            if (id.isNullOrBlank()) {
                reviewOpen = false
                regionReviewNote = "No se pudo revisar la clase."
                return@action
            }
            reviewJob = id
            while (!reviewStop) {
                delay(1500)
                if (reviewStop) break
                val status = withContext(Dispatchers.IO) { controller.reviewStatus(id) } ?: continue
                val step = status.optString("step")
                if (step.isNotBlank()) reviewStep = step
                reviewDone = status.optInt("done")
                reviewTotal = status.optInt("total").coerceAtLeast(1)
                when (status.optString("status")) {
                    "done" -> {
                        reviewOpen = false
                        val score = status.optString("score")
                        regionReviewNote = if (score.isBlank()) "La clase quedó revisada." else "Nota $score"
                        return@action
                    }
                    "error" -> {
                        reviewOpen = false
                        regionReviewNote = status.optString("message").ifBlank { "No se pudo revisar la clase." }
                        return@action
                    }
                    "cancelled" -> {
                        reviewOpen = false
                        return@action
                    }
                }
            }
        } finally {
            if (reviewStop) reviewOpen = false
        }
    }

    fun activityQuestions(student: String, day: String, section: String): List<ActivityQuestion> {
        lists
        return controller.activityQuestions(student, day, section)
    }

    fun reviewRegion(
        student: String,
        day: String,
        section: String,
        page: String,
        region: String,
        png: ByteArray,
        key: String,
    ) = action("region-review") {
        reviewStop = false
        reviewJob = ""
        reviewDone = 0
        reviewTotal = 1
        reviewTitle = "Revisando la pregunta"
        reviewStep = "Preparando la pregunta"
        reviewWait = 0
        reviewOpen = true
        try {
            val id = withContext(Dispatchers.IO) {
                controller.startRegionReview(student, day, section, page, region, png)
            }
            if (reviewStop) return@action
            if (id.isNullOrBlank()) {
                reviewOpen = false
                regionReviewNote = "No se pudo revisar la pregunta."
                return@action
            }
            reviewJob = id
            while (!reviewStop) {
                delay(1500)
                if (reviewStop) break
                val status = withContext(Dispatchers.IO) { controller.reviewStatus(id) } ?: continue
                val step = status.optString("step")
                if (step.isNotBlank()) reviewStep = step
                reviewDone = status.optInt("done")
                reviewTotal = status.optInt("total").coerceAtLeast(1)
                when (status.optString("status")) {
                    "done" -> {
                        val reading = controller.regionReading(status, key)
                        val shot = reading.image.ifBlank {
                            android.util.Base64.encodeToString(png, android.util.Base64.NO_WRAP)
                        }
                        regionReading = reading.copy(image = shot)
                        reviewOpen = false
                        return@action
                    }
                    "error" -> {
                        reviewOpen = false
                        regionReviewNote = status.optString("message").ifBlank { "No se pudo revisar la pregunta." }
                        return@action
                    }
                    "cancelled" -> {
                        reviewOpen = false
                        return@action
                    }
                }
            }
        } finally {
            if (reviewStop) reviewOpen = false
        }
    }

    fun cancelReview() {
        val id = reviewJob
        reviewStop = true
        reviewOpen = false
        if (id.isBlank()) return
        viewModelScope.launch(Dispatchers.IO) { controller.cancelReview(id) }
    }

    suspend fun readDeepSeekBalance(): String = withContext(Dispatchers.IO) { controller.deepSeekBalance() }

    fun refreshUnits(student: String, day: String, section: String) = action("units") {
        val changed = withContext(Dispatchers.IO) { controller.refreshUnits(student, day, section) }
        if (changed) lists += 1
    }

    fun sheetCount(student: String, day: String, section: String): Int {
        lists
        return controller.sheetCount(student, day, section)
    }

    fun sheetIndexes(student: String, day: String, section: String): List<Int> {
        lists
        return controller.sheetIndexes(student, day, section)
    }

    fun sheetKind(student: String, day: String, section: String, index: Int): String {
        lists
        return controller.sheetKind(student, day, section, index)
    }

    fun sheetText(student: String, day: String, section: String, index: Int, ink: Boolean): String {
        lists
        return controller.sheetText(student, day, section, index, ink)
    }

    fun inkFile(student: String, day: String, section: String, index: Int): File {
        return controller.inkFile(student, day, section, index)
    }

    private val ownAnswerUntil = java.util.concurrent.ConcurrentHashMap<String, Long>()

    private fun noteOwnAnswer(sheet: Int, id: String) {
        ownAnswerUntil["$sheet:$id"] = System.currentTimeMillis() + 12_000
    }

    private fun ownAnswer(sheet: Int, id: String): Boolean {
        val until = ownAnswerUntil["$sheet:$id"] ?: return false
        return System.currentTimeMillis() < until
    }

    fun saveStrokes(student: String, day: String, section: String, sheet: Int, strokes: List<SavedStroke>, publish: Boolean = true) {
        val planDay = day.toIntOrNull() ?: return
        if (strokes.isEmpty()) return
        viewModelScope.launch {
            gate.withLock {
                val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                val written = withContext(Dispatchers.IO) {
                    val rel = "$folder/ink-$sheet.svg"
                    val file = store.file(rel)
                    var doc = if (file.isFile) loadSavedInkFile(file) else SavedInkDoc.EMPTY
                    for (stroke in strokes) {
                        doc = doc.withAdded(stroke)
                    }
                    val next = if (doc.lossy) appendStrokesToSvgText(file.readText(), strokes) else serializeSavedInk(doc)
                    store.importText(rel, next)
                    if (publish) {
                        val questions = controller.activityQuestions(student, day, section).filter { it.id.isNotBlank() && it.sheet == sheet }
                        val touched = questions.filter { region -> strokes.any { it.hitsRegion(region) } }
                        if (touched.isEmpty()) {
                            noteOwnAnswer(sheet, "hoja")
                            controller.sendAnswer(student, planDay, section, sheet, "hoja", next)
                        } else {
                            for (region in touched) {
                                noteOwnAnswer(sheet, region.id)
                                controller.sendAnswer(student, planDay, section, sheet, region.id, serializeSavedInk(doc.forRegion(region)))
                            }
                        }
                    }
                    next.length
                }
                Trace.event("ink", "sheet=$sheet bytes=$written strokes=${strokes.size} publish=$publish")
            }
        }
    }

    fun persistInkDoc(student: String, day: String, section: String, sheet: Int, doc: SavedInkDoc, publish: Boolean = true) {
        val planDay = day.toIntOrNull() ?: return
        viewModelScope.launch {
            gate.withLock {
                withContext(Dispatchers.IO) {
                    if (doc.lossy) {
                        Trace.event("ink-replace", "sheet=$sheet keep=lossy")
                        return@withContext
                    }
                    val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                    val svg = serializeSavedInk(doc)
                    store.importText("$folder/ink-$sheet.svg", svg)
                    val sent = if (!publish) false else {
                        noteOwnAnswer(sheet, "hoja")
                        controller.sendAnswer(student, planDay, section, sheet, "hoja", svg, merge = false)
                    }
                    Trace.event("ink-replace", "sheet=$sheet bytes=${svg.length} strokes=${doc.strokes.size} sent=$sent publish=$publish")
                }
            }
        }
    }

    fun appendRemoteStroke(student: String, day: String, section: String, sheet: Int, stroke: SavedStroke) {
        viewModelScope.launch {
            gate.withLock {
                withContext(Dispatchers.IO) {
                    val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                    val rel = "$folder/ink-$sheet.svg"
                    val file = store.file(rel)
                    val doc = if (file.isFile) loadSavedInkFile(file) else SavedInkDoc.EMPTY
                    if (stroke.id.isNotBlank() && doc.containsId(stroke.id)) return@withContext
                    val next = if (doc.lossy) appendStrokesToSvgText(file.readText(), listOf(stroke)) else serializeSavedInk(doc.withAdded(stroke))
                    store.importText(rel, next)
                }
            }
        }
    }

    fun publishInkFile(student: String, day: String, section: String, sheet: Int) {
        val planDay = day.toIntOrNull() ?: return
        viewModelScope.launch {
            gate.withLock {
                val sent = withContext(Dispatchers.IO) {
                    val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                    val rel = "$folder/ink-$sheet.svg"
                    val file = store.file(rel)
                    if (!file.isFile) return@withContext false
                    val doc = loadSavedInkFile(file)
                    if (!doc.hasInk) return@withContext false
                    val svg = if (doc.lossy) file.readText() else serializeSavedInk(doc)
                    if (!doc.lossy && file.length() > INK_SVG_SAFE && svg.length < file.length()) {
                        store.importText(rel, svg)
                    }
                    noteOwnAnswer(sheet, "hoja")
                    controller.sendAnswer(student, planDay, section, sheet, "hoja", svg)
                }
                Trace.event("ink-room", "safety sheet=$sheet sent=$sent")
            }
        }
    }

    fun absorbRemoteInk(student: String, day: String, section: String, sheet: Int, svg: String) {
        viewModelScope.launch {
            gate.withLock {
                val changed = withContext(Dispatchers.IO) {
                    val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                    val rel = "$folder/ink-$sheet.svg"
                    val clean = if (svg.length > INK_SVG_SAFE) {
                        val parsed = parseSavedInkString(svg)
                        if (parsed.hasInk && !parsed.lossy) serializeSavedInk(parsed) else svg
                    } else {
                        svg
                    }
                    store.importText(rel, clean)
                    true
                }
                if (changed) inkVersion += 1
            }
        }
    }

    fun loadInkSnap(student: String, day: String, section: String, sheet: Int) {
        viewModelScope.launch {
            val svg = withContext(Dispatchers.IO) { controller.fetchInkSnap(student, day, section, sheet) }
            if (svg.contains("<svg")) absorbRemoteInk(student, day, section, sheet, svg)
        }
    }

    fun queuedUploads(): Int = controller.queuedUploads()

    fun joinInk(student: String, day: String, section: String, sheet: Int, onMessage: (org.json.JSONObject) -> Unit): InkJoin {
        return controller.joinInk(student, day, section, sheet, onMessage) {
            publishInkFile(student, day, section, sheet)
        }
    }

    fun publishSheet(student: String, day: String, section: String, sheet: Int, additions: List<SavedStroke>) {
        val planDay = day.toIntOrNull() ?: return
        viewModelScope.launch {
            gate.withLock {
                val sent = withContext(Dispatchers.IO) {
                    val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                    val rel = "$folder/ink-$sheet.svg"
                    val file = store.file(rel)
                    var doc = if (file.isFile) loadSavedInkFile(file) else SavedInkDoc.EMPTY
                    for (stroke in additions) {
                        doc = doc.withAdded(stroke)
                    }
                    if (!doc.hasInk) return@withContext 0
                    val next = if (doc.lossy) appendStrokesToSvgText(file.readText(), additions) else serializeSavedInk(doc)
                    store.importText(rel, next)
                    noteOwnAnswer(sheet, "hoja")
                    if (controller.sendAnswer(student, planDay, section, sheet, "hoja", next)) 1 else 2
                }
                inkVersion += 1
                updateNote = when (sent) {
                    1 -> "Guardado en el servidor."
                    2 -> "Quedó en la cola."
                    else -> "Esta hoja no tiene trazo para guardar."
                }
                val shown = updateNote
                launch {
                    delay(4000)
                    if (updateNote == shown) updateNote = ""
                }
            }
        }
    }

    fun pullPublished(student: String, day: String, section: String, sheet: Int) {
        viewModelScope.launch {
            val (remoteSheet, svg) = withContext(Dispatchers.IO) { controller.fetchHoja(student, day, section) }
            val parsed = withContext(Dispatchers.IO) {
                if (svg.contains("<path", ignoreCase = true)) parseSavedInkString(svg) else SavedInkDoc.EMPTY
            }
            Trace.event("pull-result", "sheet=$sheet remote=$remoteSheet bytes=${svg.length} strokes=${parsed.strokes.size}")
            val note = if (!parsed.hasInk || remoteSheet != sheet) {
                "El servidor no tiene trazo de esta hoja."
            } else {
                withContext(Dispatchers.IO) {
                    val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                    store.importText("$folder/ink-$sheet.svg", if (parsed.lossy) svg else serializeSavedInk(parsed))
                }
                inkVersion += 1
                "Bajado del servidor."
            }
            updateNote = note
            val shown = updateNote
            launch {
                delay(4000)
                if (updateNote == shown) updateNote = ""
            }
        }
    }

    fun listenAnswers(student: String, day: String, section: String): () -> Unit {
        return controller.listenAnswers(student, day, section) { id, sheet, rev ->
            viewModelScope.launch { applyRemoteAnswer(student, day, section, id, sheet, rev) }
        }
    }

    private fun applyRemoteAnswer(student: String, day: String, section: String, id: String, sheet: Int, rev: Int) {
        if (id.isBlank() || rev < 1 || ownAnswer(sheet, id)) return
        viewModelScope.launch {
            val svg = withContext(Dispatchers.IO) { controller.fetchAnswer(student, day, section, id) }
            if (!svg.contains("<svg")) return@launch
            if (id == "hoja") {
                val changed = withContext(Dispatchers.IO) {
                    val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                    val rel = "$folder/ink-$sheet.svg"
                    val parsed = parseSavedInkString(svg)
                    val clean = if (parsed.hasInk && !parsed.lossy) serializeSavedInk(parsed) else svg
                    store.importText(rel, clean)
                    true
                }
                if (!changed) return@launch
                updateNote = "update available"
                inkVersion += 1
                launch {
                    delay(4000)
                    if (updateNote == "update available") updateNote = ""
                }
                return@launch
            }
            val region = controller.activityQuestions(student, day, section).firstOrNull { it.id == id && it.sheet == sheet } ?: return@launch
            val changed = withContext(Dispatchers.IO) {
                val folder = "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
                val rel = "$folder/ink-$sheet.svg"
                val file = store.file(rel)
                val current = if (file.isFile) loadSavedInkFile(file) else SavedInkDoc.EMPTY
                val incoming = parseSavedInkString(svg)
                if (current.lossy || incoming.lossy) {
                    Trace.event("answer-merge", "sheet=$sheet id=$id keep=lossy")
                    return@withContext false
                }
                val kept = current.strokes.filter { !it.hitsRegion(region) }
                val merged = SavedInkDoc(kept + incoming.strokes, current.extraRaw, 0, current.version + 1)
                store.importText(rel, serializeSavedInk(merged))
                true
            }
            if (!changed) return@launch
            updateNote = "update available"
            inkVersion += 1
            launch {
                delay(4000)
                if (updateNote == "update available") updateNote = ""
            }
        }
    }

    var confirmBase by mutableStateOf(false)
    private var pendingBase: List<Pair<String, String>>? = null
    private var pendingStudent = ""

    fun askBase(student: String, pairs: List<Pair<String, String>>, catalogInked: Boolean = false) {
        if (student.isBlank() || pairs.isEmpty()) {
            notice = "Este alcance todavía no tiene clases."
            return
        }
        viewModelScope.launch {
            val inked = catalogInked || withContext(Dispatchers.IO) {
                pairs.any { (day, section) -> controller.localInk(student, day, section) }
            }
            if (inked) {
                pendingStudent = student
                pendingBase = pairs
                confirmBase = true
            } else {
                writeBase(student, pairs)
            }
        }
    }

    fun confirmBaseDownload() {
        val pairs = pendingBase ?: return
        val student = pendingStudent
        confirmBase = false
        pendingBase = null
        writeBase(student, pairs)
    }

    fun cancelBaseDownload() {
        confirmBase = false
        pendingBase = null
    }

    private fun writeBase(student: String, pairs: List<Pair<String, String>>) = action("base") {
        var wrote = 0
        withContext(Dispatchers.IO) {
            for ((day, section) in pairs) {
                if (controller.refreshBackground(student, day, section)) wrote += 1
            }
        }
        lists += 1
        notice = if (wrote > 0) "PDF base actualizado." else "No se pudo actualizar el PDF base."
    }

    fun savePhoto(uri: android.net.Uri, student: String, day: String, section: String) = action("photo") {
        val bytes = getApplication<Application>().contentResolver.openInputStream(uri)?.use { it.readBytes() } ?: return@action
        val rel = "media/${UUID.randomUUID()}.webp"
        withContext(Dispatchers.IO) { controller.queuePhoto(rel, bytes, student, day, section) }
        notice = "Foto guardada. Quedó en la cola."
    }

    fun saveLocalAndQueue(
        localDoc: String,
        docBody: String,
        method: String,
        path: String,
        queueLocal: String,
        queueBody: String,
    ) = action("save") {
        withContext(Dispatchers.IO) {
            store.importText(localDoc, docBody)
            controller.queueBody(method, path, queueLocal, queueBody)
        }
        lists += 1
        notice = "Guardado en el teléfono. Quedó en la cola."
    }

    fun queue(method: String, path: String, local: String, body: String) = action("queue") {
        if (local.isBlank()) return@action
        withContext(Dispatchers.IO) { controller.queueBody(method, path, local, body) }
        lists += 1
        notice = "Guardado en el teléfono. Quedó en la cola."
    }

    fun createKey(label: String) = action("key") {
        val body = JSONObject().put("label", label).toString()
        val created = withContext(Dispatchers.IO) {
            if (!api.healthOk()) return@withContext null
            val csrf = api.csrfToken() ?: return@withContext null
            api.postJson("/api/auth/api-keys", body, csrf)
        }
        if (created != null && created.ok) {
            freshToken = runCatching { JSONObject(created.body).optString("token") }.getOrDefault("")
            notice = "Clave creada."
            val listed = withContext(Dispatchers.IO) {
                controller.fetch("/api/auth/api-keys", emptyMap(), doc("keys", "list"))
            }
            if (listed.isNotBlank()) lists += 1
            return@action
        }
        withContext(Dispatchers.IO) {
            controller.queueBody("POST", "/api/auth/api-keys", "docs/keys/create.json", body)
        }
        freshToken = ""
        notice = "Sin red. La clave quedó en la cola y solo se muestra al crearla en línea."
    }

    fun pullImage(path: String, query: Map<String, String>, local: String) = action("image") {
        val ok = withContext(Dispatchers.IO) { controller.fetchBytes(path, query, local) }
        lists += 1
        notice = if (ok) "Imagen guardada." else "Sin red. Se muestra la copia."
    }

    fun imageFile(local: String): File? {
        lists
        val file = runCatching { store.file(local) }.getOrNull() ?: return null
        return file.takeIf { it.isFile }
    }

    fun sendLogs() = action("logs") {
        if (!signedIn) {
            notice = "Entra para enviar los logs."
            return@action
        }
        traceReady = true
        Trace.keepNewest(Trace.SHIP_BACKLOG)
        val waiting = Trace.waiting()
        notice = if (waiting == 0) "No hay logs pendientes." else "Quedan $waiting logs. Cada uno sale solo."
    }

    fun onPackButton(button: UiNode.Button) = action("pack") {
        if (blocked()) return@action
        when (button.action) {
            PackAction.None -> Unit
            PackAction.RefreshPack -> applyPack(withContext(Dispatchers.IO) { controller.refreshPack() })
            PackAction.Guardar -> {
                val snapshot = fields.toMap()
                notice = withContext(Dispatchers.IO) { controller.guardar(snapshot) }
            }
            PackAction.AbrirHojaLocal -> {
                val result = withContext(Dispatchers.IO) {
                    controller.abrir(button.studentKey, button.planDay, button.section)
                }
                applyHoja(result)
            }
            PackAction.Encolar -> notice = withContext(Dispatchers.IO) { controller.encolar() }
        }
    }

    private fun startTraceShip() {
        Thread({
            var pause = 200L
            while (traceShip) {
                val line = if (traceReady) Trace.peek() else null
                if (line == null) {
                    pause = 200L
                    Trace.waitPulse(200)
                    continue
                }
                if (api.postLog(line)) {
                    Trace.ackFirst(line)
                    pause = 200L
                } else {
                    try {
                        Thread.sleep(pause)
                    } catch (_: InterruptedException) {
                        break
                    }
                    if (pause < 15_000L) pause *= 2
                }
            }
        }, "trace-ship").apply { isDaemon = true }.start()
    }

    override fun onCleared() {
        traceShip = false
        Trace.wake()
        super.onCleared()
    }

    private fun blocked(): Boolean = !signedIn

    private fun applyLogin(result: LoginResult, clearPassword: Boolean) {
        when (result) {
            is LoginResult.Fail -> notice = result.notice
            is LoginResult.Session -> {
                signedIn = true
                traceReady = true
                Trace.wake()
                roleKnown = true
                role = result.role
                sessionLabel = listOf(result.email, roleLabel(result.role)).filter { it.isNotBlank() }.joinToString(" · ")
                if (clearPassword) password = ""
                notice = when {
                    result.offline -> Copy.SESSION_OFFLINE
                    result.partial -> Copy.ADMIN_PARTIAL
                    else -> Copy.ADMIN_OK
                }
            }
        }
    }

    private fun applyPack(result: PackRefresh) {
        pack = result.root
        packMissing = result.missing
        notice = result.notice
    }

    private fun applyHoja(result: HojaResult) {
        if (result.notice == null) return
        backgrounds = result.backgrounds
        notice = result.notice
        val student = result.student
        val day = result.day
        val section = result.section
        if (result.pdfReady && student != null && day != null && section != null) {
            val opened = controller.openPdf(getApplication(), student, day, section)
            if (opened == PdfOpen.NoApp) notice = Copy.PDF_APP
        }
    }

    private fun action(name: String, block: suspend () -> Unit) {
        if (busy) {
            Trace.event(name, "busy")
            return
        }
        Trace.event(name, "start")
        busy = true
        viewModelScope.launch {
            gate.withLock {
                try {
                    block()
                    Trace.event(name, "ok")
                } catch (_: Exception) {
                    Trace.event(name, "err")
                } finally {
                    busy = false
                }
            }
        }
    }
}

@Composable
fun ShellScreen(model: ShellViewModel = viewModel()) {
    CompositionLocalProvider(LocalMinimumInteractiveComponentSize provides 0.dp) {
        Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            if (model.signedIn) {
                SignedApp(model)
                return@Surface
            }
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .windowInsetsPadding(WindowInsets.safeDrawing)
                    .imePadding()
                    .verticalScroll(rememberScrollState())
                    .padding(Dimens.space),
                verticalArrangement = Arrangement.spacedBy(Dimens.gap),
            ) {
                LineField(
                    label = Copy.EMAIL,
                    value = model.email,
                    onValueChange = { model.email = it },
                    password = false,
                    keyboard = KeyboardType.Email,
                )
                LineField(
                    label = Copy.PASSWORD,
                    value = model.password,
                    onValueChange = { model.password = it },
                    password = true,
                    keyboard = KeyboardType.Password,
                )
                ShellButton(Copy.ENTER, enabled = !model.busy, onClick = model::onEnter)
                if (model.notice.isNotEmpty()) {
                    Text(text = model.notice, fontSize = Dimens.textMd)
                }
            }
        }
    }
}

private fun roleLabel(role: String): String = when (role) {
    "admin" -> "Administrador"
    "tutor" -> "Tutor"
    "student" -> "Estudiante"
    "coordinator" -> "Coordinador"
    else -> role
}

@Composable
private fun ShellButton(label: String, enabled: Boolean, onClick: () -> Unit) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier.fillMaxWidth().height(Dimens.button),
        shape = RoundedCornerShape(Dimens.radius),
        contentPadding = PaddingValues(horizontal = Dimens.gap, vertical = 0.dp),
    ) {
        Text(text = label, fontSize = Dimens.textLg)
    }
}

@Composable
private fun LocalFilePreview(file: File) {
    val stamp = file.lastModified()
    val length = file.length()
    val bytes = remember(file.absolutePath, stamp, length) {
        runCatching { file.readBytes() }.getOrDefault(ByteArray(0))
    }
    val bitmap = remember(bytes) {
        if (bytes.isEmpty()) null else BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
    }
    Text(text = Copy.BACKGROUND, fontSize = Dimens.textMd)
    if (bitmap != null) {
        Image(
            bitmap = bitmap.asImageBitmap(),
            contentDescription = Copy.BACKGROUND,
            modifier = Modifier.fillMaxWidth(),
            contentScale = ContentScale.FillWidth,
        )
    } else {
        Text(text = bytes.toString(Charsets.UTF_8).take(6000), fontSize = Dimens.textSm)
    }
}
