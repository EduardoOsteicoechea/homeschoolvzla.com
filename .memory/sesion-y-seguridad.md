# Sesión y seguridad

## Cookies

| Cookie | Qué es | Dura |
| --- | --- | --- |
| `__Host-access` | JWT firmado | 15 minutos (`accessTTL`) |
| `__Host-refresh` | token opaco; Mongo guarda solo su hash (`auth_sessions`) | 30 días (`refreshTTL`) |
| `__Host-csrf` | id aleatorio de 32 hex | 12 horas |

Todas son `HttpOnly`, `Secure`, `Path=/`, sin `Domain`. Código: `backend/auth.go`.

## Renovación (refresh)

- `POST /api/auth/refresh` rota el token: el viejo queda marcado con `replacedBy` y `replacedAt`.
- Si alguien reusa un token ya rotado **después de 30 s** (`refreshRaceGrace`), el servidor revoca toda la familia de sesiones (protección contra robo).
- Si lo reusa **dentro de 30 s**, responde **409** y no revoca nada: es una carrera normal (dos pestañas, o dos peticiones que recibieron 401 a la vez). La cookie nueva ya está en el navegador, así que basta con repetir la petición.

Los clientes:

- Web (`frontend/js/lib/api.js`):
  - `refreshSession()` hace una sola renovación a la vez: las llamadas que llegan juntas esperan la misma promesa.
  - Trata el 409 como éxito.
  - `apiSend` renueva ante un 401 y repite la petición una vez.
- Android (`ShellApi.kt`):
  - Un interceptor de OkHttp: ante un 401 (salvo `/api/auth/*`), llama a `refreshShared()` y repite la petición.
  - `refreshShared()` usa un candado. Si otra renovación salió bien hace menos de 10 s, no repite. Si una falló hace menos de 30 s, no insiste.
  - El 409 cuenta como éxito.
  - En el handshake del WebSocket renueva pero no repite. La sala se reconecta sola.

**Por qué importa:** antes de 2.17 Android solo renovaba al abrir la app. A los 15 minutos todo daba 401 (sala, guardados, revisión, logs) hasta reiniciar.

## Cuando la renovación falla

Solo cuenta un **401** del servidor. Sin red (código 0) la app sigue funcionando con lo local.

- Web: `leaveForLogin` en `api.js` manda a `/entrar` si la página tiene `data-require-session="true"`. Al entrar de nuevo, el login vuelve a la última clase (`lastClass`).
- Android:
  - `ShellApi.sessionLost` se pone en `true` y llama `onSessionLost`.
  - `ShellViewModel.sessionExpired()` muestra la pantalla de entrar con el aviso `Copy.SESSION_LOST`.
  - Borra solo `docs/users/session.json`. **La tinta local y la cola se quedan**: se envían cuando el niño entra de nuevo.
  - `restoreSession()` no usa la sesión guardada si `sessionLost` es `true`.
  - El login llama `api.sessionBack()`.

## CSRF

- `GET /api/auth/csrf` devuelve `{"csrf": "<token>"}` y pone `__Host-csrf` si falta.
- El token es `HMAC-SHA256(JWT_SECRET, "csrf|" + id)` (`csrfToken` en `auth.go`). No se guarda en memoria ni en Mongo, así que **sobrevive a los reinicios del API**.
- Toda petición que cambia datos manda `X-CSRF-Token` y `Origin`. El servidor recalcula el HMAC y compara (`csrfOK`).
- Antes de 2.18 el token vivía en un mapa en memoria: cada reinicio (cada deploy del backend) invalidaba todos los tokens y causaba 403 sueltos.

## Qué no hacer

- No guardes tokens en `localStorage`, `sessionStorage` ni en la URL.
- No pongas dos renovaciones en paralelo desde el mismo cliente.
- No imprimas cookies, tokens, CSRF ni la clave `hsv_` en logs o en el chat.
