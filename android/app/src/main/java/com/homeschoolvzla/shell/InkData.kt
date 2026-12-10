package com.homeschoolvzla.shell

import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import androidx.compose.ui.geometry.Offset
import com.caverock.androidsvg.SVG
import java.io.File
import java.io.FileInputStream
import java.io.InputStreamReader
import java.io.Reader
import java.io.StringReader
import java.util.Locale

const val INK_PAGE_W = 279.4f
const val INK_PAGE_H = 215.9f
const val INK_SVG_SAFE = 120_000
const val INK_SIMPLIFY_EPS_MM = 0.03f
const val INK_FILL_EPS_MM = 0.1f
private const val INK_RAW_D_MAX = 262_144
private const val INK_EXTRA_CHUNK = 100_000

class SavedStroke(
    val id: String,
    val colorHex: String,
    val theme: String,
    val widthMm: Float,
    val region: String,
    val coords: FloatArray,
    val fillAlpha: Float = 0f,
) {
    val filled: Boolean
        get() = fillAlpha > 0f

    val minX: Float
    val minY: Float
    val maxX: Float
    val maxY: Float

    init {
        var loX = Float.POSITIVE_INFINITY
        var loY = Float.POSITIVE_INFINITY
        var hiX = Float.NEGATIVE_INFINITY
        var hiY = Float.NEGATIVE_INFINITY
        var i = 0
        while (i + 1 < coords.size) {
            val x = coords[i]
            val y = coords[i + 1]
            if (x < loX) loX = x
            if (x > hiX) hiX = x
            if (y < loY) loY = y
            if (y > hiY) hiY = y
            i += 2
        }
        if (!loX.isFinite()) {
            minX = 0f
            minY = 0f
            maxX = 0f
            maxY = 0f
        } else {
            minX = loX
            minY = loY
            maxX = hiX
            maxY = hiY
        }
    }

    val pointCount: Int
        get() = coords.size / 2

    fun hitsRegion(box: ActivityQuestion): Boolean {
        if (region.isNotEmpty()) return region == box.id
        if (maxX < box.x || minX > box.x + box.w || maxY < box.y || minY > box.y + box.h) return false
        var i = 0
        while (i + 1 < coords.size) {
            val x = coords[i]
            val y = coords[i + 1]
            if (x >= box.x && x <= box.x + box.w && y >= box.y && y <= box.y + box.h) return true
            i += 2
        }
        return false
    }

    fun nearHits(hits: List<Offset>, radiusMm: Float): Boolean {
        if (hits.isEmpty() || coords.size < 2) return false
        val limit = radiusMm * radiusMm
        var hitMinX = Float.POSITIVE_INFINITY
        var hitMinY = Float.POSITIVE_INFINITY
        var hitMaxX = Float.NEGATIVE_INFINITY
        var hitMaxY = Float.NEGATIVE_INFINITY
        for (h in hits) {
            if (h.x < hitMinX) hitMinX = h.x
            if (h.x > hitMaxX) hitMaxX = h.x
            if (h.y < hitMinY) hitMinY = h.y
            if (h.y > hitMaxY) hitMaxY = h.y
        }
        if (maxX + radiusMm < hitMinX || minX - radiusMm > hitMaxX || maxY + radiusMm < hitMinY || minY - radiusMm > hitMaxY) {
            return false
        }
        var i = 0
        while (i + 1 < coords.size) {
            val x = coords[i]
            val y = coords[i + 1]
            for (h in hits) {
                val dx = x - h.x
                val dy = y - h.y
                if (dx * dx + dy * dy <= limit) return true
            }
            i += 2
        }
        return false
    }
}

class SavedInkDoc(
    val strokes: List<SavedStroke>,
    val extraRaw: String = "",
    val sourceBytes: Int = 0,
    val version: Int = 0,
    val lossy: Boolean = false,
) {
    val hasInk: Boolean
        get() = strokes.isNotEmpty() || extraRaw.contains("<path")

    private val ids: HashSet<String> by lazy {
        val out = HashSet<String>(strokes.size * 2)
        for (stroke in strokes) {
            if (stroke.id.isNotBlank()) out.add(stroke.id)
        }
        out
    }

    fun totalPoints(): Int {
        var total = 0
        for (stroke in strokes) total += stroke.pointCount
        return total
    }

    fun fillCount(): Int {
        var total = 0
        for (stroke in strokes) if (stroke.filled) total += 1
        return total
    }

    fun containsId(id: String): Boolean {
        if (id.isBlank()) return false
        return ids.contains(id)
    }

    fun withAdded(stroke: SavedStroke): SavedInkDoc {
        val next = ArrayList<SavedStroke>(strokes.size + 1)
        val replacing = containsId(stroke.id)
        for (existing in strokes) {
            if (!replacing || existing.id != stroke.id) next.add(existing)
        }
        next.add(stroke)
        return SavedInkDoc(next, extraRaw, sourceBytes, version + 1, lossy)
    }

    fun withoutId(id: String): SavedInkDoc {
        if (!containsId(id)) return this
        val next = ArrayList<SavedStroke>(strokes.size)
        for (stroke in strokes) {
            if (stroke.id != id) next.add(stroke)
        }
        return SavedInkDoc(next, extraRaw, sourceBytes, version + 1, lossy)
    }

    fun withoutLast(): Pair<SavedInkDoc, SavedStroke?> {
        if (strokes.isEmpty()) return this to null
        val last = strokes[strokes.lastIndex]
        val next = strokes.subList(0, strokes.lastIndex).toList()
        return SavedInkDoc(next, extraRaw, sourceBytes, version + 1, lossy) to last
    }

    fun withoutNear(hits: List<Offset>, radiusMm: Float): Pair<SavedInkDoc, Int> {
        if (hits.isEmpty() || strokes.isEmpty()) return this to 0
        val next = ArrayList<SavedStroke>(strokes.size)
        var removed = 0
        for (stroke in strokes) {
            if (stroke.nearHits(hits, radiusMm)) removed += 1 else next.add(stroke)
        }
        return if (removed > 0) {
            SavedInkDoc(next, extraRaw, sourceBytes, version + 1, lossy) to removed
        } else {
            this to 0
        }
    }

    fun forRegion(box: ActivityQuestion): SavedInkDoc {
        val kept = ArrayList<SavedStroke>()
        for (stroke in strokes) {
            if (stroke.hitsRegion(box)) kept.add(stroke)
        }
        return SavedInkDoc(kept, "", 0, version)
    }

    companion object {
        val EMPTY = SavedInkDoc(emptyList())
    }
}

fun simplifyCoords(coords: FloatArray, size: Int, epsMm: Float): FloatArray {
    val count = size / 2
    if (count <= 2 || epsMm <= 0f) {
        return coords.copyOf(count * 2)
    }
    val minStep = epsMm * 0.8f
    val minSq = minStep * minStep
    val filtered = FloatArray(count * 2)
    filtered[0] = coords[0]
    filtered[1] = coords[1]
    var lastX = coords[0]
    var lastY = coords[1]
    var m = 1
    var i = 1
    while (i < count - 1) {
        val x = coords[i * 2]
        val y = coords[i * 2 + 1]
        val dx = x - lastX
        val dy = y - lastY
        if (dx * dx + dy * dy >= minSq) {
            filtered[m * 2] = x
            filtered[m * 2 + 1] = y
            lastX = x
            lastY = y
            m += 1
        }
        i += 1
    }
    filtered[m * 2] = coords[(count - 1) * 2]
    filtered[m * 2 + 1] = coords[(count - 1) * 2 + 1]
    m += 1
    if (m <= 2) {
        return filtered.copyOf(m * 2)
    }
    val keep = BooleanArray(m)
    keep[0] = true
    keep[m - 1] = true
    val epsSq = epsMm * epsMm
    var stackLo = IntArray(64)
    var stackHi = IntArray(64)
    var sp = 1
    stackLo[0] = 0
    stackHi[0] = m - 1
    while (sp > 0) {
        sp -= 1
        val lo = stackLo[sp]
        val hi = stackHi[sp]
        if (hi - lo <= 1) continue
        val ax = filtered[lo * 2]
        val ay = filtered[lo * 2 + 1]
        val bx = filtered[hi * 2]
        val by = filtered[hi * 2 + 1]
        val dx = bx - ax
        val dy = by - ay
        val lenSq = dx * dx + dy * dy
        var bestIdx = -1
        var bestDistSq = -1f
        var idx = lo + 1
        while (idx < hi) {
            val px = filtered[idx * 2]
            val py = filtered[idx * 2 + 1]
            val dSq = if (lenSq <= 1e-12f) {
                val ex = px - ax
                val ey = py - ay
                ex * ex + ey * ey
            } else {
                val rawT = ((px - ax) * dx + (py - ay) * dy) / lenSq
                val t = if (rawT < 0f) 0f else if (rawT > 1f) 1f else rawT
                val ex = px - (ax + t * dx)
                val ey = py - (ay + t * dy)
                ex * ex + ey * ey
            }
            if (dSq > bestDistSq) {
                bestDistSq = dSq
                bestIdx = idx
            }
            idx += 1
        }
        if (bestIdx >= 0 && bestDistSq > epsSq) {
            keep[bestIdx] = true
            if (sp + 2 > stackLo.size) {
                stackLo = stackLo.copyOf(stackLo.size * 2)
                stackHi = stackHi.copyOf(stackHi.size * 2)
            }
            stackLo[sp] = lo
            stackHi[sp] = bestIdx
            sp += 1
            stackLo[sp] = bestIdx
            stackHi[sp] = hi
            sp += 1
        }
    }
    var keptCount = 0
    for (k in 0 until m) {
        if (keep[k]) keptCount += 1
    }
    val out = FloatArray(keptCount * 2)
    var outIdx = 0
    for (k in 0 until m) {
        if (keep[k]) {
            out[outIdx] = filtered[k * 2]
            out[outIdx + 1] = filtered[k * 2 + 1]
            outIdx += 2
        }
    }
    return out
}

fun simplifyOffsets(points: List<Offset>, epsMm: Float = INK_SIMPLIFY_EPS_MM): List<Offset> {
    if (points.size <= 2 || epsMm <= 0f) return points.toList()
    val raw = FloatArray(points.size * 2)
    for (i in points.indices) {
        raw[i * 2] = points[i].x
        raw[i * 2 + 1] = points[i].y
    }
    val reduced = simplifyCoords(raw, raw.size, epsMm)
    val out = ArrayList<Offset>(reduced.size / 2)
    var i = 0
    while (i + 1 < reduced.size) {
        out.add(Offset(reduced[i], reduced[i + 1]))
        i += 2
    }
    return out
}

fun offsetsToCoords(points: List<Offset>): FloatArray {
    val out = FloatArray(points.size * 2)
    for (i in points.indices) {
        out[i * 2] = points[i].x.coerceIn(0f, INK_PAGE_W)
        out[i * 2 + 1] = points[i].y.coerceIn(0f, INK_PAGE_H)
    }
    return out
}

fun fileHasPathTag(file: File): Boolean {
    if (!file.isFile || file.length() == 0L) return false
    val needle = "<path"
    var matched = 0
    val buf = ByteArray(4096)
    return runCatching {
        FileInputStream(file).use { input ->
            while (true) {
                val n = input.read(buf)
                if (n <= 0) break
                for (i in 0 until n) {
                    val b = buf[i].toInt() and 0xFF
                    val c = if (b in 'A'.code..'Z'.code) (b + 32).toChar() else b.toChar()
                    if (c == needle[matched]) {
                        matched += 1
                        if (matched == needle.length) return@use true
                    } else {
                        matched = if (c == needle[0]) 1 else 0
                    }
                }
            }
            false
        }
    }.getOrDefault(false)
}

private class FloatBuf {
    var data = FloatArray(256)
    var size = 0

    fun clear() {
        size = 0
    }

    fun add(value: Float) {
        if (size == data.size) {
            data = data.copyOf(data.size * 2)
        }
        data[size] = value
        size += 1
    }
}

private class CharStream(private val reader: Reader) {
    private val buf = CharArray(8192)
    private var pos = 0
    private var len = 0
    private var pushed = -2

    fun next(): Int {
        if (pushed != -2) {
            val c = pushed
            pushed = -2
            return c
        }
        if (pos >= len) {
            len = reader.read(buf)
            pos = 0
            if (len <= 0) return -1
        }
        val c = buf[pos].code
        pos += 1
        return c
    }

    fun unread(c: Int) {
        pushed = c
    }
}

fun loadSavedInkFile(file: File): SavedInkDoc {
    if (!file.isFile || file.length() == 0L) return SavedInkDoc.EMPTY
    val bytes = file.length().coerceAtMost(Int.MAX_VALUE.toLong()).toInt()
    return runCatching {
        InputStreamReader(FileInputStream(file), Charsets.UTF_8).use { reader ->
            parseSavedInkReader(reader, bytes)
        }
    }.getOrDefault(SavedInkDoc.EMPTY)
}

fun parseSavedInkString(raw: String): SavedInkDoc {
    if (raw.isEmpty() || !raw.contains("<path", ignoreCase = true)) return SavedInkDoc.EMPTY
    return runCatching {
        StringReader(raw).use { reader ->
            parseSavedInkReader(reader, raw.length)
        }
    }.getOrDefault(SavedInkDoc.EMPTY)
}

private fun parseSavedInkReader(reader: Reader, sourceBytes: Int): SavedInkDoc {
    val stream = CharStream(reader)
    val strokes = ArrayList<SavedStroke>(64)
    val extra = StringBuilder()
    val coords = FloatBuf()
    val attrName = StringBuilder(32)
    val attrVal = StringBuilder(128)
    val largeSource = sourceBytes > INK_SVG_SAFE
    val moves = IntBuf()
    var lossy = false
    while (true) {
        val ch = stream.next()
        if (ch < 0) break
        if (ch != '<'.code) continue
        val c1 = stream.next()
        if (c1 != 'p'.code && c1 != 'P'.code) {
            if (c1 >= 0) stream.unread(c1)
            continue
        }
        val c2 = stream.next()
        if (c2 != 'a'.code && c2 != 'A'.code) continue
        val c3 = stream.next()
        if (c3 != 't'.code && c3 != 'T'.code) continue
        val c4 = stream.next()
        if (c4 != 'h'.code && c4 != 'H'.code) continue
        val c5 = stream.next()
        if (c5 < 0) break
        if (c5 != ' '.code && c5 != '\t'.code && c5 != '\n'.code && c5 != '\r'.code && c5 != '/'.code && c5 != '>'.code) {
            continue
        }
        stream.unread(c5)
        if (!readPathTag(stream, coords, moves, attrName, attrVal, largeSource, strokes, extra)) lossy = true
    }
    if (largeSource && strokes.isNotEmpty()) {
        var total = 0
        for (s in strokes) if (!s.filled) total += s.pointCount
        if (total > 40_000) {
            val tighter = ArrayList<SavedStroke>(strokes.size)
            for (s in strokes) {
                if (s.filled || s.pointCount <= 16) {
                    tighter.add(s)
                } else {
                    tighter.add(SavedStroke(s.id, s.colorHex, s.theme, s.widthMm, s.region, simplifyCoords(s.coords, s.coords.size, 0.25f)))
                }
            }
            return SavedInkDoc(tighter, extra.toString(), sourceBytes, 1, lossy)
        }
    }
    return SavedInkDoc(strokes, extra.toString(), sourceBytes, 1, lossy)
}

private class IntBuf {
    var data = IntArray(8)
    var size = 0

    fun clear() {
        size = 0
    }

    fun add(value: Int) {
        if (size == data.size) data = data.copyOf(data.size * 2)
        data[size] = value
        size += 1
    }
}

private class PathD {
    var simple = true
    var closed = false
    var raw: String? = null
    var overflow = false
}

private fun isHexColor(value: String): Boolean {
    val raw = value.trim()
    if (!raw.startsWith("#") || (raw.length != 4 && raw.length != 7)) return false
    for (i in 1 until raw.length) {
        val c = raw[i]
        if (c !in '0'..'9' && c !in 'a'..'f' && c !in 'A'..'F') return false
    }
    return true
}

private fun rebuildD(coords: FloatBuf, moves: IntBuf, closed: Boolean): String {
    val out = StringBuilder(coords.size * 6 + 16)
    var nextMove = 0
    var k = 0
    while (k + 1 < coords.size) {
        val isMove = k == 0 || (nextMove < moves.size && moves.data[nextMove] == k)
        if (isMove) {
            while (nextMove < moves.size && moves.data[nextMove] <= k) nextMove += 1
        }
        out.append(if (isMove) 'M' else 'L')
        out.append(fmtInkNum(coords.data[k])).append(' ').append(fmtInkNum(coords.data[k + 1]))
        k += 2
    }
    if (closed) out.append('Z')
    return out.toString()
}

private fun readPathTag(
    stream: CharStream,
    coords: FloatBuf,
    moves: IntBuf,
    attrName: StringBuilder,
    attrVal: StringBuilder,
    largeSource: Boolean,
    outStrokes: MutableList<SavedStroke>,
    extra: StringBuilder,
): Boolean {
    coords.clear()
    moves.clear()
    var fill = ""
    var stroke = "#444444"
    var strokeGiven = ""
    var width = 0.45f
    var theme = ""
    var strokeId = ""
    var region = ""
    var strokeOpacity = ""
    var fillOpacity = ""
    val d = PathD()
    var hasD = false
    while (true) {
        var ch = stream.next()
        while (ch == ' '.code || ch == '\t'.code || ch == '\n'.code || ch == '\r'.code || ch == '/'.code) {
            ch = stream.next()
        }
        if (ch < 0 || ch == '>'.code) break
        attrName.setLength(0)
        while (ch >= 0 && ch != '='.code && ch != ' '.code && ch != '\t'.code && ch != '\n'.code && ch != '\r'.code && ch != '/'.code && ch != '>'.code) {
            if (attrName.length < 32) attrName.append(ch.toChar())
            ch = stream.next()
        }
        while (ch == ' '.code || ch == '\t'.code || ch == '\n'.code || ch == '\r'.code) {
            ch = stream.next()
        }
        if (ch != '='.code) {
            if (ch == '>'.code || ch < 0) break
            continue
        }
        ch = stream.next()
        while (ch == ' '.code || ch == '\t'.code || ch == '\n'.code || ch == '\r'.code) {
            ch = stream.next()
        }
        if (ch != '"'.code && ch != '\''.code) {
            if (ch == '>'.code || ch < 0) break
            continue
        }
        val quote = ch
        val name = attrName.toString()
        if (name == "d") {
            readPathDStream(stream, quote, coords, moves, d)
            hasD = true
        } else if (name == "data-spine") {
            skipQuoted(stream, quote)
        } else {
            attrVal.setLength(0)
            while (true) {
                val vc = stream.next()
                if (vc < 0 || vc == quote) break
                if (attrVal.length < 128) attrVal.append(vc.toChar())
            }
            val value = attrVal.toString()
            when (name) {
                "fill" -> fill = value
                "stroke" -> {
                    strokeGiven = value
                    if (value.isNotEmpty() && !value.equals("none", ignoreCase = true)) stroke = value
                }
                "stroke-width" -> width = value.toFloatOrNull() ?: width
                "data-theme" -> theme = value
                "data-stroke" -> strokeId = value
                "data-region" -> region = value
                "stroke-opacity" -> strokeOpacity = value
                "fill-opacity" -> fillOpacity = value
            }
        }
    }
    if (!hasD) return true
    val noFill = fill.isEmpty() || fill.equals("none", ignoreCase = true)
    val noStroke = strokeGiven.isEmpty() || strokeGiven.equals("none", ignoreCase = true)
    val usable = coords.size - (coords.size % 2)
    if (noFill && d.simple && !d.closed && usable >= 2) {
        val pts = if ((largeSource || usable > 80) && usable > 4) {
            simplifyCoords(coords.data, usable, INK_SIMPLIFY_EPS_MM)
        } else {
            coords.data.copyOf(usable)
        }
        outStrokes.add(SavedStroke(strokeId, stroke, theme, width, region, pts))
        return true
    }
    if (!noFill && noStroke && d.simple && moves.size == 1 && usable >= 6 && isHexColor(fill)) {
        val opacity = fillOpacity.toFloatOrNull()?.takeIf { it.isFinite() } ?: 1f
        var pts = simplifyCoords(coords.data, usable, INK_FILL_EPS_MM)
        if (pts.size < 6) pts = coords.data.copyOf(usable)
        outStrokes.add(SavedStroke(strokeId, fill.trim(), theme, 0f, region, pts, opacity.coerceIn(0.01f, 1f)))
        return true
    }
    val rawD = if (d.simple) rebuildD(coords, moves, d.closed) else d.raw
    if (rawD.isNullOrEmpty()) return !d.overflow
    extra.append("<path d=\"").append(rawD).append("\" fill=\"").append(fill.ifEmpty { "none" })
    if (fillOpacity.isNotEmpty()) extra.append("\" fill-opacity=\"").append(fillOpacity)
    extra.append("\" stroke=\"").append(if (noStroke && !noFill) "none" else stroke)
    if (strokeOpacity.isNotEmpty()) extra.append("\" stroke-opacity=\"").append(strokeOpacity)
    extra.append("\" stroke-width=\"").append(fmtInkNum(width))
    extra.append("\" stroke-linecap=\"round\" stroke-linejoin=\"round\"")
    if (theme == "dark" || theme == "light") extra.append(" data-theme=\"").append(theme).append('"')
    if (region.isNotEmpty()) extra.append(" data-region=\"").append(region).append('"')
    if (strokeId.isNotEmpty()) extra.append(" data-stroke=\"").append(strokeId).append('"')
    extra.append("/>")
    return true
}

private fun skipQuoted(stream: CharStream, quote: Int) {
    while (true) {
        val c = stream.next()
        if (c < 0 || c == quote) break
    }
}

private fun readPathDStream(stream: CharStream, quote: Int, coords: FloatBuf, moves: IntBuf, out: PathD) {
    var rawBuf: StringBuilder? = null
    var inNum = false
    var sign = 1f
    var whole = 0f
    var frac = 0f
    var div = 1f
    var dot = false
    var hasDigit = false
    while (true) {
        val c = stream.next()
        if (c < 0 || c == quote) break
        val ch = c.toChar()
        if (!out.simple) {
            val buf = rawBuf
            if (buf != null && !out.overflow) {
                if (buf.length < INK_RAW_D_MAX) buf.append(ch) else out.overflow = true
            }
            continue
        }
        val letter = ch in 'a'..'z' || ch in 'A'..'Z'
        val afterClose = out.closed && (letter || ch in '0'..'9' || ch == '.' || ch == '-')
        if (afterClose || (letter && ch != 'M' && ch != 'L' && ch != 'Z' && ch != 'z')) {
            if (inNum && hasDigit) coords.add(sign * (whole + frac))
            inNum = false
            val rebuilt = StringBuilder(rebuildD(coords, moves, out.closed))
            rebuilt.append(ch)
            rawBuf = rebuilt
            out.simple = false
            out.closed = false
            continue
        }
        if (letter) {
            if (inNum && hasDigit) coords.add(sign * (whole + frac))
            inNum = false
            if (ch == 'M') moves.add(coords.size) else if (ch == 'Z' || ch == 'z') out.closed = true
            continue
        }
        run {
            if (ch == '-' && !inNum) {
                inNum = true
                sign = -1f
                whole = 0f
                frac = 0f
                div = 1f
                dot = false
                hasDigit = false
            } else if (ch in '0'..'9') {
                if (!inNum) {
                    inNum = true
                    sign = 1f
                    whole = 0f
                    frac = 0f
                    div = 1f
                    dot = false
                }
                hasDigit = true
                val d = (ch.code - '0'.code).toFloat()
                if (!dot) {
                    whole = whole * 10f + d
                } else {
                    div *= 10f
                    frac += d / div
                }
            } else if (ch == '.' && (!inNum || !dot)) {
                if (!inNum) {
                    inNum = true
                    sign = 1f
                    whole = 0f
                    frac = 0f
                    div = 1f
                    hasDigit = false
                }
                dot = true
            } else {
                if (inNum && hasDigit) {
                    coords.add(sign * (whole + frac))
                }
                inNum = false
                if (ch == '-') {
                    inNum = true
                    sign = -1f
                    whole = 0f
                    frac = 0f
                    div = 1f
                    dot = false
                    hasDigit = false
                }
            }
        }
    }
    if (out.simple && inNum && hasDigit) {
        coords.add(sign * (whole + frac))
    }
    if (!out.simple && !out.overflow) out.raw = rawBuf?.toString()
}

fun fmtInkNum(value: Float): String {
    val clean = if (value.isFinite()) value else 0f
    var s = String.format(Locale.US, "%.2f", clean)
    if (s.contains('.')) {
        s = s.trimEnd('0').trimEnd('.')
    }
    return if (s == "-0" || s.isEmpty()) "0" else s
}

private fun appendFillPathSvg(out: StringBuilder, stroke: SavedStroke) {
    out.append("<path d=\"")
    var i = 0
    while (i + 1 < stroke.coords.size) {
        out.append(if (i == 0) 'M' else 'L')
        out.append(fmtInkNum(stroke.coords[i]))
        out.append(' ')
        out.append(fmtInkNum(stroke.coords[i + 1]))
        i += 2
    }
    out.append("Z\" fill=\"").append(stroke.colorHex)
    if (stroke.fillAlpha < 1f) out.append("\" fill-opacity=\"").append(fmtInkNum(stroke.fillAlpha))
    out.append("\" stroke=\"none\"")
    if (stroke.theme == "dark" || stroke.theme == "light") out.append(" data-theme=\"").append(stroke.theme).append('"')
    if (stroke.region.isNotBlank()) out.append(" data-region=\"").append(stroke.region).append('"')
    if (stroke.id.isNotBlank()) out.append(" data-stroke=\"").append(stroke.id).append('"')
    out.append("/>")
}

fun appendStrokePathSvg(out: StringBuilder, stroke: SavedStroke) {
    if (stroke.coords.size < 2) return
    if (stroke.filled) {
        appendFillPathSvg(out, stroke)
        return
    }
    out.append("<path d=\"")
    var i = 0
    while (i + 1 < stroke.coords.size) {
        out.append(if (i == 0) 'M' else 'L')
        out.append(fmtInkNum(stroke.coords[i].coerceIn(0f, INK_PAGE_W)))
        out.append(' ')
        out.append(fmtInkNum(stroke.coords[i + 1].coerceIn(0f, INK_PAGE_H)))
        i += 2
    }
    if (stroke.coords.size == 2) {
        out.append('L')
        out.append(fmtInkNum((stroke.coords[0] + 0.02f).coerceIn(0f, INK_PAGE_W)))
        out.append(' ')
        out.append(fmtInkNum(stroke.coords[1].coerceIn(0f, INK_PAGE_H)))
    }
    out.append("\" fill=\"none\" stroke=\"")
    out.append(if (stroke.colorHex.startsWith("#")) stroke.colorHex else "#${stroke.colorHex}")
    out.append("\" stroke-width=\"")
    out.append(String.format(Locale.US, "%.3f", stroke.widthMm))
    out.append("\" stroke-linecap=\"round\" stroke-linejoin=\"round\"")
    if (stroke.region.isNotBlank()) out.append(" data-region=\"").append(stroke.region).append('"')
    if (stroke.id.isNotBlank()) out.append(" data-stroke=\"").append(stroke.id).append('"')
    if (stroke.theme == "dark" || stroke.theme == "light") out.append(" data-theme=\"").append(stroke.theme).append('"')
    out.append("/>")
}

fun strokeToPathSvg(stroke: SavedStroke): String {
    val sb = StringBuilder(stroke.coords.size * 7 + 128)
    appendStrokePathSvg(sb, stroke)
    return sb.toString()
}

fun buildSingleStrokeDoc(stroke: SavedStroke): String {
    val sb = StringBuilder(stroke.coords.size * 7 + 200)
    sb.append("""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 $INK_PAGE_W $INK_PAGE_H">""")
    appendStrokePathSvg(sb, stroke)
    sb.append("</svg>")
    return sb.toString()
}

fun serializeSavedInk(doc: SavedInkDoc): String {
    val sb = StringBuilder(doc.totalPoints() * 14 + doc.extraRaw.length + 128)
    sb.append("""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 $INK_PAGE_W $INK_PAGE_H">""")
    if (doc.extraRaw.isNotEmpty()) sb.append(doc.extraRaw)
    for (stroke in doc.strokes) {
        appendStrokePathSvg(sb, stroke)
    }
    sb.append("</svg>")
    return sb.toString()
}

fun appendStrokesToSvgText(raw: String, strokes: List<SavedStroke>): String {
    val end = raw.lastIndexOf("</svg>")
    if (end < 0) return serializeSavedInk(SavedInkDoc(strokes))
    val sb = StringBuilder(raw.length + strokes.size * 400)
    sb.append(raw, 0, end)
    for (stroke in strokes) {
        if (stroke.id.isBlank() || !raw.contains("data-stroke=\"${stroke.id}\"")) appendStrokePathSvg(sb, stroke)
    }
    sb.append(raw, end, raw.length)
    return sb.toString()
}

private fun parseHexRgb(hex: String): Int {
    val raw = hex.trim().removePrefix("#")
    val wide = if (raw.length == 3) "${raw[0]}${raw[0]}${raw[1]}${raw[1]}${raw[2]}${raw[2]}" else raw
    val value = wide.toLongOrNull(16) ?: 0x444444L
    return (0xFF000000L or (value and 0xFFFFFFL)).toInt()
}

private fun flipRgbInt(rgb: Int): Int {
    val red = ((rgb shr 16) and 255) / 255f
    val green = ((rgb shr 8) and 255) / 255f
    val blue = (rgb and 255) / 255f
    val ir = 1f - red
    val ig = 1f - green
    val ib = 1f - blue
    val rr = ((-0.574f * ir + 1.430f * ig + 0.144f * ib).coerceIn(0f, 1f) * 255f).toInt().coerceIn(0, 255)
    val gg = ((0.426f * ir + 0.430f * ig + 0.144f * ib).coerceIn(0f, 1f) * 255f).toInt().coerceIn(0, 255)
    val bb = ((0.426f * ir + 1.430f * ig - 0.856f * ib).coerceIn(0f, 1f) * 255f).toInt().coerceIn(0, 255)
    return android.graphics.Color.rgb(rr, gg, bb)
}

fun inkColorInt(hex: String, theme: String, dark: Boolean, forPaper: Boolean): Int {
    val base = parseHexRgb(hex)
    if (forPaper) {
        val red = ((base shr 16) and 255) / 255f
        val green = ((base shr 8) and 255) / 255f
        val blue = (base and 255) / 255f
        val lum = 0.2126f * red + 0.7152f * green + 0.0722f * blue
        if (lum < 0.6f) return base
        val rr = ((1f - red) * 255f).toInt().coerceIn(0, 255)
        val gg = ((1f - green) * 255f).toInt().coerceIn(0, 255)
        val bb = ((1f - blue) * 255f).toInt().coerceIn(0, 255)
        return android.graphics.Color.rgb(rr, gg, bb)
    }
    val now = if (dark) "dark" else "light"
    if (theme.isBlank() || theme == now) return base
    return flipRgbInt(base)
}

fun paintSavedInkDoc(
    doc: SavedInkDoc,
    canvas: Canvas,
    view: RectF,
    dark: Boolean,
    forPaper: Boolean = false,
) {
    if (!doc.hasInk) return
    var start = 0
    val raw = doc.extraRaw
    while (start < raw.length) {
        var end = raw.length
        if (end - start > INK_EXTRA_CHUNK) {
            val cut = raw.indexOf("/>", start + INK_EXTRA_CHUNK)
            end = if (cut < 0) raw.length else cut + 2
        }
        val wrapped = """<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 $INK_PAGE_W $INK_PAGE_H">${raw.substring(start, end)}</svg>"""
        start = end
        val svg = runCatching { SVG.getFromString(wrapped) }.getOrNull() ?: continue
        runCatching {
            svg.setDocumentWidth(view.width())
            svg.setDocumentHeight(view.height())
            svg.renderToCanvas(canvas, view)
        }
    }
    if (doc.strokes.isEmpty()) return
    val sx = view.width() / INK_PAGE_W
    val sy = view.height() / INK_PAGE_H
    if (sx <= 0f || sy <= 0f) return
    val visMinX = (-view.left) / sx - 4f
    val visMaxX = (canvas.width - view.left) / sx + 4f
    val visMinY = (-view.top) / sy - 4f
    val visMaxY = (canvas.height - view.top) / sy + 4f
    val paint = Paint().apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
        isAntiAlias = true
    }
    val fillPaint = Paint().apply {
        style = Paint.Style.FILL
        isAntiAlias = true
    }
    val path = Path()
    for (stroke in doc.strokes) {
        val coords = stroke.coords
        if (coords.size < 2) continue
        if (stroke.maxX < visMinX || stroke.minX > visMaxX || stroke.maxY < visMinY || stroke.minY > visMaxY) {
            continue
        }
        if (stroke.filled) {
            if (coords.size < 6) continue
            fillPaint.color = inkColorInt(stroke.colorHex, stroke.theme, dark, forPaper)
            fillPaint.alpha = (stroke.fillAlpha * 255f).toInt().coerceIn(1, 255)
            path.rewind()
            path.moveTo(view.left + coords[0] * sx, view.top + coords[1] * sy)
            var j = 2
            while (j + 1 < coords.size) {
                path.lineTo(view.left + coords[j] * sx, view.top + coords[j + 1] * sy)
                j += 2
            }
            path.close()
            canvas.drawPath(path, fillPaint)
            continue
        }
        paint.color = inkColorInt(stroke.colorHex, stroke.theme, dark, forPaper)
        paint.strokeWidth = stroke.widthMm * sx
        path.rewind()
        val x0 = view.left + coords[0] * sx
        val y0 = view.top + coords[1] * sy
        path.moveTo(x0, y0)
        val n = coords.size / 2
        if (n == 1) {
            path.lineTo(x0 + 0.02f * sx, y0)
        } else if (n == 2) {
            path.lineTo(view.left + coords[2] * sx, view.top + coords[3] * sy)
        } else {
            var i = 1
            while (i < n - 1) {
                val px = view.left + coords[i * 2] * sx
                val py = view.top + coords[i * 2 + 1] * sy
                val nx = view.left + coords[i * 2 + 2] * sx
                val ny = view.top + coords[i * 2 + 3] * sy
                path.quadTo(px, py, (px + nx) / 2f, (py + ny) / 2f)
                i += 1
            }
            path.lineTo(view.left + coords[(n - 1) * 2] * sx, view.top + coords[(n - 1) * 2 + 1] * sy)
        }
        canvas.drawPath(path, paint)
    }
}
