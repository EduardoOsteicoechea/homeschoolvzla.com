package com.homeschoolvzla.shell.screens

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.weight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import com.homeschoolvzla.shell.ClassTarget
import com.homeschoolvzla.shell.Dimens
import com.homeschoolvzla.shell.ShellViewModel
import com.homeschoolvzla.shell.sectionLabel

@Composable
fun ClassEditorScreen(model: ShellViewModel, target: ClassTarget) {
    val count = model.sheetCount(target.student, target.day, target.section)
    var sheet by remember(target) { mutableStateOf(target.sheet.coerceIn(1, count)) }
    val ink = remember(target, sheet) { mutableStateOf(listOf<List<Offset>>()) }
    var canvas by remember(target, sheet) { mutableStateOf(IntSize.Zero) }
    val background = model.sheetText(target.student, target.day, target.section, sheet, ink = false)
    val words = remember(background) { svgWords(background) }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) model.savePhoto(uri, target.student, target.day, target.section)
    }
    ScreenBody {
        Row(horizontalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            WideButton("Volver", enabled = !model.busy) { model.closeEditor() }
        }
        Text(
            text = "Día ${target.day} · ${sectionLabel(target.section)}",
            fontSize = Dimens.textLg,
        )
        Row(horizontalArrangement = Arrangement.spacedBy(Dimens.gap)) {
            for (index in 1..count) {
                FilterChip(selected = sheet == index, onClick = { sheet = index }, label = { Text("$index") })
            }
        }
        if (words.isNotBlank()) {
            Text(
                text = words,
                fontSize = Dimens.textMd,
                modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()),
            )
        }
        Canvas(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(240.dp)
                    .onSizeChanged { canvas = it }
                    .pointerInput(target, sheet) {
                        detectDragGestures(
                            onDragStart = { start -> ink.value = ink.value + listOf(listOf(start)) },
                            onDrag = { change, _ ->
                                val current = ink.value
                                val last = current.lastOrNull()?.plus(change.position) ?: return@detectDragGestures
                                ink.value = current.dropLast(1) + listOf(last)
                                change.consume()
                            },
                        )
                    },
            ) {
                drawRect(Color.White)
                for (stroke in ink.value) {
                    if (stroke.size < 2) continue
                    val path = Path()
                    stroke.forEachIndexed { index, point ->
                        if (index == 0) path.moveTo(point.x, point.y) else path.lineTo(point.x, point.y)
                    }
                    drawPath(path, Color.Black, style = Stroke(width = 4f))
                }
            }
        WideButton("Guardar", enabled = !model.busy && ink.value.isNotEmpty() && canvas.width > 0) {
            model.saveInk(target.student, target.day, target.section, sheet, strokesToSvg(ink.value, canvas))
            ink.value = emptyList()
        }
        WideButton("Foto de evidencia", enabled = !model.busy) { picker.launch("image/*") }
    }
}

private fun strokesToSvg(strokes: List<List<Offset>>, canvas: IntSize): String {
    val width = canvas.width.coerceAtLeast(1)
    val height = canvas.height.coerceAtLeast(1)
    val builder = StringBuilder()
    builder.append("""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 $width $height">""")
    for (stroke in strokes) {
        if (stroke.size < 2) continue
        builder.append("<path d=\"")
        stroke.forEachIndexed { index, point ->
            val command = if (index == 0) "M" else "L"
            val x = point.x.toInt().coerceIn(0, width)
            val y = point.y.toInt().coerceIn(0, height)
            builder.append(command).append(x).append(' ').append(y).append(' ')
        }
        builder.append("\" fill=\"none\" stroke=\"#111111\" stroke-width=\"3\"/>")
    }
    builder.append("</svg>")
    return builder.toString()
}

private fun svgWords(svg: String): String {
    if (svg.isBlank()) return ""
    return Regex(">([^<]{2,})<")
        .findAll(svg)
        .map { it.groupValues[1].trim() }
        .filter { it.isNotEmpty() }
        .joinToString("\n")
        .take(4000)
}
