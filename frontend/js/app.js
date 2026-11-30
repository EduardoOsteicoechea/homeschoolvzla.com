import { apiSend } from "./lib/api.js";
import { currentSession, refreshAuthSession } from "./lib/auth.js";
import { showErrorModal, startErrorModal } from "./lib/error-modal.js";
import { isStudentRoute, routeStudentKey, studentPath } from "./lib/routes.js";

const LANDING = "/homeschoolvzla";

export async function firstStudentKey() {
  const res = await apiSend("/eoschool/curriculum/students");
  return res.status === 200 ? res.data.students?.[0]?.studentKey || "" : "";
}

async function redirectToStudent() {
  const first = await firstStudentKey();
  const semester = new URLSearchParams(location.search).get("semestre");
  location.replace(first ? studentPath(first, semester ? [semester] : undefined) : "/homeschoolvzla/app/gestionarestudiantes");
}

function bindLogout() {
  document.querySelectorAll("[data-logout]").forEach((button) => {
    button.addEventListener("click", async () => {
      await apiSend("/auth/logout", { method: "POST" });
      location.assign(LANDING);
    });
  });
}

function bindLogin() {
  const form = document.querySelector("[data-login]");
  if (!(form instanceof HTMLFormElement)) return;
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const fd = new FormData(form);
    const res = await apiSend("/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email: fd.get("email"), password: fd.get("password") }),
    });
    if (res.status === 200) {
      location.assign("/homeschoolvzla/app");
      return;
    }
    showErrorModal({ message: res.data.message || "No se pudo iniciar sesión.", requestId: res.requestId });
  });
}

export async function bootShell() {
  startErrorModal();
  bindLogout();
  bindLogin();
  const authed = await refreshAuthSession();
  document.querySelectorAll("[data-app-link], [data-logout]").forEach((el) => {
    el.hidden = !authed;
  });
  if (document.body.dataset.requireSession === "true" && !authed) {
    location.replace(LANDING);
    return false;
  }
  if (authed && document.body.dataset.page === "landing") {
    document.querySelector("[data-login]")?.setAttribute("hidden", "");
  }
  if (authed && isStudentRoute() && !routeStudentKey()) {
    await redirectToStudent();
    return false;
  }
  return Boolean(currentSession());
}

export const shellReady = bootShell();
