import { shellReady } from "/js/app.js?v=2";
if (!(await shellReady)) await new Promise(() => {});
import { currentSession, isPlatformAdmin } from "/js/lib/auth.js";
import {
  deleteCurriculumStudent,
  fetchCurriculumStudents,
  updateCurriculumStudent
} from "/js/lib/eoschool-curriculum-api.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

const GRADES = ["1er grado", "2do grado", "3er grado", "4to grado", "5to grado", "6to grado", "DT1"];
onAstroPageLoad("eoschool-students", async () => {
  const root = document.querySelector("[data-students]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const list = root?.querySelector("[data-list]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    setBanner(banner, "Cargando\u2026");
  }
  const access = await requireService("homescool", { requireSubscription: true });
  const role = currentSession()?.role || "";
  const canOpen = role === "admin" || role === "tutor" || role === "coordinator";
  if (!access.sessionOk || !access.access.allowed || !canOpen) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, !access.sessionOk ? "Inicia sesión para continuar." : !canOpen ? "Solo el tutor o el coordinador define el grado." : "Necesitas suscripción Homescool.");
    }
    setHidden(gate, false);
    setHidden(list, true);
    return;
  }
  setHidden(gate, true);
  setHidden(list, false);
  await reloadList(banner, list);
});
async function reloadList(banner, list) {
  const loaded = await fetchCurriculumStudents();
  if (!loaded.ok) {
    apiFail("No se pudo cargar estudiantes.", { requestId: loaded.requestId });
    return;
  }
  if (!(list instanceof HTMLElement)) return;
  const students = loaded.data.students;
  if (banner instanceof HTMLElement) {
    setBanner(banner, students.length ? `${students.length} estudiante(s)` : "Sin estudiantes. Registra el primero.");
  }
  list.replaceChildren();
  for (const s of students) {
    list.appendChild(renderCard(s));
  }
}
function iconAction(tag, opts) {
  const el = document.createElement(tag);
  el.className = opts.danger ? "icon-btn eoschool-students__action eoschool-students__action--danger" : "icon-btn eoschool-students__action";
  el.title = opts.label;
  el.setAttribute("aria-label", opts.label);
  if (tag === "a" && opts.href) {
    el.href = opts.href;
    el.dataset.route = "";
  } else {
    el.type = "button";
  }
  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = opts.icon;
  el.append(icon);
  return el;
}
function photoSrc(url) {
  if (!url) return "";
  const sep = url.includes("?") ? "&" : "?";
  return `${url}${sep}v=${Date.now()}`;
}
function renderCard(s) {
  const card = document.createElement("article");
  card.className = "product-dash__card eoschool-students__card";
  card.dataset.studentKey = s.studentKey;
  const profile = document.createElement("div");
  profile.className = "eoschool-students__profile";
  const fileInput = document.createElement("input");
  fileInput.type = "file";
  fileInput.accept = "image/jpeg,image/png,image/webp";
  fileInput.className = "eoschool-students__photo-input";
  fileInput.setAttribute("aria-label", `Subir foto de ${s.displayName}`);
  const avatarBtn = document.createElement("button");
  avatarBtn.type = "button";
  avatarBtn.className = "eoschool-students__avatar";
  avatarBtn.title = "Subir o cambiar foto";
  avatarBtn.setAttribute("aria-label", `Subir o cambiar foto de ${s.displayName}`);
  const avatarImg = document.createElement("img");
  avatarImg.className = "eoschool-students__photo";
  avatarImg.alt = "";
  const avatarPlaceholder = document.createElement("span");
  avatarPlaceholder.className = "material-symbols-outlined eoschool-students__avatar-icon";
  avatarPlaceholder.setAttribute("aria-hidden", "true");
  avatarPlaceholder.textContent = "person";
  const cameraBadge = document.createElement("span");
  cameraBadge.className = "eoschool-students__avatar-badge material-symbols-outlined";
  cameraBadge.setAttribute("aria-hidden", "true");
  cameraBadge.textContent = "photo_camera";
  if (s.hasPhoto && s.photoUrl) {
    avatarImg.src = photoSrc(s.photoUrl);
    avatarImg.hidden = false;
    avatarPlaceholder.hidden = true;
  } else {
    avatarImg.hidden = true;
    avatarPlaceholder.hidden = false;
  }
  avatarBtn.append(avatarImg, avatarPlaceholder, cameraBadge);
  const identity = document.createElement("div");
  identity.className = "eoschool-students__identity";
  const title = document.createElement("h2");
  title.className = "product-dash__card-title";
  title.textContent = s.displayName;
  const desc = document.createElement("p");
  desc.className = "product-dash__card-desc";
  desc.textContent = `${s.age} años · ${s.studentKey}`;
  const gradeLabel = document.createElement("label");
  gradeLabel.className = "eoschool-tutors__check";
  gradeLabel.append(document.createTextNode("Grado"));
  const gradeSelect = document.createElement("select");
  gradeSelect.name = "grade";
  for (const grade of GRADES) {
    const option = document.createElement("option");
    option.value = grade;
    option.textContent = grade;
    option.selected = grade === s.grade;
    gradeSelect.append(option);
  }
  if (s.grade && !GRADES.includes(s.grade)) {
    const option = document.createElement("option");
    option.value = s.grade;
    option.textContent = s.grade;
    option.selected = true;
    gradeSelect.prepend(option);
  }
  gradeLabel.append(gradeSelect);
  gradeSelect.addEventListener("change", async () => {
    const res = await updateCurriculumStudent(s.studentKey, { grade: gradeSelect.value });
    if (!res.ok) {
      apiFail(res.error, { requestId: res.requestId });
      return;
    }
    desc.textContent = `${s.age} años · ${s.studentKey}`;
  });
  identity.append(title, desc, gradeLabel);
  profile.append(avatarBtn, fileInput, identity);
  avatarBtn.addEventListener("click", () => fileInput.click());
  fileInput.addEventListener("change", async () => {
    const file = fileInput.files?.[0];
    fileInput.value = "";
    if (!(file instanceof File) || file.size <= 0) return;
    const res = await updateCurriculumStudent(s.studentKey, { photo: file });
    if (!res.ok) {
      apiFail(res.error, { requestId: res.requestId });
      return;
    }
    await reloadList(
      document.querySelector("[data-students] [data-banner]"),
      document.querySelector("[data-students] [data-list]")
    );
  });
  const actions = document.createElement("div");
  actions.className = "eoschool-students__actions";
  const study = iconAction("a", {
    icon: "school",
    label: "Estudio",
    href: `/app/v2/clases?studentKey=${encodeURIComponent(s.studentKey)}`
  });
  const progress = iconAction("a", {
    icon: "monitoring",
    label: "Progreso",
    href: `/app/progreso?studentKey=${encodeURIComponent(s.studentKey)}`
  });
  const portfolio = iconAction("a", {
    icon: "folder_special",
    label: "Portafolio",
    href: `/app/portafolio/${encodeURIComponent(s.studentKey)}/1`
  });
  const edit = iconAction("button", { icon: "edit", label: "Editar" });
  const del = iconAction("button", { icon: "delete", label: "Eliminar", danger: true });
  const form = document.createElement("form");
  form.className = "eoschool-students__edit";
  form.hidden = true;
  const previewSrc = s.hasPhoto && s.photoUrl ? photoSrc(s.photoUrl) : "";
  form.innerHTML = `
      <div class="eoschool-students__photo-field">
        <span class="eoschool-students__photo-label">Foto de perfil</span>
        <div class="eoschool-students__photo-row">
          <img class="eoschool-students__photo eoschool-students__photo--preview" data-edit-preview alt="" ${previewSrc ? `src="${escapeAttr(previewSrc)}"` : "hidden"} />
          <span class="material-symbols-outlined eoschool-students__avatar-icon" data-edit-placeholder ${previewSrc ? "hidden" : ""} aria-hidden="true">person</span>
          <label class="eoschool-students__photo-pick">
            Elegir imagen
            <input name="photo" type="file" accept="image/jpeg,image/png,image/webp" />
          </label>
        </div>
        ${s.hasPhoto ? `<label class="eoschool-students__clear-photo"><input name="clearPhoto" type="checkbox" value="true" /> Quitar foto</label>` : ""}
      </div>
      <label>Nombre <input name="firstName" required maxlength="80" value="${escapeAttr(s.firstName || "")}" /></label>
      <label>Apellido <input name="lastName" required maxlength="80" value="${escapeAttr(s.lastName || "")}" /></label>
      <label>Edad <input name="age" type="number" min="3" max="99" required value="${s.age}" /></label>
      <label>Grado <select name="grade">${GRADES.map((grade) => `<option value="${escapeAttr(grade)}"${grade === s.grade ? " selected" : ""}>${escapeAttr(grade)}</option>`).join("")}</select></label>
      <div class="eoschool-students__edit-actions">
        <button type="submit" class="button">Guardar</button>
        <button type="button" class="button" data-cancel-edit>Cancelar</button>
      </div>
    `;
  const editPhoto = form.querySelector('input[name="photo"]');
  const editPreview = form.querySelector("[data-edit-preview]");
  const editPlaceholder = form.querySelector("[data-edit-placeholder]");
  editPhoto?.addEventListener("change", () => {
    const file = editPhoto.files?.[0];
    if (!(file instanceof File) || !editPreview) return;
    const url = URL.createObjectURL(file);
    editPreview.src = url;
    editPreview.hidden = false;
    if (editPlaceholder) editPlaceholder.hidden = true;
  });
  edit.addEventListener("click", () => {
    form.hidden = !form.hidden;
  });
  form.querySelector("[data-cancel-edit]")?.addEventListener("click", () => {
    form.hidden = true;
  });
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const fd = new FormData(form);
    const photo = fd.get("photo");
    const clearPhoto = fd.get("clearPhoto") === "true";
    const res = await updateCurriculumStudent(s.studentKey, {
      firstName: String(fd.get("firstName") || "").trim(),
      lastName: String(fd.get("lastName") || "").trim(),
      age: Number(fd.get("age") || 0),
      grade: String(fd.get("grade") || "").trim(),
      photo: !clearPhoto && photo instanceof File && photo.size > 0 ? photo : null,
      clearPhoto
    });
    if (!res.ok) {
      apiFail(res.error, { requestId: res.requestId });
      return;
    }
    await reloadList(
      document.querySelector("[data-students] [data-banner]"),
      document.querySelector("[data-students] [data-list]")
    );
  });
  del.addEventListener("click", async () => {
    if (!confirm(`\xBFEliminar a ${s.displayName}? Esta acci\xF3n no se puede deshacer.`)) return;
    const res = await deleteCurriculumStudent(s.studentKey);
    if (!res.ok) {
      apiFail(res.error, { requestId: res.requestId });
      return;
    }
    card.remove();
    const liveBanner = document.querySelector("[data-students] [data-banner]");
    const liveList = document.querySelector("[data-students] [data-list]");
    if (liveBanner instanceof HTMLElement && liveList instanceof HTMLElement) {
      const n = liveList.querySelectorAll(".eoschool-students__card").length;
      setBanner(liveBanner, n ? `${n} estudiante(s)` : "Sin estudiantes. Registra el primero.");
    }
  });
  actions.append(study, progress, portfolio, edit);
  if (isPlatformAdmin()) actions.append(del);
  card.append(profile, actions, form);
  return card;
}
function escapeAttr(value) {
  return value.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
