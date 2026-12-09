package com.homeschoolvzla.shell.screens

import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.ui.text.input.PasswordVisualTransformation
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel
import org.json.JSONArray
import org.json.JSONObject

@Composable
fun UsuariosScreen(model: ShellViewModel) {
    val local = model.doc("accounts", "admin")
    val accounts = jsonArray(model.text(local), "accounts")
    val rows = buildList {
        for (i in 0 until accounts.length()) accounts.optJSONObject(i)?.let { add(it) }
    }
    var email by rememberSaveable { mutableStateOf("") }
    var username by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var role by rememberSaveable { mutableStateOf("tutor") }
    var tutorId by rememberSaveable { mutableStateOf("") }
    var studentKeys by rememberSaveable { mutableStateOf("") }
    ScreenBody {
        WideButton("Descargar cuentas", enabled = !model.busy) {
            model.pull("/api/eoschool/curriculum/tutors", emptyMap(), local)
        }
        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            items(rows, key = { it.optString("userId") }) { row ->
                InfoCard(
                    row.optString("displayName").ifBlank { row.optString("username") },
                    "${row.optString("role")} · ${row.optString("email")}",
                )
            }
            item {
                Text(text = "Nueva cuenta", fontSize = Dimens.textLg)
                OutlinedTextField(email, { email = it }, label = { Text("Correo") }, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(username, { username = it }, label = { Text("Usuario") }, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(
                    password,
                    { password = it },
                    label = { Text("Contraseña") },
                    visualTransformation = PasswordVisualTransformation(),
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(role, { role = it }, label = { Text("Rol") }, modifier = Modifier.fillMaxWidth())
                WideButton("Crear cuenta", enabled = !model.busy && email.contains("@") && password.length >= 8) {
                    val body = JSONObject()
                        .put("email", email.trim())
                        .put("username", username.trim())
                        .put("password", password)
                        .put("role", role.trim())
                        .toString()
                    model.queue("POST", "/api/auth/register", "docs/accounts/register.json", body)
                    password = ""
                }
                Text(text = "Asignar alumnos a un tutor", fontSize = Dimens.textLg)
                OutlinedTextField(tutorId, { tutorId = it }, label = { Text("Id del tutor") }, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(studentKeys, { studentKeys = it }, label = { Text("Alumnos, separados por coma") }, modifier = Modifier.fillMaxWidth())
                WideButton("Asignar", enabled = !model.busy && tutorId.isNotBlank()) {
                    val keys = JSONArray()
                    studentKeys.split(',').map { it.trim() }.filter { it.isNotEmpty() }.forEach { keys.put(it) }
                    val body = JSONObject().put("studentKeys", keys).toString()
                    model.queue("PUT", "/api/eoschool/curriculum/tutors/$tutorId/students", "docs/accounts/assign.json", body)
                }
            }
        }
    }
}
