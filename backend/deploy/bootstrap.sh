#!/bin/bash
set -euo pipefail
if [ "$(id -u)" -ne 0 ]; then
  echo "Run as root."
  exit 1
fi
install -d -o deploy -g www-data -m 750 /var/www/homeschoolvzla.com
install -d -o deploy -g www-data -m 755 /var/www/homeschoolvzla.com/html
install -d -o deploy -g www-data -m 750 /var/www/homeschoolvzla.com/media
install -d -o deploy -g www-data -m 750 /var/www/homeschoolvzla.com/media/public
install -d -o deploy -g deploy -m 755 /opt/apps/homeschoolvzla/releases
chown deploy:deploy /opt/apps/homeschoolvzla
if [ -d /var/www/eduardoos.com/media/eoschool ]; then
  mkdir -p /var/www/homeschoolvzla.com/media/eoschool
  cp -a /var/www/eduardoos.com/media/eoschool/. /var/www/homeschoolvzla.com/media/eoschool/
  chown -R deploy:www-data /var/www/homeschoolvzla.com/media
fi
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
install -m 644 "$ROOT/backend/deploy/homeschoolvzla.com.conf" /etc/nginx/sites-available/homeschoolvzla.com
ln -sfn /etc/nginx/sites-available/homeschoolvzla.com /etc/nginx/sites-enabled/homeschoolvzla.com
nginx -t
systemctl reload nginx
install -m 644 "$ROOT/backend/systemd/homeschoolvzla-api.service" /etc/systemd/system/homeschoolvzla-api.service
install -m 440 "$ROOT/backend/deploy/sudoers" /etc/sudoers.d/homeschoolvzla-api
if [ ! -f /etc/homeschoolvzla-api.env ]; then
  secret=$(openssl rand -hex 32)
  uri=$(python3 - <<'PY'
import re
text=open("/etc/eduardoos-api.env",encoding="utf-8").read()
m=re.search(r"^MONGODB_URI=(.*)$", text, re.M)
print(m.group(1).strip().strip('"') if m else "")
PY
)
  admin=""
  pass=""
  umask 077
  cat > /etc/homeschoolvzla-api.env <<EOF
PORT=8088
MONGODB_URI=${uri}
MONGODB_DB=homeschoolvzla
JWT_SECRET=${secret}
JWT_ISSUER=https://homeschoolvzla.com
ADMIN_EMAIL=${admin}
ADMIN_PASSWORD=${pass}
MEDIA_ROOT=/var/www/homeschoolvzla.com/media
MUST_LOG=false
EOF
  chmod 600 /etc/homeschoolvzla-api.env
  chown root:root /etc/homeschoolvzla-api.env
fi
systemctl daemon-reload
systemctl enable homeschoolvzla-api.service
python3 - <<'PY'
import os, re, subprocess
text = open("/etc/eduardoos-api.env", encoding="utf-8").read()
def val(name):
    m = re.search(rf"^{name}=(.*)$", text, re.M)
    return m.group(1).strip().strip('"') if m else ""
uri = val("MONGODB_URI")
src = val("MONGODB_DB") or "eduardoos"
names = [
    "eoschool_curriculum_progress",
    "eoschool_curriculum_materials",
    "eoschool_curriculum_tutor_assignments",
    "eoschool_homework_ink",
    "eoschool_homework_lock",
    "homescool_progress",
    "homescool_materials",
    "homescool_links",
    "homescool_tasks",
    "homescool_students",
]
env = os.environ.copy()
env["SRC_URI"] = uri
for name in names:
    dump = subprocess.run(
        ["mongodump", "--uri", uri, "--db", src, "--collection", name, "--archive"],
        capture_output=True,
    )
    if dump.returncode != 0:
        print(f"{name} dump_skip")
        continue
    restore = subprocess.run(
        ["mongorestore", "--uri", uri, "--nsFrom", f"{src}.{name}", "--nsTo", f"homeschoolvzla.{name}", "--archive"],
        input=dump.stdout,
        capture_output=True,
    )
    print(f"{name} restore_exit={restore.returncode} bytes={len(dump.stdout)}")
PY
if [ -d /var/www/homeschoolvzla.com/media/eoschool ]; then
  echo "media_files=$(find /var/www/homeschoolvzla.com/media/eoschool -type f | wc -l)"
fi
echo "bootstrap_ok"
echo "certificate waits for: dig @1.1.1.1 +short homeschoolvzla.com = 69.57.161.77"
echo "then: certbot --nginx -d homeschoolvzla.com"
