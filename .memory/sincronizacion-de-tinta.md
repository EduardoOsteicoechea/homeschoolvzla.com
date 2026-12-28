# Sincronización de tinta

## Cómo se guarda un trazo

- La tinta de una hoja es un SVG. Cada trazo es un `<path>` con segmentos `M` y `L` (líneas rectas entre puntos).
- Cada trazo lleva `data-stroke` (id único, por ejemplo `s0a1b2…`), `data-theme` (`light` o `dark`, el tema en que se dibujó) y `data-region` (la pregunta). Si el lápiz está en línea discontinua, el trazo guarda `stroke-dasharray`.
- El SVG guarda los puntos. El suavizado (curvas) se aplica **solo al dibujar en pantalla**, nunca al guardar.
- Unidades: milímetros de la hoja carta.

## Constantes que deben coincidir en los tres lados

Si cambias una, cámbiala en la web, en el escritorio y en el servidor en el mismo commit. Android queda con el valor viejo mientras esté pausado; no lo muevas salvo que se reanude.

| Qué | Web | Escritorio | Servidor | Valor |
| --- | --- | --- | --- | --- |
| Simplificación de trazos (RDP) | `INK_SIMPLIFY_EPS` en `frontend/js/lib/eoschool-homework-sheet.js` | `InkSvg.EpsMm` en `desktop/Ink/InkSvg.cs` | `inkSimplifyEpsMm` en `backend/ink_compact.go` | 0.03 mm |
| Simplificación de rellenos | — | — | `inkFillEpsMm` | 0.1 mm |
| Distancia mínima entre puntos al dibujar | `dx*dx+dy*dy < 0.0009` en `actividades-editor.js` | `InkSvg.MinDist2` en `desktop/Ink/InkSvg.cs` | — | 0.03 mm |
| Grosor del lápiz | deslizador `0.05`–`1` en `actividades-editor.js` | el mismo deslizador en `EditorView` | acepta 0.05–2 | el control va de 0,05 a 1 mm, de 0,01 en 0,01. En la pregunta acercada el grosor usa el ancho de esa pregunta, igual que la web. Si el trazo no trae grosor, 0,1125 mm |
| Puntos por mensaje de la sala | `slice(from, from + 48)` | `InkSvg.PointBatch` en `desktop/Ink/InkSvg.cs` | `inkPointBatch` en `ink_room.go` | 48 |

Más eps significa menos puntos y trazos más "rectos". Menos eps significa más fidelidad y SVG más grande.

## Los tres caminos de un trazo

### 1. En vivo: la sala de tinta

- Ruta: `GET /api/eoschool/curriculum/homework/ink?studentKey=…&planDay=…&section=…&sheet=…`.
- Primero intenta **WebSocket**. Si falla, usa **SSE** (`EventSource`) para recibir y `POST` a la misma ruta para enviar.
- Mensajes (`op`): `hello`, `begin`, `points`, `end`, `drop` (deshacer), `erase`, `ack`.
- Al conectar, el cliente manda `hello` con el último `seq` que vio. El servidor responde `hello` con la hoja completa (`svg`) o con `reload`, para que el cliente la baje (`?snap=1`). Al pintar ese retrato, el cliente conserva los trazos locales que todavía no vienen en él. Una reconexión no borra el último trazo.
- El servidor guarda la hoja en Mongo (`eoschool_homework_ink`) en lotes (`queuePersist`) y **después** manda `ack` al autor. No le reenvía al autor sus propios mensajes.
- Archivos: `backend/ink_room.go`, web `joinInkRoom` / `flushRoom` / `acceptInk` en `actividades-editor.js`, escritorio `desktop/Ink/InkRoom.cs`. Android `InkRoom.kt` queda congelado.

### 2. La red de seguridad: guardar la hoja completa

- Si el `ack` de un trazo no llega en 2 s, el cliente guarda la hoja entera.
- Web: `armRoomAck` → `roomForceSave = true` → `flushSave` → `PUT /api/eoschool/curriculum/homework` con `merge: true`.
- Escritorio: `onMissed` → guardar el SVG de la hoja → `PUT /api/eoschool/curriculum/homework/answer` con `merge: true`.
- Con `merge: true`, el servidor **une** (`unionSheet` en `backend/eoschool_answer.go`): deja lo que mandó el cliente y agrega los trazos del servidor cuyo `data-stroke` no viene. Así un aparato atrasado no borra lo que dibujó otro.
- Sin `merge`, la hoja se **reemplaza**. El escritorio lo usa solo cuando de verdad se borró algo (la goma).
- Límite del cuerpo de `answer`: 1,5 MB (`answerSVGMaxBytes`).

### 3. Sin conexión: la cola

- Web: IndexedDB (`frontend/js/lib/homework-store.js`), stores `ink` y `outbox`. Cada trazo queda en `ink` aunque la sala esté en vivo. `flushOutbox` reintenta con `RETRY_MS = [1000, 3000, 8000, 20000, 45000, 60000]`.
- Al abrir la hoja, la web compara la copia de este aparato y la del servidor por área de pregunta y por área de respuesta. Si solo una copia tiene tinta en un área, se queda esa. Si las dos tienen tinta y los trazos no coinciden, un modal muestra esa área lado a lado y pregunta cuál conservar. El SVG sigue siendo uno por hoja. El registro de esa comparación cuenta trazos por área y no guarda coordenadas ni el SVG.
- El botón **Subir** de la barra izquierda lista las hojas de esa cola y los dibujos de ese día que ya están en el aparato, aunque no hayan entrado en la cola. Al confirmar, las manda. Incluye las que un «Este día ya pasó» había detenido y las que el servidor rechazó una vez. Ese 409 no vuelve a detenerlas. Un envío de Subir se une al dibujo que ya está en el servidor, también si la materia ya tiene nota. Una hoja cerrada con el candado sigue quieta.
- Un día ya pasado acepta el dibujo cuando esa materia no tiene nota ni intento calificado. Si ya tiene nota, la hoja no se pisa.
- Escritorio: archivos `queue/*.json` (`UploadQueue` en `desktop/Store/UploadQueue.cs`). Corre al abrir la hoja y en cada reconexión de eventos.
  - Antes de enviar comprueba `GET /api/health`.
  - Deja solo el último trabajo por destino (no reenvía hojas viejas).
  - Borra los trabajos que nunca van a pasar: 400, 404, 409, 410, 413, 422.
  - Para en el primer fallo de red (código 0).
  - Al reenviar una hoja le agrega `merge: true` si no lo trae.

## Reintentos

| Parte | Espera |
| --- | --- |
| Envío por POST en la sala (escritorio) | 400 ms → ×2 → máximo 5 s |
| Reconexión de la sala (escritorio) | 1 s → ×2 → máximo 15 s; vuelve a 1 s al recibir `hello` |
| Reconexión de la sala (web) | 1,5 s fijo (pendiente: ver `roadmap.md`) |
| `apiSend` en la web | GET 2 reintentos, el resto 1, solo con 0/502/503/504 |
| Outbox web | `RETRY_MS` |
| Logs del escritorio | 200 ms → ×2 → máximo 15 s |

## Indicador de sincronización (2.18)

Un botón en la barra izquierda del editor, debajo de Criterios generales. No sube ni baja la hoja a mano: el trazo sale solo por la sala y por la cola. El botón dice si ese trabajo llegó y abre el progreso. Mismos estados en web y escritorio:

| Estado | Icono | Color | Cuándo |
| --- | --- | --- | --- |
| `live` | nube con check | verde | Sala conectada y nada pendiente |
| `busy` | nube que sincroniza | acento | Hay mensajes sin `ack` o guardados en cola |
| `off` | nube tachada | rojo | Sin red, o hay pendientes y la sala no está conectada |
| `wait` | nube | gris | Conectando, sin pendientes |

El número abajo a la derecha es la cantidad de cambios pendientes. Al tocarlo se abre "Progreso de guardado".

- Web: `paintSync()` en `actividades-editor.js`; CSS `.homework-task__sync` en `site.css`. Cuenta `dirtySet + roomAck + roomOut + saveJob`.
- Escritorio: el botón de sincronización en `desktop/Ui/EditorView.cs`. Cuenta lo que la sala no ha confirmado más los trabajos de la cola. Se actualiza cada segundo.

## Tinta de v2

La clase v2 no usa la sala ni el SVG de la hoja. Cada ítem de respuesta guarda su propio SVG, en coordenadas locales de esa caja, con `PUT /api/eoschool/curriculum/homework-v2/item`. Cada trazo pide guardar, pero si ya hay un guardado en curso de ese ítem, solo queda el último SVG. Así una respuesta escrita a mano en el teléfono no encola un PUT por cada trazo. La copia local vive en IndexedDB `hs-homework-v2`, con una sola conexión reutilizada. Un guardado no toca `eoschool_homework_ink` ni la tinta de otro ítem. La nota, la explicación y lo que se leyó de ese ítem quedan en el mismo documento. El promedio de la materia se queda en v2 y no escribe `activity_scores`.

Cada documento abierto recibe un `deviceId` en `localStorage`. `PUT …/homework-v2/presence` anota el aparato. `PUT …/homework-v2/fragment` guarda la copia de ese aparato y si el fragmento sigue en cola. `GET …/homework-v2/fragments` lista las copias agrupadas por `fragmentId`. `POST …/homework-v2/fragment/set` adopta una copia como la del niño. Esas colecciones son `eoschool_homework_v2_devices` y `eoschool_homework_v2_device_frags`. El tray de la barra izquierda las muestra y no escribe en v1. El recuadro de respuesta queda siempre visible, con borde 1 px dashed `#eee` y sin fondo. No hay un botón que lo marque con un fondo.

Comparar en v2 lee la misma ruta que v1: `GET /api/eoschool/curriculum/comparison?planDay=&section=`. El tablero de `/app/v2/clases` abre estudiante, nivel, semanas desde el día 56, días y materias, y no pisa esa comparación. En cada materia el tablero muestra el puntaje global: la suma de los puntajes de cada pregunta, con 0 en las preguntas todavía sin revisar, dividida entre la cantidad de preguntas. El puntaje de cada pregunta es el 60 por ciento del contenido más el 40 por ciento de la ortografía y la gramática, con el medio punto hacia arriba: 50 y 100 dan 70.

En la actividad y en el par, Deshacer vuelve a la tinta de antes de esa acción, también si fue un borrado, y también en la hoja acercada. Al terminar un trazo se guarda y se copia la misma tinta a la otra vista, sin volver a armar la caja mientras se dibuja. Un guardado que llega tarde no pisa un trazo o un borrado más nuevo. Desde la hoja de clase, Par y Actividad abren las preguntas de la hoja de actividad.

Matemática v2 pinta las unidades de la planilla, incluida la cuadrícula, y deja la tinta en las cajas verdes. El chat inmersivo recorta la pregunta abierta y manda ese recorte con el mensaje. El recorte de la revisión y el del chat se rasterizan a 12 píxeles por milímetro. Si ese PNG pasa de 2 500 000 bytes, la escala baja de a un píxel y no queda por debajo de 8. La hoja en pantalla no usa esa escala.

La clase inmersiva de v2 lee el texto fuente de cada unidad, con `**negrita**` y listas, y no solo el SVG plano. El dictador lee ese mismo texto sin las marcas.

En la barra de progreso de v2, los cuadritos van en un bloque que crece hasta las flechas de abajo y se desplaza, igual que las otras barras laterales. Cada barra de clases v2 se pliega con el botón del borde, igual que en el creador: queda una franja de `calc(var(--icon-size) * 1.25)` y el nombre se lee en vertical, hacia arriba y arriba, solo mientras está plegada. Ese botón queda por encima del tablero y de los diálogos de la clase, para que se vea el círculo entero. En tableta y en escritorio, el botón de la barra 1 pasa todas las barras laterales a la derecha, con la barra 1 al borde derecho, o las vuelve a la izquierda. En el teléfono de clases ese botón vive dentro del menú. El plegador queda en el borde que mira al contenido.

En la actividad inmersiva de v2, si el panel principal es más ancho que alto, el recuadro de la respuesta queda a la derecha de la pregunta. Si el panel es más alto que ancho, van uno debajo del otro. En los dos casos cada recuadro conserva la proporción y las medidas que tiene en la hoja carta. Si no caben, se escalan juntos, con el mismo factor en el ancho y en el alto. No se estira un lado sin el otro. En el par inmersivo esos recuadros siguen el sitio de la hoja. El recuadro de respuesta queda siempre visible: borde 1 px dashed `#ccc` y ningún fondo, en Filas, en Reticular y en Líneas, también en la hoja completa. El trazo mide 6 px y el hueco 4 px. En la vista de hoja de clases, y al imprimir, se dibuja la retícula de Filas y las filas de Líneas. Matemática conserva su cuadrícula. En la actividad inmersiva y en el par, el recuadro de respuesta dibuja esa misma guía dentro de la caja: en Líneas, las filas de 6 mm, la banda central de 3 mm, la raya discontinua de caligrafía, 1,75 mm encima del borde inferior de esa banda, y ese borde inferior, que es la línea de base y también va discontinuo; en Filas, las bandas de 3 mm; en Matemática, la cuadrícula de 3 mm. Esas rayas no entran en el SVG de la tinta. En la vista de hoja de clases, y al imprimir, las filas de Líneas llevan esas mismas rayas discontinuas. El espacio de escritura de una hoja de escritura a mano no lleva rayas verticales: las letras no tienen el mismo ancho, y la M es más ancha que la Y. El tope de la banda de 3 mm sigue continuo. Las rayas discontinuas de Líneas llevan trazo de 0,9 mm y hueco de 0,6 mm, y van en `#cdcdd0`. El porqué está en `escritura-sin-cuadricula.md`. La tarjeta de la actividad inmersiva no lleva borde gris. La tinta sigue en coordenadas locales de la caja de respuesta. El panel de la actividad inmersiva y los dos paneles del par inmersivo dejan `var(--space-padding)` de relleno. El porqué está en `fragmentos-de-hoja.md`.

En la hoja completa de clases v2 el lápiz no escribe. La hoja muestra la tinta de cada fragmento. La tinta entra solo en la actividad inmersiva, en el par y en el dictado. En esa hoja, un toque en la pregunta abre la actividad inmersiva en esa pregunta, el cuadrito de puntaje abre la explicación, y un toque en un recuadro de la clase abre la clase inmersiva en ese recuadro. La barra 3 queda visible en la vista de hoja y solo lleva la mano: mueve la hoja y acerca o aleja. La clase inmersiva no abre esa barra y no deja dibujar.

La revisión v2 deja en la consola cada paso con `[v2-review]`: clic, espera de guardado, de dónde sale la tinta, recorte, envío, recarga y cierre. Mientras revisa, el botón queda ocupado. Al terminar recarga la clase sin abrir el diálogo de dos copias. El servidor anota esa pregunta en el registro de revisión. Si al abrir la clase la tinta de este aparato y la del servidor no coinciden, el diálogo de dos copias ocupa el panel principal: las dos copias van lado a lado y las opciones quedan centradas abajo.

La mano Mover, el lápiz de v2, el color, la goma, el grosor y deshacer van en la barra 3, la de la actividad. Debajo de Deshacer, solo en la actividad inmersiva y en el par inmersivo, un botón borra toda la tinta del fragmento abierto y deja los demás fragmentos, la guía y la hoja. La mano queda arriba, encima del lápiz. La barra 3 no muestra Pincel ni Línea discontinua. El trazo usa Grafito y línea continua. El grosor de partida es 0,17 mm. La barra 2 deja los modos y las hojas. En la vista de hoja la barra 3 se ve y solo lleva la mano. En la actividad inmersiva no se pasa a la pregunta siguiente hasta que la abierta queda en 100, y los cuadritos de las preguntas siguen grises hasta ese 100. Cuando una pregunta queda en 100 y el usuario pulsa Continuar, si la clase estaba antes en actividad inmersiva se abre la pregunta siguiente en ese modo; si esa pregunta es la última, se abre la vista de la hoja completa. Un puntaje menor que 100 no toma este camino. Esa regla vive junta en `frontend/js/pages/v2-clases.js` (`continuePerfectAsk`), `docs/continuar-puntaje-perfecto.md` y `.cursor/rules/continuar-puntaje-perfecto.mdc`. El lápiz vuelve a dibujar al tocarlo, también si estaba en borrador. El color abre la rueda, la paleta y la intensidad. El grosor abre el deslizador de 0,05 a 1 mm. Guardar la tinta no pisa la nota. Al volver a revisar una pregunta, el cuadrito, el puntaje y el promedio de la materia se actualizan. Una nota 0 también llega al cliente y pinta el cuadrito de rojo. El modal de resultado sale al terminar esa revisión; al entrar otra vez a la pregunta queda solo el recuadro con su puntaje. El puntaje de la pregunta es el 60 por ciento del contenido más el 40 por ciento de la ortografía y la gramática, con el medio punto hacia arriba: 50 y 100 dan 70. Esa misma cuenta vale después de una réplica. El puntaje de la clase sigue siendo la suma truncada de los puntajes de las preguntas, dividida entre la cantidad de preguntas. En una pregunta, la columna izquierda muestra la imagen, el puntaje de contenido y el de ortografía. Debajo de cada uno de esos dos números va una línea de 0,85 rem con los puntos que ese puntaje aporta al puntaje de la pregunta: el contenido sobre 60 y la ortografía sobre 40. El contenido se redondea con el mismo medio punto hacia arriba, y la ortografía queda con el resto, para que las dos líneas sumen el puntaje de la pregunta. Contenido 100 muestra 60 de 60; contenido 50 muestra 30 de 60; ortografía 90 muestra 36 de 40; ortografía 100 muestra 40 de 40. Abajo, en una sola barra, van el puntaje de la pregunta, el de la clase, Copiar y Continuar o Repetir. Esa barra no lleva Debatir. El texto de Copiar y de Continuar o Repetir mide 1,25 rem. En tableta esos botones siguen en 3,25 rem de alto. Cada pastilla de ortografía o gramática lleva su propio Debatir. El error de contenido también lleva su propio Debatir. Cada debate discute solo ese error y abre un modal de escritura a mano, con las mismas rayas de la respuesta cubriendo todo el recuadro. En la actividad inmersiva y en el par inmersivo, mientras ese modal está abierto, acercar, dibujar, borrar, deshacer y vaciar operan el modal Debatir, no el recuadro de respuesta. Se ocultan la barra 2, Revisar y Chat. Al cerrar, esos controles vuelven al recuadro de respuesta. Fuera de esos dos modos, Debatir se queda como estaba. Esa regla vive junta en `frontend/js/pages/v2-clases.js` (`debateChrome`), `docs/debatir-modal.md` y `.cursor/rules/debatir-modal.mdc`. La X de arriba a la derecha cierra y cancela. Abajo, de derecha a izquierda: Enviar, el botón de adjuntar imagen, y un recuadro dashed con las miniaturas, visible aunque todavía no haya imagen. Una imagen adjunta sin escritura a mano cuenta como réplica, también en un error de ortografía. Cada error guarda su última réplica, SVG y adjuntos, en el mismo documento del ítem. No se pinta en la hoja de clase. Si ya hay réplica, un cuadrado con un rayo queda a la izquierda del cuadrito de puntaje y abre la última. Si la réplica se acepta, el error original sigue a la vista; debajo dice que esa corrección fue debatida y muestra el razonamiento con el que el modelo aceptó la réplica. Las imágenes adjuntas van a `app/<userId>_<alumno>_replica_<día>_<materia>_<ítem>_<16 hex>.webp`. Si la réplica es lógica contra ese único error y contra lo que la pregunta dijo, se ajusta solo el puntaje de ese error y se recalcula el puntaje de la pregunta y el de la clase. Si no es lógica, el puntaje se queda. En la clase entera la columna izquierda muestra la imagen y el puntaje de ortografía, y esa misma barra lleva el puntaje de la clase, Copiar y Continuar o Repetir. El modal no lleva el título «Revisión de la pregunta» ni «Revisión de la clase». La imagen de la izquierda y la primera caja de la derecha empiezan a la misma altura. Las pastillas de ortografía llevan radio de 4 px. A la derecha, el orden de las cajas es: ortografía y gramática, pregunta, lo escrito, razonamiento, veredicto, y el error solo cuando hay error. La caja Razonamiento queda siempre a la vista, con el razonamiento oculto de esa conclusión. El prompt pide devolver siempre ese razonamiento y no dejar el campo vacío. Si el modelo lo deja vacío, la revisión reintenta y, si sigue vacío, guarda un razonamiento armado con el puntaje y el error. Al abrir una revisión vieja sin ese campo, la caja igual muestra ese texto. La primera caja de la derecha es siempre la evaluación de ortografía y gramática, tanto si la respuesta pasa como si falla. Esa caja muestra el puntaje de ortografía y cada error en una pastilla. La copia de la tinta conserva la letra del niño. La ortografía y el contenido son pedidos distintos al modelo, y los dos miran la imagen. Si la ortografía lista detecciones, un tercer pedido manda esas detecciones y el mismo recorte al mismo modelo de visión, y pide conservar solo las que la letra sí muestra. El puntaje de ortografía y las pastillas usan solo las detecciones conservadas. El contenido no baja por ortografía y ese pedido no cambia. Un 100 de contenido exige contenido perfecto. Un 100 de ortografía exige que la tinta no tenga errores de ortografía ni de gramática. El título de la caja de la pregunta es «Pregunta», el enunciado va en letra normal y no lleva la X. En el teléfono, esa revisión de una pregunta parte el modal en 40 % a la izquierda y 60 % a la derecha, y las cajas de la derecha miden lo mismo mientras el texto cabe. La revisión de la clase entera usa ese mismo 40 % y 60 % en el teléfono, para que las pastillas de ortografía se lean. En la actividad inmersiva el modal de proceso sigue a la vista hasta que el resultado está listo, o hasta que se pulsa Cancelar. Ese modal, y el del archivo del día, son chicos, caben en su contenido y quedan centrados en el panel principal, para que se vea lo que hay detrás. El recuadro lleva una sombra hacia abajo y a la derecha (`0.625rem 0.75rem 1.25rem rgb(11 11 12 / 0.42)`; en tema oscuro `0.625rem 0.75rem 1.5rem rgb(0 0 0 / 0.78)`), para que se lea como una capa aparte de los ítems de debajo. La letra de ese modal, y la de lo que hay dentro, mide `--font-size-lg` (1,25 rem). El título, el paso y el conteo dejan 1,5 rem de margen inferior. En la revisión de una pregunta y en la de la clase entera, la línea del proceso actual, como «Leyendo la respuesta», va dentro de una pastilla verde que ocupa todo el ancho de la línea del modal, y el cargador chico queda al extremo derecho de esa pastilla. El arco que gira de ese cargador es blanco. El resto del círculo se queda como estaba. El cargador mide 0,9 veces `--icon-size`. El archivo del día no lleva esa pastilla. El hueco del panel sigue el lado de las barras: si las barras están a la derecha, el centro del modal se corre con el panel, también al recargar con `hs-bars-side`. El hueco entre esas dos columnas es `--rail-gap`. Las pastillas de ortografía, lo escrito, el razonamiento, el veredicto y el contenedor de error van en 1,25 rem. La pregunta de ese resultado va en 1,015748 rem, 4,3 mm a raíz de 16 px. Si una caja no alcanza, esa caja o la columna se desplaza y el texto no se corta. En el teléfono las cajas de la derecha usan el relleno de `--rail-gap`, el texto no lleva la sangría de `--space-padding` y el interlineado es 1,25, para que la pregunta larga, lo escrito y el error quepan. Los puntajes no bajan de su tamaño anterior. En el teléfono, Copiar y Continuar o Repetir miden 1,5 veces de alto, y su texto mide 1,25 rem. En todas las vistas, teléfono, tableta y escritorio, esa barra de abajo es una sola franja horizontal. La caja de lo escrito muestra el texto completo que se leyó, sin cortarlo a 180 letras. Cancelar solo aparece mientras la revisión sigue.

## Prueba a mano (no hay tests automáticos)

1. Abre la misma hoja en la web y en el escritorio. El indicador debe ponerse verde en los dos.
2. Dibuja en el escritorio. Debe aparecer en la web en menos de un segundo, y el indicador volver a verde.
3. Corta la red del escritorio y dibuja. El indicador se pone rojo con un número.
4. Vuelve la red. En unos segundos el número baja a cero y el trazo aparece en la web.
5. Dibuja en la web con el escritorio sin red, luego reconecta el escritorio. Ningún trazo de la web debe desaparecer.
