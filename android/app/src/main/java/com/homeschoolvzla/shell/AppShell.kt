package com.homeschoolvzla.shell

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.NavigationDrawerItem
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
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

@OptIn(ExperimentalMaterial3Api::class)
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
                TextButton(onClick = model::onLogout, enabled = !model.busy) {
                    Text(Copy.LOGOUT, fontSize = Dimens.textLg)
                }
            }
        },
    ) {
        Column(
            modifier = Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing),
        ) {
            TopAppBar(
                title = {
                    val title = if (dest == AppDest.Clases && model.editor != null) "Clase" else dest.label
                    Text(title, fontSize = Dimens.textTitle)
                },
                navigationIcon = {
                    TextButton(onClick = { scope.launch { drawerState.open() } }) {
                        Text("Menú", fontSize = Dimens.textMd)
                    }
                },
                actions = {
                    TextButton(onClick = model::onUpload, enabled = !model.busy) {
                        Text("Subir", fontSize = Dimens.textMd)
                    }
                },
            )
            if (model.notice.isNotEmpty()) {
                Text(
                    text = model.notice,
                    modifier = Modifier.padding(horizontal = Dimens.space),
                    fontSize = Dimens.textSm,
                )
            }
            Box(modifier = Modifier.weight(1f)) {
                when (dest) {
                    AppDest.Clases -> {
                        val editor = model.editor
                        if (editor == null) ClasesScreen(model) else ClassEditorScreen(model, editor)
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
                }
            }
        }
    }
}
