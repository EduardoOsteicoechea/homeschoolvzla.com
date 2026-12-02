import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { studentPath, routeSemester, routeStudentKey } from "/js/lib/routes.js";
import {
  fetchCurriculumPortfolioPreview,
  fetchCurriculumStudents,
  fetchPortfolioSheets,
  portfolioSheetImageURL
} from "/js/lib/eoschool-curriculum-api.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";

let pickHost = null;
let pickButton = null;

function el(tag, attrs, text) {
  const node = document.createElement(tag);
  if (attrs) {
    for (const [key, value] of Object.entries(attrs)) {
      if (value != null && value !== false) node.setAttribute(key, String(value));
    }
  }
  if (text) node.textContent = text;
  return node;
}

function closePick() {
  if (pickHost) pickHost.hidden = true;
  if (pickButton) pickButton.setAttribute("aria-pressed", "false");
  pickButton = null;
}

function ensurePick() {
  if (pickHost) return pickHost;
  pickHost = el("div", { class: "sheet-pick", hidden: "" });
  pickHost.addEventListener("click", (event) => {
    if (event.target === pickHost) closePick();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") closePick();
  });
  document.body.append(pickHost);
  return pickHost;
}

function openPick(button, title, options, current, onPick) {
  const host = ensurePick();
  closePick();
  pickButton = button;
  button.setAttribute("aria-pressed", "true");
  const dialog = el("div", { class: "sheet-pick__dialog", role: "dialog", "aria-modal": "true", "aria-label": title });
  const list = el("div", { class: "sheet-pick__options" });
  dialog.append(el("p", { class: "sheet-pick__title" }, title), list);
  for (const option of options) {
    const item = el("button", { type: "button", "aria-pressed": String(option.value === current) }, option.label);
    item.addEventListener("click", () => {
      closePick();
      onPick(option.value);
    });
    list.append(item);
  }
  if (!options.length) list.append(el("p", { class: "hint" }, "Sin estudiantes."));
  host.replaceChildren(dialog);
  host.hidden = false;
  list.querySelector("button")?.focus();
}

function railButton(label, icon) {
  const button = el("button", { type: "button", title: label, "aria-label": label, "aria-pressed": "false" });
  button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, icon));
  return button;
}

function downloadPdf(bytes, name) {
  const url = URL.createObjectURL(new Blob([bytes], { type: "application/pdf" }));
  const link = el("a", { href: url, download: name });
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 2000);
}

function fail(message, requestId) {
  showErrorModal({
    message: message || "No se pudo armar el PDF.",
    requestId: requestId || "",
    local: true
  });
}

function sheetKey(item) {
  return `${item.day}:${item.section}:${item.sheet}`;
}

function loadImage(url, label) {
  return new Promise((resolve, reject) => {
    const img = el("img", { alt: label });
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("imagen"));
    img.src = url;
  });
}

function mountPortfolio(root) {
  const banner = root.querySelector("[data-banner]");
  const gate = root.querySelector("[data-gate]");
  const board = root.querySelector("[data-board]");
  const stack = root.querySelector("[data-stack]");
  const slides = root.querySelector("[data-slides]");
  const count = root.querySelector("[data-count]");
  const studentKey = routeStudentKey();
  const semester = routeSemester();
  let students = [];
  let catalog = [];
  let limit = 29;
  let picked = new Set();
  let boxes = new Map();
  let generation = 0;
  let printing = false;

  function say(text) {
    if (!(banner instanceof HTMLElement)) return;
    banner.hidden = false;
    banner.textContent = text;
  }

  function go(nextKey, nextSemester) {
    if (!nextKey) return;
    const next = studentPath(nextKey, [String(nextSemester)]);
    if (next !== location.pathname) location.assign(next);
  }

  function chosen() {
    return catalog.filter((item) => picked.has(sheetKey(item)));
  }

  function paintSide() {
    const rows = chosen();
    if (count instanceof HTMLElement) count.textContent = `${rows.length} de ${limit}`;
    if (!(slides instanceof HTMLElement)) return;
    slides.replaceChildren();
    for (const item of rows) {
      const button = el("button", {
        type: "button",
        class: "portfolio-slide",
        "aria-label": `Quitar ${item.label || "hoja"}`
      });
      const img = el("img", { alt: "" });
      img.src = portfolioSheetImageURL(studentKey, item.day, item.section, item.sheet);
      button.append(img);
      button.addEventListener("click", () => {
        picked.delete(sheetKey(item));
        const box = boxes.get(sheetKey(item));
        if (box) box.checked = false;
        paintSide();
      });
      slides.append(button);
    }
    const full = rows.length >= limit;
    for (const [key, box] of boxes) {
      box.disabled = full && !picked.has(key);
    }
  }

  async function showSheets() {
    const token = ++generation;
    picked = new Set();
    boxes = new Map();
    catalog = [];
    if (stack instanceof HTMLElement) stack.replaceChildren();
    paintSide();
    setHidden(board, true);
    say("Cargando…");
    let loaded;
    try {
      loaded = await fetchPortfolioSheets(studentKey, semester);
    } catch (err) {
      if (token !== generation) return;
      say("No se pudieron cargar las hojas.");
      fail(err instanceof Error ? err.message : "No se pudieron cargar las hojas.");
      return;
    }
    if (token !== generation) return;
    if (!loaded.ok) {
      say(loaded.error || "No se pudieron cargar las hojas.");
      fail(loaded.error, loaded.requestId);
      return;
    }
    catalog = loaded.sheets;
    limit = loaded.limit;
    paintSide();
    if (!catalog.length) {
      say("Todavía no hay hojas de este semestre.");
      return;
    }
    setHidden(board, false);
    let shown = 0;
    for (const item of catalog) {
      if (token !== generation) return;
      const label = item.label || "Hoja";
      let img;
      try {
        img = await loadImage(portfolioSheetImageURL(studentKey, item.day, item.section, item.sheet), label);
      } catch {
        continue;
      }
      if (token !== generation) return;
      const page = el("article", { class: "portfolio-page" });
      const pick = el("label", { class: "portfolio-page__pick" });
      const box = el("input", { type: "checkbox", "aria-label": `Incluir ${label}` });
      box.addEventListener("change", () => {
        const id = sheetKey(item);
        if (box.checked) {
          if (picked.size >= limit) {
            box.checked = false;
            return;
          }
          picked.add(id);
        } else {
          picked.delete(id);
        }
        paintSide();
      });
      pick.append(box);
      page.append(img, pick);
      stack?.append(page);
      boxes.set(sheetKey(item), box);
      shown += 1;
      if (shown === 1 && banner instanceof HTMLElement) banner.hidden = true;
      paintSide();
    }
    if (token !== generation) return;
    if (!shown) {
      setHidden(board, true);
      say("No se pudieron abrir las hojas.");
    }
  }

  async function printPdf() {
    const rows = chosen();
    if (!rows.length) {
      fail("Elige al menos una hoja.");
      return;
    }
    if (printing) return;
    printing = true;
    printButton.disabled = true;
    try {
      const res = await fetchCurriculumPortfolioPreview(studentKey, semester, rows.map((item) => ({
        day: item.day,
        section: item.section,
        sheet: item.sheet
      })));
      if (!res.ok || !res.pdfBytes) {
        fail(res.error, res.requestId);
        return;
      }
      downloadPdf(res.pdfBytes, `portafolio-${studentKey}-semestre-${semester}.pdf`);
    } catch (err) {
      fail(err instanceof Error ? err.message : "No se pudo armar el PDF.");
    } finally {
      printing = false;
      printButton.disabled = false;
    }
  }

  const semesterButton = railButton("Semestre", "calendar_month");
  semesterButton.addEventListener("click", () => {
    openPick(semesterButton, "Semestre", [
      { value: "1", label: "1.er semestre" },
      { value: "2", label: "2.º semestre" }
    ], String(semester), (value) => go(studentKey, value));
  });
  const kidButton = railButton("Niño", "person");
  kidButton.addEventListener("click", () => {
    openPick(
      kidButton,
      "Niño",
      students.map((student) => ({
        value: student.studentKey,
        label: student.displayName || student.studentKey
      })),
      studentKey,
      (value) => go(value, semester)
    );
  });
  const printButton = railButton("Imprimir", "print");
  printButton.addEventListener("click", () => {
    void printPdf();
  });
  document.querySelector("[data-site-rail-tools]")?.replaceChildren(semesterButton, kidButton, printButton);

  void (async () => {
    say("Cargando…");
    const access = await requireService();
    if (!access.sessionOk) {
      say("Inicia sesión para continuar.");
      setHidden(gate, false);
      return;
    }
    setHidden(gate, true);
    try {
      const studentsRes = await fetchCurriculumStudents();
      students = studentsRes.ok ? studentsRes.data.students || [] : [];
      if (!studentsRes.ok) fail("No se pudo cargar estudiantes.", studentsRes.requestId);
    } catch (err) {
      fail(err instanceof Error ? err.message : "No se pudo cargar estudiantes.");
    }
    if (!studentKey) {
      say("Elige un estudiante.");
      openPick(
        kidButton,
        "Niño",
        students.map((student) => ({
          value: student.studentKey,
          label: student.displayName || student.studentKey
        })),
        "",
        (value) => go(value, semester)
      );
      return;
    }
    await showSheets();
  })();
}

onAstroPageLoad("sheet-portfolio", () => {
  const root = document.querySelector("[data-sheet]");
  if (root instanceof HTMLElement) mountPortfolio(root);
});
