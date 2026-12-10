package com.homeschoolvzla.shell

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.util.Base64
import androidx.core.content.FileProvider
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

enum class PdfOpen { Missing, Opened, NoApp }

data class ActivityQuestion(
    val sheet: Int,
    val id: String,
    val x: Float,
    val y: Float,
    val w: Float,
    val h: Float,
    val promptH: Float = 0f,
)

class SheetStore(private val store: LocalStore) {
    fun downloadPdf(student: String, day: String, section: String, bytes: ByteArray): File {
        val rel = "${dir(student, day, section)}/page.pdf"
        store.importBytes(rel, bytes)
        return store.file(rel)
    }

    fun openPdf(context: Context, student: String, day: String, section: String): PdfOpen {
        val file = pageFile(student, day, section)
        if (!file.isFile) return PdfOpen.Missing
        val authority = context.packageName + ".files"
        val uri = FileProvider.getUriForFile(context, authority, file)
        val intent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/pdf")
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        val matches = context.packageManager.queryIntentActivities(intent, PackageManager.MATCH_DEFAULT_ONLY)
        for (info in matches) {
            context.grantUriPermission(
                info.activityInfo.packageName,
                uri,
                Intent.FLAG_GRANT_READ_URI_PERMISSION,
            )
        }
        return try {
            context.startActivity(intent)
            PdfOpen.Opened
        } catch (_: ActivityNotFoundException) {
            PdfOpen.NoApp
        }
    }

    fun pageFile(student: String, day: String, section: String): File {
        return store.file("${dir(student, day, section)}/page.pdf")
    }

    fun saveBackground(student: String, day: String, section: String, svg: String): File {
        val rel = "${dir(student, day, section)}/background.svg"
        store.importText(rel, svg)
        return store.file(rel)
    }

    fun saveBackgroundAt(student: String, day: String, section: String, index: Int, svg: String): File {
        val rel = "${dir(student, day, section)}/background-$index.svg"
        store.importText(rel, svg)
        return store.file(rel)
    }

    fun saveInk(student: String, day: String, section: String, index: Int, svg: String): File {
        val rel = "${dir(student, day, section)}/ink-$index.svg"
        store.importText(rel, svg)
        return store.file(rel)
    }

    fun saveImage(id: String, bytes: ByteArray) {
        store.writeBytes("media/${LocalStore.safeSegment(id)}", bytes)
    }

    fun importHomework(student: String, day: String, section: String, rawJson: String): List<File> {
        val slim = withoutArray(rawJson, "inks")
        val viewId = "${LocalStore.safeSegment(student)}_${LocalStore.safeSegment(day)}_${LocalStore.safeSegment(section)}"
        store.importText(store.docPath("homework_view", viewId), slim)
        val obj = JSONObject(slim)
        val sheets = obj.optJSONArray("sheets") ?: JSONArray()
        val backgrounds = saveSheets(student, day, section, sheets)
        saveInks(student, day, section, rawJson)
        pdfBytes(obj)?.let { downloadPdf(student, day, section, it) }
        rememberUnits(student, day, section, sheets)
        return backgrounds
    }

    fun importBackground(student: String, day: String, section: String, rawJson: String): List<File> {
        val slim = withoutArray(rawJson, "inks")
        val viewId = "${LocalStore.safeSegment(student)}_${LocalStore.safeSegment(day)}_${LocalStore.safeSegment(section)}"
        store.importText(store.docPath("homework_view", viewId), slim)
        val obj = JSONObject(slim)
        val sheets = obj.optJSONArray("sheets") ?: JSONArray()
        val backgrounds = saveSheets(student, day, section, sheets)
        pdfBytes(obj)?.let { downloadPdf(student, day, section, it) }
        rememberUnits(student, day, section, sheets)
        return backgrounds
    }

    fun hasLocalInk(student: String, day: String, section: String): Boolean {
        val folder = runCatching { store.file(dir(student, day, section)) }.getOrNull() ?: return false
        if (!folder.isDirectory) return false
        val files = folder.listFiles { file -> file.isFile && file.name.matches(Regex("ink-\\d+\\.svg")) }.orEmpty()
        return files.any { file -> fileHasPathTag(file) }
    }

    fun localUnitRev(student: String, day: String, section: String, id: String): Int {
        val rows = readUnits(student, day, section) ?: return 0
        for (i in 0 until rows.length()) {
            val row = rows.optJSONObject(i) ?: continue
            if (row.optString("id") == id) return row.optInt("rev")
        }
        return 0
    }

    fun replaceUnit(student: String, day: String, section: String, id: String, sheet: Int, rev: Int, svg: String) {
        val safe = id.replace(Regex("[^a-zA-Z0-9_-]"), "")
        if (safe.isEmpty() || !validIndex(sheet)) return
        store.importText("${dir(student, day, section)}/unit-$safe.svg", svg)
        val rows = readUnits(student, day, section) ?: JSONArray()
        var found = false
        for (i in 0 until rows.length()) {
            val row = rows.optJSONObject(i) ?: continue
            if (row.optString("id") == id) {
                row.put("rev", rev)
                row.put("svg", svg)
                found = true
            }
        }
        if (!found) return
        store.importText("${dir(student, day, section)}/units.json", rows.toString())
        rebuildSheet(student, day, section, sheet, rows)
    }

    fun activitySheets(student: String, day: String, section: String): List<Int> {
        val meta = store.readText("${dir(student, day, section)}/sheets-meta.json") ?: return emptyList()
        val rows = runCatching { JSONArray(meta) }.getOrNull() ?: return emptyList()
        val out = mutableListOf<Int>()
        for (i in 0 until rows.length()) {
            val sheet = rows.optJSONObject(i) ?: continue
            if (sheet.optString("kind") != "actividad") continue
            out.add(intField(sheet, "index", i + 1))
        }
        return out
    }

    fun sheetKind(student: String, day: String, section: String, index: Int): String {
        val meta = store.readText("${dir(student, day, section)}/sheets-meta.json") ?: return ""
        val rows = runCatching { JSONArray(meta) }.getOrNull() ?: return ""
        for (i in 0 until rows.length()) {
            val sheet = rows.optJSONObject(i) ?: continue
            if (intField(sheet, "index", i + 1) == index) return sheet.optString("kind")
        }
        return ""
    }

    fun activityQuestions(student: String, day: String, section: String): List<ActivityQuestion> {
        val meta = store.readText("${dir(student, day, section)}/sheets-meta.json")
        val rows = if (!meta.isNullOrBlank()) {
            runCatching { JSONArray(meta) }.getOrNull()
        } else {
            val raw = store.readText(store.docPath("homework_view", viewId(student, day, section)))
            if (raw.isNullOrBlank()) null else runCatching { JSONObject(raw).optJSONArray("sheets") }.getOrNull()
        } ?: return emptyList()
        val out = mutableListOf<ActivityQuestion>()
        for (i in 0 until rows.length()) {
            val sheet = rows.optJSONObject(i) ?: continue
            if (sheet.optString("kind") != "actividad") continue
            val index = intField(sheet, "index", i + 1)
            val regions = sheet.optJSONArray("regions") ?: continue
            for (j in 0 until regions.length()) {
                val region = regions.optJSONObject(j) ?: continue
                val x = region.optDouble("x").toFloat()
                val y = region.optDouble("y").toFloat()
                val w = region.optDouble("w").toFloat()
                val h = region.optDouble("h").toFloat()
                val prompt = region.optDouble("promptH", 0.0).toFloat()
                if (!x.isFinite() || !y.isFinite() || !w.isFinite() || !h.isFinite() || w <= 0f || h <= 0f) continue
                out.add(ActivityQuestion(index, region.optString("id"), x, y, w, h, if (prompt > 0f) prompt else h))
            }
        }
        return out
    }

    fun sheetIndexes(student: String, day: String, section: String): List<Int> {
        val meta = store.readText("${dir(student, day, section)}/sheets-meta.json")
        val rows = if (!meta.isNullOrBlank()) runCatching { JSONArray(meta) }.getOrNull() else null
        if (rows != null && rows.length() > 0) {
            val out = mutableListOf<Int>()
            for (i in 0 until rows.length()) {
                val sheet = rows.optJSONObject(i) ?: continue
                val index = intField(sheet, "index", i + 1)
                if (index > 0 && validIndex(index)) out.add(index)
            }
            if (out.isNotEmpty()) return out.distinct().sorted()
        }
        val nums = localBackgrounds(student, day, section).mapNotNull { file ->
            Regex("background-(\\d+)\\.svg").find(file.name)?.groupValues?.get(1)?.toIntOrNull()
        }
        return if (nums.isNotEmpty()) nums.distinct().sorted() else listOf(1)
    }

    fun localBackgrounds(student: String, day: String, section: String): List<File> {
        val folder = runCatching { store.file(dir(student, day, section)) }.getOrNull() ?: return emptyList()
        if (!folder.isDirectory) return emptyList()
        val indexed = folder.listFiles { file ->
            file.isFile && file.name.matches(Regex("background-\\d+\\.svg"))
        }.orEmpty().sortedBy { it.name }
        if (indexed.isNotEmpty()) return indexed
        val plain = File(folder, "background.svg")
        return if (plain.isFile) listOf(plain) else emptyList()
    }

    private fun saveSheets(student: String, day: String, section: String, sheets: JSONArray): List<File> {
        writeSheetMeta(student, day, section, sheets)
        val backgrounds = mutableListOf<File>()
        val kept = mutableSetOf<String>()
        for (i in 0 until sheets.length()) {
            val sheet = sheets.optJSONObject(i) ?: continue
            val index = intField(sheet, "index", i + 1)
            val kind = sheet.optString("kind")
            val regions = sheet.optJSONArray("regions")?.length() ?: 0
            val svg = stringField(sheet, "backgroundSvg")
            if (svg == null || !validIndex(index)) {
                Trace.event("sheet-skip", "d=$day s=$section i=$index kind=$kind")
                continue
            }
            val file = saveBackgroundAt(student, day, section, index, svg)
            kept.add(file.name)
            backgrounds.add(file)
            if (backgrounds.size == 1) saveBackground(student, day, section, svg)
            Trace.event("sheet-file", "d=$day s=$section i=$index kind=$kind bytes=${svg.length} regions=$regions")
        }
        dropStaleBackgrounds(student, day, section, kept)
        Trace.event("import", "d=$day s=$section rows=${sheets.length()} files=${backgrounds.size}")
        return backgrounds
    }

    private fun dropStaleBackgrounds(student: String, day: String, section: String, kept: Set<String>) {
        val folder = runCatching { store.file(dir(student, day, section)) }.getOrNull() ?: return
        if (!folder.isDirectory) return
        val files = folder.listFiles { file ->
            file.isFile && file.name.matches(Regex("background-\\d+\\.svg"))
        }.orEmpty()
        for (file in files) {
            if (file.name in kept) continue
            if (file.delete()) Trace.event("sheet-drop", "d=$day s=$section ${file.name}")
        }
    }

    private fun viewId(student: String, day: String, section: String): String {
        return "${LocalStore.safeSegment(student)}_${LocalStore.safeSegment(day)}_${LocalStore.safeSegment(section)}"
    }

    private fun writeSheetMeta(student: String, day: String, section: String, sheets: JSONArray) {
        val meta = JSONArray()
        for (i in 0 until sheets.length()) {
            val sheet = sheets.optJSONObject(i) ?: continue
            val row = JSONObject()
            row.put("index", intField(sheet, "index", i + 1))
            row.put("kind", sheet.optString("kind"))
            row.put("regions", sheet.optJSONArray("regions") ?: JSONArray())
            meta.put(row)
        }
        store.importText("${dir(student, day, section)}/sheets-meta.json", meta.toString())
    }

    private fun rememberUnits(student: String, day: String, section: String, sheets: JSONArray) {
        val rows = JSONArray()
        for (i in 0 until sheets.length()) {
            val sheet = sheets.optJSONObject(i) ?: continue
            val units = sheet.optJSONArray("units") ?: continue
            val index = intField(sheet, "index", i + 1)
            for (j in 0 until units.length()) {
                val unit = units.optJSONObject(j) ?: continue
                val id = unit.optString("id")
                val svg = stringField(unit, "svg") ?: continue
                if (id.isEmpty()) continue
                val safe = id.replace(Regex("[^a-zA-Z0-9_-]"), "")
                store.importText("${dir(student, day, section)}/unit-$safe.svg", svg)
                rows.put(
                    JSONObject()
                        .put("id", id)
                        .put("sheet", index)
                        .put("x", unit.optDouble("x"))
                        .put("y", unit.optDouble("y"))
                        .put("rev", unit.optInt("rev", 1))
                        .put("svg", svg),
                )
            }
        }
        if (rows.length() > 0) {
            store.importText("${dir(student, day, section)}/units.json", rows.toString())
        }
    }

    private fun readUnits(student: String, day: String, section: String): JSONArray? {
        val raw = store.readText("${dir(student, day, section)}/units.json")
        if (raw.isNullOrBlank()) return null
        return runCatching { JSONArray(raw) }.getOrNull()
    }

    private fun rebuildSheet(student: String, day: String, section: String, sheet: Int, rows: JSONArray) {
        val parts = StringBuilder()
        for (i in 0 until rows.length()) {
            val row = rows.optJSONObject(i) ?: continue
            if (row.optInt("sheet") != sheet) continue
            val svg = row.optString("svg")
            val open = svg.indexOf('>')
            val inner = if (open >= 0) svg.substring(open + 1).replace(Regex("</svg>\\s*$"), "") else ""
            val id = row.optString("id").replace(Regex("[^a-zA-Z0-9_-]"), "")
            parts.append("<g id=\"").append(id).append("\" transform=\"translate(")
                .append(row.optDouble("x")).append(" ").append(row.optDouble("y")).append(")\">")
                .append(inner).append("</g>")
        }
        if (parts.isEmpty()) return
        val page = "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 279.4 215.9\"><rect width=\"279.4\" height=\"215.9\" fill=\"#ffffff\"/>$parts</svg>"
        saveBackgroundAt(student, day, section, sheet, page)
    }

    private fun dir(student: String, day: String, section: String): String {
        return "sheets/${LocalStore.safeSegment(student)}/${LocalStore.safeSegment(day)}/${LocalStore.safeSegment(section)}"
    }

    private fun validIndex(index: Int): Boolean = index in 0..500

    private fun stringField(obj: JSONObject, key: String): String? {
        if (!obj.has(key) || obj.isNull(key)) return null
        val value = obj.get(key)
        return (value as? String)?.takeIf { it.isNotEmpty() }
    }

    private fun intField(obj: JSONObject, key: String, fallback: Int): Int {
        if (!obj.has(key) || obj.isNull(key)) return fallback
        return when (val value = obj.get(key)) {
            is Number -> value.toInt()
            is String -> value.toIntOrNull() ?: fallback
            else -> fallback
        }
    }

    private fun saveInks(student: String, day: String, section: String, raw: String) {
        val token = "\"inks\":"
        val at = raw.indexOf(token)
        if (at < 0) return
        var i = at + token.length
        while (i < raw.length && raw[i].isWhitespace()) i++
        if (i >= raw.length || raw[i] != '[') return
        val end = endOfContainer(raw, i, '[', ']') ?: return
        Trace.event("inks", "d=$day s=$section begin b=${end - i}")
        var cursor = i + 1
        var count = 0
        var bytes = 0
        while (cursor < end) {
            while (cursor < end && (raw[cursor].isWhitespace() || raw[cursor] == ',')) cursor++
            if (cursor >= end || raw[cursor] == ']') break
            if (raw[cursor] != '{') break
            val stop = endOfContainer(raw, cursor, '{', '}') ?: break
            val len = stop - cursor
            if (len > INK_SVG_SAFE) {
                val written = saveLargeInkSlice(student, day, section, raw, cursor, stop, count + 1)
                if (written > 0) {
                    count += 1
                    bytes += written
                }
                cursor = stop
                continue
            }
            val slice = raw.substring(cursor, stop)
            cursor = stop
            val ink = runCatching { JSONObject(slice) }.getOrNull() ?: continue
            val svg = stringField(ink, "svg") ?: continue
            val index = intField(ink, "index", count + 1)
            if (!validIndex(index)) continue
            saveInk(student, day, section, index, svg)
            count += 1
            bytes += svg.length
        }
        Trace.event("inks", "d=$day s=$section n=$count b=$bytes")
    }

    private fun saveLargeInkSlice(
        student: String,
        day: String,
        section: String,
        raw: String,
        from: Int,
        to: Int,
        fallbackIndex: Int,
    ): Int {
        val index = extractSliceInt(raw, from, to, "\"index\":", fallbackIndex)
        if (!validIndex(index)) return 0
        val svgKey = "\"svg\":"
        val keyAt = raw.indexOf(svgKey, from)
        if (keyAt < 0 || keyAt >= to) return 0
        var i = keyAt + svgKey.length
        while (i < to && raw[i].isWhitespace()) i++
        if (i >= to || raw[i] != '"') return 0
        i += 1
        val rel = "${dir(student, day, section)}/ink-$index.svg"
        val file = store.file(rel)
        file.parentFile?.mkdirs()
        var written = 0
        runCatching {
            file.bufferedWriter(Charsets.UTF_8).use { writer ->
                while (i < to) {
                    val c = raw[i]
                    if (c == '"') break
                    if (c == '\\' && i + 1 < to) {
                        val next = raw[i + 1]
                        when (next) {
                            '"' -> { writer.write('"'.code); i += 2; written += 1 }
                            '\\' -> { writer.write('\\'.code); i += 2; written += 1 }
                            '/' -> { writer.write('/'.code); i += 2; written += 1 }
                            'n' -> { writer.write('\n'.code); i += 2; written += 1 }
                            'r' -> { writer.write('\r'.code); i += 2; written += 1 }
                            't' -> { writer.write('\t'.code); i += 2; written += 1 }
                            'u' -> {
                                if (i + 5 < to) {
                                    val code = raw.substring(i + 2, i + 6).toIntOrNull(16)
                                    if (code != null) {
                                        writer.write(code)
                                        written += 1
                                    }
                                    i += 6
                                } else {
                                    i += 2
                                }
                            }
                            else -> { writer.write(next.code); i += 2; written += 1 }
                        }
                    } else {
                        writer.write(c.code)
                        i += 1
                        written += 1
                    }
                }
            }
        }
        if (written <= 0) return 0
        Trace.event("disk", "$rel $written")
        if (file.length() > INK_SVG_SAFE) {
            val parsed = loadSavedInkFile(file)
            if (parsed.strokes.isNotEmpty() && !parsed.lossy) {
                val compact = serializeSavedInk(parsed)
                if (compact.contains("<path") && compact.length < written) {
                    store.importText(rel, compact)
                    Trace.event("ink-compact", "import d=$day s=$section i=$index from=$written to=${compact.length} strokes=${parsed.strokes.size} pts=${parsed.totalPoints()}")
                    return compact.length
                }
            }
        }
        return written
    }

    private fun extractSliceInt(raw: String, from: Int, to: Int, key: String, fallback: Int): Int {
        val at = raw.indexOf(key, from)
        if (at < 0 || at >= to) return fallback
        var i = at + key.length
        while (i < to && (raw[i].isWhitespace() || raw[i] == '"')) i++
        var value = 0
        var any = false
        while (i < to && raw[i].isDigit()) {
            value = value * 10 + (raw[i].code - '0'.code)
            any = true
            i += 1
        }
        return if (any) value else fallback
    }

    private fun withoutArray(raw: String, key: String): String {
        val token = "\"$key\":"
        val at = raw.indexOf(token)
        if (at < 0) return raw
        var i = at + token.length
        while (i < raw.length && raw[i].isWhitespace()) i++
        if (i >= raw.length || raw[i] != '[') return raw
        val end = endOfContainer(raw, i, '[', ']') ?: return raw
        return raw.substring(0, i) + "[]" + raw.substring(end)
    }

    private fun endOfContainer(raw: String, open: Int, openCh: Char, closeCh: Char): Int? {
        var depth = 0
        var inString = false
        var escape = false
        for (i in open until raw.length) {
            val c = raw[i]
            if (inString) {
                if (escape) {
                    escape = false
                    continue
                }
                if (c == '\\') {
                    escape = true
                    continue
                }
                if (c == '"') inString = false
                continue
            }
            when (c) {
                '"' -> inString = true
                openCh -> depth += 1
                closeCh -> {
                    depth -= 1
                    if (depth == 0) return i + 1
                }
            }
        }
        return null
    }

    private fun pdfBytes(obj: JSONObject): ByteArray? {
        val raw = sequenceOf("pdf", "pdfBase64", "pdf_base64")
            .mapNotNull { key -> stringField(obj, key) }
            .firstOrNull()
            ?: return null
        val decoded = runCatching { Base64.decode(raw, Base64.DEFAULT) }.getOrNull() ?: return null
        val header = decoded.copyOfRange(0, minOf(5, decoded.size)).toString(Charsets.US_ASCII)
        return if (header.startsWith("%PDF")) decoded else null
    }
}
