# homeschoolvzla.com

Static pages in `frontend/`. The Go API listens on `127.0.0.1:8088`. Nginx is the public entry.

Public page: `/`. The app lives under `/app/`.

The first admin comes from `/etc/homeschoolvzla-api.env`. Only that account can register users. Session cookies are `__Host-access` (JWT, 15 minutes) and `__Host-refresh` (opaque, rotated on every refresh).

Project notes for agents and developers live in `.memory/` (start with `.memory/README.md`): ink sync, session and CSRF, Android, workflow, and the roadmap.

The homework connector is already at `.homework/homework_client.py`. Copy `.homework/.env.example` to `.homework/.env`, set the API key, then run `python .homework/homework_client.py docs`. That command prints the live catalog from `GET /api/v1/docs`.
