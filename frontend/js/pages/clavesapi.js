import { shellReady } from "/js/app.js?v=3";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

onAstroPageLoad("clavesapi", async () => {
  const root = document.querySelector("[data-keys]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const form = root?.querySelector("[data-create]");
  const list = root?.querySelector("[data-list]");
  const secret = root?.querySelector("[data-secret]");
  const access = await requireService();
  await refreshAuthSession();
  if (!access.sessionOk || !isPlatformAdmin()) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, !access.sessionOk ? "Inicia sesión para continuar." : "Solo el administrador puede crear claves.");
    }
    setHidden(gate, false);
    return;
  }
  setHidden(gate, true);
  setHidden(form, false);
  setHidden(list, false);
  if (banner instanceof HTMLElement) banner.hidden = true;
  form?.addEventListener("submit", (event) => {
    event.preventDefault();
    void createKey(form, secret, list);
  });
  secret?.querySelector("[data-copy]")?.addEventListener("click", () => {
    const input = secret.querySelector("[data-token]");
    const value = input instanceof HTMLInputElement ? input.value : "";
    if (value) void navigator.clipboard.writeText(value);
  });
  secret?.querySelector("[data-dismiss]")?.addEventListener("click", () => {
    const input = secret.querySelector("[data-token]");
    if (input instanceof HTMLInputElement) input.value = "";
    setHidden(secret, true);
  });
  list?.addEventListener("click", (event) => {
    const button = event.target instanceof Element ? event.target.closest("[data-revoke]") : null;
    if (!(button instanceof HTMLButtonElement) || !list.contains(button)) return;
    void revokeKey(button.dataset.revoke || "", list);
  });
  await reload(list);
});

async function createKey(form, secret, list) {
  if (!(form instanceof HTMLFormElement)) return;
  const label = String(new FormData(form).get("label") || "").trim();
  if (!label) {
    apiFail("Escribe un nombre para la clave.", { local: true });
    return;
  }
  const { status, data, requestId } = await apiSend("/auth/api-keys", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ label }),
  });
  if (status < 200 || status >= 300 || typeof data.token !== "string") {
    apiFail(data.message || "No se pudo crear la clave.", { requestId });
    return;
  }
  form.reset();
  const input = secret?.querySelector("[data-token]");
  if (input instanceof HTMLInputElement) input.value = data.token;
  setHidden(secret, false);
  await reload(list);
}

async function revokeKey(id, list) {
  if (!id) return;
  const { status, data, requestId } = await apiSend(`/auth/api-keys/${encodeURIComponent(id)}/revoke`, { method: "POST" });
  if (status < 200 || status >= 300) {
    apiFail(data.message || "No se pudo revocar la clave.", { requestId });
    return;
  }
  await reload(list);
}

async function reload(list) {
  if (!(list instanceof HTMLElement)) return;
  const { status, data, requestId } = await apiSend("/auth/api-keys");
  if (status < 200 || status >= 300) {
    apiFail(data.message || "No se pudieron cargar las claves.", { requestId });
    return;
  }
  list.replaceChildren();
  const keys = Array.isArray(data.keys) ? data.keys : [];
  if (!keys.length) {
    const empty = document.createElement("p");
    empty.className = "hint";
    empty.textContent = "Todavía no hay claves.";
    list.append(empty);
    return;
  }
  for (const key of keys) {
    const card = document.createElement("article");
    card.className = "product-dash__card";
    const title = document.createElement("h2");
    title.className = "product-dash__card-title";
    title.textContent = String(key.label || "Clave");
    const meta = document.createElement("p");
    meta.className = "product-dash__card-desc";
    const when = key.createdAt ? new Date(key.createdAt).toLocaleString("es") : "";
    meta.textContent = `${key.prefix || ""}… · ${when}${key.revoked ? " · revocada" : ""}`;
    card.append(title, meta);
    if (!key.revoked && key.id) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "button";
      button.dataset.revoke = String(key.id);
      button.textContent = "Revocar";
      card.append(button);
    }
    list.append(card);
  }
}
