import { shellReady } from "/js/app.js?v=2";
import { apiSend } from "/js/lib/api.js";
import { showErrorModal } from "/js/lib/error-modal.js";

if (!(await shellReady)) await new Promise(() => {});
location.replace("/app/v2/clases");
await new Promise(() => {});

const SUBJECTS = {
  bib: "Biblia",
  len: "Lenguaje",
  ide: "Identidad",
  cie: "Ciencias",
  mat: "Matemáticas",
  eng: "Inglés",
  ia: "IA",
};
const ORDER = ["bib", "len", "ide", "cie", "mat", "eng", "ia"];

const root = document.querySelector("[data-actividad-pick]");
const step = root?.querySelector("[data-step]");
const banner = root?.querySelector("[data-banner]");
const studentSelect = root?.querySelector("[data-student]");

const state = { days: [], week: 0 };

function weekOf(day) {
  return Math.ceil(day / 5);
}

function choice(label, onClick) {
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = label;
  button.addEventListener("click", onClick);
  return button;
}

function heading(text) {
  const node = document.createElement("h2");
  node.className = "actividad-pick__title";
  node.textContent = text;
  return node;
}

function choicesBox(nodes) {
  const box = document.createElement("div");
  box.className = "actividad-pick__choices";
  box.append(...nodes);
  return box;
}

function studentKey() {
  return studentSelect instanceof HTMLSelectElement ? studentSelect.value : "";
}

function weeksOf(days) {
  const weeks = [];
  for (const day of days) {
    const week = weekOf(day.planDay);
    if (!weeks.includes(week)) weeks.push(week);
  }
  return weeks;
}

function materiasOf(week) {
  const inWeek = state.days.filter((day) => weekOf(day.planDay) === week);
  const out = [];
  for (const id of ORDER) {
    const first = inWeek.find((day) => (day.sections || []).some((section) => section.id === id));
    if (first) out.push({ id, planDay: first.planDay });
  }
  return out;
}

function paintWeeks() {
  state.week = 0;
  const weeks = weeksOf(state.days);
  if (!weeks.length) {
    step.replaceChildren(heading("Semana"), document.createTextNode("Todavía no hay hojas para escribir."));
    return;
  }
  step.replaceChildren(
    heading("Semana"),
    choicesBox(
      weeks.map((week) => {
        const days = state.days.filter((day) => weekOf(day.planDay) === week).map((day) => day.planDay);
        const from = Math.min(...days);
        const to = Math.max(...days);
        return choice(`Semana ${week} · días ${from} a ${to}`, () => paintMaterias(week));
      }),
    ),
  );
}

function paintMaterias(week) {
  state.week = week;
  const materias = materiasOf(week);
  const back = choice("Volver", paintWeeks);
  step.replaceChildren(
    heading(`Materias de la semana ${week}`),
    choicesBox(
      materias.map((materia) =>
        choice(SUBJECTS[materia.id] || materia.id, () => {
          const student = studentKey();
          if (!student) {
            showErrorModal({ message: "Elige un estudiante.", local: true });
            return;
          }
          location.assign(
            `/app/actividades/editor/${encodeURIComponent(student)}/${materia.planDay}/${materia.id}`,
          );
        }),
      ),
    ),
    back,
  );
}

if (root instanceof HTMLElement && step && studentSelect instanceof HTMLSelectElement) {
  const students = await apiSend("/eoschool/curriculum/students");
  const rows = students.status === 200 ? students.data.students || [] : [];
  if (!rows.length) {
    if (banner instanceof HTMLElement) banner.hidden = true;
    step.replaceChildren(heading("Estudiante"), document.createTextNode("Registra un estudiante para abrir las hojas."));
  } else {
    const wanted = new URLSearchParams(location.search).get("estudiante");
    studentSelect.replaceChildren();
    for (const student of rows) {
      const option = document.createElement("option");
      option.value = student.studentKey;
      option.textContent = student.displayName || student.studentKey;
      studentSelect.append(option);
    }
    if (wanted && [...studentSelect.options].some((option) => option.value === wanted)) studentSelect.value = wanted;
    const catalog = await apiSend(`/eoschool/curriculum/homework?studentKey=${encodeURIComponent(studentKey())}`);
    if (banner instanceof HTMLElement) banner.hidden = true;
    if (catalog.status < 200 || catalog.status >= 300) {
      showErrorModal({ message: catalog.data.message || "No se pudieron leer las semanas.", requestId: catalog.requestId });
    } else {
      state.days = catalog.data.days || [];
      paintWeeks();
    }
  }
}
