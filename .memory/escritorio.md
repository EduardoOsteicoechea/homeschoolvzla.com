# Escritorio

**Fuera del repositorio.** El árbol `desktop/` se quitó. Un exe ya instalado fuera de esta carpeta sigue donde esté. El código queda en el historial de git. El cliente que sigue en desarrollo es la web.

Cliente nativo en C# y WPF. La hoja de clase no iba en un WebView ni en `InkCanvas`: el archivo seguía siendo SVG en milímetros de la hoja apaisada (279,4 × 215,9).

## Compilar

Esa carpeta ya no está. El comando era `dotnet build desktop -c Release` y el exe quedaba en `desktop/bin/Release/`. No se subía al VPS.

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
| `Ui/ClasesView.cs` | Semana, plan del día y notas |
| `Ui/EditorView.cs` | Lápiz, goma, zoom, fotos, indicador |
| `Ui/MainWindow.cs` | Entrar y el menú |
| `Ui/Chrome.cs` | Botones, cajas y la barra. Controles nativos de WPF, sin plantilla propia |
| `Ui/ChatView.cs` | Chat por voz: el micrófono manda PCM al transcriptor en vivo y la frase cerrada va a DeepSeek |
| `Ui/MicPcm.cs` | Captura del micrófono a PCM 16 kHz |

En la última hoja de cada clase, un clic en un rectángulo vacío abre «Cargar imagen». La foto se dibuja dentro de ese rectángulo y se envía con el día `dN`.

La ventana no tiene barra de título y arranca maximizada, ocupando el área de trabajo sin un marco alrededor. Al abrir una hoja, la hoja ocupa toda la ventana. Debajo del botón de menú está el lápiz, y debajo del lápiz un icono por cada hoja de esa clase: el libro abre la clase, la edición abre la actividad y la cámara abre la evidencia. El icono en uso lleva una raya abajo. El lápiz abre la pregunta si la hoja es de actividad, y si no abre la hoja completa en edición. El único botón fijo es el de menú, arriba a la derecha, de 30 px, con 4 px de margen arriba y 8 px a la derecha. Lleva tres rayas de 2 px separadas por 2,5 px. Al pulsarlo se abren el menú principal y, a su derecha, las herramientas de la página. Los dos quedan en el lado derecho y llegan hasta el borde de la pantalla, sin marco. El botón de menú se oculta mientras están abiertos y vuelve al cerrarlos o al pulsar fuera. El principal mide 220 px. Arriba van cuatro iconos: mover, minimizar, maximizar y cerrar el menú. Mover arrastra la ventana. Cerrar el menú no cierra la aplicación. Salir, al pie y con fondo rojo y texto blanco, cierra la aplicación. Cada destino lleva un icono. El botón de menú no tiene marco. Chat no cambia de página: ocupa el lugar del menú de herramientas, a la derecha, con un ancho de la mitad de lo que queda al restar el menú general. Tiene su propio cierre. Abajo se escribe o se dicta. El texto se queda en la barra hasta que se pulsa el icono de enviar, y ese envío corta el micrófono y la transcripción. Hablar y enviar son botones de icono. Solo con la sesión abierta. Un clic en la pantalla, fuera de los paneles, cierra el menú. Lápiz cierra ese menú. En Clases, Revisar la clase está en las herramientas de la página. Con una pregunta abierta, el centro tiene deshacer y Revisar la pregunta. La pregunta acercada ocupa toda la pantalla, sin marco. La barra de la pregunta acercada mide 75 px: flecha, «1 de n» y flecha; pegada, el lápiz, el color, la goma, el trazo, el grosor y Revisar. A la derecha quedan cerrar y el menú. El lápiz de entrar no se muestra ahí. Los menús laterales empiezan debajo de esa fila. Color, trazo y grosor abren un cuadro. El lápiz y la goma solo cambian el modo. Cerrar es un botón rojo a la izquierda del menú. En la semana, cada materia es un botón con su nota: al pulsar la nota se abre la explicación. Cada día se descarga solo, y no se reemplaza una clase que ya tiene tinta. La barra lateral fija ya no está. Al volver a armar esas herramientas, los textos de sincronización se sueltan de su padre. La pregunta acercada tapa la hoja y se rasteriza al tamaño de la pantalla, hasta 4096 px, para que el texto no se vea blando. Un borde discontinuo marca el límite: pasado ese borde el trazo se corta. Arrastrar con Mover desplaza; la rueda acerca hacia el puntero. Los botones de herramienta no tienen fondo: el que está en uso lleva una raya abajo y va en negrita. El de color muestra el color de la tinta. El trazo en curso ya lleva el color y el grosor elegidos; no espera a soltar el lápiz. La revisión pregunta el avance cada 0,4 s. El servidor lee hasta ocho preguntas a la vez: en las de cuenta copia el número y lo compara aquí; en las abiertas copia la tinta y después pone la nota con los mismos criterios, sin mezclar las dos cosas.

## Preparación

La composición de la hoja está en la web, en `/app/preparacion`, y solo la usa el administrador. El escritorio ya no tiene esa pantalla. Aquí se abre la hoja publicada, se dibuja encima, se guarda en este equipo, se sube en cola y se sincroniza con la web.

## Planificación de 3er grado

En las semanas 11 a 40, la web y el escritorio leen `/eoschool/requirements/curriculum/day-sheets/d{día}.mppe-day.json`. La cabecera muestra la ruta: estudiante, 3er grado y la semana; en el plan, la semana vuelve a la fila de días y el último tramo es el título del día. Cada tarjeta muestra la fase y los temas. El jueves y el viernes, el aprendizaje de Lenguaje, Identidad, Ciencias y Matemática es el contenido de esa materia en la semana, el mismo que se comprende en los días de clase. «Ver plan» abre la lectura en el panel principal y «Volver a la semana» recupera la fila de cinco días. Las materias del JSON no crean hojas ni notas: solo el catálogo de tareas habilita esas acciones. Los días 51 a 55 tienen también hojas; del 56 al 200 solo hay planificación. Matemática de la semana 11 usa la planilla editable del día 49. Biblia es una sola hoja de preguntas. Una clase nueva lleva seis: dos del Antiguo Testamento, dos de poesía o sabiduría y dos del Nuevo Testamento. Ciencias pone tres evidencias a la derecha de las preguntas. Inglés parte la hoja en explicación y preguntas, y la figura queda debajo. Biblia reparte las quince preguntas en las cuatro columnas y deja la figura debajo. Ciencias e IA dejan la lectura a la izquierda y la figura a la derecha. IA acepta imagen, video y Blender.

La comparación dentro de una clase conserva el día y la materia solicitados aunque el mismo aprendizaje aparezca antes. Si esa ficha no está en la matriz y cita un programa, la comparación muestra la tarjeta de ese programa junto a Homeschool Venezuela. La ficha muestra tema, actividades y meta. En Programa, «Abrir clase» solo aparece si `hasSheet` es verdadero. Al abrir Programa, la materia queda en el tema del día escolar de esta semana: el aprendizaje de la ficha de ese día, y si ese día no está en la comparación, el de otro día de la misma semana.

## Sesión

Igual que `sesion-y-seguridad.md`. Si la renovación responde 401, se vuelve a Entrar. La tinta y la cola no se borran.

Las cookies se guardan en `session/cookies.json` dentro de esa carpeta local. No se imprimen. El cliente hace una sola llamada HTTP a la vez. Cuando una descarga termina, la pantalla abierta se vuelve a pintar con lo que quedó en disco. Si no, el clic parece no haber hecho nada. La flecha de un día pide las hojas de ese día al servidor. Si el día no tiene hojas, el tablero lo dice debajo del título.

## Tinta

Las constantes están en `InkSvg` y tienen que coincidir con la tabla de `sincronizacion-de-tinta.md`.

El lápiz de la tableta dibuja y, al soltarlo, suelta la hoja para que el siguiente toque pueda pulsar un botón. La pulsación larga no se convierte en clic derecho. Al abrir una clase se copian los dibujos guardados en el servidor; si en este equipo hay más trazos, se quedan. Con la herramienta Mover, el ratón y el dedo desplazan la hoja. El grosor es un deslizador ancho, de 0,05 mm a 1 mm, en el cuadro del botón de grosor. En la pregunta acercada se mide con el ancho de esa pregunta, igual que en la web. Si un trazo llega sin grosor, se usa 0,1125 mm. Al acercar con la rueda aparecen la barra vertical y la horizontal.

## Logs

`POST /api/android/logs` con `{"client":"desktop","lines":["…"]}`. La cola guarda hasta 4000 líneas. Al arrancar y al tocar "Enviar logs" se recorta a las 400 más nuevas. La misma línea dentro de 30 s no se repite.

Cada acción de esta máquina queda en `%LocalAppData%\homeschoolvzla\logs\actions.jsonl`, una línea JSON por hecho: pantalla, HTTP (método, ruta y código), sesión y excepciones. El último cierre inesperado también queda en `logs/crash.json`. Ahí no entran contraseñas, cookies ni el token CSRF.
