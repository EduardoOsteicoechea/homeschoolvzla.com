function start(fn) {
  const tick = () => (window.hs ? fn(window.hs) : setTimeout(tick, 30));
  tick();
}

start(async ({ api }) => {
  const create = document.querySelector("[data-student-create]");
  create?.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const fd = new FormData(create);
    const res = await api("/api/eoschool/curriculum/students", { method: "POST", body: fd });
    if (res.ok) location.assign("/homeschoolvzla/app/gestionarestudiantes");
  });

  const list = document.querySelector("[data-student-list]");
  if (list) {
    const res = await api("/api/eoschool/curriculum/students");
    list.innerHTML = (res.data.students || []).map((student) =>
      `<div class="item-row"><a class="item-title" href="/homeschoolvzla/app/progreso/${student.studentKey}">${student.displayName}</a><span class="item-meta">${student.grade}</span><button type="button" data-delete="${student.studentKey}">Eliminar</button></div>`
    ).join("");
    list.addEventListener("click", async (ev) => {
      const button = ev.target.closest("[data-delete]");
      if (!button) return;
      const res = await api(`/api/eoschool/curriculum/students/${button.dataset.delete}`, { method: "DELETE" });
      if (res.ok) location.reload();
    });
  }

  const register = document.querySelector("[data-register-user]");
  register?.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const fd = new FormData(register);
    const res = await api("/api/auth/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email: fd.get("email"), password: fd.get("password") }),
    });
    if (res.ok) location.reload();
  });

  const users = document.querySelector("[data-user-list]");
  if (users) {
    const res = await api("/api/eoschool/curriculum/tutors");
    if (res.status === 403) {
      register?.setAttribute("hidden", "");
      users.innerHTML = '<p class="lede">Solo el admin crea cuentas.</p>';
      return;
    }
    users.innerHTML = (res.data.tutors || []).map((tutor) =>
      `<form class="item-row" data-assign="${tutor.id}"><span class="item-title">${tutor.email}</span><input name="students" aria-label="Estudiantes" value="${(tutor.studentKeys || []).join(" ")}"><button type="submit">Asignar</button></form>`
    ).join("");
    users.addEventListener("submit", async (ev) => {
      const form = ev.target.closest("[data-assign]");
      if (!form) return;
      ev.preventDefault();
      const keys = new FormData(form).get("students").split(/\s+/).filter(Boolean);
      await api(`/api/eoschool/curriculum/tutors/${form.dataset.assign}/students`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ studentKeys: keys }),
      });
    });
  }
});
