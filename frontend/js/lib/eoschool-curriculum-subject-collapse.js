import { refreshCurriculumDayHeights } from "./eoschool-curriculum-day-heights.js";
function setCurriculumSubjectOpen(subject, open) {
  const body = subject.querySelector("[data-curriculum-subject-body]");
  if (!body) return;
  const toggle = subject.querySelector("[data-curriculum-subject-toggle]");
  if (toggle) {
    toggle.setAttribute("aria-expanded", open ? "true" : "false");
    const chevron = toggle.querySelector("[data-curriculum-subject-chevron]");
    if (chevron) chevron.textContent = open ? "expand_less" : "expand_more";
  }
  body.hidden = !open;
  subject.classList.toggle("eoschool-curriculum__subject--open", open);
}
function expandWeekSubjects(week) {
  week.querySelectorAll("[data-curriculum-section]").forEach((subject) => {
    setCurriculumSubjectOpen(subject, true);
  });
}
function initCurriculumSubjectCollapse(root) {
  if (!root) return;
  if (root.dataset.subjectCollapseBound === "true") return;
  root.dataset.subjectCollapseBound = "true";
  root.addEventListener("click", (ev) => {
    const target = ev.target;
    if (!(target instanceof Element)) return;
    const toggle = target.closest("[data-curriculum-subject-toggle]");
    if (!toggle || !root.contains(toggle)) return;
    ev.preventDefault();
    ev.stopPropagation();
    const subject = toggle.closest("[data-curriculum-section]");
    if (!subject) return;
    const body = subject.querySelector("[data-curriculum-subject-body]");
    if (!body) return;
    const nextOpen = toggle.getAttribute("aria-expanded") !== "true";
    setCurriculumSubjectOpen(subject, nextOpen);
    refreshCurriculumDayHeights(root);
  });
}
export {
  expandWeekSubjects,
  initCurriculumSubjectCollapse,
  setCurriculumSubjectOpen
};
