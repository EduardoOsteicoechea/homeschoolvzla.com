import { shellReady } from "/js/app.js";
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin } from "/js/lib/auth.js";
import { showErrorModal } from "/js/lib/error-modal.js";

const form = document.querySelector("[data-register]");

if ((await shellReady) && form instanceof HTMLFormElement && isPlatformAdmin()) {
  form.hidden = false;
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const fd = new FormData(form);
    const res = await apiSend("/auth/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        email: fd.get("email"),
        username: fd.get("username"),
        password: fd.get("password"),
      }),
    });
    if (res.status !== 201) {
      const message = res.status === 409 ? "Ese correo o usuario ya tiene cuenta." : res.data.message || "No se pudo crear la cuenta.";
      showErrorModal({ message, requestId: res.requestId });
      return;
    }
    location.reload();
  });
}
