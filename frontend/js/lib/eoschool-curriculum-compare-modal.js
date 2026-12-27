import { loadComparisonClass } from "/js/lib/eoschool-grade3-compare.js?v=7";
import { pageLoaderNode } from "/js/lib/page-loader.js";

const COMPARE_AREAS = new Set(["len", "ide", "mat", "cie", "eng"]);

function subjectsOf(card) {
  return [...card.querySelectorAll("[data-curriculum-section]")].flatMap((section) => {
    const id = section.dataset.curriculumSection || "";
    if (!COMPARE_AREAS.has(id)) return [];
    const icon = section.querySelector(".eoschool-curriculum__subject-icon .material-symbols-outlined");
    return [{
      id,
      label: section.querySelector(".eoschool-curriculum__subject-icon")?.getAttribute("title") || id,
      icon: icon?.textContent?.trim() || "school",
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

function placeCard(place) {
  const card = document.createElement("article");
  card.className = `product-dash__card standards-card${place.best ? " standards-card--best" : ""}`;
  const title = document.createElement("p");
  title.className = "standards-card__place";
  title.textContent = place.title || "";
  card.append(title);
  if (place.code) {
    const code = document.createElement("a");
    code.className = "standards-card__code";
    code.href = place.href || "#";
    code.rel = "noopener noreferrer";
    code.textContent = place.code;
    card.append(code);
  }
  const text = document.createElement("p");
  text.className = "standards-card__text";
  text.textContent = place.text || "";
  card.append(text);
  if (place.fitLabel) {
    const fit = document.createElement("span");
    fit.className = `standards-fit standards-fit--${place.fit || ""}`;
    fit.textContent = place.fitLabel;
    card.append(fit);
  }
  const stars = document.createElement("p");
  stars.className = "standards-stars";
  const count = Number(place.stars) || 0;
  stars.setAttribute("aria-label", place.best ? `${count} de 5. La mejor de la fila.` : `${count} de 5.`);
  for (let slot = 0; slot < 5; slot += 1) {
    const star = document.createElement("span");
    star.className = `material-symbols-outlined standards-star${slot < count ? " standards-star--on" : ""}`;
    star.setAttribute("aria-hidden", "true");
    star.textContent = "star";
    stars.append(star);
  }
  card.append(stars);
  return card;
}

function paintSubject(modal, row) {
  const tema = modal.querySelector("[data-curriculum-compare-tema]");
  const learn = modal.querySelector("[data-curriculum-compare-learn]");
  if (!tema || !learn) return;
  paintCopy(tema, row?.tema || row?.unitTitle || "Sin tema para esta área.");
  const places = Array.isArray(row?.places) ? row.places : [];
  if (!places.length) {
    paintCopy(learn, row?.learning || "Sin comparación para esta área.");
    return;
  }
  const cards = document.createElement("div");
  cards.className = "standards-row__cards";
  for (const place of places) cards.append(placeCard(place));
  learn.replaceChildren(cards);
}

function activate(modal, rows, id) {
  const current = id ? rows.get(id) : undefined;
  modal.querySelectorAll("[data-curriculum-compare-tab]").forEach((tab) => {
    const on = tab.dataset.curriculumCompareTab === id;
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
  paintSubject(modal, current);
}

const compareLoads = new Map();

function openCompare(card) {
  const modal = ensureModal();
  const subjects = subjectsOf(card);
  const day = card.dataset.planDay || card.dataset.curriculumDay?.replace(/^d/, "") || "";
  const title = modal.querySelector("[data-curriculum-compare-title]");
  if (title) {
    title.textContent = day || "—";
    title.setAttribute("aria-label", day ? `Día ${day}` : "Comparación");
  }
  const ticket = (Number(modal.dataset.compareTicket) || 0) + 1;
  modal.dataset.compareTicket = String(ticket);
  const tabs = modal.querySelector("[data-curriculum-compare-tabs]");
  const rows = new Map();
  let selected = "";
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
      tab.addEventListener("click", () => {
        selected = subject.id;
        activate(modal, rows, subject.id);
      });
      tabs.append(tab);
    }
  }
  const tabsSection = tabs?.closest("section");
  if (tabsSection) tabsSection.hidden = subjects.length === 0;
  const tema = modal.querySelector("[data-curriculum-compare-tema]");
  const learn = modal.querySelector("[data-curriculum-compare-learn]");
  if (tema) tema.replaceChildren(pageLoaderNode());
  if (learn) learn.replaceChildren();
  modal.hidden = false;
  document.body.classList.add("eoschool-curriculum-modal-open");
  modal.querySelector("[data-curriculum-compare-close]")?.focus();
  const selectedTab = document.querySelector("[data-curriculum-day-modal]:not([hidden]) [data-curriculum-modal-tab][aria-selected='true']");
  const prefer = selectedTab?.dataset.curriculumModalTab;
  selected = prefer && subjects.some((subject) => subject.id === prefer) ? prefer : subjects[0]?.id || "";
  const planDay = Number(day);
  if (!planDay || !subjects.length) {
    activate(modal, rows, selected);
    return;
  }
  Promise.all(subjects.map(async (subject) => {
    const key = `${planDay}:${subject.id}`;
    if (!compareLoads.has(key)) {
      compareLoads.set(key, loadComparisonClass(planDay, subject.id).catch((error) => {
        compareLoads.delete(key);
        throw error;
      }));
    }
    const row = await compareLoads.get(key);
    if (row) rows.set(subject.id, row);
  })).then(() => {
    if (modal.dataset.compareTicket !== String(ticket)) return;
    activate(modal, rows, selected);
  }).catch(() => {
    if (modal.dataset.compareTicket !== String(ticket)) return;
    if (tema) paintCopy(tema, "No se pudo cargar la comparación.");
  });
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
