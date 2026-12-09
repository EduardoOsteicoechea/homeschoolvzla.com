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
import org.json.JSONObject

@Composable
fun PerfilScreen(model: ShellViewModel) {
    val local = model.doc("users", "session")
    val session = jsonObject(model.text(local))
    var phone by rememberSaveable { mutableStateOf(session.optString("phone")) }
    var whatsapp by rememberSaveable { mutableStateOf(session.optString("whatsapp")) }
    var city by rememberSaveable { mutableStateOf(session.optString("city")) }
    ScreenBody {
        WideButton("Descargar perfil", enabled = !model.busy) {
            model.pull("/api/auth/me", emptyMap(), local)
        }
        Text(text = session.optString("email"), fontSize = com.homeschoolvzla.shell.Dimens.textMd)
        OutlinedTextField(phone, { phone = it }, label = { Text("Teléfono") }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(whatsapp, { whatsapp = it }, label = { Text("WhatsApp") }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(city, { city = it }, label = { Text("Ciudad") }, modifier = Modifier.fillMaxWidth())
        WideButton("Guardar perfil", enabled = !model.busy) {
            val copy = JSONObject(session.toString())
            copy.put("phone", phone.trim())
            copy.put("whatsapp", whatsapp.trim())
            copy.put("city", city.trim())
            val patch = JSONObject()
                .put("phone", phone.trim())
                .put("whatsapp", whatsapp.trim())
                .put("nationality", session.optString("nationality"))
                .put("country", session.optString("country"))
                .put("state", session.optString("state"))
                .put("city", city.trim())
                .put("municipality", session.optString("municipality"))
                .put("parish", session.optString("parish"))
                .toString()
            model.saveLocalAndQueue(local, copy.toString(), "PATCH", "/api/auth/profile", "docs/users/profile-patch.json", patch)
        }
    }
}
