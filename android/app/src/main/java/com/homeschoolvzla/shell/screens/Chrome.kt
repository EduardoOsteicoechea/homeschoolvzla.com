package com.homeschoolvzla.shell.screens

import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

fun jsonObject(raw: String): JSONObject {
    return runCatching { JSONObject(raw) }.getOrDefault(JSONObject())
}

fun jsonArray(raw: String, key: String): JSONArray {
    return jsonObject(raw).optJSONArray(key) ?: JSONArray()
}

@Composable
fun ScreenBody(content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier = Modifier.fillMaxSize().padding(Dimens.space),
        verticalArrangement = Arrangement.spacedBy(Dimens.gap),
    ) {
        content()
    }
}

@Composable
fun WideButton(label: String, enabled: Boolean, onClick: () -> Unit) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier.fillMaxWidth().height(Dimens.button),
        shape = RoundedCornerShape(Dimens.radius),
    ) {
        Text(text = label, fontSize = Dimens.textLg)
    }
}

@Composable
fun StudentChips(model: ShellViewModel) {
    val raw = model.text(model.doc("students", "list"))
    val students = jsonArray(raw, "students")
    LaunchedEffect(raw) {
        if (model.studentKey.isBlank() && students.length() > 0) {
            val first = students.optJSONObject(0)?.optString("studentKey").orEmpty()
            if (first.isNotBlank()) model.chooseStudent(first)
        }
    }
    if (students.length() == 0) {
        Text(text = "Descarga la lista de alumnos.", fontSize = Dimens.textMd)
        return
    }
    Row(
        horizontalArrangement = Arrangement.spacedBy(Dimens.gap),
        modifier = Modifier.horizontalScroll(rememberScrollState()),
    ) {
        for (i in 0 until students.length()) {
            val row = students.optJSONObject(i) ?: continue
            val key = row.optString("studentKey")
            FilterChip(
                selected = key == model.studentKey,
                onClick = { model.chooseStudent(key) },
                label = { Text(row.optString("displayName").ifBlank { key }, fontSize = Dimens.textSm) },
            )
        }
    }
}

@Composable
fun InfoCard(title: String, body: String) {
    Card(modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(Dimens.radius)) {
        Column(modifier = Modifier.padding(Dimens.space), verticalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            Text(text = title, fontSize = Dimens.textLg)
            if (body.isNotBlank()) Text(text = body, fontSize = Dimens.textMd)
        }
    }
}

@Composable
fun FileImage(file: File?, description: String) {
    if (file == null) return
    val bytes = runCatching { file.readBytes() }.getOrDefault(ByteArray(0))
    val bitmap = if (bytes.isEmpty()) null else BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
    if (bitmap != null) {
        Image(
            bitmap = bitmap.asImageBitmap(),
            contentDescription = description,
            modifier = Modifier.fillMaxWidth(),
            contentScale = ContentScale.FillWidth,
        )
    }
}
