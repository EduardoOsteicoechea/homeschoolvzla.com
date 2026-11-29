# One-shot local renderer. CI does not run this.
import html
import json
import re
import shutil
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SRC = Path(r"c:\Users\eduar\Documents\work\int\eduardoos_services\eduardoos.com")
ASTRO = SRC / "frontend/src/pages/homeschoolvzla/_curriculum.astro"
CURR = SRC / "frontend/src/lib/eoschool-mppe-40week-curriculum.json"
CROSS = SRC / "frontend/src/lib/eoschool-grade3-standards-crosswalk.json"
FE = ROOT / "frontend"
DATA = FE / "data"
CURRENT_WEEK = 8
AREAS = [
    ("bib", "Biblia", "menu_book"),
    ("ide", "Identidad", "public"),
    ("len", "Lenguaje", "article"),
    ("mat", "Matemáticas", "calculate"),
    ("cie", "Ciencias Naturales", "science"),
    ("eng", "Inglés", "translate"),
    ("ia", "Inteligencia Artificial", "psychology"),
]
AREA = {k: (label, icon) for k, label, icon in AREAS}


def esc(value) -> str:
    return html.escape("" if value is None else str(value), quote=True)


def unwrap_global(css: str) -> str:
    out = []
    i = 0
    token = ":global("
    while True:
        j = css.find(token, i)
        if j < 0:
            out.append(css[i:])
            break
        out.append(css[i:j])
        k = j + len(token)
        depth = 1
        while k < len(css) and depth:
            if css[k] == "(":
                depth += 1
            elif css[k] == ")":
                depth -= 1
            k += 1
        out.append(css[j + len(token) : k - 1])
        i = k
    return "".join(out)


def extract_css() -> str:
    text = ASTRO.read_text(encoding="utf-8")
    blocks = re.findall(r"<style(?: is:global)?>\n?(.*?)</style>", text, re.S)
    body = unwrap_global("\n".join(blocks))
    body = body.replace("#16a34a", "var(--color-ok)")
    body = re.sub(r"(?m)^  ", "", body)
    root = """:root {
  --color-bg: #0b0b0c;
  --color-surface: #141416;
  --color-text: #f4f4f5;
  --color-muted: #a1a1aa;
  --color-border: #2a2a2e;
  --color-accent: #ffffff;
  --color-link: #f4f4f5;
  --color-ok: #16a34a;
  --color-err: #f87171;
  --color-button-bg: #f4f4f5;
  --color-button-fg: #0b0b0c;
  --font-family: "Raleway", ui-sans-serif, system-ui, sans-serif;
  --font-size-xs: 0.75rem;
  --font-size-sm: 0.875rem;
  --font-size-md: 1rem;
  --font-size-lg: 1.25rem;
  --space-padding: 1rem;
  --rail-gap: 0.5rem;
  --main-inline: 1rem;
  --border-width: 0.0625rem;
  --border-radius: 0.25rem;
  --button-size: 2.5rem;
  --icon-size: 1.5rem;
  --control-height: 2.5rem;
  --control-padding-block: 0.5rem;
  --control-padding-inline: 0.75rem;
  --textarea-min-height: 5rem;
  --mobile-header-height: 3.5rem;
  --content-basis: 64rem;
  --modal-width: calc(var(--content-basis) * 8 / 24);
  --z-modal: 40;
  --activity-thumb: calc(var(--button-size) * 2);
  --idx-sem: 2.5rem;
  --idx-bib: 1fr;
  --idx-ide: 1fr;
  --idx-len: 1fr;
  --idx-mat: 1fr;
  --idx-cie: 1fr;
}

*, *::before, *::after { box-sizing: border-box; }

html, body { height: 100%; margin: 0; }

body {
  font-family: var(--font-family);
  font-size: var(--font-size-md);
  color: var(--color-text);
  background: var(--color-bg);
}

a { color: var(--color-link); }

button, input, select, textarea {
  font-family: inherit;
  color: inherit;
}

.site-header {
  display: flex;
  align-items: center;
  gap: var(--rail-gap);
  padding: var(--rail-gap) var(--main-inline);
  min-height: var(--mobile-header-height);
}

.site-header a { text-decoration: none; font-size: var(--font-size-sm); }

main { padding: var(--space-padding) var(--main-inline) var(--space-padding); }

.product-dash {
  display: flex;
  flex-direction: column;
  gap: var(--space-padding);
  min-width: 0;
}

.product-dash__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(calc(var(--control-height) * 4), 1fr));
  gap: var(--space-padding);
  margin: 0;
  padding: 0;
}

.product-dash__card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--rail-gap);
  min-width: 0;
  min-height: calc(var(--control-height) * 3);
  padding: var(--space-padding);
  color: var(--color-text);
  text-align: left;
  text-decoration: none;
  background: var(--color-surface);
  border: var(--border-width) solid var(--color-border);
  border-radius: var(--border-radius);
}

.product-dash__card-title { margin: 0; font-size: var(--font-size-sm); font-weight: 650; }
.product-dash__card-desc, .hint, .status, .lede { margin: 0; font-size: var(--font-size-sm); color: var(--color-muted); }

.page-title-sr {
  position: absolute;
  width: 0.0625rem;
  height: 0.0625rem;
  padding: 0;
  margin: -0.0625rem;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.form-stack, .item-list { display: flex; flex-direction: column; gap: var(--rail-gap); }
.form-stack input, .form-stack select, .form-stack textarea, .form-stack button, .item-row {
  min-height: var(--control-height);
  padding: var(--control-padding-block) var(--control-padding-inline);
  font-size: var(--font-size-md);
  border: var(--border-width) solid var(--color-border);
  border-radius: var(--border-radius);
  background: var(--color-surface);
}
.form-stack button, .icon-btn {
  background: var(--color-button-bg);
  color: var(--color-button-fg);
  cursor: pointer;
}
.item-row { display: flex; align-items: center; gap: var(--rail-gap); }
.item-title { font-size: var(--font-size-sm); }
.item-meta { font-size: var(--font-size-xs); color: var(--color-muted); }
.error-modal[hidden] { display: none; }
.error-modal { position: fixed; inset: 0; z-index: var(--z-modal); display: flex; align-items: center; justify-content: center; background: color-mix(in srgb, var(--color-bg) 35%, transparent); }
.error-modal-dialog { width: var(--modal-width); max-height: calc(100% - 2rem); display: flex; flex-direction: column; gap: var(--rail-gap); padding: var(--space-padding); background: var(--color-surface); border: var(--border-width) solid var(--color-border); border-radius: var(--border-radius); }
.grade3-criteria { display: flex; flex-direction: column; gap: var(--space-padding); }
.grade3-criteria__list { display: flex; flex-direction: column; gap: var(--rail-gap); margin: 0; padding-left: var(--space-padding); }
.grade3-criteria__source { color: var(--color-muted); font-size: var(--font-size-xs); }

"""
    return root + body


def bible_lines(day) -> list[str]:
    lines = []
    for track in ("genEster", "jobMal", "nt"):
        for ch in day.get(track) or []:
            lines.append(f"{ch.get('book', '')} {ch.get('chapter', '')}".strip())
    return lines


def learning_lines(refs) -> list[str]:
    return [ref.get("text") or "" for ref in refs or [] if ref.get("text")]


def scheduled(block, week: int) -> list[str]:
    out = list(block.get("scheduledSections") or ["bib"])
    if not block.get("scheduledSections"):
        if block.get("identity"):
            out.append("ide")
        if block.get("len"):
            out.append("len")
        if block.get("mat"):
            out.append("mat")
        if block.get("cie"):
            out.append("cie")
    kind = block.get("dayKind") or "teach"
    if week >= 8 and kind != "holiday" and "eng" not in out:
        out.append("eng")
    plan_day = ((block.get("bible") or {}).get("days") or [{}])[0].get("dayInPlan") or 0
    if plan_day >= 38 and kind != "holiday" and "ia" not in out:
        out.append("ia")
    return out


def subject_lines(block, section: str, day) -> list[str]:
    if section == "bib":
        return bible_lines(day)
    if section == "ide":
        ident = block.get("identity") or {}
        lines = []
        if ident.get("title"):
            lines.append(ident["title"])
        lines.extend(ident.get("contenidos") or [])
        return lines
    if section == "len":
        return learning_lines(block.get("len"))
    if section == "mat":
        return learning_lines(block.get("mat"))
    if section == "cie":
        return learning_lines(block.get("cie"))
    if section == "eng":
        return ["Inglés del día."]
    if section == "ia":
        return ["Inteligencia artificial del día."]
    return []


def fmt_date(iso: str) -> str:
    parts = (iso or "").split("-")
    if len(parts) != 3:
        return ""
    y, m, d = parts
    return f"{d}/{m}/{y}"


def render_curriculum(doc: dict, mode: str) -> str:
    weeks_html = []
    for week in doc["weeks"]:
        n = week["week"]
        days = []
        for block in week.get("blocks") or []:
            for day in (block.get("bible") or {}).get("days") or []:
                days.append((block, day))
        days.sort(key=lambda pair: pair[1].get("dayInPlan") or 0)
        plan_days = ",".join(str(day.get("dayInPlan")) for _, day in days)
        start = ""
        if week.get("blocks"):
            start = fmt_date(week["blocks"][0].get("calendarDate") or "")
        collapsed = n != CURRENT_WEEK
        week_cls = "product-dash__card eoschool-curriculum__week"
        if collapsed:
            week_cls += " eoschool-curriculum__week--collapsed"
        current = "" if collapsed else ' aria-current="true"'
        hidden = " hidden" if collapsed else ""
        day_html = []
        for slot, (block, day) in enumerate(days):
            day_n = day.get("dayInPlan")
            day_id = f"d{day_n}"
            kind = block.get("dayKind") or "teach"
            sections = scheduled(block, n)
            cls = "product-dash__card eoschool-curriculum__day-card"
            if slot == 4:
                cls += " eoschool-curriculum__day-card--slot5"
            if kind == "exposition":
                cls += " eoschool-curriculum__day-card--expo"
            if kind == "holiday":
                cls += " eoschool-curriculum__day-card--holiday"
            open_subjects = " eoschool-curriculum__subject--open" if not collapsed else ""
            body_hidden = "" if not collapsed else " hidden"
            subjects = []
            for section in sections:
                label, icon = AREA[section]
                if kind == "holiday":
                    label = f"{label} · Feriado"
                lines = subject_lines(block, section, day)
                if lines:
                    items = "".join(f"<li>{esc(line)}</li>" for line in lines)
                    body = f'<ul class="eoschool-curriculum__learnings eoschool-curriculum__learnings--card">{items}</ul>'
                else:
                    body = '<p class="eoschool-curriculum__empty">—</p>'
                if kind == "holiday" and section == "bib":
                    body = f'<p class="eoschool-curriculum__expo-hint">Feriado: solo lectura bíblica · {esc(block.get("calendarDate") or "")}</p>' + body
                subjects.append(
                    f'<div class="eoschool-curriculum__subject{open_subjects}" data-curriculum-section="{section}">'
                    f'<div class="eoschool-curriculum__subject-progress" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0" data-curriculum-subject-progress>'
                    f'<span class="eoschool-curriculum__subject-progress__fill"></span></div>'
                    f'<div class="eoschool-curriculum__subject-main"><div class="eoschool-curriculum__subject-head">'
                    f'<button class="eoschool-curriculum__subject-icon" type="button" data-curriculum-section-toggle title="{esc(label)}" aria-label="Marcar {esc(label)}">'
                    f'<span class="material-symbols-outlined" aria-hidden="true">{icon}</span></button>'
                    f'<div class="eoschool-curriculum__subject-photos" data-curriculum-subject-photos></div>'
                    f'<h4 class="eoschool-curriculum__subject-title"><span class="page-title-sr">{esc(label)}</span>'
                    f'<span class="eoschool-curriculum__subject-score" data-curriculum-subject-score></span></h4></div>'
                    f'<div class="eoschool-curriculum__subject-copy"><div class="eoschool-curriculum__subject-body eoschool-curriculum__subject-body--card" data-curriculum-subject-body{body_hidden}>{body}</div></div></div></div>'
                )
            day_html.append(
                f'<article class="{cls}" data-curriculum-day="{day_id}" data-plan-day="{day_n}" data-curriculum-day-slot="{slot + 1}" '
                f'data-curriculum-scheduled="{esc(",".join(sections))}" data-curriculum-week="{n}" data-curriculum-day-kind="{esc(kind)}">'
                f'<div class="eoschool-curriculum__day-tools"><div class="eoschool-curriculum__day-tools-progress" data-curriculum-day-progress role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0">'
                f'<span class="eoschool-curriculum__day-tools-progress__fill" data-curriculum-day-progress-fill></span></div>'
                f'<button class="eoschool-curriculum__day-bubble" type="button" data-curriculum-day-bubble aria-label="Día {day_n}"><span class="eoschool-curriculum__day-bubble__num">{day_n}</span></button>'
                f'<button class="eoschool-curriculum__day-collapse" type="button" data-curriculum-day-collapse aria-expanded="{"false" if collapsed else "true"}" aria-label="Colapsar día {day_n}">'
                f'<span class="material-symbols-outlined" aria-hidden="true">expand_less</span></button></div>'
                f'<div class="eoschool-curriculum__day-body" id="curriculum-day-body-{day_id}">{"".join(subjects)}</div></article>'
            )
        weeks_html.append(
            f'<section class="{week_cls}" id="week-{n}" data-curriculum-week="w{n}" data-week="{n}" data-week-plan-days="{plan_days}"{current}>'
            f'<div class="eoschool-curriculum__week-progress" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0" data-curriculum-week-progress>'
            f'<span class="eoschool-curriculum__week-progress__fill" data-curriculum-week-progress-fill></span></div>'
            f'<div class="eoschool-curriculum__week-layout"><div class="eoschool-curriculum__week-rail">'
            f'<label class="eoschool-curriculum__week-current" title="Semana {n} actual"><input class="eoschool-curriculum__week-radio" type="radio" name="curriculum-current-week" value="{n}"{" checked" if not collapsed else ""}></label>'
            f'<button class="icon-btn eoschool-curriculum__week-print" type="button" data-curriculum-week-print title="Imprimir semana" aria-label="Imprimir semana {n}">'
            f'<span class="material-symbols-outlined" aria-hidden="true">print</span></button>'
            f'<h3 class="eoschool-curriculum__week-title" id="week-title-{n}"><span class="eoschool-curriculum__week-name">{n}</span>'
            f'{f"<span class=\"eoschool-curriculum__week-date\">{esc(start)}</span>" if start else ""}</h3></div>'
            f'<div class="eoschool-curriculum__week-days" id="week-days-{n}"{hidden}>{"".join(day_html)}</div></div></section>'
        )
    return (
        f'<h1 class="page-title-sr">Currículo MPPE 40 semanas</h1>'
        f'<section class="product-dash eoschool-curriculum page-span-all" data-curriculum-progress data-curriculum-mode="{mode}" data-curriculum-view="plan">'
        f'<div class="eoschool-curriculum__plan"><div class="eoschool-curriculum__weeks">{"".join(weeks_html)}</div></div></section>'
    )


SHELL_HEAD = """<!DOCTYPE html>
<html lang="es">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{title}</title>
  <meta name="description" content="{description}">
  <meta name="robots" content="{robots}">
  <link rel="canonical" href="https://homeschoolvzla.com{path}">
  <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Raleway:wght@400;650&amp;family=Material+Symbols+Outlined:opsz,wght,FILL,GRAD@24,400,0,0">
  <link rel="stylesheet" href="/css/site.css">
</head>
<body data-page="{page}"{extra}>
<header class="site-header">
  <a href="/homeschoolvzla">Homeschool</a>
  <a href="/homeschoolvzla/app" data-app-link hidden>App</a>
  <button type="button" data-logout hidden>Salir</button>
</header>
<main>
"""

SHELL_FOOT = """
</main>
<div class="error-modal" data-error-modal hidden>
  <div class="error-modal-dialog" role="dialog" aria-modal="true" aria-labelledby="error-title">
    <h2 id="error-title">Error</h2>
    <p data-error-message></p>
    <button type="button" data-error-close>Cerrar</button>
  </div>
</div>
<script src="/js/app.js"></script>
{scripts}
</body>
</html>
"""


def page(path: str, title: str, description: str, body: str, *, public: bool, scripts: str = "") -> None:
    robots = "index,follow" if public else "noindex,nofollow"
    extra = "" if public else ' data-require-session="true"'
    html_doc = SHELL_HEAD.format(
        title=esc(title),
        description=esc(description),
        robots=robots,
        path=path if path != "/" else "/homeschoolvzla",
        page="landing" if public else "app",
        extra=extra,
    ) + body + SHELL_FOOT.format(scripts=scripts)
    dest = FE / "index.html" if path == "/" else FE / path.strip("/") / "index.html"
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(html_doc, encoding="utf-8")


def main() -> None:
    FE.mkdir(parents=True, exist_ok=True)
    (FE / "css").mkdir(exist_ok=True)
    (FE / "css/site.css").write_text(extract_css(), encoding="utf-8")
    DATA.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(CURR, DATA / "curriculum.json")
    shutil.copyfile(CURR, ROOT / "backend" / "data" / "curriculum.json") if False else None
    (ROOT / "backend" / "data").mkdir(parents=True, exist_ok=True)
    shutil.copyfile(CURR, ROOT / "backend" / "data" / "curriculum.json")
    shutil.copyfile(CROSS, DATA / "standards.json")
    doc = json.loads(CURR.read_text(encoding="utf-8"))
    curriculum = render_curriculum(doc, "study")
    browse = render_curriculum(doc, "browse")
    page("/", "Homeschool Venezuela", "Homeschool Venezuela", '<p><a href="/homeschoolvzla">Continuar</a></p>', public=True)
    page(
        "/homeschoolvzla",
        "Homeschool Venezuela",
        "Landing de Homeschool Venezuela.",
        """<h1 class="product-dash__card-title">Homeschool Venezuela</h1>
<p class="lede">El currículo y el seguimiento de los niños viven en la app.</p>
<form class="form-stack" data-login>
  <input name="email" type="email" autocomplete="username" required aria-label="Correo">
  <input name="password" type="password" autocomplete="current-password" required aria-label="Contraseña">
  <button type="submit">Entrar</button>
</form>
<p class="status" data-login-status></p>""",
        public=True,
    )
    cards = [
        ("/homeschoolvzla/app/vistageneral", "Clases", "Programa con checks por niño."),
        ("/homeschoolvzla/app/progreso", "Progreso", "Materias completadas."),
        ("/homeschoolvzla/app/portafolio", "Portafolio", "Vista del trabajo del niño."),
        ("/homeschoolvzla/app/trabajosemestral", "Trabajo semestral", "Semestre 1 y 2."),
        ("/homeschoolvzla/app/salidas", "Salidas", "Planilla de salidas."),
        ("/homeschoolvzla/app/comparaciondeprogramas", "Comparación de programas", "Venezuela, Estados Unidos e Inglaterra."),
        ("/homeschoolvzla/app/programadevzla", "Programa de Venezuela", "Las 40 semanas MPPE."),
        ("/homeschoolvzla/app/carenciasdeprogramavzla", "Carencias de programa", "Lo que el programa de Venezuela no pide."),
        ("/homeschoolvzla/app/criteriosdeevaluacion", "Criterios de evaluación", "La barra de tercer grado."),
        ("/homeschoolvzla/app/registrarestudiante", "Registrar estudiante", "Nombre, apellido, edad y grado."),
        ("/homeschoolvzla/app/gestionarestudiantes", "Gestionar estudiantes", "Lista de niños."),
        ("/homeschoolvzla/app/gestionartutores", "Gestionar tutores", "El admin crea cuentas."),
        ("/homeschoolvzla/app/actividades", "Actividades", "Registro del día."),
    ]
    card_html = "".join(
        f'<a class="product-dash__card" href="{href}"><span class="product-dash__card-title">{esc(title)}</span><span class="product-dash__card-desc">{esc(desc)}</span></a>'
        for href, title, desc in cards
    )
    page("/homeschoolvzla/app", "App", "Hub de Homeschool.", f'<div class="product-dash__grid" data-student-links>{card_html}</div>', public=False)
    page("/homeschoolvzla/app/vistageneral", "Vista general", "Clases del currículo.", curriculum, public=False, scripts='<script src="/js/curriculum.js"></script>')
    page("/homeschoolvzla/app/programadevzla", "Programa de Venezuela", "Consulta de las 40 semanas.", browse, public=False, scripts='<script src="/js/curriculum.js"></script>')
    page("/homeschoolvzla/app/comparaciondeprogramas", "Comparación de programas", "Comparación tema por tema.", '<div data-standards="compare"></div>', public=False, scripts='<script src="/js/standards.js"></script>')
    page("/homeschoolvzla/app/carenciasdeprogramavzla", "Carencias de programa", "Carencias frente a otros programas.", '<div data-standards="gaps"></div>', public=False, scripts='<script src="/js/standards.js"></script>')
    page("/homeschoolvzla/app/criteriosdeevaluacion", "Criterios de evaluación", "Criterios de tercer grado.", '<div data-criteria></div>', public=False, scripts='<script src="/js/criteria.js"></script>')
    page("/homeschoolvzla/app/progreso", "Progreso", "Progreso del estudiante.", '<div data-progress></div>', public=False, scripts='<script src="/js/records.js"></script>')
    page("/homeschoolvzla/app/portafolio", "Portafolio", "Portafolio del estudiante.", '<div data-portfolio></div>', public=False, scripts='<script src="/js/records.js"></script>')
    page("/homeschoolvzla/app/trabajosemestral", "Trabajo semestral", "Enlace del semestre.", '<form class="form-stack" data-semester><input name="driveUrl" type="url" required aria-label="Enlace"><button type="submit">Guardar</button></form>', public=False, scripts='<script src="/js/records.js"></script>')
    page("/homeschoolvzla/app/salidas", "Salidas", "Planilla de salidas.", '<form class="form-stack" data-outing><input name="date" type="date" required aria-label="Fecha"><input name="place" required aria-label="Lugar"><input name="objective" required aria-label="Objetivo"><button type="submit">Agregar</button></form><div class="item-list" data-outing-list></div>', public=False, scripts='<script src="/js/records.js"></script>')
    page("/homeschoolvzla/app/registrarestudiante", "Registrar estudiante", "Alta de un niño.", '<form class="form-stack" data-student-create><input name="firstName" required aria-label="Nombre"><input name="lastName" required aria-label="Apellido"><input name="age" type="number" min="1" required aria-label="Edad"><input name="grade" required aria-label="Grado"><input name="photo" type="file" accept="image/jpeg,image/png" aria-label="Foto"><button type="submit">Registrar</button></form>', public=False, scripts='<script src="/js/people.js"></script>')
    page("/homeschoolvzla/app/gestionarestudiantes", "Gestionar estudiantes", "Lista de estudiantes.", '<div class="item-list" data-student-list></div>', public=False, scripts='<script src="/js/people.js"></script>')
    page("/homeschoolvzla/app/gestionartutores", "Gestionar tutores", "Cuentas y asignación.", '<form class="form-stack" data-register-user><input name="email" type="email" required aria-label="Correo"><input name="password" type="password" required minlength="8" aria-label="Contraseña"><button type="submit">Crear cuenta</button></form><div class="item-list" data-user-list></div>', public=False, scripts='<script src="/js/people.js"></script>')
    page("/homeschoolvzla/app/actividades", "Actividades", "Actividades del estudiante.", '<p class="lede">Elige el día en Vista general. El editor guarda la foto y la nota de una materia.</p><p><a href="/homeschoolvzla/app/actividades/editor">Abrir editor</a></p>', public=False)
    page("/homeschoolvzla/app/actividades/editor", "Editor de actividad", "Foto y nota de una materia.", '<form class="form-stack" data-activity><input name="dayId" required aria-label="Día, por ejemplo d1"><input name="sectionId" required aria-label="Materia: bib, len, mat, cie, eng, ia, ide"><input name="note" aria-label="Nota"><input name="photo" type="file" accept="image/jpeg,image/png" aria-label="Foto"><button type="submit">Guardar</button></form>', public=False, scripts='<script src="/js/records.js"></script>')
    (FE / "robots.txt").write_text("User-agent: *\nAllow: /homeschoolvzla\nDisallow: /homeschoolvzla/app\n", encoding="utf-8")
    print("rendered", FE)


if __name__ == "__main__":
    main()
