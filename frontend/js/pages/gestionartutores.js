import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";

const ROLE_LABEL = { tutor: "Tutor", student: "Estudiante", coordinator: "Coordinador" };
const ROLE_ORDER = ["tutor", "coordinator", "student"];

onAstroPageLoad("eoschool-tutors", async () => {
  const root = document.querySelector("[data-tutors]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const list = root?.querySelector("[data-list]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    banner.textContent = "Cargando…";
  }
  const access = await requireService("homescool", { requireSubscription: true });
  await refreshAuthSession();
  if (!access.sessionOk || !access.access.allowed || !isPlatformAdmin()) {
    if (banner instanceof HTMLElement) {
      banner.textContent = !access.sessionOk ? "Inicia sesión para continuar." : "Solo el administrador puede gestionar tutores.";
    }
    setHidden(gate, false);
    setHidden(list, true);
    return;
  }
  setHidden(gate, true);
  setHidden(list, false);
  await reload(banner, list);
});

async function reload(banner, list) {
  const { status, data, requestId } = await apiSend("/eoschool/curriculum/tutors", {
    method: "GET"
  });
  if (status < 200 || status >= 300) {
    apiFail("No se pudo cargar las cuentas.", { requestId });
    return;
  }
  const accounts = (data.accounts || []).slice().sort((a, b) => ROLE_ORDER.indexOf(a.role) - ROLE_ORDER.indexOf(b.role));
  const students = data.students || [];
  if (banner instanceof HTMLElement) {
    banner.textContent = accounts.length
      ? `${accounts.length} cuenta(s). Al tutor se le marcan niños. Al coordinador, tutores.`
      : "Todavía no hay tutores, estudiantes ni coordinadores.";
  }
  if (!(list instanceof HTMLElement)) return;
  list.replaceChildren();
  for (const account of accounts) {
    list.appendChild(renderAccount(account, accounts, students, banner, list));
  }
}

function renderAccount(account, accounts, students, banner, list) {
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
  card.appendChild(head);
  const form = document.createElement("form");
  form.className = "eoschool-tutors__form";
  if (account.role === "tutor") fillStudents(form, account, students);
  else if (account.role === "coordinator") fillTutors(form, account, accounts);
  else fillChild(form, account, students);
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const save = form.querySelector("button[type='submit']");
    if (save instanceof HTMLButtonElement) save.disabled = true;
    const saved = await saveAccount(account, form);
    if (!saved.ok) {
      apiFail(saved.message, { requestId: saved.requestId });
      if (save instanceof HTMLButtonElement) save.disabled = false;
      return;
    }
    if (banner instanceof HTMLElement) banner.textContent = `Asignación guardada para ${account.email}.`;
    await reload(banner, list);
  });
  card.appendChild(form);
  return card;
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
    });
    return { ok: res.status >= 200 && res.status < 300, message: res.data?.message || "No se pudo guardar la asignación.", requestId: res.requestId };
  }
  if (account.role === "coordinator") {
    const tutorIds = Array.from(form.querySelectorAll('input[name="tutorId"]:checked')).map((el) => el.value);
    const res = await apiSend(`/eoschool/curriculum/accounts/${encodeURIComponent(account.userId)}/tutors`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ tutorIds })
    });
    return { ok: res.status >= 200 && res.status < 300, message: res.data?.message || "No se pudo guardar la asignación.", requestId: res.requestId };
  }
  const select = form.querySelector("select[name='studentKey']");
  const res = await apiSend(`/eoschool/curriculum/accounts/${encodeURIComponent(account.userId)}/student`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ studentKey: select instanceof HTMLSelectElement ? select.value : "" })
  });
  return { ok: res.status >= 200 && res.status < 300, message: res.data?.message || "No se pudo guardar el niño.", requestId: res.requestId };
}
