import { shellReady, firstStudentKey } from "/js/app.js";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiGet, apiSend } from "/js/lib/api.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
onAstroPageLoad("eoschool-arithpack", async () => {
  const root = document.querySelector("[data-arithpack]");
  if (!(root instanceof HTMLElement)) return;
  const banner = root.querySelector("[data-banner]");
  const gate = root.querySelector("[data-gate]");
  const authed = root.querySelector("[data-authed]");
  const form = root.querySelector("[data-form]");
  const result = await requireService("homescool", { requireSubscription: true });
  if (!result.sessionOk || !result.access.allowed) {
    if (banner instanceof HTMLElement) banner.textContent = "Inicia sesi\xF3n con Homescool para continuar.";
    setHidden(gate, false);
    setHidden(authed, true);
    return;
  }
  if (banner instanceof HTMLElement) banner.hidden = true;
  setHidden(gate, true);
  setHidden(authed, false);
  const studentInput = form?.querySelector('input[name="studentKey"]');
  const load = async () => {
    const student = studentInput instanceof HTMLInputElement ? studentInput.value.trim() || "nino" : "nino";
    const data = await apiGet(
      `/api/eoschool/arithpack/days?studentKey=${encodeURIComponent(student)}`
    );
    paint(root, data.days || [], data.analytics);
  };
  form?.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (!(form instanceof HTMLFormElement)) return;
    const body = new FormData(form);
    const sent = await apiSend("/api/eoschool/arithpack/days", {
      method: "POST",
      body
    });
    if (sent.status < 200 || sent.status >= 300) {
      showErrorModal({
        message: sent.data.message || "No se pudo guardar el d\xEDa.",
        requestId: sent.requestId
      });
      return;
    }
    const file = form.querySelector('input[name="photos"]');
    if (file instanceof HTMLInputElement) file.value = "";
    await load();
  });
  studentInput?.addEventListener("change", () => {
    load().catch((err) => {
      showErrorModal({ message: err instanceof Error ? err.message : "No se pudo cargar el progreso." });
    });
  });
  try {
    await load();
  } catch (err) {
    showErrorModal({ message: err instanceof Error ? err.message : "No se pudo cargar el progreso." });
  }
});
function paint(root, days, analytics) {
  const count = root.querySelector("[data-day-count]");
  const list = root.querySelector("[data-days]");
  const avg = root.querySelector("[data-avg]");
  const emphasize = root.querySelector("[data-emphasize]");
  const figures = root.querySelector("[data-figures]");
  const photos = root.querySelector("[data-photos]");
  if (count) count.textContent = days.length ? `${days.length} d\xEDa(s)` : "Ning\xFAn d\xEDa todav\xEDa.";
  if (avg) {
    avg.textContent = analytics?.cells ? `${analytics.days} d\xEDas \xB7 ${analytics.cells} celdas \xB7 promedio ${analytics.avg.toFixed(1)} / 2` : "Sin calificaciones.";
  }
  if (list) {
    list.replaceChildren(
      ...[...days].reverse().map((day) => {
        const item = document.createElement("li");
        const button = document.createElement("button");
        button.type = "button";
        button.textContent = `${day.day} \xB7 ${day.cells?.length || 0} celdas \xB7 ${day.photos?.length || 0} fotos`;
        button.addEventListener("click", () => showPhotos(photos, day));
        item.append(button);
        return item;
      })
    );
  }
  fillFacts(emphasize, analytics?.emphasize, (fact) => {
    const mark = fact.kind === "div" ? "\xF7" : "\xD7";
    return `${fact.a} ${mark} ${fact.b} \xB7 ${fact.misses} fallo(s)`;
  });
  fillFacts(figures, analytics?.figures, (fact) => `${fact.kind} ${fact.shape || fact.key} \xB7 ${fact.misses} fallo(s)`);
  if (photos) photos.replaceChildren();
}
function fillFacts(node, facts, label) {
  if (!node) return;
  const rows = facts || [];
  if (!rows.length) {
    const item = document.createElement("li");
    item.textContent = "Nada por enfatizar.";
    node.replaceChildren(item);
    return;
  }
  node.replaceChildren(
    ...rows.map((fact) => {
      const item = document.createElement("li");
      item.textContent = label(fact);
      return item;
    })
  );
}
function showPhotos(host, day) {
  if (!host) return;
  host.replaceChildren(
    ...(day.photos || []).map((photo) => {
      const img = document.createElement("img");
      img.src = photo.url;
      img.alt = `${day.day} ${photo.name}`;
      return img;
    })
  );
}
