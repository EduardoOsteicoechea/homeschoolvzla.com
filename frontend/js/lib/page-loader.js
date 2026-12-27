export function isLoadingMessage(text) {
  const value = String(text || "")
    .replace(/\u2026/g, "")
    .replace(/\.\.\./g, "")
    .trim();
  return value === "Cargando" || value.startsWith("Cargando ");
}

export function fillPageLoader(el, { view = true } = {}) {
  if (!(el instanceof HTMLElement)) return el;
  el.hidden = false;
  el.classList.add("page-loader");
  el.classList.toggle("page-loader--view", view);
  el.classList.remove("status", "hint", "homework-task__empty", "homework-task__status");
  el.setAttribute("role", "status");
  el.setAttribute("aria-live", "polite");
  const spin = document.createElement("span");
  spin.className = "page-loader__spinner";
  spin.setAttribute("aria-hidden", "true");
  const label = document.createElement("span");
  label.className = "page-loader__label";
  label.textContent = "Cargando";
  el.replaceChildren(spin, label);
  return el;
}

export function setBanner(el, text) {
  if (!(el instanceof HTMLElement)) return;
  if (isLoadingMessage(text)) {
    fillPageLoader(el, { view: true });
    return;
  }
  el.classList.remove("page-loader", "page-loader--view");
  if (el.hasAttribute("data-banner") && !el.classList.contains("status")) el.classList.add("status");
  el.removeAttribute("role");
  el.removeAttribute("aria-live");
  el.hidden = false;
  el.textContent = text || "";
}

export function pageLoaderNode({ view = false } = {}) {
  const box = document.createElement("div");
  return fillPageLoader(box, { view });
}
