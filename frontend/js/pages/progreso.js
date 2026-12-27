import { shellReady, firstStudentKey } from "/js/app.js?v=2";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import {
  fetchCurriculumProgress,
  fetchCurriculumStudents
} from "/js/lib/eoschool-curriculum-api.js";
import {
  formatProgressSummary,
  rollupSubjectProgress,
  sectionProgressKey,
  subjectProgressValue
} from "/js/lib/eoschool-curriculum-progress-status.js";
import {
  buildProgressProfile,
  localIsoDate,
  planDayOnOrBefore
} from "/js/lib/eoschool-progress-profile.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";
onAstroPageLoad("eoschool-progress", async () => {
  const root = document.querySelector("[data-mppe-progress]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const authed = root?.querySelector("[data-authed]");
  const select = root?.querySelector("[data-student-select]");
  const meta = root?.querySelector("[data-student-meta]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    setBanner(banner, "Cargando\u2026");
  }
  const access = await requireService("homescool", { requireSubscription: true });
  if (!access.sessionOk || !access.access.allowed) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, access.sessionOk ? "Necesitas suscripci\xF3n Homescool." : "Inicia sesi\xF3n para continuar.");
    }
    setHidden(gate, false);
    setHidden(authed, true);
    return;
  }
  setHidden(gate, true);
  setHidden(authed, false);
  const studentsRes = await fetchCurriculumStudents();
  if (!studentsRes.ok) {
    apiFail("No se pudo cargar estudiantes.", { requestId: studentsRes.requestId });
    return;
  }
  const students = studentsRes.data.students;
  const qKey = routeStudentKey();
  if (select) {
    select.replaceChildren();
    for (const s of students) {
      const opt = document.createElement("option");
      opt.value = s.studentKey;
      opt.textContent = s.displayName;
      if (s.studentKey === qKey) opt.selected = true;
      select.append(opt);
    }
  }
  if (!students.length) {
    if (banner instanceof HTMLElement) setBanner(banner, "Registra un estudiante primero.");
    return;
  }
  if (banner instanceof HTMLElement) banner.hidden = true;
  const initial = (select?.value || students[0].studentKey).trim();
  await loadProgress(root, meta, initial, students);
  select?.addEventListener("change", () => {
    void loadProgress(root, meta, select.value, students);
  });
});
async function loadProgress(root, meta, studentKey, students) {
  const student = students.find((s) => s.studentKey === studentKey);
  if (meta instanceof HTMLElement && student) {
    meta.textContent = `${student.displayName} \xB7 ${student.age} a\xF1os \xB7 ${student.grade}`;
  }
  const loaded = await fetchCurriculumProgress(studentKey);
  if (!loaded.ok) {
    apiFail("No se pudo cargar el progreso.", { requestId: loaded.requestId });
    return;
  }
  const done = new Set(loaded.data.sectionsDone);
  const scores = loaded.data.activityScores ?? {};
  const items = [];
  root?.querySelectorAll("[data-day-row]").forEach((row) => {
    const dayId = row.dataset.dayRow || "";
    row.querySelectorAll("[data-section-dot]").forEach((dot) => {
      const sid = dot.dataset.section;
      const key = sectionProgressKey(dayId, sid);
      const complete = done.has(key);
      const raw = scores[key];
      const score = typeof raw === "number" ? raw : null;
      const measured = subjectProgressValue(complete, score);
      items.push({ done: complete, score });
      const label = dot.getAttribute("aria-label")?.split(" \xB7 ")[0] || sid;
      if (measured.scored && score != null) {
        dot.className = `eoschool-score eoschool-score--${measured.tone}`;
        dot.textContent = String(score);
        dot.setAttribute("aria-label", `${label} \xB7 puntaje ${score}`);
      } else {
        dot.className = `eoschool-dot eoschool-dot--${measured.tone}`;
        dot.textContent = "";
        dot.setAttribute("aria-label", `${label} \xB7 ${complete ? "completa" : "pendiente"}`);
      }
    });
  });
  const summary = root?.querySelector("[data-progress-summary]");
  if (summary instanceof HTMLElement) {
    summary.textContent = formatProgressSummary(rollupSubjectProgress(items));
  }
  paintProfile(root, studentKey, done);
}
function paintProfile(root, studentKey, done) {
  const body = root?.querySelector("[data-profile-body]");
  if (!(body instanceof HTMLElement) || !root) return;
  let scheduled = 0;
  let completed = 0;
  const throughDay = planDayOnOrBefore(
    [...root.querySelectorAll("[data-day-row]")].map((row) => ({
      planDay: Number((row.dataset.dayRow || "").replace(/^d/, "")),
      calendarDate: row.dataset.calendar || ""
    })),
    localIsoDate(/* @__PURE__ */ new Date())
  );
  root.querySelectorAll("[data-day-row]").forEach((row) => {
    const planDay = Number((row.dataset.dayRow || "").replace(/^d/, ""));
    if (!throughDay || planDay > throughDay) return;
    row.querySelectorAll("[data-section-dot]").forEach((dot) => {
      scheduled += 1;
      const sid = dot.dataset.section;
      if (sid && done.has(sectionProgressKey(row.dataset.dayRow || "", sid))) {
        completed += 1;
      }
    });
  });
  const scores = {};
  root.querySelectorAll("[data-section-dot]").forEach((dot) => {
    const row = dot.closest("[data-day-row]");
    const sid = dot.dataset.section;
    const raw = dot.textContent?.trim() || "";
    if (!row || !sid || !/^\d+$/.test(raw)) return;
    scores[sectionProgressKey(row.dataset.dayRow || "", sid)] = Number(raw);
  });
  const view = buildProgressProfile(studentKey, scores, { throughDay, completed, scheduled });
  body.replaceChildren();
  addText(body, "eoschool-profile__calendar", view.calendar);
  if (view.pace) addText(body, "eoschool-profile__pace", view.pace);
  addText(body, "eoschool-profile__numbers", view.numbers);
  if (view.subjects.length) {
    const list = document.createElement("ul");
    list.className = "eoschool-profile__subjects";
    for (const subject of view.subjects) list.append(subjectRow(subject));
    body.append(list);
  }
  for (const reading of view.readings) {
    const block = document.createElement("section");
    block.className = "eoschool-profile__reading";
    const title = document.createElement("h3");
    title.textContent = reading.title;
    const text = document.createElement("p");
    text.textContent = reading.text;
    block.append(title, text);
    body.append(block);
  }
  addText(body, "hint", view.footnote);
}
function addText(parent, className, text) {
  const p = document.createElement("p");
  p.className = className;
  p.textContent = text;
  parent.append(p);
}
function subjectRow(subject) {
  const row = document.createElement("li");
  row.className = "eoschool-profile__subject";
  const name = document.createElement("span");
  name.textContent = subject.label;
  const mean = document.createElement("span");
  mean.className = `eoschool-score eoschool-score--${subject.tone}`;
  mean.textContent = String(subject.mean);
  const trail = document.createElement("span");
  trail.className = "eoschool-profile__trail";
  trail.textContent = subject.trail;
  row.append(name, mean, trail);
  return row;
}
