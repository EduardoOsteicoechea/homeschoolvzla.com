import { shellReady } from "/js/app.js";
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin } from "/js/lib/auth.js";
import { showErrorModal } from "/js/lib/error-modal.js";

const form = document.querySelector("[data-register]");

if ((await shellReady) && form instanceof HTMLFormElement && isPlatformAdmin()) {
  form.hidden = false;
  const role = form.querySelector("select[name='role']");
  const studentPick = form.querySelector("[data-student-pick]");
  const studentKey = form.querySelector("select[name='studentKey']");
  const syncRole = () => {
    const student = role instanceof HTMLSelectElement && role.value === "student";
    if (studentPick instanceof HTMLElement) studentPick.hidden = !student;
    if (studentKey instanceof HTMLSelectElement) {
      studentKey.required = student;
      studentKey.disabled = !student;
    }
  };
  role?.addEventListener("change", syncRole);
  const loaded = await apiSend("/eoschool/curriculum/students");
  if (studentKey instanceof HTMLSelectElement && loaded.status === 200) {
    for (const student of loaded.data.students || []) {
      const option = document.createElement("option");
      option.value = student.studentKey;
      option.textContent = student.displayName || student.studentKey;
      studentKey.append(option);
    }
  }
  syncRole();
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const fd = new FormData(form);
    const chosen = String(fd.get("role") || "");
    if (chosen === "student" && !String(fd.get("studentKey") || "")) {
      showErrorModal({ message: "Registra un niño antes de crear la cuenta del estudiante.", local: true });
      return;
    }
    const res = await apiSend("/auth/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        email: fd.get("email"),
        username: fd.get("username"),
        password: fd.get("password"),
        role: chosen,
        studentKey: chosen === "student" ? fd.get("studentKey") : "",
      }),
    });
    if (res.status === 409) {
      showErrorModal({ message: "Ese correo o usuario ya tiene cuenta.", local: true });
      return;
    }
    if (res.status !== 201) return;
    location.reload();
  });
}
