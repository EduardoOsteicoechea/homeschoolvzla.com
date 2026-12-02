import { initComparisonLoad } from "/js/lib/eoschool-comparison-load.js?v=11";

const LEVELS = [{ id: "3", title: "3.er grado", icon: "school" }];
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

function subjects(tree) {
  return [...tree.querySelectorAll(":scope > .standards-tree__branch")]
    .map((branch) => {
      const label = branch.querySelector(":scope > .standards-tree__summary label");
      const id = (label?.htmlFor || "").replace(/^standards-area-/, "");
      return { id, title: (label?.textContent || "").trim() };
    })
    .filter((item) => item.id && item.title);
}

function areaBranch(tree) {
  return tree.querySelector(":scope > .standards-tree__branch.is-current");
}

function topicBranches(tree) {
  const area = areaBranch(tree);
  if (!area) return [];
  return [...area.querySelectorAll(":scope > .standards-tree__branch")];
}

function topicRadio(branch) {
  const label = branch.querySelector(":scope > .standards-tree__summary label");
  const id = label?.htmlFor || "";
  return id ? document.getElementById(id) : null;
}

function markTopic(tree, current) {
  for (const branch of topicBranches(tree)) {
    const on = branch === current;
    branch.classList.toggle("is-current", on);
    const label = branch.querySelector(":scope > .standards-tree__summary label");
    if (label) label.setAttribute("aria-current", on ? "true" : "false");
  }
}

function showCurrentTopic(tree) {
  const topics = topicBranches(tree);
  if (!topics.length) return;
  const current = topics.find((branch) => topicRadio(branch)?.checked) || topics[0];
  const radio = topicRadio(current);
  if (radio && !radio.checked) radio.checked = true;
  markTopic(tree, current);
}

function showSubject(id) {
  for (const viewId of ["standards", "gaps"]) {
    const radio = document.getElementById(`${viewId}-area-${id}`);
    const tree = radio?.closest(".standards-compare")?.querySelector(".standards-tree");
    if (radio) radio.checked = true;
    if (!tree) continue;
    tree.setAttribute("aria-label", "Temas");
    for (const branch of tree.querySelectorAll(":scope > .standards-tree__branch")) {
      const label = branch.querySelector(":scope > .standards-tree__summary label");
      const current = label?.htmlFor === `${viewId}-area-${id}`;
      branch.classList.toggle("is-current", current);
      if (current) branch.open = true;
    }
    showCurrentTopic(tree);
  }
}

function icon(name) {
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = name;
  return mark;
}

function rail(name) {
  const bar = document.createElement("nav");
  bar.className = "compare-rail";
  bar.dataset.compareRail = name;
  bar.setAttribute("aria-label", name === "level" ? "Nivel" : "Materia");
  return bar;
}

export function initCompareRail() {
  if (document.body.dataset.page !== "comparaciondeprogramas") return;
  const tree = document.querySelector(".eoschool-curriculum__standards .standards-tree");
  const compare = tree?.closest(".standards-compare");
  const list = tree ? subjects(tree) : [];
  if (!tree || !compare || !list.length || compare.querySelector("[data-compare-rail]")) return;

  const savedLevel = load(LEVEL_KEY);
  const level = LEVELS.find((item) => item.id === savedLevel) || LEVELS[0];
  document.body.dataset.compareLevel = level.id;

  const levelRail = rail("level");
  for (const item of LEVELS) {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.level = item.id;
    button.title = item.title;
    button.setAttribute("aria-label", item.title);
    button.setAttribute("aria-pressed", String(item.id === level.id));
    button.append(icon(item.icon));
    button.addEventListener("click", () => {
      document.body.dataset.compareLevel = item.id;
      for (const other of levelRail.querySelectorAll("button")) {
        other.setAttribute("aria-pressed", String(other.dataset.level === item.id));
      }
      store(LEVEL_KEY, item.id);
    });
    levelRail.append(button);
  }

  const savedSubject = load(SUBJECT_KEY);
  const subject = list.some((item) => item.id === savedSubject) ? savedSubject : list[0].id;
  const subjectRail = rail("subject");
  const subjectButtons = list.map((item) => {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.subject = item.id;
    button.title = item.title;
    button.setAttribute("aria-label", item.title);
    button.append(icon(ICONS[item.id] || "book"));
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
  subjectRail.append(...subjectButtons);

  compare.insertBefore(subjectRail, tree);
  compare.insertBefore(levelRail, subjectRail);
  tree.addEventListener("click", (event) => {
    const area = areaBranch(tree);
    const branch = event.target.closest(".standards-tree__branch");
    if (!area || !branch || branch.parentElement !== area) return;
    const radio = topicRadio(branch);
    if (radio) radio.checked = true;
    markTopic(tree, branch);
  });
  showSubject(subject);
  for (const button of subjectButtons) {
    button.setAttribute("aria-pressed", String(button.dataset.subject === subject));
  }
  initComparisonLoad();
  document.getElementById(`standards-area-${subject}`)?.dispatchEvent(new Event("change", { bubbles: true }));
}
