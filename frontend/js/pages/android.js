import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";

onAstroPageLoad("android", async () => {
  const root = document.querySelector("[data-android]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const shell = root?.querySelector("[data-shell]");
  const form = root?.querySelector("[data-publish]");
  const status = root?.querySelector("[data-status]");
  const access = await requireService();
  await refreshAuthSession();
  if (!access.sessionOk || !isPlatformAdmin()) {
    if (banner instanceof HTMLElement) {
      banner.textContent = !access.sessionOk ? "Inicia sesión para continuar." : "Solo el administrador descarga la aplicación.";
    }
    setHidden(gate, false);
    return;
  }
  setHidden(gate, true);
  setHidden(shell, false);
  setHidden(form, false);
  if (banner instanceof HTMLElement) banner.hidden = true;
  form?.addEventListener("submit", (event) => {
    event.preventDefault();
    void publishUi(form, status);
  });
});

async function publishUi(form, statusLine) {
  if (!(form instanceof HTMLFormElement)) return;
  const raw = String(new FormData(form).get("document") ?? "");
  try {
    JSON.parse(raw);
  } catch {
    apiFail("El texto no es un JSON válido.", { local: true });
    return;
  }
  const { status, data, requestId } = await apiSend("/api/android/ui", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: raw,
  });
  if (status < 200 || status >= 300) {
    apiFail(data.message, { requestId });
    return;
  }
  if (statusLine instanceof HTMLElement) {
    statusLine.textContent = "Interfaz publicada";
    statusLine.hidden = false;
  }
}
