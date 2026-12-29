import { shellReady } from "/js/app.js?v=4";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { appendPlaceFields, appendPlaceFilter, loadPlaces, readPlace } from "/js/lib/placeForm.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

const ROLE_LABEL = { tutor: "Tutor", student: "Estudiante", coordinator: "Coordinador" };
const ROLE_ORDER = ["tutor", "coordinator", "student"];
const GRADES = ["1er grado", "2do grado", "3er grado", "4to grado", "5to grado", "6to grado", "DT1"];
const view = { banner: null, list: null, search: null, accounts: [], students: [] };

bindSaveModal();

onAstroPageLoad("eoschool-tutors", async () => {
  const root = document.querySelector("[data-tutors]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const list = root?.querySelector("[data-list]");
  const search = root?.querySelector("[data-search]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    setBanner(banner, "Cargando…");
  }
  const access = await requireService("homescool", { requireSubscription: true });
  await refreshAuthSession();
  if (!access.sessionOk || !access.access.allowed || !isPlatformAdmin()) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, !access.sessionOk ? "Inicia sesión para continuar." : "Solo el administrador puede gestionar tutores.");
    }
    setHidden(gate, false);
    setHidden(list, true);
    return;
  }
  setHidden(gate, true);
  setHidden(list, false);
  view.banner = banner;
  view.list = list;
  view.search = search;
  try {
    await loadPlaces();
  } catch {
    apiFail("No se pudo cargar la lista de lugares.");
    return;
  }
  if (search instanceof HTMLElement) {
    search.hidden = false;
    const query = search.querySelector("input[name='q']");
    query?.addEventListener("input", () => paint());
    const filters = appendPlaceFilter(search);
    search.addEventListener("place-change", () => paint());
    search.querySelector("[data-filter-toggle]")?.addEventListener("click", () => {
      filters.hidden = !filters.hidden;
    });
  }
  await reload();
});

async function reload() {
  const { status, data, requestId } = await apiSend("/eoschool/curriculum/tutors", {
    method: "GET"
  });
  if (status < 200 || status >= 300) {
    apiFail("No se pudo cargar las cuentas.", { requestId });
    return;
  }
  view.accounts = (data.accounts || []).slice().sort((a, b) => ROLE_ORDER.indexOf(a.role) - ROLE_ORDER.indexOf(b.role));
  view.students = data.students || [];
  paint();
}

function saveModal() {
  const modal = document.getElementById("save-modal");
  return modal instanceof HTMLElement ? modal : null;
}

function showSave(state, message) {
  const modal = saveModal();
  if (!modal) return;
  const title = modal.querySelector("[data-save-title]");
  const body = modal.querySelector("[data-save-message]");
  const close = modal.querySelector("[data-save-close]");
  const loader = modal.querySelector("[data-save-loader]");
  if (title) title.textContent = state === "pending" ? "Guardando" : state === "ok" ? "Guardado" : "No se guardó";
  if (body) body.textContent = message;
  if (loader instanceof HTMLElement) loader.hidden = state !== "pending";
  if (close instanceof HTMLElement) close.hidden = state === "pending";
  modal.hidden = false;
  modal.inert = false;
  modal.setAttribute("aria-busy", state === "pending" ? "true" : "false");
  if (state !== "pending" && close instanceof HTMLElement) close.focus();
}

const SAVE_OPTS = { timeoutMs: 20000, retries: 0 };

function saveFailure(res, fallback) {
  if (!res || res.status === 0) {
    return res?.data?.error === "timeout"
      ? "El guardado tardó demasiado. Intenta de nuevo."
      : "No se pudo guardar. Revisa la conexión e intenta de nuevo.";
  }
  return res.data?.message || fallback;
}

function hideSave() {
  const modal = saveModal();
  if (!modal) return;
  const close = modal.querySelector("[data-save-close]");
  if (close instanceof HTMLElement && close.hidden) return;
  modal.hidden = true;
  modal.inert = true;
}

function bindSaveModal() {
  const modal = saveModal();
  if (!modal || modal.dataset.bound === "true") return;
  modal.dataset.bound = "true";
  modal.querySelector("[data-save-close]")?.addEventListener("click", hideSave);
  modal.addEventListener("click", (event) => {
    if (event.target === modal) hideSave();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") hideSave();
  });
}

function paint() {
  const banner = view.banner;
  const list = view.list;
  const linked = new Set(view.students.map((student) => student.studentKey));
  const openAccounts = view.accounts.filter((account) => !(account.role === "student" && linked.has(account.studentKey)));
  const shown = openAccounts.filter((account) => matches(account, `${account.email || ""} ${account.username || ""}`));
  const children = view.students.filter((student) => {
    const account = childAccount(student);
    const text = `${student.displayName || ""} ${student.firstName || ""} ${student.lastName || ""} ${account?.email || ""} ${account?.username || ""}`;
    return matches(account || student, text);
  });
  if (banner instanceof HTMLElement) {
    const total = openAccounts.length + view.students.length;
    const visible = shown.length + children.length;
    if (!total) setBanner(banner, "Todavía no hay cuentas ni niños.");
    else if (visible === total) setBanner(banner, `${openAccounts.length} cuenta(s), ${view.students.length} niño(s). Al tutor se le marcan niños. Al coordinador, tutores.`);
    else setBanner(banner, `${visible} de ${total}.`);
  }
  if (!(list instanceof HTMLElement)) return;
  list.replaceChildren();
  for (const account of shown) list.appendChild(renderAccount(account));
  for (const student of children) list.appendChild(renderChild(student));
}

function matches(row, text) {
  const search = view.search;
  const q = search instanceof HTMLElement ? String(search.querySelector("input[name='q']")?.value || "").trim().toLowerCase() : "";
  const place = search instanceof HTMLElement ? readPlace(search) : {};
  if (q && !text.toLowerCase().includes(q)) return false;
  if (place.country && row.country !== place.country) return false;
  if (place.state && row.state !== place.state) return false;
  if (place.city && row.city !== place.city) return false;
  if (place.parish && row.parish !== place.parish) return false;
  return true;
}

function renderAccount(account) {
  const accounts = view.accounts;
  const students = view.students;
  const banner = view.banner;
  const card = document.createElement("article");
  card.className = "product-dash__card eoschool-tutors__card";
  const head = document.createElement("div");
  head.className = "product-dash__card-head";
  const title = document.createElement("span");
  title.className = "product-dash__card-title";
  title.textContent = account.displayName || account.username || account.email;
  const desc = document.createElement("span");
  desc.className = "product-dash__card-desc";
  desc.textContent = `${ROLE_LABEL[account.role] || account.role} · ${account.email}`;
  head.append(title, desc);
  const pieces = [head, placeLine(account)];
  if (account.userId && account.email) pieces.push(recoveryButton(account.userId));
  pieces.push(editButton(), renderEdit(account), renderServices(account));
  card.append(...pieces);
  const form = document.createElement("form");
  form.className = "eoschool-tutors__form";
  if (account.role === "tutor") fillStudents(form, account, students);
  else if (account.role === "coordinator") fillTutors(form, account, accounts);
  else fillChild(form, account, students);
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const save = form.querySelector("button[type='submit']");
    if (save instanceof HTMLButtonElement) save.disabled = true;
    showSave("pending", "Se está guardando la asignación.");
    const saved = await saveAccount(account, form);
    if (!saved.ok) {
      showSave("err", saved.message || "No se guardó la asignación.");
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    if (banner instanceof HTMLElement) setBanner(banner, `Asignación guardada para ${account.email}.`);
    showSave("ok", `Se guardó la asignación de ${account.email}.`);
    await reload();
  });
  card.appendChild(form);
  return card;
}

function childAccount(student) {
  return view.accounts.find((account) => account.role === "student" && account.studentKey === student.studentKey) || null;
}

function renderChild(student) {
  const account = childAccount(student) || {};
  const card = document.createElement("article");
  card.className = "product-dash__card eoschool-tutors__card";
  const head = document.createElement("div");
  head.className = "product-dash__card-head";
  const title = document.createElement("span");
  title.className = "product-dash__card-title";
  title.textContent = student.displayName || student.studentKey;
  const desc = document.createElement("span");
  desc.className = "product-dash__card-desc";
  desc.textContent = account.email
    ? `Niño · ${student.grade || "sin grado"} · ${account.email}`
    : `Niño · ${student.grade || "sin grado"}`;
  head.append(title, desc);
  const form = document.createElement("form");
  form.className = "eoschool-tutors__form";
  form.hidden = true;
  form.noValidate = true;
  const blocks = [
    field("Nombre", "firstName", student.firstName || "", "text"),
    field("Apellido", "lastName", student.lastName || "", "text"),
    gradeField(student.grade || ""),
    field("Usuario", "username", account.username || "", "text"),
    field("Correo", "email", account.email || "", "email"),
  ];
  if (!account.userId) {
    blocks.push(passwordField());
    const note = document.createElement("p");
    note.className = "hint";
    note.textContent = "Puedes verla ahora. Después solo se recupera por correo.";
    blocks.push(note);
  }
  blocks.push(
    field("Teléfono", "phone", account.phone || "", "tel"),
    field("WhatsApp", "whatsapp", account.whatsapp || "", "tel"),
  );
  form.append(...blocks);
  appendPlaceFields(form, account);
  const username = form.querySelector("input[name='username']");
  if (username instanceof HTMLInputElement) {
    username.maxLength = 32;
    username.spellcheck = false;
    username.autocomplete = "off";
  }
  form.append(saveButton("Guardar datos", false));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const save = form.querySelector("button[type='submit']");
    if (save instanceof HTMLButtonElement) save.disabled = true;
    const body = new FormData(form);
    const place = readPlace(form);
    const login = {
      firstName: String(body.get("firstName") || "").trim(),
      lastName: String(body.get("lastName") || "").trim(),
      grade: String(body.get("grade") || "").trim(),
      username: String(body.get("username") || "").trim().toLowerCase(),
      email: String(body.get("email") || "").trim(),
      password: String(body.get("password") || ""),
      phone: String(body.get("phone") || "").trim(),
      whatsapp: String(body.get("whatsapp") || "").trim(),
      ...place,
    };
    const wantsAccount = !account.userId && (login.username || login.email || login.password || login.phone || login.whatsapp || Object.values(place).some(Boolean));
    if (!login.firstName || !login.lastName) {
      showSave("err", "Escribe el nombre y el apellido.");
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    if ((account.userId || wantsAccount) && !/^[a-z0-9][a-z0-9_-]{2,31}$/.test(login.username)) {
      showSave("err", "El usuario solo lleva letras minúsculas, números, guion o guion bajo, de 3 a 32 caracteres.");
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    if ((account.userId || wantsAccount) && (!login.email.includes("@") || /\s/.test(login.email))) {
      showSave("err", "Revisa el correo e intenta de nuevo.");
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    if (wantsAccount && (login.password.length < 8 || login.password.length > 128)) {
      showSave("err", "Escribe la contraseña inicial, de 8 a 128 caracteres.");
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    showSave("pending", "Se están guardando los datos.");
    let saved;
    try {
      saved = await apiSend(`/eoschool/curriculum/students/${encodeURIComponent(student.studentKey)}/account`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(login),
      }, SAVE_OPTS);
    } catch {
      showSave("err", "No se pudieron guardar los datos.");
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    if (saved.status < 200 || saved.status >= 300) {
      showSave("err", saveFailure(saved, "No se pudieron guardar los datos."));
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    const row = saved.data || {};
    if (row.student) Object.assign(student, row.student);
    if (row.userId) {
      const index = view.accounts.findIndex((item) => item.userId === row.userId || (item.role === "student" && item.studentKey === student.studentKey));
      if (index >= 0) Object.assign(view.accounts[index], row);
      else view.accounts.push(row);
    }
    const savedName = student.displayName || student.studentKey;
    if (view.banner instanceof HTMLElement) setBanner(view.banner, `Datos guardados para ${savedName}.`);
    showSave("ok", `Se guardaron los datos de ${savedName}.`);
    paint();
  });
  const pieces = [head, placeLine(account)];
  if (account.userId) pieces.push(recoveryButton(account.userId));
  pieces.push(editButton(), form);
  if (account?.userId) pieces.push(renderServices(account));
  card.append(...pieces);
  return card;
}

const SERVICE_LABEL = {
  clases: "Clases",
  guardar: "Guardar",
  audio: "Audio",
  dictado: "Dictado",
  comparacion: "Comparación",
  chat: "Chat",
  revision: "Revisión",
  portafolio: "Portafolio",
  trabajoSemestral: "Trabajo semestral",
  progreso: "Progreso",
  xray: "X-ray",
};

function renderServices(account) {
  const row = document.createElement("div");
  row.className = "v2-services";
  const current = account.services || {};
  for (const [key, label] of Object.entries(SERVICE_LABEL)) {
    const wrap = document.createElement("label");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.checked = Boolean(current[key]);
    box.addEventListener("change", async () => {
      const res = await apiSend(`/auth/users/${account.userId}/services`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ service: key, on: box.checked }),
      });
      if (res.status !== 200) {
        box.checked = !box.checked;
        showSave("err", res.data?.message || "No se guardó la casilla.");
        return;
      }
      account.services = res.data.services;
    });
    wrap.append(box, document.createTextNode(label));
    row.appendChild(wrap);
  }
  return row;
}

function passwordField() {
  const label = document.createElement("label");
  label.append(document.createTextNode("Contraseña inicial"));
  const row = document.createElement("span");
  row.className = "password-field";
  const input = document.createElement("input");
  input.name = "password";
  input.type = "password";
  input.autocomplete = "new-password";
  input.maxLength = 128;
  const toggle = document.createElement("button");
  toggle.type = "button";
  toggle.className = "icon-btn";
  toggle.setAttribute("aria-label", "Ver contraseña");
  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = "visibility";
  toggle.append(icon);
  toggle.addEventListener("click", () => {
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    icon.textContent = show ? "visibility_off" : "visibility";
    toggle.setAttribute("aria-label", show ? "Ocultar contraseña" : "Ver contraseña");
  });
  row.append(input, toggle);
  label.append(row);
  return label;
}

function recoveryButton(userId) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "button";
  button.textContent = "Enviar correo de recuperación";
  button.addEventListener("click", async () => {
    button.disabled = true;
    showSave("pending", "Se está enviando el correo de recuperación.");
    const res = await apiSend("/auth/password-reset", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ userId }),
    }, SAVE_OPTS);
    button.disabled = false;
    if (res.status < 200 || res.status >= 300) {
      showSave("err", saveFailure(res, "No se pudo enviar el correo."));
      return;
    }
    if (view.banner instanceof HTMLElement) setBanner(view.banner, "Se envió el correo de recuperación.");
    showSave("ok", "Se envió el correo de recuperación.");
  });
  return button;
}

function gradeField(current) {
  const label = document.createElement("label");
  label.append(document.createTextNode("Grado"));
  const select = document.createElement("select");
  select.name = "grade";
  select.required = true;
  for (const grade of GRADES) {
    const option = document.createElement("option");
    option.value = grade;
    option.textContent = grade;
    option.selected = grade === current;
    select.append(option);
  }
  label.append(select);
  return label;
}

function placeLine(account) {
  const line = document.createElement("p");
  line.className = "hint";
  const bits = [account.nationality, account.country, account.state, account.city, account.municipality, account.parish].filter(Boolean);
  line.textContent = bits.join(" · ");
  line.hidden = bits.length === 0;
  return line;
}

function editButton() {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "button";
  button.textContent = "Editar datos";
  button.addEventListener("click", () => {
    const form = button.nextElementSibling;
    if (form instanceof HTMLElement) form.hidden = !form.hidden;
  });
  return button;
}

function renderEdit(account) {
  const form = document.createElement("form");
  form.className = "eoschool-tutors__form";
  form.hidden = true;
  form.append(
    field("Usuario", "username", account.username || "", "text"),
    field("Teléfono", "phone", account.phone || "", "tel"),
    field("WhatsApp", "whatsapp", account.whatsapp || "", "tel"),
  );
  appendPlaceFields(form, account);
  form.append(saveButton("Guardar datos", false));
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const save = form.querySelector("button[type='submit']");
    if (save instanceof HTMLButtonElement) save.disabled = true;
    showSave("pending", "Se están guardando los datos.");
    const body = new FormData(form);
    const res = await apiSend(`/eoschool/curriculum/accounts/${encodeURIComponent(account.userId)}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        username: String(body.get("username") || "").trim(),
        phone: String(body.get("phone") || "").trim(),
        whatsapp: String(body.get("whatsapp") || "").trim(),
        ...readPlace(form),
      }),
    }, SAVE_OPTS);
    if (res.status < 200 || res.status >= 300) {
      showSave("err", saveFailure(res, "No se pudieron guardar los datos."));
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    Object.assign(account, res.data);
    if (view.banner instanceof HTMLElement) setBanner(view.banner, `Datos guardados para ${account.email}.`);
    showSave("ok", `Se guardaron los datos de ${account.email}.`);
    paint();
  });
  return form;
}

function field(labelText, name, value, type) {
  const label = document.createElement("label");
  label.append(document.createTextNode(labelText));
  const input = document.createElement("input");
  input.name = name;
  input.type = type;
  input.value = value;
  input.autocomplete = "off";
  if (name === "username") {
    input.required = true;
    input.minLength = 3;
    input.maxLength = 32;
    input.spellcheck = false;
  }
  if (type === "tel") {
    input.maxLength = 20;
    input.inputMode = "tel";
  }
  label.append(input);
  return label;
}

function fillStudents(form, account, students) {
  const assigned = new Set(account.studentKeys || []);
  if (!students.length) {
    form.appendChild(hint("Registra un niño primero."));
  }
  for (const student of students) {
    form.appendChild(check("studentKey", student.studentKey, student.displayName || student.studentKey, assigned.has(student.studentKey)));
  }
  form.appendChild(saveButton("Guardar asignación", students.length === 0));
}

function fillTutors(form, account, accounts) {
  const tutors = accounts.filter((row) => row.role === "tutor");
  const assigned = new Set(account.tutorIds || []);
  if (!tutors.length) form.appendChild(hint("Registra un tutor primero."));
  for (const tutor of tutors) {
    form.appendChild(check("tutorId", tutor.userId, tutor.displayName || tutor.username || tutor.email, assigned.has(tutor.userId)));
  }
  form.appendChild(saveButton("Guardar tutores", tutors.length === 0));
}

function fillChild(form, account, students) {
  if (!students.length) {
    form.appendChild(hint("Registra un niño primero."));
    form.appendChild(saveButton("Guardar niño", true));
    return;
  }
  const label = document.createElement("label");
  label.className = "eoschool-tutors__check";
  label.append(document.createTextNode("Niño"));
  const select = document.createElement("select");
  select.name = "studentKey";
  for (const student of students) {
    const option = document.createElement("option");
    option.value = student.studentKey;
    option.textContent = student.displayName || student.studentKey;
    option.selected = student.studentKey === account.studentKey;
    select.append(option);
  }
  label.append(select);
  form.append(label, saveButton("Guardar niño", false));
}

function hint(text) {
  const empty = document.createElement("p");
  empty.className = "hint";
  empty.textContent = text;
  return empty;
}

function check(name, value, text, checked) {
  const label = document.createElement("label");
  label.className = "eoschool-tutors__check";
  const input = document.createElement("input");
  input.type = "checkbox";
  input.name = name;
  input.value = value;
  input.checked = checked;
  const span = document.createElement("span");
  span.textContent = text;
  label.append(input, span);
  return label;
}

function saveButton(text, disabled) {
  const save = document.createElement("button");
  save.className = "button";
  save.type = "submit";
  save.textContent = text;
  save.disabled = disabled;
  return save;
}

async function saveAccount(account, form) {
  if (account.role === "tutor") {
    const keys = Array.from(form.querySelectorAll('input[name="studentKey"]:checked')).map((el) => el.value);
    const res = await apiSend(`/eoschool/curriculum/tutors/${encodeURIComponent(account.userId)}/students`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ studentKeys: keys })
    }, SAVE_OPTS);
    return { ok: res.status >= 200 && res.status < 300, message: saveFailure(res, "No se pudo guardar la asignación."), requestId: res.requestId };
  }
  if (account.role === "coordinator") {
    const tutorIds = Array.from(form.querySelectorAll('input[name="tutorId"]:checked')).map((el) => el.value);
    const res = await apiSend(`/eoschool/curriculum/accounts/${encodeURIComponent(account.userId)}/tutors`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ tutorIds })
    }, SAVE_OPTS);
    return { ok: res.status >= 200 && res.status < 300, message: saveFailure(res, "No se pudo guardar la asignación."), requestId: res.requestId };
  }
  const select = form.querySelector("select[name='studentKey']");
  const res = await apiSend(`/eoschool/curriculum/accounts/${encodeURIComponent(account.userId)}/student`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ studentKey: select instanceof HTMLSelectElement ? select.value : "" })
  }, SAVE_OPTS);
  return { ok: res.status >= 200 && res.status < 300, message: saveFailure(res, "No se pudo guardar el niño."), requestId: res.requestId };
}
