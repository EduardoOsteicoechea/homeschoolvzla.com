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
        val viewId = "${LocalStore.safeSegment(student)}_${LocalStore.safeSegment(day)}_${LocalStore.safeSegment(section)}"
        store.importText(store.docPath("homework_view", viewId), rawJson)
        val obj = JSONObject(rawJson)
        val backgrounds = mutableListOf<File>()
        val sheets = obj.optJSONArray("sheets") ?: JSONArray()
        for (i in 0 until sheets.length()) {
            val sheet = sheets.optJSONObject(i) ?: continue
            val svg = stringField(sheet, "backgroundSvg") ?: continue
            val index = intField(sheet, "index", i + 1)
            if (!validIndex(index)) continue
            val file = saveBackgroundAt(student, day, section, index, svg)
            backgrounds.add(file)
            if (backgrounds.size == 1) saveBackground(student, day, section, svg)
        }
        val inks = obj.optJSONArray("inks") ?: JSONArray()
        for (i in 0 until inks.length()) {
            val ink = inks.optJSONObject(i) ?: continue
            val svg = stringField(ink, "svg") ?: continue
            val index = intField(ink, "index", i + 1)
            if (!validIndex(index)) continue
            saveInk(student, day, section, index, svg)
        }
        pdfBytes(obj)?.let { downloadPdf(student, day, section, it) }
        return backgrounds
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
