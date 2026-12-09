#!/usr/bin/env python3
"""Admin connector for finished homework photos.

Reads HOMESCHOOL_BASE_URL and HOMESCHOOL_API_KEY from .homework/.env.
pull saves photos and a review.json under .homework/inbox/ (gitignored).
The agent fills answer, correct, and narration, then push uploads that reading.
The API reprints the sheet: right answers stay written, wrong ones stay blank
with the narration above the line.
"""

from __future__ import annotations

import argparse
import base64
import json
import mimetypes
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

ROOT = Path(__file__).resolve().parent
INBOX = ROOT / "inbox"


def load_env() -> None:
    path = ROOT / ".env"
    if not path.is_file():
        return
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        key, value = key.strip(), value.strip().strip('"').strip("'")
        if key and key not in os.environ:
            os.environ[key] = value


def cfg() -> tuple[str, str]:
    load_env()
    base = os.environ.get("HOMESCHOOL_BASE_URL", "https://homeschoolvzla.com").rstrip("/")
    key = os.environ.get("HOMESCHOOL_API_KEY", "").strip()
    if not key:
        print("Falta HOMESCHOOL_API_KEY en .homework/.env", file=sys.stderr)
        sys.exit(2)
    return base, key


def request(method: str, path: str, body: dict | None = None) -> tuple[bytes, str]:
    base, key = cfg()
    data = None if body is None else json.dumps(body).encode("utf-8")
    req = urllib.request.Request(base + path, data=data, method=method)
    req.add_header("Authorization", f"Bearer {key}")
    req.add_header("Accept", "application/json")
    if body is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=120) as resp:
            content_type = resp.headers.get("Content-Type", "")
            return resp.read(), content_type
    except urllib.error.HTTPError as err:
        detail = err.read().decode("utf-8", errors="replace")
        print(f"HTTP {err.code}: {detail}", file=sys.stderr)
        sys.exit(1)


def cmd_docs(_args: argparse.Namespace) -> None:
    load_env()
    base = os.environ.get("HOMESCHOOL_BASE_URL", "https://homeschoolvzla.com").rstrip("/")
    req = urllib.request.Request(base + "/api/v1/docs", method="GET")
    req.add_header("Accept", "application/json")
    key = os.environ.get("HOMESCHOOL_API_KEY", "").strip()
    if key:
        req.add_header("Authorization", f"Bearer {key}")
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            catalog = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as err:
        print(f"HTTP {err.code}: {err.read().decode('utf-8', errors='replace')}", file=sys.stderr)
        sys.exit(1)
    except urllib.error.URLError as err:
        print(f"No se pudo leer {base}/api/v1/docs ({err.reason})", file=sys.stderr)
        sys.exit(1)
    connector = catalog.get("connector") or {}
    print(f"Cliente: {connector.get('client', '.homework/homework_client.py')}")
    print("Instalar")
    for step in connector.get("install") or []:
        print(f"  {step}")
    print("Comandos")
    for item in connector.get("commands") or []:
        print(f"  {item.get('run', '')}")
        print(f"    {item.get('does', '')}")


def cmd_pull(args: argparse.Namespace) -> None:
    query = {}
    if args.student:
        query["studentKey"] = args.student
    if args.day:
        query["dayId"] = args.day if str(args.day).startswith("d") else f"d{args.day}"
    if args.section:
        query["sectionId"] = args.section
    path = "/api/v1/homework/tasks"
    if query:
        path += "?" + urllib.parse.urlencode(query)
    raw, _ = request("GET", path)
    catalog = json.loads(raw.decode("utf-8"))
    tasks = catalog.get("tasks") or []
    if not tasks:
        print("No hay fotos de tareas para esos filtros.")
        return
    for task in tasks:
        folder = INBOX / task["studentKey"] / task["dayId"] / task["sectionId"]
        folder.mkdir(parents=True, exist_ok=True)
        saved = []
        for photo in task.get("photos") or []:
            blob, _ = request("GET", photo["path"])
            dest = folder / photo["name"]
            dest.write_bytes(blob)
            saved.append(dest.name)
        review_path = folder / "review.json"
        if not review_path.exists():
            review_path.write_text(
                json.dumps(
                    {
                        "studentKey": task["studentKey"],
                        "planDay": task["planDay"],
                        "section": task["sectionId"],
                        "summary": "",
                        "items": [
                            {"prompt": question, "answer": "", "correct": False, "narration": ""}
                            for question in (task.get("questions") or [])
                        ],
                    },
                    indent=2,
                    ensure_ascii=False,
                )
                + "\n",
                encoding="utf-8",
            )
        print(f"{folder}")
        print(f"  fotos: {', '.join(saved)}")
        print(f"  revision: {review_path}")


def compose_sheet(background: str, ink: str) -> str:
    inner = ink
    start = inner.lower().find("<svg")
    if start >= 0:
        end = inner.find(">", start)
        inner = inner[end + 1 :] if end >= 0 else ""
    if inner.lower().rstrip().endswith("</svg>"):
        inner = inner[: inner.lower().rfind("</svg>")]
    composed = background
    close = composed.lower().rfind("</svg>")
    if close >= 0:
        composed = composed[:close] + inner + composed[close:]
    return composed


def sheet_files_ready(folder: Path, count: int) -> bool:
    if count < 1:
        return False
    return all((folder / f"hoja-{index}.svg").is_file() for index in range(1, count + 1))


def attempt_already_local(section_folder: Path, attempt: dict) -> bool:
    number = int(attempt.get("n") or 0)
    count = int(attempt.get("sheets") or 0)
    if number == 1 and sheet_files_ready(section_folder, count):
        return True
    return sheet_files_ready(section_folder / f"intento-{number}", count)


def write_attempt(folder: Path, section: dict) -> int:
    folder.mkdir(parents=True, exist_ok=True)
    written = 0
    for sheet in section.get("sheets") or []:
        index = sheet.get("index")
        background = sheet.get("backgroundSvg") or ""
        ink = sheet.get("svg") or ""
        (folder / f"hoja-{index}-fondo.svg").write_text(background, encoding="utf-8")
        (folder / f"hoja-{index}-tinta.svg").write_text(ink, encoding="utf-8")
        (folder / f"hoja-{index}.svg").write_text(compose_sheet(background, ink), encoding="utf-8")
        if "<path" in ink or "<image" in ink:
            written += 1
    return written


def cmd_sheets(args: argparse.Namespace) -> None:
    day = str(args.day).removeprefix("d")
    query = {"planDay": day, "catalog": "1"}
    if args.student:
        query["studentKey"] = args.student
    if args.section:
        query["section"] = args.section
    raw, _ = request("GET", "/api/v1/homework/sheets?" + urllib.parse.urlencode(query))
    catalog = json.loads(raw.decode("utf-8"))
    student = catalog.get("studentKey") or "alumno"
    plan = catalog.get("planDay") or day
    root = INBOX / "sheets" / student / f"d{plan}"
    for section in catalog.get("sections") or []:
        folder = root / section["id"]
        folder.mkdir(parents=True, exist_ok=True)
        attempts = section.get("attempts") or []
        print(
            f"{folder}  intentos: {section.get('attemptCount', len(attempts))}"
            f"  abierto: {section.get('openAttempt') or 0}"
        )
        for attempt in attempts:
            number = int(attempt.get("n") or 0)
            state = "solo lectura" if attempt.get("readOnly") else "abierto"
            if attempt_already_local(folder, attempt):
                print(f"  intento {number}: ya estaba ({state})")
                continue
            one = dict(query)
            one.pop("catalog", None)
            one["section"] = section["id"]
            one["attempt"] = str(number)
            body, _ = request("GET", "/api/v1/homework/sheets?" + urllib.parse.urlencode(one))
            got = json.loads(body.decode("utf-8"))
            match = next((item for item in got.get("sections") or [] if item.get("id") == section["id"]), None)
            if not match:
                print(f"  intento {number}: no llegó")
                continue
            dest = folder if number == 1 else folder / f"intento-{number}"
            written = write_attempt(dest, match)
            meta = {
                "n": number,
                "kind": attempt.get("kind") or "",
                "graded": bool(attempt.get("graded")),
                "readOnly": bool(attempt.get("readOnly")),
                "score": attempt.get("score") or 0,
            }
            (dest / "attempt.json").write_text(json.dumps(meta, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
            print(f"  intento {number}: bajado ({state})  con letra: {written}")


def post_file(path: str, fields: dict[str, str], filename: str, data: bytes, mime: str) -> bytes:
    base, key = cfg()
    boundary = uuid.uuid4().hex
    chunks: list[bytes] = []
    for name, value in fields.items():
        chunks.append(f"--{boundary}\r\n".encode())
        chunks.append(f'Content-Disposition: form-data; name="{name}"\r\n\r\n'.encode())
        chunks.append(value.encode("utf-8"))
        chunks.append(b"\r\n")
    chunks.append(f"--{boundary}\r\n".encode())
    chunks.append(
        f'Content-Disposition: form-data; name="image"; filename="{filename}"\r\n'.encode()
    )
    chunks.append(f"Content-Type: {mime}\r\n\r\n".encode())
    chunks.append(data)
    chunks.append(f"\r\n--{boundary}--\r\n".encode())
    body = b"".join(chunks)
    req = urllib.request.Request(base + path, data=body, method="POST")
    req.add_header("Authorization", f"Bearer {key}")
    req.add_header("Accept", "application/json")
    req.add_header("Content-Type", f"multipart/form-data; boundary={boundary}")
    try:
        with urllib.request.urlopen(req, timeout=120) as resp:
            return resp.read()
    except urllib.error.HTTPError as err:
        detail = err.read().decode("utf-8", errors="replace")
        print(f"HTTP {err.code}: {detail}", file=sys.stderr)
        sys.exit(1)


SANDBOX = ROOT.parent / "ai_signature" / "todays_homework" / "modelo"
SANDBOX_IMAGES = {".png", ".jpg", ".jpeg", ".webp"}


def cmd_sandbox(args: argparse.Namespace) -> None:
    """Sube las imágenes del sandbox como evidencia. No pone nota."""
    if not SANDBOX.is_dir():
        print(f"No está la carpeta {SANDBOX}", file=sys.stderr)
        sys.exit(2)
    images = sorted(
        path for path in SANDBOX.iterdir() if path.is_file() and path.suffix.lower() in SANDBOX_IMAGES
    )
    if not images:
        print("El sandbox no tiene una imagen para subir.", file=sys.stderr)
        sys.exit(2)
    day = str(args.day).removeprefix("d")
    fields = {"planDay": day, "section": args.section}
    if args.student:
        fields["studentKey"] = args.student
    print("Se sube la evidencia. La nota no sale de este comando.")
    for path in images:
        mime = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
        filename = path.name.replace('"', "").replace("\r", "").replace("\n", "")
        out = json.loads(post_file("/api/v1/homework/evidence", fields, filename, path.read_bytes(), mime))
        print(f"{path.name}  {out.get('name', '')}  {out.get('path', '')}")
    skipped = sorted(
        path.name
        for path in SANDBOX.iterdir()
        if path.is_file() and path.suffix.lower() not in SANDBOX_IMAGES
    )
    if skipped:
        print("Sin subir, no son imagen: " + ", ".join(skipped))


def cmd_evidence(args: argparse.Namespace) -> None:
    day = str(args.day).removeprefix("d")
    fields = {"planDay": day, "section": args.section}
    if args.student:
        fields["studentKey"] = args.student
    for raw in args.file:
        path = Path(raw)
        if not path.is_file():
            print(f"No está el archivo {path}", file=sys.stderr)
            sys.exit(2)
        mime = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
        filename = path.name.replace('"', "").replace("\r", "").replace("\n", "")
        out = json.loads(post_file("/api/v1/homework/evidence", fields, filename, path.read_bytes(), mime))
        print(f"{path.name}  {out.get('name', '')}  {out.get('path', '')}")


def cmd_review_log(args: argparse.Namespace) -> None:
    query = {}
    if args.id:
        query["id"] = args.id
    if args.limit:
        query["limit"] = str(args.limit)
    path = "/api/v1/homework/review-log"
    if query:
        path += "?" + urllib.parse.urlencode(query)
    raw, _ = request("GET", path)
    payload = json.loads(raw.decode("utf-8"))
    logs = payload.get("logs") or []
    if not logs:
        print("No hay revisiones guardadas en el servidor.")
        return
    for item in logs:
        print(item.get("text") or "")
        print()


def cmd_push(args: argparse.Namespace) -> None:
    path = Path(args.file)
    body = json.loads(path.read_text(encoding="utf-8"))
    raw, _ = request("PUT", "/api/v1/homework/review", body)
    out = json.loads(raw.decode("utf-8"))
    folder = path.parent
    transcript = out.get("transcript") or ""
    (folder / "transcript.txt").write_text(transcript + "\n", encoding="utf-8")
    pdf_name = out.get("filename") or "repaso.pdf"
    pdf = base64.b64decode(out.get("pdf_base64") or "")
    (folder / pdf_name).write_bytes(pdf)
    print(transcript)
    print(f"Texto: {folder / 'transcript.txt'}")
    print(f"Hoja: {folder / pdf_name}")


def main() -> None:
    parser = argparse.ArgumentParser(description="Baja fotos de tareas y sube la revisión.")
    sub = parser.add_subparsers(dest="cmd", required=True)
    docs = sub.add_parser("docs", help="Imprime el catálogo vivo de la API")
    docs.set_defaults(func=cmd_docs)
    pull = sub.add_parser("pull", help="Descarga las fotos a .homework/inbox/")
    pull.add_argument("--student", default="")
    pull.add_argument("--day", default="")
    pull.add_argument("--section", default="")
    pull.set_defaults(func=cmd_pull)
    sheets = sub.add_parser("sheets", help="Baja el fondo y la tinta SVG de un día")
    sheets.add_argument("--student", default="")
    sheets.add_argument("--day", required=True)
    sheets.add_argument("--section", default="")
    sheets.set_defaults(func=cmd_sheets)
    push = sub.add_parser("push", help="Sube un review.json y guarda el texto y el PDF")
    push.add_argument("--file", required=True)
    push.set_defaults(func=cmd_push)
    evidence = sub.add_parser("evidence", help="Sube renders como evidencia de una materia")
    evidence.add_argument("--student", default="")
    evidence.add_argument("--day", required=True)
    evidence.add_argument("--section", required=True)
    evidence.add_argument("--file", action="append", required=True)
    evidence.set_defaults(func=cmd_evidence)
    sandbox = sub.add_parser("sandbox", help="Sube las imágenes del sandbox de IA como evidencia, sin nota")
    sandbox.add_argument("--student", default="")
    sandbox.add_argument("--day", required=True)
    sandbox.add_argument("--section", default="ia")
    sandbox.set_defaults(func=cmd_sandbox)
    review_log = sub.add_parser("review-log", help="Imprime el paso a paso de las revisiones guardadas")
    review_log.add_argument("--id", default="")
    review_log.add_argument("--limit", type=int, default=5)
    review_log.set_defaults(func=cmd_review_log)
    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
