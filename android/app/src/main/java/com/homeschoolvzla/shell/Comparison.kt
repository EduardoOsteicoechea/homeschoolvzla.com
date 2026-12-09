package com.homeschoolvzla.shell

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Card
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import org.json.JSONObject

data class ComparisonPlace(
    val title: String,
    val text: String,
    val code: String,
    val fitLabel: String,
    val stars: Int,
    val best: Boolean,
)

data class ComparisonRow(
    val id: String,
    val code: String,
    val learning: String,
    val places: List<ComparisonPlace>,
)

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
}

@Composable
fun ComparisonScreen(
    selected: String,
    area: ComparisonArea?,
    notice: String,
    session: String,
    busy: Boolean,
    onArea: (String) -> Unit,
    onLogout: () -> Unit,
) {
    Column(
        modifier = Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing).padding(Dimens.space),
        verticalArrangement = Arrangement.spacedBy(Dimens.gap),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(text = "Comparación de programas", fontSize = Dimens.textTitle, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
            androidx.compose.material3.TextButton(onClick = onLogout, enabled = !busy) {
                Text(text = Copy.LOGOUT, fontSize = Dimens.textMd)
            }
        }
        if (session.isNotBlank()) {
            Text(text = session, fontSize = Dimens.textSm, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Text(
            text = area?.grade?.ifBlank { "3er grado" } ?: "3er grado",
            fontSize = Dimens.textMd,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            for ((id, label) in ComparisonAreas.all) {
                FilterChip(
                    selected = selected == id,
                    onClick = { if (!busy) onArea(id) },
                    enabled = !busy,
                    label = { Text(text = label, fontSize = Dimens.textSm) },
                )
            }
        }
        if (notice.isNotEmpty()) {
            Text(text = notice, fontSize = Dimens.textMd)
        }
        if (area == null) return
        LazyColumn(
            modifier = Modifier.fillMaxWidth().weight(1f),
            verticalArrangement = Arrangement.spacedBy(Dimens.space),
        ) {
            items(area.groups, key = { it.id.ifBlank { it.title } }) { group ->
                ComparisonGroupBlock(group)
            }
        }
    }
}

@Composable
private fun ComparisonGroupBlock(group: ComparisonGroup) {
    Column(verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
        Text(text = group.title, fontSize = Dimens.textLg, fontWeight = FontWeight.Bold)
        if (group.code.isNotBlank()) {
            Text(text = group.code, fontSize = Dimens.textSm, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        for (row in group.rows) {
            Card(modifier = Modifier.fillMaxWidth()) {
                Column(
                    modifier = Modifier.padding(Dimens.space),
                    verticalArrangement = Arrangement.spacedBy(Dimens.gap),
                ) {
                    if (row.learning.isNotBlank()) {
                        Text(text = row.learning, fontSize = Dimens.textMd)
                    }
                    for (place in row.places) {
                        PlaceBlock(place)
                    }
                }
            }
        }
    }
}

@Composable
private fun PlaceBlock(place: ComparisonPlace) {
    Column(verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
        Text(
            text = place.title,
            fontSize = Dimens.textMd,
            fontWeight = if (place.best) FontWeight.Bold else FontWeight.Medium,
        )
        if (place.stars > 0) {
            Text(text = stars(place.stars), fontSize = Dimens.textSm)
        }
        val meta = listOf(place.fitLabel, place.code).filter { it.isNotBlank() }.joinToString(" · ")
        if (meta.isNotBlank()) {
            Text(text = meta, fontSize = Dimens.textSm, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (place.text.isNotBlank()) {
            Text(text = place.text, fontSize = Dimens.textSm)
        }
    }
}

private fun stars(count: Int): String {
    val filled = count.coerceIn(0, 5)
    return "●".repeat(filled) + "○".repeat(5 - filled)
}
