const WAIT_MIN_MS = 5000;
const WAIT_MAX_MS = 20000;
const ARM_MS = 5000;

const handles = new WeakMap();

const COPY = {
  waiting: "Espere mientras se habilita la verificación…",
  ready: "Marque la casilla para habilitar el botón.",
  armed: "Pulse el botón en los próximos 5 segundos.",
  check: "No soy un robot",
};

function randomWaitMs() {
  return WAIT_MIN_MS + Math.floor(Math.random() * (WAIT_MAX_MS - WAIT_MIN_MS + 1));
}

export function isAntibotArmed(button) {
  if (!button || !button.hasAttribute("data-antibot-action")) return true;
  return handles.get(button)?.isArmed() ?? false;
}

export function consumeAntibot(button) {
  handles.get(button)?.consume();
}

export function attachAntibot(actionButton) {
  const existing = handles.get(actionButton);
  if (existing) return existing;

  const root = document.createElement("div");
  root.className = "antibot";
  root.dataset.antibot = "true";

  const bar = document.createElement("div");
  bar.className = "antibot-bar";
  bar.setAttribute("role", "progressbar");
  bar.setAttribute("aria-valuemin", "0");
  bar.setAttribute("aria-valuemax", "100");
  bar.setAttribute("aria-valuenow", "0");

  const fill = document.createElement("div");
  fill.className = "antibot-bar-fill";
  bar.append(fill);

  const status = document.createElement("p");
  status.className = "antibot-status";
  status.dataset.antibotStatus = "true";

  const checkWrap = document.createElement("label");
  checkWrap.className = "antibot-check";
  checkWrap.hidden = true;

  const checkbox = document.createElement("input");
  checkbox.type = "checkbox";
  checkbox.dataset.antibotCheck = "true";
  checkbox.disabled = true;

  const checkLabel = document.createElement("span");
  checkLabel.textContent = COPY.check;
  checkWrap.append(checkbox, checkLabel);
  root.append(bar, status, checkWrap);
  actionButton.parentNode?.insertBefore(root, actionButton);

  actionButton.dataset.antibotAction = "true";
  actionButton.disabled = true;

  let phase = "waiting";
  let waitTotal = randomWaitMs();
  let waitStarted = 0;
  let armStarted = 0;
  let raf = 0;
  let destroyed = false;

  const setProgress = (ratio) => {
    const clamped = Math.max(0, Math.min(1, ratio));
    fill.style.transform = `scaleX(${clamped})`;
    bar.setAttribute("aria-valuenow", String(Math.round(clamped * 100)));
  };

  const applyButton = () => {
    if (destroyed) return;
    const formBusy = actionButton.closest("form")?.getAttribute("aria-busy") === "true";
    actionButton.disabled = formBusy || phase !== "armed";
  };

  const setPhase = (next) => {
    phase = next;
    if (next === "waiting") {
      checkWrap.hidden = true;
      checkbox.checked = false;
      checkbox.disabled = true;
      status.textContent = COPY.waiting;
    } else if (next === "ready") {
      checkWrap.hidden = false;
      checkbox.checked = false;
      checkbox.disabled = false;
      status.textContent = COPY.ready;
    } else {
      checkWrap.hidden = false;
      checkbox.checked = true;
      checkbox.disabled = false;
      status.textContent = COPY.armed;
    }
    setProgress(next === "waiting" ? 0 : 1);
    applyButton();
  };

  const stopRaf = () => {
    if (!raf) return;
    cancelAnimationFrame(raf);
    raf = 0;
  };

  const tick = (now) => {
    if (destroyed) return;
    if (phase === "waiting") {
      const elapsed = now - waitStarted;
      setProgress(elapsed / waitTotal);
      if (elapsed >= waitTotal) {
        setPhase("ready");
        return;
      }
      raf = requestAnimationFrame(tick);
      return;
    }
    if (phase === "armed") {
      const elapsed = now - armStarted;
      setProgress(1 - elapsed / ARM_MS);
      if (elapsed >= ARM_MS) {
        setPhase("ready");
        return;
      }
      raf = requestAnimationFrame(tick);
    }
  };

  const startWait = () => {
    stopRaf();
    waitTotal = randomWaitMs();
    waitStarted = performance.now();
    setPhase("waiting");
    raf = requestAnimationFrame(tick);
  };

  const startArm = () => {
    stopRaf();
    armStarted = performance.now();
    setPhase("armed");
    raf = requestAnimationFrame(tick);
  };

  checkbox.addEventListener("change", () => {
    if (destroyed || phase === "waiting") {
      checkbox.checked = false;
      return;
    }
    if (checkbox.checked) {
      startArm();
      return;
    }
    stopRaf();
    setPhase("ready");
  });

  const form = actionButton.closest("form");
  form?.addEventListener(
    "submit",
    (event) => {
      if (phase === "armed") return;
      event.preventDefault();
      event.stopImmediatePropagation();
    },
    true,
  );

  const handle = {
    isArmed: () => phase === "armed",
    consume: () => {
      if (!destroyed) startWait();
    },
  };
  handles.set(actionButton, handle);
  startWait();
  return handle;
}
