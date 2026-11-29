# homeschoolvzla.com

Static pages in `frontend/`. The Go API listens on `127.0.0.1:8088`. Nginx is the public entry.

Public page: `/homeschoolvzla`. The app lives under `/homeschoolvzla/app/`.

The first admin comes from `/etc/homeschoolvzla-api.env`. Only that account can register users. Session cookies are `__Host-access` (JWT, 15 minutes) and `__Host-refresh` (opaque, rotated on every refresh).
