import { apiRequest, apiSend, uploadFileWithProgress } from "./api.js";
const DEFAULT_CURRICULUM_STUDENT_KEY = "elias-osteicoechea";
const PROGRESS_PATH = "/eoschool/curriculum/progress";
const SECTIONS_PATH = "/eoschool/curriculum/progress/sections";
const STUDENTS_PATH = "/eoschool/curriculum/students";
const PORTFOLIO_PATH = "/eoschool/curriculum/portfolio-preview";
const SEMESTER_WORK_PATH = "/eoschool/curriculum/semester-work-preview";
const PROGRAM_PATH = "/eoschool/curriculum/program-preview";
async function fetchCurriculumProgress(studentKey = DEFAULT_CURRICULUM_STUDENT_KEY) {
  const q = new URLSearchParams({ studentKey });
  const { status, data, requestId } = await apiSend(
    `${PROGRESS_PATH}?${q}`,
    { method: "GET" }
  );
  if (status === 401 || status === 403 || status === 404) {
    return { ok: false, status, requestId };
  }
  if (status < 200 || status >= 300) {
    throw new Error(data.message || "No se pudo cargar el progreso.");
  }
  return { ok: true, data };
}
async function fetchCurriculumStudents() {
  const { status, data, requestId } = await apiSend(STUDENTS_PATH, {
    method: "GET"
  });
  if (status === 401 || status === 403 || status === 404) {
    return { ok: false, status, requestId };
  }
  if (status < 200 || status >= 300) {
    throw new Error(data.message || "No se pudo cargar la lista de estudiantes.");
  }
  return { ok: true, data };
}
async function createCurriculumStudent(input) {
  const body = new FormData();
  body.set("firstName", input.firstName);
  body.set("lastName", input.lastName);
  body.set("age", String(input.age));
  body.set("grade", input.grade);
  if (input.photo) body.set("photo", input.photo);
  const { status, data, requestId } = await apiSend(
    STUDENTS_PATH,
    { method: "POST", body },
    { timeoutMs: 12e4 }
  );
  if (status < 200 || status >= 300) {
    return { ok: false, error: data.message || "No se pudo registrar el estudiante.", requestId };
  }
  return { ok: true, student: data.student };
}
async function updateCurriculumStudent(studentKey, input) {
  const body = new FormData();
  if (input.firstName != null) body.set("firstName", input.firstName);
  if (input.lastName != null) body.set("lastName", input.lastName);
  if (input.age != null) body.set("age", String(input.age));
  if (input.grade != null) body.set("grade", input.grade);
  if (input.clearPhoto) body.set("clearPhoto", "true");
  if (input.photo) body.set("photo", input.photo);
  const { status, data, requestId } = await apiSend(
    `${STUDENTS_PATH}/${encodeURIComponent(studentKey)}`,
    { method: "PATCH", body },
    { timeoutMs: 12e4 }
  );
  if (status < 200 || status >= 300) {
    return { ok: false, error: data.message || "No se pudo actualizar el estudiante.", requestId };
  }
  return { ok: true, student: data.student };
}
async function deleteCurriculumStudent(studentKey) {
  const { status, data, requestId } = await apiSend(
    `${STUDENTS_PATH}/${encodeURIComponent(studentKey)}`,
    { method: "DELETE" }
  );
  if (status < 200 || status >= 300) {
    return { ok: false, error: data.message || "No se pudo eliminar el estudiante.", requestId };
  }
  return { ok: true };
}
async function patchCurriculumSection(input) {
  const { status, data, requestId } = await apiSend(SECTIONS_PATH, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input)
  });
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo guardar el progreso.");
    err.requestId = requestId;
    err.status = status;
    throw err;
  }
  return data;
}
async function putCurriculumSemesterWorks(input) {
  const { status, data, requestId } = await apiSend(
    "/eoschool/curriculum/semester-works",
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input)
    }
  );
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo guardar el trabajo semestral.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
async function putCurriculumOutings(input) {
  const { status, data, requestId } = await apiSend(
    "/eoschool/curriculum/outings",
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input)
    }
  );
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo guardar la planilla de salidas.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
async function uploadOutingImage(input) {
  const { status, data, requestId } = await uploadFileWithProgress(
    "/eoschool/curriculum/outings/image",
    input.photo,
    {
      field: "photo",
      fields: {
        studentKey: input.studentKey,
        outingId: input.outingId,
        kind: input.kind
      }
    }
  );
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo subir la imagen.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
async function deleteOutingImage(input) {
  const { status, data, requestId } = await apiSend(
    "/eoschool/curriculum/outings/image",
    {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input)
    }
  );
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo quitar la imagen.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
function outingImageURL(studentKey, outingId, kind, name) {
  const q = new URLSearchParams({ studentKey, outingId, kind, name });
  return `/api/eoschool/curriculum/outings/image?${q}`;
}
async function uploadCurriculumActivityPhoto(input) {
  const { status, data, requestId } = await uploadFileWithProgress(
    "/eoschool/curriculum/activities/photo",
    input.photo,
    {
      field: "photo",
      fields: {
        studentKey: input.studentKey,
        dayId: input.dayId,
        sectionId: input.sectionId,
        slot: input.slot == null ? "" : String(input.slot)
      },
      onProgress: input.onProgress
    }
  );
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo subir la foto.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
async function deleteCurriculumActivityPhoto(input) {
  const { status, data, requestId } = await apiSend(
    "/eoschool/curriculum/activities/photo",
    {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input)
    }
  );
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo borrar la foto.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
async function putCurriculumActivityRecord(input) {
  const { status, data, requestId } = await apiSend(
    "/eoschool/curriculum/activities/record",
    {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input)
    }
  );
  if (status === 403) {
    const err = new Error("La clave no es v\xE1lida.");
    err.requestId = requestId;
    err.keyRejected = true;
    throw err;
  }
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo guardar la lectura.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
async function patchCurriculumActivityScore(input) {
  const { status, data, requestId } = await apiSend(
    "/eoschool/curriculum/activities/score",
    {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input)
    }
  );
  if (status === 403) {
    const err = new Error("La clave no es v\xE1lida.");
    err.requestId = requestId;
    err.keyRejected = true;
    throw err;
  }
  if (status < 200 || status >= 300) {
    const err = new Error(data.message || "No se pudo guardar el puntaje.");
    err.requestId = requestId;
    throw err;
  }
  return data;
}
function curriculumActivityPhotoURL(studentKey, dayId, sectionId, name) {
  const q = new URLSearchParams({ studentKey, dayId, sectionId });
  if (name) q.set("name", name);
  return `/api/eoschool/curriculum/activities/photo?${q}`;
}
function base64ToBytes(b64) {
  const raw = atob(b64);
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
  return bytes;
}
async function fetchPortfolioSheets(studentKey, semester) {
  const q = new URLSearchParams({ studentKey, semester: String(semester) });
  const { status, data, requestId } = await apiSend(`/eoschool/curriculum/portfolio-sheets?${q}`, { method: "GET" });
  if (status < 200 || status >= 300) {
    return { ok: false, error: data.message || "No se pudieron cargar las hojas.", requestId };
  }
  return {
    ok: true,
    limit: Number(data.limit) || 29,
    sheets: Array.isArray(data.sheets) ? data.sheets : [],
    requestId
  };
}
function portfolioSheetImageURL(studentKey, day, section, sheet) {
  const q = new URLSearchParams({
    studentKey,
    day: String(day),
    section,
    sheet: String(sheet)
  });
  return `/api/eoschool/curriculum/portfolio-sheets/image?${q}`;
}
async function fetchSheetPdf(path, studentKey, semester, fallback, sheets) {
  const body = { studentKey, semester };
  if (Array.isArray(sheets)) body.sheets = sheets;
  const { status, data, requestId } = await apiRequest(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body)
  }, { timeoutMs: 180000 });
  if (status === 0) {
    const slow = data.error === "timeout";
    return { ok: false, error: slow ? "La solicitud tardó demasiado. Intenta de nuevo." : fallback, requestId };
  }
  if (status < 200 || status >= 300) {
    return { ok: false, error: data.message || fallback, requestId };
  }
  if (!data.pdf_base64) {
    return { ok: false, error: "Respuesta sin PDF.", requestId };
  }
  return { ok: true, pdfBytes: base64ToBytes(data.pdf_base64), requestId };
}
async function fetchCurriculumPortfolioPreview(studentKey, semester, sheets) {
  return fetchSheetPdf(PORTFOLIO_PATH, studentKey, semester, "No se pudo generar el portafolio.", sheets);
}
async function fetchCurriculumSemesterWorkPreview(studentKey, semester) {
  return fetchSheetPdf(SEMESTER_WORK_PATH, studentKey, semester, "No se pudo generar el trabajo semestral.");
}
async function fetchCurriculumProgramPreview() {
  const { getCsrf } = await import("./api.js");
  const csrf = await getCsrf();
  const res = await fetch(`/api${PROGRAM_PATH}`, {
    method: "POST",
    credentials: "include",
    headers: {
      Accept: "application/pdf, application/json",
      "X-CSRF-Token": csrf
    }
  });
  const requestId = res.headers.get("X-Request-ID") || void 0;
  if (!res.ok) {
    let message = "No se pudo generar el PDF del programa.";
    try {
      const err = await res.json();
      if (err.message) message = err.message;
    } catch {
    }
    return { ok: false, error: message, requestId };
  }
  const ctype = res.headers.get("Content-Type") || "";
  if (ctype.includes("application/pdf")) {
    const buf = await res.arrayBuffer();
    return { ok: true, pdfBytes: new Uint8Array(buf), requestId };
  }
  try {
    const data = await res.json();
    if (data.pdf_base64) {
      return { ok: true, pdfBytes: base64ToBytes(data.pdf_base64), requestId };
    }
    return { ok: false, error: data.message || "Respuesta sin PDF.", requestId };
  } catch {
    return { ok: false, error: "Respuesta inv\xE1lida.", requestId };
  }
}
export {
  DEFAULT_CURRICULUM_STUDENT_KEY,
  createCurriculumStudent,
  curriculumActivityPhotoURL,
  deleteCurriculumActivityPhoto,
  deleteCurriculumStudent,
  deleteOutingImage,
  fetchCurriculumPortfolioPreview,
  fetchPortfolioSheets,
  portfolioSheetImageURL,
  fetchCurriculumSemesterWorkPreview,
  fetchCurriculumProgramPreview,
  fetchCurriculumProgress,
  fetchCurriculumStudents,
  outingImageURL,
  patchCurriculumActivityScore,
  patchCurriculumSection,
  putCurriculumActivityRecord,
  putCurriculumOutings,
  putCurriculumSemesterWorks,
  updateCurriculumStudent,
  uploadCurriculumActivityPhoto,
  uploadOutingImage
};
