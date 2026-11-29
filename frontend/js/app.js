const mustLog = false;

let csrfToken = "";

function log(...args) {
  if (mustLog) console.log(...args);
}

async function csrf() {
  if (csrfToken) return csrfToken;
  const res = await fetch("/api/auth/csrf", { credentials: "include" });
  const data = await res.json();
  csrfToken = data.csrf || "";
  return csrfToken;
}

async function api(path, options = {}) {
  const method = options.method || "GET";
  const headers = new Headers(options.headers || {});
  const unsafe = method !== "GET" && method !== "HEAD";
  if (unsafe) headers.set("X-CSRF-Token", await csrf());
  const res = await fetch(path, { ...options, method, headers, credentials: "include" });
  const requestId = res.headers.get("X-Request-ID") || "";
  let data = {};
  const type = res.headers.get("Content-Type") || "";
  if (type.includes("application/json")) data = await res.json();
  else if (type.includes("application/pdf")) data = { blob: await res.blob() };
  log(method, path, res.status, requestId);
  if (!res.ok && res.status !== 401) showError(data.message || "No se pudo completar la acción.", requestId);
  return { ok: res.ok, status: res.status, data, requestId };
}

function showError(message, requestId) {
  const modal = document.querySelector("[data-error-modal]");
  if (!modal) return;
  modal.querySelector("[data-error-message]").textContent = requestId ? `${message} ${requestId}` : message;
  modal.hidden = false;
}

document.querySelector("[data-error-close]")?.addEventListener("click", () => {
  document.querySelector("[data-error-modal]").hidden = true;
});

async function me() {
  return api("/api/auth/me");
}

function studentFromPath() {
  const parts = location.pathname.split("/").filter(Boolean);
  const app = parts.indexOf("app");
  const rest = app >= 0 ? parts.slice(app + 1) : parts;
  const head = rest[0] || "";
  if (head === "progreso" || head === "salidas" || head === "portafolio") return { student: rest[1] || "", semester: "" };
  if (head === "trabajosemestral") return { student: rest[1] || "", semester: rest[2] || "" };
  if (head === "actividades" && rest[1] === "editor") return { student: rest[2] || "", semester: "" };
  return { student: "", semester: "" };
}

async function boot() {
  const session = await me();
  const authed = session.ok;
  document.querySelectorAll("[data-app-link], [data-logout]").forEach((el) => {
    el.hidden = !authed;
  });
  if (document.body.dataset.requireSession === "true" && !authed) {
    location.replace("/homeschoolvzla");
    return;
  }
  if (authed && location.pathname === "/homeschoolvzla") {
    document.querySelector("[data-login]")?.setAttribute("hidden", "");
  }
  document.querySelector("[data-logout]")?.addEventListener("click", async () => {
    await api("/api/auth/logout", { method: "POST" });
    location.assign("/homeschoolvzla");
  });
  const form = document.querySelector("[data-login]");
  form?.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const fd = new FormData(form);
    const res = await api("/api/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email: fd.get("email"), password: fd.get("password") }),
    });
    if (res.ok) location.assign("/homeschoolvzla/app");
  });
  window.hs = { api, me, studentFromPath, showError };
}

boot();
