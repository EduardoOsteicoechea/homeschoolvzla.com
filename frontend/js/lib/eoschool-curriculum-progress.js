import { CURRICULUM_SECTION_IDS } from "./eoschool-curriculum-plan-classes.js";
import {
  DEFAULT_CURRICULUM_STUDENT_KEY,
  fetchCurriculumProgress
} from "./eoschool-curriculum-api.js";
import { daySectionsComplete, sectionProgressKey } from "./eoschool-curriculum-progress-status.js";
import { openCurriculumTreatModal } from "./eoschool-curriculum-treat-modal.js";
import { paintKeptTreats, rememberedTreats } from "./eoschool-curriculum-treats.js";
import { mustLog } from "./dev-log.js";
import { paintCurriculumSubjectScores, setActivityMarks } from "./eoschool-curriculum-activity.js";
function daysInWeek(weekEl) {
  return [...weekEl.querySelectorAll("[data-curriculum-day]")];
}
function scheduledForCard(card) {
  const raw = card.dataset.curriculumScheduled?.split(",").map((s) => s.trim()) ?? [];
  const list = raw.filter(
    (id) => CURRICULUM_SECTION_IDS.includes(id)
  );
  if (list.length) return list;
  const fromDom = [...card.querySelectorAll("[data-curriculum-section]")].map((el) => el.dataset.curriculumSection).filter((id) => Boolean(id) && CURRICULUM_SECTION_IDS.includes(id));
  return fromDom.length ? fromDom : [...CURRICULUM_SECTION_IDS];
}
function dayComplete(card, dayId, done) {
  return daySectionsComplete(dayId, done, scheduledForCard(card));
}
function applyProgress(root, done) {
  root.querySelectorAll("[data-curriculum-day]").forEach((card) => {
    const dayId = card.dataset.curriculumDay;
    if (!dayId) return;
    card.querySelectorAll("[data-curriculum-section]").forEach((sectionEl) => {
      const sectionId = sectionEl.dataset.curriculumSection;
      if (!sectionId || !CURRICULUM_SECTION_IDS.includes(sectionId)) return;
      const key = sectionProgressKey(dayId, sectionId);
      const checked = done.has(key);
      sectionEl.classList.toggle("eoschool-curriculum__subject--done", checked);
      paintSubjectProgress(sectionEl, checked);
    });
    const complete = dayComplete(card, dayId, done);
    card.classList.toggle("eoschool-curriculum__day-card--done", complete);
    card.classList.toggle("product-dash__card--done", complete);
    const scheduled = scheduledForCard(card);
    let finished = 0;
    for (const sectionId of scheduled) {
      if (done.has(sectionProgressKey(dayId, sectionId))) finished += 1;
    }
    paintDayProgress(card, finished, scheduled.length);
  });
  paintCurriculumSubjectScores(root);
  // Premios apagados por ahora.
  // void paintKeptTreats(root, done);
  root.querySelectorAll("[data-curriculum-week]").forEach((week) => {
    const dayCards = daysInWeek(week);
    const doneCount = dayCards.filter((c) => {
      const id = c.dataset.curriculumDay;
      return id && dayComplete(c, id, done);
    }).length;
    const total = dayCards.length;
    const complete = total > 0 && doneCount === total;
    week.classList.toggle("eoschool-curriculum__week--done", complete);
    week.classList.toggle("product-dash__card--done", complete);
    let sectionTotal = 0;
    let sectionDone = 0;
    for (const card of dayCards) {
      const id = card.dataset.curriculumDay;
      if (!id) continue;
      const scheduled = scheduledForCard(card);
      sectionTotal += scheduled.length;
      for (const sectionId of scheduled) {
        if (done.has(sectionProgressKey(id, sectionId))) sectionDone += 1;
      }
    }
    paintWeekProgress(week, sectionDone, sectionTotal);
  });
}
function paintWeekProgress(week, finished, total) {
  paintProgressBar(
    week,
    ":scope > [data-curriculum-week-progress]",
    "[data-curriculum-week-progress-fill]",
    finished,
    total,
    `Progreso de la semana ${week.dataset.week ?? ""}: ${finished} de ${total}`
  );
}
function paintSubjectProgress(section, checked) {
  const bar = section.querySelector("[data-curriculum-subject-progress]");
  if (!bar) return;
  const ratio = checked ? 1 : 0.1;
  bar.setAttribute("aria-valuenow", String(Math.round(ratio * 100)));
  const name = bar.getAttribute("aria-label")?.replace(/: .*$/, "") || "Progreso de la materia";
  bar.setAttribute("aria-label", `${name}: ${checked ? "completada" : "pendiente"}`);
}
function paintDayProgress(card, finished, total) {
  const day = card.dataset.planDay || card.dataset.curriculumDay || "";
  paintProgressBar(
    card,
    "[data-curriculum-day-progress]",
    "[data-curriculum-day-progress-fill]",
    finished,
    total,
    `Progreso del d\xEDa ${day}: ${finished} de ${total}`
  );
}
function paintProgressBar(host, barSelector, fillSelector, finished, total, label) {
  const progress = host.querySelector(barSelector);
  const fill = progress?.querySelector(fillSelector);
  const ratio = total > 0 ? Math.min(1, finished / total) : 0;
  if (fill) fill.style.transform = `scaleX(${ratio})`;
  if (!progress) return;
  progress.setAttribute("aria-valuenow", String(Math.round(ratio * 100)));
  progress.setAttribute("aria-label", label);
}
function formatStudentBanner(student) {
  return `Progreso de ${student.displayName} (${student.age} a\xF1os, ${student.grade})`;
}
function setStudentBanner(root, student, mode) {
  const el = root.querySelector("[data-curriculum-student-banner]");
  if (!el) return;
  if (mode === "hidden") {
    el.hidden = true;
    el.textContent = "";
    el.removeAttribute("data-curriculum-persist");
    root.removeAttribute("data-curriculum-persist");
    return;
  }
  if (mode === "offline") {
    el.textContent = "Progreso en el navegador: el API de curr\xEDculo a\xFAn no est\xE1 disponible en este entorno. Los checks no se guardan en la nube.";
    el.hidden = false;
    el.dataset.curriculumPersist = "local";
    root.dataset.curriculumPersist = "local";
    return;
  }
  if (mode === "guest") {
    el.textContent = "Invitado: los checks no se guardan. Inicia sesi\xF3n con Homescool para persistir el progreso de El\xEDas.";
    el.hidden = false;
    el.dataset.curriculumPersist = "guest";
    root.dataset.curriculumPersist = "guest";
    return;
  }
  if (!student) {
    el.hidden = true;
    el.textContent = "";
    return;
  }
  el.textContent = formatStudentBanner(student);
  el.hidden = false;
  el.dataset.curriculumPersist = "remote";
  root.dataset.curriculumPersist = "remote";
  root.dataset.curriculumStudentKey = student.studentKey;
}
async function initCurriculumProgress(root) {
  if (!root) return;
  const done = /* @__PURE__ */ new Set();
  const fromDataset = (root.dataset.curriculumStudentKey || "").trim();
  const fromQuery = typeof window !== "undefined" ? new URLSearchParams(window.location.search).get("studentKey")?.trim() || "" : "";
  let studentKey = fromDataset || fromQuery || DEFAULT_CURRICULUM_STUDENT_KEY;
  try {
    const loaded = await fetchCurriculumProgress(studentKey);
    if (loaded.ok) {
      studentKey = loaded.data.student.studentKey;
      root.dataset.curriculumStudentKey = studentKey;
      loaded.data.sectionsDone.forEach((key) => done.add(key));
      setActivityMarks(
        loaded.data.activityScores,
        loaded.data.activityPhotos,
        loaded.data.activityPhotoFiles,
        loaded.data.activityScoreNotes,
        loaded.data.activityRecords,
        loaded.data.activityFacts
      );
      setStudentBanner(root, loaded.data.student, "remote");
      if (mustLog) {
        console.log("[curriculum.progress] loaded", {
          count: done.size,
          studentKey,
          requestId: void 0
        });
      }
    } else if (loaded.status === 404) {
      setStudentBanner(root, null, "offline");
      if (mustLog) {
        console.log("[curriculum.progress] api_not_deployed", { requestId: loaded.requestId });
      }
    } else {
      setStudentBanner(root, null, "guest");
      if (mustLog) {
        console.log("[curriculum.progress] guest_or_denied", {
          status: loaded.status,
          requestId: loaded.requestId
        });
      }
    }
  } catch (err) {
    setStudentBanner(root, null, "offline");
    if (mustLog) {
      console.log("[curriculum.progress] load_error", err);
    }
  }
  rememberedTreats(studentKey).forEach((key) => done.add(key));
  applyProgress(root, done);
  if (root.dataset.progressBound === "true") return;
  root.dataset.progressBound = "true";
  document.addEventListener("eoschool-curriculum-progress", (ev) => {
    const detail = ev.detail;
    if (!detail || !Array.isArray(detail.sectionsDone)) return;
    const before = new Set(done);
    const incoming = new Set(detail.sectionsDone);
    done.clear();
    detail.sectionsDone.forEach((key) => done.add(key));
    rememberedTreats(root.dataset.curriculumStudentKey).forEach((key) => done.add(key));
    if (detail.student) setStudentBanner(root, detail.student, "remote");
    applyProgress(root, done);
    for (const key of incoming) {
      if (before.has(key)) continue;
      const sep = key.indexOf(":");
      if (sep < 1) continue;
      const sectionId = key.slice(sep + 1);
      if (!CURRICULUM_SECTION_IDS.includes(sectionId)) continue;
      // void openCurriculumTreatModal(key.slice(0, sep), sectionId);
    }
  });
}
export {
  initCurriculumProgress,
  paintDayProgress,
  paintSubjectProgress,
  paintWeekProgress,
  sectionProgressKey
};
