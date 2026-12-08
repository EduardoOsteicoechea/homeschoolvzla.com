package com.homeschoolvzla.shell

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.snapshots.SnapshotStateMap
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject

enum class GapToken { Space, Gap, Control }

enum class TextRole { Title, Body, Meta }

enum class PackAction { None, RefreshPack, Guardar, AbrirHojaLocal, Encolar }

sealed interface UiNode {
    data class Column(val gap: GapToken, val children: List<UiNode>) : UiNode
    data class Row(val gap: GapToken, val children: List<UiNode>) : UiNode
    data class Text(val role: TextRole, val value: String) : UiNode
    data class Button(
        val label: String,
        val action: PackAction,
        val studentKey: String?,
        val planDay: String?,
        val section: String?,
    ) : UiNode
    data class Field(val label: String, val name: String) : UiNode
    data class Card(val children: List<UiNode>) : UiNode
    data class Spacer(val token: GapToken) : UiNode
    data class Icon(val name: String) : UiNode
}

data class ParsedPack(val version: String, val root: UiNode)

class PackParseException : Exception()

object UiPack {
    private const val MAX_DEPTH = 8
    private const val MAX_NODES = 200

    fun parse(text: String): ParsedPack {
        try {
            val wrapper = JSONObject(text)
            val version = scalar(wrapper, "version")
            val root = wrapper.getJSONObject("root")
            rejectNumbers(root)
            val count = intArrayOf(0)
            return ParsedPack(version, parseNode(root, depth = 1, count = count))
        } catch (error: PackParseException) {
            throw error
        } catch (_: Exception) {
            throw PackParseException()
        }
    }

    fun savedVersion(text: String): String? {
        return runCatching { scalar(JSONObject(text), "version").ifBlank { null } }.getOrNull()
    }

    fun versionOf(obj: JSONObject): String = scalar(obj, "version")

    private fun parseNode(obj: JSONObject, depth: Int, count: IntArray): UiNode {
        if (depth > MAX_DEPTH) throw PackParseException()
        count[0] += 1
        if (count[0] > MAX_NODES) throw PackParseException()
        return when (requiredString(obj, "type")) {
            "column" -> UiNode.Column(gap(obj), children(obj, depth, count))
            "row" -> UiNode.Row(gap(obj), children(obj, depth, count))
            "text" -> UiNode.Text(role(requiredString(obj, "role")), requiredString(obj, "value"))
            "button" -> UiNode.Button(
                label = requiredString(obj, "label"),
                action = action(requiredString(obj, "action")),
                studentKey = optionalString(obj, "studentKey"),
                planDay = optionalString(obj, "planDay"),
                section = optionalString(obj, "section"),
            )
            "field" -> UiNode.Field(requiredString(obj, "label"), requiredName(obj, "name"))
            "card" -> UiNode.Card(children(obj, depth, count))
            "spacer" -> UiNode.Spacer(token(requiredString(obj, "token")))
            "icon" -> UiNode.Icon(requiredString(obj, "name"))
            else -> throw PackParseException()
        }
    }

    private fun children(obj: JSONObject, depth: Int, count: IntArray): List<UiNode> {
        if (!obj.has("children") || obj.isNull("children")) return emptyList()
        val array = obj.get("children") as? JSONArray ?: throw PackParseException()
        return List(array.length()) { index ->
            val child = array.get(index) as? JSONObject ?: throw PackParseException()
            parseNode(child, depth + 1, count)
        }
    }

    private fun gap(obj: JSONObject): GapToken {
        if (!obj.has("gap") || obj.isNull("gap")) return GapToken.Gap
        return token(requiredString(obj, "gap"))
    }

    private fun token(value: String): GapToken = when (value) {
        "space" -> GapToken.Space
        "gap" -> GapToken.Gap
        "control" -> GapToken.Control
        else -> throw PackParseException()
    }

    private fun role(value: String): TextRole = when (value) {
        "title" -> TextRole.Title
        "body" -> TextRole.Body
        "meta" -> TextRole.Meta
        else -> throw PackParseException()
    }

    private fun action(value: String): PackAction = when (value) {
        "none" -> PackAction.None
        "refresh-pack" -> PackAction.RefreshPack
        "guardar" -> PackAction.Guardar
        "abrir-hoja-local" -> PackAction.AbrirHojaLocal
        "encolar" -> PackAction.Encolar
        else -> throw PackParseException()
    }

    private fun requiredString(obj: JSONObject, key: String): String {
        if (!obj.has(key) || obj.isNull(key)) throw PackParseException()
        return obj.get(key) as? String ?: throw PackParseException()
    }

    private fun requiredName(obj: JSONObject, key: String): String {
        val name = requiredString(obj, key)
        if (name.isBlank()) throw PackParseException()
        return name
    }

    private fun optionalString(obj: JSONObject, key: String): String? {
        if (!obj.has(key) || obj.isNull(key)) return null
        val value = obj.get(key) as? String ?: throw PackParseException()
        return value.takeIf { it.isNotBlank() }
    }

    private fun rejectNumbers(value: Any?) {
        when (value) {
            is JSONObject -> {
                val keys = value.keys()
                while (keys.hasNext()) {
                    val child = value.get(keys.next())
                    if (child is Number) throw PackParseException()
                    rejectNumbers(child)
                }
            }
            is JSONArray -> {
                for (index in 0 until value.length()) {
                    val child = value.get(index)
                    if (child is Number) throw PackParseException()
                    rejectNumbers(child)
                }
            }
        }
    }

    private fun scalar(obj: JSONObject, key: String): String {
        if (!obj.has(key) || obj.isNull(key)) return ""
        return when (val value = obj.get(key)) {
            is String -> value
            is Number -> {
                val number = value.toDouble()
                if (number % 1.0 == 0.0 && !number.isInfinite() && !number.isNaN()) {
                    number.toLong().toString()
                } else {
                    value.toString()
                }
            }
            else -> ""
        }
    }
}

fun GapToken.toDp(): Dp = when (this) {
    GapToken.Space -> Dimens.space
    GapToken.Gap -> Dimens.gap
    GapToken.Control -> Dimens.control
}

@Composable
fun PackContent(
    node: UiNode,
    fields: SnapshotStateMap<String, String>,
    enabled: Boolean,
    onButton: (UiNode.Button) -> Unit,
) {
    when (node) {
        is UiNode.Column -> Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(node.gap.toDp()),
        ) {
            node.children.forEach { child -> PackContent(child, fields, enabled, onButton) }
        }
        is UiNode.Row -> Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(node.gap.toDp()),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            node.children.forEach { child -> PackContent(child, fields, enabled, onButton) }
        }
        is UiNode.Text -> Text(text = node.value, fontSize = node.role.toSp())
        is UiNode.Button -> Button(
            onClick = { onButton(node) },
            enabled = enabled,
            modifier = Modifier.height(Dimens.button),
            shape = RoundedCornerShape(Dimens.radius),
            contentPadding = PaddingValues(horizontal = Dimens.gap, vertical = 0.dp),
        ) {
            Text(text = node.label, fontSize = Dimens.textLg)
        }
        is UiNode.Field -> LineField(
            label = node.label,
            value = fields[node.name].orEmpty(),
            onValueChange = { fields[node.name] = it },
            password = false,
            keyboard = KeyboardType.Text,
        )
        is UiNode.Card -> Card(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(Dimens.radius),
        ) {
            Column(
                modifier = Modifier.fillMaxWidth().padding(Dimens.space),
                verticalArrangement = Arrangement.spacedBy(Dimens.gap),
            ) {
                node.children.forEach { child -> PackContent(child, fields, enabled, onButton) }
            }
        }
        is UiNode.Spacer -> Spacer(modifier = Modifier.width(node.token.toDp()).height(node.token.toDp()))
        is UiNode.Icon -> Box(
            modifier = Modifier
                .size(Dimens.icon)
                .background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(Dimens.radius))
                .semantics { contentDescription = node.name },
        )
    }
}

@Composable
fun LineField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    password: Boolean,
    keyboard: KeyboardType,
) {
    Column(verticalArrangement = Arrangement.spacedBy(Dimens.gap), modifier = Modifier.fillMaxWidth()) {
        if (label.isNotEmpty()) {
            Text(text = label, fontSize = Dimens.textMd)
        }
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = true,
            textStyle = TextStyle(
                fontSize = Dimens.textLg,
                color = MaterialTheme.colorScheme.onSurface,
            ),
            cursorBrush = SolidColor(MaterialTheme.colorScheme.onSurface),
            visualTransformation = if (password) PasswordVisualTransformation() else VisualTransformation.None,
            keyboardOptions = KeyboardOptions(keyboardType = keyboard),
            modifier = Modifier
                .fillMaxWidth()
                .height(Dimens.control)
                .background(MaterialTheme.colorScheme.surfaceVariant, RoundedCornerShape(Dimens.radius))
                .padding(horizontal = Dimens.gap),
            decorationBox = { inner ->
                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.CenterStart) { inner() }
            },
        )
    }
}

private fun TextRole.toSp() = when (this) {
    TextRole.Title -> Dimens.textTitle
    TextRole.Body -> Dimens.textLg
    TextRole.Meta -> Dimens.textSm
}
