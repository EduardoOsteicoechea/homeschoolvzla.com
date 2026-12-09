package com.homeschoolvzla.shell

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CloudUpload
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Send
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.NavigationDrawerItem
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import com.homeschoolvzla.shell.screens.AgentesScreen
import com.homeschoolvzla.shell.screens.ClasesScreen
import com.homeschoolvzla.shell.screens.ClavesScreen
import com.homeschoolvzla.shell.screens.ClassEditorScreen
import com.homeschoolvzla.shell.screens.EstudiantesScreen
import com.homeschoolvzla.shell.screens.PerfilScreen
import com.homeschoolvzla.shell.screens.PortafoliosScreen
import com.homeschoolvzla.shell.screens.ProgresosScreen
import com.homeschoolvzla.shell.screens.ProyectosScreen
import com.homeschoolvzla.shell.screens.SalidasScreen
import com.homeschoolvzla.shell.screens.TutoresScreen
import com.homeschoolvzla.shell.screens.UsuariosScreen
import kotlinx.coroutines.launch

@Composable
fun SignedApp(model: ShellViewModel) {
    val drawerState = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    var dest by remember { mutableStateOf(AppDest.Clases) }
    val items = AppDest.entries.filter { it.allowed(model.role) }
    LaunchedEffect(model.role) {
        if (!dest.allowed(model.role)) dest = AppDest.Clases
    }
    ModalNavigationDrawer(
        drawerState = drawerState,
        drawerContent = {
            ModalDrawerSheet {
                Text(
                    text = model.sessionLabel,
                    modifier = Modifier.padding(Dimens.space),
                    fontSize = Dimens.textMd,
                )
                items.forEach { item ->
                    NavigationDrawerItem(
                        label = { Text(item.label, fontSize = Dimens.textMd) },
                        selected = dest == item,
                        onClick = {
                            dest = item
                            if (item != AppDest.Clases) model.closeEditor()
                            scope.launch { drawerState.close() }
                        },
                    )
                }
                TextButton(onClick = model::onUpload, enabled = !model.busy) {
                    Text("Subir", fontSize = Dimens.textMd)
                }
                TextButton(onClick = model::sendLogs, enabled = !model.busy) {
                    Text("Enviar logs", fontSize = Dimens.textMd)
                }
                TextButton(onClick = model::onLogout, enabled = !model.busy) {
                    Text(Copy.LOGOUT, fontSize = Dimens.textLg)
                }
            }
        },
    ) {
        fun openMenu() {
            Trace.event("menu", "open")
            scope.launch { drawerState.open() }
        }
        Row(modifier = Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing)) {
            val editing = dest == AppDest.Clases && model.editor != null
            if (!editing) {
                Column(
                    modifier = Modifier
                        .width(Dimens.rail)
                        .fillMaxHeight()
                        .zIndex(2f)
                        .background(MaterialTheme.colorScheme.background)
                        .border(1.dp, MaterialTheme.colorScheme.outline)
                        .padding(Dimens.gap),
                ) {
                    RailButton(Icons.Filled.Menu, "Menú", onClick = { openMenu() })
                    RailButton(Icons.Filled.CloudUpload, "Subir", enabled = !model.busy, onClick = model::onUpload)
                    RailButton(Icons.Filled.Send, "Enviar logs", enabled = !model.busy, onClick = model::sendLogs)
                }
            }
            Column(modifier = Modifier.weight(1f).fillMaxHeight()) {
            if (model.notice.isNotEmpty() && model.notice != "Guardado en el teléfono. Quedó en la cola.") {
                Text(
                    text = model.notice,
                    modifier = Modifier.padding(horizontal = Dimens.gap),
                    fontSize = Dimens.textSm,
                )
            }
            Box(modifier = Modifier.weight(1f)) {
                when (dest) {
                    AppDest.Clases -> {
                        val editor = model.editor
                        if (editor == null) ClasesScreen(model) else ClassEditorScreen(model, editor, ::openMenu)
                    }
                    AppDest.Salidas -> SalidasScreen(model)
                    AppDest.Proyectos -> ProyectosScreen(model)
                    AppDest.Portafolios -> PortafoliosScreen(model)
                    AppDest.Progresos -> ProgresosScreen(model)
                    AppDest.Programa -> ComparisonScreen(
                        selected = model.areaId,
                        area = model.comparison,
                        notice = model.comparisonNotice,
                        busy = model.busy,
                        viewer = model.sheetViewer,
                        onArea = model::onArea,
                        onOpenSheet = model::openComparisonSheet,
                        onCloseSheet = model::closeComparisonSheet,
                        onOpenClass = { day, section ->
                            val student = model.studentKey
                            if (student.isBlank()) {
                                model.notice = "Elige un alumno en Clases."
                            } else {
                                model.pullSheet(student, day.toString(), section)
                                dest = AppDest.Clases
                            }
                        },
                    )
                    AppDest.Perfil -> PerfilScreen(model)
                    AppDest.Estudiantes -> EstudiantesScreen(model)
                    AppDest.Tutores -> TutoresScreen(model)
                    AppDest.Usuarios -> UsuariosScreen(model)
                    AppDest.Claves -> ClavesScreen(model)
                    AppDest.Agentes -> AgentesScreen(model)
                }
            }
            }
        }
    }
}
