package com.homeschoolvzla.shell

import org.json.JSONObject
import java.io.File
import java.util.UUID

/**
 * Files under [root] (context.filesDir). [writeDoc] and [writeBytes] are user
 * writes: they keep the local file and append a queue job. Server copies use
 * [importText] and [importBytes] and are not queued.
 */
class LocalStore(private val root: File) {
    fun writeDoc(collection: String, id: String, jsonText: String) {
        val rel = docPath(collection, id)
        writeExact(rel, jsonText.toByteArray(Charsets.UTF_8))
        enqueue("doc", rel, "PUT", syncPath(rel))
    }

    fun readDoc(collection: String, id: String): String? {
        return readText(docPath(collection, id))
    }

    fun writeBytes(relativePath: String, bytes: ByteArray) {
        val rel = normalizeRelative(relativePath)
        writeExact(rel, bytes)
        val kind = if (rel.startsWith("media/")) "media" else "bytes"
        enqueue(kind, rel, "PUT", syncPath(rel))
    }

    fun readBytes(relativePath: String): ByteArray? {
        val file = resolve(normalizeRelative(relativePath))
        return if (file.isFile) file.readBytes() else null
    }

    fun readText(relativePath: String): String? {
        val bytes = readBytes(relativePath) ?: return null
        return bytes.toString(Charsets.UTF_8)
    }

    fun importText(relativePath: String, jsonText: String) {
        writeExact(normalizeRelative(relativePath), jsonText.toByteArray(Charsets.UTF_8))
    }

    fun delete(relativePath: String) {
        resolve(normalizeRelative(relativePath)).delete()
    }

    fun importBytes(relativePath: String, bytes: ByteArray) {
        writeExact(normalizeRelative(relativePath), bytes)
    }

    fun file(relativePath: String): File = resolve(normalizeRelative(relativePath))

    fun queueFiles(): List<File> {
        val dir = File(root, "queue")
        if (!dir.isDirectory) return emptyList()
        return dir.listFiles { file -> file.isFile && file.name.endsWith(".json") }
            ?.sortedBy { it.name }
            .orEmpty()
    }

    fun docPath(collection: String, id: String): String {
        return "docs/${safeCollection(collection)}/${safeSegment(id)}.json"
    }

    fun queueJob(payload: JSONObject) {
        val id = UUID.randomUUID().toString()
        Trace.event(
            "queue",
            "${payload.optString("method")} ${payload.optString("path")} ${payload.optString("kind")}",
        )
        writeExact("queue/$id.json", payload.toString().toByteArray(Charsets.UTF_8))
    }

    private fun enqueue(kind: String, localPath: String, method: String, httpPath: String) {
        val id = UUID.randomUUID().toString()
        val payload = JSONObject()
            .put("kind", kind)
            .put("localPath", localPath)
            .put("method", method)
            .put("path", httpPath)
            .toString()
        writeExact("queue/$id.json", payload.toByteArray(Charsets.UTF_8))
    }

    private fun syncPath(localPath: String): String = "/api/android/sync/$localPath"

    private fun writeExact(relativePath: String, bytes: ByteArray) {
        val file = resolve(relativePath)
        file.parentFile?.mkdirs()
        file.writeBytes(bytes)
        if (!relativePath.startsWith("logs/")) {
            Trace.event("disk", "$relativePath ${bytes.size}")
        }
    }

    private fun resolve(relativePath: String): File {
        val clean = normalizeRelative(relativePath)
        val file = File(root, clean)
        file.parentFile?.mkdirs()
        val rootCanon = root.canonicalFile
        val canon = file.canonicalFile
        val rootPath = rootCanon.path + File.separator
        if (canon.path != rootCanon.path && !canon.path.startsWith(rootPath)) {
            throw IllegalArgumentException("ruta")
        }
        return canon
    }

    companion object {
        fun normalizeRelative(raw: String): String {
            val clean = raw.replace('\\', '/').trim().trimStart('/')
            if (clean.isEmpty() || clean.contains(':')) throw IllegalArgumentException("ruta")
            val parts = clean.split('/')
            if (parts.any { it.isEmpty() || it == "." || it == ".." }) {
                throw IllegalArgumentException("ruta")
            }
            return parts.joinToString("/")
        }

        fun safeCollection(raw: String): String {
            val name = raw.trim()
            if (!name.matches(Regex("[a-z0-9_]+"))) throw IllegalArgumentException("coleccion")
            return name
        }

        fun safeSegment(raw: String): String {
            val name = raw.trim()
            if (name.length !in 1..160) throw IllegalArgumentException("id")
            if (name == "." || name == ".." || name.contains("..")) throw IllegalArgumentException("id")
            if (!name.matches(Regex("[A-Za-z0-9][A-Za-z0-9._@+-]*"))) {
                throw IllegalArgumentException("id")
            }
            return name
        }
    }
}
