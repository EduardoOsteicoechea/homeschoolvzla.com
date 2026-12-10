# Sincronización de tinta

## Cómo se guarda un trazo

- La tinta de una hoja es un SVG. Cada trazo es un `<path>` con segmentos `M` y `L` (líneas rectas entre puntos).
- Cada trazo lleva `data-stroke` (id único, por ejemplo `s0a1b2…`), `data-theme` (`light` o `dark`, el tema en que se dibujó) y `data-region` (la pregunta).
- El SVG guarda los puntos. El suavizado (curvas) se aplica **solo al dibujar en pantalla**, nunca al guardar.
- Unidades: milímetros de la hoja carta.

## Constantes que deben coincidir en los tres lados

Si cambias una, cámbiala en los tres archivos en el mismo commit.

| Qué | Web | Android | Servidor | Valor |
| --- | --- | --- | --- | --- |
| Simplificación de trazos (RDP) | `INK_SIMPLIFY_EPS` en `frontend/js/lib/eoschool-homework-sheet.js` | `INK_SIMPLIFY_EPS_MM` en `InkData.kt` | `inkSimplifyEpsMm` en `backend/ink_compact.go` | 0.03 mm |
| Simplificación de rellenos | — | — | `inkFillEpsMm` | 0.1 mm |
| Distancia mínima entre puntos al dibujar | `dx*dx+dy*dy < 0.0009` en `actividades-editor.js` | `< 0.0009f` en `StrokeBoard.append` de `ClassEditorScreen.kt` | — | 0.03 mm |
| Grosor del lápiz | `STROKE_WIDTHS[0]` en `actividades-editor.js` | `strokeWidthMm` y los `optDouble("width", …)` en `ClassEditorScreen.kt` | acepta 0.05–2 | 0.1125 mm |
| Puntos por mensaje de la sala | `slice(from, from + 48)` | `POINT_BATCH` en `InkRoom.kt` | `inkPointBatch` en `ink_room.go` | 48 |

Más eps significa menos puntos y trazos más "rectos". Menos eps significa más fidelidad y SVG más grande.

## Los tres caminos de un trazo

### 1. En vivo: la sala de tinta

- Ruta: `GET /api/eoschool/curriculum/homework/ink?studentKey=…&planDay=…&section=…&sheet=…`.
- Primero intenta **WebSocket**. Si falla, usa **SSE** (`EventSource`) para recibir y `POST` a la misma ruta para enviar.
- Mensajes (`op`): `hello`, `begin`, `points`, `end`, `drop` (deshacer), `erase`, `ack`.
- Al conectar, el cliente manda `hello` con el último `seq` que vio. El servidor responde `hello` con la hoja completa (`svg`) o con `reload`, para que el cliente la baje (`?snap=1`).
- El servidor guarda la hoja en Mongo (`eoschool_homework_ink`) en lotes (`queuePersist`) y **después** manda `ack` al autor. No le reenvía al autor sus propios mensajes.
- Archivos: `backend/ink_room.go`, web `joinInkRoom` / `flushRoom` / `acceptInk` en `actividades-editor.js`, Android `InkRoom.kt` (`InkJoin`).

### 2. La red de seguridad: guardar la hoja completa

- Si el `ack` de un trazo no llega en 2 s, el cliente guarda la hoja entera.
- Web: `armRoomAck` → `roomForceSave = true` → `flushSave` → `PUT /api/eoschool/curriculum/homework` con `merge: true`.
- Android: `onMissed` → `publishInkFile` → `sendAnswer(…, "hoja", svg)` → `PUT /api/eoschool/curriculum/homework/answer` con `merge: true`.
- Con `merge: true`, el servidor **une** (`unionSheet` en `backend/eoschool_answer.go`): deja lo que mandó el cliente y agrega los trazos del servidor cuyo `data-stroke` no viene. Así un aparato atrasado no borra lo que dibujó otro.
- Sin `merge`, la hoja se **reemplaza**. Android lo usa solo cuando de verdad se borró algo (`persistInkDoc(…, merge = false)`, por ejemplo con la goma).
- Límite del cuerpo de `answer`: 1,5 MB (`answerSVGMaxBytes`).

### 3. Sin conexión: la cola

- Web: IndexedDB (`frontend/js/lib/homework-store.js`), stores `ink` y `outbox`. `flushOutbox` reintenta con `RETRY_MS = [1000, 3000, 8000, 20000, 45000, 60000]`.
- Android: archivos `queue/*.json` (`UploadQueue` en `ShellApi.kt`). Corre al abrir la hoja y en cada reconexión de eventos.
  - Antes de enviar comprueba `GET /api/health`.
  - Deja solo el último trabajo por destino (no reenvía hojas viejas).
  - Borra los trabajos que nunca van a pasar: 400, 404, 409, 410, 413, 422.
  - Para en el primer fallo de red (código 0).
  - Al reenviar una hoja le agrega `merge: true` si no lo trae.

## Reintentos

| Parte | Espera |
| --- | --- |
| Envío por POST en la sala (Android) | 400 ms → ×2 → máximo 5 s |
| Reconexión de la sala (Android) | 1 s → ×2 → máximo 15 s; vuelve a 1 s al recibir `hello` |
| Reconexión de la sala (web) | 1,5 s fijo (pendiente: ver `roadmap.md`) |
| `apiSend` en la web | GET 2 reintentos, el resto 1, solo con 0/502/503/504 |
| Outbox web | `RETRY_MS` |
| Logs de Android | 200 ms → ×2 → máximo 15 s |

## Indicador de sincronización (2.18)

Un botón en la barra izquierda del editor, justo debajo de "Bajar del servidor". Mismos estados en web y Android:

| Estado | Icono | Color | Cuándo |
| --- | --- | --- | --- |
| `live` | nube con check | verde | Sala conectada y nada pendiente |
| `busy` | nube que sincroniza | acento | Hay mensajes sin `ack` o guardados en cola |
| `off` | nube tachada | rojo | Sin red, o hay pendientes y la sala no está conectada |
| `wait` | nube | gris | Conectando, sin pendientes |

El número abajo a la derecha es la cantidad de cambios pendientes. Al tocarlo se abre "Progreso de guardado".

- Web: `paintSync()` en `actividades-editor.js`; CSS `.homework-task__sync` en `site.css`. Cuenta `dirtySet + roomAck + roomOut + saveJob`.
- Android: `SyncButton` en `ClassEditorScreen.kt`. Cuenta `InkJoin.waiting()` más `queuedUploads()`. Se actualiza cada segundo.

## Prueba a mano (no hay tests automáticos)

1. Abre la misma hoja en la web y en el teléfono. El indicador debe ponerse verde en los dos.
2. Dibuja en el teléfono. Debe aparecer en la web en menos de un segundo, y el indicador volver a verde.
3. Pon el teléfono en modo avión y dibuja. El indicador se pone rojo con un número.
4. Quita el modo avión. En unos segundos el número baja a cero y el trazo aparece en la web.
5. Dibuja en la web con el teléfono sin red, luego reconecta el teléfono. Ningún trazo de la web debe desaparecer.
