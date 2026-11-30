import { mustLog, sessionLog } from "./dev-log.js";

const DEFAULT_TIMEOUT_MS = 60000;
let csrfToken = "";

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

export async function getCsrf() {
  const response = await fetch("/api/auth/csrf", { credentials: "include", headers: { Accept: "application/json" } });
  const data = await parseJSON(response);
  csrfToken = typeof data.csrf === "string" ? data.csrf : "";
  return csrfToken;
}

export function resetCsrfMemory() {
  csrfToken = "";
}

export async function refreshSession() {
  const res = await apiSend("/auth/refresh", { method: "POST" }, { skipAuthRetry: true });
  sessionLog("refresh", { status: res.status, requestId: res.requestId });
  return res;
}

export async function getMe() {
  const first = await apiSend("/auth/me", {}, { skipAuthRetry: true });
  if (first.status !== 401) return first;
  const refreshed = await refreshSession();
  if (refreshed.status !== 200) return first;
  return apiSend("/auth/me", {}, { skipAuthRetry: true });
}

export async function apiSend(path, init = {}, opts = {}) {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  const method = (init.method || "GET").toUpperCase();
  if (isUnsafe(method)) {
    await getCsrf();
    if (csrfToken) headers.set("X-CSRF-Token", csrfToken);
  }
  const keepalive = Boolean(opts.keepalive);
  const controller = keepalive ? null : new AbortController();
  const outer = opts.signal || init.signal;
  if (controller && outer) outer.addEventListener("abort", () => controller.abort(), { once: true });
  const timer = controller ? window.setTimeout(() => controller.abort(), opts.timeoutMs ?? DEFAULT_TIMEOUT_MS) : 0;
  try {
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
      if (refreshed.status === 200) return apiSend(path, init, { ...opts, skipAuthRetry: true });
    }
    return { status: response.status, data, requestId };
  } catch (err) {
    if (err instanceof DOMException && err.name === "AbortError") {
      return { status: 0, data: { error: "timeout", message: "La solicitud tardó demasiado. Intenta de nuevo." }, requestId: "" };
    }
    throw err;
  } finally {
    window.clearTimeout(timer);
  }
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
  const first = await send();
  if (first.status !== 401) return first;
  const refreshed = await refreshSession();
  return refreshed.status === 200 ? send() : first;
}
