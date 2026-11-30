import { mustLog } from "./dev-log.js";

let lastPayload = null;

function modalEl() {
  const modal = document.getElementById("error-modal");
  return modal instanceof HTMLElement ? modal : null;
}

async function copyText(value) {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(value);
    return;
  }
  const area = document.createElement("textarea");
  area.value = value;
  document.body.appendChild(area);
  area.select();
  document.execCommand("copy");
  area.remove();
}

function detailText(payload) {
  return payload.details || (payload.requestId ? `request_id=${payload.requestId}` : "");
}

export function closeErrorModal() {
  const modal = modalEl();
  if (!modal) return;
  modal.hidden = true;
  modal.inert = true;
  if (mustLog) console.log("[error-modal] close");
}

export function showErrorModal(payload) {
  lastPayload = payload;
  if (mustLog) console.log("[error-modal] open", { message: payload.message, requestId: payload.requestId });
  const modal = modalEl();
  if (!modal) return;
  const message = modal.querySelector("[data-error-message]");
  const details = modal.querySelector("[data-error-details]");
  const debug = modal.querySelector("[data-error-debug]");
  const copyDebug = modal.querySelector("[data-error-copy-debug]");
  if (message) message.textContent = payload.message || "Algo salió mal.";
  if (details) {
    details.textContent = detailText(payload);
    details.hidden = !details.textContent;
  }
  const showDebug = Boolean(payload.debug);
  if (debug) {
    debug.textContent = payload.debug || "";
    debug.hidden = !showDebug;
  }
  if (copyDebug) copyDebug.hidden = !showDebug;
  modal.hidden = false;
  modal.inert = false;
  modal.querySelector("[data-error-close]")?.focus();
}

export const showErrorToast = showErrorModal;

export function startErrorModal() {
  const modal = modalEl();
  if (!modal || modal.dataset.bound === "true") return;
  modal.dataset.bound = "true";
  modal.querySelector("[data-error-close]")?.addEventListener("click", closeErrorModal);
  modal.addEventListener("click", (event) => {
    if (event.target === modal) closeErrorModal();
  });
  modal.querySelector("[data-error-copy-message]")?.addEventListener("click", () => {
    if (lastPayload) void copyText(lastPayload.message || "");
  });
  modal.querySelector("[data-error-copy-details]")?.addEventListener("click", () => {
    if (lastPayload) void copyText(detailText(lastPayload));
  });
  modal.querySelector("[data-error-copy-debug]")?.addEventListener("click", () => {
    if (lastPayload) void copyText(lastPayload.debug || "");
  });
  modal.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      closeErrorModal();
      return;
    }
    if (event.key !== "Tab") return;
    const focusable = [...modal.querySelectorAll("button")].filter((node) => !node.hidden);
    if (!focusable.length) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  });
}
