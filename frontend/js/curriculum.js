function ready(fn) {
  if (window.hs) fn(window.hs);
  else document.addEventListener("DOMContentLoaded", () => setTimeout(() => fn(window.hs), 0));
}

function key(dayId, section) {
  return `${dayId}:${section}`;
}

function paint(root, done) {
  root.querySelectorAll("[data-curriculum-day]").forEach((card) => {
    const dayId = card.dataset.curriculumDay;
    const sections = (card.dataset.curriculumScheduled || "").split(",").filter(Boolean);
    let finished = 0;
    card.querySelectorAll("[data-curriculum-section]").forEach((section) => {
      const id = section.dataset.curriculumSection;
      const on = done.has(key(dayId, id));
      section.classList.toggle("eoschool-curriculum__subject--done", on);
      const fill = section.querySelector("[data-curriculum-subject-progress-fill]");
      if (fill) fill.style.transform = on ? "scaleX(1)" : "scaleX(0)";
      if (on) finished += 1;
    });
    const dayFill = card.querySelector("[data-curriculum-day-progress-fill]");
    if (dayFill) dayFill.style.transform = `scaleX(${sections.length ? finished / sections.length : 0})`;
  });
  root.querySelectorAll("[data-curriculum-week]").forEach((week) => {
    const cards = [...week.querySelectorAll("[data-curriculum-day]")];
    let total = 0;
    let finished = 0;
    cards.forEach((card) => {
      const dayId = card.dataset.curriculumDay;
      (card.dataset.curriculumScheduled || "").split(",").filter(Boolean).forEach((id) => {
        total += 1;
        if (done.has(key(dayId, id))) finished += 1;
      });
    });
    const fill = week.querySelector("[data-curriculum-week-progress-fill]");
    if (fill) fill.style.transform = `scaleX(${total ? finished / total : 0})`;
  });
}

ready(async ({ api, studentFromPath }) => {
  const root = document.querySelector("[data-curriculum-progress]");
  if (!root) return;
  const students = await api("/api/eoschool/curriculum/students");
  const list = students.data.students || [];
  const fromPath = studentFromPath().student;
  const student = fromPath || (list[0] && list[0].studentKey) || "";
  root.dataset.curriculumStudentKey = student;
  let done = new Set();
  if (student) {
    const progress = await api(`/api/eoschool/curriculum/progress?studentKey=${encodeURIComponent(student)}`);
    done = new Set(progress.data.sectionsDone || []);
  }
  paint(root, done);

  root.addEventListener("change", (ev) => {
    const radio = ev.target.closest(".eoschool-curriculum__week-radio");
    if (!radio) return;
    const week = radio.closest("[data-curriculum-week]");
    root.querySelectorAll("[data-curriculum-week]").forEach((section) => {
      const collapsed = section !== week;
      section.classList.toggle("eoschool-curriculum__week--collapsed", collapsed);
      const days = section.querySelector(".eoschool-curriculum__week-days");
      if (days) days.hidden = collapsed;
    });
  });

  root.addEventListener("click", async (ev) => {
    const toggle = ev.target.closest("[data-curriculum-section-toggle]");
    const collapse = ev.target.closest("[data-curriculum-day-collapse]");
    const print = ev.target.closest("[data-curriculum-week-print]");
    if (collapse) {
      const card = collapse.closest("[data-curriculum-day]");
      const body = card.querySelector(".eoschool-curriculum__day-body");
      body.hidden = !body.hidden;
      return;
    }
    if (print) {
      const week = print.closest("[data-curriculum-week]");
      const res = await api("/api/eoschool/curriculum/week-preview", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ week: Number(week.dataset.week), studentKey: student }),
      });
      if (res.data.blob) {
        const url = URL.createObjectURL(res.data.blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = `semana-${week.dataset.week}.pdf`;
        a.click();
        URL.revokeObjectURL(url);
      }
      return;
    }
    if (!toggle || !student) return;
    const section = toggle.closest("[data-curriculum-section]");
    const card = toggle.closest("[data-curriculum-day]");
    const sectionId = section.dataset.curriculumSection;
    const dayId = card.dataset.curriculumDay;
    const id = key(dayId, sectionId);
    const completed = !done.has(id);
    const res = await api("/api/eoschool/curriculum/progress/sections", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ studentKey: student, dayId, sectionId, completed }),
    });
    if (res.ok) {
      done = new Set(res.data.sectionsDone || []);
      paint(root, done);
    }
  });
});
