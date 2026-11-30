# One-shot local renderer. CI does not run this.
# Source of truth: eduardoos.com (src + a fresh `astro build` in frontend/dist).
import html
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT.parent / "eduardoos.com" / "frontend"
DIST = SRC / "dist" / "homeschoolvzla"
LIB = SRC / "src" / "lib"
PAGES = SRC / "src" / "pages" / "homeschoolvzla"
COMPONENTS = SRC / "src" / "components"
ESBUILD = SRC / "node_modules" / "esbuild" / "bin" / "esbuild"
FE = ROOT / "frontend"
JS_LIB = FE / "js" / "lib"
JS_PAGES = FE / "js" / "pages"

SHIMS = {"api", "auth", "dev-log", "error-modal", "productGate", "homescool-pdf-preview"}

ALLOWED_VARS = {
    "color-bg", "color-surface", "color-text", "color-muted", "color-border", "color-accent", "color-link",
    "color-ok", "color-err", "color-button-bg", "color-button-fg", "font-family", "font-size-xs", "font-size-sm",
    "font-size-md", "font-size-lg", "space-padding", "rail-gap", "main-inline", "border-width", "border-radius",
    "button-size", "icon-size", "control-height", "control-padding-block", "control-padding-inline",
    "textarea-min-height", "mobile-header-height", "content-basis", "modal-width", "z-modal", "activity-thumb",
    "idx-sem", "idx-bib", "idx-ide", "idx-len", "idx-mat", "idx-cie", "idx-grid",
}

CSS_SUBST = [
    ("var(--font-size-2xl)", "calc(var(--font-size-lg) * 1.6)"),
    ("var(--rail-button-size)", "calc(var(--button-size) * 0.7)"),
    ("var(--z-content)", "1"),
    ("var(--header-size)", "var(--mobile-header-height)"),
    ("27.94cm", "66rem"),
    ("21.59cm", "51rem"),
    ("3.125rem", "calc(var(--button-size) * 1.25)"),
    ("#16a34a", "var(--color-ok)"),
]

ROUTE_RENAMES = {
    "carenciasdeprograma": "carenciasdeprogramavzla",
    "criterios": "criteriosdeevaluacion",
    "trabajosemestral1": "trabajosemestral",
    "trabajosemestral2": "trabajosemestral?semestre=2",
}
KEPT_ROUTES = {
    "vistageneral", "programadevzla", "comparaciondeprogramas", "progreso", "portafolio", "salidas",
    "registrarestudiante", "gestionarestudiantes", "gestionartutores", "actividades",
}
REMOVED_LINK = re.compile(
    r'<a\s[^>]*href="(/homeschoolvzla/(?:exposicion|imprimirprograma|revision|materiales?|aprendizaje|espacio|nacional|compromiso|ciclo)[^"]*|/eoschool/requirements/national)"[^>]*>(.*?)</a>',
    re.S,
)

PAGE_PRELUDE = """import { shellReady, firstStudentKey } from "/js/app.js";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
"""

SEMESTER_COPY = """
if (routeSemester() === 2) {
  const swaps = [["Trabajo semestral 1", "Trabajo semestral 2"], ["El primer semestre", "El segundo semestre"], ["1.er semestre", "2.º semestre"]];
  document.title = "Trabajo semestral 2";
  document.querySelector("[data-proyecto-semestral]")?.setAttribute("data-semester", "2");
  const walker = document.createTreeWalker(document.querySelector("main"), NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    for (const [from, to] of swaps) node.nodeValue = node.nodeValue.replace(from, to);
  }
}
"""

warnings: list[str] = []


def esc(value) -> str:
    return html.escape("" if value is None else str(value), quote=True)


def transpile(source: str, name: str) -> str:
    out = subprocess.run(
        ["node", str(ESBUILD), "--loader=ts", "--format=esm", "--target=es2022", f"--sourcefile={name}"],
        input=source.encode("utf-8"),
        capture_output=True,
        check=False,
    )
    if out.returncode != 0:
        sys.exit(f"esbuild failed for {name}:\n{out.stderr.decode('utf-8', 'replace')}")
    return out.stdout.decode("utf-8")


def map_routes(text: str) -> str:
    def repl(match: re.Match) -> str:
        name = match.group(1)
        if name == "app":
            return match.group(0)
        if name in ROUTE_RENAMES:
            return f"/homeschoolvzla/app/{ROUTE_RENAMES[name]}"
        if name in KEPT_ROUTES:
            return f"/homeschoolvzla/app/{name}"
        return match.group(0)

    return re.sub(r"/homeschoolvzla/([a-z0-9]+)", repl, text)


# ---------- libs ----------

emitted: set[str] = set()


def json_module(rel: str) -> str:
    path = (LIB / rel).resolve()
    out_name = path.name + ".js"
    if out_name not in emitted:
        emitted.add(out_name)
        data = json.loads(path.read_text(encoding="utf-8"))
        (JS_LIB / out_name).write_text(
            "export default " + json.dumps(data, ensure_ascii=False, separators=(",", ":")) + ";\n", encoding="utf-8"
        )
    return out_name


def rewrite_imports(code: str, owner: str, base: str) -> str:
    def repl(match: re.Match) -> str:
        quote, spec = match.group(1), match.group(2)
        if spec.startswith("/js/"):
            return match.group(0)
        if spec.endswith(".json"):
            rel = spec if base == "./" else spec.replace("../../lib/", "")
            target = json_module(rel)
        elif spec.endswith(".mjs"):
            target = Path(spec).name
            if target not in emitted:
                emitted.add(target)
                code = (LIB / target).read_text(encoding="utf-8")
                (JS_LIB / target).write_text(rewrite_imports(code, target, "./"), encoding="utf-8")
        else:
            if base == "./":
                if not spec.startswith("./"):
                    sys.exit(f"{owner}: unsupported import {spec}")
                name = spec[2:]
            else:
                if not spec.startswith("../../lib/"):
                    sys.exit(f"{owner}: unsupported import {spec}")
                name = spec[len("../../lib/"):]
            target = name + ".js"
            if name not in SHIMS:
                emit_lib(name)
        prefix = "./" if base == "./" else "/js/lib/"
        return f"{match.group(0)[: match.start(1) - match.start(0)]}{quote}{prefix}{target}{quote}"

    return re.sub(r"""(?:from\s*|import\s*\(?\s*)(["'])([^"']+)\1""", repl, code)


def emit_lib(name: str) -> None:
    if name in emitted:
        return
    emitted.add(name)
    src = LIB / f"{name}.ts"
    if not src.exists():
        sys.exit(f"missing lib {src}")
    code = transpile(src.read_text(encoding="utf-8"), src.name)
    code = rewrite_imports(code, name, "./")
    code = map_routes(code)
    (JS_LIB / f"{name}.js").write_text(code, encoding="utf-8")


# ---------- pages ----------

def astro_script(astro: Path) -> str:
    text = astro.read_text(encoding="utf-8")
    blocks = re.findall(r"<script>(.*?)</script>", text, re.S)
    return "\n".join(blocks)


def astro_styles(path: Path) -> str:
    text = path.read_text(encoding="utf-8")
    return "\n".join(re.findall(r"<style(?: is:global)?>(.*?)</style>", text, re.S))


def apply_edits(source: str, edits, owner: str) -> str:
    for old, new in edits:
        if old not in source:
            sys.exit(f"{owner}: edit anchor not found: {old[:60]!r}")
        source = source.replace(old, new, 1)
    return source


def page_script(name: str, astro: Path, edits=(), tail: str = "") -> str:
    source = apply_edits(astro_script(astro), edits, name)
    code = transpile(source, astro.name)
    code = rewrite_imports(code, name, "../../lib/")
    code = map_routes(code)
    (JS_PAGES / f"{name}.js").write_text(PAGE_PRELUDE + code + tail, encoding="utf-8")
    return f'<script type="module" src="/js/pages/{name}.js"></script>'


def dist_page(rel: str) -> tuple[str, str, str]:
    path = DIST / rel / "index.html" if rel else DIST / "index.html"
    text = path.read_text(encoding="utf-8")
    title = html.unescape(re.search(r"<title>(.*?)</title>", text, re.S).group(1)).split(" | ")[0].strip()
    desc = re.search(r'<meta name="description" content="([^"]*)"', text)
    start = text.index("<main>") + len("<main>")
    main = text[start : text.index("</main>")]
    return title, html.unescape(desc.group(1)) if desc else title, main


def clean_main(main: str) -> str:
    main = re.sub(r"\sdata-astro-cid-[a-z0-9]+", "", main)
    main = re.sub(r'\sdata-route(="true")?', "", main)

    def unlink(match: re.Match) -> str:
        inner = match.group(2).strip()
        if "exposicion" in match.group(1):
            inner = "Día de exposición"
        return f"<span>{inner}</span>"

    main = REMOVED_LINK.sub(unlink, main)
    main = main.replace('href="/homeschoolvzla"', 'href="/homeschoolvzla/app"')
    main = main.replace('href="/session"', 'href="/homeschoolvzla"')
    main = main.replace("Necesitas sesión y suscripción Homescool.", "Necesitas iniciar sesión.")
    main = main.replace(">Sign in</a>", ">Entrar</a>")
    main = map_routes(main)
    left = re.findall(r'href="(/(?!homeschoolvzla/app|homeschoolvzla"|eoschool/classes)[^"]*)"', main)
    for href in sorted(set(left)):
        warnings.append(f"unmapped link {href}")
    return main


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
<div id="error-modal" class="error-modal" hidden>
  <div class="error-modal-dialog" role="dialog" aria-modal="true" aria-labelledby="error-modal-title">
    <header class="error-modal-top">
      <h2 id="error-modal-title">Error</h2>
      <button class="error-modal-close" type="button" data-error-close aria-label="Cerrar">
        <span class="material-symbols-outlined" aria-hidden="true">close</span>
      </button>
    </header>
    <div class="error-modal-body">
      <p class="error-modal-box" data-error-message></p>
      <pre class="error-modal-box" data-error-details hidden></pre>
      <pre class="error-modal-box" data-error-debug hidden></pre>
    </div>
    <footer class="error-modal-actions">
      <button type="button" data-error-copy-message>Copiar mensaje</button>
      <button type="button" data-error-copy-details>Copiar detalles</button>
      <button type="button" data-error-copy-debug hidden>Copiar debug</button>
    </footer>
  </div>
</div>
<script type="module" src="/js/app.js"></script>
{scripts}
</body>
</html>
"""


def write_page(path: str, page_id: str, title: str, description: str, body: str, *, public: bool, scripts: str = "") -> None:
    doc = SHELL_HEAD.format(
        title=esc(title),
        description=esc(description),
        robots="index,follow" if public else "noindex,nofollow",
        path=path if path != "/" else "/homeschoolvzla",
        page=page_id,
        extra="" if public else ' data-require-session="true"',
    ) + body + SHELL_FOOT.format(scripts=scripts)
    dest = FE / "index.html" if path == "/" else FE / path.strip("/") / "index.html"
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(doc, encoding="utf-8")


# ---------- css ----------

def unwrap_global(css: str) -> str:
    out, i, token = [], 0, ":global("
    while True:
        j = css.find(token, i)
        if j < 0:
            out.append(css[i:])
            break
        out.append(css[i:j])
        k, depth = j + len(token), 1
        while k < len(css) and depth:
            depth += {"(": 1, ")": -1}.get(css[k], 0)
            k += 1
        out.append(css[j + len(token) : k - 1])
        i = k
    return "".join(out)


def split_selectors(selector: str) -> list[str]:
    parts, depth, cur = [], 0, ""
    for ch in selector:
        if ch in "([":
            depth += 1
        elif ch in ")]":
            depth -= 1
        if ch == "," and depth == 0:
            parts.append(cur)
            cur = ""
        else:
            cur += ch
    parts.append(cur)
    return [p.strip() for p in parts if p.strip()]


def scope_css(css: str, scope: str) -> str:
    out, i = [], 0
    while i < len(css):
        brace = css.find("{", i)
        if brace < 0:
            out.append(css[i:])
            break
        head = css[i:brace].strip()
        depth, k = 1, brace + 1
        while k < len(css) and depth:
            depth += {"{": 1, "}": -1}.get(css[k], 0)
            k += 1
        body = css[brace + 1 : k - 1]
        if head.startswith("@media") or head.startswith("@supports") or head.startswith("@container"):
            out.append(f"{head} {{\n{scope_css(body, scope)}\n}}\n")
        elif head.startswith("@"):
            out.append(f"{head} {{{body}}}\n")
        else:
            sels = []
            for sel in split_selectors(head):
                if sel.startswith(("html", "body", ":root")):
                    sels.append(sel)
                else:
                    sels.append(f"{scope} {sel}")
            out.append(f"{', '.join(sels)} {{{body}}}\n")
        i = k
    return "".join(out)


def build_css(page_styles: list[tuple[str, str]]) -> str:
    base = (ROOT / "scripts" / "site-base.css").read_text(encoding="utf-8")
    parts = [base, "/* Vista general (curriculum) */\n" + unwrap_global(astro_styles(PAGES / "_curriculum.astro"))]
    for comp in ("Grade3StandardsCompare.astro", "Grade3EvalCriteria.astro"):
        parts.append(f"/* {comp} */\n" + unwrap_global(astro_styles(COMPONENTS / comp)))
    for page_id, css in page_styles:
        if css.strip():
            parts.append(f"/* page {page_id} */\n" + scope_css(unwrap_global(css), f'body[data-page="{page_id}"]'))
    homework = (SRC / "src" / "styles" / "homework-task.css").read_text(encoding="utf-8")
    homework = homework.replace('html[data-page="homeschoolvzla-task"]', 'body[data-page="actividades-editor"]')
    parts.append("/* homework task */\n" + homework)
    css = "\n".join(parts)
    for old, new in CSS_SUBST:
        css = css.replace(old, new)
    for var in sorted(set(re.findall(r"var\(--([\w-]+)", css)) - ALLOWED_VARS):
        warnings.append(f"css var not allowed: --{var}")
    declared = re.findall(r"(?<![\w-])--([\w-]+)\s*:", css)
    for var in sorted(set(declared) - ALLOWED_VARS):
        warnings.append(f"css custom property declared: --{var}")
    for unit in sorted(set(re.findall(r"\d(px|em|vw|vh|vmin|vmax|ch|ex|pt|cm|mm|dvh|svh)\b", css))):
        warnings.append(f"css unit not allowed: {unit}")
    return css


def report_missing_classes(mains: list[str], css: str, js: str) -> None:
    used = set()
    for main in mains:
        for attr in re.findall(r'class="([^"]+)"', main):
            used.update(attr.split())
    defined = set(re.findall(r"\.([A-Za-z_][\w-]*)", css))
    missing = sorted(c for c in used if c not in defined and c != "material-symbols-outlined")
    if missing:
        warnings.append("classes without css: " + " ".join(missing))


# ---------- main ----------

def main() -> None:
    JS_LIB.mkdir(parents=True, exist_ok=True)
    JS_PAGES.mkdir(parents=True, exist_ok=True)
    page_styles: list[tuple[str, str]] = []
    mains: list[str] = []

    def app_page(route: str, page_id: str, dist_rel: str, astro: Path | None, *, edits=(), tail="", body_edit=None, pre_edit=None, extra_scripts=""):
        title, desc, main = dist_page(dist_rel)
        if pre_edit:
            main = pre_edit(main)
        main = clean_main(main)
        if body_edit:
            main = body_edit(main)
        mains.append(main)
        scripts = page_script(page_id, astro, edits, tail) if astro else ""
        write_page(route, page_id, title, desc, main, public=False, scripts=scripts + extra_scripts)
        if astro:
            page_styles.append((page_id, astro_styles(astro)))

    def hub_drop_print(main: str) -> str:
        main, n = re.subn(r'<a class="product-dash__card"[^>]*href="/homeschoolvzla/imprimirprograma"[^>]*>.*?</a>', "", main, flags=re.S)
        if n != 1:
            sys.exit("hub: Imprimir programa card not found")
        return main

    def hub_body(main: str) -> str:
        anchor = '<a class="product-dash__card" href="/homeschoolvzla/app/actividades/editor"'
        if anchor not in main:
            sys.exit("hub: task card anchor not found")
        card = (
            '<a class="product-dash__card" href="/homeschoolvzla/app/actividades">'
            ' <span class="material-symbols-outlined" aria-hidden="true">calculate</span>'
            ' <span class="product-dash__card-title">Actividades</span>'
            ' <span class="product-dash__card-desc">Tablas y figuras de cada día, con fotos y calificación.</span> </a>'
        )
        return main.replace(anchor, card + " " + anchor, 1)

    app_page(
        "/homeschoolvzla/app", "hub", "", PAGES / "index.astro",
        edits=[("const email = getAuthEmailFromToken();", "const email = await firstStudentKey();")],
        pre_edit=hub_drop_print,
        body_edit=hub_body,
    )
    curriculum = PAGES / "_curriculum.astro"
    for route, dist_rel in (
        ("vistageneral", "vistageneral"),
        ("programadevzla", "programadevzla"),
        ("comparaciondeprogramas", "comparaciondeprogramas"),
        ("carenciasdeprogramavzla", "carenciasdeprograma"),
    ):
        title, desc, main = dist_page(dist_rel)
        main = clean_main(main)
        mains.append(main)
        write_page(f"/homeschoolvzla/app/{route}", route, title, desc, main, public=False,
                   scripts='<script type="module" src="/js/pages/curriculum.js"></script>')
    page_script("curriculum", curriculum)

    app_page("/homeschoolvzla/app/criteriosdeevaluacion", "criteriosdeevaluacion", "criterios", PAGES / "criterios.astro")
    student_q = ('new URLSearchParams(location.search).get("studentKey") || ""', "routeStudentKey()")
    app_page("/homeschoolvzla/app/progreso", "progreso", "progreso", PAGES / "progreso.astro", edits=[student_q])
    app_page("/homeschoolvzla/app/portafolio", "portafolio", "portafolio", PAGES / "portafolio.astro", edits=[student_q])
    preselect = ("      select.append(option);\n    }\n", "      select.append(option);\n    }\n    syncStudentSelect(select);\n")
    app_page(
        "/homeschoolvzla/app/trabajosemestral", "trabajosemestral", "trabajosemestral1", PAGES / "trabajosemestral1.astro",
        edits=[preselect, ('Number(root.dataset.semester || "1")', "routeSemester()")],
        tail=SEMESTER_COPY,
    )
    app_page("/homeschoolvzla/app/salidas", "salidas", "salidas", PAGES / "salidas.astro", edits=[preselect])
    app_page("/homeschoolvzla/app/registrarestudiante", "registrarestudiante", "registrarestudiante", PAGES / "registrarestudiante.astro")
    app_page("/homeschoolvzla/app/gestionarestudiantes", "gestionarestudiantes", "gestionarestudiantes", PAGES / "gestionarestudiantes.astro")

    register_form = """<form class="product-dash__card eoschool-tutors__register" data-register hidden>
      <h2 class="product-dash__card-title">Crear cuenta de acceso</h2>
      <p class="product-dash__card-desc">Solo el administrador crea cuentas. Después asigna los estudiantes en la tarjeta del tutor.</p>
      <label>Correo <input name="email" type="email" required autocomplete="off"></label>
      <label>Contraseña <input name="password" type="password" minlength="8" maxlength="128" required autocomplete="new-password"></label>
      <button class="button" type="submit">Crear cuenta</button>
    </form>"""
    app_page(
        "/homeschoolvzla/app/gestionartutores", "gestionartutores", "gestionartutores", PAGES / "gestionartutores.astro",
        body_edit=lambda main: main.replace('<div class="product-dash__grid" data-list hidden>', register_form + ' <div class="product-dash__grid" data-list hidden>', 1),
        extra_scripts='\n<script type="module" src="/js/pages/gestionartutores-register.js"></script>',
    )
    app_page("/homeschoolvzla/app/actividades", "actividades", "actividades", PAGES / "actividades.astro")
    write_page(
        "/homeschoolvzla/app/actividades/editor", "actividades-editor", "Tarea", "Hoja de tarea apaisada del día.",
        '<h1 class="page-title-sr">Tarea</h1>\n<section class="homework-task" data-homework-task><p class="homework-task__status">Cargando…</p></section>',
        public=False, scripts='<script type="module" src="/js/pages/actividades-editor.js"></script>',
    )
    emit_lib("eoschool-homework-sheet")

    write_page("/", "landing", "Homeschool Venezuela", "Homeschool Venezuela", '<p><a href="/homeschoolvzla">Continuar</a></p>', public=True)
    write_page(
        "/homeschoolvzla", "landing", "Homeschool Venezuela",
        "Homeschool Venezuela: currículo MPPE de 40 semanas, progreso por niño, portafolio y trabajos semestrales.",
        """<h1>Homeschool Venezuela</h1>
<p class="lede">El currículo y el seguimiento de los niños viven en la app. Las cuentas las crea el administrador.</p>
<form class="form-stack" data-login>
  <input name="email" type="email" autocomplete="username" required aria-label="Correo" placeholder="Correo">
  <input name="password" type="password" autocomplete="current-password" required aria-label="Contraseña" placeholder="Contraseña">
  <button type="submit">Entrar</button>
</form>""",
        public=True,
    )

    css = build_css(page_styles)
    (FE / "css" / "site.css").write_text(css, encoding="utf-8")
    js_all = "\n".join(p.read_text(encoding="utf-8") for p in (FE / "js").rglob("*.js") if not p.name.endswith(".json.js"))
    report_missing_classes(mains, css, js_all)
    (FE / "robots.txt").write_text("User-agent: *\nAllow: /homeschoolvzla\nDisallow: /homeschoolvzla/app\n", encoding="utf-8")
    print("libs:", len(emitted), "pages written")
    for w in warnings:
        print("WARN", w)


if __name__ == "__main__":
    main()
