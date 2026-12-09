package com.homeschoolvzla.shell.screens

import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel
import com.homeschoolvzla.shell.sectionLabel

@Composable
fun ProgresosScreen(model: ShellViewModel) {
    val student = model.studentKey
    val local = if (student.isBlank()) "" else model.doc("progress", student)
    val done = jsonObject(if (local.isBlank()) "" else model.text(local)).optJSONArray("sectionsDone")
    val counts = linkedMapOf<String, Int>()
    if (done != null) {
        for (i in 0 until done.length()) {
            val mark = done.optString(i)
            val section = mark.substringAfterLast('/').substringAfter(':').ifBlank { mark }
            counts[section] = (counts[section] ?: 0) + 1
        }
    }
    ScreenBody {
        WideButton("Descargar alumnos", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/students", emptyMap(), model.doc("students", "list"))
        }
        StudentChips(model)
        WideButton("Descargar progreso", enabled = !model.busy && student.isNotBlank()) {
            model.pull("/api/eoschool/curriculum/progress", mapOf("studentKey" to student), local)
        }
        if (counts.isEmpty()) {
            Text(text = "No hay materias marcadas en la copia.", fontSize = Dimens.textMd)
        }
        counts.forEach { (section, count) ->
            InfoCard(sectionLabel(section), "$count marcas")
        }
    }
}
