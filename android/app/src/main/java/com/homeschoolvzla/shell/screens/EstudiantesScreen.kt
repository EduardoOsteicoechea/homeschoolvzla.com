package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.weight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel
import org.json.JSONObject

@Composable
fun EstudiantesScreen(model: ShellViewModel) {
    val local = model.doc("students", "list")
    val students = jsonArray(model.text(local), "students")
    val rows = buildList {
        for (i in 0 until students.length()) students.optJSONObject(i)?.let { add(it) }
    }
    var grade by rememberSaveable { mutableStateOf("") }
    ScreenBody {
        WideButton("Descargar estudiantes", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/students", emptyMap(), local)
        }
        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(Dimens.gap)) {
            items(rows, key = { it.optString("studentKey") }) { row ->
                val key = row.optString("studentKey")
                InfoCard(row.optString("displayName").ifBlank { key }, "${row.optString("grade")} · $key")
                OutlinedTextField(grade, { grade = it }, label = { Text("Grado de $key") }, modifier = Modifier.fillMaxWidth())
                WideButton("Guardar ficha", enabled = !model.busy && grade.isNotBlank()) {
                    val body = JSONObject().put("grade", grade.trim()).toString()
                    model.queue("PATCH", "/api/eoschool/curriculum/students/$key", "docs/student_put/$key.json", body)
                }
            }
        }
    }
}
