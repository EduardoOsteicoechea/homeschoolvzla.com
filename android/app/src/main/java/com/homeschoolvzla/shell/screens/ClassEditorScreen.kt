package com.homeschoolvzla.shell.screens

import android.Manifest
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.RectF
import android.net.Uri
import android.util.Base64
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.FileProvider
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CleaningServices
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.CalendarViewWeek
import androidx.compose.material.icons.filled.Cloud
import androidx.compose.material.icons.filled.CloudDone
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.CloudOff
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material.icons.filled.Compare
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Draw
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.FactCheck
import androidx.compose.material.icons.filled.SmartToy
import androidx.compose.material.icons.filled.Rule
import androidx.compose.material.icons.filled.Fullscreen
import androidx.compose.material.icons.filled.KeyboardArrowLeft
import androidx.compose.material.icons.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.PanTool
import androidx.compose.material.icons.filled.Print
import androidx.compose.material.icons.filled.Undo
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import org.json.JSONObject
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.zIndex
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.PointerType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import com.caverock.androidsvg.SVG
import com.homeschoolvzla.shell.ActivityQuestion
import com.homeschoolvzla.shell.ClassCompareOverlay
import com.homeschoolvzla.shell.ClassTarget
import com.homeschoolvzla.shell.RegionReading
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.INK_SIMPLIFY_EPS_MM
import com.homeschoolvzla.shell.INK_SVG_SAFE
import com.homeschoolvzla.shell.InkJoin
import com.homeschoolvzla.shell.RailButton
import com.homeschoolvzla.shell.RailMark
import com.homeschoolvzla.shell.SavedInkDoc
import com.homeschoolvzla.shell.SavedStroke
import com.homeschoolvzla.shell.ShellViewModel
import com.homeschoolvzla.shell.Trace
import com.homeschoolvzla.shell.loadSavedInkFile
import com.homeschoolvzla.shell.offsetsToCoords
import com.homeschoolvzla.shell.paintSavedInkDoc
import com.homeschoolvzla.shell.sectionLabel
import com.homeschoolvzla.shell.serializeSavedInk
import com.homeschoolvzla.shell.simplifyOffsets
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

private enum class InkTool { Pan, Draw, Erase }

private enum class InkBrush(val label: String) { Grafito("Grafito"), Aspersor("Aspersor"), Pincel("Pincel"), Pluma("Pluma") }

private data class InkStroke(
    val points: MutableList<Offset>,
    val color: Color,
    val widthMm: Float,
    val brush: InkBrush,
    var saved: Boolean = false,
    val id: String = "",
    var theme: String = "",
)

private class StrokeBoard {
    val strokes = ArrayList<InkStroke>()
    var tick by mutableIntStateOf(0)
        private set

    fun add(stroke: InkStroke) {
        strokes.add(if (stroke.id.isBlank()) stroke.copy(id = newStrokeId()) else stroke)
        tick++
    }

    fun append(points: List<Offset>) {
        val last = strokes.lastOrNull() ?: return
        if (points.isEmpty()) return
        var added = false
        for (pt in points) {
            val prev = last.points.lastOrNull()
            if (prev != null) {
                val dx = pt.x - prev.x
                val dy = pt.y - prev.y
                if (dx * dx + dy * dy < 0.0009f) continue
            }
            last.points.add(pt)
            added = true
        }
        if (added) tick++
    }

    fun removeSavedIn(doc: SavedInkDoc) {
        if (strokes.isEmpty()) return
        var changed = false
        val iter = strokes.iterator()
        while (iter.hasNext()) {
            val item = iter.next()
            if (item.saved && item.id.isNotBlank() && doc.containsId(item.id)) {
                iter.remove()
                changed = true
            }
        }
        if (changed) tick++
    }

    fun erase(points: List<Offset>): List<String> {
        if (points.isEmpty()) return emptyList()
        val gone = strokes.filter { stroke ->
            stroke.points.any { at -> points.any { (at - it).getDistance() < 4f } }
        }
        if (gone.isEmpty()) return emptyList()
        strokes.removeAll(gone.toSet())
        tick++
        return gone.map { it.id }.filter { it.isNotBlank() }
    }

    fun remoteBegin(id: String, color: Color, width: Float, theme: String) {
        if (id.isBlank() || strokes.any { it.id == id }) return
        strokes.add(InkStroke(mutableListOf(), color, width, InkBrush.Grafito, id = id, theme = theme))
        tick++
    }

    fun remotePoints(id: String, points: List<Offset>, color: Color, width: Float, theme: String) {
        if (id.isBlank() || points.isEmpty()) return
        val stroke = strokes.firstOrNull { it.id == id }
        if (stroke == null) strokes.add(InkStroke(points.toMutableList(), color, width, InkBrush.Grafito, id = id, theme = theme))
        else stroke.points.addAll(points)
        tick++
    }

    fun remoteEnd(id: String, points: List<Offset>, color: Color, width: Float, theme: String) {
        if (id.isBlank() || points.isEmpty()) return
        val stroke = strokes.firstOrNull { it.id == id }
        if (stroke == null) {
            strokes.add(InkStroke(points.toMutableList(), color, width, InkBrush.Grafito, saved = true, id = id, theme = theme))
        } else {
            stroke.points.clear()
            stroke.points.addAll(points)
            stroke.saved = true
            if (theme.isNotBlank()) stroke.theme = theme
        }
        tick++
    }

    fun removeId(id: String) {
        if (id.isBlank()) return
        if (strokes.removeAll { it.id == id }) tick++
    }

    fun clearAll() {
        if (strokes.isEmpty()) return
        strokes.clear()
        tick++
    }

    fun dropLast() {
        if (strokes.isEmpty()) return
        strokes.removeAt(strokes.lastIndex)
        tick++
    }

    fun markSaved() {
        for (stroke in strokes) stroke.saved = true
    }

    fun fresh(): List<InkStroke> = strokes.filter { !it.saved }
}

private const val strokeWidthMm = 0.1125f

private val inkColors = listOf(
    "#ffffff", "#e8e8e8", "#d1d1d1", "#b9b9b9", "#a2a2a2", "#8b8b8b",
    "#747474", "#5d5d5d", "#464646", "#2e2e2e", "#171717", "#000000",
    "#ff0000", "#ff8000", "#ffff00", "#80ff00", "#00ff00", "#00ff80",
    "#00ffff", "#0080ff", "#0000ff", "#8000ff", "#ff00ff", "#ff0080",
    "#d10000", "#d16900", "#d1d100", "#69d100", "#00d100", "#00d169",
    "#00d1d1", "#0069d1", "#0000d1", "#6900d1", "#d100d1", "#d10069",
    "#a30000", "#a35200", "#a3a300", "#52a300", "#00a300", "#00a352",
    "#00a3a3", "#0052a3", "#0000a3", "#5200a3", "#a300a3", "#a30052",
    "#750000", "#753b00", "#757500", "#3b7500", "#007500", "#00753b",
    "#007575", "#003b75", "#000075", "#3b0075", "#750075", "#75003b",
    "#470000", "#472400", "#474700", "#244700", "#004700", "#004724",
    "#004747", "#002447", "#000047", "#240047", "#470047", "#470024",
)

@Composable
fun ClassEditorScreen(model: ShellViewModel, target: ClassTarget, onMenu: () -> Unit) {
    val context = LocalContext.current
    val marks = remember(target, model.lists) {
        val found = model.sheetIndexes(target.student, target.day, target.section)
        (found + target.sheet.coerceAtLeast(1)).distinct().sorted()
    }
    var sheet by remember(target) { mutableIntStateOf(target.sheet.coerceAtLeast(1)) }
    val eraserHits = remember(target, sheet) { mutableListOf<Offset>() }
    val erasedBoardIds = remember(target, sheet) { mutableListOf<String>() }
    val board = remember(target, sheet) { StrokeBoard() }
    val remote = remember(target, sheet) { StrokeBoard() }
    val ownStrokeIds = remember(target, sheet) { java.util.Collections.synchronizedSet(HashSet<String>()) }
    val inkJoin = remember { mutableStateOf<InkJoin?>(null) }
    var syncWaiting by remember { mutableIntStateOf(0) }
    var syncLive by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        while (isActive) {
            val join = inkJoin.value
            val queued = withContext(Dispatchers.IO) { runCatching { model.queuedUploads() }.getOrDefault(0) }
            syncWaiting = (join?.waiting() ?: 0) + queued
            syncLive = join?.live == true
            delay(1000)
        }
    }
    var hasInk by remember(target, sheet) { mutableStateOf(false) }
    var canvas by remember(target, sheet) { mutableStateOf(IntSize.Zero) }
    var tool by remember(target) { mutableStateOf(InkTool.Draw) }
    var color by remember { mutableStateOf(Color(0xFF444444)) }
    var brush by remember { mutableStateOf(InkBrush.Grafito) }
    var scale by remember(target, sheet) { mutableFloatStateOf(1f) }
    val pan = remember(target, sheet) { mutableStateOf(Offset.Zero) }
    var dirty by remember(target, sheet) { mutableStateOf(false) }
    var expanded by remember { mutableStateOf(false) }
    var zoomRegion by remember(target) { mutableStateOf<ActivityQuestion?>(null) }
    var showBoard by remember(target) { mutableStateOf(false) }
    var showColor by remember { mutableStateOf(false) }
    var showCloud by remember { mutableStateOf(false) }
    var showClassCriteria by remember { mutableStateOf(false) }
    var showGeneralCriteria by remember { mutableStateOf(false) }
    val questions = remember(target, model.lists) {
        model.activityQuestions(target.student, target.day, target.section)
    }
    val armInk = remember { mutableStateOf(true) }
    var immerse by remember(target) { mutableStateOf(false) }
    var immerseAt by remember(target) { mutableIntStateOf(0) }
    val readings = remember(target) { mutableStateMapOf<String, RegionReading>() }
    var answerKey by remember(target) { mutableStateOf<String?>(null) }
    val dark = isSystemInDarkTheme()
    var background by remember(target, sheet) { mutableStateOf("") }
    var inkDoc by remember(target, sheet) { mutableStateOf(SavedInkDoc.EMPTY) }
    var inkLoaded by remember(target, sheet) { mutableStateOf(false) }
    LaunchedEffect(target.student, target.day, target.section, sheet, model.lists, model.inkVersion) {
        val bg = withContext(Dispatchers.IO) {
            model.sheetText(target.student, target.day, target.section, sheet, ink = false)
        }
        background = bg
        val file = model.inkFile(target.student, target.day, target.section, sheet)
        val loaded = withContext(Dispatchers.IO) {
            val beforeBytes = if (file.isFile) file.length() else 0L
            val parsed = loadSavedInkFile(file)
            if (beforeBytes > INK_SVG_SAFE && parsed.strokes.isNotEmpty() && !parsed.lossy) {
                val compact = serializeSavedInk(parsed)
                if (compact.contains("<path") && compact.length < beforeBytes * 0.85) {
                    runCatching { file.writeText(compact, Charsets.UTF_8) }
                    Trace.event(
                        "ink-compact",
                        "sheet=$sheet from=$beforeBytes to=${compact.length} strokes=${parsed.strokes.size} pts=${parsed.totalPoints()}",
                    )
                }
            }
            parsed
        }
        inkDoc = loaded
        inkLoaded = true
        board.removeSavedIn(loaded)
        remote.removeSavedIn(loaded)
        hasInk = board.strokes.isNotEmpty() || remote.strokes.isNotEmpty() || loaded.hasInk
    }
    LaunchedEffect(target.student, target.day, target.section, sheet) {
        val join = runCatching { model.joinInk(target.student, target.day, target.section, sheet) { msg ->
            applyRemoteInk(
                msg = msg,
                remote = remote,
                board = board,
                ownIds = ownStrokeIds,
                currentDoc = { inkDoc },
                onDocChanged = { next, persist ->
                    inkDoc = next
                    hasInk = board.strokes.isNotEmpty() || remote.strokes.isNotEmpty() || next.hasInk
                    if (persist) {
                        val merged = combineDocWithBoard(next, board, remote, questions, sheet)
                        model.persistInkDoc(target.student, target.day, target.section, sheet, merged, publish = false)
                    }
                },
                onRemoteStrokeEnd = { stroke ->
                    hasInk = true
                    model.appendRemoteStroke(target.student, target.day, target.section, sheet, stroke)
                },
                onSnapSvg = { svg ->
                    model.absorbRemoteInk(target.student, target.day, target.section, sheet, svg)
                },
                onReloadSnap = {
                    model.loadInkSnap(target.student, target.day, target.section, sheet)
                },
            )
        } }.getOrElse { err ->
            Trace.event("ink-room", "join-err sheet=$sheet ${err.javaClass.simpleName}")
            return@LaunchedEffect
        }
        inkJoin.value = join
        try {
            kotlinx.coroutines.awaitCancellation()
        } finally {
            inkJoin.value = null
            join.close()
        }
    }
    val words = remember(background) { svgWords(background) }
    val canInk = true
    val penSeen = remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val photoSheet = remember(target, sheet, model.lists) {
        model.sheetKind(target.student, target.day, target.section, sheet) == "evidencia"
    }
    var photoAsk by remember { mutableStateOf(false) }
    val shot = remember { mutableStateOf<Uri?>(null) }
    val pickPhoto = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) model.savePhoto(uri, target.student, target.day, target.section)
    }
    val takePhoto = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { saved ->
        val uri = shot.value
        if (saved && uri != null) model.savePhoto(uri, target.student, target.day, target.section)
    }
    val allowCamera = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (!granted) return@rememberLauncherForActivityResult
        val uri = newShotUri(context)
        shot.value = uri
        takePhoto.launch(uri)
    }
    var deepSeek by remember { mutableStateOf("") }
    LaunchedEffect(model.role) {
        if (model.role != "admin") return@LaunchedEffect
        while (isActive) {
            deepSeek = model.readDeepSeekBalance()
            delay(45_000)
        }
    }
    LaunchedEffect(target) {
        model.refreshUnits(target.student, target.day, target.section)
    }
    DisposableEffect(target.student, target.day, target.section) {
        val stop = model.listenAnswers(target.student, target.day, target.section)
        onDispose { stop() }
    }
    LaunchedEffect(model.regionReading) {
        val row = model.regionReading ?: return@LaunchedEffect
        readings[row.key] = row
        answerKey = row.key
        model.regionReading = null
    }
    fun openQuestion(index: Int) {
        val next = questions.getOrNull(index) ?: return
        val opening = !immerse
        val leaving = board.fresh()
        if (dirty && tool == InkTool.Draw && leaving.isNotEmpty() && sheet != next.sheet) {
            val savedList = toSavedStrokes(leaving, questions, sheet)
            for (s in savedList) if (s.id.isNotBlank()) ownStrokeIds.add(s.id)
            model.saveStrokes(target.student, target.day, target.section, sheet, savedList)
            board.markSaved()
            dirty = false
        }
        immerse = true
        immerseAt = index
        zoomRegion = next
        showBoard = false
        if (opening) tool = InkTool.Draw
        if (sheet != next.sheet) sheet = next.sheet
    }
    fun closeZoom() {
        zoomRegion = null
        immerse = false
    }
    fun keepStroke() {
        val fresh = board.fresh()
        if (!dirty || tool != InkTool.Draw || fresh.isEmpty()) return
        val savedList = toSavedStrokes(fresh, questions, sheet)
        val join = inkJoin.value
        var sent = false
        for (stroke in fresh) {
            if (stroke.id.isNotBlank()) ownStrokeIds.add(stroke.id)
            if (join != null && !join.closed && stroke.id.isNotBlank() && stroke.points.isNotEmpty()) {
                sent = join.offerTracked(strokeMessage("end", stroke)) || sent
            }
        }
        model.saveStrokes(target.student, target.day, target.section, sheet, savedList, publish = !sent)
        board.markSaved()
        dirty = false
    }
    fun commitErase() {
        if (eraserHits.isEmpty() && erasedBoardIds.isEmpty()) return
        val hits = if (eraserHits.size > 2) simplifyOffsets(eraserHits, 0.3f) else eraserHits.toList()
        eraserHits.clear()
        val extraIds = erasedBoardIds.toMutableList()
        erasedBoardIds.clear()
        extraIds.addAll(remote.erase(hits))
        var nextDoc = inkDoc
        val (afterNear, removedNear) = nextDoc.withoutNear(hits, ERASER_MM)
        nextDoc = afterNear
        for (id in extraIds) nextDoc = nextDoc.withoutId(id)
        val removed = removedNear + extraIds.size
        Trace.event("erase", "sheet=$sheet hits=${hits.size} removed=$removed")
        val join = inkJoin.value
        val live = join != null && !join.closed
        if (live && hits.isNotEmpty()) {
            val pts = org.json.JSONArray()
            for (hit in hits) pts.put(org.json.JSONArray().put(hit.x.toDouble()).put(hit.y.toDouble()))
            join?.offerTracked(JSONObject().put("op", "erase").put("pts", pts).put("radius", ERASER_MM.toDouble()))
        }
        if (removed > 0) {
            inkDoc = nextDoc
            val combined = combineDocWithBoard(nextDoc, board, remote, questions, sheet)
            model.persistInkDoc(target.student, target.day, target.section, sheet, combined, publish = !live)
        }
        hasInk = board.strokes.isNotEmpty() || remote.strokes.isNotEmpty() || inkDoc.hasInk
    }
    fun undoInk() {
        val last = board.strokes.lastOrNull()
        val join = inkJoin.value
        val live = join != null && !join.closed
        if (last != null) {
            board.dropLast()
            if (last.id.isNotBlank()) join?.offerTracked(JSONObject().put("op", "drop").put("id", last.id))
            if (last.saved) {
                val nextDoc = inkDoc.withoutId(last.id)
                inkDoc = nextDoc
                val combined = combineDocWithBoard(nextDoc, board, remote, questions, sheet)
                model.persistInkDoc(target.student, target.day, target.section, sheet, combined, publish = !live)
            }
            hasInk = board.strokes.isNotEmpty() || remote.strokes.isNotEmpty() || inkDoc.hasInk
            Trace.event("undo", "live sheet=$sheet saved=${last.saved}")
            return
        }
        val (nextDoc, removed) = inkDoc.withoutLast()
        if (removed != null) {
            inkDoc = nextDoc
            if (removed.id.isNotBlank()) join?.offerTracked(JSONObject().put("op", "drop").put("id", removed.id))
            model.persistInkDoc(target.student, target.day, target.section, sheet, nextDoc, publish = !live)
        }
        hasInk = board.strokes.isNotEmpty() || remote.strokes.isNotEmpty() || inkDoc.hasInk
        Trace.event("undo", "saved sheet=$sheet strokes=${inkDoc.strokes.size}")
    }
    val canUndo = hasInk || board.strokes.isNotEmpty() || inkDoc.hasInk
    LaunchedEffect(target, sheet, inkLoaded) {
        if (!inkLoaded) return@LaunchedEffect
        val kind = model.sheetKind(target.student, target.day, target.section, sheet)
        val asked = questions.count { it.sheet == sheet }
        Trace.event(
            "open",
            "d=${target.day} s=${target.section} sheet=$sheet kind=$kind bg=${background.length} ink=${inkDoc.sourceBytes} q=$asked strokes=${inkDoc.strokes.size} fills=${inkDoc.fillCount()} pts=${inkDoc.totalPoints()} extra=${inkDoc.extraRaw.length} lossy=${inkDoc.lossy}",
        )
    }
    LaunchedEffect(sheet, canvas, scale, expanded) {
        if (canvas.width <= 0 || canvas.height <= 0) return@LaunchedEffect
        val frame = sheetFrame(canvas, scale, pan.value, expanded)
        Trace.event(
            "frame",
            "sheet=$sheet canvas=${canvas.width}x${canvas.height} frame=${frame.left.toInt()},${frame.top.toInt()} ${frame.width.toInt()}x${frame.height.toInt()} scale=$scale",
        )
    }
    Box(modifier = Modifier.fillMaxSize()) {
    if (model.updateNote.isNotEmpty()) {
        Text(
            text = model.updateNote,
            modifier = Modifier
                .align(Alignment.TopCenter)
                .zIndex(3f)
                .padding(Dimens.gap)
                .background(MaterialTheme.colorScheme.surface),
            fontSize = Dimens.textSm,
            color = MaterialTheme.colorScheme.onSurface,
        )
    }
    Row(modifier = Modifier.fillMaxSize()) {
            Column(
                modifier = Modifier
                    .width(Dimens.rail)
                    .fillMaxHeight()
                    .zIndex(2f)
                    .background(MaterialTheme.colorScheme.background)
                    .border(1.dp, MaterialTheme.colorScheme.outline)
                    .padding(Dimens.gap),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Column(
                    modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    RailButton(Icons.Filled.Menu, "Menú") {
                        Trace.event("menu", "open")
                        onMenu()
                    }
                    RailButton(Icons.Filled.Fullscreen, "Pantalla completa", pressed = expanded) { expanded = !expanded }
                    RailButton(Icons.Filled.PanTool, "Mover", pressed = tool == InkTool.Pan) {
                        tool = InkTool.Pan
                        Trace.event("tool", "pan")
                    }
                    RailButton(Icons.Filled.Print, "Imprimir", enabled = words.isNotBlank()) {
                        val send = Intent(Intent.ACTION_SEND).apply {
                            type = "text/plain"
                            putExtra(Intent.EXTRA_TEXT, words)
                        }
                        context.startActivity(Intent.createChooser(send, "Imprimir"))
                    }
                    if (target.day.isNotBlank() && target.section.isNotBlank()) {
                        RailButton(Icons.Filled.Rule, "Criterios generales") { showGeneralCriteria = true }
                    }
                    RailButton(Icons.Filled.CloudUpload, "Guardar en el servidor", enabled = !model.busy) {
                        val fresh = board.fresh()
                        val extra = toSavedStrokes(fresh, questions, sheet)
                        if (fresh.isNotEmpty()) {
                            board.markSaved()
                            dirty = false
                        }
                        model.publishSheet(target.student, target.day, target.section, sheet, extra)
                    }
                    RailButton(Icons.Filled.CloudDownload, "Bajar del servidor", enabled = !model.busy) {
                        Trace.event("pull", "sheet=$sheet")
                        model.pullPublished(target.student, target.day, target.section, sheet)
                    }
                    SyncButton(syncLive, syncWaiting) { showCloud = true }
                }
                Box(contentAlignment = Alignment.Center) {
                    RailButton(
                        Icons.Filled.Draw,
                        "Lápiz",
                        pressed = immerse && tool == InkTool.Draw,
                        enabled = questions.isNotEmpty(),
                    ) {
                        if (immerse) {
                            tool = InkTool.Draw
                            Trace.event("tool", "draw")
                        } else {
                            openQuestion(0)
                        }
                    }
                }
                Column(
                    modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    if (target.day.isNotBlank() && target.section.isNotBlank()) {
                        RailButton(Icons.Filled.SmartToy, "Criterios de esta clase") { showClassCriteria = true }
                    }
                    RailButton(
                        Icons.Filled.CalendarViewWeek,
                        "Clases",
                        pressed = showBoard,
                    ) { showBoard = !showBoard }
                    RailButton(Icons.Filled.Compare, "Comparación", pressed = model.classCompare != null, enabled = !model.busy) {
                        model.openClassCompare(target.day, target.section)
                    }
                    for (index in marks) {
                        RailMark("H$index", pressed = sheet == index) {
                            sheet = index
                            zoomRegion = null
                            immerse = false
                            Trace.event("page", "$index")
                        }
                    }
                    RailButton(
                        Icons.Filled.FactCheck,
                        "revisar",
                        enabled = !model.busy && !model.reviewOpen && marks.isNotEmpty(),
                    ) {
                        val liveSnapshot = board.strokes.toList() + remote.strokes.toList()
                        val currentSheet = sheet
                        scope.launch {
                            val pages = withContext(Dispatchers.Default) {
                                val indexes = model.activitySheets(target.student, target.day, target.section).ifEmpty { marks }
                                indexes.mapNotNull { index ->
                                    val bg = model.sheetText(target.student, target.day, target.section, index, false)
                                    if (!bg.contains("<svg")) return@mapNotNull null
                                    val doc = loadSavedInkFile(model.inkFile(target.student, target.day, target.section, index))
                                    val live = if (index == currentSheet) {
                                        liveSnapshot.filter { it.id.isBlank() || !doc.containsId(it.id) }
                                    } else {
                                        emptyList()
                                    }
                                    sheetPng(bg, doc, live)
                                }
                            }
                            if (pages.isNotEmpty()) model.reviewClass(target.student, target.day, target.section, pages)
                        }
                    }
                    if (model.role == "admin") {
                        Text(
                            text = deepSeek.ifBlank { "…" },
                            fontSize = Dimens.textSm,
                            color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.7f),
                            textAlign = TextAlign.Center,
                            modifier = Modifier.width(Dimens.button),
                        )
                    }
                }
            }
            Box(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxHeight()
                    .zIndex(0f)
                    .clipToBounds(),
            ) {
                if (showBoard) {
                    ClassBoard(
                        model = model,
                        student = target.student,
                        initialWeek = ((target.day.toIntOrNull() ?: 1) + 4) / 5,
                        onClose = { showBoard = false },
                        onOpen = { day, section, page ->
                            showBoard = false
                            val wanted = page.coerceAtLeast(1)
                            val ready = model.sheetText(target.student, day, section, wanted, false).contains("<svg")
                            Trace.event("pick", "d=$day s=$section p=$wanted ready=$ready")
                            if (day == target.day && section == target.section && ready) {
                                sheet = wanted
                            } else {
                                model.pullSheet(target.student, day, section, wanted)
                            }
                        },
                    )
                } else if (zoomRegion == null) {
                    SheetStage(
                        missing = "Día ${target.day} · ${sectionLabel(target.section)}",
                        backgroundSvg = background,
                        inkDoc = inkDoc,
                        photoSheet = photoSheet,
                        onPhoto = { photoAsk = true },
                        board = board,
                        remote = remote,
                        scale = scale,
                        pan = pan.value,
                        expanded = expanded,
                        dark = dark,
                        hits = emptyList(),
                        tool = tool,
                        readings = readings,
                        penSeen = penSeen,
                        onCanvas = { canvas = it },
                        onDown = { start ->
                            val point = pagePoint(start, canvas, scale, pan.value, expanded)
                            val index = questions.indexOfFirst {
                                val band = if (it.promptH > 0f) it.promptH else it.h
                                it.sheet == sheet &&
                                    point.x >= it.x && point.x <= it.x + it.w &&
                                    point.y >= it.y && point.y <= it.y + band
                            }
                            if (index >= 0) {
                                armInk.value = false
                                openQuestion(index)
                            } else {
                                armInk.value = true
                                if (tool == InkTool.Draw && canInk) {
                                    Trace.event("gesture", tool.name)
                                    board.add(InkStroke(mutableListOf(point), color, strokeWidthMm, brush, theme = if (dark) "dark" else "light"))
                                    board.strokes.lastOrNull()?.let {
                                        if (it.id.isNotBlank()) ownStrokeIds.add(it.id)
                                        inkJoin.value?.offer(strokeMessage("begin", it))
                                    }
                                    dirty = true
                                    hasInk = true
                                } else if (tool == InkTool.Erase && canInk) {
                                    eraserHits.clear()
                                    erasedBoardIds.clear()
                                    eraserHits.add(point)
                                    erasedBoardIds.addAll(board.erase(listOf(point)))
                                    Trace.event("down", "erase sheet=$sheet mm=${fmtMm(point.x)},${fmtMm(point.y)} px=${start.x.toInt()},${start.y.toInt()} canvas=${canvas.width}x${canvas.height}")
                                }
                            }
                        },
                        onSamples = { samples, drag ->
                            if (armInk.value && zoomRegion == null) {
                                when (tool) {
                                    InkTool.Pan -> pan.value += drag
                                    InkTool.Draw -> if (canInk) {
                                        val mapped = samples.map { pagePoint(it, canvas, scale, pan.value, expanded) }
                                        board.append(mapped)
                                        board.strokes.lastOrNull()?.let { inkJoin.value?.offer(pointsMessage(it.id, mapped)) }
                                    }
                                    InkTool.Erase -> if (canInk) {
                                        val points = samples.map { pagePoint(it, canvas, scale, pan.value, expanded) }
                                        eraserHits.addAll(points)
                                        erasedBoardIds.addAll(board.erase(points))
                                    }
                                }
                            }
                        },
                        onReject = {
                            if (tool == InkTool.Draw) {
                                board.dropLast()
                                hasInk = board.strokes.isNotEmpty() || inkDoc.hasInk
                            }
                        },
                        onUp = {
                            if (tool == InkTool.Erase) commitErase() else keepStroke()
                        },
                    )
                }
                val region = zoomRegion
                if (!showBoard && region != null) {
                    ZoomPanel(
                        region = region,
                        questions = questions,
                        immerse = immerse,
                        immerseAt = immerseAt,
                        readings = readings,
                        background = background,
                        inkDoc = inkDoc,
                        board = board,
                        remote = remote,
                        hasInk = canUndo,
                        tool = tool,
                        inkColor = color,
                        widthMm = strokeWidthMm,
                        brush = brush,
                        canInk = canInk,
                        dark = dark,
                        penSeen = penSeen,
                        busy = model.busy,
                        onClose = { closeZoom() },
                        onPick = { openQuestion(it) },
                        onPrev = { if (immerseAt > 0) openQuestion(immerseAt - 1) },
                        onNext = {
                            if (immerseAt >= questions.lastIndex) closeZoom() else openQuestion(immerseAt + 1)
                        },
                        onStrokeStart = { point ->
                            if (canInk && tool == InkTool.Draw) {
                                board.add(InkStroke(mutableListOf(point), color, strokeWidthMm, brush, theme = if (dark) "dark" else "light"))
                                board.strokes.lastOrNull()?.let {
                                    if (it.id.isNotBlank()) ownStrokeIds.add(it.id)
                                    inkJoin.value?.offer(strokeMessage("begin", it))
                                }
                                dirty = true
                                hasInk = true
                            }
                        },
                        onStrokeTo = { points ->
                            if (canInk && tool == InkTool.Draw) {
                                board.append(points)
                                board.strokes.lastOrNull()?.let { inkJoin.value?.offer(pointsMessage(it.id, points)) }
                            }
                        },
                        onErase = { points, start ->
                            if (canInk && tool == InkTool.Erase) {
                                if (start) {
                                    eraserHits.clear()
                                    erasedBoardIds.clear()
                                    val point = points.firstOrNull()
                                    if (point != null) {
                                        Trace.event("down", "erase-zoom sheet=$sheet mm=${fmtMm(point.x)},${fmtMm(point.y)}")
                                    }
                                }
                                eraserHits.addAll(points)
                                erasedBoardIds.addAll(board.erase(points))
                            }
                        },
                        onReject = {
                            if (tool == InkTool.Draw) {
                                board.dropLast()
                                hasInk = board.strokes.isNotEmpty() || inkDoc.hasInk
                            }
                        },
                        onUp = {
                            if (tool == InkTool.Erase) commitErase() else keepStroke()
                        },
                        onTool = { tool = it },
                        onColor = { showColor = true },
                        onUndo = { undoInk() },
                        onReview = {
                            val live = (board.strokes + remote.strokes).filter { it.id.isBlank() || !inkDoc.containsId(it.id) }
                            val docSnap = inkDoc
                            val bgSnap = background
                            scope.launch {
                                val png = withContext(Dispatchers.Default) { regionPng(bgSnap, docSnap, live, region) }
                                model.reviewRegion(
                                    target.student,
                                    target.day,
                                    target.section,
                                    region.sheet.toString(),
                                    region.id,
                                    png,
                                    questionKey(region),
                                )
                            }
                        },
                        onScore = { answerKey = questionKey(region) },
                    )
                }
                model.classCompare?.let { compare ->
                    ClassCompareOverlay(
                        compare = compare,
                        busy = model.busy,
                        onClose = { model.closeClassCompare() },
                        onOpenClass = { day, section ->
                            model.closeClassCompare()
                            showBoard = false
                            if (day.toString() == target.day && section == target.section) {
                                sheet = 1
                            } else {
                                model.pullSheet(target.student, day.toString(), section, 1)
                            }
                        },
                    )
                }
        val shown = answerKey?.let { readings[it] }
        if (shown != null) {
            NoteDialog("Revisión por IA", onClose = { answerKey = null }) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(Dimens.radius),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                ) {
                    Column(
                        modifier = Modifier.padding(Dimens.space),
                        verticalArrangement = Arrangement.spacedBy(Dimens.space),
                    ) {
                        Text("Te quedó en ${shown.score} de 100", fontSize = Dimens.textTitle)
                        Text(
                            "100 quiere decir que está todo lo que la pregunta pide.",
                            fontSize = Dimens.textLg,
                        )
                        if (shown.prompt.isNotBlank()) {
                            Text(shown.prompt, fontSize = Dimens.textLg, fontWeight = FontWeight.Bold)
                        }
                        kidLines(shown).forEach { line ->
                            Text(line, fontSize = Dimens.textLg)
                        }
                        val bitmap = remember(shown.image) { readingBitmap(shown.image) }
                        if (bitmap != null) {
                            Text("Este es el dibujo que se miró.", fontSize = Dimens.textLg)
                            Image(
                                bitmap = bitmap.asImageBitmap(),
                                contentDescription = "El dibujo",
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }
                val clipboard = LocalClipboardManager.current
                var copied by remember(shown.steps) { mutableStateOf(false) }
                Button(
                    onClick = {
                        val log = shown.steps.trim().ifBlank { "No hay pasos guardados de esta revisión." }
                        clipboard.setText(AnnotatedString(log))
                        copied = true
                    },
                ) {
                    Text(if (copied) "Copiado" else "Copiar el proceso", fontSize = Dimens.textMd)
                }
            }
        }
        if (photoAsk) {
            AlertDialog(
                onDismissRequest = { photoAsk = false },
                title = { Text("Cargar imagen", fontSize = Dimens.textMd) },
                text = {
                    Column {
                        TextButton(onClick = {
                            photoAsk = false
                            pickPhoto.launch("image/*")
                        }) { Text("Cargar del dispositivo") }
                        TextButton(onClick = {
                            photoAsk = false
                            allowCamera.launch(Manifest.permission.CAMERA)
                        }) { Text("Tomar foto") }
                    }
                },
                confirmButton = {
                    TextButton(onClick = { photoAsk = false }) { Text("Cerrar") }
                },
            )
        }
        if (model.regionReviewNote.isNotBlank()) {
            NoteDialog("Revisar", model.regionReviewNote) { model.regionReviewNote = "" }
        }
        if (showColor) {
            NoteDialog("Color", onClose = { showColor = false }) {
                inkColors.chunked(12).forEach { line ->
                    Row {
                        line.forEach { hex ->
                            Box(
                                modifier = Modifier
                                    .size(16.dp)
                                    .background(hexColor(hex))
                                    .clickable {
                                        color = hexColor(hex)
                                        showColor = false
                                    },
                            )
                        }
                    }
                }
            }
        }
        if (showCloud) {
            NoteDialog(
                "Progreso de guardado",
                syncLabel(syncLive, syncWaiting) + "\n\n" + model.notice.ifBlank { "Sin envíos todavía." },
            ) { showCloud = false }
        }
        if (showClassCriteria) {
            ClassCriteriaDialog(model, target.day, target.section) { showClassCriteria = false }
        }
        if (showGeneralCriteria) {
            GeneralCriteriaDialog(model, target.section) { showGeneralCriteria = false }
        }
            }
        }
        if (model.reviewOpen) {
            ReviewProgressOverlay(model)
        }
    }
}

private fun syncLabel(live: Boolean, waiting: Int): String = when {
    waiting > 0 && !live -> "Sin conexión. $waiting cambio(s) esperan en este teléfono y salen solos al volver la red."
    waiting > 0 -> "Enviando $waiting cambio(s) al servidor."
    live -> "Todo guardado en el servidor."
    else -> "Conectando con el servidor."
}

// Same states and colors as the web rail: live green, sending accent, offline red, connecting muted.
@Composable
private fun SyncButton(live: Boolean, waiting: Int, onClick: () -> Unit) {
    val image = when {
        waiting > 0 && !live -> Icons.Filled.CloudOff
        waiting > 0 -> Icons.Filled.Sync
        live -> Icons.Filled.CloudDone
        else -> Icons.Filled.Cloud
    }
    val tint = when {
        waiting > 0 && !live -> Color(0xFFB91C1C)
        waiting > 0 -> MaterialTheme.colorScheme.primary
        live -> Color(0xFF22C55E)
        else -> MaterialTheme.colorScheme.outline
    }
    Box {
        RailButton(image, syncLabel(live, waiting), tint = tint, onClick = onClick)
        if (waiting > 0) {
            Text(
                text = if (waiting > 99) "99" else waiting.toString(),
                fontSize = Dimens.textSm,
                color = MaterialTheme.colorScheme.onBackground,
                modifier = Modifier.align(Alignment.BottomEnd),
            )
        }
    }
}

@Composable
private fun ReviewProgressOverlay(model: com.homeschoolvzla.shell.ShellViewModel) {
    LaunchedEffect(model.reviewOpen, model.reviewStep) {
        model.reviewWait = 0
        while (model.reviewOpen) {
            delay(1000)
            if (model.reviewOpen) model.reviewWait += 1
        }
    }
    val fraction = if (model.reviewTotal > 0) {
        (model.reviewDone.toFloat() / model.reviewTotal.toFloat()).coerceIn(0f, 1f)
    } else {
        0f
    }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .zIndex(40f)
            .background(Color.Black.copy(alpha = 0.45f))
            .clickable(enabled = true, onClick = {}),
        contentAlignment = Alignment.Center,
    ) {
        Surface(
            modifier = Modifier.padding(Dimens.space).fillMaxWidth(),
            shape = RoundedCornerShape(Dimens.radius),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        ) {
            Column(
                modifier = Modifier.padding(Dimens.space),
                verticalArrangement = Arrangement.spacedBy(Dimens.gap),
            ) {
                Text(model.reviewTitle, fontSize = Dimens.textLg)
                Text(model.reviewStep, fontSize = Dimens.textMd)
                Text(
                    "En este paso desde hace ${model.reviewWait} s",
                    fontSize = Dimens.textSm,
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.7f),
                )
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(8.dp)
                        .background(MaterialTheme.colorScheme.outline, RoundedCornerShape(Dimens.radius)),
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxHeight()
                            .fillMaxWidth(fraction)
                            .background(MaterialTheme.colorScheme.primary, RoundedCornerShape(Dimens.radius)),
                    )
                }
                Text("${model.reviewDone} de ${model.reviewTotal}", fontSize = Dimens.textSm)
                Button(onClick = { model.cancelReview() }) {
                    Text("Cancelar", fontSize = Dimens.textMd)
                }
            }
        }
    }
}

@Composable
private fun NoteDialog(title: String, body: String, onClose: () -> Unit) {
    NoteDialog(title, onClose) {
        Text(body, fontSize = Dimens.textMd)
    }
}

@Composable
private fun NoteDialog(
    title: String,
    onClose: () -> Unit,
    content: @Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit,
) {
    Surface(
        modifier = Modifier.padding(Dimens.space).fillMaxSize(),
        shape = RoundedCornerShape(Dimens.radius),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Column(
            modifier = Modifier.padding(Dimens.space),
            verticalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(text = title, fontSize = Dimens.textLg, modifier = Modifier.weight(1f))
                RailButton(Icons.Filled.Close, "Cerrar", onClick = onClose)
            }
            Column(
                modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(Dimens.gap),
                content = content,
            )
        }
    }
}

@Composable
private fun ClassCriteriaDialog(
    model: ShellViewModel,
    day: String,
    section: String,
    onClose: () -> Unit,
) {
    LaunchedEffect(day, section) { model.loadOneClassCriteria(day, section) }
    val saved = remember(model.oneClassCriteria) {
        val lines = runCatching { JSONObject(model.oneClassCriteria).optJSONArray("lines") }.getOrNull()
        buildList {
            if (lines != null) {
                for (i in 0 until lines.length()) add(lines.optString(i))
            }
        }
    }
    var drafts by remember(saved) { mutableStateOf(saved) }
    NoteDialog("Criterios de esta clase", onClose) {
        if (model.role != "admin") ReadOnlyCriteria(saved)
        else drafts.forEachIndexed { index, line ->
            var text by remember(saved, index, line) { mutableStateOf(line) }
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
            ) {
                OutlinedTextField(
                    value = text,
                    onValueChange = { text = it },
                    modifier = Modifier.weight(1f).onFocusChanged { focus ->
                        if (!focus.isFocused && text.trim() != line.trim() && index in drafts.indices) {
                            val next = drafts.toMutableList()
                            if (text.isBlank()) next.removeAt(index) else next[index] = text.trim()
                            drafts = next
                            model.saveOneClassCriteria(day, section, next)
                        }
                    },
                    label = { Text("Criterio ${index + 1}", fontSize = Dimens.textSm) },
                    textStyle = TextStyle(fontSize = Dimens.textMd),
                    enabled = !model.busy,
                )
                RailButton(Icons.Filled.Delete, "Quitar criterio", enabled = !model.busy) {
                    if (index in drafts.indices) {
                        val next = drafts.toMutableList()
                        next.removeAt(index)
                        drafts = next
                        model.saveOneClassCriteria(day, section, next)
                        Trace.event("criterion", "drop class d=$day s=$section")
                    }
                }
            }
        }
        if (model.role == "admin") {
            RailButton(Icons.Filled.Add, "Añadir criterio", enabled = !model.busy) {
                drafts = drafts + ""
            }
        }
    }
}

@Composable
private fun ReadOnlyCriteria(lines: List<String>) {
    if (lines.isEmpty()) {
        Text("Ninguno.", fontSize = Dimens.textMd)
        return
    }
    lines.forEach { line -> Text(line, fontSize = Dimens.textMd) }
}

@Composable
private fun GeneralCriteriaDialog(
    model: ShellViewModel,
    section: String,
    onClose: () -> Unit,
) {
    LaunchedEffect(Unit) { model.loadCriteria() }
    val doc = remember(model.criteriaText) {
        runCatching { JSONObject(model.criteriaText) }.getOrNull()
    }
    NoteDialog("Criterios generales", onClose) {
        listOf("global" to "Todas las materias", section to sectionLabel(section)).forEach { (scope, label) ->
            Text(label, fontSize = Dimens.textLg)
            val saved = criteriaLines(doc, scope)
            if (model.role != "admin") ReadOnlyCriteria(saved) else EditableGeneralCriteria(model, doc, scope, saved)
        }
    }
}

@Composable
private fun EditableGeneralCriteria(model: ShellViewModel, doc: JSONObject?, scope: String, saved: List<String>) {
    var drafts by remember(saved) { mutableStateOf(saved) }
    drafts.forEachIndexed { index, line ->
        var text by remember(saved, index, line) { mutableStateOf(line) }
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            OutlinedTextField(
                value = text,
                onValueChange = { text = it },
                modifier = Modifier.weight(1f).onFocusChanged { focus ->
                    if (!focus.isFocused && text.trim() != line.trim() && index in drafts.indices) {
                        val next = drafts.toMutableList()
                        if (text.isBlank()) next.removeAt(index) else next[index] = text.trim()
                        drafts = next
                        saveLines(model, doc, scope, next)
                    }
                },
                label = { Text("Criterio ${index + 1}", fontSize = Dimens.textSm) },
                textStyle = TextStyle(fontSize = Dimens.textMd),
                enabled = !model.busy && doc != null,
            )
            RailButton(Icons.Filled.Delete, "Quitar criterio", enabled = !model.busy && doc != null) {
                if (index in drafts.indices) {
                    val next = drafts.toMutableList()
                    next.removeAt(index)
                    drafts = next
                    saveLines(model, doc, scope, next)
                    Trace.event("criterion", "drop $scope")
                }
            }
        }
    }
    RailButton(Icons.Filled.Add, "Añadir criterio", enabled = !model.busy && doc != null) {
        drafts = drafts + ""
    }
}

private fun questionKey(question: ActivityQuestion) = "${question.sheet}:${question.id}"

@Composable
private fun SheetStage(
    missing: String,
    backgroundSvg: String,
    inkDoc: SavedInkDoc,
    board: StrokeBoard,
    remote: StrokeBoard,
    scale: Float,
    pan: Offset,
    expanded: Boolean,
    dark: Boolean,
    hits: List<ActivityQuestion>,
    tool: InkTool,
    readings: Map<String, RegionReading>,
    penSeen: MutableState<Boolean>,
    photoSheet: Boolean,
    onPhoto: () -> Unit,
    onCanvas: (IntSize) -> Unit,
    onDown: (Offset) -> Unit,
    onSamples: (List<Offset>, Offset) -> Unit,
    onReject: () -> Unit,
    onUp: () -> Unit,
) {
    var stage by remember { mutableStateOf(IntSize.Zero) }
    val paper by produceState<androidx.compose.ui.graphics.ImageBitmap?>(
        null,
        backgroundSvg,
        inkDoc,
        dark,
        stage,
        scale,
        pan,
        expanded,
        missing,
    ) {
        value = withContext(Dispatchers.Default) {
            renderPaper(
                missing,
                parseSvg(backgroundSvg),
                inkDoc,
                dark,
                stage,
                scale,
                pan,
                expanded,
            )
        }
    }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .clipToBounds()
            .onSizeChanged {
                stage = it
                onCanvas(it)
            }
            .pointerInput(tool, scale, pan, expanded, photoSheet) {
                if (photoSheet) {
                    detectTapGestures { tap ->
                        val hit = photoSlotAt(tap, IntSize(size.width.toInt(), size.height.toInt()), scale, pan, expanded)
                        if (hit >= 0) onPhoto()
                    }
                } else {
                    trackInk(penSeen, onDown, onSamples, onReject, onUp)
                }
            },
    ) {
        Canvas(modifier = Modifier.fillMaxSize().clipToBounds()) {
            val frame = sheetFrame(IntSize(size.width.toInt(), size.height.toInt()), scale, pan, expanded)
            if (frame.width <= 0f) return@Canvas
            val sheet = paper
            if (sheet != null) {
                drawImage(sheet)
            } else {
                drawRect(Color.White, Offset(frame.left, frame.top), androidx.compose.ui.geometry.Size(frame.width, frame.height))
            }
            if (board.tick >= 0) {
                for (stroke in board.strokes) drawLive(stroke, frame, dark)
            }
            if (remote.tick >= 0) {
                for (stroke in remote.strokes) drawLive(stroke, frame, dark)
            }
            if (sheet == null) {
                drawRect(
                    Color(0xFFDDDDDD),
                    Offset(frame.left, frame.top),
                    androidx.compose.ui.geometry.Size(frame.width, frame.height),
                    style = Stroke(width = 1f),
                )
            }
            val dash = PathEffect.dashPathEffect(floatArrayOf(8f, 6f), 0f)
            for (hit in hits) {
                val left = frame.left + hit.x / PAGE_W * frame.width
                val top = frame.top + hit.y / PAGE_H * frame.height
                val w = hit.w / PAGE_W * frame.width
                val h = hit.h / PAGE_H * frame.height
                drawRect(
                    Color.Black,
                    Offset(left, top),
                    androidx.compose.ui.geometry.Size(w, h),
                    style = Stroke(width = 2f, pathEffect = dash),
                )
                val saved = readings[questionKey(hit)]
                if (saved != null) {
                    drawRect(
                        if (saved.correct) Color(0xFF22C55E) else Color(0xFFB91C1C),
                        Offset(left + w - 28f, top),
                        androidx.compose.ui.geometry.Size(28f, 16f),
                    )
                }
            }
        }
    }
}

@Composable
private fun ZoomPanel(
    region: ActivityQuestion,
    questions: List<ActivityQuestion>,
    immerse: Boolean,
    immerseAt: Int,
    readings: Map<String, RegionReading>,
    background: String,
    inkDoc: SavedInkDoc,
    board: StrokeBoard,
    remote: StrokeBoard,
    hasInk: Boolean,
    tool: InkTool,
    inkColor: Color,
    widthMm: Float,
    brush: InkBrush,
    canInk: Boolean,
    dark: Boolean,
    penSeen: MutableState<Boolean>,
    busy: Boolean,
    onClose: () -> Unit,
    onPick: (Int) -> Unit,
    onPrev: () -> Unit,
    onNext: () -> Unit,
    onStrokeStart: (Offset) -> Unit,
    onStrokeTo: (List<Offset>) -> Unit,
    onErase: (List<Offset>, Boolean) -> Unit,
    onReject: () -> Unit,
    onUp: () -> Unit,
    onTool: (InkTool) -> Unit,
    onColor: () -> Unit,
    onUndo: () -> Unit,
    onReview: () -> Unit,
    onScore: () -> Unit,
) {
    val scroll = rememberScrollState()
    val saved = readings[questionKey(region)]
    Column(
        modifier = Modifier
            .padding(Dimens.space)
            .fillMaxSize()
            .clipToBounds()
            .background(MaterialTheme.colorScheme.surface)
            .border(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(Dimens.gap),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            if (immerse && questions.isNotEmpty()) {
                Row(
                    modifier = Modifier.weight(1f).horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    questions.forEachIndexed { index, item ->
                        val mark = readings[questionKey(item)]
                        val fill = when {
                            mark == null && index == immerseAt -> MaterialTheme.colorScheme.onSurface
                            mark == null -> Color.Transparent
                            mark?.correct == true -> Color(0xFF22C55E)
                            else -> Color(0xFFB91C1C)
                        }
                        Box(
                            modifier = Modifier
                                .size(Dimens.gap)
                                .border(
                                    1.dp,
                                    if (index == immerseAt) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.outline,
                                    CircleShape,
                                )
                                .background(fill, CircleShape)
                                .clickable { onPick(index) },
                        )
                    }
                }
            } else {
                Spacer(modifier = Modifier.weight(1f))
            }
            RailButton(
                Icons.Filled.Draw,
                "Lápiz",
                pressed = tool == InkTool.Draw,
                enabled = canInk,
            ) {
                onTool(InkTool.Draw)
            }
            Box(
                modifier = Modifier.size(Dimens.button).clickable(onClick = onColor),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    modifier = Modifier
                        .size(Dimens.icon)
                        .background(inkColor, CircleShape)
                        .border(1.dp, Color.Black, CircleShape),
                )
            }
            RailButton(Icons.Filled.CleaningServices, "Goma", pressed = tool == InkTool.Erase, enabled = canInk, tint = Color(0xFFB91C1C)) {
                onTool(InkTool.Erase)
            }
            RailButton(Icons.Filled.Undo, "Deshacer", enabled = canInk && hasInk, onClick = onUndo)
            RailButton(Icons.Filled.Close, "Cerrar", onClick = onClose)
        }
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            Column(
                modifier = Modifier.fillMaxSize().verticalScroll(scroll, enabled = tool == InkTool.Pan).padding(Dimens.space),
            ) {
                BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                    val boxH = if (region.w > 0f) maxWidth * (region.h / region.w) else maxWidth
                    var regionZoom by remember(region) { mutableFloatStateOf(1f) }
                    val pinchScope = rememberCoroutineScope()
                    var zoomStage by remember(region) { mutableStateOf(IntSize.Zero) }
                    val zoomPaper by produceState<androidx.compose.ui.graphics.ImageBitmap?>(
                        null,
                        background,
                        inkDoc,
                        dark,
                        region,
                        zoomStage,
                    ) {
                        value = withContext(Dispatchers.Default) {
                            renderZoom(
                                parseSvg(background),
                                inkDoc,
                                dark,
                                region,
                                zoomStage,
                            )
                        }
                    }
                    Canvas(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(boxH * regionZoom)
                            .onSizeChanged { zoomStage = it }
                            .pointerInput(tool, canInk, region) {
                                if (tool == InkTool.Pan) {
                                    detectTransformGestures { _, panChange, zoomChange, _ ->
                                        regionZoom = (regionZoom * zoomChange).coerceIn(1f, 6f)
                                        pinchScope.launch { scroll.scrollBy(-panChange.y) }
                                    }
                                } else {
                                    trackInk(
                                        penSeen,
                                        onDown = { start ->
                                            if (canInk) {
                                                val point = regionPoint(start, size, region)
                                                if (tool == InkTool.Erase) onErase(listOf(point), true) else onStrokeStart(point)
                                            }
                                        },
                                        onSamples = { samples, _ ->
                                            if (canInk && samples.isNotEmpty()) {
                                                val points = ArrayList<Offset>(samples.size)
                                                for (sample in samples) points.add(regionPoint(sample, size, region))
                                                if (tool == InkTool.Erase) onErase(points, false) else onStrokeTo(points)
                                            }
                                        },
                                        onReject = onReject,
                                        onUp = onUp,
                                    )
                                }
                            },
                    ) {
                        val sx = if (region.w > 0f) size.width / region.w else 1f
                        val sy = if (region.h > 0f) size.height / region.h else 1f
                        val page = Rect(
                            -region.x * sx,
                            -region.y * sy,
                            -region.x * sx + PAGE_W * sx,
                            -region.y * sy + PAGE_H * sy,
                        )
                        val raster = zoomPaper
                        if (raster != null) {
                            drawImage(raster)
                        } else {
                            drawRect(Color.White)
                        }
                        if (board.tick >= 0) {
                            for (stroke in board.strokes) drawLive(stroke, page, dark)
                        }
                        if (remote.tick >= 0) {
                            for (stroke in remote.strokes) drawLive(stroke, page, dark)
                        }
                    }
                }
            }
            if (saved != null) {
                Text(
                    text = saved.score.toString(),
                    color = if (saved.correct) Color(0xFF14281A) else Color.White,
                    fontSize = Dimens.textSm,
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .padding(Dimens.gap)
                        .background(if (saved.correct) Color(0xFF22C55E) else Color(0xFFB91C1C))
                        .clickable(onClick = onScore)
                        .padding(horizontal = Dimens.gap),
                )
            }
        }
        Row(
            modifier = Modifier.fillMaxWidth().padding(Dimens.gap),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (immerse && questions.isNotEmpty()) {
                RailButton(
                    Icons.Filled.KeyboardArrowLeft,
                    "Anterior",
                    enabled = immerseAt > 0,
                    onClick = onPrev,
                )
            } else {
                Spacer(modifier = Modifier.size(Dimens.button))
            }
            Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.Center) {
                FilledIconButton(
                    onClick = onReview,
                    enabled = !busy,
                    modifier = Modifier.size(Dimens.button),
                    colors = IconButtonDefaults.filledIconButtonColors(
                        containerColor = Color(0xFF22C55E),
                        contentColor = Color(0xFF14281A),
                    ),
                ) {
                    Icon(Icons.Filled.FactCheck, contentDescription = "revisar")
                }
            }
            if (immerse && questions.isNotEmpty()) {
                val last = immerseAt >= questions.lastIndex
                RailButton(
                    if (last) Icons.Filled.Check else Icons.Filled.KeyboardArrowRight,
                    if (last) "terminar" else "continuar",
                    onClick = onNext,
                )
            } else {
                Spacer(modifier = Modifier.size(Dimens.button))
            }
        }
    }
}

private fun regionPoint(local: Offset, stage: IntSize, region: ActivityQuestion): Offset {
    if (stage.width <= 0 || stage.height <= 0) return Offset(region.x, region.y)
    return Offset(
        (region.x + local.x / stage.width * region.w).coerceIn(region.x, region.x + region.w),
        (region.y + local.y / stage.height * region.h).coerceIn(region.y, region.y + region.h),
    )
}

private fun kidLines(row: com.homeschoolvzla.shell.RegionReading): List<String> {
    val ask = row.prompt.trim()
    val raw = row.cuento.trim()
    if (raw.isNotEmpty()) {
        return raw.lineSequence().map { it.trim() }.filter { it.isNotEmpty() && it != ask }.toList()
    }
    val wrote = row.answer.trim()
    return listOf(
        if (wrote.isEmpty()) "La raya quedó vacía. No se leyó lo que escribiste." else "Tú escribiste «$wrote».",
        if (row.correct) "Lo que escribiste es el dato que la clase pide en esa pregunta."
        else row.narration.trim().ifBlank { "Falta el hecho que la clase cuenta para esta pregunta. Vuelve a leer esa parte y escribe ese dato." },
    )
}

private fun readingBitmap(image: String): Bitmap? {
    if (image.isBlank()) return null
    val bytes = runCatching { Base64.decode(image, Base64.DEFAULT) }.getOrNull() ?: return null
    return BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
}

private fun inkLuminance(red: Float, green: Float, blue: Float): Float {
    return 0.2126f * red + 0.7152f * green + 0.0722f * blue
}

private fun paperChannel(value: Float, light: Boolean): Int {
    val channel = if (light) 1f - value else value
    return (channel * 255f).toInt().coerceIn(0, 255)
}

private fun paperColor(color: Color): Int {
    val light = inkLuminance(color.red, color.green, color.blue) >= 0.6f
    return android.graphics.Color.argb(
        (color.alpha * 255f).toInt().coerceIn(0, 255),
        paperChannel(color.red, light),
        paperChannel(color.green, light),
        paperChannel(color.blue, light),
    )
}

private fun regionPng(backgroundRaw: String, inkDoc: SavedInkDoc, strokes: List<InkStroke>, region: ActivityQuestion): ByteArray {
    val pageW = 1600
    val pageH = (PAGE_H / PAGE_W * pageW).toInt().coerceAtLeast(1)
    val page = Bitmap.createBitmap(pageW, pageH, Bitmap.Config.ARGB_8888)
    val canvas = android.graphics.Canvas(page)
    canvas.drawColor(android.graphics.Color.WHITE)
    val view = RectF(0f, 0f, pageW.toFloat(), pageH.toFloat())
    parseSvg(backgroundRaw)?.let { runCatching { paintSvg(it, canvas, view) } }
    paintSavedInkDoc(inkDoc, canvas, view, dark = false, forPaper = true)
    val paint = android.graphics.Paint().apply {
        style = android.graphics.Paint.Style.STROKE
        strokeCap = android.graphics.Paint.Cap.ROUND
        strokeJoin = android.graphics.Paint.Join.ROUND
        isAntiAlias = true
    }
    val sx = pageW / PAGE_W
    for (stroke in strokes) {
        if (stroke.points.isEmpty()) continue
        val points = if (stroke.points.size == 1) {
            listOf(stroke.points[0], stroke.points[0] + Offset(0.4f, 0f))
        } else {
            stroke.points
        }
        val path = smoothPagePath(points, pageW, pageH)
        paint.color = paperColor(stroke.color)
        paint.strokeWidth = stroke.widthMm * sx
        canvas.drawPath(path, paint)
    }
    val left = (region.x / PAGE_W * pageW).toInt().coerceIn(0, pageW - 1)
    val top = (region.y / PAGE_H * pageH).toInt().coerceIn(0, pageH - 1)
    val cropW = (region.w / PAGE_W * pageW).toInt().coerceAtLeast(1).coerceAtMost(pageW - left)
    val cropH = (region.h / PAGE_H * pageH).toInt().coerceAtLeast(1).coerceAtMost(pageH - top)
    val crop = Bitmap.createBitmap(page, left, top, cropW, cropH)
    val out = java.io.ByteArrayOutputStream()
    crop.compress(Bitmap.CompressFormat.PNG, 100, out)
    if (crop !== page) crop.recycle()
    page.recycle()
    return out.toByteArray()
}

private fun sheetPng(backgroundRaw: String, inkDoc: SavedInkDoc, strokes: List<InkStroke>): ByteArray {
    val pageW = 1600
    val pageH = (PAGE_H / PAGE_W * pageW).toInt().coerceAtLeast(1)
    val page = Bitmap.createBitmap(pageW, pageH, Bitmap.Config.ARGB_8888)
    val canvas = android.graphics.Canvas(page)
    canvas.drawColor(android.graphics.Color.WHITE)
    val view = RectF(0f, 0f, pageW.toFloat(), pageH.toFloat())
    parseSvg(backgroundRaw)?.let { runCatching { paintSvg(it, canvas, view) } }
    paintSavedInkDoc(inkDoc, canvas, view, dark = false, forPaper = true)
    val paint = android.graphics.Paint().apply {
        style = android.graphics.Paint.Style.STROKE
        strokeCap = android.graphics.Paint.Cap.ROUND
        strokeJoin = android.graphics.Paint.Join.ROUND
        isAntiAlias = true
    }
    val sx = pageW / PAGE_W
    for (stroke in strokes) {
        if (stroke.points.isEmpty()) continue
        val points = if (stroke.points.size == 1) listOf(stroke.points[0], stroke.points[0] + Offset(0.4f, 0f)) else stroke.points
        val path = smoothPagePath(points, pageW, pageH)
        paint.color = paperColor(stroke.color)
        paint.strokeWidth = stroke.widthMm * sx
        canvas.drawPath(path, paint)
    }
    val out = java.io.ByteArrayOutputStream()
    page.compress(Bitmap.CompressFormat.PNG, 100, out)
    page.recycle()
    return out.toByteArray()
}

private const val PAGE_W = 279.4f
private const val PAGE_H = 215.9f

@OptIn(ExperimentalFoundationApi::class, ExperimentalComposeUiApi::class)
private suspend fun androidx.compose.ui.input.pointer.PointerInputScope.trackInk(
    penSeen: MutableState<Boolean>,
    onDown: (Offset) -> Unit,
    onSamples: (List<Offset>, Offset) -> Unit,
    onReject: () -> Unit,
    onUp: () -> Unit = {},
) {
    awaitEachGesture {
        val first = awaitFirstDown(requireUnconsumed = false)
        val stylus = first.type == PointerType.Stylus || first.type == PointerType.Eraser
        if (stylus) penSeen.value = true
        if (!stylus && penSeen.value && first.type == PointerType.Touch) {
            first.consume()
            return@awaitEachGesture
        }
        val fromTouch = first.type == PointerType.Touch
        onDown(first.position)
        first.consume()
        var previous = first.position
        val pointer = first.id
        while (true) {
            val event = awaitPointerEvent()
            val arrived = event.changes.any { change ->
                change.pressed && (change.type == PointerType.Stylus || change.type == PointerType.Eraser)
            }
            if (arrived) penSeen.value = true
            val change = event.changes.firstOrNull { it.id == pointer } ?: break
            if (arrived && fromTouch && change.type == PointerType.Touch) {
                change.consume()
                onReject()
                break
            }
            if (penSeen.value && change.type == PointerType.Touch) {
                change.consume()
                break
            }
            if (!change.pressed) {
                onUp()
                break
            }
            val samples = ArrayList<Offset>(change.historical.size + 1)
            for (past in change.historical) samples.add(past.position)
            samples.add(change.position)
            val delta = change.position - previous
            previous = change.position
            if (samples.isNotEmpty()) onSamples(samples, delta)
            change.consume()
        }
    }
}

private fun inkInvert(): android.graphics.ColorMatrixColorFilter {
    return android.graphics.ColorMatrixColorFilter(
        android.graphics.ColorMatrix(
            floatArrayOf(
                -1f, 0f, 0f, 0f, 255f,
                0f, -1f, 0f, 0f, 255f,
                0f, 0f, -1f, 0f, 255f,
                0f, 0f, 0f, 1f, 0f,
            ),
        ),
    )
}

private fun renderPaper(
    missing: String,
    backgroundSvg: SVG?,
    inkDoc: SavedInkDoc,
    dark: Boolean,
    stage: IntSize,
    scale: Float,
    pan: Offset,
    expanded: Boolean,
): androidx.compose.ui.graphics.ImageBitmap? {
    if (stage.width <= 0 || stage.height <= 0) return null
    val frame = sheetFrame(stage, scale, pan, expanded)
    if (frame.width <= 0f) return null
    val bitmap = Bitmap.createBitmap(stage.width, stage.height, Bitmap.Config.ARGB_8888)
    val native = android.graphics.Canvas(bitmap)
    val fill = android.graphics.Paint()
    fill.color = android.graphics.Color.WHITE
    native.drawRect(frame.left, frame.top, frame.right, frame.bottom, fill)
    val view = RectF(frame.left, frame.top, frame.right, frame.bottom)
    if (dark) {
        val invert = android.graphics.Paint()
        invert.colorFilter = inkInvert()
        native.saveLayer(view, invert)
    }
    if (backgroundSvg != null) {
        runCatching { paintSvg(backgroundSvg, native, view) }
    } else {
        val paint = android.graphics.Paint()
        paint.color = android.graphics.Color.DKGRAY
        paint.textSize = frame.width / 28f
        paint.isAntiAlias = true
        native.drawText(missing, frame.left + frame.width * 0.06f, frame.top + frame.height * 0.12f, paint)
        native.drawText("Esta hoja no está en el teléfono.", frame.left + frame.width * 0.06f, frame.top + frame.height * 0.2f, paint)
    }
    if (dark) native.restore()
    paintSavedInkDoc(inkDoc, native, view, dark, forPaper = false)
    val edge = android.graphics.Paint()
    edge.style = android.graphics.Paint.Style.STROKE
    edge.color = android.graphics.Color.parseColor("#DDDDDD")
    edge.strokeWidth = 1f
    native.drawRect(frame.left, frame.top, frame.right, frame.bottom, edge)
    return bitmap.asImageBitmap()
}

private fun renderZoom(
    background: SVG?,
    inkDoc: SavedInkDoc,
    dark: Boolean,
    region: ActivityQuestion,
    stage: IntSize,
): androidx.compose.ui.graphics.ImageBitmap? {
    if (stage.width <= 0 || stage.height <= 0 || region.w <= 0f || region.h <= 0f) return null
    val bitmap = Bitmap.createBitmap(stage.width, stage.height, Bitmap.Config.ARGB_8888)
    val native = android.graphics.Canvas(bitmap)
    native.drawColor(android.graphics.Color.WHITE)
    val sx = stage.width / region.w
    val sy = stage.height / region.h
    val view = RectF(-region.x * sx, -region.y * sy, -region.x * sx + PAGE_W * sx, -region.y * sy + PAGE_H * sy)
    if (dark) {
        val invert = android.graphics.Paint()
        invert.colorFilter = inkInvert()
        native.saveLayer(view, invert)
    }
    if (background != null) runCatching { paintSvg(background, native, view) }
    if (dark) native.restore()
    paintSavedInkDoc(inkDoc, native, view, dark, forPaper = false)
    return bitmap.asImageBitmap()
}

private fun newShotUri(context: android.content.Context): Uri {
    val dir = File(context.filesDir, "camera").apply { mkdirs() }
    return FileProvider.getUriForFile(context, "${context.packageName}.files", File(dir, "shot.jpg"))
}

private data class PhotoSlot(val x: Float, val y: Float, val w: Float, val h: Float)

private fun photoSlots(): List<PhotoSlot> {
    val margin = 10f
    val gutter = 20f
    val colW = (PAGE_W - 2f * margin - gutter) / 2f
    val leftX = margin
    val rightX = margin + colW + gutter
    val bodyTop = 18f
    val maxY = PAGE_H - 10f
    val gap = 4f
    val rows = 3
    val rowH = (maxY - bodyTop - gap * (rows - 1)) / rows
    val out = ArrayList<PhotoSlot>(rows * 2)
    for (x in floatArrayOf(leftX, rightX)) {
        for (i in 0 until rows) out.add(PhotoSlot(x, bodyTop + i * (rowH + gap), colW, rowH))
    }
    return out
}

private fun photoSlotAt(local: Offset, stage: IntSize, userScale: Float, pan: Offset, fillWidth: Boolean): Int {
    val frame = sheetFrame(stage, userScale, pan, fillWidth)
    if (frame.width <= 0f) return -1
    photoSlots().forEachIndexed { index, slot ->
        val left = frame.left + slot.x / PAGE_W * frame.width
        val top = frame.top + slot.y / PAGE_H * frame.height
        val w = slot.w / PAGE_W * frame.width
        val h = slot.h / PAGE_H * frame.height
        if (local.x in left..(left + w) && local.y in top..(top + h)) return index
    }
    return -1
}

private fun sheetFrame(stage: IntSize, userScale: Float, pan: Offset, fillWidth: Boolean): Rect {
    if (stage.width <= 0 || stage.height <= 0) return Rect.Zero
    val zoom = userScale.coerceIn(0.25f, 12f)
    val aspect = PAGE_W / PAGE_H
    var width = stage.width.toFloat()
    var height = width / aspect
    if (!fillWidth && height > stage.height) {
        height = stage.height.toFloat()
        width = height * aspect
    }
    width *= zoom
    height *= zoom
    val left = (stage.width - width) / 2f + pan.x
    val top = (stage.height - height) / 2f + pan.y
    return Rect(left, top, left + width, top + height)
}

private fun pagePoint(local: Offset, stage: IntSize, userScale: Float, pan: Offset, fillWidth: Boolean): Offset {
    val frame = sheetFrame(stage, userScale, pan, fillWidth)
    if (frame.width <= 0f || frame.height <= 0f) return Offset.Zero
    return Offset(
        (local.x - frame.left) / frame.width * PAGE_W,
        (local.y - frame.top) / frame.height * PAGE_H,
    )
}

private fun parseSvg(raw: String): SVG? {
    if (raw.length > INK_SVG_SAFE || !raw.contains("<svg")) return null
    return runCatching { SVG.getFromString(raw) }.getOrNull()
}

private fun paintSvg(svg: SVG, canvas: android.graphics.Canvas, view: RectF) {
    svg.setDocumentWidth(view.width())
    svg.setDocumentHeight(view.height())
    svg.renderToCanvas(canvas, view)
}

private fun androidx.compose.ui.graphics.drawscope.DrawScope.drawLive(stroke: InkStroke, frame: Rect, dark: Boolean) {
    if (stroke.points.isEmpty() || frame.width <= 0f) return
    val color = seenColor(stroke.color, strokeTheme(stroke), dark)
    fun placed(point: Offset): Offset {
        return Offset(
            frame.left + point.x / PAGE_W * frame.width,
            frame.top + point.y / PAGE_H * frame.height,
        )
    }
    val width = stroke.widthMm / PAGE_W * frame.width
    if (stroke.points.size == 1) {
        drawCircle(color, radius = width / 2f, center = placed(stroke.points[0]))
        return
    }
    val path = Path()
    val points = stroke.points
    val first = placed(points[0])
    path.moveTo(first.x, first.y)
    if (points.size == 2) {
        val end = placed(points[1])
        path.lineTo(end.x, end.y)
    } else {
        for (index in 1 until points.size - 1) {
            val at = placed(points[index])
            val next = placed(points[index + 1])
            path.quadraticBezierTo(at.x, at.y, (at.x + next.x) / 2f, (at.y + next.y) / 2f)
        }
        val last = placed(points[points.size - 1])
        path.lineTo(last.x, last.y)
    }
    drawPath(path, color, style = Stroke(width = width, cap = StrokeCap.Round, join = StrokeJoin.Round))
}

private fun smoothPagePath(points: List<Offset>, pageW: Int, pageH: Int): android.graphics.Path {
    val path = android.graphics.Path()
    fun x(point: Offset) = point.x / PAGE_W * pageW
    fun y(point: Offset) = point.y / PAGE_H * pageH
    path.moveTo(x(points[0]), y(points[0]))
    if (points.size == 2) {
        path.lineTo(x(points[1]), y(points[1]))
        return path
    }
    for (index in 1 until points.size - 1) {
        val at = points[index]
        val next = points[index + 1]
        path.quadTo(x(at), y(at), (x(at) + x(next)) / 2f, (y(at) + y(next)) / 2f)
    }
    path.lineTo(x(points[points.size - 1]), y(points[points.size - 1]))
    return path
}

private fun hexColor(hex: String): Color {
    val clean = hex.trim().removePrefix("#")
    val wide = if (clean.length == 3) "${clean[0]}${clean[0]}${clean[1]}${clean[1]}${clean[2]}${clean[2]}" else clean
    val value = wide.toLongOrNull(16) ?: 0x444444L
    return Color(0xFF000000 or value)
}

private const val ERASER_MM = 2.5f

private fun fmtMm(value: Float): String = String.format(java.util.Locale.US, "%.2f", value)

private fun newStrokeId(): String =
    "s" + java.util.UUID.randomUUID().toString().replace("-", "").take(16)

private fun pointArray(points: List<Offset>, max: Int): org.json.JSONArray {
    val pts = org.json.JSONArray()
    val take = if (points.size > max) points.takeLast(max) else points
    for (point in take) {
        pts.put(org.json.JSONArray().put((kotlin.math.round(point.x * 100f) / 100.0)).put(kotlin.math.round(point.y * 100f) / 100.0))
    }
    return pts
}

private fun strokeMessage(op: String, stroke: InkStroke): JSONObject {
    val msg = JSONObject()
        .put("op", op)
        .put("id", stroke.id)
        .put("color", colorHex(stroke.color))
        .put("width", stroke.widthMm.toDouble())
        .put("theme", strokeTheme(stroke))
    if (op == "end") msg.put("pts", pointArray(stroke.points, 4000))
    return msg
}

private fun pointsMessage(id: String, points: List<Offset>): JSONObject {
    return JSONObject().put("op", "points").put("id", id).put("pts", pointArray(points, 48))
}

private fun jsonPoints(msg: JSONObject): List<Offset> {
    val raw = msg.optJSONArray("pts") ?: return emptyList()
    val out = ArrayList<Offset>(raw.length())
    for (index in 0 until raw.length()) {
        val pair = raw.optJSONArray(index) ?: continue
        out.add(Offset(pair.optDouble(0).toFloat(), pair.optDouble(1).toFloat()))
    }
    return out
}

private fun toSavedStrokes(strokes: List<InkStroke>, questions: List<ActivityQuestion>, sheet: Int): List<SavedStroke> {
    val out = ArrayList<SavedStroke>(strokes.size)
    for (stroke in strokes) {
        if (stroke.points.isEmpty()) continue
        val reduced = if (stroke.points.size > 2) simplifyOffsets(stroke.points, INK_SIMPLIFY_EPS_MM) else stroke.points.toList()
        if (reduced.size != stroke.points.size) {
            stroke.points.clear()
            stroke.points.addAll(reduced)
        }
        val region = questions.firstOrNull { item ->
            item.sheet == sheet && reduced.any { point ->
                point.x >= item.x && point.x <= item.x + item.w && point.y >= item.y && point.y <= item.y + item.h
            }
        }
        out.add(
            SavedStroke(
                id = stroke.id,
                colorHex = colorHex(stroke.color),
                theme = strokeTheme(stroke),
                widthMm = stroke.widthMm,
                region = region?.id.orEmpty(),
                coords = offsetsToCoords(reduced),
            ),
        )
    }
    return out
}

private fun combineDocWithBoard(
    base: SavedInkDoc,
    board: StrokeBoard,
    remote: StrokeBoard,
    questions: List<ActivityQuestion>,
    sheet: Int,
): SavedInkDoc {
    val extra = ArrayList<InkStroke>()
    for (stroke in board.strokes) {
        if (stroke.saved && (stroke.id.isBlank() || !base.containsId(stroke.id))) {
            extra.add(stroke)
        }
    }
    for (stroke in remote.strokes) {
        if (stroke.saved && (stroke.id.isBlank() || !base.containsId(stroke.id))) {
            extra.add(stroke)
        }
    }
    if (extra.isEmpty()) return base
    var doc = base
    for (saved in toSavedStrokes(extra, questions, sheet)) {
        doc = doc.withAdded(saved)
    }
    return doc
}

private fun applyRemoteInk(
    msg: JSONObject,
    remote: StrokeBoard,
    board: StrokeBoard,
    ownIds: Set<String>,
    currentDoc: () -> SavedInkDoc,
    onDocChanged: (SavedInkDoc, Boolean) -> Unit,
    onRemoteStrokeEnd: (SavedStroke) -> Unit,
    onSnapSvg: (String) -> Unit,
    onReloadSnap: () -> Unit,
) {
    when (msg.optString("op")) {
        "begin" -> {
            val id = msg.optString("id")
            if (id.isBlank() || id in ownIds) return
            remote.remoteBegin(id, hexColor(msg.optString("color", "#444444")), msg.optDouble("width", 0.1125).toFloat(), msgTheme(msg))
        }
        "points" -> {
            val id = msg.optString("id")
            if (id.isBlank() || id in ownIds) return
            remote.remotePoints(id, jsonPoints(msg), hexColor(msg.optString("color", "#444444")), msg.optDouble("width", 0.1125).toFloat(), msgTheme(msg))
        }
        "end" -> {
            val id = msg.optString("id")
            if (id.isBlank() || id in ownIds) return
            val rawPts = jsonPoints(msg)
            if (rawPts.isEmpty()) {
                remote.removeId(id)
                return
            }
            val points = if (rawPts.size > 2) simplifyOffsets(rawPts, INK_SIMPLIFY_EPS_MM) else rawPts
            val color = hexColor(msg.optString("color", "#444444"))
            val width = msg.optDouble("width", 0.1125).toFloat()
            val theme = msgTheme(msg).ifBlank { inkThemeOf(color) }
            remote.remoteEnd(id, points, color, width, theme)
            if (!currentDoc().containsId(id)) {
                onRemoteStrokeEnd(
                    SavedStroke(
                        id = id,
                        colorHex = colorHex(color),
                        theme = theme,
                        widthMm = width,
                        region = "",
                        coords = offsetsToCoords(points),
                    ),
                )
            }
        }
        "drop" -> {
            val id = msg.optString("id")
            if (id.isBlank()) return
            remote.removeId(id)
            board.removeId(id)
            val doc = currentDoc()
            val next = doc.withoutId(id)
            if (next !== doc) onDocChanged(next, true)
        }
        "erase" -> {
            val hits = jsonPoints(msg)
            if (hits.isEmpty()) return
            remote.erase(hits)
            val boardGone = board.erase(hits)
            val doc = currentDoc()
            val (next, removed) = doc.withoutNear(hits, msg.optDouble("radius", 2.5).toFloat())
            if (removed > 0 || boardGone.isNotEmpty()) {
                onDocChanged(next, true)
            }
        }
        "hello" -> {
            val svg = msg.optString("svg")
            if (svg.contains("<svg")) {
                remote.clearAll()
                onSnapSvg(svg)
            } else if (msg.optBoolean("reload")) {
                onReloadSnap()
            }
        }
    }
}

private fun colorHex(color: Color): String {
    val red = (color.red * 255).toInt().coerceIn(0, 255)
    val green = (color.green * 255).toInt().coerceIn(0, 255)
    val blue = (color.blue * 255).toInt().coerceIn(0, 255)
    return "#%02x%02x%02x".format(red, green, blue)
}

private fun inkThemeOf(color: Color): String {
    val lum = 0.299f * color.red + 0.587f * color.green + 0.114f * color.blue
    return if (lum >= 0.6f) "dark" else "light"
}

private fun flipChannel(red: Float, green: Float, blue: Float): Color {
    val ir = 1f - red
    val ig = 1f - green
    val ib = 1f - blue
    val rr = (-0.574f * ir + 1.430f * ig + 0.144f * ib).coerceIn(0f, 1f)
    val gg = (0.426f * ir + 0.430f * ig + 0.144f * ib).coerceIn(0f, 1f)
    val bb = (0.426f * ir + 1.430f * ig - 0.856f * ib).coerceIn(0f, 1f)
    return Color(rr, gg, bb, 1f)
}

private fun strokeTheme(stroke: InkStroke): String {
    return stroke.theme.takeIf { it == "dark" || it == "light" } ?: inkThemeOf(stroke.color)
}

private fun msgTheme(msg: JSONObject): String {
    return msg.optString("theme").takeIf { it == "dark" || it == "light" }.orEmpty()
}

private fun seenColor(color: Color, theme: String, dark: Boolean): Color {
    val now = if (dark) "dark" else "light"
    return if (theme == now) color else flipChannel(color.red, color.green, color.blue)
}

private fun svgWords(svg: String): String {
    if (svg.isBlank()) return ""
    return Regex(">([^<]{2,})<")
        .findAll(svg)
        .map { it.groupValues[1].trim() }
        .filter { it.isNotEmpty() }
        .joinToString("\n")
        .take(4000)
}
