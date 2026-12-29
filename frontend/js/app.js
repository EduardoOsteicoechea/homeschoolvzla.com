import { attachAntibot, consumeAntibot } from "./lib/antibot.js";
import { apiSend } from "./lib/api.js";
import { authFailedOffline, currentSession, refreshAuthSession } from "./lib/auth.js";
import { absorbLegacyInk, hasHomework } from "./lib/homework-store.js";
import { startErrorModal } from "./lib/error-modal.js";
import { createChatTray } from "./lib/chat-tray.js";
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

function studentFromLastClass(path) {
  if (typeof path !== "string") return "";
  let student = "";
  if (path.startsWith("/app/clases/")) {
    student = path.slice("/app/clases/".length).split("/").filter(Boolean)[0] || "";
  } else if (path.startsWith("/app/v2/clases")) {
    try {
      student = new URL(path, location.origin).searchParams.get("studentKey") || "";
    } catch {
      student = "";
    }
  }
  try {
    return decodeURIComponent(student);
  } catch {
    return student;
  }
}

function v2ClasesHome(path) {
  const student = studentFromLastClass(path);
  return student ? `/app/v2/clases?studentKey=${encodeURIComponent(student)}` : "/app/v2/clases";
}

const FONT_KEY = "hs-font-px";
const THEME_KEY = "hs-theme";
const FONT_BASE = 16;
const FONT_MIN = 10;
const FONT_MAX = 40;
const FONT_STEP = 2;
const LIGHT_BG = "#f4f4f5";
const DARK_BG = "#0b0b0c";

function savedFont() {
  const raw = localStorage.getItem(FONT_KEY);
  if (raw == null || String(raw).trim() === "") return FONT_BASE;
  const size = Number(raw);
  if (!Number.isFinite(size) || size <= 0) return FONT_BASE;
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

function menuLink(href, mark, label, access) {
  const link = document.createElement("a");
  link.href = href;
  if (access === "admin") {
    link.dataset.adminOnly = "";
    link.hidden = true;
  } else if (access === "auth") {
    link.dataset.appLink = "";
    link.hidden = true;
  } else if (access === "open") {
    link.hidden = false;
  } else {
    link.dataset.roles = access;
    link.hidden = true;
  }
  const markIcon = document.createElement("span");
  markIcon.className = "material-symbols-outlined";
  markIcon.setAttribute("aria-hidden", "true");
  markIcon.textContent = mark;
  link.append(markIcon, document.createTextNode(label));
  return link;
}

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
  const scroll = document.createElement("div");
  scroll.className = "site-rail__scroll";
  const tools = document.createElement("div");
  tools.dataset.siteRailTools = "";
  scroll.append(menuButton, tools);
  mountEreportBug(scroll);
  const dock = document.createElement("div");
  dock.className = "site-rail__dock";
  dock.dataset.siteRailDock = "";
  dock.setAttribute("role", "group");
  dock.setAttribute("aria-label", "Clase");
  rail.append(scroll, dock);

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
  menuTools.append(theme, larger, smaller);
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
  const inicio = menuLink("/", "home", "Inicio", "open");
  const clases = menuLink("/app/v2/clases", "school", "Clases", "auth");
  clases.classList.add("button");
  list.append(
    inicio,
    clases,
    enter,
    chatButton(),
    menuLink("/app/salidas", "hiking", "Salidas", "auth"),
    menuLink("/app/trabajosemestral", "assignment", "Proyectos", "auth"),
    menuLink("/app/portafolio", "folder_special", "Portafolios", "auth"),
    menuLink("/app/progreso", "monitoring", "Progresos", "auth"),
    menuLink("/app/comparaciondeprogramas", "compare", "Programa", "auth"),
    menuLink("/app/perfil", "account_circle", "Perfil", "tutor coordinator"),
    menuLink("/app/gestionarestudiantes", "group", "Estudiantes", "tutor coordinator"),
    menuLink("/app/tutores", "supervisor_account", "Tutores", "coordinator"),
    menuLink("/app/gestionartutores", "person_add", "Usuarios", "admin"),
    menuLink("/app/preparacion", "edit_note", "Preparación", "admin"),
    menuLink("/app/v2/creador", "edit_note", "Creador", "auth"),
    menuLink("/app/v2/marketplace", "storefront", "Marketplace", "auth"),
    menuLink("/app/planes", "payments", "Planes", "admin"),
    menuLink("/app/xray", "biotech", "X-ray", "auth"),
    menuLink("/app/logic-noder", "account_tree", "Logic Noder", "auth"),
    menuLink("/app/clavesapi", "key", "Claves de API", "admin"),
    menuLink("/app/agentes", "smart_toy", "Agentes de IA", "admin"),
    logout,
  );
  dialog.append(head, list);
  modal.append(dialog);
  const undockChat = () => {
    modal.classList.remove("site-menu--dock");
    dialog.style.marginRight = "";
  };
  const chatTray = createChatTray(() => {
    chatTray.close();
    undockChat();
  });
  window.addEventListener("resize", () => {
    if (chatTray.isOpen()) chatTray.place(dialog);
  });

  function chatButton() {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.appLink = "";
    button.hidden = true;
    const markIcon = document.createElement("span");
    markIcon.className = "material-symbols-outlined";
    markIcon.setAttribute("aria-hidden", "true");
    markIcon.textContent = "mic";
    button.append(markIcon, document.createTextNode("Chat"));
    button.addEventListener("click", () => {
      if (!currentSession()) return;
      chatTray.open();
      modal.classList.add("site-menu--dock");
      chatTray.place(dialog);
    });
    return button;
  }

  const setOpen = (open) => {
    modal.hidden = !open;
    menuButton.setAttribute("aria-expanded", String(open));
    menuButton.setAttribute("aria-pressed", String(open));
    if (!open) {
      chatTray.close();
      undockChat();
    }
  };
  menuButton.addEventListener("click", () => setOpen(modal.hidden));
  close.addEventListener("click", () => setOpen(false));
  document.addEventListener("pointerdown", (event) => {
    if (modal.hidden) return;
    const target = event.target;
    if (!(target instanceof Node)) return;
    if (modal.contains(target) || menuButton.contains(target) || chatTray.tray.contains(target)) return;
    if (
      document.body.dataset.page === "v2-clases"
      && window.matchMedia("(max-width: 47.999rem), ((orientation: landscape) and (max-height: 39.999rem) and (hover: none) and (pointer: coarse))").matches
      && target.closest(".homework-phone-trays, [data-site-rail]")
    ) return;
    setOpen(false);
  });
  modal.addEventListener("click", (event) => {
    if (event.target === modal) setOpen(false);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !modal.hidden) setOpen(false);
  });

  document.body.prepend(rail);
  document.body.append(modal, chatTray.tray);
}

function loadScript(src) {
  const found = document.querySelector(`script[src="${src}"]`);
  if (found) return Promise.resolve();
  return new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = src;
    script.async = true;
    script.onload = () => resolve();
    script.onerror = () => reject(new Error("ereport"));
    document.head.append(script);
  });
}

async function mountEreportBug(scroll) {
  let response;
  try {
    response = await fetch("/api/ereport/embed", {
      credentials: "include",
      headers: { Accept: "application/json" },
    });
  } catch {
    return;
  }
  if (!response.ok) return;
  let data;
  try {
    data = await response.json();
  } catch {
    return;
  }
  if (!data?.enabled || !data.token || !data.orgId || !data.reportId) return;
  const base = String(data.baseUrl || "https://eduardoos.com").replace(/\/$/, "");
  try {
    await loadScript(`${base}/ereport/embed.js`);
  } catch {
    return;
  }
  if (!window.EduardoOSEreport?.mount) return;
  const slot = document.createElement("div");
  slot.dataset.ereportBug = "";
  scroll.insertBefore(slot, scroll.firstChild);
  try {
    window.EduardoOSEreport.mount({
      token: data.token,
      orgId: data.orgId,
      reportId: data.reportId,
      sectionId: data.sectionId || "",
      groupId: data.groupId || "",
      menuSelector: "[data-ereport-bug]",
      ariaLabel: "Reportar un problema",
      ui: { mode: "bug-icon-only", showConfigure: false },
      baseUrl: base,
    });
  } catch {
    slot.remove();
  }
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
    form.querySelector("[data-login-note]")?.remove();
    const fd = new FormData(form);
    loginNote(form, "Entrando…");
    let res;
    try {
      res = await apiSend("/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: fd.get("email"), password: fd.get("password") }),
      });
    } catch {
      loginNote(form, "No se pudo entrar. Intenta de nuevo.");
      return;
    }
    if (res.status === 200) {
      consumeAntibot(button);
      const next = res.data?.lastClass;
      location.assign(v2ClasesHome(next));
      return;
    }
    loginNote(form, "Revisa el usuario y la contraseña.");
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
  const role = currentSession()?.role || "";
  document.querySelectorAll("[data-admin-only]").forEach((el) => {
    el.hidden = role !== "admin";
  });
  document.querySelectorAll("[data-roles]").forEach((el) => {
    el.hidden = !authed || !el.dataset.roles.split(/\s+/).includes(role);
  });
  let offlineSheet = false;
  if (document.body.dataset.requireSession === "true" && !authed) {
    offlineSheet = await offlineHomeworkReady();
    if (!offlineSheet) {
      location.replace(LOGIN);
      return false;
    }
  }
  if (authed && (location.pathname === "/app/clases" || location.pathname.startsWith("/app/clases/") || location.pathname === "/app/actividades" || location.pathname.startsWith("/app/actividades/"))) {
    location.replace(v2ClasesHome(currentSession()?.lastClass));
    return false;
  }
  if (authed && isStudentRoute() && !routeStudentKey()) {
    const saved = currentSession()?.lastClass;
    if (typeof saved === "string" && (saved.startsWith("/app/clases/") || saved.startsWith("/app/v2/clases")) && saved !== location.pathname) {
      location.replace(v2ClasesHome(saved));
      return false;
    }
    await redirectToStudent();
    return false;
  }
  return Boolean(currentSession()) || offlineSheet;
}

export const shellReady = bootShell();
