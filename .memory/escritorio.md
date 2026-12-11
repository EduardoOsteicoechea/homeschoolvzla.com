# Escritorio

Cliente nativo en C# y WPF (`desktop/`). La hoja de clase no va en un WebView ni en `InkCanvas`: el archivo sigue siendo SVG en milímetros de la hoja apaisada (279,4 × 215,9).

## Compilar

Desde la raíz del repo:

```text
dotnet build desktop -c Release
```

El exe queda en `desktop/bin/Release/`. No se sube al VPS. `desktop/bin/` y `desktop/obj/` no van a git.

## Archivos

| Archivo | Qué tiene |
| --- | --- |
| `Net/SiteClient.cs` | HTTP, cookies, renovación, CSRF, WebSocket y SSE |
| `Store/DeskStore.cs` | Copias en `%LocalAppData%\homeschoolvzla\` |
| `Store/UploadQueue.cs` | Cola sin conexión |
| `Store/TraceLog.cs` | Logs, uno por uno, con `client: desktop` |
| `Ink/InkSvg.cs` | Leer y escribir trazos, RDP, eps 0,03, grosor 0,1125 |
| `Ink/InkRoom.cs` | Sala: WebSocket y, si falla, SSE + POST |
| `Ink/SheetRaster.cs` | Fondo SVG a bitmap (Skia) y PNG de revisión |
| `Shell/AppModel.cs` | Sesión, destinos, hojas, revisión, cola |
| `Ui/EditorView.cs` | Lápiz, goma, zoom, fotos, indicador |
| `Ui/MainWindow.cs` | Entrar y el menú |
| `Ui/Chrome.cs` | Botones, cajas y la barra. Controles nativos de WPF, sin plantilla propia |

La barra del editor se arma de nuevo al cambiar de hoja. Los textos de sincronización se sueltan de su padre antes de volver a la barra. La hoja se encaja en el ancho y en el alto de la ventana, con un margen, para que no se salga. La pregunta acercada tapa la hoja y se rasteriza al tamaño de la pantalla, hasta 4096 px, para que el texto no se vea blando. Un borde discontinuo marca el límite: pasado ese borde el trazo se corta. Arrastrar con Mover desplaza; la rueda acerca hacia el puntero. La barra de la ventana no muestra título ni icono. Los botones de herramienta no tienen fondo: el que está en uso lleva una raya abajo y va en negrita. El de color muestra el color de la tinta.

## Sesión

Igual que `sesion-y-seguridad.md`. Si la renovación responde 401, se vuelve a Entrar. La tinta y la cola no se borran.

Las cookies se guardan en `session/cookies.json` dentro de esa carpeta local. No se imprimen. El cliente hace una sola llamada HTTP a la vez. Cuando una descarga termina, la pantalla abierta se vuelve a pintar con lo que quedó en disco. Si no, el clic parece no haber hecho nada.

## Tinta

Las constantes están en `InkSvg` y tienen que coincidir con la tabla de `sincronizacion-de-tinta.md`.

El lápiz de Windows dibuja. Con la herramienta Mover, el ratón y el dedo desplazan la hoja. El grosor es un deslizador de 0,05 mm a 1 mm. En la pregunta acercada se mide con el ancho de esa pregunta, igual que en la web. Si un trazo llega sin grosor, se usa 0,1125 mm. Al acercar con la rueda aparecen la barra vertical y la horizontal.

## Logs

`POST /api/android/logs` con `{"client":"desktop","lines":["…"]}`. La cola guarda hasta 4000 líneas. Al arrancar y al tocar "Enviar logs" se recorta a las 400 más nuevas. La misma línea dentro de 30 s no se repite.

Cada acción de esta máquina queda en `%LocalAppData%\homeschoolvzla\logs\actions.jsonl`, una línea JSON por hecho: pantalla, HTTP (método, ruta y código), sesión y excepciones. El último cierre inesperado también queda en `logs/crash.json`. Ahí no entran contraseñas, cookies ni el token CSRF.
