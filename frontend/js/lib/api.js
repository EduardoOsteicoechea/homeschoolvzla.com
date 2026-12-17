import { mustLog, sessionLog } from "./dev-log.js";

const DEFAULT_TIMEOUT_MS = 60000;
const LOGIN_PATH = "/entrar";
let csrfToken = "";
let sessionLost = false;

// A refresh that the server rejects means the session is gone; offline (status 0) keeps the page.
function leaveForLogin(status) {
  if (sessionLost || status !== 401) return;
  if (document.body?.dataset.requireSession !== "true") return;
  sessionLost = true;
  sessionLog("session-lost", { status });
  location.replace(LOGIN_PATH);
}

export function apiUrl(path) {
  const normalized = path.startsWith("/") ? path : `/${path}`;
  return normalized.startsWith("/api/") ? normalized : `/api${normalized}`;
}

function isUnsafe(method) {
  return method !== "GET" && method !== "HEAD" && method !== "OPTIONS";
}

function isAuthPath(path) {
  return apiUrl(path).startsWith("/api/auth/");
}

async function parseJSON(response) {
  const text = await response.text();
  if (!text) return {};
  try {
    return JSON.parse(text);
  } catch {
    return { error: "internal_error", message: "La respuesta del servidor no es válida." };
  }
}

export async function getCsrf(signal) {
  const response = await fetch("/api/auth/csrf", { credentials: "include", headers: { Accept: "application/json" }, signal });
  const data = await parseJSON(response);
  csrfToken = typeof data.csrf === "string" ? data.csrf : "";
  return csrfToken;
}

export function resetCsrfMemory() {
  csrfToken = "";
}

let refreshing = null;

// One refresh at a time: the server revokes the session when a rotated refresh cookie is reused later.
export function refreshSession() {
  if (!refreshing) {
    refreshing = (async () => {
      const res = await apiSend("/auth/refresh", { method: "POST" }, { skipAuthRetry: true });
      sessionLog("refresh", { status: res.status, requestId: res.requestId });
      return res.status === 409 ? { ...res, status: 200 } : res;
    })().finally(() => {
      refreshing = null;
    });
  }
  return refreshing;
}

export async function getMe() {
  const first = await apiSend("/auth/me", {}, { skipAuthRetry: true });
  if (first.status !== 401) return first;
  const refreshed = await refreshSession();
  if (refreshed.status !== 200) return first;
  return apiSend("/auth/me", {}, { skipAuthRetry: true });
}

function wait(ms) {
  return new Promise((resolve) => { window.setTimeout(resolve, ms); });
}

function canRetry(status) {
  return status === 0 || status === 502 || status === 503 || status === 504;
}

async function apiSendOnce(path, init, opts) {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  const method = (init.method || "GET").toUpperCase();
  const keepalive = Boolean(opts.keepalive);
  const controller = keepalive ? null : new AbortController();
  const outer = opts.signal || init.signal;
  if (controller && outer) outer.addEventListener("abort", () => controller.abort(), { once: true });
  let timedOut = false;
  const timer = controller ? window.setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, opts.timeoutMs ?? DEFAULT_TIMEOUT_MS) : 0;
  try {
    if (isUnsafe(method)) {
      await getCsrf(controller ? controller.signal : undefined);
      if (csrfToken) headers.set("X-CSRF-Token", csrfToken);
    }
    const response = await fetch(apiUrl(path), {
      ...init,
      method,
      headers,
      credentials: "include",
      keepalive,
      signal: controller ? controller.signal : undefined,
    });
    const data = await parseJSON(response);
    const requestId = response.headers.get("X-Request-ID") || data.request_id || "";
    if (!data.request_id && requestId) data.request_id = requestId;
    if (mustLog) console.log("[api]", { method, path, status: response.status, requestId, error: data.error });
    if (response.status === 401 && !opts.skipAuthRetry && !isAuthPath(path)) {
      const refreshed = await refreshSession();
      if (refreshed.status === 200) return apiSend(path, init, { ...opts, skipAuthRetry: true, report: false });
      leaveForLogin(refreshed.status);
    }
    return { status: response.status, data, requestId };
  } catch (err) {
    if (outer?.aborted) {
      return { status: 0, data: { error: "aborted" }, requestId: "" };
    }
    const error = timedOut ? "timeout" : "network";
    if (mustLog) console.log("[api]", { method, path, status: 0, error });
    return { status: 0, data: { error }, requestId: "" };
  } finally {
    window.clearTimeout(timer);
  }
}

function reportClientFailure(path, result) {
  const target = apiUrl(path);
  if (target === "/api/client-event") return;
  const error = typeof result.data?.error === "string" ? result.data.error.slice(0, 40) : "failed";
  void apiSend("/client-event", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path: target, status: result.status, error }),
  }, { retries: 0, report: false, skipAuthRetry: true }).catch(() => {});
}

export async function apiSend(path, init = {}, opts = {}) {
  const method = (init.method || "GET").toUpperCase();
  const extra = Number.isInteger(opts.retries) ? opts.retries : (method === "GET" || method === "HEAD" ? 2 : 1);
  let last = { status: 0, data: { error: "network" }, requestId: "" };
  for (let attempt = 0; attempt <= extra; attempt += 1) {
    last = await apiSendOnce(path, init, opts);
    if (!canRetry(last.status) || last.data?.error === "aborted" || attempt === extra) break;
    await wait(300 * (attempt + 1));
  }
  if (opts.report !== false && (last.status === 0 || last.status >= 500) && last.data?.error !== "aborted") {
    reportClientFailure(path, last);
  }
  return last;
}

export function sendKeepalive(path, body) {
  if (!csrfToken) return;
  void fetch(apiUrl(path), {
    method: "PUT",
    headers: {
      Accept: "application/json",
      "Content-Type": "application/json",
      "X-CSRF-Token": csrfToken,
    },
    body,
    credentials: "include",
    keepalive: true,
  });
}

export const apiRequest = apiSend;

export async function apiBinary(path, init = {}, opts = {}) {
  const headers = new Headers(init.headers);
  const method = (init.method || "GET").toUpperCase();
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), opts.timeoutMs ?? 60000);
  try {
    if (isUnsafe(method)) {
      await getCsrf(controller.signal);
      if (csrfToken) headers.set("X-CSRF-Token", csrfToken);
    }
    const response = await fetch(apiUrl(path), {
      ...init,
      method,
      headers,
      credentials: "include",
      signal: controller.signal,
    });
    const requestId = response.headers.get("X-Request-ID") || "";
    if (response.status === 401 && !opts.skipAuthRetry && !isAuthPath(path)) {
      const refreshed = await refreshSession();
      if (refreshed.status === 200) return apiBinary(path, init, { ...opts, skipAuthRetry: true });
    }
    const type = response.headers.get("Content-Type") || "";
    if (type.includes("json") || !response.ok) {
      let data = {};
      try {
        data = await response.json();
      } catch {
        data = {};
      }
      if (!data.request_id && requestId) data.request_id = requestId;
      return { status: response.status, data, requestId, blob: null, filename: "" };
    }
    const blob = await response.blob();
    const match = /filename="([^"]+)"/.exec(response.headers.get("Content-Disposition") || "");
    return { status: response.status, data: {}, requestId, blob, filename: match ? match[1] : "" };
  } catch {
    return {
      status: 0,
      data: { error: controller.signal.aborted ? "timeout" : "network" },
      requestId: "",
      blob: null,
      filename: "",
    };
  } finally {
    window.clearTimeout(timer);
  }
}

export async function apiGet(path) {
  const { status, data } = await apiSend(path);
  if (status < 200 || status >= 300) {
    throw new Error(data.message || `La solicitud falló con HTTP ${status}`);
  }
  return data;
}

export async function uploadFileWithProgress(path, file, opts = {}) {
  const { field = "file", fields, onProgress } = opts;
  const body = new FormData();
  body.append(field, file);
  if (fields) {
    for (const [key, value] of Object.entries(fields)) {
      if (value !== "") body.append(key, value);
    }
  }
  const send = async () => {
    await getCsrf();
    return new Promise((resolve) => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", apiUrl(path), true);
      xhr.withCredentials = true;
      xhr.setRequestHeader("Accept", "application/json");
      if (csrfToken) xhr.setRequestHeader("X-CSRF-Token", csrfToken);
      xhr.timeout = 120000;
      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable && onProgress) {
          const percent = event.total > 0 ? Math.round((event.loaded / event.total) * 100) : 0;
          onProgress({ loaded: event.loaded, total: event.total, percent });
        }
      };
      xhr.onload = () => {
        const requestId = xhr.getResponseHeader("X-Request-ID") || "";
        let data = {};
        if (xhr.responseText) {
          try {
            data = JSON.parse(xhr.responseText);
          } catch {
            data = { error: "internal_error", message: "La respuesta del servidor no es válida." };
          }
        } else if (xhr.status === 413) {
          data = { error: "payload_too_large", message: "El archivo supera el límite del servidor." };
        }
        if (!data.request_id && requestId) data.request_id = requestId;
        resolve({ status: xhr.status, data, requestId });
      };
      const fail = (message) => () => resolve({ status: 0, data: { error: "internal_error", message }, requestId: "" });
      xhr.onerror = fail("No se pudo conectar con el servidor.");
      xhr.ontimeout = fail("La subida tardó demasiado.");
      xhr.onabort = fail("La subida se canceló.");
      xhr.send(body);
    });
  };
  let first = await send();
  if (first.status === 0 || first.status === 502 || first.status === 503 || first.status === 504) first = await send();
  if (first.status !== 401) return first;
  const refreshed = await refreshSession();
  if (refreshed.status === 200) return send();
  leaveForLogin(refreshed.status);
  return first;
}
