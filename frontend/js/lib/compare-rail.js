import { initComparisonLoad, ensureEnglishCompare } from "/js/lib/eoschool-comparison-load.js?v=14";
import { loadComparisonArea } from "/js/lib/eoschool-grade3-compare.js?v=7";

const LEVELS = [{ id: "3", title: "3.er grado", icon: "school" }];
const ICONS = { len: "menu_book", mat: "calculate", cie: "science", ide: "public", eng: "translate" };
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

const sheets = new Map();
let topicTicket = 0;

function planDate(day) {
  // Day 1 is Monday 2026-09-21. After day 37 the next school day, day 38, is 2026-11-25.
  const plan = day < 1 ? 1 : day;
  const date = plan >= 38 ? new Date(Date.UTC(2026, 10, 25)) : new Date(Date.UTC(2026, 8, 21));
  let left = plan >= 38 ? plan - 38 : plan - 1;
  while (left > 0) {
    date.setUTCDate(date.getUTCDate() + 1);
    const weekday = date.getUTCDay();
    if (weekday !== 0 && weekday !== 6) left -= 1;
  }
  return date.toISOString().slice(0, 10);
}

function currentPlanDay() {
  const now = new Date();
  const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
  let day = 1;
  let last = 1;
  while (day <= 200) {
    const date = planDate(day);
    if (date === today) return day;
    if (date > today) return last;
    last = day;
    day += 1;
  }
  return last;
}

function weekDays(today) {
  const week = Math.min(40, Math.max(1, Math.ceil(today / 5)));
  const start = (week - 1) * 5 + 1;
  const rest = [];
  for (let day = start; day < start + 5; day += 1) if (day !== today) rest.push(day);
  rest.sort((a, b) => Math.abs(a - today) - Math.abs(b - today) || a - b);
  return [today, ...rest];
}

function daySheet(day) {
  if (!sheets.has(day)) {
    sheets.set(day, fetch(`/eoschool/requirements/curriculum/day-sheets/d${day}.mppe-day.json`, { cache: "no-store" })
      .then((res) => (res.ok ? res.json() : null))
      .catch(() => null));
  }
  return sheets.get(day);
}

function fold(value) {
  return String(value || "")
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[^a-z0-9]+/g, " ")
    .trim();
}

function shares(a, b) {
  const left = fold(a);
  const right = fold(b);
  if (!left || !right) return false;
  if (left === right) return true;
  return left.length >= 40 && right.length >= 40 && (left.includes(right) || right.includes(left));
}

function learningParts(value) {
  const whole = String(value || "").trim();
  if (!whole) return [];
  const parts = [whole];
  for (const part of whole.split("·")) {
    const clean = part.trim();
    if (clean && clean !== whole) parts.push(clean);
  }
  return parts;
}

async function weekGroup(area) {
  const data = await loadComparisonArea(area);
  const groups = data?.groups || [];
  if (!groups.length) return null;
  for (const day of weekDays(currentPlanDay())) {
    const sheet = await daySheet(day);
    const section = (sheet?.sections || []).find((item) => item.id === area);
    const group = groups.find((item) => learningParts(section?.learning).some((part) => (item.rows || []).some((row) => shares(part, row.learning))));
    if (group) return group;
  }
  return null;
}

function branchForGroup(tree, group) {
  const radio = document.getElementById(`standards-topic-${group.id}`);
  const byId = radio ? topicBranches(tree).find((branch) => topicRadio(branch) === radio) : null;
  const label = byId?.querySelector(":scope > .standards-tree__summary label")?.textContent || "";
  if (byId && fold(label) === fold(group.title)) return byId;
  const want = fold(group.title);
  return topicBranches(tree).find((branch) => fold(branch.querySelector(":scope > .standards-tree__summary label")?.textContent) === want) || byId || null;
}

async function openWeekTopic(tree, area) {
  const ticket = ++topicTicket;
  let group = null;
  try {
    group = await weekGroup(area);
  } catch {
    return;
  }
  if (ticket !== topicTicket || !group) return;
  const branch = branchForGroup(tree, group);
  const radio = branch ? topicRadio(branch) : null;
  if (!radio) return;
  radio.checked = true;
  markTopic(tree, branch);
  branch.scrollIntoView({ block: "nearest" });
  radio.dispatchEvent(new Event("change", { bubbles: true }));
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
  ensureEnglishCompare();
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
      void openWeekTopic(tree, item.id);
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
    topicTicket += 1;
    const radio = topicRadio(branch);
    if (radio) radio.checked = true;
    markTopic(tree, branch);
  });
  showSubject(subject);
  void openWeekTopic(tree, subject);
  for (const button of subjectButtons) {
    button.setAttribute("aria-pressed", String(button.dataset.subject === subject));
  }
  initComparisonLoad();
  document.getElementById(`standards-area-${subject}`)?.dispatchEvent(new Event("change", { bubbles: true }));
}
