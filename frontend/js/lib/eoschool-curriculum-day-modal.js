import { showErrorModal } from "./error-modal.js";
import { clonePdfBytes, downloadPdfBytes } from "./homescool-pdf-preview.js";
import { AI_FROM_PLAN_DAY } from "./eoschool-ai-signature.js";
import {
  fetchMppeDaySheet
} from "./mppe-curriculum-day-sheet.js";
import { fetchClassRetryPdf, fetchMppeDayPdfPreview } from "./mppe-curriculum-pdf-preview.js";
import { DEFAULT_CURRICULUM_STUDENT_KEY } from "./eoschool-curriculum-api.js";
import { getCurriculumTreat, rememberedTreats, treatText } from "./eoschool-curriculum-treats.js";
import { dayPacketHref, dayPacketName } from "./eoschool-day38-packet.js";
import { mustLog } from "./dev-log.js";
import { dayHasActivityPhotos, printCardEvaluations, renderCurriculumActivity } from "./eoschool-curriculum-activity.js";
let sheetCache = /* @__PURE__ */ new Map();
let activePdfBytes = null;
let activePdfName = "dia-mppe.pdf";
let pdfPreviewSeq = 0;
let openDayCard = null;
const CLASS_RETRY_DAYS = /* @__PURE__ */ new Set([40]);
function syncRetryButton(modal, card) {
  const btn = modal.querySelector("[data-curriculum-modal-retry]");
  if (!btn) return;
  const planDay = parsePlanDay(card);
  const dayId = card.dataset.curriculumDay ?? "";
  btn.hidden = !(CLASS_RETRY_DAYS.has(planDay) && dayHasActivityPhotos(dayId));
}
async function downloadRetryPdf(card, btn) {
  const planDay = parsePlanDay(card);
  const root = document.querySelector("[data-curriculum-progress]");
  const studentKey = root?.dataset.curriculumStudentKey || DEFAULT_CURRICULUM_STUDENT_KEY;
  btn.disabled = true;
  try {
    const result = await fetchClassRetryPdf(studentKey, planDay);
    if (!result.ok || !result.pdfBytes?.byteLength) {
      showErrorModal({
        message: result.error ?? "No se pudo generar el repaso.",
        requestId: result.requestId
      });
      return;
    }
    downloadPdfBytes(result.pdfBytes, result.filename || `dia-${planDay}-repaso.pdf`);
  } finally {
    btn.disabled = false;
  }
}
function pdfActionButtons(modal) {
  return [
    modal.querySelector("[data-curriculum-modal-preview]"),
    modal.querySelector("[data-curriculum-modal-download]")
  ].filter((btn) => btn instanceof HTMLButtonElement);
}
function setPdfActionsEnabled(modal, enabled) {
  for (const btn of pdfActionButtons(modal)) btn.disabled = !enabled;
}
function openPdfPreview(bytes) {
  const copy = new Uint8Array(bytes.byteLength);
  copy.set(bytes);
  const url = URL.createObjectURL(new Blob([copy], { type: "application/pdf" }));
  const opened = window.open(url, "_blank", "noopener");
  window.setTimeout(() => URL.revokeObjectURL(url), 6e4);
  if (!opened) showErrorModal({ message: "No se pudo abrir la vista previa del PDF.", local: true });
}
function setPdfPanelLoading(modal, loading) {
  const loader = modal.querySelector("[data-curriculum-modal-pdf-loading]");
  const host = modal.querySelector("[data-curriculum-modal-pdf]");
  if (loader) loader.hidden = !loading;
  if (host) host.toggleAttribute("data-pdf-loading", loading);
  if (loading) setPdfActionsEnabled(modal, false);
}
function parsePlanDay(card) {
  const raw = card.dataset.planDay;
  const n = raw ? Number.parseInt(raw, 10) : Number.NaN;
  return Number.isFinite(n) ? n : 0;
}
async function showPackedDayPdf(modal, href, seq, isStale) {
  const host = modal.querySelector("[data-curriculum-modal-pdf]");
  const empty = modal.querySelector("[data-curriculum-modal-pdf-empty]");
  if (!host) return false;
  let response = null;
  try {
    response = await fetch(href);
    if (!response.ok && response.status >= 500) response = await fetch(href);
  } catch {
    try {
      response = await fetch(href);
    } catch {
      response = null;
    }
  }
  if (isStale()) return true;
  if (!response || !response.ok) {
    setPdfPanelLoading(modal, false);
    if (empty) {
      empty.hidden = false;
      empty.textContent = "La hoja no cargó. Vuelve a abrir el día.";
    }
    setPdfActionsEnabled(modal, false);
    return false;
  }
  const bytes = new Uint8Array(await response.arrayBuffer());
  if (isStale()) return true;
  if (!bytes.byteLength) return false;
  activePdfBytes = clonePdfBytes(bytes);
  activePdfName = dayPacketName(href);
  if (empty) empty.hidden = true;
  if (isStale()) return true;
  setPdfPanelLoading(modal, false);
  setPdfActionsEnabled(modal, Boolean(activePdfBytes?.byteLength));
  if (mustLog) console.log("[curriculum-day-modal] packet ready", { href, bytes: bytes.byteLength, seq });
  return true;
}
async function loadDaySheet(planDay) {
  const sheet = await fetchMppeDaySheet(planDay);
  if (!sheet) return null;
  const key = `${sheet.version ?? 1}:${planDay}`;
  const hit = sheetCache.get(key);
  if (hit) return hit;
  sheetCache.set(key, sheet);
  return sheet;
}
function splitLearnings(learning) {
  const parts = learning.split("\xB7").map((p) => p.trim()).filter(Boolean);
  return parts.length ? parts : learning.trim() ? [learning.trim()] : [];
}
function paintCopy(target, text, empty) {
  target.replaceChildren();
  const p = document.createElement("p");
  p.className = "eoschool-curriculum-modal__copy";
  p.textContent = text || empty;
  target.append(p);
}
function paintTema(target, section) {
  const text = section?.topicShort?.trim() || section?.objective?.trim() || "";
  paintCopy(target, text, "Sin tema para esta \xE1rea.");
}
function paintAprendizajes(target, section) {
  target.replaceChildren();
  const items = section ? splitLearnings(section.learning) : [];
  if (!items.length) {
    paintCopy(target, "", "Sin aprendizajes para esta \xE1rea.");
    return;
  }
  const ul = document.createElement("ul");
  ul.className = "eoschool-curriculum-modal__list";
  for (const item of items) {
    const li = document.createElement("li");
    li.textContent = item;
    ul.append(li);
  }
  target.append(ul);
}
function setModalSectionContent(modal, card, sectionId, sheet) {
  const tema = modal.querySelector("[data-curriculum-modal-tema]");
  const learn = modal.querySelector("[data-curriculum-modal-aprendizajes]");
  if (!tema || !learn) return;
  const fromSheet = sheet?.sections.find((s) => s.id === sectionId);
  if (fromSheet) {
    paintTema(tema, fromSheet);
    paintAprendizajes(learn, fromSheet);
    // void appendClassTreat(learn, card, sectionId);
    return;
  }
  const source = card.querySelector(`[data-curriculum-section="${sectionId}"]`);
  const objective = source?.querySelector(".eoschool-curriculum__objective");
  const learnings = source?.querySelector(".eoschool-curriculum__learnings");
  const objectiveText = objective?.textContent?.replace(/^\s*Objetivo\s*/i, "").trim() || "";
  paintCopy(tema, objectiveText, "Sin tema para esta \xE1rea.");
  if (learnings) {
    learn.replaceChildren(learnings.cloneNode(true));
  } else {
    paintAprendizajes(learn, void 0);
  }
  // Premios apagados por ahora.
  // void appendClassTreat(learn, card, sectionId);
}
async function appendClassTreat(learn, card, sectionId) {
  const dayId = card?.dataset.curriculumDay;
  if (!dayId || !sectionId || !learn) return;
  const key = `${dayId}:${sectionId}`;
  const studentKey = document.querySelector("[data-curriculum-progress]")?.dataset.curriculumStudentKey || DEFAULT_CURRICULUM_STUDENT_KEY;
  const marked = card.querySelector(`[data-curriculum-section="${sectionId}"]`)?.classList.contains("eoschool-curriculum__subject--done");
  if (!marked && !rememberedTreats(studentKey).includes(key)) return;
  learn.dataset.curriculumTreatFor = key;
  const treat = await getCurriculumTreat(dayId, sectionId);
  if (learn.dataset.curriculumTreatFor !== key) return;
  const text = treatText(treat);
  if (!text) return;
  let line = learn.querySelector("[data-curriculum-treat-kept]");
  if (!line) {
    line = document.createElement("p");
    line.className = "eoschool-curriculum-treat__kept";
    line.dataset.curriculumTreatKept = "true";
    learn.append(line);
  }
  line.textContent = text;
}
async function showDayPdf(modal, sheet) {
  const host = modal.querySelector("[data-curriculum-modal-pdf]");
  const empty = modal.querySelector("[data-curriculum-modal-pdf-empty]");
  if (!host) return;
  const seq = ++pdfPreviewSeq;
  const isStale = () => seq !== pdfPreviewSeq;
  host.replaceChildren();
  activePdfBytes = null;
  setPdfPanelLoading(modal, false);
  if (!sheet) {
    if (empty) {
      empty.hidden = false;
      empty.textContent = "Hoja del d\xEDa en preparaci\xF3n.";
    }
    setPdfActionsEnabled(modal, false);
    return;
  }
  if (empty) empty.hidden = true;
  setPdfPanelLoading(modal, true);
  const packetHref = dayPacketHref(sheet.planDay);
  if (packetHref) {
    await showPackedDayPdf(modal, packetHref, seq, isStale);
    return;
  }
  const preview = await fetchMppeDayPdfPreview(sheet);
  if (isStale()) return;
  if (!preview.ok || !preview.pdfBytes?.byteLength) {
    setPdfPanelLoading(modal, false);
    showErrorModal({
      message: preview.error ?? "No se pudo generar la hoja PDF del d\xEDa.",
      requestId: preview.requestId
    });
    if (empty) {
      empty.hidden = false;
      empty.textContent = "No se pudo generar el PDF (5 materias en una hoja). Inicia sesi\xF3n con acceso Homescool para la vista previa.";
    }
    setPdfActionsEnabled(modal, false);
    return;
  }
  activePdfBytes = clonePdfBytes(preview.pdfBytes);
  activePdfName = `dia-${sheet.planDay}-mppe.pdf`;
  if (isStale()) return;
  setPdfPanelLoading(modal, false);
  setPdfActionsEnabled(modal, Boolean(activePdfBytes?.byteLength));
}
function closeModal(modal) {
  pdfPreviewSeq += 1;
  setPdfPanelLoading(modal, false);
  modal.hidden = true;
  document.body.classList.remove("eoschool-curriculum-modal-open");
  const host = modal.querySelector("[data-curriculum-modal-pdf]");
  if (host) host.replaceChildren();
  activePdfBytes = null;
}
function openModal(card) {
  const modal = document.querySelector("[data-curriculum-day-modal]");
  if (!modal) return;
  const planDay = parsePlanDay(card);
  const dayId = card.dataset.curriculumDay ?? "";
  const titleEl = modal.querySelector("[data-curriculum-modal-title]");
  const scheduledRaw = card.dataset.curriculumScheduled?.split(",").map((s) => s.trim()) ?? [];
  const dayKind = card.dataset.curriculumDayKind ?? "teach";
  if (titleEl) {
    const dayNumber = planDay ? String(planDay) : dayId.replace(/^d/, "");
    const base = `D\xEDa ${dayNumber}`;
    let label = base;
    if (dayKind === "holiday") {
      const holidayName = card.dataset.holidayName?.trim();
      label = holidayName ? `${base} \xB7 Feriado \u2014 ${holidayName}` : `${base} \xB7 Feriado`;
    } else if (dayKind === "exposition") {
      label = `${base} \xB7 Exposiciones`;
    }
    titleEl.textContent = dayNumber || "\u2014";
    titleEl.setAttribute("aria-label", label);
  }
  modal.hidden = false;
  openDayCard = card;
  syncRetryButton(modal, card);
  document.body.classList.add("eoschool-curriculum-modal-open");
  const tabs = modal.querySelectorAll("[data-curriculum-modal-tab]");
  let sheet = null;
  const loadPromise = planDay ? loadDaySheet(planDay) : Promise.resolve(null);
  loadPromise.then((loaded) => {
    sheet = loaded;
    const scheduled = loaded?.scheduledSections?.length ? [...loaded.scheduledSections] : scheduledRaw.length ? [...scheduledRaw] : loaded?.sections.map((s) => s.id) ?? ["bib"];
    const week = Number(card.dataset.curriculumWeek || "0");
    if (week >= 8 && dayKind !== "holiday" && !scheduled.includes("eng")) scheduled.push("eng");
    const planDayNum = Number(card.dataset.planDay || "0");
    if (planDayNum >= AI_FROM_PLAN_DAY && dayKind !== "holiday" && !scheduled.includes("ia")) {
      scheduled.push("ia");
    }
    tabs.forEach((tab) => {
      const sid = tab.dataset.curriculumModalTab;
      const has = scheduled.includes(sid);
      tab.disabled = !has;
      tab.hidden = !has;
      tab.classList.toggle("eoschool-curriculum-modal__tab--no-class", !has);
    });
    void showDayPdf(modal, loaded);
    const first = scheduled[0] ?? "bib";
    activateTab(modal, card, first, loaded);
  }).catch((err) => {
    showErrorModal({
      message: err instanceof Error ? err.message : "No se pudo cargar la hoja del d\xEDa."
    });
  });
  tabs.forEach((tab) => {
    tab.onclick = () => {
      const sid = tab.dataset.curriculumModalTab;
      activateTab(modal, card, sid, sheet);
    };
  });
}
function activateTab(modal, card, sectionId, sheet) {
  modal.querySelectorAll("[data-curriculum-modal-tab]").forEach((tab) => {
    const active = tab.dataset.curriculumModalTab === sectionId;
    tab.setAttribute("aria-selected", active ? "true" : "false");
    tab.classList.toggle("eoschool-curriculum-modal__tab--active", active);
  });
  setModalSectionContent(modal, card, sectionId, sheet);
  renderCurriculumActivity(modal, card, sectionId);
}
function bindCurriculumDayModalShell(modal) {
  if (modal.dataset.curriculumModalBound === "true") return;
  modal.dataset.curriculumModalBound = "true";
  modal.querySelector("[data-curriculum-modal-close]")?.addEventListener("click", () => {
    closeModal(modal);
  });
  modal.querySelector("[data-curriculum-modal-download]")?.addEventListener("click", (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    const btn = ev.currentTarget;
    if (btn instanceof HTMLButtonElement && btn.disabled) return;
    if (!activePdfBytes?.byteLength) return;
    downloadPdfBytes(clonePdfBytes(activePdfBytes), activePdfName);
  });
  modal.querySelector("[data-curriculum-modal-preview]")?.addEventListener("click", (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    const btn = ev.currentTarget;
    if (btn instanceof HTMLButtonElement && btn.disabled) return;
    if (!activePdfBytes?.byteLength) return;
    if (mustLog) console.log("[curriculum-day-modal] preview", { name: activePdfName });
    openPdfPreview(activePdfBytes);
  });
  modal.querySelector("[data-curriculum-modal-retry]")?.addEventListener("click", (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    const btn = ev.currentTarget;
    if (!(btn instanceof HTMLButtonElement) || btn.disabled || btn.hidden || !openDayCard) return;
    void downloadRetryPdf(openDayCard, btn);
  });
  modal.querySelector("[data-curriculum-modal-print-evals]")?.addEventListener("click", (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    if (!openDayCard) return;
    printCardEvaluations(openDayCard);
  });
  modal.addEventListener("click", (ev) => {
    if (ev.target === modal) closeModal(modal);
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !modal.hidden) closeModal(modal);
  });
}
function initCurriculumDayModal(root) {
  const modal = document.querySelector("[data-curriculum-day-modal]");
  if (modal) {
    bindCurriculumDayModalShell(modal);
  }
  if (!root) return;
  if (root.dataset.dayModalBound === "true") return;
  root.dataset.dayModalBound = "true";
  root.addEventListener("click", (ev) => {
    const target = ev.target;
    if (target instanceof HTMLElement && (target.closest("[data-curriculum-subject-toggle]") || target.closest("[data-expo-route]") || target.closest("[data-eng-sheet]"))) {
      ev.stopPropagation();
      return;
    }
    const opener = target instanceof Element ? target.closest("[data-curriculum-day-bubble], [data-curriculum-day-open]") : null;
    const card = opener?.closest("[data-curriculum-day]") ?? null;
    if (!card) return;
    if (mustLog) console.log("[curriculum-day-modal] open", { day: card.dataset.curriculumDay });
    openModal(card);
  });
}
export {
  bindCurriculumDayModalShell,
  initCurriculumDayModal
};
