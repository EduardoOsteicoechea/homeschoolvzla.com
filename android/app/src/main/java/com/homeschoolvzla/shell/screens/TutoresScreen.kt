package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.weight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel

@Composable
fun TutoresScreen(model: ShellViewModel) {
    val local = model.doc("tutors", "mine")
    val tutors = jsonArray(model.text(local), "tutors")
    val rows = buildList {
        for (i in 0 until tutors.length()) tutors.optJSONObject(i)?.let { add(it) }
    }
    ScreenBody {
        WideButton("Descargar tutores", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/my-tutors", emptyMap(), local)
        }
        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            items(rows, key = { it.optString("userId") }) { row ->
                val children = row.optJSONArray("students")
                val names = buildList {
                    if (children != null) {
                        for (i in 0 until children.length()) {
                            val child = children.optJSONObject(i)
                            add(child?.optString("displayName").orEmpty().ifBlank { child?.optString("studentKey").orEmpty() })
                        }
                    }
                }
                InfoCard(row.optString("displayName"), listOf(row.optString("email"), names.joinToString(", ")).filter { it.isNotBlank() }.joinToString("\n"))
            }
        }
    }
}
