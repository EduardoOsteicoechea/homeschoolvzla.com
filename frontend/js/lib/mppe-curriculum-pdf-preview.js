import { apiRequest } from "./api.js";
function base64ToBytes(b64) {
  const raw = atob(b64);
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
  return bytes;
}
async function fetchMppeDayPdfPreview(sheet) {
  const { status, data, requestId } = await apiRequest(
    "/api/eoschool/curriculum/day-preview",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(sheet)
    }
  );
  if (status < 200 || status >= 300) {
    return {
      ok: false,
      error: data.message ?? "No se pudo generar el PDF del d\xEDa.",
      requestId
    };
  }
  if (!data.pdf_base64) {
    return { ok: false, error: "Respuesta sin PDF.", requestId };
  }
  return {
    ok: true,
    pdfBytes: base64ToBytes(data.pdf_base64),
    pageWidthMm: data.page_width_mm,
    pageHeightMm: data.page_height_mm,
    requestId
  };
}
async function fetchMppeWeekPdfPreview(sheets) {
  const { status, data, requestId } = await apiRequest(
    "/api/eoschool/curriculum/week-preview",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ days: sheets })
    }
  );
  if (status < 200 || status >= 300) {
    return {
      ok: false,
      error: data.message ?? "No se pudo generar el PDF de la semana.",
      requestId
    };
  }
  if (!data.pdf_base64) {
    return { ok: false, error: "Respuesta sin PDF.", requestId };
  }
  return {
    ok: true,
    pdfBytes: base64ToBytes(data.pdf_base64),
    requestId
  };
}
async function fetchClassRetryPdf(studentKey, planDay) {
  const { status, data, requestId } = await apiRequest(
    "/api/eoschool/curriculum/class-retry",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ studentKey, planDay })
    }
  );
  if (status === 409) {
    return { ok: false, status, error: "Sube las fotos del d\xEDa antes de generar el repaso.", requestId };
  }
  if (status === 404) {
    return { ok: false, status, error: "Esta clase no tiene hoja para rehacer.", requestId };
  }
  if (status < 200 || status >= 300) {
    return {
      ok: false,
      status,
      error: data.message || "No se pudo generar el repaso.",
      requestId
    };
  }
  if (!data.pdf_base64) {
    return { ok: false, status, error: "Respuesta sin PDF.", requestId };
  }
  return {
    ok: true,
    status,
    pdfBytes: base64ToBytes(data.pdf_base64),
    filename: data.filename || `dia-${planDay}-repaso.pdf`,
    requestId
  };
}
export {
  fetchClassRetryPdf,
  fetchMppeDayPdfPreview,
  fetchMppeWeekPdfPreview
};
