package com.homeschoolvzla.shell

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Calculate
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronLeft
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.FitScreen
import androidx.compose.material.icons.filled.MenuBook
import androidx.compose.material.icons.filled.PanTool
import androidx.compose.material.icons.filled.Public
import androidx.compose.material.icons.filled.School
import androidx.compose.material.icons.filled.Science
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.StarBorder
import androidx.compose.material.icons.filled.ZoomIn
import androidx.compose.material.icons.filled.ZoomOut
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import kotlinx.coroutines.delay

private val subjectIcons = mapOf(
    "len" to Icons.Filled.MenuBook,
    "mat" to Icons.Filled.Calculate,
    "cie" to Icons.Filled.Science,
    "ide" to Icons.Filled.Public,
)

@Composable
fun ComparisonScreen(
    selected: String,
    area: ComparisonArea?,
    notice: String,
    busy: Boolean,
    viewer: SheetViewer?,
    onArea: (String) -> Unit,
    onOpenSheet: (Int, String, String) -> Unit,
    onCloseSheet: () -> Unit,
    onOpenClass: (Int, String) -> Unit,
) {
    var query by remember { mutableStateOf("") }
    var topicId by remember(area?.area) { mutableStateOf(area?.groups?.firstOrNull()?.id.orEmpty()) }
    val needle = query.trim()
    val topics = area?.groups.orEmpty()
    val topic = topics.firstOrNull { it.id == topicId } ?: topics.firstOrNull()
    Row(modifier = Modifier.fillMaxSize()) {
        IconRail {
            RailButton(Icons.Filled.School, "3.er grado", pressed = true, onClick = {})
            for ((id, label) in ComparisonAreas.all) {
                RailButton(
                    image = subjectIcons[id] ?: Icons.Filled.MenuBook,
                    label = label,
                    pressed = selected == id,
                    enabled = !busy,
                    onClick = { onArea(id) },
                )
            }
        }
        BoxWithConstraints(modifier = Modifier.weight(1f).fillMaxHeight()) {
            val wide = maxWidth > 520.dp
            if (wide) {
                Row(modifier = Modifier.fillMaxSize()) {
                    TopicColumn(
                        topics = topics,
                        selectedId = topic?.id.orEmpty(),
                        query = query,
                        onQuery = { query = it },
                        notice = notice,
                        onTopic = { topicId = it },
                        modifier = Modifier.width(220.dp).fillMaxHeight(),
                    )
                    DetailColumn(
                        topic = if (needle.isEmpty()) topic else null,
                        matches = if (needle.isEmpty()) emptyList() else matchingRows(topics, needle),
                        searching = needle.isNotEmpty(),
                        busy = busy,
                        onOpenSheet = onOpenSheet,
                        onOpenClass = onOpenClass,
                        modifier = Modifier.weight(1f).fillMaxHeight(),
                    )
                }
            } else {
                Column(modifier = Modifier.fillMaxSize()) {
                    TopicColumn(
                        topics = topics,
                        selectedId = topic?.id.orEmpty(),
                        query = query,
                        onQuery = { query = it },
                        notice = notice,
                        onTopic = { topicId = it },
                        modifier = Modifier.weight(1f),
                    )
                    DetailColumn(
                        topic = if (needle.isEmpty()) topic else null,
                        matches = if (needle.isEmpty()) emptyList() else matchingRows(topics, needle),
                        searching = needle.isNotEmpty(),
                        busy = busy,
                        onOpenSheet = onOpenSheet,
                        onOpenClass = onOpenClass,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
    if (viewer != null) {
        SheetDialog(viewer, onCloseSheet)
    }
}

@Composable
private fun TopicColumn(
    topics: List<ComparisonGroup>,
    selectedId: String,
    query: String,
    onQuery: (String) -> Unit,
    notice: String,
    onTopic: (String) -> Unit,
    modifier: Modifier,
) {
    Column(
        modifier = modifier.padding(horizontal = Dimens.gap),
        verticalArrangement = Arrangement.spacedBy(Dimens.gap),
    ) {
        OutlinedTextField(
            value = query,
            onValueChange = onQuery,
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            placeholder = { Text("Buscar por código, nivel, materia, tema o subtema", fontSize = Dimens.textSm) },
            textStyle = androidx.compose.ui.text.TextStyle(fontSize = Dimens.textMd),
        )
        if (notice.isNotEmpty()) {
            Text(text = notice, fontSize = Dimens.textSm)
        }
        LazyColumn(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            items(topics, key = { it.id.ifBlank { it.title } }) { group ->
                val pressed = group.id == selectedId && query.isBlank()
                if (pressed) {
                    Button(onClick = { onTopic(group.id) }, modifier = Modifier.fillMaxWidth()) {
                        Text(text = group.title, fontSize = Dimens.textSm)
                    }
                } else {
                    TextButton(onClick = { onTopic(group.id) }, modifier = Modifier.fillMaxWidth()) {
                        Text(text = group.title, fontSize = Dimens.textSm)
                    }
                }
            }
        }
    }
}

private data class Match(val group: String, val row: ComparisonRow)

private fun matchingRows(topics: List<ComparisonGroup>, needle: String): List<Match> {
    val q = needle.lowercase()
    return buildList {
        for (group in topics) {
            val groupHit = group.title.lowercase().contains(q) || group.code.lowercase().contains(q)
            for (row in group.rows) {
                val blob = listOf(row.code, row.learning, row.lesson?.tema.orEmpty(), row.lesson?.topic.orEmpty())
                    .plus(row.places.flatMap { listOf(it.title, it.code, it.text) })
                    .joinToString(" ")
                    .lowercase()
                if (groupHit || blob.contains(q)) add(Match(group.title, row))
            }
        }
    }
}

@Composable
private fun DetailColumn(
    topic: ComparisonGroup?,
    matches: List<Match>,
    searching: Boolean,
    busy: Boolean,
    onOpenSheet: (Int, String, String) -> Unit,
    onOpenClass: (Int, String) -> Unit,
    modifier: Modifier,
) {
    LazyColumn(
        modifier = modifier.padding(horizontal = Dimens.gap),
        verticalArrangement = Arrangement.spacedBy(Dimens.space),
    ) {
        if (searching && matches.isEmpty() && topic == null) {
            item { Text(text = "Sin resultados.", fontSize = Dimens.textMd) }
        } else if (matches.isNotEmpty()) {
            items(matches, key = { it.row.id.ifBlank { it.row.code + it.group } }) { match ->
                Text(text = match.group, fontSize = Dimens.textSm, fontWeight = FontWeight.Bold)
                RowCard(match.row, busy, onOpenSheet, onOpenClass)
            }
        } else if (topic != null) {
            item {
                Text(text = topic.title, fontSize = Dimens.textLg, fontWeight = FontWeight.Bold)
                if (topic.code.isNotBlank()) {
                    CodeLine(topic.code)
                }
            }
            items(topic.rows, key = { it.id.ifBlank { it.code + it.learning } }) { row ->
                RowCard(row, busy, onOpenSheet, onOpenClass)
            }
        }
    }
}

@Composable
private fun RowCard(
    row: ComparisonRow,
    busy: Boolean,
    onOpenSheet: (Int, String, String) -> Unit,
    onOpenClass: (Int, String) -> Unit,
) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(bottom = Dimens.gap),
        verticalArrangement = Arrangement.spacedBy(Dimens.gap),
    ) {
        if (row.code.isNotBlank()) CodeLine(row.code)
        if (row.learning.isNotBlank()) Text(text = row.learning, fontSize = Dimens.textMd)
        val ours = row.places.filter { it.title == "Homeschool Venezuela" }
        val countries = row.places.filter { it.title != "Homeschool Venezuela" }
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            for (place in countries) {
                Card(modifier = Modifier.width(168.dp), shape = RoundedCornerShape(Dimens.radius)) {
                    PlaceCard(place, Modifier.padding(Dimens.gap))
                }
            }
            for (place in ours) {
                Card(modifier = Modifier.width(168.dp), shape = RoundedCornerShape(Dimens.radius)) {
                    PlaceCard(place, Modifier.padding(Dimens.gap))
                }
            }
            Card(modifier = Modifier.width(180.dp), shape = RoundedCornerShape(Dimens.radius)) {
                Column(modifier = Modifier.padding(Dimens.gap)) {
                    LessonCard(row.lesson, busy, onOpenSheet, onOpenClass)
                }
            }
        }
    }
}

@Composable
private fun CodeLine(code: String) {
    val clipboard = LocalClipboardManager.current
    var copied by remember(code) { mutableStateOf(false) }
    LaunchedEffect(copied) {
        if (copied) {
            delay(1500)
            copied = false
        }
    }
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
    ) {
        Text(text = code, fontSize = Dimens.textSm, modifier = Modifier.weight(1f))
        RailButton(
            image = if (copied) Icons.Filled.Check else Icons.Filled.ContentCopy,
            label = "Copiar código",
            onClick = {
                clipboard.setText(AnnotatedString(code))
                copied = true
            },
        )
    }
}

@Composable
private fun PlaceCard(place: ComparisonPlace, modifier: Modifier = Modifier) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
        Text(
            text = place.title,
            fontSize = Dimens.textMd,
            fontWeight = if (place.best) FontWeight.Bold else FontWeight.Medium,
        )
        if (place.code.isNotBlank()) {
            Text(text = place.code, fontSize = Dimens.textSm, color = MaterialTheme.colorScheme.primary)
        }
        if (place.text.isNotBlank()) Text(text = place.text, fontSize = Dimens.textSm)
        if (place.fitLabel.isNotBlank()) {
            Text(text = place.fitLabel, fontSize = Dimens.textSm, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            repeat(5) { slot ->
                Icon(
                    imageVector = if (slot < place.stars) Icons.Filled.Star else Icons.Filled.StarBorder,
                    contentDescription = null,
                    tint = if (slot < place.stars) Color(0xFFEAB308) else MaterialTheme.colorScheme.outline,
                    modifier = Modifier.size(Dimens.gap * 2),
                )
            }
        }
    }
}

@Composable
private fun LessonCard(
    lesson: ComparisonLesson?,
    busy: Boolean,
    onOpenSheet: (Int, String, String) -> Unit,
    onOpenClass: (Int, String) -> Unit,
) {
    if (lesson == null || lesson.planDay <= 0) {
        Text(text = "Este aprendizaje no está en una clase del plan.", fontSize = Dimens.textSm)
        return
    }
    Text(text = "Clase", fontSize = Dimens.textMd, fontWeight = FontWeight.Bold)
    val head = listOf("Día ${lesson.planDay}", lesson.label).filter { it.isNotBlank() }.joinToString(" · ")
    if (head.isNotBlank()) Text(text = head, fontSize = Dimens.textSm)
    if (lesson.tema.isNotBlank()) Text(text = lesson.tema, fontSize = Dimens.textSm)
    if (lesson.topic.isNotBlank()) Text(text = lesson.topic, fontSize = Dimens.textSm)
    for (line in lesson.activities) {
        Text(text = line, fontSize = Dimens.textSm)
    }
    if (lesson.canDo.isNotBlank()) Text(text = lesson.canDo, fontSize = Dimens.textSm)
    if (lesson.hasSheet) {
        Button(
            onClick = { onOpenSheet(lesson.planDay, lesson.section, head.ifBlank { "Clase" }) },
            enabled = !busy,
        ) {
            Text("Ver la hoja", fontSize = Dimens.textMd)
        }
    } else {
        Text(text = "La hoja de esta clase todavía no está.", fontSize = Dimens.textSm)
    }
    TextButton(onClick = { onOpenClass(lesson.planDay, lesson.section) }, enabled = !busy) {
        Text("Clase", fontSize = Dimens.textMd)
    }
}

@Composable
private fun SheetDialog(viewer: SheetViewer, onClose: () -> Unit) {
    var page by remember(viewer) { mutableIntStateOf(0) }
    var scale by remember(viewer) { mutableFloatStateOf(1f) }
    var panMode by remember(viewer) { mutableStateOf(false) }
    val index = page.coerceIn(0, viewer.pages.lastIndex)
    val words = remember(viewer, index) { svgWords(viewer.pages[index]) }
    Dialog(onDismissRequest = onClose) {
        Surface(modifier = Modifier.fillMaxSize().padding(Dimens.space)) {
            Column(verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
                Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                    Text(text = viewer.title, fontSize = Dimens.textLg, modifier = Modifier.weight(1f))
                    RailButton(Icons.Filled.Close, "Cerrar", onClick = onClose)
                }
                Row {
                    RailButton(Icons.Filled.ZoomOut, "Alejar", onClick = { scale = (scale * 0.8f).coerceIn(0.25f, 6f) })
                    RailButton(Icons.Filled.ZoomIn, "Acercar", onClick = { scale = (scale * 1.25f).coerceIn(0.25f, 6f) })
                    RailButton(Icons.Filled.PanTool, "Mover", pressed = panMode, onClick = { panMode = !panMode })
                    RailButton(Icons.Filled.FitScreen, "Ajustar", onClick = { scale = 1f })
                    RailButton(
                        Icons.Filled.ChevronLeft,
                        "Hoja anterior",
                        enabled = index > 0,
                        onClick = { page = index - 1 },
                    )
                    Text(
                        text = "Hoja ${index + 1}",
                        fontSize = Dimens.textSm,
                        modifier = Modifier.align(androidx.compose.ui.Alignment.CenterVertically),
                    )
                    RailButton(
                        Icons.Filled.ChevronRight,
                        "Hoja siguiente",
                        enabled = index < viewer.pages.lastIndex,
                        onClick = { page = index + 1 },
                    )
                }
                Text(
                    text = words.ifBlank { "Esta hoja no tiene texto para mostrar." },
                    fontSize = Dimens.textMd,
                    modifier = Modifier
                        .weight(1f)
                        .verticalScroll(rememberScrollState(), enabled = panMode || scale <= 1f)
                        .graphicsLayer {
                            transformOrigin = TransformOrigin(0f, 0f)
                            scaleX = scale
                            scaleY = scale
                        },
                )
            }
        }
    }
}

@Composable
fun ClassCompareOverlay(
    compare: ClassCompare,
    busy: Boolean,
    onClose: () -> Unit,
    onOpenClass: (Int, String) -> Unit,
) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background.copy(alpha = 0.72f))
            .clickable(onClick = onClose),
        contentAlignment = Alignment.Center,
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .padding(Dimens.space)
                .clickable(interactionSource = remember { MutableInteractionSource() }, indication = null, onClick = {}),
            shape = RoundedCornerShape(Dimens.radius),
            border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        ) {
            Column(
                modifier = Modifier.padding(Dimens.space),
                verticalArrangement = Arrangement.spacedBy(Dimens.gap),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(text = compare.title, fontSize = Dimens.textMd, modifier = Modifier.weight(1f))
                    RailButton(Icons.Filled.Close, "Cerrar", onClick = onClose)
                }
                val row = compare.row
                if (row == null) {
                    Text(text = compare.note, fontSize = Dimens.textMd)
                } else {
                    Column(
                        modifier = Modifier.heightIn(max = 420.dp).verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(Dimens.gap),
                    ) {
                        val unit = listOf(compare.unitTitle, compare.unitCode).filter { it.isNotBlank() }.joinToString(" · ")
                        if (unit.isNotBlank()) Text(text = unit, fontSize = Dimens.textSm, fontWeight = FontWeight.Bold)
                        RowCard(row, busy, onOpenSheet = { _, _, _ -> }, onOpenClass = onOpenClass)
                    }
                }
            }
        }
    }
}

private fun svgWords(svg: String): String {
    if (svg.isBlank()) return ""
    return Regex(">([^<]{2,})<")
        .findAll(svg)
        .map { it.groupValues[1].trim() }
        .filter { it.isNotEmpty() }
        .joinToString("\n")
        .take(8000)
}
