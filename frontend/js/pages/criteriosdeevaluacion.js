import { shellReady, firstStudentKey } from "/js/app.js?v=4";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import { onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";
onAstroPageLoad("eoschool-criterios", async () => {
  const root = document.querySelector("[data-grade3-criteria]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const authed = root?.querySelector("[data-authed]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    setBanner(banner, "Cargando\u2026");
  }
  const result = await requireService("homescool", { requireSubscription: true });
  if (!result.sessionOk || !result.access.allowed) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, result.sessionOk ? "Necesitas suscripci\xF3n Homescool." : "Inicia sesi\xF3n para continuar.");
    }
    setHidden(gate, false);
    setHidden(authed, true);
  } else {
    if (banner instanceof HTMLElement) banner.hidden = true;
    setHidden(gate, true);
    setHidden(authed, false);
  }
});
