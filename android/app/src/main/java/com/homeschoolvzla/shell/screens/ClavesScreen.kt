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

@Composable
fun ClavesScreen(model: ShellViewModel) {
    val local = model.doc("keys", "list")
    val keys = jsonArray(model.text(local), "keys")
    val rows = buildList {
        for (i in 0 until keys.length()) keys.optJSONObject(i)?.let { add(it) }
    }
    var label by rememberSaveable { mutableStateOf("") }
    ScreenBody {
        WideButton("Descargar claves", enabled = !model.busy) {
            model.pull("/api/auth/api-keys", emptyMap(), local)
        }
        if (model.freshToken.isNotBlank()) {
            InfoCard("Clave nueva, se muestra una sola vez", model.freshToken)
        }
        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            items(rows, key = { it.optString("id") }) { row ->
                val revoked = row.optBoolean("revoked")
                InfoCard(row.optString("label"), "${row.optString("prefix")}${if (revoked) " · revocada" else ""}")
                if (!revoked) {
                    TextButton(enabled = !model.busy, onClick = {
                        model.queue("POST", "/api/auth/api-keys/${row.optString("id")}/revoke", "docs/keys/revoke.json", "{}")
                    }) { Text("Revocar", fontSize = Dimens.textSm) }
                }
            }
            item {
                OutlinedTextField(label, { label = it }, label = { Text("Nombre de la clave") }, modifier = Modifier.fillMaxWidth())
                WideButton("Crear clave", enabled = !model.busy && label.isNotBlank()) {
                    model.createKey(label.trim())
                    label = ""
                }
            }
        }
    }
}
