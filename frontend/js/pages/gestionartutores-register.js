import { shellReady } from "/js/app.js?v=2";
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin } from "/js/lib/auth.js";
import { showErrorModal } from "/js/lib/error-modal.js";

const form = document.querySelector("[data-register]");

if ((await shellReady) && form instanceof HTMLFormElement && isPlatformAdmin()) {
  form.hidden = false;
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const fd = new FormData(form);
    const chosen = String(fd.get("role") || "");
    const res = await apiSend("/auth/register", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        email: fd.get("email"),
        username: fd.get("username"),
        password: fd.get("password"),
        role: chosen,
      }),
    });
    if (res.status === 409) {
      showErrorModal({ message: "Ese correo o usuario ya tiene cuenta.", local: true });
      return;
    }
    if (res.status !== 201) return;
    location.reload();
  });
}
