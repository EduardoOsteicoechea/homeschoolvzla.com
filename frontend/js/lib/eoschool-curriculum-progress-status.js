import { CURRICULUM_SECTION_IDS } from "./eoschool-curriculum-plan-classes.js";
function sectionProgressKey(dayId, sectionId) {
  return `${dayId}:${sectionId}`;
}
const CORE_SECTION_IDS = CURRICULUM_SECTION_IDS.filter((id) => id !== "eng" && id !== "ia");
function normalizeScheduled(scheduledSections) {
  if (!scheduledSections) return [...CORE_SECTION_IDS];
  const list = [...scheduledSections].filter(
    (id) => CURRICULUM_SECTION_IDS.includes(id)
  );
  return list.length ? list : [...CORE_SECTION_IDS];
}
function dayTrafficStatus(dayId, sectionsDone, scheduledSections) {
  const done = sectionsDone instanceof Set ? sectionsDone : new Set(sectionsDone);
  const scheduled = normalizeScheduled(scheduledSections);
  let count = 0;
  for (const sectionId of scheduled) {
    if (done.has(sectionProgressKey(dayId, sectionId))) count++;
  }
  if (count >= scheduled.length && scheduled.length > 0) return "green";
  if (count > 0) return "yellow";
  return "red";
}
function daySectionsComplete(dayId, sectionsDone, scheduledSections) {
  return dayTrafficStatus(dayId, sectionsDone, scheduledSections) === "green";
}
function sectionDone(dayId, sectionId, sectionsDone) {
  const done = sectionsDone instanceof Set ? sectionsDone : new Set(sectionsDone);
  return done.has(sectionProgressKey(dayId, sectionId));
}
function subjectProgressValue(done, score) {
  if (typeof score === "number" && Number.isFinite(score) && score >= 0 && score <= 100) {
    const tone = score >= 80 ? "green" : score >= 50 ? "yellow" : "red";
    return { value: score, tone, scored: true };
  }
  return { value: done ? 100 : 0, tone: done ? "green" : "red", scored: false };
}
function rollupSubjectProgress(items) {
  let completed = 0;
  let scoredCount = 0;
  let scoreSum = 0;
  let valueSum = 0;
  for (const item of items) {
    if (item.done) completed += 1;
    const measured = subjectProgressValue(item.done, item.score);
    valueSum += measured.value;
    if (measured.scored && typeof item.score === "number") {
      scoredCount += 1;
      scoreSum += item.score;
    }
  }
  const scheduled = items.length;
  return {
    scheduled,
    completed,
    scoredCount,
    averageScore: scoredCount > 0 ? Math.round(scoreSum / scoredCount) : null,
    percent: scheduled > 0 ? Math.round(valueSum / scheduled) : 0
  };
}
function formatProgressSummary(rollup) {
  const materias = rollup.completed === 1 ? "materia completada" : "materias completadas";
  const base = `Avance ${rollup.percent}% \xB7 ${rollup.completed} ${materias} de ${rollup.scheduled}`;
  if (rollup.scoredCount > 0 && rollup.averageScore != null) {
    const label = rollup.scoredCount === 1 ? "materia con puntaje" : "materias con puntaje";
    return `${base} \xB7 promedio ${rollup.averageScore} en ${rollup.scoredCount} ${label}`;
  }
  return `${base} \xB7 sin puntajes`;
}
export {
  daySectionsComplete,
  dayTrafficStatus,
  formatProgressSummary,
  rollupSubjectProgress,
  sectionDone,
  sectionProgressKey,
  subjectProgressValue
};
