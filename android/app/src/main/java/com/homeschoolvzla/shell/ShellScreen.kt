package com.homeschoolvzla.shell

import android.app.Application
import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.LocalMinimumInteractiveComponentSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.io.File

class ShellViewModel(app: Application) : AndroidViewModel(app) {
    private val store = LocalStore(app.filesDir)
    private val api = ShellApi(app.filesDir)
    private val sheets = SheetStore(store)
    private val controller = ShellController(store, api, sheets, UploadQueue(store, api))
    private val gate = Mutex()

    var email by mutableStateOf("")
    var password by mutableStateOf("")
    var notice by mutableStateOf("")
    var signedIn by mutableStateOf(false)
    var sessionLabel by mutableStateOf("")
    var roleKnown by mutableStateOf(false)
    var busy by mutableStateOf(false)
    var pack by mutableStateOf<UiNode?>(null)
    var packMissing by mutableStateOf(true)
    var backgrounds by mutableStateOf<List<File>>(emptyList())
    var areaId by mutableStateOf("len")
    var comparison by mutableStateOf<ComparisonArea?>(null)
    var comparisonNotice by mutableStateOf("")
    val fields = mutableStateMapOf<String, String>()

    init {
        viewModelScope.launch {
            gate.withLock {
                val loaded = withContext(Dispatchers.IO) { controller.readPack() }
                pack = loaded.root
                packMissing = loaded.missing
                val session = withContext(Dispatchers.IO) { controller.restoreSession() }
                if (session != null) {
                    applyLogin(session, clearPassword = false)
                    if (signedIn) loadComparison(areaId)
                }
            }
        }
    }

    fun onEnter() = action {
        val mail = email
        val secret = password
        val result = withContext(Dispatchers.IO) { controller.login(mail, secret) }
        applyLogin(result, clearPassword = result is LoginResult.Session)
        if (signedIn) loadComparison(areaId)
    }

    fun onLogout() = action {
        withContext(Dispatchers.IO) { controller.logout() }
        signedIn = false
        sessionLabel = ""
        comparison = null
        comparisonNotice = ""
        notice = ""
        password = ""
    }

    fun onArea(id: String) = action {
        if (blocked()) return@action
        areaId = id
        loadComparison(id)
    }

    private suspend fun loadComparison(area: String) {
        comparisonNotice = "Cargando…"
        val loaded = withContext(Dispatchers.IO) { controller.loadComparison(area) }
        comparison = loaded.area
        comparisonNotice = loaded.notice
    }

    fun onRefresh() = action {
        if (blocked()) return@action
        applyPack(withContext(Dispatchers.IO) { controller.refreshPack() })
    }

    fun onPackButton(button: UiNode.Button) = action {
        if (blocked()) return@action
        when (button.action) {
            PackAction.None -> Unit
            PackAction.RefreshPack -> applyPack(withContext(Dispatchers.IO) { controller.refreshPack() })
            PackAction.Guardar -> {
                val snapshot = fields.toMap()
                notice = withContext(Dispatchers.IO) { controller.guardar(snapshot) }
            }
            PackAction.AbrirHojaLocal -> {
                val result = withContext(Dispatchers.IO) {
                    controller.abrir(button.studentKey, button.planDay, button.section)
                }
                applyHoja(result)
            }
            PackAction.Encolar -> notice = withContext(Dispatchers.IO) { controller.encolar() }
        }
    }

    private fun blocked(): Boolean = !signedIn

    private fun applyLogin(result: LoginResult, clearPassword: Boolean) {
        when (result) {
            is LoginResult.Fail -> notice = result.notice
            is LoginResult.Session -> {
                signedIn = true
                roleKnown = true
                sessionLabel = listOf(result.email, roleLabel(result.role)).filter { it.isNotBlank() }.joinToString(" · ")
                if (clearPassword) password = ""
                notice = when {
                    result.offline -> Copy.SESSION_OFFLINE
                    result.partial -> Copy.ADMIN_PARTIAL
                    else -> Copy.ADMIN_OK
                }
            }
        }
    }

    private fun applyPack(result: PackRefresh) {
        pack = result.root
        packMissing = result.missing
        notice = result.notice
    }

    private fun applyHoja(result: HojaResult) {
        if (result.notice == null) return
        backgrounds = result.backgrounds
        notice = result.notice
        val student = result.student
        val day = result.day
        val section = result.section
        if (result.pdfReady && student != null && day != null && section != null) {
            val opened = controller.openPdf(getApplication(), student, day, section)
            if (opened == PdfOpen.NoApp) notice = Copy.PDF_APP
        }
    }

    private fun action(block: suspend () -> Unit) {
        if (busy) return
        busy = true
        viewModelScope.launch {
            gate.withLock {
                try {
                    block()
                } finally {
                    busy = false
                }
            }
        }
    }
}

@Composable
fun ShellScreen(model: ShellViewModel = viewModel()) {
    CompositionLocalProvider(LocalMinimumInteractiveComponentSize provides 0.dp) {
        Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            if (model.signedIn) {
                ComparisonScreen(
                    selected = model.areaId,
                    area = model.comparison,
                    notice = model.comparisonNotice,
                    session = model.sessionLabel,
                    busy = model.busy,
                    onArea = model::onArea,
                    onLogout = model::onLogout,
                )
                return@Surface
            }
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .windowInsetsPadding(WindowInsets.safeDrawing)
                    .imePadding()
                    .verticalScroll(rememberScrollState())
                    .padding(Dimens.space),
                verticalArrangement = Arrangement.spacedBy(Dimens.gap),
            ) {
                LineField(
                    label = Copy.EMAIL,
                    value = model.email,
                    onValueChange = { model.email = it },
                    password = false,
                    keyboard = KeyboardType.Email,
                )
                LineField(
                    label = Copy.PASSWORD,
                    value = model.password,
                    onValueChange = { model.password = it },
                    password = true,
                    keyboard = KeyboardType.Password,
                )
                ShellButton(Copy.ENTER, enabled = !model.busy, onClick = model::onEnter)
                ShellButton(Copy.REFRESH, enabled = !model.busy, onClick = model::onRefresh)
                if (model.notice.isNotEmpty()) {
                    Text(text = model.notice, fontSize = Dimens.textMd)
                }
                if (model.roleKnown && !model.signedIn && model.notice != Copy.ADMIN_ONLY) {
                    Text(text = Copy.ADMIN_ONLY, fontSize = Dimens.textLg)
                }
                val node = model.pack
                if (node == null || model.packMissing) {
                    Text(text = Copy.NO_PACK, fontSize = Dimens.textLg)
                } else {
                    PackContent(
                        node = node,
                        fields = model.fields,
                        enabled = !model.busy,
                        onButton = model::onPackButton,
                    )
                }
                model.backgrounds.forEach { file ->
                    LocalFilePreview(file)
                }
            }
        }
    }
}

private fun roleLabel(role: String): String = when (role) {
    "admin" -> "Administrador"
    "tutor" -> "Tutor"
    "student" -> "Estudiante"
    "coordinator" -> "Coordinador"
    else -> role
}

@Composable
private fun ShellButton(label: String, enabled: Boolean, onClick: () -> Unit) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier.fillMaxWidth().height(Dimens.button),
        shape = RoundedCornerShape(Dimens.radius),
        contentPadding = PaddingValues(horizontal = Dimens.gap, vertical = 0.dp),
    ) {
        Text(text = label, fontSize = Dimens.textLg)
    }
}

@Composable
private fun LocalFilePreview(file: File) {
    val stamp = file.lastModified()
    val length = file.length()
    val bytes = remember(file.absolutePath, stamp, length) {
        runCatching { file.readBytes() }.getOrDefault(ByteArray(0))
    }
    val bitmap = remember(bytes) {
        if (bytes.isEmpty()) null else BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
    }
    Text(text = Copy.BACKGROUND, fontSize = Dimens.textMd)
    if (bitmap != null) {
        Image(
            bitmap = bitmap.asImageBitmap(),
            contentDescription = Copy.BACKGROUND,
            modifier = Modifier.fillMaxWidth(),
            contentScale = ContentScale.FillWidth,
        )
    } else {
        Text(text = bytes.toString(Charsets.UTF_8).take(6000), fontSize = Dimens.textSm)
    }
}
