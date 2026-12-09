package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.OutlinedTextField
import androidx.compose.ui.Modifier
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import com.homeschoolvzla.shell.ShellViewModel
import org.json.JSONArray
import org.json.JSONObject

@Composable
fun ProyectosScreen(model: ShellViewModel) {
    val student = model.studentKey
    val local = if (student.isBlank()) "" else model.doc("progress", student)
    val progress = jsonObject(if (local.isBlank()) "" else model.text(local))
    val works = progress.optJSONArray("semesterWorks") ?: JSONArray()
    var first by rememberSaveable { mutableStateOf("") }
    var second by rememberSaveable { mutableStateOf("") }
    ScreenBody {
        WideButton("Descargar alumnos", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/students", emptyMap(), model.doc("students", "list"))
        }
        StudentChips(model)
        WideButton("Descargar proyectos", enabled = !model.busy && student.isNotBlank()) {
            model.pull("/api/eoschool/curriculum/progress", mapOf("studentKey" to student), local)
        }
        for (i in 0 until works.length()) {
            val row = works.optJSONObject(i) ?: continue
            InfoCard("Semestre ${row.optInt("semester")}", row.optString("driveUrl"))
        }
        OutlinedTextField(first, { first = it }, label = { Text("Enlace del semestre 1") }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(second, { second = it }, label = { Text("Enlace del semestre 2") }, modifier = Modifier.fillMaxWidth())
        WideButton("Guardar proyectos", enabled = !model.busy && student.isNotBlank()) {
            val next = JSONArray()
            if (first.startsWith("https://")) next.put(JSONObject().put("semester", 1).put("driveUrl", first.trim()))
            if (second.startsWith("https://")) next.put(JSONObject().put("semester", 2).put("driveUrl", second.trim()))
            val copy = JSONObject(progress.toString()).put("semesterWorks", next)
            val body = JSONObject().put("studentKey", student).put("works", next).toString()
            model.saveLocalAndQueue(
                local,
                copy.toString(),
                "PUT",
                "/api/eoschool/curriculum/semester-works",
                "docs/semester_put/${student.replace('/', '_')}.json",
                body,
            )
        }
    }
}
