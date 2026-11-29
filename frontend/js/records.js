function start(fn) {
  const tick = () => (window.hs ? fn(window.hs) : setTimeout(tick, 30));
  tick();
}

start(async ({ api, studentFromPath }) => {
  let { student, semester } = studentFromPath();
  if (!student && document.querySelector("[data-progress], [data-portfolio], [data-semester], [data-outing], [data-activity]")) {
    const res = await api("/api/eoschool/curriculum/students");
    const first = (res.data.students || [])[0];
    if (!first) return;
    const path = location.pathname.replace(/\/$/, "");
    if (path.endsWith("/progreso")) location.replace(`/homeschoolvzla/app/progreso/${first.studentKey}`);
    if (path.endsWith("/salidas")) location.replace(`/homeschoolvzla/app/salidas/${first.studentKey}`);
    if (path.endsWith("/trabajosemestral")) location.replace(`/homeschoolvzla/app/trabajosemestral/${first.studentKey}/1`);
    if (path.endsWith("/editor")) location.replace(`/homeschoolvzla/app/actividades/editor/${first.studentKey}`);
    if (path.endsWith("/portafolio")) student = first.studentKey;
  }
  if (!student) return;
  const progress = await api(`/api/eoschool/curriculum/progress?studentKey=${encodeURIComponent(student)}`);
  const data = progress.data || {};

  const host = document.querySelector("[data-progress]");
  if (host) {
    const done = data.sectionsDone || [];
    host.innerHTML = `<p class="lede">${done.length} materias completadas.</p><ul class="item-list">${done.map((id) => `<li class="item-row"><span class="item-title">${id}</span></li>`).join("")}</ul>`;
  }

  const portfolio = document.querySelector("[data-portfolio]");
  if (portfolio) {
    const photos = data.activityPhotos || [];
    portfolio.innerHTML = `<p class="lede">${(data.student && data.student.displayName) || student}</p><div class="product-dash__grid">${photos.map((src) => `<img src="${src}" alt="" width="100" height="100">`).join("")}</div>`;
  }

  const semesterForm = document.querySelector("[data-semester]");
  if (semesterForm) {
    const n = Number(semester || "1");
    const current = (data.semesterWorks || []).find((work) => work.semester === n);
    if (current) semesterForm.driveUrl.value = current.driveUrl || "";
    semesterForm.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const works = data.semesterWorks || [];
      const next = works.filter((work) => work.semester !== n);
      next.push({ semester: n, driveUrl: new FormData(semesterForm).get("driveUrl") });
      await api("/api/eoschool/curriculum/semester-works", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ studentKey: student, works: next }),
      });
    });
  }

  const outingForm = document.querySelector("[data-outing]");
  const outingList = document.querySelector("[data-outing-list]");
  if (outingForm && outingList) {
    const draw = () => {
      outingList.innerHTML = (data.outings || []).map((outing) =>
        `<div class="item-row"><span class="item-title">${outing.place}</span><span class="item-meta">${outing.date}</span></div>`
      ).join("");
    };
    draw();
    outingForm.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const fd = new FormData(outingForm);
      const outings = data.outings || [];
      outings.push({ date: fd.get("date"), place: fd.get("place"), objective: fd.get("objective"), semester: 1, subject: "", notes: "" });
      const res = await api("/api/eoschool/curriculum/outings", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ studentKey: student, year: String(new Date().getFullYear()), outings }),
      });
      if (res.ok) {
        data.outings = res.data.outings || outings;
        draw();
        outingForm.reset();
      }
    });
  }

  const activity = document.querySelector("[data-activity]");
  activity?.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const fd = new FormData(activity);
    fd.set("studentKey", student);
    if (fd.get("photo") && fd.get("photo").size) {
      await api("/api/eoschool/curriculum/activities/photo", { method: "POST", body: fd });
    }
  });
});
