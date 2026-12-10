package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Abc
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material.icons.filled.Calculate
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.MenuBook
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Science
import androidx.compose.material.icons.filled.SmartToy
import androidx.compose.material.icons.filled.Translate
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.TextButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.RailButton
import com.homeschoolvzla.shell.ShellViewModel
import com.homeschoolvzla.shell.sectionLabel
import org.json.JSONObject
import java.util.Calendar
import java.util.TimeZone

private const val WEEK_COUNT = 40

private val subjects = listOf(
    "bib" to Icons.Filled.MenuBook,
    "len" to Icons.Filled.Abc,
    "ide" to Icons.Filled.Person,
    "cie" to Icons.Filled.Science,
    "mat" to Icons.Filled.Calculate,
    "eng" to Icons.Filled.Translate,
    "ia" to Icons.Filled.SmartToy,
)

@Composable
fun ClasesScreen(model: ShellViewModel) {
    Column(modifier = Modifier.fillMaxSize()) {
        WideButton("Descargar alumnos", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/students", emptyMap(), model.doc("students", "list"))
        }
        StudentChips(model)
        ClassBoard(
            model = model,
            student = model.studentKey,
            initialWeek = currentSchoolWeek(),
            onClose = null,
            onOpen = { day, section, page ->
                model.pullSheet(model.studentKey, day, section, page)
            },
            modifier = Modifier.weight(1f).fillMaxWidth(),
        )
    }
}

@Composable
fun ClassBoard(
    model: ShellViewModel,
    student: String,
    initialWeek: Int,
    onClose: (() -> Unit)?,
    onOpen: (day: String, section: String, page: Int) -> Unit,
    modifier: Modifier = Modifier.fillMaxSize(),
) {
    val catalog = if (student.isBlank()) "" else model.text(model.doc("homework", student))
    val days = jsonArray(catalog, "days")
    val byDay = remember(catalog) {
        buildMap {
            for (i in 0 until days.length()) {
                val day = days.optJSONObject(i) ?: continue
                put(day.optInt("planDay"), day)
            }
        }
    }
    var week by remember(student) { mutableIntStateOf(initialWeek.coerceIn(0, WEEK_COUNT)) }
    Column(modifier = modifier.background(MaterialTheme.colorScheme.background)) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = Dimens.gap),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (week > 0) {
                RailButton(Icons.Filled.ArrowBack, "Semanas") { week = 0 }
            }
            Text(
                text = if (week > 0) "L3er grado - S$week" else "Semanas",
                fontSize = Dimens.textMd,
                modifier = Modifier.weight(1f),
            )
            RailButton(Icons.Filled.CloudDownload, "Descargar días", enabled = !model.busy && student.isNotBlank()) {
                model.pull(
                    "/api/eoschool/curriculum/homework",
                    mapOf("studentKey" to student),
                    model.doc("homework", student),
                )
            }
            if (week == 0) {
                RailButton(Icons.Filled.CloudDownload, "Descargar 3er grado", enabled = !model.busy && student.isNotBlank()) {
                    val scope = classPairs(byDay, byDay.keys.toList())
                    model.askBase(student, scope.first, scope.second)
                }
            } else {
                val first = (week - 1) * 5 + 1
                RailButton(Icons.Filled.CloudDownload, "Descargar la semana", enabled = !model.busy && student.isNotBlank()) {
                    val scope = classPairs(byDay, (first until first + 5).toList())
                    model.askBase(student, scope.first, scope.second)
                }
            }
            if (onClose != null) RailButton(Icons.Filled.Close, "Cerrar", onClick = onClose)
        }
        if (model.confirmBase) {
            AlertDialog(
                onDismissRequest = { model.cancelBaseDownload() },
                title = { Text("Actualizar el PDF", fontSize = Dimens.textMd) },
                text = { Text("Esta clase ya tiene respuestas. Actualizar el PDF base puede descuadrarlas.", fontSize = Dimens.textSm) },
                confirmButton = {
                    TextButton(onClick = { model.confirmBaseDownload() }) { Text("Actualizar") }
                },
                dismissButton = {
                    TextButton(onClick = { model.cancelBaseDownload() }) { Text("Cancelar") }
                },
            )
        }
        if (student.isBlank()) {
            Text(
                text = "Descarga la lista de alumnos.",
                fontSize = Dimens.textSm,
                modifier = Modifier.padding(Dimens.space),
            )
            return
        }
        if (week == 0) {
            LazyVerticalGrid(
                columns = GridCells.Adaptive(48.dp),
                modifier = Modifier.fillMaxSize().padding(Dimens.gap),
                horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
                verticalArrangement = Arrangement.spacedBy(Dimens.gap),
            ) {
                items(WEEK_COUNT) { index ->
                    val number = index + 1
                    val current = number == initialWeek
                    Button(
                        onClick = { week = number },
                        modifier = Modifier.height(Dimens.button),
                        shape = RoundedCornerShape(Dimens.radius),
                        contentPadding = ButtonDefaults.TextButtonContentPadding,
                        colors = if (current) {
                            ButtonDefaults.outlinedButtonColors()
                        } else {
                            ButtonDefaults.buttonColors()
                        },
                    ) {
                        Text("s$number", fontSize = Dimens.textSm)
                    }
                }
            }
            return
        }
        val first = (week - 1) * 5 + 1
        Row(
            modifier = Modifier.fillMaxSize().horizontalScroll(rememberScrollState()).padding(Dimens.gap),
            horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            for (day in first until first + 5) {
                DayCard(
                    day = day,
                    row = byDay[day],
                    enabled = !model.busy,
                    onOpen = onOpen,
                    onDownload = {
                        val scope = classPairs(byDay, listOf(day))
                        model.askBase(student, scope.first, scope.second)
                    },
                    modifier = Modifier.width(200.dp).fillMaxHeight(),
                )
            }
        }
    }
}

@Composable
private fun DayCard(
    day: Int,
    row: JSONObject?,
    enabled: Boolean,
    onOpen: (day: String, section: String, page: Int) -> Unit,
    onDownload: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val passed = schoolDate(day) < todayStamp()
    Surface(
        modifier = modifier.alpha(if (passed) 0.55f else 1f),
        shape = RoundedCornerShape(Dimens.radius),
        border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Column(
            modifier = Modifier.fillMaxHeight().verticalScroll(rememberScrollState()).padding(Dimens.gap),
            verticalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = schoolDate(day),
                    fontSize = Dimens.textSm,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                )
                Text(text = day.toString(), fontSize = Dimens.textMd, fontWeight = FontWeight.Bold)
                RailButton(Icons.Filled.CloudDownload, "Descargar el día", enabled = enabled, onClick = onDownload)
            }
            val known = sectionMap(row)
            if (known.isEmpty()) {
                Text(text = "Sin hoja", fontSize = Dimens.textSm, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            for ((id, icon) in subjects) {
                val section = known[id] ?: continue
                SubjectRow(day, id, icon, section, enabled, onOpen)
            }
        }
    }
}

@Composable
private fun SubjectRow(
    day: Int,
    id: String,
    icon: ImageVector,
    section: JSONObject,
    enabled: Boolean,
    onOpen: (day: String, section: String, page: Int) -> Unit,
) {
    val count = section.optInt("sheets")
    val saved = inkSet(section)
    val written = (count - 1).coerceAtLeast(0)
    var inked = 0
    for (mark in saved) {
        if (mark in 1..written) inked += 1
    }
    val done = written > 0 && inked >= written
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(2.dp)
                .background(MaterialTheme.colorScheme.outline.copy(alpha = 0.35f)),
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth(if (done) 1f else 0.1f)
                    .height(2.dp)
                    .background(MaterialTheme.colorScheme.onSurface),
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            Icon(
                icon,
                contentDescription = sectionLabel(id),
                modifier = Modifier.size(Dimens.icon).clickable(enabled = enabled) { onOpen(day.toString(), id, 1) },
            )
            Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                for (page in 1..count) {
                    val on = saved.contains(page)
                    Box(
                        modifier = Modifier
                            .size(Dimens.icon)
                            .border(1.dp, MaterialTheme.colorScheme.onSurface, CircleShape)
                            .background(
                                if (on) MaterialTheme.colorScheme.onSurface else androidx.compose.ui.graphics.Color.Transparent,
                                CircleShape,
                            )
                            .clickable(enabled = enabled) { onOpen(day.toString(), id, page) },
                    )
                }
            }
            Text(
                text = sectionLabel(id),
                fontSize = Dimens.textSm,
                modifier = Modifier.weight(1f).clickable(enabled = enabled) { onOpen(day.toString(), id, 1) },
            )
        }
    }
}

private fun classPairs(byDay: Map<Int, JSONObject>, days: List<Int>): Pair<List<Pair<String, String>>, Boolean> {
    val pairs = mutableListOf<Pair<String, String>>()
    var inked = false
    for (day in days) {
        for ((id, section) in sectionMap(byDay[day])) {
            pairs.add(day.toString() to id)
            if (inkSet(section).isNotEmpty()) inked = true
        }
    }
    return pairs to inked
}

private fun sectionMap(row: JSONObject?): Map<String, JSONObject> {
    val sections = row?.optJSONArray("sections") ?: return emptyMap()
    return buildMap {
        for (i in 0 until sections.length()) {
            val section = sections.optJSONObject(i) ?: continue
            val id = section.optString("id")
            if (id.isNotBlank()) put(id, section)
        }
    }
}

private fun inkSet(section: JSONObject): Set<Int> {
    val marks = section.optJSONArray("ink") ?: return emptySet()
    return buildSet {
        for (i in 0 until marks.length()) add(marks.optInt(i))
    }
}

private fun schoolDate(day: Int): String {
    val plan = if (day < 1) 1 else day
    val cal = Calendar.getInstance(TimeZone.getTimeZone("UTC"))
    cal.set(Calendar.HOUR_OF_DAY, 0)
    cal.set(Calendar.MINUTE, 0)
    cal.set(Calendar.SECOND, 0)
    cal.set(Calendar.MILLISECOND, 0)
    if (plan >= 38) {
        cal.set(2026, Calendar.NOVEMBER, 25)
        var left = plan - 38
        while (left > 0) {
            cal.add(Calendar.DATE, 1)
            val weekday = cal.get(Calendar.DAY_OF_WEEK)
            if (weekday != Calendar.SUNDAY && weekday != Calendar.SATURDAY) left -= 1
        }
    } else {
        cal.set(2026, Calendar.SEPTEMBER, 21)
        var left = plan - 1
        while (left > 0) {
            cal.add(Calendar.DATE, 1)
            val weekday = cal.get(Calendar.DAY_OF_WEEK)
            if (weekday != Calendar.SUNDAY && weekday != Calendar.SATURDAY) left -= 1
        }
    }
    val month = cal.get(Calendar.MONTH) + 1
    val date = cal.get(Calendar.DAY_OF_MONTH)
    return "%04d-%02d-%02d".format(cal.get(Calendar.YEAR), month, date)
}

private fun todayStamp(): String {
    val cal = Calendar.getInstance()
    val month = cal.get(Calendar.MONTH) + 1
    val date = cal.get(Calendar.DAY_OF_MONTH)
    return "%04d-%02d-%02d".format(cal.get(Calendar.YEAR), month, date)
}

private fun currentSchoolWeek(): Int {
    val today = todayStamp()
    var day = 1
    while (day < 200 && schoolDate(day) < today) day += 1
    return ((day + 4) / 5).coerceIn(1, WEEK_COUNT)
}
