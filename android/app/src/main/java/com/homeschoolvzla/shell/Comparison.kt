package com.homeschoolvzla.shell

import org.json.JSONObject

data class ComparisonPlace(
    val title: String,
    val text: String,
    val code: String,
    val fitLabel: String,
    val stars: Int,
    val best: Boolean,
)

data class ComparisonLesson(
    val planDay: Int,
    val section: String,
    val label: String,
    val tema: String,
    val topic: String,
    val canDo: String,
    val activities: List<String>,
    val hasSheet: Boolean,
)

data class ComparisonRow(
    val id: String,
    val code: String,
    val learning: String,
    val places: List<ComparisonPlace>,
    val lesson: ComparisonLesson?,
)

data class SheetViewer(val title: String, val pages: List<String>)

data class ComparisonGroup(
    val id: String,
    val code: String,
    val title: String,
    val rows: List<ComparisonRow>,
)

data class ComparisonArea(
    val area: String,
    val title: String,
    val grade: String,
    val groups: List<ComparisonGroup>,
)

data class ComparisonLoad(val area: ComparisonArea?, val notice: String)

object ComparisonAreas {
    val all = listOf(
        "len" to "Prácticas del Lenguaje",
        "mat" to "Matemáticas",
        "cie" to "Ciencias Naturales",
        "ide" to "Identidad",
    )
}

object ComparisonJson {
    fun parse(raw: String): ComparisonArea? {
        val root = runCatching { JSONObject(raw) }.getOrNull() ?: return null
        val groupsJson = root.optJSONArray("groups") ?: return null
        val groups = buildList {
            for (i in 0 until groupsJson.length()) {
                val group = groupsJson.optJSONObject(i) ?: continue
                val rowsJson = group.optJSONArray("rows")
                val rows = buildList {
                    if (rowsJson == null) return@buildList
                    for (r in 0 until rowsJson.length()) {
                        val row = rowsJson.optJSONObject(r) ?: continue
                        val placesJson = row.optJSONArray("places")
                        val places = buildList {
                            if (placesJson == null) return@buildList
                            for (p in 0 until placesJson.length()) {
                                val place = placesJson.optJSONObject(p) ?: continue
                                add(
                                    ComparisonPlace(
                                        title = place.optString("title"),
                                        text = place.optString("text"),
                                        code = place.optString("code"),
                                        fitLabel = place.optString("fitLabel"),
                                        stars = place.optInt("stars"),
                                        best = place.optBoolean("best"),
                                    ),
                                )
                            }
                        }
                        add(
                            ComparisonRow(
                                id = row.optString("id"),
                                code = row.optString("code"),
                                learning = row.optString("learning"),
                                places = places,
                                lesson = lessonOf(row.optJSONObject("lesson")),
                            ),
                        )
                    }
                }
                add(
                    ComparisonGroup(
                        id = group.optString("id"),
                        code = group.optString("code"),
                        title = group.optString("title"),
                        rows = rows,
                    ),
                )
            }
        }
        if (groups.isEmpty()) return null
        return ComparisonArea(
            area = root.optString("area"),
            title = root.optString("title"),
            grade = root.optString("grade"),
            groups = groups,
        )
    }

    fun parseClass(raw: String): ComparisonRow? {
        val root = runCatching { JSONObject(raw) }.getOrNull() ?: return null
        val placesJson = root.optJSONArray("places") ?: return null
        if (placesJson.length() == 0) return null
        val places = buildList {
            for (index in 0 until placesJson.length()) {
                val place = placesJson.optJSONObject(index) ?: continue
                add(
                    ComparisonPlace(
                        title = place.optString("title"),
                        text = place.optString("text"),
                        code = place.optString("code"),
                        fitLabel = place.optString("fitLabel"),
                        stars = place.optInt("stars"),
                        best = place.optBoolean("best"),
                    ),
                )
            }
        }
        if (places.isEmpty()) return null
        return ComparisonRow(
            id = root.optString("id"),
            code = root.optString("code"),
            learning = root.optString("learning"),
            places = places,
            lesson = lessonOf(root.optJSONObject("lesson")),
        )
    }

    private fun lessonOf(raw: JSONObject?): ComparisonLesson? {
        if (raw == null) return null
        val activitiesJson = raw.optJSONArray("activities")
        val activities = buildList {
            if (activitiesJson == null) return@buildList
            for (i in 0 until activitiesJson.length()) {
                val line = activitiesJson.optString(i)
                if (line.isNotBlank()) add(line)
            }
        }
        return ComparisonLesson(
            planDay = raw.optInt("planDay"),
            section = raw.optString("section"),
            label = raw.optString("label"),
            tema = raw.optString("tema"),
            topic = raw.optString("topic"),
            canDo = raw.optString("canDo"),
            activities = activities,
            hasSheet = raw.optBoolean("hasSheet"),
        )
    }
}

data class ClassCompare(
    val title: String,
    val note: String,
    val unitTitle: String = "",
    val unitCode: String = "",
    val row: ComparisonRow? = null,
)

fun classCompareFrom(title: String, body: String): ClassCompare {
    val root = runCatching { JSONObject(body) }.getOrNull()
        ?: return ClassCompare(title, "No se pudo cargar la comparación.")
    val row = ComparisonJson.parseClass(body) ?: return ClassCompare(title, "Sin comparación para esta clase.")
    return ClassCompare(
        title = title,
        note = "",
        unitTitle = root.optString("unitTitle"),
        unitCode = root.optString("unitCode"),
        row = row,
    )
}

fun compareClassText(body: String): String {
    val root = runCatching { JSONObject(body) }.getOrNull()
        ?: return "No se pudo cargar la comparación."
    val places = root.optJSONArray("places")
    if (places == null || places.length() == 0) return "Sin comparación para esta clase."
    return buildString {
        val learning = root.optString("learning")
        if (learning.isNotBlank()) appendLine(learning)
        for (index in 0 until places.length()) {
            val place = places.optJSONObject(index) ?: continue
            val title = place.optString("title")
            if (title.isNotBlank()) appendLine(title)
            val meta = listOf(place.optString("fitLabel"), place.optString("code"))
                .filter { it.isNotBlank() }
                .joinToString(" · ")
            if (meta.isNotBlank()) appendLine(meta)
            val text = place.optString("text")
            if (text.isNotBlank()) appendLine(text)
            appendLine()
        }
    }.trim().ifBlank { "Sin comparación para esta clase." }
}

fun starMarks(count: Int): String {
    val filled = count.coerceIn(0, 5)
    return "●".repeat(filled) + "○".repeat(5 - filled)
}
