package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.weight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel
import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID

@Composable
fun SalidasScreen(model: ShellViewModel) {
    val student = model.studentKey
    val local = if (student.isBlank()) "" else model.doc("progress", student)
    val raw = if (local.isBlank()) "" else model.text(local)
    val progress = jsonObject(raw)
    val outings = progress.optJSONArray("outings") ?: JSONArray()
    var date by rememberSaveable { mutableStateOf("") }
    var place by rememberSaveable { mutableStateOf("") }
    var objective by rememberSaveable { mutableStateOf("") }
    var subject by rememberSaveable { mutableStateOf("") }
    var notes by rememberSaveable { mutableStateOf("") }
    val rows = buildList {
        for (i in 0 until outings.length()) {
            outings.optJSONObject(i)?.let { add(it) }
        }
    }
    ScreenBody {
        WideButton("Descargar alumnos", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/students", emptyMap(), model.doc("students", "list"))
        }
        StudentChips(model)
        WideButton("Descargar salidas", enabled = !model.busy && student.isNotBlank()) {
            model.pull("/api/eoschool/curriculum/progress", mapOf("studentKey" to student), local)
        }
        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            items(rows, key = { it.optString("id") }) { row ->
                InfoCard(
                    row.optString("place").ifBlank { "Salida" },
                    listOf(row.optString("date"), row.optString("subject"), row.optString("objective"), row.optString("notes"))
                        .filter { it.isNotBlank() }
                        .joinToString("\n"),
                )
                TextButton(enabled = !model.busy, onClick = {
                    val next = JSONArray()
                    for (i in 0 until outings.length()) {
                        val item = outings.optJSONObject(i) ?: continue
                        if (item.optString("id") != row.optString("id")) next.put(item)
                    }
                    saveOutings(model, student, local, progress, next)
                }) { Text("Quitar", fontSize = Dimens.textSm) }
            }
            item {
                OutlinedTextField(date, { date = it }, label = { Text("Fecha aaaa-mm-dd") }, modifier = Modifier.fillMaxWidthField())
                OutlinedTextField(place, { place = it }, label = { Text("Lugar") }, modifier = Modifier.fillMaxWidthField())
                OutlinedTextField(objective, { objective = it }, label = { Text("Objetivo") }, modifier = Modifier.fillMaxWidthField())
                OutlinedTextField(subject, { subject = it }, label = { Text("Materia") }, modifier = Modifier.fillMaxWidthField())
                OutlinedTextField(notes, { notes = it }, label = { Text("Notas") }, modifier = Modifier.fillMaxWidthField())
                WideButton("Guardar salida", enabled = !model.busy && student.isNotBlank() && date.length == 10 && place.isNotBlank()) {
                    val next = JSONArray()
                    for (i in 0 until outings.length()) outings.optJSONObject(i)?.let { next.put(it) }
                    next.put(
                        JSONObject()
                            .put("id", UUID.randomUUID().toString().take(12))
                            .put("date", date)
                            .put("semester", if (date.substring(5, 7) <= "06") 1 else 2)
                            .put("place", place.trim())
                            .put("objective", objective.trim())
                            .put("subject", subject.trim())
                            .put("notes", notes.trim()),
                    )
                    saveOutings(model, student, local, progress, next)
                }
            }
        }
    }
}

private fun saveOutings(model: ShellViewModel, student: String, local: String, progress: JSONObject, outings: JSONArray) {
    val year = progress.optString("outingYear").ifBlank { "2026" }
    val copy = JSONObject(progress.toString())
    copy.put("outings", outings)
    copy.put("outingYear", year)
    val body = JSONObject()
        .put("studentKey", student)
        .put("year", year)
        .put("outings", outings)
        .toString()
    model.saveLocalAndQueue(
        local,
        copy.toString(),
        "PUT",
        "/api/eoschool/curriculum/outings",
        "docs/outing_put/${student.replace('/', '_')}.json",
        body,
    )
}

private fun Modifier.fillMaxWidthField(): Modifier = this.then(Modifier.fillMaxWidth())
