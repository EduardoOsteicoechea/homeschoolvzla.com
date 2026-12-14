# Android

**Pausada.** No se le agregan pantallas ni se corrige la tinta aquí. El árbol `android/` queda como referencia del protocolo. El Deploy de `main` no arma el APK; solo un `workflow_dispatch` lo vuelve a firmar.

App nativa en Kotlin + Compose (`android/app/src/main/java/com/homeschoolvzla/shell/`). La hoja de clase **no** va en un WebView. El escritorio también está pausado. El cliente que sigue en desarrollo es la web.

## Archivos clave

| Archivo | Qué tiene |
| --- | --- |
| `ShellApi.kt` | Cliente HTTP (OkHttp), cookies, renovación de sesión, `ShellDns`, `UploadQueue` |
| `ShellController.kt` | Login, sesión guardada, `sendAnswer`, `joinInk`, eventos de respuestas |
| `ShellScreen.kt` | `ShellViewModel` (estado de la app), envío de logs, pantalla de entrar |
| `InkRoom.kt` | `InkJoin`: la sala de tinta (WebSocket, o SSE + POST) |
| `InkData.kt` | Leer y escribir el SVG de tinta, simplificación RDP |
| `Trace.kt` | Log local y su envío al servidor |
| `screens/ClassEditorScreen.kt` | El editor: lápiz, barras, `SyncButton`, dibujo de trazos |
| `Dimens.kt` | Medidas y textos (`Copy`) |

## No se puede compilar aquí

No hay Android SDK en esta máquina. El APK lo arma el Deploy. Antes de subir, revisa el diff de Kotlin buscando:

- `continue` o `break` dentro de un lambda (`run { }`, `repeat`, `forEach`, `use { }`). Solo valen dentro de un `while` o `for` de verdad.
- `return` dentro de un lambda que no es `inline`. Usa `return@etiqueta`.
- Imports nuevos que falten (iconos como `Icons.Filled.CloudOff` necesitan su `import`).
- `java.util.ArrayDeque` no tiene `removeAt`; usa `iterator.remove()`.
- No importes `androidx.compose.foundation.layout.weight`.

## Reglas del editor

- `LocalMinimumInteractiveComponentSize` es `0.dp`.
- `sheet = target.sheet.coerceAtLeast(1)`; nunca `coerceIn(1, count)`.
- Los rasters se hacen con `produceState` en `Dispatchers.Default`. `paintSvg` modifica su instancia de `SVG`, no la compartas.
- En zoom, el rectángulo de la página para `drawLive` es `page` y el raster es `zoomPaper`.
- Cambiar de hoja llama a `leaveInkRoom`.
- `InkJoin` es pública.
- No hay botón de eReport.

## Red

- `ShellDns`: si el DNS del teléfono falla, usa la última IP buena y, si no hay, `ShellConfig.FALLBACK_IP`. TLS sigue validando el certificado por nombre.
- La sala abre el WebSocket con una URL `https://` (OkHttp la convierte). Con `wss://` OkHttp fallaba y cerraba la clase.
- Si el WebSocket falla, la sala usa SSE + POST, que es más lento: un POST de unos 450 ms por mensaje. Cada reconexión de SSE vuelve a intentar el WebSocket.

## Logs

- `Trace.event(acción, detalle)` solo encola la línea y despierta el hilo `trace-ship`. Cada línea sale sola por `POST /api/android/logs`, de la más vieja a la más nueva. No vuelvas a enviar en lotes.
- La cola guarda hasta 4000 líneas. Al arrancar y al tocar "Enviar logs" en el menú se recorta a las 400 más nuevas (`SHIP_BACKLOG`). Una línea `logs omitidas=N` dice cuántas se saltaron.
- La misma línea repetida dentro de 30 s no se repite. Sale una vez con `(+N iguales)`.
- `logCall` no registra `/health`, `/api/health` ni `/api/android/logs`. Pedir el CSRF para enviar logs es silencioso. Antes de 2.17 estas peticiones generaban más logs y la cola crecía sola.
- Para leerlos: `GET /api/v1/android/logs?limit=N` (máximo 100) con `Authorization: Bearer hsv_…`. La clave está en `.homework/.env`. No la imprimas.
- Líneas útiles:
  - `ink-room fail <Excepción> code=<http>`: por qué no abrió el WebSocket.
  - `session refresh code=<http>`: resultado de renovar la sesión.
  - `queue-run sent= failed= dropped=`: resultado de una vuelta de la cola.
  - `ink-room safety sheet= sent=`: se usó la red de seguridad.

## Sesión

Ver `sesion-y-seguridad.md`. Lo propio de Android:

- Cuando la sesión vence de verdad, se vuelve a la pantalla de entrar con `Copy.SESSION_LOST`.
- La tinta local y la cola **no se borran**. Se envían al entrar de nuevo.
