import { shellReady, firstStudentKey } from "/js/app.js?v=3";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import {
  deleteOutingImage,
  fetchCurriculumProgress,
  fetchCurriculumStudents,
  outingImageURL,
  putCurriculumOutings,
  uploadOutingImage
} from "/js/lib/eoschool-curriculum-api.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";
function fileBin() {
  return { drawings: [], photos: [] };
}
function thumb(src, label, onRemove) {
  const wrap = document.createElement("div");
  wrap.className = "eoschool-salidas__thumb";
  wrap.dataset.loading = "true";
  const frame = document.createElement("div");
  frame.className = "eoschool-salidas__frame";
  frame.setAttribute("role", "status");
  frame.setAttribute("aria-live", "polite");
  frame.setAttribute("aria-busy", "true");
  frame.setAttribute("aria-label", "Cargando");
  const img = document.createElement("img");
  img.alt = label;
  const spinner = document.createElement("span");
  spinner.className = "eoschool-salidas__spinner";
  spinner.setAttribute("aria-hidden", "true");
  function done() {
    delete wrap.dataset.loading;
    frame.removeAttribute("aria-busy");
    frame.setAttribute("aria-label", label);
  }
  img.addEventListener("load", done);
  img.addEventListener("error", done);
  img.src = src;
  if (img.complete) done();
  frame.append(img, spinner);
  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "button";
  remove.textContent = "Quitar";
  remove.addEventListener("click", () => {
    wrap.remove();
    onRemove();
  });
  wrap.append(frame, remove);
  return wrap;
}
function imageField(card, label, kind, names, studentKey, outingId) {
  const block = document.createElement("div");
  block.className = "eoschool-salidas__images";
  const caption = document.createElement("p");
  caption.textContent = label;
  const strip = document.createElement("div");
  strip.className = "eoschool-salidas__strip";
  const input = document.createElement("input");
  input.type = "file";
  input.name = kind;
  input.accept = "image/*";
  input.multiple = true;
  const pending = card.pendingFiles ?? fileBin();
  card.pendingFiles = pending;
  for (const name of names) {
    strip.append(
      thumb(outingImageURL(studentKey, outingId, kind, name), label, () => {
        void deleteOutingImage({ studentKey, outingId, kind, name }).then(() => strip.querySelector(`[data-name="${name}"]`)?.remove()).catch((err) => {
          const requestId = err && typeof err === "object" && "requestId" in err ? String(err.requestId ?? "") : "";
          apiFail(err instanceof Error ? err.message : "No se pudo quitar la imagen.", { requestId });
        });
      })
    );
    strip.lastElementChild?.setAttribute("data-name", name);
  }
  input.addEventListener("change", () => {
    const files = Array.from(input.files ?? []);
    pending[kind === "drawing" ? "drawings" : "photos"].push(...files);
    for (const file of files) {
      const url = URL.createObjectURL(file);
      strip.append(
        thumb(url, file.name, () => {
          const list = pending[kind === "drawing" ? "drawings" : "photos"];
          const index = list.indexOf(file);
          if (index >= 0) list.splice(index, 1);
          URL.revokeObjectURL(url);
        })
      );
    }
    input.value = "";
  });
  block.append(caption, input, strip);
  card.append(block);
}
function field(label, name, value) {
  const wrap = document.createElement("label");
  wrap.textContent = label;
  const input = document.createElement("input");
  input.name = name;
  input.value = value;
  input.autocomplete = "off";
  if (name === "date") input.type = "date";
  if (name === "semester") {
    input.remove();
    const select = document.createElement("select");
    select.name = name;
    for (const semester of [1, 2]) {
      const option = document.createElement("option");
      option.value = String(semester);
      option.textContent = semester === 1 ? "1.er semestre" : "2.\xBA semestre";
      if (String(semester) === value) option.selected = true;
      select.append(option);
    }
    wrap.append(select);
    return wrap;
  }
  input.maxLength = name === "date" ? 10 : 200;
  wrap.append(input);
  return wrap;
}
function renderRow(host, row, studentKey) {
  const card = document.createElement("div");
  card.className = "eoschool-salidas__row";
  if (row.id) card.dataset.outingId = row.id;
  card.pendingFiles = fileBin();
  card.append(
    field("Fecha", "date", row.date ?? ""),
    field("Semestre", "semester", String(row.semester ?? 1)),
    field("Entidad o lugar visitado", "place", row.place ?? ""),
    field("Objetivo de la salida", "objective", row.objective ?? ""),
    field("Asignatura relacionada", "subject", row.subject ?? ""),
    field("Evaluaci\xF3n o aspectos significativos", "notes", row.notes ?? "")
  );
  imageField(card, "Dibujos", "drawing", row.drawings ?? [], studentKey, row.id ?? "");
  imageField(card, "Fotos", "photo", row.photos ?? [], studentKey, row.id ?? "");
  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "button";
  remove.textContent = "Quitar fila";
  remove.addEventListener("click", () => card.remove());
  card.append(remove);
  host.append(card);
}
function readRows(host) {
  const rows = [];
  for (const card of host.querySelectorAll(".eoschool-salidas__row")) {
    const value = (name) => (card.querySelector(`[name="${name}"]`)?.value ?? "").trim();
    const date = value("date");
    const place = value("place");
    const objective = value("objective");
    const subject = value("subject");
    const notes = value("notes");
    if (!date && !place && !objective && !subject && !notes) continue;
    if (!date || !place || !objective || !subject || !notes) return { ok: false };
    rows.push({
      id: card.dataset.outingId,
      date,
      semester: Number(value("semester")) || 1,
      place,
      objective,
      subject,
      notes
    });
  }
  return { ok: true, rows };
}
onAstroPageLoad("eoschool-salidas", async () => {
  const root = document.querySelector("[data-salidas]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const authed = root?.querySelector("[data-authed]");
  const select = root?.querySelector("[data-student-select]");
  const meta = root?.querySelector("[data-student-meta]");
  const year = root?.querySelector("[data-year]");
  const rows = root?.querySelector("[data-rows]");
  const statusEl = root?.querySelector("[data-status]");
  if (banner instanceof HTMLElement) setBanner(banner, "Cargando\u2026");
  const access = await requireService("homescool", { requireSubscription: true });
  if (!access.sessionOk || !access.access.allowed) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, access.sessionOk ? "Necesitas suscripci\xF3n Homescool." : "Inicia sesi\xF3n para continuar.");
    }
    setHidden(gate, false);
    setHidden(authed, true);
    return;
  }
  setHidden(gate, true);
  setHidden(authed, false);
  if (banner instanceof HTMLElement) banner.hidden = true;
  if (!select || !rows || !year) return;
  const students = await fetchCurriculumStudents();
  const list = students.ok ? students.data.students : [];
  select.replaceChildren();
  for (const student of list) {
    const option = document.createElement("option");
    option.value = student.studentKey;
    option.textContent = student.displayName || student.studentKey;
    select.append(option);
  }
  syncStudentSelect(select);
  async function load() {
    rows.replaceChildren();
    const loaded = await fetchCurriculumProgress(select.value);
    if (!loaded.ok) {
      apiFail("No se pudo abrir la planilla.", { requestId: loaded.requestId });
      return;
    }
    const student = loaded.data.student;
    if (meta) meta.textContent = `${student.displayName}. Grado: ${student.grade}.`;
    year.value = loaded.data.outingYear || "";
    const saved = loaded.data.outings ?? [];
    if (saved.length === 0) renderRow(rows, {}, select.value);
    for (const row of saved) renderRow(rows, row, select.value);
    if (statusEl) statusEl.textContent = saved.length === 0 ? "Todav\xEDa no hay filas guardadas." : `${saved.length} filas en eoschool.`;
  }
  select.addEventListener("change", () => {
    void load().catch((err) => {
      apiFail(err instanceof Error ? err.message : "No se pudo abrir la planilla.");
    });
  });
  root?.querySelector("[data-add]")?.addEventListener("click", () => renderRow(rows, {}, select.value));
  root?.querySelector("[data-save]")?.addEventListener("click", () => {
    const cards = Array.from(rows.querySelectorAll(".eoschool-salidas__row"));
    const parsed = readRows(rows);
    if (!parsed.ok) {
      apiFail("Cada fila necesita fecha, lugar, objetivo, materia y qué se aprendió.", { local: true });
      return;
    }
    const filled = cards.filter((card) => {
      const value = (name) => (card.querySelector(`[name="${name}"]`)?.value ?? "").trim();
      return Boolean(value("date") || value("place") || value("objective") || value("subject") || value("notes"));
    });
    void putCurriculumOutings({ studentKey: select.value, year: year.value.trim(), outings: parsed.rows }).then(async (saved) => {
      const stored = saved.outings ?? [];
      for (let i = 0; i < filled.length; i++) {
        const outingId = stored[i]?.id;
        const bin = filled[i].pendingFiles;
        if (!outingId || !bin) continue;
        for (const file of bin.drawings) {
          await uploadOutingImage({ studentKey: select.value, outingId, kind: "drawing", photo: file });
        }
        for (const file of bin.photos) {
          await uploadOutingImage({ studentKey: select.value, outingId, kind: "photo", photo: file });
        }
      }
      if (statusEl) statusEl.textContent = "Planilla guardada en eoschool.";
      await load();
    }).catch((err) => {
      const requestId = err && typeof err === "object" && "requestId" in err ? String(err.requestId ?? "") : "";
      apiFail(err instanceof Error ? err.message : "No se pudo guardar la planilla.", { requestId });
    });
  });
  if (select.value) await load();
});
