import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";

const GRADE = "3er-grado";
const SUBJECTS = [
  ["bib", "Biblia", "menu_book"],
  ["len", "Lenguaje", "abc"],
  ["ide", "Identidad", "person"],
  ["cie", "Ciencias", "science"],
  ["mat", "Matemática", "calculate"],
  ["eng", "Inglés", "translate"],
  ["ia", "IA", "smart_toy"],
];

const state = {
  scope: "global",
  global: [],
  sections: {},
  classes: [],
};

function iconButton(label, icon, pressed) {
  const button = document.createElement("button");
  button.type = "button";
  button.title = label;
  button.setAttribute("aria-label", label);
  if (pressed) button.setAttribute("aria-pressed", "true");
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = icon;
  button.append(mark);
  return button;
}

function linesFor(scope) {
  if (scope === "global") return state.global;
  return state.sections[scope] || [];
}

function setLines(scope, lines) {
  if (scope === "global") state.global = lines;
  else state.sections[scope] = lines;
}

function payload() {
  return { grade: GRADE, global: state.global, sections: state.sections };
}

async function save() {
  const res = await apiSend("/eoschool/curriculum/review-criteria", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload()),
  });
  if (res.status < 200 || res.status >= 300) {
    showErrorModal({
      message: res.data?.message || "No se guardaron los criterios.",
      requestId: res.requestId,
    });
    return false;
  }
  state.global = res.data.global || [];
  state.sections = res.data.sections || {};
  return true;
}

function paintSpecific(list) {
  list.replaceChildren();
  if (!state.classes.length) {
    const empty = document.createElement("li");
    empty.textContent = "Todavía no hay criterios de una clase.";
    list.append(empty);
    return;
  }
  for (const [id, label] of SUBJECTS) {
    const rows = state.classes.filter((row) => row.section === id);
    if (!rows.length) continue;
    const group = document.createElement("li");
    group.className = "agent-specific";
    const heading = document.createElement("h3");
    heading.textContent = label;
    group.append(heading);
    for (const row of rows) {
      const card = document.createElement("article");
      const day = document.createElement("h4");
      day.textContent = `Día ${row.day}`;
      const lines = document.createElement("ol");
      for (const line of row.lines || []) {
        const item = document.createElement("li");
        item.textContent = line;
        lines.append(item);
      }
      card.append(day, lines);
      group.append(card);
    }
    list.append(group);
  }
}

function paint(root) {
  const title = root.querySelector("[data-scope-title]");
  const lede = root.querySelector("[data-scope-lede]");
  const list = root.querySelector("[data-list]");
  const subject = SUBJECTS.find((row) => row[0] === state.scope);
  const specific = state.scope === "specific";
  if (title) {
    title.textContent = specific ? "Específicos" : (state.scope === "global" ? "Criterios de todas las materias" : `Criterios de ${subject?.[1] || state.scope}`);
  }
  if (lede) {
    lede.textContent = specific
      ? "Cada bloque es una materia. Dentro están las clases que tienen criterios propios. Esos criterios se suman solo al pedido de esa actividad."
      : "Estos criterios se suman al pedido del agente. La nota sale de ellos, no de un juicio aparte.";
  }
  const level = document.querySelector("[data-level-rail]");
  if (level) level.hidden = false;
  if (level && !level.childElementCount) {
    const mark = document.createElement("button");
    mark.type = "button";
    mark.title = "3er grado";
    mark.setAttribute("aria-label", "3er grado");
    mark.setAttribute("aria-pressed", "true");
    mark.textContent = "3er";
    level.append(mark);
  }
  const rail = document.querySelector("[data-subject-rail]");
  if (rail) {
    rail.hidden = false;
    rail.replaceChildren();
    const global = iconButton("Criterios de todas las materias", "public", state.scope === "global");
    global.addEventListener("click", () => {
      state.scope = "global";
      paint(root);
    });
    rail.append(global);
    for (const [id, label, icon] of SUBJECTS) {
      const button = iconButton(label, icon, state.scope === id);
      button.addEventListener("click", () => {
        state.scope = id;
        paint(root);
      });
      rail.append(button);
    }
    const specificButton = iconButton("Específicos", "list_alt", state.scope === "specific");
    specificButton.addEventListener("click", () => {
      state.scope = "specific";
      paint(root);
    });
    rail.append(specificButton);
  }
  const add = document.querySelector("[data-add-criterion]");
  if (add) {
    add.hidden = state.scope === "specific";
    if (!add.dataset.bound) {
      add.dataset.bound = "1";
      add.addEventListener("click", () => {
        const next = linesFor(state.scope).slice();
        next.push("");
        setLines(state.scope, next);
        paint(root);
        const fields = root.querySelector("[data-list]")?.querySelectorAll("input");
        fields?.[fields.length - 1]?.focus();
      });
    }
  }
  if (!list) return;
  list.className = state.scope === "specific" ? "agent-specific-list" : "agent-criteria";
  if (state.scope === "specific") {
    paintSpecific(list);
    return;
  }
  list.replaceChildren();
  linesFor(state.scope).forEach((line, index) => {
    const item = document.createElement("li");
    const input = document.createElement("input");
    input.type = "text";
    input.value = line;
    input.maxLength = 400;
    input.setAttribute("aria-label", `Criterio ${index + 1}`);
    input.addEventListener("change", () => {
      const next = linesFor(state.scope).slice();
      const value = input.value.trim();
      if (!value) next.splice(index, 1);
      else next[index] = value;
      setLines(state.scope, next);
      void save().then((ok) => { if (ok) paint(root); });
    });
    const trash = iconButton("Quitar criterio", "delete", false);
    trash.addEventListener("click", () => {
      const next = linesFor(state.scope).slice();
      next.splice(index, 1);
      setLines(state.scope, next);
      void save().then((ok) => { if (ok) paint(root); });
    });
    item.append(input, trash);
    list.append(item);
  });
}

onAstroPageLoad("agentes", async () => {
  const root = document.querySelector("[data-agents]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const authed = root?.querySelector("[data-authed]");
  const access = await requireService();
  await refreshAuthSession();
  if (!access.sessionOk || !isPlatformAdmin()) {
    if (banner instanceof HTMLElement) {
      banner.textContent = !access.sessionOk ? "Inicia sesión para continuar." : "Solo el administrador puede fijar los criterios.";
    }
    setHidden(gate, false);
    return;
  }
  const res = await apiSend(`/eoschool/curriculum/review-criteria?grade=${GRADE}`);
  if (res.status < 200 || res.status >= 300) {
    showErrorModal({
      message: res.data?.message || "No se pudieron cargar los criterios.",
      requestId: res.requestId,
    });
    return;
  }
  state.global = res.data.global || [];
  state.sections = res.data.sections || {};
  const classes = await apiSend("/eoschool/curriculum/review-class-criteria");
  state.classes = classes.status >= 200 && classes.status < 300 && Array.isArray(classes.data?.classes) ? classes.data.classes : [];
  if (banner instanceof HTMLElement) banner.hidden = true;
  setHidden(gate, true);
  setHidden(authed, false);
  paint(root);
});
