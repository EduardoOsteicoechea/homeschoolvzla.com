import { apiSend } from "./lib/api.js";
import { currentSession, refreshAuthSession } from "./lib/auth.js";
import { showErrorModal, startErrorModal } from "./lib/error-modal.js";
import { isStudentRoute, routeStudentKey, studentPath } from "./lib/routes.js";

const LANDING = "/";

export async function firstStudentKey() {
  const res = await apiSend("/eoschool/curriculum/students");
  return res.status === 200 ? res.data.students?.[0]?.studentKey || "" : "";
}

async function redirectToStudent() {
  const first = await firstStudentKey();
  const semester = new URLSearchParams(location.search).get("semestre");
  location.replace(first ? studentPath(first, semester ? [semester] : undefined) : "/app/gestionarestudiantes");
}

const MENU = [
  ["/", "home", "Inicio", false],
  ["/app", "dashboard", "App", true],
  ["/app/vistageneral", "school", "Clases", true],
  ["/app/progreso", "monitoring", "Progreso", true],
  ["/app/actividades", "draw", "Actividades", true],
  ["/app/portafolio", "folder_special", "Portafolio", true],
  ["/app/salidas", "hiking", "Salidas", true],
  ["/app/trabajosemestral", "assignment", "Trabajo semestral", true],
];

function mountSiteChrome() {
  if (document.querySelector("[data-site-rail]")) return;
  const rail = document.createElement("aside");
  rail.className = "site-rail";
  rail.dataset.siteRail = "";
  rail.setAttribute("aria-label", "Barra del sitio");
  const menuButton = document.createElement("button");
  menuButton.type = "button";
  menuButton.title = "Menú";
  menuButton.setAttribute("aria-label", "Abrir menú");
  menuButton.setAttribute("aria-expanded", "false");
  menuButton.dataset.siteMenu = "";
  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = "menu";
  menuButton.append(icon);
  const tools = document.createElement("div");
  tools.dataset.siteRailTools = "";
  rail.append(menuButton, tools);

  const modal = document.createElement("div");
  modal.className = "site-menu";
  modal.dataset.siteMenuModal = "";
  modal.hidden = true;
  const dialog = document.createElement("div");
  dialog.className = "site-menu__dialog";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.setAttribute("aria-label", "Menú");
  const head = document.createElement("div");
  head.className = "site-menu__head";
  const title = document.createElement("p");
  title.className = "site-menu__title";
  title.textContent = "Menú";
  const close = document.createElement("button");
  close.type = "button";
  close.title = "Cerrar";
  close.setAttribute("aria-label", "Cerrar");
  const closeIcon = document.createElement("span");
  closeIcon.className = "material-symbols-outlined";
  closeIcon.setAttribute("aria-hidden", "true");
  closeIcon.textContent = "close";
  close.append(closeIcon);
  head.append(title, close);
  const list = document.createElement("div");
  list.className = "site-menu__list";
  for (const [href, mark, label, needsAuth] of MENU) {
    const link = document.createElement("a");
    link.href = href;
    if (needsAuth) {
      link.dataset.appLink = "";
      link.hidden = true;
    }
    const markIcon = document.createElement("span");
    markIcon.className = "material-symbols-outlined";
    markIcon.setAttribute("aria-hidden", "true");
    markIcon.textContent = mark;
    link.append(markIcon, document.createTextNode(label));
    list.append(link);
  }
  const logout = document.createElement("button");
  logout.type = "button";
  logout.dataset.logout = "";
  logout.hidden = true;
  const outIcon = document.createElement("span");
  outIcon.className = "material-symbols-outlined";
  outIcon.setAttribute("aria-hidden", "true");
  outIcon.textContent = "logout";
  logout.append(outIcon, document.createTextNode("Salir"));
  list.append(logout);
  dialog.append(head, list);
  modal.append(dialog);

  const setOpen = (open) => {
    modal.hidden = !open;
    menuButton.setAttribute("aria-expanded", String(open));
    menuButton.setAttribute("aria-pressed", String(open));
  };
  menuButton.addEventListener("click", () => setOpen(modal.hidden));
  close.addEventListener("click", () => setOpen(false));
  modal.addEventListener("click", (event) => {
    if (event.target === modal) setOpen(false);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !modal.hidden) setOpen(false);
  });

  document.body.prepend(rail);
  document.body.append(modal);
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
      location.assign("/app");
      return;
    }
    showErrorModal({ message: res.data.message || "No se pudo iniciar sesión.", requestId: res.requestId });
  });
}

export async function bootShell() {
  startErrorModal();
  mountSiteChrome();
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
