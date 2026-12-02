import { attachAntibot, consumeAntibot } from "./lib/antibot.js";
import { apiSend } from "./lib/api.js";
import { authFailedOffline, currentSession, refreshAuthSession } from "./lib/auth.js";
import { absorbLegacyInk, hasHomework } from "./lib/homework-store.js";
import { startErrorModal } from "./lib/error-modal.js";
import { isStudentRoute, routeStudentKey, studentPath } from "./lib/routes.js";

const LANDING = "/";
const LOGIN = "/entrar";

export async function firstStudentKey() {
  const res = await apiSend("/eoschool/curriculum/students");
  return res.status === 200 ? res.data.students?.[0]?.studentKey || "" : "";
}

async function redirectToStudent() {
  const first = await firstStudentKey();
  const semester = new URLSearchParams(location.search).get("semestre");
  location.replace(first ? studentPath(first, semester ? [semester] : undefined) : "/app/gestionarestudiantes");
}

const FONT_KEY = "hs-font-px";
const THEME_KEY = "hs-theme";
const FONT_BASE = 16;
const FONT_MIN = 12;
const FONT_MAX = 24;
const FONT_STEP = 2;
const LIGHT_BG = "#f4f4f5";
const DARK_BG = "#0b0b0c";

function savedFont() {
  const size = Number(localStorage.getItem(FONT_KEY));
  if (!Number.isFinite(size)) return FONT_BASE;
  return Math.min(FONT_MAX, Math.max(FONT_MIN, size));
}

function applyFont(size) {
  const next = Math.round(Math.min(FONT_MAX, Math.max(FONT_MIN, size)));
  document.documentElement.style.fontSize = `${next}px`;
  localStorage.setItem(FONT_KEY, String(next));
  return next;
}

function savedTheme() {
  return localStorage.getItem(THEME_KEY) === "dark" ? "dark" : "light";
}

function applyTheme(mode) {
  const root = document.documentElement;
  const dark = mode === "dark";
  if (dark) root.dataset.theme = "dark";
  else delete root.dataset.theme;
  root.style.colorScheme = dark ? "dark" : "light";
  root.style.backgroundColor = dark ? DARK_BG : LIGHT_BG;
  if (dark) localStorage.setItem(THEME_KEY, "dark");
  else localStorage.removeItem(THEME_KEY);
  root.dispatchEvent(new Event("hs-theme"));
}

function iconButton(label, name) {
  const button = document.createElement("button");
  button.type = "button";
  button.title = label;
  button.setAttribute("aria-label", label);
  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = name;
  button.append(icon);
  return button;
}

const MENU = [
  ["/", "home", "Inicio", false],
  ["/app", "dashboard", "App", true],
  ["/app/clases", "school", "Clases", true],
  ["/app/comparaciondeprogramas", "compare", "Comparación de programas", true],
  ["/app/progreso", "monitoring", "Progreso", true],
  ["/app/portafolio", "folder_special", "Portafolio", true],
  ["/app/salidas", "hiking", "Salidas", true],
  ["/app/trabajosemestral", "assignment", "Trabajo semestral", true],
  ["/app/perfil", "account_circle", "Perfil", true],
];

function mountSiteChrome() {
  if (document.querySelector("[data-site-rail]")) return;
  const rail = document.createElement("aside");
  rail.className = "site-rail";
  rail.dataset.siteRail = "";
  rail.setAttribute("aria-label", "Barra del sitio");
  const menuButton = document.createElement("button");
  menuButton.type = "button";
  menuButton.title = "Abrir";
  menuButton.setAttribute("aria-label", "Abrir");
  menuButton.setAttribute("aria-expanded", "false");
  menuButton.dataset.siteMenu = "";
  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = "menu";
  menuButton.append(icon);
  const tools = document.createElement("div");
  tools.dataset.siteRailTools = "";
  const hideRailButton = document.createElement("button");
  hideRailButton.type = "button";
  hideRailButton.dataset.railHide = "";
  hideRailButton.title = "Ocultar barra";
  hideRailButton.setAttribute("aria-label", "Ocultar barra");
  const hideIcon = document.createElement("span");
  hideIcon.className = "material-symbols-outlined";
  hideIcon.setAttribute("aria-hidden", "true");
  hideIcon.textContent = "left_panel_close";
  hideRailButton.append(hideIcon);
  rail.append(menuButton, tools, hideRailButton);

  const modal = document.createElement("div");
  modal.className = "site-menu";
  modal.dataset.siteMenuModal = "";
  modal.hidden = true;
  const dialog = document.createElement("div");
  dialog.className = "site-menu__dialog";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.setAttribute("aria-label", "Sitio");
  const head = document.createElement("div");
  head.className = "site-menu__head";
  const menuTools = document.createElement("div");
  menuTools.className = "site-menu__tools";
  applyFont(savedFont());
  applyTheme(savedTheme());
  const smaller = iconButton("Reducir texto", "text_decrease");
  const larger = iconButton("Aumentar texto", "text_increase");
  const theme = iconButton("Cambiar tema", "contrast");
  const paintChrome = () => {
    const size = savedFont();
    smaller.disabled = size <= FONT_MIN + 0.001;
    larger.disabled = size >= FONT_MAX - 0.001;
    theme.setAttribute("aria-pressed", String(document.documentElement.dataset.theme === "dark"));
  };
  smaller.addEventListener("click", () => {
    applyFont(savedFont() - FONT_STEP);
    paintChrome();
  });
  larger.addEventListener("click", () => {
    applyFont(savedFont() + FONT_STEP);
    paintChrome();
  });
  theme.addEventListener("click", () => {
    applyTheme(document.documentElement.dataset.theme === "dark" ? "light" : "dark");
    paintChrome();
  });
  paintChrome();
  menuTools.append(smaller, larger, theme);
  const close = document.createElement("button");
  close.type = "button";
  close.title = "Cerrar";
  close.setAttribute("aria-label", "Cerrar");
  const closeIcon = document.createElement("span");
  closeIcon.className = "material-symbols-outlined";
  closeIcon.setAttribute("aria-hidden", "true");
  closeIcon.textContent = "close";
  close.append(closeIcon);
  head.append(menuTools, close);
  const list = document.createElement("div");
  list.className = "site-menu__list";
  const enter = document.createElement("a");
  enter.href = LOGIN;
  enter.className = "button";
  enter.dataset.guestOnly = "";
  const enterIcon = document.createElement("span");
  enterIcon.className = "material-symbols-outlined";
  enterIcon.setAttribute("aria-hidden", "true");
  enterIcon.textContent = "login";
  enter.append(enterIcon, document.createTextNode("Entrar"));
  const logout = document.createElement("button");
  logout.type = "button";
  logout.dataset.logout = "";
  logout.hidden = true;
  const outIcon = document.createElement("span");
  outIcon.className = "material-symbols-outlined";
  outIcon.setAttribute("aria-hidden", "true");
  outIcon.textContent = "logout";
  logout.append(outIcon, document.createTextNode("Salir"));
  list.append(enter, logout);
  const users = document.createElement("a");
  users.href = "/app/gestionartutores";
  users.dataset.adminOnly = "";
  users.hidden = true;
  const usersIcon = document.createElement("span");
  usersIcon.className = "material-symbols-outlined";
  usersIcon.setAttribute("aria-hidden", "true");
  usersIcon.textContent = "person_add";
  users.append(usersIcon, document.createTextNode("Usuarios"));
  const keys = document.createElement("a");
  keys.href = "/app/clavesapi";
  keys.dataset.adminOnly = "";
  keys.hidden = true;
  const keysIcon = document.createElement("span");
  keysIcon.className = "material-symbols-outlined";
  keysIcon.setAttribute("aria-hidden", "true");
  keysIcon.textContent = "key";
  keys.append(keysIcon, document.createTextNode("Claves API"));
  list.append(users, keys);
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

  const railExit = document.createElement("div");
  railExit.className = "rail-exit";
  railExit.hidden = true;
  const showRailButton = document.createElement("button");
  showRailButton.type = "button";
  showRailButton.dataset.railShow = "";
  showRailButton.title = "Mostrar barra";
  showRailButton.setAttribute("aria-label", "Mostrar barra");
  const showIcon = document.createElement("span");
  showIcon.className = "material-symbols-outlined";
  showIcon.setAttribute("aria-hidden", "true");
  showIcon.textContent = "left_panel_open";
  showRailButton.append(showIcon);
  const restoreButton = document.createElement("button");
  restoreButton.type = "button";
  restoreButton.dataset.railRestore = "";
  restoreButton.title = "Salir";
  restoreButton.setAttribute("aria-label", "Salir de pantalla completa y mostrar la barra");
  const restoreIcon = document.createElement("span");
  restoreIcon.className = "material-symbols-outlined";
  restoreIcon.setAttribute("aria-hidden", "true");
  restoreIcon.textContent = "close";
  restoreButton.append(restoreIcon);
  railExit.append(showRailButton, restoreButton);
  const paintRailChrome = () => {
    const hidden = document.documentElement.dataset.rail === "off";
    const full = Boolean(document.fullscreenElement);
    railExit.hidden = !hidden;
    showRailButton.hidden = !hidden || full;
  };
  const showRail = () => {
    delete document.documentElement.dataset.rail;
    paintRailChrome();
  };
  hideRailButton.addEventListener("click", () => {
    document.documentElement.dataset.rail = "off";
    setOpen(false);
    paintRailChrome();
  });
  showRailButton.addEventListener("click", showRail);
  restoreButton.addEventListener("click", () => {
    showRail();
    if (document.fullscreenElement) void document.exitFullscreen();
  });
  document.addEventListener("fullscreenchange", paintRailChrome);

  document.body.prepend(rail);
  document.body.append(modal, railExit);
}

function bindLogout() {
  document.querySelectorAll("[data-logout]").forEach((button) => {
    button.addEventListener("click", async () => {
      await apiSend("/auth/logout", { method: "POST" });
      location.assign(LANDING);
    });
  });
}

function loginNote(form, text) {
  let note = form.querySelector("[data-login-note]");
  if (!(note instanceof HTMLElement)) {
    note = document.createElement("p");
    note.className = "item-meta";
    note.dataset.loginNote = "";
    form.append(note);
  }
  note.textContent = text;
}

function bindLogin() {
  const form = document.querySelector("[data-login]");
  if (!(form instanceof HTMLFormElement)) return;
  const button = form.querySelector("button[type='submit']");
  if (button instanceof HTMLButtonElement) attachAntibot(button);
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (!(button instanceof HTMLButtonElement) || button.disabled) return;
    consumeAntibot(button);
    form.querySelector("[data-login-note]")?.remove();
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
    loginNote(form, "Revisa el correo y la contraseña.");
    form.querySelector("input[name='password']")?.focus();
  });
  const forgot = document.querySelector("[data-forgot-password]");
  forgot?.addEventListener("click", (event) => {
    event.preventDefault();
    const emailInput = form.querySelector("input[name='email']");
    const email = emailInput instanceof HTMLInputElement ? emailInput.value.trim() : "";
    if (!email.includes("@") || /\s/.test(email)) {
      loginNote(form, "Escribe el correo para recuperar la contraseña.");
      if (emailInput instanceof HTMLInputElement) emailInput.focus();
      return;
    }
    const text = `Olvidé mi contraseña. Correo: ${email}`;
    location.assign(`https://wa.me/584147281033?text=${encodeURIComponent(text)}`);
  });
}

function registerShellWorker() {
  if (!("serviceWorker" in navigator)) return;
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch(() => {});
  });
}

async function offlineHomeworkReady() {
  if (!authFailedOffline()) return false;
  const page = document.body.dataset.page;
  if (page !== "clases" && page !== "actividades-editor") return false;
  const parts = location.pathname.split("/").filter(Boolean).map((part) => {
    try { return decodeURIComponent(part); } catch { return part; }
  });
  const at = parts.indexOf("clases");
  if (at < 0) return false;
  const student = parts[at + 1] || "";
  const day = Number(parts[at + 4]);
  const section = parts[at + 5] || "";
  if (!student || !(day > 0) || !section) return false;
  try {
    await absorbLegacyInk();
    return await hasHomework(student, day, section);
  } catch {
    return false;
  }
}

export async function bootShell() {
  registerShellWorker();
  startErrorModal();
  mountSiteChrome();
  bindLogout();
  bindLogin();
  const authed = await refreshAuthSession();
  document.querySelectorAll("[data-app-link], [data-logout]").forEach((el) => {
    el.hidden = !authed;
  });
  document.querySelectorAll("[data-guest-only]").forEach((el) => {
    el.hidden = authed;
  });
  document.querySelectorAll("[data-admin-only]").forEach((el) => {
    el.hidden = currentSession()?.role !== "admin";
  });
  let offlineSheet = false;
  if (document.body.dataset.requireSession === "true" && !authed) {
    offlineSheet = await offlineHomeworkReady();
    if (!offlineSheet) {
      location.replace(LOGIN);
      return false;
    }
  }
  if (authed && isStudentRoute() && !routeStudentKey()) {
    await redirectToStudent();
    return false;
  }
  return Boolean(currentSession()) || offlineSheet;
}

export const shellReady = bootShell();
