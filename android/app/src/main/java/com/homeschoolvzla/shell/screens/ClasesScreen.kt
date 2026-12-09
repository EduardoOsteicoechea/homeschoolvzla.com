package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.weight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel
import com.homeschoolvzla.shell.sectionLabel

@Composable
fun ClasesScreen(model: ShellViewModel) {
    val student = model.studentKey
    val catalog = if (student.isBlank()) "" else model.text(model.doc("homework", student))
    val days = jsonArray(catalog, "days")
    val rows = buildList {
        for (i in 0 until days.length()) {
            val day = days.optJSONObject(i) ?: continue
            add(day)
        }
    }
    ScreenBody {
        WideButton("Descargar alumnos", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/students", emptyMap(), model.doc("students", "list"))
        }
        StudentChips(model)
        WideButton("Descargar días", enabled = !model.busy && student.isNotBlank()) {
            model.pull(
                "/api/eoschool/curriculum/homework",
                mapOf("studentKey" to student),
                model.doc("homework", student),
            )
        }
        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            items(rows, key = { it.optInt("planDay") }) { day ->
                val planDay = day.optInt("planDay").toString()
                val sections = day.optJSONArray("sections")
                InfoCard("Día $planDay", "")
                if (sections != null) {
                    Row(horizontalArrangement = Arrangement.spacedBy(Dimens.gap)) {
                        for (s in 0 until sections.length()) {
                            val id = sections.optJSONObject(s)?.optString("id").orEmpty()
                            if (id.isBlank()) continue
                            TextButton(
                                enabled = !model.busy,
                                onClick = { model.pullSheet(student, planDay, id) },
                            ) {
                                Text(sectionLabel(id), fontSize = Dimens.textSm)
                            }
                        }
                    }
                }
            }
        }
    }
}
