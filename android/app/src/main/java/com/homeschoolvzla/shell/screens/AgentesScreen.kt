package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Abc
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Calculate
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.ListAlt
import androidx.compose.material.icons.filled.MenuBook
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Public
import androidx.compose.material.icons.filled.Science
import androidx.compose.material.icons.filled.SmartToy
import androidx.compose.material.icons.filled.Translate
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.text.TextStyle
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.IconRail
import com.homeschoolvzla.shell.RailButton
import com.homeschoolvzla.shell.RailMark
import com.homeschoolvzla.shell.ShellViewModel
import org.json.JSONArray
import org.json.JSONObject

private val subjects = listOf(
    Triple("bib", "Biblia", Icons.Filled.MenuBook),
    Triple("len", "Lenguaje", Icons.Filled.Abc),
    Triple("ide", "Identidad", Icons.Filled.Person),
    Triple("cie", "Ciencias", Icons.Filled.Science),
    Triple("mat", "Matemática", Icons.Filled.Calculate),
    Triple("eng", "Inglés", Icons.Filled.Translate),
    Triple("ia", "IA", Icons.Filled.SmartToy),
)

@Composable
fun AgentesScreen(model: ShellViewModel) {
    var scope by remember { mutableStateOf("global") }
    var drafts by remember { mutableStateOf<List<String>?>(null) }
    LaunchedEffect(Unit) { model.loadCriteria() }
    LaunchedEffect(scope) {
        if (scope == "specific") model.loadClassCriteriaList()
    }
    val doc = remember(model.criteriaText) {
        runCatching { JSONObject(model.criteriaText.ifBlank { """{"grade":"3er-grado","global":[],"sections":{}}""" }) }.getOrNull()
    }
    val saved = criteriaLines(doc, scope)
    val lines = drafts ?: saved
    Box(modifier = Modifier.fillMaxSize()) {
    Row(modifier = Modifier.fillMaxSize()) {
        IconRail {
            RailMark("3er", pressed = true, onClick = {})
        }
        IconRail {
            RailButton(Icons.Filled.Public, "Criterios de todas las materias", pressed = scope == "global") {
                drafts = null
                scope = "global"
            }
            subjects.forEach { (id, label, icon) ->
                RailButton(icon, label, pressed = scope == id) {
                    drafts = null
                    scope = id
                }
            }
            RailButton(Icons.Filled.ListAlt, "Específicos", pressed = scope == "specific") {
                drafts = null
                scope = "specific"
            }
        }
        Column(
            modifier = Modifier.weight(1f).fillMaxHeight().padding(Dimens.space).padding(bottom = Dimens.button),
            verticalArrangement = Arrangement.spacedBy(Dimens.gap),
        ) {
            val title = when (scope) {
                "global" -> "Criterios de todas las materias"
                "specific" -> "Específicos"
                else -> "Criterios de ${subjects.find { it.first == scope }?.second ?: scope}"
            }
            Text(title, fontSize = Dimens.textLg)
            Text(
                if (scope == "specific") {
                    "Cada bloque es una materia. Dentro están las clases que tienen criterios propios. Esos criterios se suman solo al pedido de esa actividad."
                } else {
                    "Estos criterios se suman al pedido del agente. La nota sale de ellos, no de un juicio aparte."
                },
                fontSize = Dimens.textMd,
            )
            if (scope == "specific") {
                SpecificList(model.classCriteriaList)
            }
            if (scope != "specific") LazyColumn(verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
                itemsIndexed(lines, key = { index, _ -> "$scope-$index" }) { index, line ->
                    CriterionRow(
                        index = index,
                        line = line,
                        enabled = !model.busy,
                        onCommit = { value ->
                            val next = lines.toMutableList()
                            if (value.isBlank()) next.removeAt(index) else next[index] = value.trim()
                            drafts = null
                            saveLines(model, doc, scope, next)
                        },
                        onDelete = {
                            val next = lines.toMutableList()
                            if (index in next.indices) next.removeAt(index)
                            drafts = null
                            saveLines(model, doc, scope, next)
                        },
                    )
                }
            }
        }
    }
        if (scope != "specific") FilledIconButton(
            onClick = { drafts = lines + "" },
            enabled = !model.busy,
            modifier = Modifier.align(Alignment.BottomEnd).padding(Dimens.space).size(Dimens.button),
        ) {
            Icon(Icons.Filled.Add, contentDescription = "Añadir criterio")
        }
    }
}

@Composable
private fun CriterionRow(
    index: Int,
    line: String,
    enabled: Boolean,
    onCommit: (String) -> Unit,
    onDelete: () -> Unit,
) {
    var text by remember(line) { mutableStateOf(line) }
    Row(horizontalArrangement = Arrangement.spacedBy(Dimens.gap)) {
        OutlinedTextField(
            value = text,
            onValueChange = { text = it },
            modifier = Modifier
                .weight(1f)
                .onFocusChanged { focus ->
                    if (!focus.isFocused && text.trim() != line.trim()) onCommit(text)
                },
            label = { Text("Criterio ${index + 1}", fontSize = Dimens.textSm) },
            textStyle = TextStyle(fontSize = Dimens.textMd),
            enabled = enabled,
        )
        RailButton(Icons.Filled.Delete, "Quitar criterio", enabled = enabled, onClick = onDelete)
    }
}

@Composable
private fun ColumnScope.SpecificList(raw: String) {
    val groups = remember(raw) { classGroups(raw) }
    if (groups.isEmpty()) {
        Text("Todavía no hay criterios de una clase.", fontSize = Dimens.textMd)
        return
    }
    LazyColumn(
        modifier = Modifier.weight(1f),
        verticalArrangement = Arrangement.spacedBy(Dimens.gap),
    ) {
        groups.forEach { (label, rows) ->
            item(key = label) {
                Text(label, fontSize = Dimens.textMd)
            }
            rows.forEach { row ->
                item(key = "$label-${row.day}") {
                    Column(verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
                        Text("Día ${row.day}", fontSize = Dimens.textSm)
                        row.lines.forEach { line ->
                            Text(line, fontSize = Dimens.textMd)
                        }
                    }
                }
            }
        }
    }
}

private fun classGroups(raw: String): List<Pair<String, List<ClassCriterion>>> {
    val array = runCatching { JSONObject(raw).optJSONArray("classes") }.getOrNull() ?: return emptyList()
    val rows = buildList {
        for (i in 0 until array.length()) {
            val row = array.optJSONObject(i) ?: continue
            val lines = row.optJSONArray("lines") ?: JSONArray()
            add(ClassCriterion(row.optInt("day"), row.optString("section"), buildList {
                for (n in 0 until lines.length()) add(lines.optString(n))
            }))
        }
    }
    return subjects.mapNotNull { (id, label, _) ->
        val mine = rows.filter { it.section == id }
        if (mine.isEmpty()) null else label to mine
    }
}

private data class ClassCriterion(val day: Int, val section: String, val lines: List<String>)

private fun criteriaLines(doc: JSONObject?, scope: String): List<String> {
    if (doc == null) return emptyList()
    val array = if (scope == "global") doc.optJSONArray("global") else doc.optJSONObject("sections")?.optJSONArray(scope)
    if (array == null) return emptyList()
    return buildList {
        for (i in 0 until array.length()) add(array.optString(i))
    }
}

private fun saveLines(model: ShellViewModel, doc: JSONObject?, scope: String, lines: List<String>) {
    val base = doc ?: JSONObject().put("grade", "3er-grado").put("global", JSONArray()).put("sections", JSONObject())
    val clean = JSONArray()
    lines.map { it.trim() }.filter { it.isNotEmpty() }.forEach { clean.put(it) }
    if (scope == "global") base.put("global", clean)
    else {
        val sections = base.optJSONObject("sections") ?: JSONObject()
        sections.put(scope, clean)
        base.put("sections", sections)
    }
    base.put("grade", "3er-grado")
    model.saveCriteria(base.toString())
}
