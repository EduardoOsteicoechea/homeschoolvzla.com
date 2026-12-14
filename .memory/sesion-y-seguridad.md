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
- Escritorio (`desktop/Net/SiteClient.cs`):
  - Ante un 401 (salvo `/api/auth/*`), llama a una sola renovación y repite la petición.
  - Si otra renovación salió bien hace menos de 10 s, no repite. Si una falló hace menos de 30 s, no insiste.
  - El 409 cuenta como éxito.
  - En el handshake del WebSocket renueva pero no repite. La sala se reconecta sola.

**Por qué importa:** el acceso dura 15 minutos. Sin renovar, la sala, los guardados, la revisión y los logs dan 401.

## Cuando la renovación falla

Solo cuenta un **401** del servidor. Sin red (código 0) la app sigue funcionando con lo local.

- Web: `leaveForLogin` en `api.js` manda a `/entrar` si la página tiene `data-require-session="true"`. Al entrar de nuevo, el login vuelve a la última clase (`lastClass`).
- Escritorio:
  - `SiteClient.SessionLost` se pone en `true` y avisa a la ventana.
  - La ventana vuelve a Entrar con el aviso de que la sesión venció y la tinta sigue en este equipo.
  - Borra solo `docs/users/session.json`. **La tinta local y la cola se quedan**: se envían cuando se entra de nuevo.
  - No usa la sesión guardada si la renovación ya fue rechazada.
  - El login llama `SessionBack()`.

## CSRF

- `GET /api/auth/csrf` devuelve `{"csrf": "<token>"}` y pone `__Host-csrf` si falta.
- El token es `HMAC-SHA256(JWT_SECRET, "csrf|" + id)` (`csrfToken` en `auth.go`). No se guarda en memoria ni en Mongo, así que **sobrevive a los reinicios del API**.
- Toda petición que cambia datos manda `X-CSRF-Token` y `Origin`. El servidor recalcula el HMAC y compara (`csrfOK`).
- Antes de 2.18 el token vivía en un mapa en memoria: cada reinicio (cada deploy del backend) invalidaba todos los tokens y causaba 403 sueltos.

## Correo de recuperación

El botón «Enviar correo de recuperación» llama a `POST /api/auth/password-reset`. El enlace caduca a los 15 minutos. El API solo lo manda si `/etc/homeschoolvzla-api.env` trae `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM_ADDRESS` y `SMTP_FROM_NAME`. Si faltan el host o la dirección de origen, la pantalla dice que el correo no está configurado. Esas variables no van en git.

## Qué no hacer

- No guardes tokens en `localStorage`, `sessionStorage` ni en la URL.
- No pongas dos renovaciones en paralelo desde el mismo cliente.
- No imprimas cookies, tokens, CSRF ni la clave `hsv_` en logs o en el chat.
