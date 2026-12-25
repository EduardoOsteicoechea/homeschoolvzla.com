import { shellReady } from "/js/app.js?v=2";
import { apiSend } from "/js/lib/api.js";
import { apiFail } from "/js/lib/productGate.js";

await shellReady;

for (const toggle of document.querySelectorAll("[data-toggle-password]")) {
  toggle.addEventListener("click", () => {
    const input = toggle.parentElement?.querySelector("input");
    if (!(input instanceof HTMLInputElement)) return;
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    const icon = toggle.querySelector(".material-symbols-outlined");
    if (icon) icon.textContent = show ? "visibility_off" : "visibility";
    toggle.setAttribute("aria-label", show ? "Ocultar contraseña" : "Ver contraseña");
  });
}

const form = document.querySelector("[data-reset]");
const banner = document.querySelector("[data-banner]");
const token = new URLSearchParams(location.search).get("token") || "";

function say(text) {
  if (!(banner instanceof HTMLElement)) return;
  banner.hidden = false;
  banner.textContent = text;
}

if (!token) {
  say("El enlace no sirve. Pide otro correo.");
} else if (form instanceof HTMLFormElement) {
  form.hidden = false;
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const body = new FormData(form);
    const password = String(body.get("password") || "");
    const again = String(body.get("again") || "");
    if (password.length < 8 || password.length > 128 || password !== again) {
      apiFail("Escribe la misma contraseña dos veces, de 8 a 128 caracteres.", { local: true });
      return;
    }
    const save = form.querySelector("button[type='submit']");
    if (save instanceof HTMLButtonElement) save.disabled = true;
    const res = await apiSend("/auth/password-reset/confirm", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token, password }),
    });
    if (res.status < 200 || res.status >= 300) {
      apiFail(res.data?.message || "El enlace no sirve. Pide otro correo.", { requestId: res.requestId });
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    form.hidden = true;
    say("Contraseña guardada. Ya puedes entrar.");
  });
}
