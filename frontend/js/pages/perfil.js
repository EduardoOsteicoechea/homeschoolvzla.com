import { shellReady } from "/js/app.js?v=2";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend, uploadFileWithProgress } from "/js/lib/api.js";
import { refreshAuthSession } from "/js/lib/auth.js";
import { loadPlaces, mountPlaceFields, readPlace } from "/js/lib/placeForm.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

const roles = { admin: "Administrador", tutor: "Tutor", student: "Estudiante", coordinator: "Coordinador" };

onAstroPageLoad("perfil", async () => {
  const root = document.querySelector("[data-profile]");
  const banner = root?.querySelector("[data-banner]");
  const form = root?.querySelector("[data-form]");
  const access = await requireService();
  await refreshAuthSession();
  if (!access.sessionOk || !(form instanceof HTMLFormElement)) {
    if (banner instanceof HTMLElement) setBanner(banner, "Inicia sesión para continuar.");
    return;
  }
  const { status, data, requestId } = await apiSend("/auth/me");
  if (status < 200 || status >= 300) {
    apiFail(data.message || "No se pudo leer el perfil.", { requestId });
    if (banner instanceof HTMLElement) banner.hidden = true;
    return;
  }
  if (data.role === "student") {
    if (banner instanceof HTMLElement) setBanner(banner, "No puedes editar tu perfil.");
    return;
  }
  try {
    await loadPlaces();
  } catch {
    apiFail("No se pudo cargar la lista de lugares.");
    return;
  }
  paint(form, data);
  setHidden(form, false);
  if (banner instanceof HTMLElement) banner.hidden = true;
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void save(form);
  });
  const file = form.querySelector("[data-file]");
  file?.addEventListener("change", () => {
    const input = file instanceof HTMLInputElement ? file.files?.[0] : null;
    if (input) void upload(form, input);
  });
});

function paint(form, data) {
  const email = form.querySelector("[data-email]");
  const username = form.querySelector("[data-username]");
  const role = form.querySelector("[data-role]");
  if (email instanceof HTMLElement) email.textContent = data.email || "";
  if (username instanceof HTMLElement) username.textContent = data.username || "";
  if (role instanceof HTMLElement) role.textContent = roles[data.role] || data.role || "";
  const phone = form.querySelector("input[name='phone']");
  const whatsapp = form.querySelector("input[name='whatsapp']");
  if (phone instanceof HTMLInputElement) phone.value = data.phone || "";
  if (whatsapp instanceof HTMLInputElement) whatsapp.value = data.whatsapp || "";
  mountPlaceFields(form, data, "profile");
  const photo = form.querySelector("[data-photo]");
  if (photo instanceof HTMLImageElement && data.photoUrl) {
    photo.src = `${data.photoUrl}?v=${Date.now()}`;
    photo.hidden = false;
  }
}

async function save(form) {
  const saved = form.querySelector("[data-saved]");
  setHidden(saved, true);
  const body = new FormData(form);
  const { status, data, requestId } = await apiSend("/auth/profile", {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      phone: String(body.get("phone") || "").trim(),
      whatsapp: String(body.get("whatsapp") || "").trim(),
      ...readPlace(form),
    }),
  });
  if (status < 200 || status >= 300) {
    apiFail(data.message || "No se pudieron guardar los datos.", { requestId });
    return;
  }
  paint(form, data);
  setHidden(saved, false);
}

async function upload(form, file) {
  const saved = form.querySelector("[data-saved]");
  setHidden(saved, true);
  const { status, data, requestId } = await uploadFileWithProgress("/auth/profile/photo", file, { field: "photo" });
  if (status < 200 || status >= 300) {
    apiFail(data.message || "No se pudo subir la foto.", { requestId });
    return;
  }
  paint(form, data);
  const input = form.querySelector("[data-file]");
  if (input instanceof HTMLInputElement) input.value = "";
}
