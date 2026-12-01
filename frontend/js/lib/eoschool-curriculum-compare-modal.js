const COMPARE_AREAS = new Set(["len", "ide", "mat", "cie"]);

function norm(value) {
  return (value || "").replace(/\s+/g, " ").trim();
}

function rowIndex() {
  const map = new Map();
  const root = document.querySelector(".eoschool-curriculum__standards");
  if (!root) return map;
  root.querySelectorAll(".standards-row").forEach((row) => {
    const text = norm(row.querySelector(".standards-card__text")?.textContent);
    if (!text || map.has(text)) return;
    const unit = norm(row.closest(".standards-unit")?.querySelector(".standards-unit__title")?.textContent);
    map.set(text, { row, unit });
  });
  return map;
}

function objectiveText(section) {
  const node = section.querySelector(".eoschool-curriculum__objective");
  if (!node) return "";
  const copy = node.cloneNode(true);
  copy.querySelector(".eoschool-curriculum__objective-label")?.remove();
  return norm(copy.textContent);
}

function subjectsOf(card, index) {
  return [...card.querySelectorAll("[data-curriculum-section]")].flatMap((section) => {
    const id = section.dataset.curriculumSection || "";
    if (!COMPARE_AREAS.has(id)) return [];
    const learnings = [...section.querySelectorAll(".eoschool-curriculum__specific-learning .eoschool-curriculum__learnings li")]
      .map((item) => norm(item.textContent))
      .filter((text) => index.has(text));
    if (!learnings.length) return [];
    const icon = section.querySelector(".eoschool-curriculum__subject-icon .material-symbols-outlined");
    return [{
      id,
      label: section.querySelector(".eoschool-curriculum__subject-icon")?.getAttribute("title") || id,
      icon: icon?.textContent?.trim() || "school",
      tema: objectiveText(section),
      learnings,
    }];
  });
}

function ensureModal() {
  let modal = document.querySelector("[data-curriculum-compare-modal]");
  if (modal) return modal;
  modal = document.createElement("div");
  modal.className = "eoschool-curriculum-modal eoschool-compare-modal";
  modal.dataset.curriculumCompareModal = "";
  modal.hidden = true;
  modal.innerHTML = `
    <div class="eoschool-curriculum-modal__frame">
      <h2 class="eoschool-curriculum-modal__day" data-curriculum-compare-title></h2>
      <button class="icon-btn eoschool-curriculum-modal__close" type="button" data-curriculum-compare-close aria-label="Cerrar">
        <span class="material-symbols-outlined" aria-hidden="true">close</span>
      </button>
      <div class="eoschool-curriculum-modal__dialog" role="dialog" aria-modal="true" aria-labelledby="curriculum-compare-title">
        <div class="eoschool-curriculum-modal__rows">
          <section class="eoschool-curriculum-modal__row eoschool-curriculum-modal__row--plain" aria-label="Áreas del día">
            <div class="eoschool-curriculum-modal__tabs" role="tablist" data-curriculum-compare-tabs></div>
          </section>
          <section class="eoschool-curriculum-modal__row" aria-label="Tema">
            <h3 class="eoschool-curriculum-modal__row-title">Tema</h3>
            <div data-curriculum-compare-tema></div>
          </section>
          <section class="eoschool-curriculum-modal__row" aria-label="Aprendizajes">
            <h3 class="eoschool-curriculum-modal__row-title">Aprendizajes</h3>
            <div data-curriculum-compare-learn></div>
          </section>
        </div>
      </div>
    </div>`;
  const title = modal.querySelector("[data-curriculum-compare-title]");
  if (title) title.id = "curriculum-compare-title";
  document.body.append(modal);
  const close = () => {
    modal.hidden = true;
    if (document.querySelector("[data-curriculum-day-modal]:not([hidden])")) return;
    document.body.classList.remove("eoschool-curriculum-modal-open");
  };
  modal.querySelector("[data-curriculum-compare-close]")?.addEventListener("click", close);
  modal.addEventListener("click", (event) => {
    if (event.target === modal) close();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !modal.hidden) close();
  });
  modal.dataset.closeBound = "true";
  return modal;
}

function paintCopy(target, text) {
  target.replaceChildren();
  const p = document.createElement("p");
  p.className = "eoschool-curriculum-modal__copy";
  p.textContent = text;
  target.append(p);
}

function paintSubject(modal, subject, index) {
  const tema = modal.querySelector("[data-curriculum-compare-tema]");
  const learn = modal.querySelector("[data-curriculum-compare-learn]");
  if (!tema || !learn) return;
  const unit = index.get(subject.learnings[0])?.unit || "";
  paintCopy(tema, subject.tema || unit || "Sin tema para esta área.");
  learn.replaceChildren();
  for (const text of subject.learnings) {
    const hit = index.get(text);
    const cards = hit?.row.querySelector(".standards-row__cards");
    if (!cards) continue;
    const row = document.createElement("div");
    const tone = [...hit.row.classList].find((name) => name.startsWith("standards-row--")) || "";
    row.className = `standards-row ${tone}`.trim();
    row.append(cards.cloneNode(true));
    learn.append(row);
  }
  if (!learn.childElementCount) paintCopy(learn, "Sin comparación para esta área.");
}

function activate(modal, subjects, index, id) {
  const current = subjects.find((subject) => subject.id === id) || subjects[0];
  modal.querySelectorAll("[data-curriculum-compare-tab]").forEach((tab) => {
    const on = tab.dataset.curriculumCompareTab === current?.id;
    tab.setAttribute("aria-selected", on ? "true" : "false");
    tab.classList.toggle("eoschool-curriculum-modal__tab--active", on);
  });
  if (!current) {
    const tema = modal.querySelector("[data-curriculum-compare-tema]");
    const learn = modal.querySelector("[data-curriculum-compare-learn]");
    if (tema) paintCopy(tema, "Sin tema para esta área.");
    if (learn) paintCopy(learn, "Esta clase no está en la comparación.");
    return;
  }
  paintSubject(modal, current, index);
}

function openCompare(card) {
  const modal = ensureModal();
  const index = rowIndex();
  const subjects = subjectsOf(card, index);
  const day = card.dataset.planDay || card.dataset.curriculumDay?.replace(/^d/, "") || "";
  const title = modal.querySelector("[data-curriculum-compare-title]");
  if (title) {
    title.textContent = day || "—";
    title.setAttribute("aria-label", day ? `Día ${day}` : "Comparación");
  }
  const tabs = modal.querySelector("[data-curriculum-compare-tabs]");
  if (tabs) {
    tabs.replaceChildren();
    for (const subject of subjects) {
      const tab = document.createElement("button");
      tab.type = "button";
      tab.className = "eoschool-curriculum-modal__tab";
      tab.dataset.curriculumCompareTab = subject.id;
      tab.setAttribute("role", "tab");
      tab.title = subject.label;
      tab.setAttribute("aria-label", subject.label);
      const icon = document.createElement("span");
      icon.className = "material-symbols-outlined";
      icon.setAttribute("aria-hidden", "true");
      icon.textContent = subject.icon;
      tab.append(icon);
      tab.addEventListener("click", () => activate(modal, subjects, index, subject.id));
      tabs.append(tab);
    }
  }
  const tabsSection = tabs?.closest("section");
  if (tabsSection) tabsSection.hidden = subjects.length === 0;
  const selected = document.querySelector("[data-curriculum-day-modal]:not([hidden]) [data-curriculum-modal-tab][aria-selected='true']");
  const prefer = selected?.dataset.curriculumModalTab;
  activate(modal, subjects, index, prefer && subjects.some((subject) => subject.id === prefer) ? prefer : subjects[0]?.id);
  modal.hidden = false;
  document.body.classList.add("eoschool-curriculum-modal-open");
  modal.querySelector("[data-curriculum-compare-close]")?.focus();
}

function bindButtons(root) {
  root.querySelectorAll("[data-curriculum-day]").forEach((card) => {
    if (card.querySelector("[data-curriculum-day-compare]")) return;
    const tools = card.querySelector(".eoschool-curriculum__day-tools");
    if (!tools) return;
    const day = card.dataset.planDay || "";
    const button = document.createElement("button");
    button.type = "button";
    button.className = "eoschool-curriculum__day-open eoschool-curriculum__day-compare";
    button.dataset.curriculumDayCompare = "";
    button.title = "Comparar";
    button.setAttribute("aria-label", day ? `Comparar día ${day}` : "Comparar");
    const icon = document.createElement("span");
    icon.className = "material-symbols-outlined";
    icon.setAttribute("aria-hidden", "true");
    icon.textContent = "compare";
    button.append(icon);
    button.addEventListener("click", (event) => {
      event.preventDefault();
      event.stopPropagation();
      openCompare(card);
    });
    tools.append(button);
  });
}

export function initCurriculumCompareModal(root) {
  const host = root || document.querySelector("[data-curriculum-progress]");
  if (!host || host.dataset.compareModalBound === "true") return;
  host.dataset.compareModalBound = "true";
  ensureModal();
  bindButtons(host);
}
