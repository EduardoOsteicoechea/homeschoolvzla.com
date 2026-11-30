import { getCurriculumTreat, mountKeptTreat, rememberTreats, treatText } from "./eoschool-curriculum-treats.js";
import { mustLog } from "./dev-log.js";
const CONFETTI_COLORS = ["#e11d48", "#f59e0b", "#22c55e", "#3b82f6", "#a855f7", "#ec4899", "#14b8a6"];
let confettiRaf = 0;
let confettiParticles = [];
let confettiCanvas = null;
let confettiCtx = null;
function stopConfetti() {
  if (confettiRaf) {
    cancelAnimationFrame(confettiRaf);
    confettiRaf = 0;
  }
  confettiParticles = [];
  if (confettiCtx && confettiCanvas) {
    confettiCtx.clearRect(0, 0, confettiCanvas.width, confettiCanvas.height);
  }
}
function resizeConfettiCanvas(canvas) {
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const w = canvas.clientWidth;
  const h = canvas.clientHeight;
  canvas.width = Math.max(1, Math.floor(w * dpr));
  canvas.height = Math.max(1, Math.floor(h * dpr));
  const ctx = canvas.getContext("2d");
  if (ctx) {
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    confettiCtx = ctx;
  }
}
function spawnConfetti(canvas, count = 120) {
  const w = canvas.clientWidth;
  const h = canvas.clientHeight;
  const cx = w * 0.5;
  const cy = h * 0.28;
  for (let i = 0; i < count; i++) {
    const angle = Math.random() * Math.PI / 1.2 - Math.PI / 2.4;
    const speed = 4 + Math.random() * 9;
    confettiParticles.push({
      x: cx + (Math.random() - 0.5) * w * 0.2,
      y: cy,
      vx: Math.cos(angle) * speed * (Math.random() > 0.5 ? 1 : -1),
      vy: Math.sin(angle) * speed - 2,
      w: 0.25 + Math.random() * 0.45,
      h: 0.35 + Math.random() * 0.55,
      rot: Math.random() * Math.PI * 2,
      vr: (Math.random() - 0.5) * 0.35,
      color: CONFETTI_COLORS[i % CONFETTI_COLORS.length],
      life: 1
    });
  }
}
function tickConfetti() {
  if (!confettiCanvas || !confettiCtx) return;
  const ctx = confettiCtx;
  const w = confettiCanvas.clientWidth;
  const h = confettiCanvas.clientHeight;
  ctx.clearRect(0, 0, w, h);
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  const next = [];
  for (const p of confettiParticles) {
    p.vy += 0.18;
    p.vx *= 0.992;
    p.x += p.vx;
    p.y += p.vy;
    p.rot += p.vr;
    p.life -= 8e-3;
    if (p.life <= 0 || p.y > h + 2 * rem) continue;
    ctx.save();
    ctx.translate(p.x, p.y);
    ctx.rotate(p.rot);
    ctx.globalAlpha = Math.max(0, p.life);
    ctx.fillStyle = p.color;
    ctx.fillRect(-p.w * rem / 2, -p.h * rem / 2, p.w * rem, p.h * rem);
    ctx.restore();
    next.push(p);
  }
  confettiParticles = next;
  if (confettiParticles.length) {
    confettiRaf = requestAnimationFrame(tickConfetti);
  } else {
    confettiRaf = 0;
  }
}
function startConfetti(canvas) {
  stopConfetti();
  confettiCanvas = canvas;
  resizeConfettiCanvas(canvas);
  spawnConfetti(canvas);
  confettiRaf = requestAnimationFrame(tickConfetti);
}
function setPunchlineVisible(modal, visible) {
  const punch = modal.querySelector("[data-curriculum-treat-punchline]");
  const reveal = modal.querySelector("[data-curriculum-treat-reveal]");
  if (punch) punch.hidden = !visible;
  if (reveal) reveal.hidden = visible;
}
function fillTreat(modal, treat) {
  const kind = modal.querySelector("[data-curriculum-treat-kind]");
  const setup = modal.querySelector("[data-curriculum-treat-setup]");
  const punch = modal.querySelector("[data-curriculum-treat-punchline]");
  const reveal = modal.querySelector("[data-curriculum-treat-reveal]");
  if (kind) {
    kind.textContent = treat.kind === "riddle" ? "Adivinanza" : "Chiste";
  }
  if (setup) {
    const text = treat.setup.trim();
    setup.textContent = text || treat.punchline;
    setup.hidden = !text && treat.kind === "joke";
  }
  if (punch) {
    punch.textContent = treat.punchline;
  }
  const isRiddle = treat.kind === "riddle";
  if (isRiddle) {
    setPunchlineVisible(modal, false);
    if (reveal) {
      reveal.hidden = false;
      reveal.textContent = "Ver respuesta";
    }
  } else {
    setPunchlineVisible(modal, true);
    if (reveal) reveal.hidden = true;
    if (setup && !treat.setup.trim()) {
      setup.hidden = true;
    }
  }
}
function closeCurriculumTreatModal() {
  const modal = document.querySelector("[data-curriculum-treat-modal]");
  if (!modal) return;
  stopConfetti();
  modal.hidden = true;
  document.body.classList.remove("eoschool-curriculum-treat-open");
  setPunchlineVisible(modal, false);
}
async function openCurriculumTreatModal(dayId, sectionId) {
  const modal = document.querySelector("[data-curriculum-treat-modal]");
  if (!modal) return;
  const treat = await getCurriculumTreat(dayId, sectionId);
  rememberTreats(void 0, [`${dayId}:${sectionId}`]);
  const card = document.querySelector(
    `[data-curriculum-progress] [data-curriculum-day="${dayId}"] [data-curriculum-section="${sectionId}"] .eoschool-curriculum__subject-copy`
  );
  mountKeptTreat(card, treatText(treat));
  fillTreat(modal, treat);
  modal.hidden = false;
  document.body.classList.add("eoschool-curriculum-treat-open");
  const canvas = modal.querySelector("[data-curriculum-treat-confetti]");
  if (canvas) startConfetti(canvas);
  if (mustLog) {
    console.log("[curriculum.treat] open", { dayId, sectionId, kind: treat.kind, key: treat.key });
  }
  modal.querySelector("[data-curriculum-treat-close]")?.focus();
}
function bindCurriculumTreatModal() {
  const modal = document.querySelector("[data-curriculum-treat-modal]");
  if (!modal || modal.dataset.treatBound === "true") return;
  modal.dataset.treatBound = "true";
  modal.querySelectorAll("[data-curriculum-treat-close]").forEach((btn) => {
    btn.addEventListener("click", () => closeCurriculumTreatModal());
  });
  modal.querySelector("[data-curriculum-treat-reveal]")?.addEventListener("click", () => {
    setPunchlineVisible(modal, true);
  });
  modal.addEventListener("click", (ev) => {
    if (ev.target === modal) closeCurriculumTreatModal();
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !modal.hidden) {
      ev.stopPropagation();
      closeCurriculumTreatModal();
    }
  }, true);
  window.addEventListener("resize", () => {
    if (modal.hidden || !confettiCanvas) return;
    resizeConfettiCanvas(confettiCanvas);
  });
}
export {
  bindCurriculumTreatModal,
  closeCurriculumTreatModal,
  openCurriculumTreatModal
};
