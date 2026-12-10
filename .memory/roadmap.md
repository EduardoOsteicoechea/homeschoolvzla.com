# Roadmap

## Hecho

| Versión | Qué cambió | Por qué |
| --- | --- | --- |
| 2.13 | Simplificación RDP de trazos en web, Android y servidor | Hojas de varios MB cerraban la app |
| 2.14 | La sala abre con `https://`; el crash se sube desde otro hilo; rellenos nativos | `wss://` rompía OkHttp y cerraba la clase |
| 2.15 | Curvas suaves solo al dibujar; el servidor guarda en lotes (`queuePersist`) | Trazos muy rectos; los otros aparatos veían el cambio tarde |
| 2.16 | El trazo recuerda su tema; la sala junta puntos y reintenta el WebSocket; `ShellDns`; `GET /api/health` | El negro salía blanco en modo oscuro; sin sincronización; fallos de DNS |
| 2.17 | Android renueva la sesión ante 401; reenvíos con `merge`; límite de 1,5 MB; cola sin duplicados; logs arreglados; esperas crecientes; trazo 1,5× (0.1125 mm); eps 0.03 | A los 15 min todo daba 401; un reenvío podía borrar trazos de otro aparato; los logs no salían |
| 2.18 | Indicador de sincronización en la barra (web y Android); volver a entrar cuando la sesión vence; CSRF sin estado (HMAC); renovación de a una con 409 en carreras | El niño no sabía si su tinta llegó; la app quedaba "conectada" sin poder guardar; cada deploy invalidaba los CSRF |

## Siguiente, en orden

1. **Saber por qué Android no usa el WebSocket.**
   - Con la 2.18 instalada, lee los logs (`android.md`) y busca `ink-room fail … code=…`.
   - Si el código es 401, ya está resuelto por la renovación.
   - Si es otro, arregla eso. Es la mayor causa de lentitud: el respaldo por SSE + POST tarda unos 450 ms por mensaje.
2. **Reconexión de la sala en la web con espera creciente.** Hoy es 1,5 s fijo (`joinInkRoom` / `openInkEvents`). Copia el esquema de Android: 1 s, ×2, máximo 15 s, y vuelve a 1 s al recibir `hello`.
3. **Vigilar el tamaño de las hojas.**
   - Con eps 0.03 cada trazo guarda más puntos.
   - Si una hoja pasa de 1,5 MB, el `PUT …/answer` la rechaza.
   - El servidor compacta desde 100 KB (`inkCompactTriggerBytes`). Si molesta, sube el eps a 0.05 en los tres lados.
4. **Una sola fuente para las constantes de tinta.** Que el API sirva eps, grosor y distancia mínima, y que web y Android los lean. Hoy viven copiadas en tres lugares y pueden desalinearse.
5. **Guardar por trazo en vez de la hoja entera.** La red de seguridad manda el SVG completo. Mandar solo los trazos sin `ack` reduce bytes y choques.
6. **Límite de intentos en login y refresh.** El contrato de seguridad lo pide. Verifica si existe; si no, agrégalo por IP y por cuenta.

## Cómo trabajar un punto del roadmap

1. Lee el archivo de `.memory/` que lo explica.
2. Haz el cambio en web **y** Android si toca la app.
3. Sube las versiones (`flujo-de-trabajo.md`).
4. Compila, commit, push y mira el Deploy.
5. Actualiza este archivo: mueve el punto a "Hecho" con su versión y su porqué.
