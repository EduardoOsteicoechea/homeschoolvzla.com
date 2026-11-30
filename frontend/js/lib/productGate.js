import { mustLog } from "./dev-log.js";
import { showErrorModal } from "./error-modal.js";
import { currentSession, refreshAuthSession } from "./auth.js";

function safeFailMessage(raw, fallback) {
  const message = raw instanceof Error ? raw.message : typeof raw === "string" ? raw : "";
  if (/signal is aborted|aborted without reason|The operation was aborted/i.test(message)) {
    return "La solicitud tardó demasiado. Intenta de nuevo.";
  }
  return message.trim() || fallback;
}

export function apiFail(message, opts) {
  showErrorModal({
    message: safeFailMessage(message, "Algo salió mal."),
    requestId: opts?.requestId,
    details: opts?.details,
  });
}

export async function requireSession() {
  const ok = currentSession() ? true : await refreshAuthSession();
  const me = currentSession();
  if (mustLog) console.log("[productGate] session", { ok });
  return { ok, email: me?.email || "", role: me?.role || "", id: me?.id || "" };
}

export async function requireService() {
  const session = await requireSession();
  const isAdmin = session.role === "admin";
  if (!session.ok) {
    location.replace("/homeschoolvzla");
    return { sessionOk: false, access: { allowed: false, isAdmin: false, hasEntitlement: false, isHomescoolStudent: false } };
  }
  return { sessionOk: true, access: { allowed: true, isAdmin, hasEntitlement: true, isHomescoolStudent: false } };
}

export function setHidden(el, hidden) {
  if (el instanceof HTMLElement) el.hidden = hidden;
}

export function onAstroPageLoad(_page, boot) {
  void (async () => {
    try {
      await boot();
    } catch (err) {
      if (mustLog) console.log("[productGate] boot failed", { err: err instanceof Error ? err.message : String(err) });
      apiFail(safeFailMessage(err, "No se pudo cargar esta página."));
    }
  })();
}
