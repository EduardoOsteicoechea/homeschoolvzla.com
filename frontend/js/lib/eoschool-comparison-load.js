import { showErrorModal } from "./error-modal.js";
import { loadComparisonArea } from "./eoschool-grade3-compare.js?v=5";

const AREAS = new Set(["len", "mat", "cie", "ide"]);

function activeArea(compare) {
  const checked = compare.querySelector('input[name="standards-pick"]:checked');
  const id = checked?.id || "";
  let area = "";
  if (id.startsWith("standards-area-")) area = id.slice("standards-area-".length);
  else if (id.startsWith("standards-topic-")) area = id.slice("standards-topic-".length).split("-")[0];
  else if (id.startsWith("standards-row-")) area = id.slice("standards-row-".length).split("-")[0];
  return AREAS.has(area) ? area : "";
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
    if (String(place.href || "").startsWith("http")) code.rel = "noopener noreferrer";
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

function renderArea(panel, data) {
  panel.replaceChildren();
  for (const group of data.groups || []) {
    const unit = document.createElement("section");
    unit.className = "standards-unit";
    unit.dataset.topic = group.id;
    const title = document.createElement("h3");
    title.className = "standards-unit__title";
    title.textContent = group.title || "";
    unit.append(title);
    for (const row of group.rows || []) {
      const line = document.createElement("div");
      line.className = `standards-row standards-row--${row.tone || "a"}`;
      line.dataset.row = row.id;
      const cards = document.createElement("div");
      cards.className = "standards-row__cards";
      for (const place of row.places || []) cards.append(placeCard(place));
      const mark = document.createElement("p");
      mark.className = "standards-row__mark";
      line.append(cards, mark);
      unit.append(line);
    }
    panel.append(unit);
  }
  panel.dataset.comparisonLoaded = "1";
  delete panel.dataset.comparisonLoading;
  panel.classList.add("is-open");
}

function paintLoading(panel) {
  panel.replaceChildren();
  const note = document.createElement("p");
  note.className = "eoschool-curriculum-modal__copy";
  note.textContent = "Cargando";
  panel.append(note);
}

function ensureActive() {
  const view = document.querySelector("#curriculum-view-standards");
  if (view && !view.checked) return;
  const compare = document.querySelector(".eoschool-curriculum__standards .standards-compare");
  if (!compare) return;
  const area = activeArea(compare);
  if (!area) return;
  const panel = compare.querySelector(`.standards-panel[data-area="${area}"]`);
  if (!panel || panel.dataset.comparisonLoaded === "1" || panel.dataset.comparisonLoading === "1") return;
  for (const other of compare.querySelectorAll(".standards-panel.is-open")) {
    if (other !== panel) other.classList.remove("is-open");
  }
  panel.dataset.comparisonLoading = "1";
  paintLoading(panel);
  panel.classList.add("is-open");
  loadComparisonArea(area).then((data) => {
    if (panel.dataset.comparisonLoaded === "1") return;
    renderArea(panel, data);
  }).catch((error) => {
    delete panel.dataset.comparisonLoading;
    panel.classList.remove("is-open");
    panel.replaceChildren();
    showErrorModal({ message: error instanceof Error ? error.message : "No se pudo cargar la comparación.", requestId: error?.requestId });
  });
}

export function initComparisonLoad() {
  const root = document.querySelector(".eoschool-curriculum__standards");
  if (!root) return;
  if (root.dataset.comparisonBound !== "true") {
    root.dataset.comparisonBound = "true";
    document.addEventListener("change", () => ensureActive());
    root.addEventListener("click", () => queueMicrotask(() => ensureActive()));
  }
  ensureActive();
}
