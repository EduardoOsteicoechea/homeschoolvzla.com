import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";

onAstroPageLoad("android", async () => {
  const root = document.querySelector("[data-android]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const shell = root?.querySelector("[data-shell]");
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
  if (banner instanceof HTMLElement) banner.hidden = true;
});
