package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.weight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.LocalStore
import com.homeschoolvzla.shell.ShellViewModel
import com.homeschoolvzla.shell.sectionLabel

@Composable
fun PortafoliosScreen(model: ShellViewModel) {
    val student = model.studentKey
    var semester by rememberSaveable { mutableIntStateOf(1) }
    val local = if (student.isBlank()) "" else model.doc("portfolio", "${student}_$semester")
    val sheets = jsonArray(if (local.isBlank()) "" else model.text(local), "sheets")
    val rows = buildList {
        for (i in 0 until sheets.length()) sheets.optJSONObject(i)?.let { add(it) }
    }
    ScreenBody {
        WideButton("Descargar alumnos", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/students", emptyMap(), model.doc("students", "list"))
        }
        StudentChips(model)
        FilterChip(selected = semester == 1, onClick = { semester = 1 }, label = { Text("Semestre 1") })
        FilterChip(selected = semester == 2, onClick = { semester = 2 }, label = { Text("Semestre 2") })
        WideButton("Descargar portafolio", enabled = !model.busy && student.isNotBlank()) {
            model.pull(
                "/api/eoschool/curriculum/portfolio-sheets",
                mapOf("studentKey" to student, "semester" to semester.toString()),
                local,
            )
        }
        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            items(rows, key = { "${it.optInt("day")}-${it.optString("section")}-${it.optInt("sheet")}" }) { row ->
                val day = row.optInt("day")
                val section = row.optString("section")
                val sheet = row.optInt("sheet")
                val image = "media/portfolio_${LocalStore.safeSegment(student)}_${day}_${LocalStore.safeSegment(section)}_$sheet.webp"
                InfoCard(row.optString("label").ifBlank { "Día $day" }, sectionLabel(section))
                FileImage(model.imageFile(image), row.optString("label"))
                WideButton("Descargar hoja", enabled = !model.busy) {
                    model.pullImage(
                        "/api/eoschool/curriculum/portfolio-sheets/image",
                        mapOf(
                            "studentKey" to student,
                            "day" to day.toString(),
                            "section" to section,
                            "sheet" to sheet.toString(),
                        ),
                        image,
                    )
                }
            }
        }
    }
}
