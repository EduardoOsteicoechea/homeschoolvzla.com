import { initComparisonLoad } from "/js/lib/eoschool-comparison-load.js?v=4";

const LEVELS = [{ id: "3", mark: "3.er grado", title: "3.er grado" }];
const ICONS = { len: "menu_book", mat: "calculate", cie: "science", ide: "public" };
const LEVEL_KEY = "hsv-compare-level";
const SUBJECT_KEY = "hsv-compare-subject";

function store(key, value) {
  try {
    sessionStorage.setItem(key, value);
  } catch {
    /* la elección sigue en esta visita si el navegador bloquea el almacenamiento */
  }
}

function load(key) {
  try {
    return sessionStorage.getItem(key) || "";
  } catch {
    return "";
  }
}

function subjects() {
  const tree = document.querySelector(".eoschool-curriculum__standards .standards-tree");
  if (!tree) return [];
  return [...tree.querySelectorAll(":scope > .standards-tree__branch")]
    .map((branch) => {
      const label = branch.querySelector(":scope > .standards-tree__summary label");
      const id = (label?.htmlFor || "").replace(/^standards-area-/, "");
      return { id, title: (label?.textContent || "").trim() };
    })
    .filter((item) => item.id && item.title);
}

function showSubject(id) {
  for (const viewId of ["standards", "gaps"]) {
    const radio = document.getElementById(`${viewId}-area-${id}`);
    const tree = radio?.closest(".standards-compare")?.querySelector(".standards-tree");
    if (radio) radio.checked = true;
    if (!tree) continue;
    tree.setAttribute("aria-label", "Temas y subtemas");
    for (const branch of tree.querySelectorAll(":scope > .standards-tree__branch")) {
      const label = branch.querySelector(":scope > .standards-tree__summary label");
      const current = label?.htmlFor === `${viewId}-area-${id}`;
      branch.classList.toggle("is-current", current);
      if (current) branch.open = true;
    }
  }
}

function icon(name) {
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = name;
  return mark;
}

export function initCompareRail() {
  if (document.body.dataset.page !== "comparaciondeprogramas") return;
  const tree = document.querySelector(".eoschool-curriculum__standards .standards-tree");
  const list = subjects();
  if (!tree || !list.length || tree.querySelector("[data-compare-nav]")) return;

  const savedLevel = load(LEVEL_KEY);
  const level = LEVELS.find((item) => item.id === savedLevel) || LEVELS[0];
  document.body.dataset.compareLevel = level.id;

  const nav = document.createElement("div");
  nav.className = "compare-nav";
  nav.dataset.compareNav = "";

  const levelButton = document.createElement("button");
  levelButton.type = "button";
  levelButton.dataset.compareLevel = "";
  levelButton.append(icon("school"), document.createTextNode(level.mark));
  levelButton.title = "Nivel";
  levelButton.setAttribute("aria-label", `Nivel, ${level.title}`);
  levelButton.setAttribute("aria-haspopup", "dialog");
  levelButton.setAttribute("aria-expanded", "false");

  const modal = document.createElement("div");
  modal.className = "site-menu compare-level";
  modal.hidden = true;
  const dialog = document.createElement("div");
  dialog.className = "site-menu__dialog";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.setAttribute("aria-labelledby", "compare-level-title");
  const head = document.createElement("div");
  head.className = "site-menu__head";
  const title = document.createElement("p");
  title.className = "compare-level__title";
  title.id = "compare-level-title";
  title.textContent = "Nivel";
  const close = document.createElement("button");
  close.type = "button";
  close.title = "Cerrar";
  close.setAttribute("aria-label", "Cerrar");
  close.append(icon("close"));
  head.append(title, close);
  const choices = document.createElement("div");
  choices.className = "site-menu__list";
  const choiceButtons = LEVELS.map((item) => {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.level = item.id;
    button.textContent = item.title;
    button.setAttribute("aria-pressed", String(item.id === level.id));
    choices.append(button);
    return button;
  });
  dialog.append(head, choices);
  modal.append(dialog);
  document.body.append(modal);

  const setOpen = (open) => {
    modal.hidden = !open;
    levelButton.setAttribute("aria-expanded", String(open));
    levelButton.setAttribute("aria-pressed", String(open));
  };
  const applyLevel = (id) => {
    const next = LEVELS.find((item) => item.id === id) || LEVELS[0];
    document.body.dataset.compareLevel = next.id;
    levelButton.replaceChildren(icon("school"), document.createTextNode(next.mark));
    levelButton.setAttribute("aria-label", `Nivel, ${next.title}`);
    for (const button of choiceButtons) {
      button.setAttribute("aria-pressed", String(button.dataset.level === next.id));
    }
    store(LEVEL_KEY, next.id);
  };

  levelButton.addEventListener("click", () => setOpen(modal.hidden));
  close.addEventListener("click", () => setOpen(false));
  modal.addEventListener("click", (event) => {
    if (event.target === modal) setOpen(false);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !modal.hidden) setOpen(false);
  });
  for (const button of choiceButtons) {
    button.addEventListener("click", () => {
      applyLevel(button.dataset.level || "");
      setOpen(false);
    });
  }

  const savedSubject = load(SUBJECT_KEY);
  const subject = list.some((item) => item.id === savedSubject) ? savedSubject : list[0].id;
  const subjectButtons = list.map((item) => {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.subject = item.id;
    button.title = item.title;
    button.setAttribute("aria-label", item.title);
    button.append(icon(ICONS[item.id] || "book"), document.createTextNode(item.title));
    button.addEventListener("click", () => {
      showSubject(item.id);
      for (const other of subjectButtons) {
        other.setAttribute("aria-pressed", String(other.dataset.subject === item.id));
      }
      store(SUBJECT_KEY, item.id);
      document.getElementById(`standards-area-${item.id}`)?.dispatchEvent(new Event("change", { bubbles: true }));
    });
    return button;
  });

  nav.append(levelButton, ...subjectButtons);
  tree.prepend(nav);
  showSubject(subject);
  for (const button of subjectButtons) {
    button.setAttribute("aria-pressed", String(button.dataset.subject === subject));
  }
  initComparisonLoad();
  document.getElementById(`standards-area-${subject}`)?.dispatchEvent(new Event("change", { bubbles: true }));
}
