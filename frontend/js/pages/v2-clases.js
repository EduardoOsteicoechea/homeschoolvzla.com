import { shellReady } from "/js/app.js?v=4";
if (!(await shellReady)) await new Promise(() => {});
import { apiBinary, apiSend } from "/js/lib/api.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { createChatTray } from "/js/lib/chat-tray.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { pageLoaderNode } from "/js/lib/page-loader.js";
import { loadComparisonClass } from "/js/lib/eoschool-grade3-compare.js?v=7";
import { paintComparisonRow } from "/js/lib/eoschool-comparison-load.js?v=15";
import {
  bindInk,
  blankSheetSVG,
  cropItem,
  cropSVG,
  drawAnswerGuides,
  itemIsAnswer,
  PAGE_H,
  PAGE_W,
  nestPairs,
  paintOrder,
  innerSVG,
  placeItem,
  REVIEW_PX_PER_MM,
  sheetLattice,
  splitParagraphs,
  svgFromInk,
  svgPlain,
} from "/js/lib/v2-sheet.js?v=28";
import {
  dropV2Queue,
  listV2Queue,
  putV2Queue,
  readV2Item,
  v2DeviceId,
  v2DeviceLabel,
  v2ItemKey,
  writeV2Item,
} from "/js/lib/v2-store.js?v=2";

const SUBJECTS = [
  ["bib", "Biblia"],
  ["len", "Lenguaje"],
  ["ide", "Identidad"],
  ["cie", "Ciencias"],
  ["mat", "Matemática"],
  ["eng", "Inglés"],
  ["ia", "IA"],
  ["imi", "IMI Framework"],
  ["bld", "Blender"],
];
const LEVELS = [
  ["1er-grado", "1er grado"],
  ["2do-grado", "2do grado"],
  ["3er-grado", "3er grado"],
  ["4to-grado", "4to grado"],
  ["5to-grado", "5to grado"],
  ["6to-grado", "6to grado"],
  ["dt1", "DT1"],
];
const CURRICULUM_LEVEL = "3er-grado";
const DT1_LEVEL = "dt1";
const FROM_DAY = 56;
const LEGACY_SHEET_FROM = 41;
const LEGACY_SHEET_UNTIL = 55;
const WEEK_COUNT = 40;
const FIRST_WEEK = 1;
const STROKE_MIN = 0.05;
const STROKE_MAX = 1;
const INK_COLORS = paletteColors();

const root = document.querySelector("[data-homework-task]");
const gate = root?.querySelector("[data-gate]");
const deviceId = v2DeviceId();
const deviceLabel = v2DeviceLabel();

const state = {
  students: [],
  days: [],
  studentKey: "",
  planDay: 0,
  section: "",
  sheet: 1,
  nivel: CURRICULUM_LEVEL,
  modalStep: "students",
  modalWeek: 0,
  planCrumb: "",
  dayPlans: new Map(),
  daySections: new Map(),
  legacyScores: null,
  data: null,
  mode: "sheet",
  classAt: 0,
  askAt: 0,
  dictateAt: 0,
  tool: "draw",
  color: "#0b0b0c",
  stroke: 0.17,
  userZoom: 1,
  panX: 0,
  panY: 0,
  fingers: new Map(),
  pinch: null,
  panFrom: null,
  undo: [],
  rebuttalUndo: [],
  rebuttalZoom: 1,
  rebuttalPanX: 0,
  rebuttalPanY: 0,
  rebuttalPanFrom: null,
  rebuttalPinch: null,
  rebuttalFingers: new Map(),
  inkLive: new Map(),
  inkSaveTail: new Map(),
  inkSaveGen: new Map(),
  inkSaveForce: new Map(),
  pending: 0,
  saving: false,
  reviewView: false,
  trayOpen: false,
  photoWarn: new Set(),
  fragments: null,
  chat: null,
};

let stage;
let fit;
let sheetEl;
let loader;
let inkRail;
let zoomRail;
let progressRail;
let pairRail;
let dictateRail;
let readPane;
let zoomPane;
let modal;
let modalTitle;
let modalBody;
let modalBack;
let compareModal;
let compareTicket = 0;
let reviewWatch = null;
let reviewCancelled = false;
let reviewing = false;
let reviewSeq = 0;
let fragTray;
let syncButton;
let clock;
let presenceTimer;
let flushTimer;
let clockTimer;
let clockStart = 0;
let colorModal;
let strokeModal;
let deepSeekBalanceText = "";
let elevenBalanceText = "";
let deepSeekBalanceAt = 0;
let colorWheel;
let colorValue;
let inkH = 0;
let inkS = 0;
let inkV = 0.05;

const RAIL_W = "calc((var(--button-size) * 1.5) + (var(--rail-gap) * 3) + var(--border-width))";
const MODAL_W = "var(--modal-width)";
const COLLAPSED_W = "calc(var(--icon-size) * 1.25)";
const DICTATE_W = "calc(((var(--font-size-lg) + var(--rail-gap)) * 2) + var(--font-size-lg) + (var(--rail-gap) * 4) + var(--border-width))";
const BARS_SIDE_KEY = "hs-bars-side";
const railCollapsers = new Map();
const phoneTrayHomes = new Map();
let phoneTrayRow = null;
let barsSideControl = null;

function joinLeft(parts) {
  if (!parts.length) return "0";
  return parts.length === 1 ? parts[0] : `calc(${parts.join(" + ")})`;
}

function barsOnRight() {
  return document.body.classList.contains("homework-bars-right");
}

function readBarsSide() {
  try {
    return localStorage.getItem(BARS_SIDE_KEY) === "right" ? "right" : "left";
  } catch {
    return "left";
  }
}

function applyBarsSide(side) {
  const right = side === "right";
  document.body.classList.toggle("homework-bars-right", right);
  if (right) document.documentElement.dataset.barsEdge = "right";
  else delete document.documentElement.dataset.barsEdge;
  try {
    localStorage.setItem(BARS_SIDE_KEY, right ? "right" : "left");
  } catch {
    /* the class still keeps the side while it stays open */
  }
}

function paintCollapserIcon(panel) {
  const button = railCollapsers.get(panel);
  if (!button) return;
  const collapsed = barCollapsed(panel);
  const icon = button.querySelector(".material-symbols-outlined");
  if (!icon) return;
  if (barsOnRight()) icon.textContent = collapsed ? "chevron_left" : "chevron_right";
  else icon.textContent = collapsed ? "chevron_right" : "chevron_left";
}

function paintCollapserIcons() {
  railCollapsers.forEach((_button, panel) => paintCollapserIcon(panel));
}

function toggleBarsSide() {
  applyBarsSide(barsOnRight() ? "left" : "right");
  paintCollapserIcons();
  paintRail();
  layoutBars();
}

applyBarsSide(readBarsSide());

function barCollapsed(panel) {
  return panel?.dataset.collapsed === "true";
}

function barWidth(panel, openW) {
  return barCollapsed(panel) ? COLLAPSED_W : openW;
}

function railVisible(panel) {
  if (!panel || panel.hidden) return false;
  return getComputedStyle(panel).display !== "none";
}

function keepBarLabel(panel, text) {
  if (!panel) return null;
  let label = panel.querySelector(":scope > .v2-bar-label");
  if (!label) {
    label = el("span", { class: "v2-bar-label" }, text);
    panel.prepend(label);
  }
  return label;
}

function collapseButton(panel, closeLabel, openLabel) {
  const button = el("button", {
    type: "button",
    class: "v2-collapse",
    hidden: "",
    "aria-label": closeLabel,
    "aria-expanded": "true",
  });
  button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "chevron_left"));
  button.addEventListener("click", () => {
    const collapsed = !barCollapsed(panel);
    panel.dataset.collapsed = collapsed ? "true" : "false";
    button.setAttribute("aria-expanded", String(!collapsed));
    button.setAttribute("aria-label", collapsed ? openLabel : closeLabel);
    paintCollapserIcon(panel);
    layoutBars();
  });
  document.body.append(button);
  railCollapsers.set(panel, button);
  return button;
}

function placeCollapser(panel, edge) {
  const button = railCollapsers.get(panel);
  if (!button) return;
  const on = railVisible(panel);
  button.hidden = !on;
  if (!on) return;
  if (barsOnRight()) {
    button.style.left = "auto";
    button.style.right = edge;
    button.style.transform = "translate(50%, -50%)";
  } else {
    button.style.right = "";
    button.style.left = edge;
    button.style.transform = "";
  }
}

const PHONE_CLASS_MQ = "(max-width: 47.999rem), ((orientation: landscape) and (max-height: 39.999rem) and (hover: none) and (pointer: coarse))";

function phoneClassLayout() {
  return document.body.dataset.page === "v2-clases" && window.matchMedia(PHONE_CLASS_MQ).matches;
}

function phoneTrayNodes() {
  const nodes = [
    document.querySelector(".site-menu"),
    document.querySelector("[data-site-rail]"),
    inkRail,
    zoomRail,
    progressRail,
    pairRail,
    dictateRail,
  ].filter(Boolean);
  return barsOnRight() ? nodes.slice().reverse() : nodes;
}

function rememberPhoneHome(node) {
  if (phoneTrayHomes.has(node)) return;
  phoneTrayHomes.set(node, { parent: node.parentNode, next: node.nextSibling });
}

function restorePhoneHome(node) {
  const home = phoneTrayHomes.get(node);
  if (!home || !home.parent) return;
  if (home.next && home.next.parentNode === home.parent) home.parent.insertBefore(node, home.next);
  else home.parent.append(node);
}

function restorePhoneClassesButton() {
  const dock = document.querySelector("[data-site-rail-dock]");
  const classes = document.querySelector(".site-rail__classes");
  if (!dock || !classes || classes.parentNode === dock) return;
  const compare = [...dock.children].find((node) => node.getAttribute("aria-label") === "Comparación");
  if (compare) dock.insertBefore(classes, compare);
  else dock.append(classes);
}

function placePhoneMenuButton() {
  const button = document.querySelector("[data-site-menu]");
  const scroll = document.querySelector(".site-rail__scroll");
  const menu = document.querySelector(".site-menu");
  if (!button || !scroll) return;
  rememberPhoneHome(button);
  if (!phoneClassLayout()) {
    button.hidden = false;
    restorePhoneClassesButton();
    if (button.parentNode !== scroll) scroll.prepend(button);
    placePhoneSideButton();
    return;
  }
  const traysOpen = Boolean(menu && !menu.hidden);
  if (!traysOpen) {
    button.hidden = false;
    restorePhoneClassesButton();
    if (button.parentNode !== document.body) document.body.append(button);
    placePhoneSideButton();
    return;
  }
  button.hidden = true;
  if (button.parentNode !== document.body) document.body.append(button);
  const classes = document.querySelector(".site-rail__classes");
  if (classes && (classes.parentNode !== scroll || scroll.firstElementChild !== classes)) {
    scroll.prepend(classes);
  }
  placePhoneSideButton();
}

function barsSideButton() {
  return barsSideControl;
}

function ensureBarsSideButton() {
  if (!barsSideControl) {
    barsSideControl = railButton("Barras a la derecha", toggleBarsSide, { icon: "swap_horiz", pressed: false });
    barsSideControl.dataset.barsSide = "";
  }
  const right = barsOnRight();
  const label = right ? "Barras a la izquierda" : "Barras a la derecha";
  barsSideControl.title = label;
  barsSideControl.setAttribute("aria-label", label);
  barsSideControl.setAttribute("aria-pressed", String(right));
  return barsSideControl;
}

function placePhoneSideButton() {
  const button = barsSideButton();
  const rail = document.querySelector("[data-site-rail-tools]");
  if (!button || !rail) return;
  rememberPhoneHome(button);
  if (!phoneClassLayout()) {
    button.hidden = false;
    if (button.parentNode !== rail) rail.prepend(button);
    return;
  }
  const dialog = document.querySelector(".site-menu__dialog");
  const list = document.querySelector(".site-menu__list");
  button.hidden = false;
  if (dialog && list && (button.parentNode !== dialog || button.nextElementSibling !== list)) {
    dialog.insertBefore(button, list);
  }
}

function ensurePhoneTrayRow() {
  if (phoneTrayRow) return phoneTrayRow;
  phoneTrayRow = el("div", { class: "homework-phone-trays", hidden: "" });
  document.body.append(phoneTrayRow);
  return phoneTrayRow;
}

function undockPhoneTrays() {
  const nodes = phoneTrayNodes();
  for (let i = nodes.length - 1; i >= 0; i -= 1) restorePhoneHome(nodes[i]);
  if (phoneTrayRow) phoneTrayRow.hidden = true;
  document.body.classList.remove("homework-phone-trays-on");
}

function dockPhoneTrays() {
  const row = ensurePhoneTrayRow();
  for (const node of phoneTrayNodes()) {
    rememberPhoneHome(node);
    row.append(node);
  }
  row.hidden = false;
  document.body.classList.add("homework-phone-trays-on");
}

function layoutPhoneBars() {
  const siteRail = document.querySelector("[data-site-rail]");
  const menu = document.querySelector(".site-menu");
  const main = document.querySelector("main");
  const task = document.querySelector("[data-homework-task]");
  if (!siteRail) return;
  const menuOpen = Boolean(menu && !menu.hidden);
  if (menuOpen) dockPhoneTrays();
  else undockPhoneTrays();
  placePhoneMenuButton();
  siteRail.style.left = "";
  siteRail.style.right = "";
  siteRail.style.width = "";
  railCollapsers.forEach((button) => {
    button.hidden = true;
  });
  if (main) {
    main.style.marginLeft = "0";
    main.style.marginRight = "0";
  }
  if (task) {
    task.style.left = "0";
    task.style.right = "0";
  }
  const chat = document.querySelector(".chat-tray--immerse:not([hidden])");
  if (chat) {
    chat.style.left = "0";
    chat.style.right = "auto";
  }
  const panes = [readPane, zoomPane].filter(Boolean);
  const pairOn = document.body.classList.contains("homework-pair-rail-on");
  if (pairOn) {
    const half = "50%";
    if (readPane) {
      readPane.style.left = "0";
      readPane.style.right = "auto";
      readPane.style.width = half;
    }
    if (zoomPane) {
      zoomPane.style.left = half;
      zoomPane.style.right = "auto";
      zoomPane.style.width = half;
    }
  } else {
    panes.forEach((pane) => {
      pane.style.left = "0";
      pane.style.right = "0";
      pane.style.width = "";
    });
  }
  document.querySelectorAll(".homework-task__modal, .homework-review-progress").forEach((node) => {
    node.style.left = "0";
    node.style.right = "0";
  });
  for (const panel of [inkRail, zoomRail, progressRail, pairRail, dictateRail]) {
    if (!panel) continue;
    panel.style.left = "";
    panel.style.right = "";
    panel.style.width = "";
  }
  if (menu) {
    menu.style.left = "";
    menu.style.right = "";
  }
}

let refitClassSheetFrame = 0;

function scheduleRefitClassSheet() {
  if (refitClassSheetFrame) cancelAnimationFrame(refitClassSheetFrame);
  refitClassSheetFrame = requestAnimationFrame(() => {
    refitClassSheetFrame = requestAnimationFrame(() => {
      refitClassSheetFrame = 0;
      refitClassSheet();
    });
  });
}

function refitClassSheet() {
  if (document.body.classList.contains("homework-plan-sheet") || !state.data?.class) return;
  fitSheet();
  fitAskAnswer();
}

function stageObstructions() {
  const blocks = [];
  if (phoneClassLayout() && document.body.classList.contains("homework-phone-trays-on")) {
    const trays = document.querySelector(".homework-phone-trays:not([hidden])");
    if (trays) {
      for (const node of trays.children) {
        const rect = node.getBoundingClientRect();
        if (rect.width > 0.5 && rect.height > 0.5) blocks.push(rect);
      }
    }
    return blocks;
  }
  const siteRail = document.querySelector("[data-site-rail]");
  if (siteRail && railVisible(siteRail)) blocks.push(siteRail.getBoundingClientRect());
  for (const panel of [inkRail, zoomRail, progressRail, pairRail, dictateRail]) {
    if (railVisible(panel)) blocks.push(panel.getBoundingClientRect());
  }
  const menu = document.querySelector(".site-menu:not([hidden])");
  if (menu) blocks.push(menu.getBoundingClientRect());
  const chat = document.querySelector(".chat-tray--immerse:not([hidden])");
  if (chat) blocks.push(chat.getBoundingClientRect());
  return blocks;
}

const STAGE_FIT_PAD = 12;

function stageFitRect() {
  if (!stage) return null;
  const box = stage.getBoundingClientRect();
  if (!box.width || !box.height) return null;
  let left = box.left;
  let right = box.right;
  for (const block of stageObstructions()) {
    if (block.bottom <= box.top || block.top >= box.bottom) continue;
    if (block.height < box.height * 0.5) continue;
    if (block.right <= box.left + 0.5 || block.left >= box.right - 0.5) continue;
    const coversLeft = block.left <= box.left + 1;
    const coversRight = block.right >= box.right - 1;
    if (coversLeft && block.right > left) left = Math.max(left, block.right);
    if (coversRight && block.left < right) right = Math.min(right, block.left);
    if (!coversLeft && !coversRight) {
      if (block.left + block.width / 2 < box.left + box.width / 2) left = Math.max(left, block.right);
      else right = Math.min(right, block.left);
    }
  }
  const width = Math.max(0, right - left);
  return {
    width: width || box.width,
    height: box.height,
    insetX: width ? left - box.left : 0,
  };
}

function placeRailEdge(panel, edge) {
  if (!panel) return;
  if (barsOnRight()) {
    panel.style.left = "auto";
    panel.style.right = edge;
  } else {
    panel.style.right = "";
    panel.style.left = edge;
  }
}

function layoutBarsRight() {
  const siteRail = document.querySelector("[data-site-rail]");
  const menu = document.querySelector(".site-menu");
  const main = document.querySelector("main");
  const task = document.querySelector("[data-homework-task]");
  if (!siteRail) return;
  const parts = [];
  placeRailEdge(siteRail, "0");
  siteRail.style.width = barCollapsed(siteRail) ? COLLAPSED_W : "";
  parts.push(barWidth(siteRail, RAIL_W));
  placeCollapser(siteRail, joinLeft(parts));
  if (menu && !menu.hidden) {
    placeRailEdge(menu, joinLeft(parts));
    parts.push(MODAL_W);
  } else if (menu) {
    menu.style.left = "";
    menu.style.right = "";
  }
  const stack = [
    [inkRail, RAIL_W],
    [zoomRail, RAIL_W],
    [progressRail, RAIL_W],
  ];
  const pairOn = railVisible(pairRail);
  const dictateOn = railVisible(dictateRail);
  if (dictateOn && !pairOn) stack.push([dictateRail, DICTATE_W]);
  for (const [panel, openW] of stack) {
    if (!railVisible(panel)) {
      placeCollapser(panel, "0");
      continue;
    }
    placeRailEdge(panel, joinLeft(parts));
    panel.style.width = barCollapsed(panel) ? COLLAPSED_W : "";
    parts.push(barWidth(panel, openW));
    placeCollapser(panel, joinLeft(parts));
  }
  const stackRight = joinLeft(parts);
  if (main) {
    main.style.marginLeft = "0";
    main.style.marginRight = stackRight;
  }
  if (task) {
    task.style.left = "0";
    task.style.right = stackRight;
  }
  const chat = document.querySelector(".chat-tray--immerse:not([hidden])");
  if (chat) {
    chat.style.left = "0";
    chat.style.right = "auto";
  }
  const contentParts = chat ? [MODAL_W] : [];
  const contentLeft = joinLeft(contentParts);
  const panes = [readPane, zoomPane].filter(Boolean);
  if (pairOn) {
    const pairW = barWidth(pairRail, RAIL_W);
    const dictateW = dictateOn ? barWidth(dictateRail, DICTATE_W) : "0";
    const used = parts.concat(contentParts, pairW);
    if (dictateOn) used.push(dictateW);
    const half = `calc((100% - (${used.join(" + ")})) / 2)`;
    if (readPane) {
      readPane.style.left = contentLeft;
      readPane.style.right = "auto";
      readPane.style.width = half;
    }
    pairRail.style.left = joinLeft(contentParts.concat(half));
    pairRail.style.right = "auto";
    pairRail.style.width = barCollapsed(pairRail) ? COLLAPSED_W : "";
    placeCollapser(pairRail, `calc(100% - (${joinLeft(contentParts.concat(half, pairW))}))`);
    if (dictateOn) {
      dictateRail.style.left = joinLeft(contentParts.concat(half, pairW));
      dictateRail.style.right = "auto";
      dictateRail.style.width = barCollapsed(dictateRail) ? COLLAPSED_W : "";
      placeCollapser(dictateRail, `calc(100% - (${joinLeft(contentParts.concat(half, pairW, dictateW))}))`);
    } else {
      placeCollapser(dictateRail, "0");
    }
    if (zoomPane) {
      zoomPane.style.left = joinLeft(contentParts.concat(half, pairW, dictateOn ? dictateW : "0"));
      zoomPane.style.right = "auto";
      zoomPane.style.width = dictateOn ? `calc(${half} - ${dictateW})` : half;
    }
    document.querySelectorAll(".homework-task__modal, .homework-review-progress").forEach((node) => {
      node.style.left = "0";
      node.style.right = stackRight;
    });
  } else {
    placeCollapser(pairRail, "0");
    if (!dictateOn) placeCollapser(dictateRail, "0");
    panes.forEach((pane) => {
      pane.style.left = contentLeft;
      pane.style.right = stackRight;
      pane.style.width = "";
    });
    document.querySelectorAll(".homework-task__modal, .homework-review-progress").forEach((node) => {
      node.style.left = contentLeft;
      node.style.right = stackRight;
    });
  }
}

function layoutBars() {
  const siteRail = document.querySelector("[data-site-rail]");
  const menu = document.querySelector(".site-menu");
  const main = document.querySelector("main");
  const task = document.querySelector("[data-homework-task]");
  if (!siteRail) return;
  if (phoneClassLayout()) {
    layoutPhoneBars();
    scheduleRefitClassSheet();
    return;
  }
  placePhoneMenuButton();
  undockPhoneTrays();
  if (barsOnRight()) {
    layoutBarsRight();
    scheduleRefitClassSheet();
    return;
  }
  const parts = [];
  siteRail.style.right = "";
  siteRail.style.left = "0";
  siteRail.style.width = barCollapsed(siteRail) ? COLLAPSED_W : "";
  parts.push(barWidth(siteRail, RAIL_W));
  placeCollapser(siteRail, joinLeft(parts));
  if (menu && !menu.hidden) {
    menu.style.right = "";
    menu.style.left = joinLeft(parts);
    parts.push(MODAL_W);
  }
  const stack = [
    [inkRail, RAIL_W],
    [zoomRail, RAIL_W],
    [progressRail, RAIL_W],
  ];
  const pairOn = railVisible(pairRail);
  const dictateOn = railVisible(dictateRail);
  if (dictateOn && !pairOn) stack.push([dictateRail, DICTATE_W]);
  for (const [panel, openW] of stack) {
    if (!railVisible(panel)) {
      placeCollapser(panel, "0");
      continue;
    }
    panel.style.right = "";
    panel.style.left = joinLeft(parts);
    panel.style.width = barCollapsed(panel) ? COLLAPSED_W : "";
    parts.push(barWidth(panel, openW));
    placeCollapser(panel, joinLeft(parts));
  }
  const stackLeft = joinLeft(parts);
  if (main) {
    main.style.marginLeft = stackLeft;
    main.style.marginRight = "0";
  }
  if (task) {
    task.style.left = stackLeft;
    task.style.right = "0";
  }
  const chat = document.querySelector(".chat-tray--immerse:not([hidden])");
  if (chat) {
    chat.style.left = stackLeft;
    chat.style.right = "auto";
  }
  const contentParts = chat ? parts.concat(MODAL_W) : parts.slice();
  const contentLeft = joinLeft(contentParts);
  const panes = [readPane, zoomPane].filter(Boolean);
  if (pairOn) {
    const pairW = barWidth(pairRail, RAIL_W);
    const dictateW = dictateOn ? barWidth(dictateRail, DICTATE_W) : "0";
    const used = contentParts.concat(pairW);
    if (dictateOn) used.push(dictateW);
    const half = `calc((100% - (${used.join(" + ")})) / 2)`;
    if (readPane) {
      readPane.style.left = contentLeft;
      readPane.style.right = "auto";
      readPane.style.width = half;
    }
    pairRail.style.right = "";
    pairRail.style.left = joinLeft(contentParts.concat(half));
    pairRail.style.width = barCollapsed(pairRail) ? COLLAPSED_W : "";
    placeCollapser(pairRail, joinLeft(contentParts.concat(half, pairW)));
    if (dictateOn) {
      dictateRail.style.right = "";
      dictateRail.style.left = joinLeft(contentParts.concat(half, pairW));
      dictateRail.style.width = barCollapsed(dictateRail) ? COLLAPSED_W : "";
      placeCollapser(dictateRail, joinLeft(contentParts.concat(half, pairW, dictateW)));
    } else {
      placeCollapser(dictateRail, "0");
    }
    if (zoomPane) {
      zoomPane.style.left = joinLeft(contentParts.concat(half, pairW, dictateOn ? dictateW : "0"));
      zoomPane.style.right = "auto";
      zoomPane.style.width = dictateOn ? `calc(${half} - ${dictateW})` : half;
    }
    document.querySelectorAll(".homework-task__modal, .homework-review-progress").forEach((node) => {
      node.style.left = joinLeft(contentParts.concat(half, pairW, dictateOn ? dictateW : "0"));
      node.style.right = "0";
    });
  } else {
    placeCollapser(pairRail, "0");
    if (!dictateOn) placeCollapser(dictateRail, "0");
    panes.forEach((pane) => {
      pane.style.left = contentLeft;
      pane.style.right = "0";
      pane.style.width = "";
    });
    document.querySelectorAll(".homework-task__modal, .homework-review-progress").forEach((node) => {
      node.style.left = contentLeft;
      node.style.right = "0";
    });
  }
  scheduleRefitClassSheet();
}

function mountClassCollapsers() {
  const siteRail = document.querySelector("[data-site-rail]");
  if (siteRail) {
    keepBarLabel(siteRail, "Menú");
    collapseButton(siteRail, "Plegar menú", "Mostrar menú");
  }
  if (inkRail) {
    keepBarLabel(inkRail, "Clase");
    collapseButton(inkRail, "Plegar clase", "Mostrar clase");
  }
  if (zoomRail) {
    keepBarLabel(zoomRail, "Actividad");
    collapseButton(zoomRail, "Plegar actividad", "Mostrar actividad");
  }
  if (progressRail) {
    keepBarLabel(progressRail, "Progreso");
    collapseButton(progressRail, "Plegar progreso", "Mostrar progreso");
  }
  if (pairRail) {
    keepBarLabel(pairRail, "Preguntas");
    collapseButton(pairRail, "Plegar preguntas", "Mostrar preguntas");
  }
  if (dictateRail) {
    keepBarLabel(dictateRail, "Dictado");
    collapseButton(dictateRail, "Plegar dictado", "Mostrar dictado");
  }
  const menu = document.querySelector(".site-menu");
  if (menu) new MutationObserver(() => layoutBars()).observe(menu, { attributes: true, attributeFilter: ["hidden"] });
  layoutBars();
}

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (gate) gate.remove();
build();
await boot();

function el(tag, attrs = {}, text) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs)) {
    if (value == null || value === false) continue;
    if (key === "class") node.className = value;
    else if (key === "hidden") node.hidden = true;
    else if (key.startsWith("data-") || key.startsWith("aria-") || key === "role" || key === "type" || key === "title" || key === "id") {
      node.setAttribute(key, value === true ? "" : String(value));
    } else node[key] = value;
  }
  if (text != null) node.append(document.createTextNode(text));
  return node;
}

function railButton(title, onClick, opts = {}) {
  const button = el("button", { type: "button", title, "aria-label": opts.label || title });
  if (opts.icon) button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, opts.icon));
  else button.append(document.createTextNode(opts.mark || ""));
  if (opts.pressed !== undefined) button.setAttribute("aria-pressed", String(opts.pressed));
  if (opts.ink) button.dataset.ink = opts.ink;
  if (opts.className) button.classList.add(opts.className);
  button.disabled = Boolean(opts.disabled);
  button.addEventListener("click", onClick);
  return button;
}

// Modal Debatir. Esta regla vive junta en tres sitios; un cambio en uno
// exige el mismo cambio en los otros dos:
// - código: frontend/js/pages/v2-clases.js, debateChrome, paintDrawRail,
//   paintZoomRail, paintSheetRail, openRebuttal, closeRebuttal, undoLast,
//   clearCurrentFragment
// - documentación: docs/debatir-modal.md
// - regla de Cursor: .cursor/rules/debatir-modal.mdc
// Esta regla vale solo en la actividad inmersiva y en el par inmersivo.
// Fuera de esos dos modos, Debatir se queda como estaba. Mientras Debatir
// está abierto en esos dos modos, acercar, dibujar, borrar, deshacer y
// vaciar operan ese modal, no el recuadro de respuesta. Se ocultan la
// barra 2, Revisar y Chat. Al cerrar, esos controles vuelven al recuadro
// de respuesta.
function debateOpen() {
  const host = state.rebuttalHost;
  return Boolean(host && !host.hidden);
}

function debateChrome() {
  return debateOpen() && (state.mode === "activity" || state.mode === "pair");
}

function debateWritable() {
  return debateChrome() && !state.rebuttalHost._padShowSaved && state.data?.access?.guardar !== false;
}

function legacySheetDay(day) {
  return day >= LEGACY_SHEET_FROM && day <= LEGACY_SHEET_UNTIL;
}

function planOnlyDay(day) {
  return day > 0 && day < LEGACY_SHEET_FROM;
}

function legacyClass() {
  return Boolean(state.data?.legacy);
}

function canInk() {
  if (legacyClass()) return false;
  if (debateWritable()) return true;
  return state.mode === "activity" || state.mode === "pair" || state.mode === "dictate";
}

function sheetHandOnly() {
  return legacyClass() || state.mode === "sheet";
}

function rebuttalHasInk() {
  const svg = state.rebuttalHost?._svg;
  const inner = svg ? svg.innerHTML : "";
  return inner.includes("<path") || inner.includes("<circle");
}

function applyRebuttalTransform() {
  const stageEl = state.rebuttalHost?._stage;
  if (!stageEl) return;
  const zoom = state.rebuttalZoom || 1;
  const x = state.rebuttalPanX || 0;
  const y = state.rebuttalPanY || 0;
  stageEl.style.transform = `translate(${x}px, ${y}px) scale(${zoom})`;
}

function resetRebuttalView() {
  state.rebuttalZoom = 1;
  state.rebuttalPanX = 0;
  state.rebuttalPanY = 0;
  state.rebuttalPanFrom = null;
  state.rebuttalPinch = null;
  state.rebuttalFingers = new Map();
  applyRebuttalTransform();
}

function zoomRebuttalAt(clientX, clientY, factor) {
  const pad = state.rebuttalHost?._pad;
  if (!pad) return;
  const box = pad.getBoundingClientRect();
  const oldZoom = state.rebuttalZoom || 1;
  const next = clampZoom(oldZoom * factor);
  if (next === oldZoom) return;
  const px = clientX - box.left;
  const py = clientY - box.top;
  const sx = (px - (state.rebuttalPanX || 0)) / oldZoom;
  const sy = (py - (state.rebuttalPanY || 0)) / oldZoom;
  state.rebuttalZoom = next;
  state.rebuttalPanX = px - sx * next;
  state.rebuttalPanY = py - sy * next;
  applyRebuttalTransform();
}

function rebuttalFingerDistance() {
  const pts = [...(state.rebuttalFingers || new Map()).values()];
  if (pts.length < 2) return 0;
  return Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
}

function bindRebuttalGestures(pad) {
  if (!pad || pad.dataset.debateBound === "1") return;
  pad.dataset.debateBound = "1";
  pad.addEventListener("pointerdown", (event) => {
    if (!debateChrome()) return;
    state.rebuttalFingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (state.rebuttalFingers.size >= 2) {
      state.rebuttalPinch = { dist: rebuttalFingerDistance(), zoom: state.rebuttalZoom || 1 };
      state.rebuttalPanFrom = null;
      return;
    }
    if (state.tool === "pan") {
      state.rebuttalPanFrom = { x: event.clientX, y: event.clientY };
      pad.setPointerCapture(event.pointerId);
      event.preventDefault();
    }
  });
  pad.addEventListener("pointermove", (event) => {
    if (!debateChrome() || !state.rebuttalFingers.has(event.pointerId)) return;
    state.rebuttalFingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (state.rebuttalFingers.size >= 2 && state.rebuttalPinch?.dist) {
      state.rebuttalZoom = clampZoom(state.rebuttalPinch.zoom * (rebuttalFingerDistance() / state.rebuttalPinch.dist));
      applyRebuttalTransform();
      return;
    }
    if (state.tool === "pan" && state.rebuttalPanFrom) {
      state.rebuttalPanX += event.clientX - state.rebuttalPanFrom.x;
      state.rebuttalPanY += event.clientY - state.rebuttalPanFrom.y;
      state.rebuttalPanFrom = { x: event.clientX, y: event.clientY };
      applyRebuttalTransform();
      event.preventDefault();
    }
  });
  const release = (event) => {
    state.rebuttalFingers.delete(event.pointerId);
    if (state.rebuttalFingers.size < 2) state.rebuttalPinch = null;
    if (!state.rebuttalFingers.size) state.rebuttalPanFrom = null;
  };
  pad.addEventListener("pointerup", release);
  pad.addEventListener("pointercancel", release);
  pad.addEventListener("wheel", (event) => {
    if (!debateChrome()) return;
    const delta = wheelDelta(event);
    if (!delta) return;
    event.preventDefault();
    zoomRebuttalAt(event.clientX, event.clientY, delta > 0 ? 0.9 : 1.1);
  }, { passive: false });
}

function undoRebuttal() {
  const last = (state.rebuttalUndo || []).pop();
  const svg = state.rebuttalHost?._svg;
  if (last == null || !svg) return;
  svg.innerHTML = last;
  paintZoomRail();
}

function clearRebuttalPad() {
  if (!debateWritable()) return;
  const svg = state.rebuttalHost?._svg;
  if (!svg || !rebuttalHasInk()) return;
  state.rebuttalUndo.push(svg.innerHTML);
  svg.replaceChildren();
  paintZoomRail();
}

function enterDebateChrome() {
  if (state.mode !== "activity" && state.mode !== "pair") return;
  document.body.classList.add("homework-debate-on", "homework-zoom-rail-on");
  if (state.chat?.isOpen?.()) state.chat.close();
  if (debateWritable() && state.tool !== "erase") state.tool = "draw";
  state.rebuttalUndo = [];
  resetRebuttalView();
  paintRail();
  paintZoomRail();
}

function leaveDebateChrome() {
  document.body.classList.remove("homework-debate-on");
  paintModes();
  paintRail();
}

function askAdvanceLocked() {
  return state.mode === "activity";
}

function askPerfect(index) {
  return unitScore(askUnits()[index]) === 100;
}

function firstOpenAsk() {
  const units = askUnits();
  for (let i = 0; i < units.length; i += 1) {
    if (unitScore(units[i]) !== 100) return i;
  }
  return Math.max(0, units.length - 1);
}

function canOpenAsk(index) {
  if (!askAdvanceLocked()) return true;
  if (index <= state.askAt) return true;
  return index <= firstOpenAsk();
}

// Continuar con puntaje 100. Esta regla vive junta en tres sitios; un cambio
// en uno exige el mismo cambio en los otros dos:
// - código: frontend/js/pages/v2-clases.js, continuePerfectAsk
// - documentación: docs/continuar-puntaje-perfecto.md
// - regla de Cursor: .cursor/rules/continuar-puntaje-perfecto.mdc
// Cuando una pregunta queda completamente aprobada, con puntaje 100, y el
// usuario pulsa Continuar: si la clase estaba antes en actividad inmersiva,
// se abre la pregunta siguiente en ese modo inmersivo; si esa pregunta
// perfectamente calificada es la última, se abre la vista de la hoja
// completa. Un puntaje menor que 100 no toma este camino. La revisión, la
// réplica y el avance de la actividad se quedan como están, salvo este
// camino de Continuar.
function continuePerfectAsk() {
  const units = askUnits();
  const next = state.askAt + 1;
  if (next >= units.length) {
    setMode("sheet");
    return;
  }
  hideScore();
  state.askAt = next;
  paintModes();
  paintRail();
}

function pencilControl() {
  const wrap = el("span", { class: "site-rail__pencil-wrap" });
  const write = canInk();
  const pencil = railButton("Lápiz", (event) => {
    event.preventDefault();
    event.stopPropagation();
    setTool("draw");
  }, {
    icon: "draw",
    className: "site-rail__pencil",
    pressed: write && state.tool === "draw",
    disabled: !write,
  });
  pencil.addEventListener("pointerdown", (event) => {
    event.stopPropagation();
    if (!write) return;
    setTool("draw");
  });
  const toErase = state.tool !== "erase";
  let nubArmed = false;
  const nub = railButton(toErase ? "Borrador" : "Lápiz", (event) => {
    event.preventDefault();
    event.stopPropagation();
    if (nubArmed) {
      nubArmed = false;
      return;
    }
    setTool(state.tool === "erase" ? "draw" : "erase");
  }, {
    icon: toErase ? "ink_eraser" : "draw",
    className: "site-rail__pencil-nub",
    ink: toErase ? "erase" : "",
    pressed: write && state.tool === "erase",
    disabled: !write,
  });
  nub.addEventListener("pointerdown", (event) => {
    event.stopPropagation();
    if (!write) return;
    nubArmed = true;
    setTool(state.tool === "erase" ? "draw" : "erase");
  });
  wrap.append(pencil, nub);
  return wrap;
}

function colorButton() {
  const button = railButton("Color del lápiz", openColorModal, {});
  const swatch = el("span", { class: "homework-task__swatch" });
  swatch.style.background = state.color;
  button.replaceChildren(swatch);
  return button;
}

function strokeButton() {
  return railButton(`Grosor ${state.stroke} mm`, openStrokeModal, { icon: "line_weight" });
}

function build() {
  root.replaceChildren();
  stage = el("div", { class: "homework-task__stage" });
  stage.dataset.tool = state.tool;
  fit = el("div", { class: "homework-task__fit" });
  sheetEl = el("div", { class: "homework-task__sheet v2-sheet" });
  fit.append(sheetEl);
  stage.append(fit);
  loader = el("div", { class: "homework-task__loading", role: "status", "aria-live": "polite", hidden: "" });
  loader.classList.add("page-loader");
  loader.append(el("span", { class: "page-loader__spinner homework-task__spinner", "aria-hidden": "true" }), el("span", { class: "page-loader__label" }, "Cargando"));
  stage.append(loader);
  if (typeof ResizeObserver !== "undefined") {
    new ResizeObserver(() => scheduleRefitClassSheet()).observe(stage);
  }
  clock = el("p", { class: "homework-task__time", hidden: "" });
  clockTimer = window.setInterval(paintClock, 1000);
  const work = el("div", { class: "homework-task__work" });
  work.append(stage);
  root.append(work, clock);
  inkRail = el("aside", { class: "homework-ink-rail", "aria-label": "Dibujo y hojas" });
  zoomRail = el("aside", { class: "homework-zoom-rail", "aria-label": "Actividad" });
  progressRail = el("aside", { class: "homework-progress-rail", "aria-label": "Progreso" });
  pairRail = el("aside", { class: "homework-progress-rail homework-pair-rail", "aria-label": "Preguntas" });
  dictateRail = el("aside", { class: "homework-dictate-rail", "aria-label": "Dictado" });
  document.body.append(inkRail, zoomRail, progressRail, pairRail, dictateRail);
  mountClassCollapsers();
  readPane = el("div", { class: "homework-task__zoom homework-task__read", hidden: "", role: "region", "aria-label": "Clase inmersiva" });
  zoomPane = el("div", { class: "homework-task__zoom", hidden: "", role: "region", "aria-label": "Actividad inmersiva" });
  document.body.append(readPane, zoomPane);
  modal = buildBoardModal();
  compareModal = buildCompareModal();
  buildColorModal();
  buildStrokeModal();
  syncInkHsv();
  fragTray = el("aside", { class: "v2-frag-tray", hidden: "", "aria-label": "Fragmentos" });
  document.body.append(fragTray);
  window.addEventListener("resize", () => {
    paintRail();
  });
  window.addEventListener("orientationchange", () => {
    layoutBars();
  });
  window.matchMedia(PHONE_CLASS_MQ).addEventListener("change", () => {
    if (!state.reviewHost || state.reviewHost.hidden || !state.reviewScore) return;
    showScore(state.reviewScore.rows, state.reviewScore.average);
  });
  window.addEventListener("online", () => { void flushQueue(); paintSync(); });
  window.addEventListener("offline", paintSync);
  document.addEventListener("fullscreenchange", paintRail);
  document.addEventListener("keydown", (event) => {
    if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
      const tag = document.activeElement?.tagName;
      const typing = tag === "INPUT" || tag === "TEXTAREA" || document.activeElement?.isContentEditable;
      if (typing) return;
      if (compareModal && !compareModal.hidden) return;
      if (modal && !modal.hidden) return;
      const errorModal = document.getElementById("error-modal");
      if (errorModal && !errorModal.hidden) return;
      if (state.mode !== "class") return;
      event.preventDefault();
      stepClassSlide(event.key === "ArrowLeft" ? -1 : 1);
      return;
    }
    if (event.key !== "Escape") return;
    if (colorModal && !colorModal.hidden) {
      closeColorModal();
      return;
    }
    if (strokeModal && !strokeModal.hidden) {
      closeStrokeModal();
      return;
    }
    if (compareModal && !compareModal.hidden) {
      closeCompare();
      return;
    }
    if (modal && !modal.hidden) closeBoard();
  });
  bindSheetGestures();
  presenceTimer = window.setInterval(() => { void reportPresence(); }, 8000);
  flushTimer = window.setInterval(() => { void flushQueue(); }, 4000);
}

function dialogShell(id, heading) {
  const host = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", { class: "homework-task__dialog", role: "dialog", "aria-modal": "true", "aria-labelledby": id });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id }, heading);
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", () => {
    host.hidden = true;
    paintRail();
  });
  head.append(title, close);
  const body = el("div", { class: "homework-task__dialog-body" });
  dialog.append(head, body);
  host.append(dialog);
  document.body.append(host);
  host._title = title;
  host._body = body;
  layoutBars();
  return host;
}

function buildBoardModal() {
  const host = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--board",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "v2-week-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  modalBack = el("button", { type: "button", title: "Semanas", "aria-label": "Volver a las semanas", hidden: "" });
  modalBack.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "arrow_back"));
  modalBack.addEventListener("click", boardBack);
  modalTitle = el("nav", { class: "homework-task__dialog-title homework-task__crumbs", id: "v2-week-title", "aria-label": "Ruta" });
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeBoard);
  head.append(modalBack, modalTitle, close);
  modalBody = el("div", { class: "homework-task__weeks" });
  dialog.append(head, modalBody);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeBoard();
  });
  document.body.append(host);
  host._title = modalTitle;
  host._body = modalBody;
  return host;
}

function buildCompareModal() {
  const host = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--compare",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "v2-compare-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", {
    class: "homework-task__dialog-title",
    id: "v2-compare-title",
    "data-compare-title": "",
  }, "Comparar");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeCompare);
  head.append(title, close);
  const body = el("div", { class: "homework-task__compare", "data-compare-row": "" });
  dialog.append(head, body);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeCompare();
  });
  document.body.append(host);
  host._title = title;
  host._body = body;
  return host;
}

function closeBoard() {
  if (!modal) return;
  if (!state.data?.class) {
    openBoard();
    return;
  }
  modal.hidden = true;
  document.body.classList.remove("homework-plan-sheet");
  if (inkRail) inkRail.hidden = false;
  paintRail();
}

function closeCompare() {
  if (!compareModal) return;
  compareModal.hidden = true;
  paintRail();
}

function studentLabel() {
  const row = state.students.find((item) => item.studentKey === state.studentKey);
  return row?.displayName || state.studentKey || "Estudiante";
}

function levelTitle() {
  return LEVELS.find(([slug]) => slug === state.nivel)?.[1] || "3er grado";
}

function levelHasSubjects() {
  return state.nivel === CURRICULUM_LEVEL || state.nivel === DT1_LEVEL;
}

function nivelFromStudent() {
  const row = state.students.find((item) => item.studentKey === state.studentKey);
  return row?.grade === "DT1" ? DT1_LEVEL : CURRICULUM_LEVEL;
}

function crumbItems() {
  const student = { label: studentLabel(), go: () => { void openStudents(); } };
  const level = { label: levelTitle(), go: openLevels };
  const weeks = { label: "Semanas", go: openWeeks };
  const week = { label: `S${state.modalWeek}`, go: () => { void showWeek(state.modalWeek); } };
  if (state.modalStep === "students") return [{ label: "Estudiante", current: true }];
  if (state.modalStep === "levels") return [student, { label: "Nivel", current: true }];
  if (state.modalStep === "weeks") return [student, level, { label: "Semanas", current: true }];
  if (state.modalStep === "days") return [student, level, weeks, { label: `S${state.modalWeek}`, current: true }];
  if (state.modalStep === "plan") return [student, level, weeks, week, { label: state.planCrumb || "Plan", current: true }];
  return [{ label: "Clases", current: true }];
}

function paintCrumbs() {
  if (!modalTitle) return;
  modalTitle.replaceChildren();
  crumbItems().forEach((item, index) => {
    if (index > 0) modalTitle.append(el("span", { class: "homework-task__crumb-sep", "aria-hidden": "true" }, "/"));
    if (item.go && !item.current) {
      const button = el("button", { type: "button" }, item.label);
      button.addEventListener("click", item.go);
      modalTitle.append(button);
      return;
    }
    modalTitle.append(el("span", item.current ? { "aria-current": "page" } : {}, item.label));
  });
}

function setBack(label, hidden) {
  if (!modalBack) return;
  modalBack.hidden = hidden;
  if (!hidden) {
    modalBack.title = label;
    modalBack.setAttribute("aria-label", label);
  }
  paintCrumbs();
}

function boardBack() {
  if (state.modalStep === "plan") void showWeek(state.modalWeek);
  else if (state.modalStep === "days") openWeeks();
  else if (state.modalStep === "weeks") openLevels();
  else void openStudents();
}

function dayDate(day) {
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

function todayStamp() {
  const now = new Date();
  const month = String(now.getMonth() + 1).padStart(2, "0");
  const date = String(now.getDate()).padStart(2, "0");
  return `${now.getFullYear()}-${month}-${date}`;
}

function dayPassed(day) {
  const planned = state.dayPlans.get(day)?.calendarDate;
  const stamp = typeof planned === "string" && planned ? planned : dayDate(day);
  return stamp < todayStamp();
}

async function loadDayPlan(day) {
  if (state.dayPlans.has(day)) return state.dayPlans.get(day);
  try {
    const res = await fetch(`/eoschool/requirements/curriculum/day-sheets/d${day}.mppe-day.json`);
    if (!res.ok) return null;
    const doc = await res.json();
    if (Array.isArray(doc?.sections)) {
      const plan = { ...doc, sections: doc.sections.filter((item) => item?.id) };
      state.dayPlans.set(day, plan);
      return plan;
    }
  } catch {
    /* El tablero sigue con las materias del catálogo. */
  }
  return null;
}

async function loadLegacyScores(force = false) {
  if (!force && state.legacyScores) return state.legacyScores;
  if (!state.studentKey) {
    state.legacyScores = {};
    return state.legacyScores;
  }
  const q = new URLSearchParams({ studentKey: state.studentKey });
  const res = await apiSend(`/eoschool/curriculum/progress?${q}`);
  state.legacyScores = res.status === 200 && res.data?.activityScores && typeof res.data.activityScores === "object"
    ? res.data.activityScores
    : {};
  return state.legacyScores;
}

async function loadDaySections(day, force = false) {
  if (!force && state.daySections.has(day)) return state.daySections.get(day);
  if (planOnlyDay(day)) {
    state.daySections.set(day, []);
    return [];
  }
  if (legacySheetDay(day)) {
    const q = new URLSearchParams({ planDay: String(day) });
    if (state.studentKey) q.set("studentKey", state.studentKey);
    const res = await apiSend(`/eoschool/curriculum/homework?${q}`);
    if (res.status !== 200 && state.daySections.has(day)) return state.daySections.get(day);
    const scores = await loadLegacyScores(force);
    const sections = (Array.isArray(res.data?.sections) ? res.data.sections : []).map((row) => {
      const id = row?.id;
      const key = `d${day}:${id}`;
      const score = scores[key];
      return score == null ? { id } : { id, score };
    });
    state.daySections.set(day, sections);
    return sections;
  }
  const q = new URLSearchParams({ planDay: String(day) });
  if (state.studentKey) q.set("studentKey", state.studentKey);
  const res = await apiSend(`/eoschool/curriculum/homework-v2?${q}`);
  if (res.status !== 200 && state.daySections.has(day)) return state.daySections.get(day);
  const sections = Array.isArray(res.data?.sections) ? res.data.sections : [];
  state.daySections.set(day, sections);
  return sections;
}

function weekDays(week) {
  const first = (week - 1) * 5 + 1;
  return [0, 1, 2, 3, 4].map((index) => first + index);
}

function weekReady(days) {
  return days.every((day) => state.dayPlans.has(day) && state.daySections.has(day));
}

function weekScoreStamp(days) {
  return days.map((day) => JSON.stringify(state.daySections.get(day) || null)).join("|");
}

async function refreshWeekScores(week, days) {
  const before = weekScoreStamp(days);
  await Promise.all(days.map(async (day) => {
    await loadDaySections(day, true);
  }));
  if (state.modalWeek !== week || state.modalStep !== "days") return;
  if (weekScoreStamp(days) !== before) paintWeek(days);
}

function prefetchWeek(week) {
  if (!week || !levelHasSubjects()) return;
  const days = weekDays(week);
  if (weekReady(days)) return;
  void Promise.all(days.map(async (day) => {
    await Promise.all([loadDayPlan(day), loadDaySections(day)]);
  }));
}

async function boot() {
  const students = await apiSend("/eoschool/curriculum/students");
  const days = await apiSend("/eoschool/curriculum/homework-v2");
  state.students = students.data?.students || [];
  state.days = days.data?.days || [];
  const q = new URLSearchParams(location.search);
  state.studentKey = q.get("studentKey") || state.students[0]?.studentKey || "";
  state.nivel = nivelFromStudent();
  state.planDay = Number(q.get("planDay") || 0);
  state.section = q.get("section") || "";
  state.sheet = Number(q.get("sheet") || 1) || 1;
  if (legacySheetDay(state.planDay) && state.section && state.studentKey) {
    await openLegacyClass();
    prefetchWeek(Math.ceil(state.planDay / 5));
  } else if (state.planDay >= FROM_DAY && state.section && state.studentKey) {
    await openClass();
    prefetchWeek(Math.ceil(state.planDay / 5));
  } else openBoard();
  paintRail();
}

function rememberURL() {
  const q = new URLSearchParams();
  if (state.studentKey) q.set("studentKey", state.studentKey);
  if (state.planDay) q.set("planDay", String(state.planDay));
  if (state.section) q.set("section", state.section);
  if (state.sheet) q.set("sheet", String(state.sheet));
  history.replaceState(null, "", `${location.pathname}?${q}`);
}

function openBoard() {
  document.body.classList.add("homework-plan-sheet");
  if (inkRail) inkRail.hidden = true;
  if (readPane) readPane.hidden = true;
  if (zoomPane) zoomPane.hidden = true;
  if (compareModal) compareModal.hidden = true;
  document.body.classList.remove("homework-progress-rail-on", "homework-zoom-rail-on", "homework-pair-rail-on", "homework-dictate-rail-on", "homework-ask-lock");
  modal.hidden = false;
  if (state.planDay >= 1) void showWeek(Math.ceil(state.planDay / 5));
  else if (state.studentKey) openLevels();
  else void openStudents();
  paintClock();
  paintRail();
}

async function openStudents() {
  state.modalStep = "students";
  state.modalWeek = 0;
  modal.hidden = false;
  setBack("", true);
  modalBody.className = "homework-task__levels";
  modalBody.replaceChildren(pageLoaderNode({ view: true }));
  paintRail();
  if (!state.students.length) {
    const res = await apiSend("/eoschool/curriculum/students");
    if (state.modalStep !== "students") return;
    state.students = res.data?.students || [];
  }
  if (!state.students.length) {
    modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Sin estudiantes"));
    return;
  }
  modalBody.replaceChildren(
    ...state.students.map((student) => {
      const button = el("button", {
        type: "button",
        "aria-pressed": String(student.studentKey === state.studentKey),
      }, student.displayName || student.studentKey);
      button.addEventListener("click", () => {
        if (state.studentKey !== student.studentKey) {
          state.daySections.clear();
          state.legacyScores = null;
        }
        state.studentKey = student.studentKey;
        state.nivel = student.grade === "DT1" ? DT1_LEVEL : CURRICULUM_LEVEL;
        rememberURL();
        openLevels();
      });
      return button;
    }),
  );
}

function openLevels() {
  state.modalStep = "levels";
  state.modalWeek = 0;
  modal.hidden = false;
  setBack("Estudiante", false);
  modalBody.className = "homework-task__levels";
  modalBody.replaceChildren(
    ...LEVELS.map(([slug, label]) => {
      const button = el("button", { type: "button", "aria-pressed": String(slug === state.nivel) }, label);
      button.addEventListener("click", () => {
        if (state.nivel !== slug) {
          state.daySections.clear();
          state.legacyScores = null;
        }
        state.nivel = slug;
        openWeeks();
      });
      return button;
    }),
  );
  paintRail();
}

function openWeeks() {
  state.modalStep = "weeks";
  state.modalWeek = 0;
  modal.hidden = false;
  setBack("Nivel", false);
  modalBody.className = "homework-task__weeks";
  const current = state.planDay >= 1 ? Math.ceil(state.planDay / 5) : FIRST_WEEK;
  const buttons = [];
  for (let week = FIRST_WEEK; week <= WEEK_COUNT; week += 1) {
    const button = el("button", { type: "button", "aria-pressed": String(week === current) }, `s${week}`);
    button.addEventListener("click", () => { void showWeek(week); });
    buttons.push(button);
  }
  modalBody.replaceChildren(...buttons);
  paintRail();
}

async function showWeek(week) {
  state.modalStep = "days";
  state.planCrumb = "";
  state.modalWeek = week;
  modal.hidden = false;
  setBack("Semanas", false);
  modalBody.className = "homework-task__days";
  if (!levelHasSubjects()) {
    modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Este nivel todavía no tiene materias."));
    paintRail();
    return;
  }
  const days = weekDays(week);
  if (weekReady(days)) {
    paintWeek(days);
    paintRail();
    void refreshWeekScores(week, days);
    return;
  }
  modalBody.replaceChildren(pageLoaderNode({ view: true }));
  await Promise.all(days.map(async (day) => {
    await Promise.all([loadDayPlan(day), loadDaySections(day)]);
  }));
  if (state.modalWeek !== week) return;
  paintWeek(days);
  paintRail();
}

function paintWeek(days) {
  if (state.modalStep !== "days") return;
  const cards = days.map((day) => dayCard(day));
  const row = el("div", { class: "homework-task__days" });
  row.style.gridTemplateColumns = "repeat(5, minmax(14rem, 1fr))";
  row.append(...cards);
  modalBody.className = "item-list";
  modalBody.replaceChildren(row);
}

function showDayPlan(day, doc) {
  state.modalStep = "plan";
  state.planCrumb = doc.title || `Día ${day}`;
  setBack("Volver a la semana", false);
  modalBody.className = "item-list";
  modalBody.replaceChildren();
  if (doc.weekProject) modalBody.append(el("strong", {}, `Proyecto de la semana: ${doc.weekProject}`));
  if (doc.phase) modalBody.append(el("span", {}, `Fase: ${doc.phase}`));
  const grid = el("div", { class: "v2-day-plan" });
  for (const item of doc.sections) {
    const card = el("article", { class: "product-dash__card" });
    const time = item.minutesEstimate ? ` · ${item.minutesEstimate} min` : "";
    card.append(el("h3", { class: "product-dash__card-title" }, `${item.label || item.id}${time}`));
    for (const [label, text] of [
      ["Tema", item.topicShort], ["Objetivo", item.objective],
      ["Aprendizaje", item.learning], ["Al terminar", item.canDo],
    ]) {
      if (text) card.append(el("span", {}, `${label}: ${text}`));
    }
    for (const [label, entries] of [["Actividades", item.activities], ["Referencias", item.references]]) {
      if (!entries?.length) continue;
      card.append(el("strong", {}, label));
      entries.forEach((text, index) => card.append(el("span", {}, `${index + 1}. ${text}`)));
    }
    grid.append(card);
  }
  modalBody.append(grid);
  const back = el("button", { class: "btn", type: "button" }, "Volver a la semana");
  back.addEventListener("click", () => { void showWeek(state.modalWeek); });
  modalBody.append(back);
  modalBack.focus();
  modalBody.parentElement.scrollTo(0, 0);
  paintRail();
}

function archiveStampLabel(stamp) {
  const match = /^(\d{4})(\d{2})(\d{2})t(\d{2})(\d{2})(\d{2})z$/.exec(stamp);
  if (!match) return stamp;
  const date = new Date(Date.UTC(+match[1], +match[2] - 1, +match[3], +match[4], +match[5], +match[6]));
  return date.toLocaleString("es", { dateStyle: "medium", timeStyle: "short" });
}

function downloadBlob(blob, name) {
  const url = URL.createObjectURL(blob);
  const link = el("a", { href: url, download: name });
  document.body.append(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

function wait(ms) {
  return new Promise((resolve) => { window.setTimeout(resolve, ms); });
}

async function pullArchive(day, stamp, kind) {
  const params = new URLSearchParams({ studentKey: state.studentKey, planDay: String(day), at: stamp, kind });
  const result = await apiBinary(`/eoschool/curriculum/archive?${params}`);
  if (!result.blob) {
    showErrorModal({
      message: result.data?.message || "No se pudo bajar el archivo.",
      requestId: result.requestId,
    });
    return;
  }
  downloadBlob(result.blob, result.filename || `dia-${day}.${kind}`);
}

async function fillDayArchive(day, box) {
  box.replaceChildren(pageLoaderNode());
  const params = new URLSearchParams({ studentKey: state.studentKey, planDay: String(day) });
  const { status, data, requestId } = await apiSend(`/eoschool/curriculum/archive?${params}`, { cache: "no-store" });
  if (status < 200 || status >= 300) {
    box.replaceChildren(el("p", { class: "hint" }, "No se pudo cargar el archivo."));
    showErrorModal({ message: data?.message || "No se pudo cargar el archivo.", requestId });
    return;
  }
  const copies = Array.isArray(data.copies) ? data.copies : [];
  if (!copies.length) {
    box.replaceChildren(el("p", { class: "hint" }, "Todavía no hay copias de este día."));
    return;
  }
  box.replaceChildren();
  for (const copy of copies) {
    const stamp = String(copy?.at || "");
    if (!stamp) continue;
    const row = el("div", { class: "homework-task__archive-row" });
    const pdf = el("button", { type: "button", class: "btn" }, archiveStampLabel(stamp));
    pdf.addEventListener("click", () => { void pullArchive(day, stamp, "pdf"); });
    const zip = el("button", {
      type: "button",
      class: "homework-task__day-download",
      title: "Bajar las piezas",
      "aria-label": `Bajar las piezas del ${archiveStampLabel(stamp)}`,
    });
    zip.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "folder_zip"));
    zip.addEventListener("click", () => { void pullArchive(day, stamp, "zip"); });
    row.append(pdf, zip);
    box.append(row);
  }
}

async function toggleDayArchive(day, box) {
  if (!box.hidden) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  await fillDayArchive(day, box);
}

let archiveWatch = null;

function openArchiveProgress(title) {
  closeArchiveProgress();
  const host = el("div", {
    class: "homework-review-progress",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-archive-progress-title",
  });
  const box = el("div", { class: "homework-task__dialog" });
  const step = el("p", { class: "homework-review-progress__step" }, "Preparando el día");
  const waitLine = el("p", { class: "homework-review-progress__wait" }, "En este paso desde hace 0 s");
  const track = el("div", { class: "homework-review-progress__track" });
  const fill = el("div", { class: "homework-review-progress__fill" });
  track.append(fill);
  const count = el("p", { class: "homework-review-progress__count" }, "");
  const cancel = el("button", { type: "button", class: "button" }, "Cancelar");
  box.append(
    el("p", { class: "homework-task__dialog-title", id: "homework-archive-progress-title" }, title),
    step,
    waitLine,
    track,
    count,
    cancel,
  );
  host.append(box);
  document.body.append(host);
  layoutBars();
  archiveWatch = { host, step, waitLine, fill, count, cancelled: false, failed: false, stepText: "Preparando el día", stepAt: Date.now(), id: "" };
  cancel.addEventListener("click", () => {
    if (archiveWatch?.failed) {
      closeArchiveProgress();
      return;
    }
    void cancelArchiveWatch();
  });
  archiveWatch.timer = window.setInterval(paintArchiveWait, 1000);
}

function paintArchiveProgress(done, total, step) {
  const watch = archiveWatch;
  if (!watch || watch.cancelled || watch.failed) return;
  const text = String(step || "").trim() || "Preparando el día";
  if (text !== watch.stepText) {
    watch.stepText = text;
    watch.step.textContent = text;
  }
  const ratio = total > 0 ? Math.max(0, Math.min(1, done / total)) : 0;
  watch.fill.style.transform = `scaleX(${ratio})`;
  watch.count.textContent = total > 0 ? `${done} de ${total}` : "";
  paintArchiveWait();
}

function paintArchiveWait() {
  const watch = archiveWatch;
  if (!watch) return;
  const seconds = Math.max(0, Math.round((Date.now() - watch.stepAt) / 1000));
  watch.waitLine.textContent = `En este paso desde hace ${seconds} s`;
}

function closeArchiveProgress() {
  const watch = archiveWatch;
  if (!watch) return;
  window.clearInterval(watch.timer);
  watch.host.remove();
  archiveWatch = null;
}

function failArchiveProgress(message) {
  const watch = archiveWatch;
  if (!watch) return;
  watch.failed = true;
  watch.step.textContent = message;
  const button = watch.host.querySelector("button");
  if (button) button.textContent = "Cerrar";
}

async function cancelArchiveWatch() {
  const watch = archiveWatch;
  if (!watch || watch.cancelled) return;
  watch.cancelled = true;
  const id = watch.id;
  closeArchiveProgress();
  if (!id) return;
  await apiSend("/eoschool/curriculum/archive/cancel", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id }),
  }, { timeoutMs: 15000 });
}

async function watchArchive(id) {
  const deadline = Date.now() + (4 * 60 * 1000);
  while (Date.now() < deadline) {
    if (!archiveWatch || archiveWatch.cancelled) return { cancelled: true };
    await wait(400);
    if (!archiveWatch || archiveWatch.cancelled) return { cancelled: true };
    const st = await apiSend(
      `/eoschool/curriculum/archive?id=${encodeURIComponent(id)}`,
      { method: "GET" },
      { timeoutMs: 20000 },
    );
    if (!archiveWatch || archiveWatch.cancelled) return { cancelled: true };
    if (st.status === 0 || st.status === 502 || st.status === 503 || st.status === 504) continue;
    if (st.status < 200 || st.status >= 300) {
      return { error: st.data?.message || "No se pudo guardar el archivo.", requestId: st.requestId };
    }
    paintArchiveProgress(Number(st.data.done) || 0, Number(st.data.total) || 0, st.data.step);
    if (st.data.status === "cancelled") return { cancelled: true };
    if (st.data.status === "error") {
      return { error: st.data.message || "No se pudo guardar el archivo.", requestId: st.requestId };
    }
    if (st.data.status === "done") return { stamp: st.data.stamp };
  }
  return { error: "El archivo está tardando. Inténtalo otra vez." };
}

async function saveDayArchive(day, button) {
  if (!state.studentKey) return;
  if (!window.confirm(`¿Guardar una copia del día ${day} con las respuestas y los puntajes? Queda en el archivo y se baja el PDF.`)) return;
  button.disabled = true;
  const previous = button.title;
  button.title = "Guardando…";
  openArchiveProgress(`Archivo del día ${day}`);
  try {
    const start = await apiSend("/eoschool/curriculum/archive", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ studentKey: state.studentKey, planDay: day }),
    }, { timeoutMs: 20000 });
    if (!archiveWatch || archiveWatch.cancelled) {
      if (start.data?.id) {
        await apiSend("/eoschool/curriculum/archive/cancel", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ id: start.data.id }),
        }, { timeoutMs: 15000 });
      }
      return;
    }
    if (start.status < 200 || start.status >= 300 || !start.data?.id) {
      failArchiveProgress(start.data?.message || "No se pudo guardar el archivo.");
      return;
    }
    archiveWatch.id = start.data.id;
    const watched = await watchArchive(start.data.id);
    if (!archiveWatch || watched.cancelled || archiveWatch.cancelled) return;
    if (watched.error) {
      failArchiveProgress(watched.error);
      return;
    }
    paintArchiveProgress(1, 1, "Bajando el PDF");
    const params = new URLSearchParams({ studentKey: state.studentKey, planDay: String(day), at: watched.stamp, kind: "pdf" });
    const result = await apiBinary(`/eoschool/curriculum/archive?${params}`, {}, { timeoutMs: 60000 });
    if (!archiveWatch || archiveWatch.cancelled) return;
    if (!result.blob) {
      failArchiveProgress("La copia quedó guardada. No se pudo bajar el PDF.");
      return;
    }
    downloadBlob(result.blob, result.filename || `dia-${day}.pdf`);
    closeArchiveProgress();
    const box = button.closest("article")?.querySelector(".homework-task__archive");
    if (box && !box.hidden) await fillDayArchive(day, box);
  } finally {
    button.disabled = false;
    button.title = previous;
  }
}

function dayCard(day) {
  const past = dayPassed(day);
  const card = el("article", {
    class: `product-dash__card eoschool-curriculum__day-card${past ? " eoschool-curriculum__day-card--past" : ""}`,
    "data-plan-day": String(day),
  });
  const body = el("div", { class: "eoschool-curriculum__day-body" });
  const head = el("div", { class: "homework-task__day-head" });
  const bubble = el("button", {
    type: "button",
    class: "homework-task__day-num",
    title: `Día ${day}`,
    "aria-label": `Día ${day}`,
  }, String(day));
  const downloadDay = el("button", {
    type: "button",
    class: "homework-task__day-download",
    title: "Archivar el día",
    "aria-label": `Archivar el día ${day}`,
  });
  downloadDay.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "cloud_download"));
  downloadDay.addEventListener("click", () => { void saveDayArchive(day, downloadDay); });
  const viewArchive = el("button", {
    type: "button",
    class: "homework-task__day-download",
    title: "Ver el archivo",
    "aria-label": `Ver el archivo del día ${day}`,
  });
  viewArchive.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "folder_open"));
  const archiveList = el("div", { class: "homework-task__archive", hidden: "" });
  viewArchive.addEventListener("click", () => { void toggleDayArchive(day, archiveList); });
  head.append(el("p", { class: "homework-task__day-date" }, dayDate(day)));
  if (day >= FROM_DAY) head.append(downloadDay, viewArchive);
  head.append(bubble);
  body.append(head);
  if (day >= FROM_DAY) body.append(archiveList);
  const doc = state.dayPlans.get(day);
  const topics = new Map((doc?.sections || []).map((item) => [item.id, item]));
  if (!doc) body.append(el("p", { class: "hint" }, "No se pudo cargar el plan."));
  if (doc?.dayKind === "holiday") body.append(el("strong", {}, doc.title));
  if (doc?.phase) body.append(el("strong", { class: "product-dash__card-title" }, `Fase: ${doc.phase}`));
  if (topics.size) {
    const plan = el("button", { type: "button", class: "btn", "aria-label": `Ver plan del día ${day}` }, "Ver plan");
    plan.addEventListener("click", () => showDayPlan(day, doc));
    body.append(plan);
  }
  if (planOnlyDay(day)) {
    bubble.addEventListener("click", () => {
      if (doc) showDayPlan(day, doc);
    });
    bubble.disabled = !doc;
    card.append(body);
    return card;
  }
  const known = new Map((state.daySections.get(day) || []).map((item) => [item.id, item]));
  const rows = SUBJECTS.filter(([id]) => known.has(id) && (state.nivel !== DT1_LEVEL || id === "bib" || id === "imi" || id === "bld") && (state.nivel !== CURRICULUM_LEVEL || (id !== "imi" && id !== "bld")));
  if (!rows.length) body.append(el("p", { class: "homework-task__empty" }, "Sin hoja"));
  for (const [id, label] of rows) {
    const row = el("button", {
      type: "button",
      class: "eoschool-curriculum__subject",
      "data-curriculum-section": id,
    }, label);
    const score = scoreNumber(known.get(id)?.score);
    if (score != null) {
      const shown = Math.trunc(score);
      row.append(el("span", {
        class: "eoschool-curriculum__subject-score",
        "data-mark": scoreBand(shown),
        title: `Puntaje de ${label}: ${shown}`,
      }, String(shown)));
    }
    row.addEventListener("click", () => openSheet(day, id));
    const group = el("div", { class: "homework-task__subject-row" });
    group.append(row);
    const topic = topics.get(id)?.topicShort;
    if (topic) group.append(el("p", { class: "hint" }, topic));
    body.append(group);
  }
  const openable = rows[0];
  bubble.addEventListener("click", () => {
    if (openable) openSheet(day, openable[0]);
  });
  bubble.disabled = !openable;
  card.append(body);
  return card;
}

function openSheet(day, sectionId) {
  if (planOnlyDay(day)) return;
  state.planDay = day;
  state.section = sectionId;
  state.sheet = 1;
  state.mode = "sheet";
  resetView();
  modal.hidden = true;
  document.body.classList.remove("homework-plan-sheet");
  if (inkRail) inkRail.hidden = false;
  if (legacySheetDay(day)) void openLegacyClass();
  else void openClass();
}

function svgNode(markup, className) {
  const raw = String(markup || "").trim();
  if (!raw) return null;
  const doc = new DOMParser().parseFromString(raw, "image/svg+xml");
  const svg = doc.documentElement;
  if (!svg || svg.querySelector("parsererror") || svg.nodeName.toLowerCase() !== "svg") return null;
  const node = document.importNode(svg, true);
  node.classList.add(className);
  node.setAttribute("width", "100%");
  node.setAttribute("height", "100%");
  node.setAttribute("aria-hidden", "true");
  return node;
}

async function openLegacyClass() {
  showLoader(true);
  rememberURL();
  document.body.classList.remove("homework-plan-sheet");
  if (inkRail) inkRail.hidden = false;
  if (modal) modal.hidden = true;
  state.mode = "sheet";
  state.tool = "pan";
  const q = new URLSearchParams({ studentKey: state.studentKey, planDay: String(state.planDay), section: state.section });
  const res = await apiSend(`/eoschool/curriculum/homework?${q}`);
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir la clase.");
    showLoader(false);
    openBoard();
    return;
  }
  const sheets = Array.isArray(res.data?.sheets) ? res.data.sheets : [];
  if (!sheets.length) {
    showLoader(false);
    openBoard();
    modalBody.append(el("p", { class: "homework-task__empty" }, "Este día no tiene hoja."));
    return;
  }
  const scores = await loadLegacyScores();
  const score = scores[`d${state.planDay}:${state.section}`];
  state.data = {
    legacy: true,
    planDay: state.planDay,
    section: state.section,
    sheets,
    inks: Array.isArray(res.data?.inks) ? res.data.inks : [],
    photos: Array.isArray(res.data?.photos) ? res.data.photos : [],
    score: score == null ? null : score,
    class: {
      sheets: sheets.map((page) => ({
        index: page.index,
        kind: page.kind === "actividad" || page.kind === "evidencia" || page.kind === "clase" ? page.kind : "hoja",
      })),
      items: [],
    },
    access: { guardar: false, revision: false, chat: false, dictado: false, audio: false },
  };
  clockStart = Date.now();
  await paint();
  showLoader(false);
  prefetchWeek(Math.ceil(state.planDay / 5));
  paintRail();
}

async function openClass(opts = {}) {
  const afterReview = Boolean(opts.afterReview);
  reviewLog("openClass.start", { afterReview, day: state.planDay, section: state.section, sheet: state.sheet });
  showLoader(true);
  rememberURL();
  document.body.classList.remove("homework-plan-sheet");
  if (inkRail) inkRail.hidden = false;
  if (modal) modal.hidden = true;
  const q = new URLSearchParams({ studentKey: state.studentKey, planDay: String(state.planDay), section: state.section });
  const res = await apiSend(`/eoschool/curriculum/homework-v2?${q}`);
  reviewLog("openClass.fetch", { afterReview, status: res.status, requestId: res.requestId, works: Array.isArray(res.data?.works) ? res.data.works.length : 0 });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir la clase.");
    showLoader(false);
    openBoard();
    return;
  }
  state.data = res.data;
  if (state.planDay === 58 && state.section === "mat") {
    state.color = "#c62828";
  }
  if (!afterReview) {
    state.inkLive = new Map();
    state.inkSaveTail = new Map();
    state.inkSaveGen = new Map();
    state.inkSaveForce = new Map();
  }
  if (state.data.class?.items) nestPairs(state.data.class.items);
  if (!res.data.class) {
    showLoader(false);
    openBoard();
    modalBody.append(el("p", { class: "homework-task__empty" }, res.data.message || "Este niño no tiene clase v2 asignada."));
    return;
  }
  clockStart = Date.now();
  reviewLog("openClass.restore", { afterReview });
  await restoreWorks();
  if (afterReview) reviewLog("openClass.skipConflicts", { afterReview });
  else await checkConflicts();
  reviewLog("openClass.paint", { afterReview });
  await paint();
  showLoader(false);
  void reportPresence();
  void reportAllFragments();
  prefetchWeek(Math.ceil(state.planDay / 5));
  paintRail();
  reviewLog("openClass.done", { afterReview, revision: state.data?.access?.revision, score: state.data?.score });
}

async function restoreWorks() {
  const works = new Map((state.data.works || []).map((row) => [`${row.sheet}|${row.itemId}`, row]));
  for (const item of state.data.class.items || []) {
    const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
    const work = works.get(`${item.sheet}|${item.id}`);
    const local = await readV2Item(key);
    if (work?.svg) {
      if (!local?.svg || (local.rev || 0) <= (work.rev || 0)) await writeV2Item(key, { svg: work.svg, rev: work.rev || 0, score: work.score });
    }
  }
}

async function checkConflicts() {
  const works = new Map((state.data.works || []).map((row) => [`${row.sheet}|${row.itemId}`, row]));
  for (const item of state.data.class.items || []) {
    if (!itemIsAnswer(item.kind) || item.kind === "foto") continue;
    const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
    const local = await readV2Item(key);
    const work = works.get(`${item.sheet}|${item.id}`);
    if (local?.svg && work?.svg && local.svg !== work.svg) {
      await openConflict(item, local, work);
      return;
    }
  }
}

function openConflict(item, local, work) {
  return new Promise((resolve) => {
    const host = el("div", { class: "homework-task__modal homework-task__modal--conflict" });
    const dialog = el("div", {
      class: "homework-task__dialog homework-task__dialog--conflict",
      role: "dialog",
      "aria-modal": "true",
      "aria-labelledby": "v2-conflict-title",
    });
    const head = el("div", { class: "homework-task__dialog-head" });
    const title = el("p", { class: "homework-task__dialog-title", id: "v2-conflict-title" }, "Dos copias");
    const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
    close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
    head.append(title, close);
    const body = el("div", { class: "v2-conflict" });
    const note = el("p", { class: "v2-conflict__note" }, `El fragmento ${item.id} no coincide.`);
    const row = el("div", { class: "v2-frag-compare" });
    row.append(previewBox("Este aparato", local.svg), previewBox("Servidor", work.svg));
    const actions = el("div", { class: "v2-conflict__actions" });
    const keepLocal = el("button", { type: "button" }, "Quedarme con este aparato");
    const keepServer = el("button", { type: "button" }, "Quedarme con el servidor");
    actions.append(keepLocal, keepServer);
    body.append(note, row, actions);
    dialog.append(head, body);
    host.append(dialog);
    document.body.append(host);
    layoutBars();
    const finish = () => {
      host.remove();
      resolve();
    };
    close.addEventListener("click", finish);
    keepLocal.addEventListener("click", async () => {
      host.remove();
      await rememberInk(item, local.svg);
      await saveItem(item, local.svg, true);
      resolve();
    });
    keepServer.addEventListener("click", async () => {
      const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
      state.inkLive.set(key, work.svg);
      await writeV2Item(key, { svg: work.svg, rev: work.rev || 0 });
      host.remove();
      resolve();
    });
  });
}

function previewBox(title, svg) {
  const box = el("div", { class: "v2-frag-preview" });
  box.append(el("p", {}, title));
  const ink = el("div", { class: "v2-frag-preview__ink" });
  ink.innerHTML = svg || "";
  box.append(ink);
  return box;
}

function showLoader(on) {
  if (loader) loader.hidden = !on;
}

function reviewLog(step, detail = {}) {
  console.log("[v2-review]", step, {
    reviewing,
    cancelled: reviewCancelled,
    watch: Boolean(reviewWatch),
    day: state.planDay,
    section: state.section,
    sheet: state.sheet,
    mode: state.mode,
    ...detail,
  });
}

function reviewWait(promise, ms, label) {
  let timer = 0;
  const timeout = new Promise((_, reject) => {
    timer = window.setTimeout(() => reject(new Error(`${label} tardó demasiado`)), ms);
  });
  return Promise.race([promise, timeout]).finally(() => window.clearTimeout(timer));
}

function openReviewProgress(title) {
  reviewLog("progress.open", { title, hadWatch: Boolean(reviewWatch) });
  closeReviewProgress();
  reviewCancelled = false;
  const host = el("div", {
    class: "homework-review-progress",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "v2-review-progress-title",
  });
  const box = el("div", { class: "homework-task__dialog" });
  const label = el("span", { class: "homework-review-progress__label" }, "Preparando la revisión");
  const loader = el("span", { class: "homework-review-progress__loader", "aria-hidden": "true" });
  const pill = el("span", { class: "homework-review-progress__pill" });
  pill.append(label, loader);
  const step = el("p", { class: "homework-review-progress__step" });
  step.append(pill);
  const waitLine = el("p", { class: "homework-review-progress__wait" }, "En este paso desde hace 0 s");
  const track = el("div", { class: "homework-review-progress__track" });
  const fill = el("div", { class: "homework-review-progress__fill" });
  track.append(fill);
  const count = el("p", { class: "homework-review-progress__count" }, "");
  const cancel = el("button", { type: "button", class: "button" }, "Cancelar");
  box.append(
    el("p", { class: "homework-task__dialog-title", id: "v2-review-progress-title" }, title),
    step,
    waitLine,
    track,
    count,
    cancel,
  );
  host.append(box);
  document.body.append(host);
  layoutBars();
  reviewWatch = { host, step, pill, label, waitLine, fill, count, cancelled: false, stepText: "", stepAt: Date.now() };
  cancel.addEventListener("click", () => {
    reviewLog("progress.cancel", { title });
    reviewCancelled = true;
    if (reviewWatch) reviewWatch.cancelled = true;
    closeReviewProgress();
  });
  reviewWatch.timer = window.setInterval(paintReviewWait, 1000);
}

function paintReviewProgress(done, total, step) {
  const watch = reviewWatch;
  if (!watch || watch.cancelled) return;
  const text = String(step || "").trim() || "Preparando la revisión";
  if (text !== watch.stepText) {
    watch.stepText = text;
    watch.stepAt = Date.now();
    watch.label.textContent = text;
  }
  const ratio = total > 0 ? Math.max(0, Math.min(1, done / total)) : 0;
  watch.fill.style.transform = `scaleX(${ratio})`;
  watch.count.textContent = total > 0 ? `${done} de ${total}` : "";
  paintReviewWait();
}

function paintReviewWait() {
  const watch = reviewWatch;
  if (!watch) return;
  const seconds = Math.max(0, Math.round((Date.now() - watch.stepAt) / 1000));
  watch.waitLine.textContent = `En este paso desde hace ${seconds} s`;
}

function closeReviewProgress() {
  const watch = reviewWatch;
  if (!watch) return;
  reviewLog("progress.close", { step: watch.stepText });
  window.clearInterval(watch.timer);
  watch.host.remove();
  reviewWatch = null;
}

function reviewStopped() {
  return reviewCancelled;
}

function currentPage() {
  const sheets = state.data?.class?.sheets || [];
  return sheets.find((row) => row.index === state.sheet) || sheets[0];
}

function pageItems() {
  const page = currentPage();
  return (state.data?.class?.items || []).filter((item) => item.sheet === (page?.index || 1));
}

function classSheetIndex() {
  const sheets = state.data?.class?.sheets || [];
  const found = sheets.find((row) => row.kind === "clase" || row.kind === "class");
  return found ? found.index : 0;
}

function unitText(item) {
  const own = String(item?.text || "").trim();
  if (own) return own;
  return svgPlain(item?.svg);
}

function speakPlain(text) {
  return String(text || "")
    .replace(/\*\*/g, "")
    .replace(/^\s*(?:[*-]|\d+\.)\s+/gm, "")
    .replace(/\s+/g, " ")
    .trim();
}

function listKind(line) {
  const raw = String(line || "").trim();
  if (raw.startsWith("* ") || raw.startsWith("- ")) return "ul";
  if (/^\d+\.\s/.test(raw)) return "ol";
  return "";
}

function appendRichInline(parent, text) {
  const raw = String(text || "");
  const re = /\*\*(.+?)\*\*/g;
  let last = 0;
  let match = re.exec(raw);
  while (match) {
    if (match.index > last) parent.append(document.createTextNode(raw.slice(last, match.index)));
    parent.append(el("strong", {}, match[1]));
    last = match.index + match[0].length;
    match = re.exec(raw);
  }
  if (last < raw.length) parent.append(document.createTextNode(raw.slice(last)));
}

function paintRich(block, raw) {
  const lines = String(raw || "").split(/\n/).map((line) => line.trim()).filter(Boolean);
  if (!lines.length) return false;
  const kind = listKind(lines[0]);
  if (kind && lines.every((line) => listKind(line) === kind)) {
    const list = el(kind, { class: "homework-task__read-list" });
    for (const line of lines) {
      const body = kind === "ul" ? line.replace(/^[*-]\s+/, "") : line.replace(/^\d+\.\s+/, "");
      const item = el("li");
      appendRichInline(item, body);
      list.append(item);
    }
    block.append(list);
    return true;
  }
  for (const line of lines) {
    const p = el("p", { class: "homework-task__read-text" });
    appendRichInline(p, line);
    block.append(p);
  }
  return true;
}

function classUnits() {
  const sheet = classSheetIndex();
  if (!sheet) return [];
  const all = state.data?.class?.items || [];
  if (state.section === "imi" || state.section === "bld") {
    const frames = all.filter((item) => item.kind === "iframe");
    if (frames.length) return frames;
  }
  return all.filter((item) => item.sheet === sheet && (item.kind === "unidad" || item.kind === "dictado" || item.kind === "titulo" || item.kind === "parrafo" || item.kind === "iframe"));
}

function answerSheetIndex() {
  if (pageItems().some((item) => itemIsAnswer(item.kind) && item.kind !== "foto")) return state.sheet;
  const sheets = state.data?.class?.sheets || [];
  const activity = sheets.find((row) => row.kind === "actividad" || row.kind === "activity");
  if (activity) return activity.index;
  const found = (state.data?.class?.items || []).find((item) => itemIsAnswer(item.kind) && item.kind !== "foto");
  return found?.sheet || state.sheet;
}

function askUnits() {
  const sheet = answerSheetIndex();
  return (state.data?.class?.items || []).filter((item) => item.sheet === sheet && itemIsAnswer(item.kind) && item.kind !== "foto");
}

function dictateUnits() {
  const items = pageItems().filter((item) => item.kind === "dictado");
  const out = [];
  for (const item of items) {
    const parts = splitParagraphs(item.text);
    if (!parts.length) out.push({ item, text: item.text || "", n: out.length + 1 });
    else parts.forEach((text) => out.push({ item, text, n: out.length + 1 }));
  }
  return out;
}

function isDictatePage() {
  return pageItems().some((item) => item.kind === "dictado" || item.kind === "dictado-respuesta");
}

function paintLegacy() {
  if (!state.data?.legacy) return;
  state.mode = "sheet";
  state.tool = "pan";
  const page = (state.data.sheets || []).find((row) => row.index === state.sheet) || state.data.sheets?.[0];
  sheetEl.replaceChildren();
  sheetEl.classList.add("v2-sheet");
  sheetEl.dataset.lattice = "";
  const bg = svgNode(page?.backgroundSvg, "v2-sheet__legacy");
  if (bg) sheetEl.appendChild(bg);
  const ink = (state.data.inks || []).find((row) => row.index === (page?.index || state.sheet));
  const overlay = svgNode(ink?.svg, "v2-sheet__legacy-ink");
  if (overlay) sheetEl.appendChild(overlay);
  paintModes();
  scheduleRefitClassSheet();
  paintClock();
}

async function paint() {
  if (state.data?.legacy) {
    paintLegacy();
    return;
  }
  if (!state.data?.class) return;
  const page = currentPage();
  sheetEl.replaceChildren();
  sheetEl.classList.add("v2-sheet");
  fitSheetFont();
  const lattice = sheetLattice(state.section, page?.lattice);
  sheetEl.dataset.lattice = lattice;
  sheetEl.appendChild(blankSheetSVG(page?.header || "", lattice, state.planDay));
  const works = new Map((state.data.works || []).map((row) => [`${row.sheet}|${row.itemId}`, row]));
  for (const item of paintOrder(pageItems())) {
    const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
    const local = await readV2Item(key);
    const work = works.get(`${item.sheet}|${item.id}`);
    placeItem(sheetEl, item, {
      lattice,
      svg: liveInk(item, local, work),
      score: itemScore(item) ?? local?.score,
      rebuttal: itemHasRebuttal(item),
      photoUrl: item.kind === "foto"
        ? `/api/eoschool/curriculum/homework-v2/photo?studentKey=${encodeURIComponent(state.studentKey)}&planDay=${state.planDay}&section=${state.section}&sheet=${item.sheet}&item=${item.id}`
        : "",
      ink: true,
      onScore: (row) => openSavedScore(row),
      onRebuttal: (row) => openSavedRebuttal(row),
      onPick: (row) => openSheetItem(row),
      onPhoto: state.data.access?.guardar === false ? null : (row, file) => void savePhoto(row, file),
    });
  }
  paintModes();
  scheduleRefitClassSheet();
  paintClock();
}

function clampZoom(value) {
  return Math.min(4, Math.max(0.4, value));
}

function fingerDistance() {
  const pts = [...state.fingers.values()];
  if (pts.length < 2) return 0;
  return Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
}

function resetView() {
  state.userZoom = 1;
  state.panX = 0;
  state.panY = 0;
  state.fingers.clear();
  state.pinch = null;
  state.panFrom = null;
}

function sheetNaturalSize(opts) {
  const rootSize = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  let naturalW = sheetEl?.offsetWidth || 66 * rootSize;
  let naturalH = sheetEl?.offsetHeight || 51 * rootSize;
  if (opts?.paintExtent && sheetEl) {
    const page = currentPage();
    const lattice = sheetLattice(state.section, page?.lattice);
    if (lattice === "lines") {
      const box = sheetEl.getBoundingClientRect();
      for (const el of sheetEl.querySelectorAll(".v2-item__text")) {
        const range = document.createRange();
        range.selectNodeContents(el);
        for (const rect of range.getClientRects()) {
          naturalW = Math.max(naturalW, rect.right - box.left);
          naturalH = Math.max(naturalH, rect.bottom - box.top);
        }
      }
    }
  }
  return { naturalW, naturalH };
}

function fitSheetFont() {
  if (!sheetEl) return;
  const width = sheetEl.clientWidth;
  if (!(width > 0)) return;
  const root = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  const mm = width / PAGE_W;
  const page = currentPage();
  const lattice = sheetLattice(state.section, page?.lattice);
  const step = lattice === "grid" ? 3 : lattice === "lines" ? 6 : 4;
  const type = lattice === "lines" ? 4 : 3;
  sheetEl.style.fontSize = `${(type * mm) / root}rem`;
  sheetEl.style.lineHeight = `${(step * mm) / root}rem`;
}

function fitSheet() {
  if (!stage || !fit) return;
  fitSheetFont();
  fit.style.transform = "none";
  const fitBox = stageFitRect();
  const { naturalW, naturalH } = sheetNaturalSize({ paintExtent: true });
  if (!fitBox || !fitBox.width || !fitBox.height || !naturalW || !naturalH) return;
  const pad = STAGE_FIT_PAD;
  const fitW = Math.max(0, fitBox.width - pad * 2);
  const fitH = Math.max(0, fitBox.height - pad * 2);
  const zoom = Math.min(fitW / naturalW, fitH / naturalH) * state.userZoom;
  const x = fitBox.insetX + pad + (fitW - naturalW * zoom) / 2 + state.panX;
  const y = pad + (fitH - naturalH * zoom) / 2 + state.panY;
  fit.style.left = "0px";
  fit.style.top = "0px";
  fit.style.transformOrigin = "0 0";
  fit.style.transform = `translate(${x}px, ${y}px) scale(${zoom})`;
  fit.dataset.scaled = "";
}

function wheelDelta(event) {
  if (event.deltaY) return event.deltaY;
  if (event.deltaX) return event.deltaX;
  if (event.wheelDelta) return -event.wheelDelta;
  return 0;
}

function sheetWheelOpen() {
  if (!stage || !fit || document.body.classList.contains("homework-plan-sheet")) return false;
  if (readPane && !readPane.hidden) return false;
  if (zoomPane && !zoomPane.hidden) return false;
  if (modal && !modal.hidden) return false;
  if (compareModal && !compareModal.hidden) return false;
  const errorModal = document.getElementById("error-modal");
  if (errorModal && !errorModal.hidden) return false;
  return true;
}

function overSheetStage(event) {
  if (!stage) return false;
  const box = stage.getBoundingClientRect();
  if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) return false;
  if (!(event.target instanceof Element)) return true;
  return !event.target.closest(".homework-task__modal, .error-modal, .site-menu, .site-rail, .homework-ink-rail, .homework-zoom-rail, .homework-progress-rail, .homework-dictate-rail, .v2-frag-tray, .chat-tray, .agent-sidebar, .v2-collapse");
}

function zoomSheetAt(clientX, clientY, factor) {
  if (!stage || !fit) return;
  const stageBox = stage.getBoundingClientRect();
  const fitBox = stageFitRect();
  const pad = STAGE_FIT_PAD;
  const fitW = fitBox ? Math.max(0, fitBox.width - pad * 2) : 0;
  const fitH = fitBox ? Math.max(0, fitBox.height - pad * 2) : 0;
  fitSheetFont();
  const savedTransform = fit.style.transform;
  fit.style.transform = "none";
  const { naturalW, naturalH } = sheetNaturalSize({ paintExtent: true });
  fit.style.transform = savedTransform;
  if (!stageBox.width || !stageBox.height || !fitBox || !fitW || !fitH || !naturalW || !naturalH) return;
  const fitZoom = Math.min(fitW / naturalW, fitH / naturalH);
  const oldZoom = fitZoom * state.userZoom;
  const nextUser = clampZoom(state.userZoom * factor);
  if (!oldZoom || nextUser === state.userZoom) {
    fitSheet();
    return;
  }
  const newZoom = fitZoom * nextUser;
  const oldX = fitBox.insetX + pad + (fitW - naturalW * oldZoom) / 2 + state.panX;
  const oldY = pad + (fitH - naturalH * oldZoom) / 2 + state.panY;
  const px = clientX - stageBox.left;
  const py = clientY - stageBox.top;
  const sheetX = (px - oldX) / oldZoom;
  const sheetY = (py - oldY) / oldZoom;
  state.userZoom = nextUser;
  state.panX = px - sheetX * newZoom - fitBox.insetX - pad - (fitW - naturalW * newZoom) / 2;
  state.panY = py - sheetY * newZoom - pad - (fitH - naturalH * newZoom) / 2;
  fitSheet();
}

function onSheetWheel(event) {
  if (debateChrome()) return;
  if (!sheetWheelOpen() || !overSheetStage(event)) return;
  const delta = wheelDelta(event);
  if (!delta) return;
  event.preventDefault();
  zoomSheetAt(event.clientX, event.clientY, delta > 0 ? 0.9 : 1.1);
}

function bindSheetGestures() {
  const remember = (event) => {
    state.fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  };
  const photoControl = (event) => event.target instanceof Element && Boolean(event.target.closest("input, button, a"));
  stage.addEventListener("pointerdown", (event) => {
    if (photoControl(event)) return;
    remember(event);
    if (state.fingers.size >= 2) {
      state.pinch = { dist: fingerDistance(), zoom: state.userZoom };
      state.panFrom = null;
      if (stage) stage.dataset.panning = "";
      return;
    }
    if (state.tool === "pan") {
      state.panFrom = { x: event.clientX, y: event.clientY };
      stage.dataset.panning = "true";
      stage.setPointerCapture(event.pointerId);
      event.preventDefault();
    }
  }, true);
  stage.addEventListener("pointermove", (event) => {
    if (!state.fingers.has(event.pointerId)) return;
    remember(event);
    if (state.fingers.size >= 2 && state.pinch?.dist) {
      state.userZoom = clampZoom(state.pinch.zoom * (fingerDistance() / state.pinch.dist));
      fitSheet();
      return;
    }
    if (state.tool === "pan" && state.panFrom) {
      state.panX += event.clientX - state.panFrom.x;
      state.panY += event.clientY - state.panFrom.y;
      state.panFrom = { x: event.clientX, y: event.clientY };
      fitSheet();
      event.preventDefault();
    }
  }, true);
  const release = (event) => {
    if (photoControl(event)) return;
    state.fingers.delete(event.pointerId);
    if (state.fingers.size < 2) state.pinch = null;
    if (!state.fingers.size) {
      state.panFrom = null;
      if (stage) stage.dataset.panning = "";
    }
  };
  stage.addEventListener("pointerup", release, true);
  stage.addEventListener("pointercancel", release, true);
  window.addEventListener("wheel", onSheetWheel, { passive: false, capture: true });
}

function itemInkKey(item) {
  return v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
}

function liveInk(item, local, work) {
  const key = itemInkKey(item);
  if (state.inkLive.has(key)) return state.inkLive.get(key);
  return local?.svg || work?.svg || "";
}

function emptyInk(item) {
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${item.w} ${item.h}"></svg>`;
}

async function rememberInk(item, svg) {
  const key = itemInkKey(item);
  state.inkLive.set(key, svg);
  const prev = await readV2Item(key);
  await writeV2Item(key, { svg, rev: prev?.rev || 0, score: prev?.score });
}

async function onInkDone(item, svg) {
  const raw = svgFromInk(svg, item);
  const key = itemInkKey(item);
  const hadLive = state.inkLive.has(key);
  const beforeLive = state.inkLive.get(key);
  state.inkLive.set(key, raw);
  const local = hadLive ? null : await readV2Item(key);
  state.undo.push({ id: item.id, svg: hadLive ? (beforeLive || "") : (local?.svg || "") });
  await rememberInk(item, raw);
  paintRail();
  paintZoomRail();
  await saveItem(item, raw, false);
  if (!state.inkLive.has(key) || state.inkLive.get(key) === raw) syncInk(item, raw);
}

function syncInk(item, raw) {
  const inner = innerSVG(raw);
  for (const node of document.querySelectorAll(`[data-item="${CSS.escape(item.id)}"] .v2-item__ink`)) {
    if (node.dataset.drawing === "1") continue;
    if (node.innerHTML !== inner) node.innerHTML = inner;
  }
}

function saveItem(item, svg, force) {
  if (legacyClass()) return Promise.resolve();
  const key = itemInkKey(item);
  const gen = (state.inkSaveGen.get(key) || 0) + 1;
  state.inkSaveGen.set(key, gen);
  if (force) state.inkSaveForce.set(key, true);
  const prevTail = state.inkSaveTail.get(key) || Promise.resolve();
  const next = prevTail.then(
    () => runQueuedSave(item, svg, key, gen),
    () => runQueuedSave(item, svg, key, gen),
  );
  state.inkSaveTail.set(key, next);
  return next;
}

async function runQueuedSave(item, svg, key, gen) {
  if (state.inkSaveGen.get(key) !== gen) return;
  const forced = Boolean(state.inkSaveForce.get(key));
  if (forced) state.inkSaveForce.delete(key);
  await saveItemNow(item, svg, forced);
}

async function putInk(item, svg, rev) {
  return apiSend("/eoschool/curriculum/homework-v2/item", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey, planDay: state.planDay, section: state.section,
      sheet: item.sheet, itemId: item.id, kind: item.kind, pairId: item.pairId || "",
      x: item.x, y: item.y, w: item.w, h: item.h, svg, rev,
    }),
  });
}

async function saveItemNow(item, svg, force) {
  if (state.data?.access?.guardar === false) return;
  const key = itemInkKey(item);
  let latest = state.inkLive.get(key) || svg;
  const prev = await readV2Item(key);
  latest = state.inkLive.get(key) || latest;
  const rev = (prev?.rev || 0) + 1;
  await writeV2Item(key, { svg: latest, rev, score: prev?.score });
  latest = state.inkLive.get(key) || latest;
  const body = {
    studentKey: state.studentKey, planDay: state.planDay, section: state.section,
    sheet: item.sheet, itemId: item.id, kind: item.kind, pairId: item.pairId || "",
    x: item.x, y: item.y, w: item.w, h: item.h, svg: latest, rev: force ? 0 : (prev?.rev || 0),
  };
  state.saving = true;
  paintSync();
  let res = await putInk(item, latest, body.rev);
  if (res.status === 409) {
    const retrySvg = state.inkLive.get(key) || latest;
    res = await putInk(item, retrySvg, res.data?.item?.rev || 0);
    body.svg = retrySvg;
  }
  state.saving = false;
  const kept = state.inkLive.get(key) || body.svg;
  if (res.status === 200) {
    await dropV2Queue(key);
    const keptLocal = await readV2Item(key);
    const keptScore = res.data?.item?.score ?? keptLocal?.score ?? prev?.score;
    await writeV2Item(key, { svg: kept, rev: res.data?.item?.rev || rev, score: keptScore });
  } else {
    await putV2Queue(key, { ...body, svg: kept, key, fragmentId: item.id, queued: true });
    const keptLocal = await readV2Item(key);
    await writeV2Item(key, { svg: kept, rev: prev?.rev || 0, score: keptLocal?.score ?? prev?.score });
  }
  await reportFragment(item, kept, res.status !== 200);
  await refreshPending();
  paintSync();
}

async function refreshPending() {
  const rows = await listV2Queue();
  state.pending = rows.filter((row) => row.studentKey === state.studentKey && row.planDay === state.planDay && row.section === state.section).length;
}

async function flushQueue() {
  const rows = await listV2Queue();
  for (const row of rows) {
    const res = await apiSend("/eoschool/curriculum/homework-v2/item", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        studentKey: row.studentKey, planDay: row.planDay, section: row.section,
        sheet: row.sheet, itemId: row.itemId, kind: row.kind, pairId: row.pairId || "",
        x: row.x, y: row.y, w: row.w, h: row.h, svg: (row.key && state.inkLive.get(row.key)) || row.svg, rev: 0,
      }),
    });
    if (res.status === 200) await dropV2Queue(row.key);
    else break;
  }
  await refreshPending();
  paintSync();
}

async function savePhoto(item, file) {
  if (legacyClass()) return;
  const body = new FormData();
  body.set("studentKey", state.studentKey);
  body.set("planDay", String(state.planDay));
  body.set("section", state.section);
  body.set("sheet", String(item.sheet));
  body.set("item", item.id);
  body.set("image", file);
  const res = await apiSend("/eoschool/curriculum/homework-v2/photo", { method: "POST", body });
  const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
  if (res.status !== 200) {
    state.photoWarn.add(key);
    apiFail(res.data?.message || "No se guardó la foto.");
  } else {
    state.photoWarn.delete(key);
    await openClass();
  }
}

async function itemInkSVG(item) {
  const key = itemInkKey(item);
  if (state.inkLive.has(key)) {
    const live = state.inkLive.get(key) || "";
    reviewLog("ink.live", { item: item.id, chars: live.length });
    return live;
  }
  const local = await reviewWait(readV2Item(key), 8000, "La copia local");
  if (local?.svg) {
    reviewLog("ink.local", { item: item.id, chars: local.svg.length, rev: local.rev || 0 });
    return local.svg;
  }
  const work = (state.data?.works || []).find((row) => row.sheet === item.sheet && row.itemId === item.id);
  const svg = work?.svg || "";
  reviewLog("ink.work", { item: item.id, chars: svg.length, rev: work?.rev || 0 });
  return svg;
}

async function waitItemSave(item) {
  const key = itemInkKey(item);
  reviewLog("save.wait", { item: item.id, pending: Boolean(state.inkSaveTail.get(key)) });
  const started = Date.now();
  while (true) {
    const tail = state.inkSaveTail.get(key);
    if (!tail) break;
    const left = 10000 - (Date.now() - started);
    if (left <= 0) throw new Error("El guardado tardó demasiado");
    await reviewWait(tail.catch(() => {}), left, "El guardado");
    if (state.inkSaveTail.get(key) === tail) break;
  }
  const queued = (await listV2Queue()).some((row) => (row.key || "") === key);
  reviewLog("save.wait.done", { item: item.id, ms: Date.now() - started, queued });
  if (queued) throw new Error("No se guardó la respuesta.");
}

async function reviewItem(item, quiet) {
  if (legacyClass()) return;
  const seq = quiet ? reviewSeq : ++reviewSeq;
  reviewLog("item.start", {
    seq,
    quiet,
    item: item?.id,
    itemSheet: item?.sheet,
    revision: state.data?.access?.revision,
    scoreHostHidden: state.reviewHost ? state.reviewHost.hidden : null,
  });
  if (!item?.id) {
    reviewLog("item.skip.missing", { seq });
    return null;
  }
  if (state.data?.access?.revision === false) {
    reviewLog("item.skip.revision", { seq });
    return null;
  }
  if (!quiet) {
    if (reviewing) {
      reviewLog("item.skip.busy", { seq });
      return null;
    }
    reviewing = true;
    hideScore();
    paintRail();
    openReviewProgress("Revisando la pregunta");
    paintReviewProgress(0, 1, "Preparando la pregunta");
  }
  try {
    await waitItemSave(item);
    if (item.sheet !== state.sheet) {
      reviewLog("item.sheet", { seq, from: state.sheet, to: item.sheet });
      state.sheet = item.sheet;
      resetView();
      rememberURL();
      await paint();
    }
    if (reviewStopped()) {
      reviewLog("item.stopped", { seq, at: "antes-del-recorte" });
      return null;
    }
    const promptItem = (state.data.class.items || []).find((row) => row.id === item.pairId) || item;
    const stored = await itemInkSVG(item);
    reviewLog("item.crop.start", { seq, item: item.id, stored: Boolean(stored), w: item.w, h: item.h });
    const blob = stored ? await reviewWait(cropSVG(stored, item), 15000, "El recorte") : await reviewWait(cropItem(sheetEl, item), 15000, "El recorte");
    reviewLog("item.crop.done", { seq, item: item.id, bytes: blob?.size || 0, type: blob?.type || "" });
    if (!blob) {
      reviewLog("item.crop.empty", { seq, item: item.id });
      if (!quiet) apiFail("No se pudo recortar la pregunta.");
      return null;
    }
    if (reviewStopped()) {
      reviewLog("item.stopped", { seq, at: "despues-del-recorte" });
      return null;
    }
    const body = new FormData();
    body.set("studentKey", state.studentKey);
    body.set("planDay", String(state.planDay));
    body.set("section", state.section);
    body.set("sheet", String(item.sheet));
    body.set("item", item.id);
    body.set("prompt", unitText(promptItem) || promptItem.id);
    body.set("image", blob, "item.png");
    if (!quiet) paintReviewProgress(0, 1, "Leyendo la respuesta");
    reviewLog("item.post.start", { seq, item: item.id, bytes: blob.size });
    const posted = Date.now();
    const res = await apiSend("/eoschool/curriculum/homework-v2/review-item", { method: "POST", body, timeoutMs: 300000 });
    reviewLog("item.post.done", {
      seq,
      item: item.id,
      status: res.status,
      requestId: res.requestId,
      error: res.data?.error || "",
      ms: Date.now() - posted,
      score: res.data?.score,
    });
    if (reviewStopped()) {
      reviewLog("item.stopped", { seq, at: "despues-del-envio" });
      return null;
    }
    const holdProgress = !quiet && state.mode === "activity";
    if (!quiet && !holdProgress) closeReviewProgress();
    if (res.status !== 200) {
      apiFail(res.data?.message || "No se revisó el ítem.");
      return null;
    }
    if (!quiet) {
      state.reviewView = true;
      await openClass({ afterReview: true });
      await applyItemReview(item, res.data);
      await paint();
      paintProgress();
      showScore([{ item, data: res.data }], classScoreValue(res.data?.average));
      if (holdProgress) closeReviewProgress();
      reviewLog("item.score", { seq, item: item.id, score: res.data?.score });
    } else {
      await applyItemReview(item, res.data);
    }
    reviewLog("item.done", { seq, item: item.id, quiet });
    return res.data;
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    reviewLog("item.error", { seq, item: item?.id, quiet, err: message });
    if (!quiet) apiFail(message || "No se revisó el ítem.");
    return null;
  } finally {
    if (!quiet) {
      closeReviewProgress();
      reviewing = false;
      paintRail();
      reviewLog("item.finally", { seq, item: item?.id });
    }
  }
}

async function reviewAll() {
  if (legacyClass()) return;
  const seq = ++reviewSeq;
  const items = askUnits();
  reviewLog("all.start", {
    seq,
    count: items.length,
    reviewing,
    revision: state.data?.access?.revision,
    scoreHostHidden: state.reviewHost ? state.reviewHost.hidden : null,
    ids: items.map((row) => row.id),
  });
  if (reviewing) {
    reviewLog("all.skip.busy", { seq });
    return;
  }
  if (state.data?.access?.revision === false) {
    reviewLog("all.skip.revision", { seq });
    return;
  }
  reviewing = true;
  hideScore();
  paintRail();
  const rows = [];
  let average = null;
  openReviewProgress("Revisando la clase");
  paintReviewProgress(0, items.length, "Preparando la revisión");
  try {
    for (let i = 0; i < items.length; i += 1) {
      if (reviewStopped()) {
        reviewLog("all.stopped", { seq, at: i });
        return;
      }
      paintReviewProgress(i, items.length, `Revisando la pregunta ${i + 1}`);
      reviewLog("all.item", { seq, i: i + 1, total: items.length, item: items[i].id });
      const data = await reviewItem(items[i], true);
      if (reviewStopped()) {
        reviewLog("all.stopped", { seq, at: i, after: true });
        return;
      }
      if (data) {
        rows.push({ item: items[i], data });
        const nextAverage = scoreNumber(data.average);
        if (nextAverage != null) average = nextAverage;
      } else {
        reviewLog("all.item.empty", { seq, i: i + 1, item: items[i].id });
      }
    }
    const holdProgress = state.mode === "activity";
    if (!holdProgress) closeReviewProgress();
    state.reviewView = true;
    reviewLog("all.reload", { seq, rows: rows.length, average });
    await openClass({ afterReview: true });
    const globalScore = classScoreValue(state.data?.score) ?? classScoreValue(average) ?? classAverageFromWorks();
    if (state.data && globalScore != null) state.data.score = { average: globalScore, count: askUnits().length };
    rememberSectionScore(state.data?.score ?? globalScore);
    showScore(rows, globalScore);
    if (holdProgress) closeReviewProgress();
    reviewLog("all.done", { seq, rows: rows.length, globalScore });
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    reviewLog("all.error", { seq, err: message });
    apiFail(message || "No se pudo revisar la clase.");
  } finally {
    closeReviewProgress();
    reviewing = false;
    paintRail();
    reviewLog("all.finally", { seq, cancelled: reviewCancelled });
  }
}

function scoreBand(score) {
  const n = Number(score);
  if (!Number.isFinite(n)) return "";
  if (n > 70) return "ok";
  if (n >= 50) return "mid";
  return "bad";
}

function itemScore(item) {
  if (!item?.id) return null;
  const work = (state.data?.works || []).find((row) => row.sheet === item.sheet && row.itemId === item.id);
  return questionScoreValue(work);
}

function unitScore(unit) {
  const item = unit?.item?.id ? unit.item : unit;
  const direct = itemScore(item);
  if (direct != null) return direct;
  if (!item?.pairId) return null;
  const pair = (state.data?.class?.items || []).find((row) => row.id === item.pairId);
  return itemScore(pair);
}

function scoreMark(score) {
  const band = scoreBand(score);
  if (band === "ok") return { icon: "check_circle", tone: "bien", label: "Bien" };
  if (band === "mid") return { icon: "warning", tone: "atropellado", label: "Atropellado" };
  if (band === "bad") return { icon: "error", tone: "raspado", label: "Raspado" };
  return null;
}

function scoreVerdict(score) {
  const band = scoreBand(score);
  if (band === "ok") return "aprobado";
  if (band === "mid") return "golpeado";
  if (band === "bad") return "raspado";
  return "";
}

function verdictCartoon(band) {
  if (band === "ok") return { src: "/img/verdict-aprobado.jpg", alt: "Caricatura contenta" };
  if (band === "mid") return { src: "/img/verdict-golpeado.jpg", alt: "Caricatura golpeada" };
  if (band === "bad") return { src: "/img/verdict-raspado.jpg", alt: "Caricatura embromada" };
  return null;
}

function reviewHost() {
  if (state.reviewHost) return state.reviewHost;
  const host = el("div", { class: "homework-task__modal homework-task__modal--grade", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--grade",
    role: "dialog",
    "aria-modal": "true",
    "aria-label": "Revisión",
  });
  const body = el("div", { class: "homework-task__grade-split" });
  dialog.append(body);
  host.append(dialog);
  document.body.append(host);
  host._body = body;
  host._dialog = dialog;
  state.reviewHost = host;
  layoutBars();
  return host;
}

function workForItem(item) {
  return (state.data?.works || []).find((row) => row.sheet === item.sheet && row.itemId === item.id) || null;
}

function rebuttalRows(work) {
  if (Array.isArray(work?.rebuttals) && work.rebuttals.length) return work.rebuttals;
  if (String(work?.rebuttalSvg || "").trim() || (work?.rebuttalPhotoKeys || []).length) {
    return [{
      target: "legacy",
      index: 0,
      svg: work.rebuttalSvg,
      photoKeys: work.rebuttalPhotoKeys || [],
    }];
  }
  return [];
}

function itemHasRebuttal(item) {
  return rebuttalRows(workForItem(item)).length > 0;
}

function rebuttalForError(work, target, index) {
  return rebuttalRows(work).find((row) => row.target === target && Number(row.index) === Number(index)) || null;
}

function acceptedRebuttals(data, target) {
  const rows = Array.isArray(data?.rebuttals) ? data.rebuttals : rebuttalRows(data);
  return rows.filter((row) => row && row.logical === true && row.target === target && String(row.errorText || "").trim());
}

function rebuttalAcceptanceNote(rebuttal) {
  const box = el("div", { class: "homework-task__grade-rebuttal" });
  box.append(el("p", { class: "homework-task__grade-rebuttal-note" }, "Esta corrección fue debatida."));
  const reasoning = String(rebuttal?.reasoning || "").trim();
  if (reasoning) box.append(el("p", { class: "homework-task__grade-rebuttal-reason" }, reasoning));
  return box;
}

function latestRebuttal(work) {
  const rows = rebuttalRows(work);
  if (!rows.length) return null;
  return rows.reduce((best, row) => {
    const bestAt = Date.parse(best?.at || "") || 0;
    const rowAt = Date.parse(row?.at || "") || 0;
    return rowAt >= bestAt ? row : best;
  }, rows[0]);
}

function reviewReasoningText(data) {
  const reasoning = String(data?.reasoning || "").trim();
  if (reasoning) return reasoning;
  const content = contentScoreValue(data);
  const note = String(data?.narration || "").trim();
  if (content === 100) return "Lo escrito cumple lo que la pregunta pidió de forma explícita.";
  if (note) return `El puntaje de contenido quedó en ${content ?? "—"} porque ${note}`;
  if (content != null) return `El puntaje de contenido quedó en ${content} según lo que la pregunta pidió y lo que se vio en la tinta.`;
  return "Esta revisión no trajo el razonamiento del puntaje.";
}

function openUnitScore(unit) {
  const item = unit?.item?.id ? unit.item : unit;
  if (item) openSavedScore(item);
}

function openSavedScore(item) {
  const work = workForItem(item);
  if (!work || (work.score == null && work.contentScore == null)) return;
  const data = {
    score: work.score,
    contentScore: work.contentScore,
    correct: work.correct,
    narration: work.narration,
    reasoning: work.reasoning,
    average: work.score,
  };
  if (Object.prototype.hasOwnProperty.call(work, "answer")) data.answer = work.answer;
  if (Array.isArray(work.writing)) data.writing = work.writing;
  if (work.writingScore != null && work.writingScore !== "") data.writingScore = work.writingScore;
  if (Array.isArray(work.rebuttals)) data.rebuttals = work.rebuttals;
  showScore([{ item, data }], classAverageFromWorks());
}

function classScoreValue(value) {
  return scoreNumber(value);
}

async function applyItemReview(item, data) {
  if (!item || !data || !state.data) return;
  const score = scoreNumber(data.score);
  const works = Array.isArray(state.data.works) ? state.data.works : [];
  let work = works.find((row) => row.sheet === item.sheet && row.itemId === item.id);
  if (!work) {
    work = { sheet: item.sheet, itemId: item.id };
    works.push(work);
    state.data.works = works;
  }
  if (score != null) work.score = score;
  if (data.contentScore != null && data.contentScore !== "") work.contentScore = data.contentScore;
  if (data.correct === true || data.correct === false) work.correct = data.correct;
  if (data.narration != null) work.narration = data.narration;
  if (data.reasoning != null) work.reasoning = data.reasoning;
  if (Object.prototype.hasOwnProperty.call(data, "answer")) work.answer = data.answer;
  if (Array.isArray(data.writing)) work.writing = data.writing;
  if (data.writingScore != null && data.writingScore !== "") work.writingScore = data.writingScore;
  if (data.rebuttalSvg != null) work.rebuttalSvg = data.rebuttalSvg;
  if (data.rebuttalLogical === true || data.rebuttalLogical === false) work.rebuttalLogical = data.rebuttalLogical;
  if (data.rebuttalNarration != null) work.rebuttalNarration = data.rebuttalNarration;
  if (data.rebuttalReasoning != null) work.rebuttalReasoning = data.rebuttalReasoning;
  if (Array.isArray(data.rebuttalPhotoKeys)) work.rebuttalPhotoKeys = data.rebuttalPhotoKeys;
  if (data.rebuttalPhotoCount != null) work.rebuttalPhotoCount = data.rebuttalPhotoCount;
  if (Array.isArray(data.rebuttals)) work.rebuttals = data.rebuttals;
  const combined = questionScoreValue(work);
  if (combined != null) work.score = combined;
  if (data.average) state.data.score = data.average;
  rememberSectionScore(data.average ?? state.data.score);
  const key = itemInkKey(item);
  const local = await readV2Item(key);
  if (local) await writeV2Item(key, { ...local, score: work.score });
}

function rememberSectionScore(average) {
  const n = classScoreValue(average);
  if (n == null || !state.planDay || !state.section) return;
  const sections = state.daySections.get(state.planDay);
  if (!Array.isArray(sections)) return;
  const row = sections.find((item) => item.id === state.section);
  if (!row) return;
  row.score = average && typeof average === "object" ? average : { average: n, count: askUnits().length };
}

function hideScore() {
  if (state.reviewHost) state.reviewHost.hidden = true;
}

function classAverageFromWorks() {
  const units = askUnits();
  if (!units.length) return null;
  let sum = 0;
  for (const unit of units) {
    const n = itemScore(unit);
    sum += n == null ? 0 : n;
  }
  return Math.trunc(sum / units.length);
}

function writingLines(data) {
  const raw = data?.writing;
  if (!Array.isArray(raw)) return [];
  return raw.map((line) => String(line || "").trim()).filter(Boolean);
}

function writingScoreValue(data) {
  const n = scoreNumber(data?.writingScore);
  if (n != null) return n;
  if (!data || (data.score == null && data.contentScore == null)) return null;
  return writingLines(data).length ? null : 100;
}

function contentScoreValue(data) {
  const n = scoreNumber(data?.contentScore);
  if (n != null) return n;
  return scoreNumber(data?.score);
}

function questionScoreWeighted(content, writing) {
  return Math.round(content * 0.6 + writing * 0.4);
}

function questionScoreShares(content, writing) {
  const question = questionScoreWeighted(content, writing);
  const contentShare = Math.round(content * 0.6);
  return {
    question,
    contentShare,
    writingShare: question - contentShare,
  };
}

function questionScoreValue(data) {
  const content = contentScoreValue(data);
  if (content == null) return null;
  const writing = writingScoreValue(data);
  if (writing == null) return content;
  return questionScoreWeighted(content, writing);
}

function classWritingAverageFromWorks() {
  const units = askUnits();
  if (!units.length) return null;
  let sum = 0;
  let seen = 0;
  for (const unit of units) {
    const item = unit?.item?.id ? unit.item : unit;
    const work = (state.data?.works || []).find((row) => row.sheet === item.sheet && row.itemId === item.id);
    const n = writingScoreValue(work);
    if (n == null) continue;
    sum += n;
    seen += 1;
  }
  if (!seen) return null;
  return Math.trunc(sum / units.length);
}

function scoreNumber(value) {
  if (value && typeof value === "object" && value.average != null) value = value.average;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

function rowsAverage(rows) {
  const scores = [];
  for (const row of rows || []) {
    const n = questionScoreValue(row?.data);
    if (n != null) scores.push(n);
  }
  if (!scores.length) return null;
  return Math.round(scores.reduce((sum, n) => sum + n, 0) / scores.length);
}

function gradeScoreBox(label, score, extraClass, share) {
  const box = el("div", { class: extraClass ? `homework-task__grade-score ${extraClass}` : "homework-task__grade-score" });
  const n = scoreNumber(score);
  const band = n == null ? "" : scoreBand(n);
  if (band) box.dataset.mark = band;
  box.append(el("p", { class: "homework-task__grade-score-label" }, label));
  box.append(el("p", { class: "homework-task__grade-score-value" }, n == null ? "—" : String(Math.round(n))));
  if (share) box.append(el("p", { class: "homework-task__grade-score-share" }, share));
  return box;
}

function showScore(rows, average) {
  const host = reviewHost();
  host.hidden = false;
  const one = rows.length === 1;
  const contentScore = one ? contentScoreValue(rows[0]?.data) : null;
  const questionScore = one ? questionScoreValue(rows[0]?.data) : null;
  const writingScore = one ? writingScoreValue(rows[0]?.data) : classWritingAverageFromWorks();
  const classScore = classScoreValue(average) ?? classAverageFromWorks() ?? rowsAverage(rows);
  const face = one ? questionScore : classScore;
  const mean = face == null ? NaN : face;
  const band = scoreBand(mean);
  const verdict = scoreVerdict(mean);
  host._dialog.setAttribute("aria-label", one ? "Revisión de la pregunta" : "Revisión de la clase");
  host._body.classList.toggle("one", one);
  const side = el("aside", { class: one ? "homework-task__grade-side" : "homework-task__grade-side homework-task__grade-side--class" });
  const cartoon = verdictCartoon(band);
  if (cartoon) {
    side.append(el("img", { class: "homework-task__verdict-art", src: cartoon.src, alt: cartoon.alt }));
  }
  if (verdict) {
    side.append(el("p", { class: "homework-task__verdict", "data-mark": band }, `Saliste ${verdict}.`));
  }
  const shares = one && contentScore != null && writingScore != null
    ? questionScoreShares(contentScore, writingScore)
    : null;
  if (one) {
    side.append(gradeScoreBox(
      "Puntaje de contenido",
      contentScore,
      "",
      shares ? `${shares.contentShare} de 60` : "",
    ));
  }
  if (writingScore != null) {
    side.append(gradeScoreBox(
      "Puntaje de ortografía",
      writingScore,
      "",
      shares ? `${shares.writingShare} de 40` : "",
    ));
  }
  const questionBox = one ? gradeScoreBox("Puntaje de la pregunta", questionScore) : null;
  const classBox = gradeScoreBox("Puntaje de la clase", classScore, "homework-task__grade-score--class");
  const body = el("div", { class: "homework-task__transcript" });
  const lines = [];
  for (const row of rows) {
    const block = el("article", { class: "homework-task__transcript-item" });
    const prompt = (state.data?.class?.items || []).find((item) => item.id === row.item.pairId);
    const ask = unitText(prompt) || row.item.id;
    const writing = writingLines(row.data);
    const keptWriting = acceptedRebuttals(row.data, "writing").filter((reb) => !writing.includes(String(reb.errorText || "").trim()));
    const rowWritingScore = writingScoreValue(row.data);
    const writeBox = el("div", { class: "homework-task__grade-writing" });
    writeBox.append(el("p", { class: "homework-task__grade-writing-label" }, "Ortografía y gramática"));
    if (rowWritingScore != null) {
      writeBox.append(el("p", { class: "homework-task__grade-writing-text" }, `Puntaje de ortografía: ${Math.round(rowWritingScore)}`));
    }
    const writeText = writing.length
      ? writing.join("; ")
      : keptWriting.length
        ? keptWriting.map((reb) => String(reb.errorText || "").trim()).join("; ")
        : "No hay errores de ortografía ni de gramática.";
    if (writing.length || keptWriting.length) {
      const pills = el("ul", { class: "homework-task__grade-writing-pills" });
      writing.forEach((line, index) => {
        const pill = el("li", { class: "homework-task__grade-writing-pill" });
        pill.append(el("span", { class: "homework-task__grade-writing-pill-text" }, line));
        if (row.item) pill.append(debateErrorButton(row.item, "writing", index, line));
        pills.append(pill);
      });
      for (const reb of keptWriting) {
        const line = String(reb.errorText || "").trim();
        const pill = el("li", { class: "homework-task__grade-writing-pill homework-task__grade-writing-pill--kept" });
        pill.append(el("span", { class: "homework-task__grade-writing-pill-text" }, line));
        pill.append(rebuttalAcceptanceNote(reb));
        pills.append(pill);
        lines.push(`Esta corrección fue debatida: ${line}. ${String(reb.reasoning || "").trim()}`.trim());
      }
      writeBox.append(pills);
    } else {
      writeBox.append(el("p", { class: "homework-task__grade-writing-text" }, writeText));
    }
    block.append(writeBox);
    lines.push(`Ortografía y gramática: ${rowWritingScore != null ? `${Math.round(rowWritingScore)}. ` : ""}${writeText}`);
    if (one) {
      const askBox = el("div", { class: "homework-task__grade-ask" });
      askBox.append(el("p", { class: "homework-task__grade-ask-label" }, "Pregunta"));
      askBox.append(el("p", { class: "homework-task__grade-ask-text" }, ask));
      block.append(askBox);
      lines.push(`Pregunta: ${ask}`);
    } else {
      const head = el("p", { class: "homework-task__transcript-ask" });
      if (row.data?.correct === true || row.data?.correct === false) {
        head.append(el("span", {
          class: "material-symbols-outlined homework-task__mark",
          "data-mark": row.data.correct ? "ok" : "bad",
          "aria-label": row.data.correct ? "Bien" : "Mal",
        }, row.data.correct ? "check" : "close"));
      }
      head.append(el("strong", {}, ask));
      block.append(head);
      lines.push(ask);
    }
    if (!one) {
      const rowQuestion = questionScoreValue(row.data);
      const rowContent = contentScoreValue(row.data);
      if (rowQuestion != null) {
        const line = `Puntaje de la pregunta: ${rowQuestion} de 100.`;
        block.append(el("p", {}, line));
        lines.push(line);
      }
      if (rowContent != null) {
        const line = `Puntaje de contenido: ${rowContent} de 100.`;
        block.append(el("p", {}, line));
        lines.push(line);
      }
    }
    const wrote = row.data && Object.prototype.hasOwnProperty.call(row.data, "answer")
      ? String(row.data.answer || "").trim()
      : "";
    const wroteBox = el("div", { class: "homework-task__grade-wrote" });
    wroteBox.append(el("p", { class: "homework-task__grade-wrote-label" }, "Tú escribiste"));
    const wroteText = wrote || "No se leyó lo que escribiste.";
    wroteBox.append(el("p", { class: "homework-task__grade-wrote-text" }, wroteText));
    block.append(wroteBox);
    lines.push(`Tú escribiste: ${wroteText}`);
    const reasoning = reviewReasoningText(row.data);
    const reasonBox = el("div", { class: "homework-task__grade-reason" });
    reasonBox.append(el("p", { class: "homework-task__grade-reason-label" }, "Razonamiento"));
    reasonBox.append(el("p", { class: "homework-task__grade-reason-text" }, reasoning));
    block.append(reasonBox);
    lines.push(`Razonamiento: ${reasoning}`);
    const rowScore = questionScoreValue(row.data) ?? contentScoreValue(row.data);
    const rowBand = scoreBand(rowScore);
    const rowVerdict = scoreVerdict(rowScore);
    if (rowVerdict) {
      const verdictBox = el("div", { class: "homework-task__grade-verdict" });
      verdictBox.append(el("p", { class: "homework-task__grade-verdict-label" }, "Veredicto"));
      const verdictText = el("p", { class: "homework-task__grade-verdict-text", "data-mark": rowBand }, `Saliste ${rowVerdict}.`);
      verdictBox.append(verdictText);
      block.append(verdictBox);
      lines.push(`Veredicto: Saliste ${rowVerdict}.`);
    }
    const failed = row.data?.correct === false || (contentScoreValue(row.data) != null && contentScoreValue(row.data) < 100);
    const note = String(row.data?.narration || "").trim();
    const keptContent = acceptedRebuttals(row.data, "content")[0] || null;
    const keptContentText = String(keptContent?.errorText || "").trim();
    if ((failed && note) || keptContentText) {
      const errBox = el("div", { class: "homework-task__grade-error" });
      errBox.append(el("p", { class: "homework-task__grade-error-label" }, "Error"));
      const shown = keptContentText || note;
      errBox.append(el("p", { class: "homework-task__grade-error-text" }, shown));
      if (keptContentText) {
        errBox.append(rebuttalAcceptanceNote(keptContent));
        lines.push(`Error: ${shown}`);
        lines.push(`Esta corrección fue debatida. ${String(keptContent.reasoning || "").trim()}`.trim());
      }
      if (failed && note && note !== shown) {
        errBox.append(el("p", { class: "homework-task__grade-error-text" }, note));
        if (row.item) errBox.append(debateErrorButton(row.item, "content", 0, note));
        lines.push(`Error: ${note}`);
      } else if (failed && note && row.item && !keptContentText) {
        errBox.append(debateErrorButton(row.item, "content", 0, note));
        lines.push(`Error: ${note}`);
      } else if (!keptContentText) {
        lines.push(`Error: ${note}`);
      }
      block.append(errBox);
    }
    body.append(block);
  }
  const copy = el("button", { type: "button", class: "button", title: "Copiar" }, "Copiar");
  copy.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(lines.join("\n") || "No hay texto de esta revisión.");
      copy.textContent = "Copiado";
    } catch {
      copy.textContent = "No se pudo copiar";
    }
  });
  const pass = one && askAdvanceLocked() ? questionScore === 100 : band !== "mid" && band !== "bad";
  const again = el("button", { type: "button", class: "button", title: pass ? "Continuar" : "Repetir" }, pass ? "Continuar" : "Repetir");
  again.addEventListener("click", () => {
    // El modo se lee antes de cerrar: Continuar con 100 usa el modo en que
    // estaba la clase. Ver continuePerfectAsk, docs/continuar-puntaje-perfecto.md
    // y .cursor/rules/continuar-puntaje-perfecto.mdc.
    const fromActivity = state.mode === "activity";
    host.hidden = true;
    if (!pass) {
      setTool("draw");
      paintRail();
      return;
    }
    if (one && fromActivity && questionScore === 100) {
      continuePerfectAsk();
      return;
    }
    paintRail();
  });
  const actions = el("div", { class: "homework-task__grade-actions" });
  actions.append(copy, again);
  const main = el("div", { class: "homework-task__grade-main" });
  const dialog = host._dialog;
  const oldFoot = dialog.querySelector(".homework-task__grade-foot");
  if (oldFoot) oldFoot.remove();
  main.append(body);
  host._body.replaceChildren(side, main);
  const foot = el("div", { class: "homework-task__grade-foot" });
  if (questionBox) foot.append(questionBox);
  foot.append(classBox, actions);
  dialog.append(foot);
  state.reviewScore = { rows, average };
}

function rebuttalHost() {
  if (state.rebuttalHost) return state.rebuttalHost;
  const host = el("div", { class: "homework-task__modal homework-task__modal--rebuttal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--rebuttal",
    role: "dialog",
    "aria-modal": "true",
    "aria-label": "Debatir",
  });
  host.append(dialog);
  document.body.append(host);
  host._dialog = dialog;
  state.rebuttalHost = host;
  layoutBars();
  return host;
}

function debateErrorButton(item, target, index, errorText) {
  const debate = el("button", { type: "button", class: "button", title: "Debatir" }, "Debatir");
  debate.addEventListener("click", () => openDebate(item, { target, index, errorText }));
  return debate;
}

function closeRebuttal() {
  const host = state.rebuttalHost;
  if (!host) return;
  for (const url of state.rebuttalUrls || []) URL.revokeObjectURL(url);
  state.rebuttalUrls = [];
  state.rebuttalFiles = [];
  state.rebuttalItem = null;
  state.rebuttalTarget = null;
  state.rebuttalUndo = [];
  host.hidden = true;
  if (document.body.classList.contains("homework-debate-on")) leaveDebateChrome();
}

function paintRebuttalThumbs(host) {
  const box = host._thumbs;
  if (!box) return;
  box.replaceChildren();
  const item = state.rebuttalItem;
  const work = item ? workForItem(item) : null;
  const files = state.rebuttalFiles || [];
  if (files.length) {
    for (const url of state.rebuttalUrls || []) URL.revokeObjectURL(url);
    state.rebuttalUrls = files.map((file) => URL.createObjectURL(file));
    for (const url of state.rebuttalUrls) {
      const img = el("img", { alt: "" });
      img.src = url;
      box.append(img);
    }
    return;
  }
  const saved = state.rebuttalSaved;
  const keys = saved?.photoKeys || [];
  const count = keys.length || Number(saved?.photoCount || 0);
  if (!item || count < 1) return;
  const target = encodeURIComponent(saved?.target || "");
  const errorIndex = Number(saved?.index || 0);
  for (let i = 0; i < count; i += 1) {
    const img = el("img", { alt: "" });
    img.src = `/api/eoschool/curriculum/homework-v2/rebuttal-photo?studentKey=${encodeURIComponent(state.studentKey)}&planDay=${state.planDay}&section=${encodeURIComponent(state.section)}&sheet=${item.sheet}&item=${encodeURIComponent(item.id)}&n=${i}&target=${target}&i=${errorIndex}`;
    box.append(img);
  }
}

function openDebate(item, debate) {
  if (!item?.id || !debate?.target) return;
  hideScore();
  openRebuttal(item, false, debate);
}

function openSavedRebuttal(item) {
  if (!item?.id) return;
  const saved = latestRebuttal(workForItem(item));
  if (!saved) return;
  hideScore();
  openRebuttal(item, true, saved);
}

function rebuttalLatticeStep(lattice, item) {
  if (lattice === "grid" || item?.kind === "mat-respuesta") return 3;
  if (lattice === "lines") return 6;
  return 4;
}

function savedRebuttalBox(svgText, fallback) {
  const match = String(svgText || "").match(/viewBox="0 0 ([0-9.]+) ([0-9.]+)"/);
  if (!match) return fallback;
  const w = Number(match[1]);
  const h = Number(match[2]);
  if (!(w > 0) || !(h > 0)) return fallback;
  return { w, h };
}

function fitRebuttalPadItem(pad, padItem, lattice) {
  const rect = pad.getBoundingClientRect();
  if (!(rect.width > 1) || !(rect.height > 1) || !(padItem.w > 0)) return false;
  const step = rebuttalLatticeStep(lattice, padItem);
  const nextH = Math.max(step, Math.ceil((padItem.w * (rect.height / rect.width)) / step - 1e-6) * step);
  if (Math.abs(nextH - padItem.h) < 0.01) return false;
  padItem.h = nextH;
  return true;
}

function paintRebuttalPad(host, pad, padItem, showSaved, work) {
  const lattice = sheetLattice(state.section, currentPage()?.lattice);
  pad.replaceChildren();
  const stageEl = el("div", { class: "homework-task__rebuttal-stage" });
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "v2-item__ink");
  svg.setAttribute("viewBox", `0 0 ${padItem.w} ${padItem.h}`);
  svg.setAttribute("preserveAspectRatio", "none");
  if (showSaved && state.rebuttalSaved?.svg) svg.innerHTML = innerSVG(state.rebuttalSaved.svg);
  stageEl.append(svg);
  drawAnswerGuides(stageEl, padItem, lattice);
  pad.append(stageEl);
  if (debateChrome()) bindRebuttalGestures(pad);
  if (!showSaved && state.data?.access?.guardar !== false) {
    if (debateChrome()) {
      svg.addEventListener("pointerdown", () => {
        if (state.tool === "pan") return;
        state.rebuttalUndo.push(svg.innerHTML);
      }, true);
    }
    bindInk(svg, padItem, {
      tool: () => (debateChrome() ? state.tool : "draw"),
      color: () => state.color,
      stroke: () => state.stroke,
      dash: () => false,
      brush: () => "grafito",
      draw: debateChrome() ? () => paintZoomRail() : undefined,
    });
  }
  host._svg = svg;
  host._stage = stageEl;
  host._padItem = padItem;
  applyRebuttalTransform();
}

function openRebuttal(item, showSaved, debate) {
  if (legacyClass()) return;
  const host = rebuttalHost();
  const dialog = host._dialog;
  const work = workForItem(item);
  const saved = showSaved ? (debate || latestRebuttal(work)) : rebuttalForError(work, debate?.target, debate?.index);
  state.rebuttalItem = item;
  state.rebuttalTarget = debate || saved;
  state.rebuttalSaved = saved;
  state.rebuttalFiles = [];
  state.rebuttalUrls = [];
  const head = el("div", { class: "homework-task__dialog-head homework-task__rebuttal-head" });
  const title = el("p", { class: "homework-task__dialog-title" }, showSaved ? "Réplica" : "Debatir");
  const close = el("button", { type: "button", class: "homework-task__rebuttal-close", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeRebuttal);
  head.append(title, close);
  const errorLine = String(debate?.errorText || saved?.errorText || "").trim();
  const note = errorLine ? el("p", { class: "homework-task__rebuttal-error" }, errorLine) : null;
  const lattice = sheetLattice(state.section, currentPage()?.lattice);
  const savedBox = showSaved ? savedRebuttalBox(saved?.svg, { w: item.w, h: item.h }) : { w: item.w, h: item.h };
  const padItem = { id: item.id, kind: item.kind || "respuesta", w: savedBox.w, h: savedBox.h, sheet: item.sheet };
  const pad = el("div", { class: "homework-task__rebuttal-pad" });
  host._pad = pad;
  host._padShowSaved = showSaved;
  const foot = el("div", { class: "homework-task__rebuttal-foot" });
  const thumbs = el("div", { class: "homework-task__rebuttal-thumbs" });
  host._thumbs = thumbs;
  const upload = el("button", { type: "button", class: "homework-task__rebuttal-upload", title: "Adjuntar imagen", "aria-label": "Adjuntar imagen" });
  upload.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "image"));
  const file = el("input", { type: "file", accept: "image/*", hidden: "" });
  file.multiple = true;
  file.addEventListener("change", () => {
    const next = [...(file.files || [])].slice(0, 4);
    state.rebuttalFiles = next;
    paintRebuttalThumbs(host);
    file.value = "";
  });
  upload.addEventListener("click", () => file.click());
  const send = el("button", { type: "button", class: "button", title: "Enviar" }, "Enviar");
  send.addEventListener("click", () => void sendRebuttal());
  if (showSaved) {
    send.hidden = true;
    upload.hidden = true;
  }
  foot.append(thumbs, upload, send, file);
  dialog.replaceChildren(...[head, note, pad, foot].filter(Boolean));
  paintRebuttalThumbs(host);
  host.hidden = false;
  enterDebateChrome();
  layoutBars();
  if (!showSaved) fitRebuttalPadItem(pad, padItem, lattice);
  paintRebuttalPad(host, pad, padItem, showSaved, work);
  paintZoomRail();
}

async function sendRebuttal() {
  const item = state.rebuttalItem;
  const host = state.rebuttalHost;
  if (!item || !host?._svg || !host._padItem || reviewing) return;
  const debate = state.rebuttalTarget;
  if (!debate?.target) return;
  const svg = svgFromInk(host._svg, host._padItem);
  const hasInk = svg.includes("<path") || svg.includes("<circle");
  const files = state.rebuttalFiles || [];
  if (!hasInk && !files.length) {
    apiFail("Escribe la réplica o adjunta una imagen antes de enviarla.");
    return;
  }
  reviewing = true;
  hideScore();
  openReviewProgress("Revisando la réplica");
  paintReviewProgress(0, 1, "Leyendo la réplica");
  try {
    const promptItem = (state.data.class.items || []).find((row) => row.id === item.pairId) || item;
    const body = new FormData();
    body.set("studentKey", state.studentKey);
    body.set("planDay", String(state.planDay));
    body.set("section", state.section);
    body.set("sheet", String(item.sheet));
    body.set("item", item.id);
    body.set("prompt", unitText(promptItem) || promptItem.id);
    body.set("svg", svg);
    body.set("target", debate.target);
    body.set("errorIndex", String(debate.index ?? 0));
    body.set("errorText", String(debate.errorText || ""));
    if (hasInk) {
      const blob = await cropSVG(svg, host._padItem);
      if (!blob) throw new Error("No se pudo recortar la réplica.");
      body.set("image", blob, "replica.png");
    }
    const answerSVG = await itemInkSVG(item);
    if (answerSVG) {
      const answerBlob = await cropSVG(answerSVG, item);
      if (answerBlob) body.set("answer", answerBlob, "respuesta.png");
    }
    for (const file of state.rebuttalFiles || []) body.append("attach", file);
    const res = await apiSend("/eoschool/curriculum/homework-v2/rebuttal", { method: "POST", body, timeoutMs: 300000 });
    if (res.status !== 200) {
      apiFail(res.data?.message || "No se revisó la réplica.");
      return;
    }
    closeRebuttal();
    await applyItemReview(item, res.data);
    await openClass({ afterReview: true });
    await paint();
    paintProgress();
    showScore([{ item, data: res.data }], classScoreValue(res.data?.average));
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    apiFail(message || "No se revisó la réplica.");
  } finally {
    closeReviewProgress();
    reviewing = false;
    paintRail();
  }
}

function setTool(tool) {
  if (tool === "erase" && !canInk()) return;
  state.tool = tool;
  if (stage) stage.dataset.tool = tool;
  paintRail();
  paintZoomRail();
}

function openSheetItem(item) {
  if (legacyClass() || !item || state.mode !== "sheet") return;
  const classIndex = classUnits().findIndex((row) => row.id === item.id);
  if (classIndex >= 0 && (item.kind === "unidad" || item.kind === "dictado" || item.kind === "titulo" || item.kind === "parrafo" || item.kind === "iframe")) {
    state.classAt = classIndex;
    state.mode = "class";
    paintModes();
    paintRail();
    return;
  }
  const answers = askUnits();
  const index = answers.findIndex((row) => row.id === item.id || row.pairId === item.id || row.id === item.pairId);
  if (index < 0) return;
  hideScore();
  state.mode = isDictatePage() ? "dictate" : "activity";
  state.askAt = state.mode === "activity" ? Math.min(index, firstOpenAsk()) : index;
  if (state.mode === "dictate") state.dictateAt = 0;
  if (state.tool !== "erase") state.tool = "draw";
  const sheet = answerSheetIndex();
  if (sheet !== state.sheet) {
    state.sheet = sheet;
    resetView();
    rememberURL();
    void paint().then(() => paintRail());
    return;
  }
  paintModes();
  paintRail();
}

function setMode(mode) {
  hideScore();
  if (legacyClass()) mode = "sheet";
  state.mode = mode;
  if (mode === "class") state.classAt = 0;
  if (mode === "activity") state.askAt = 0;
  if (mode === "pair") {
    state.classAt = 0;
    state.askAt = 0;
  }
  if (mode === "dictate") state.dictateAt = 0;
  if (mode === "sheet") state.tool = "pan";
  else if (!canInk() && state.tool === "pan") state.tool = "draw";
  if (canInk() && state.tool !== "erase" && state.tool !== "pan") state.tool = "draw";
  const needAnswers = mode === "activity" || mode === "pair" || mode === "dictate";
  const sheet = needAnswers ? answerSheetIndex() : state.sheet;
  if (needAnswers && sheet !== state.sheet) {
    state.sheet = sheet;
    resetView();
    rememberURL();
    void paint().then(() => paintRail());
    return;
  }
  paintModes();
  paintRail();
}

function paintModes() {
  if (document.body.classList.contains("homework-plan-sheet") || !state.data?.class) {
    if (readPane) readPane.hidden = true;
    if (zoomPane) zoomPane.hidden = true;
    document.body.classList.remove("homework-progress-rail-on", "homework-zoom-rail-on", "homework-pair-rail-on", "homework-dictate-rail-on", "homework-ask-lock");
    layoutBars();
    return;
  }
  const classOn = state.mode === "class" || state.mode === "pair";
  const askOn = state.mode === "activity" || state.mode === "pair" || state.mode === "dictate";
  const dictateOn = state.mode === "dictate" || (askOn && isDictatePage());
  document.body.classList.toggle("homework-progress-rail-on", classOn || askOn);
  document.body.classList.toggle("homework-zoom-rail-on", askOn || state.mode === "sheet" || debateChrome());
  document.body.classList.toggle("homework-ask-lock", state.mode === "activity");
  document.body.classList.toggle("homework-pair-rail-on", state.mode === "pair");
  document.body.classList.toggle("homework-dictate-rail-on", dictateOn && state.data?.access?.dictado !== false);
  layoutBars();
  readPane.hidden = !classOn;
  zoomPane.hidden = !askOn;
  readPane.classList.toggle("homework-task--pair", state.mode === "pair");
  zoomPane.classList.toggle("homework-task--pair", state.mode === "pair");
  if (classOn) paintRead();
  if (askOn) paintAsk();
  paintProgress();
  paintDictateRail();
  paintZoomRail();
}

function paintRead() {
  const units = classUnits();
  const item = units[state.classAt] || units[0];
  readPane.replaceChildren();
  const body = el("div", { class: "homework-task__read-body" });
  const block = el("div", { class: "homework-task__read-block" });
  const marked = String(item?.text || "").trim();
  if (item?.kind === "iframe" && item.frame) {
    block.classList.add("homework-task__read-block--frame");
    const frame = document.createElement("iframe");
    frame.className = "homework-task__read-frame";
    frame.src = item.frame;
    frame.title = marked || "Documento";
    frame.referrerPolicy = "no-referrer-when-downgrade";
    block.append(frame);
  } else if (marked) paintRich(block, marked);
  else if (unitText(item)) block.append(el("p", { class: "homework-task__read-text" }, unitText(item)));
  else if (item?.svg) {
    const wrap = el("div", { class: "v2-item__svg" });
    wrap.innerHTML = item.svg;
    block.append(wrap);
  } else {
    block.append(el("p", { class: "homework-task__read-text" }, "Esta hoja no tiene clase para leer."));
  }
  body.append(block);
  readPane.append(body);
}

function askPromptBox(prompt) {
  if (!prompt) return null;
  if (state.mode === "activity" && prompt.promptH > 0) return { ...prompt, h: prompt.promptH };
  return prompt;
}

function askFrame(item) {
  const prompt = askPromptBox((state.data?.class?.items || []).find((row) => row.id === item.pairId));
  if (prompt?.w > 0 && prompt?.h > 0) {
    const x = Math.min(prompt.x, item.x);
    const y = Math.min(prompt.y, item.y);
    const right = Math.max(prompt.x + prompt.w, item.x + item.w);
    const bottom = Math.max(prompt.y + prompt.h, item.y + item.h);
    return { prompt, frame: { x, y, w: right - x, h: bottom - y } };
  }
  return { prompt: null, frame: item };
}

function paintAsk() {
  const units = askUnits();
  const item = units[state.askAt] || units[0];
  zoomPane.replaceChildren();
  if (!item) {
    zoomPane.append(el("p", {}, "Esta hoja no tiene preguntas."));
    return;
  }
  const { prompt, frame } = askFrame(item);
  const card = el("div", { class: "v2-ask-card" });
  const box = el("div", { class: "v2-sheet v2-sheet--ask" });
  box.dataset.frameW = String(frame.w);
  box.dataset.frameH = String(frame.h);
  box.dataset.promptW = String(prompt?.w || 0);
  box.dataset.promptH = String(prompt?.h || 0);
  box.dataset.answerW = String(item.w);
  box.dataset.answerH = String(item.h);
  box.dataset.lattice = sheetLattice(state.section, currentPage()?.lattice);
  box.style.aspectRatio = `${frame.w} / ${frame.h}`;
  void readV2Item(v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id)).then((local) => {
    const work = (state.data.works || []).find((row) => row.sheet === item.sheet && row.itemId === item.id);
    if (prompt) {
      placeItem(box, { ...prompt, x: prompt.x - frame.x, y: prompt.y - frame.y }, {
        pageW: frame.w,
        pageH: frame.h,
        ink: false,
        lattice: sheetLattice(state.section, currentPage()?.lattice),
      });
    }
    const answerBox = placeItem(box, { ...item, x: item.x - frame.x, y: item.y - frame.y }, {
      lattice: sheetLattice(state.section, currentPage()?.lattice),
      svg: liveInk(item, local, work),
      score: itemScore(item) ?? local?.score,
      rebuttal: itemHasRebuttal(item),
      pageW: frame.w,
      pageH: frame.h,
      ink: canInk() && !debateChrome() && state.data.access?.guardar !== false,
      tool: () => state.tool,
      color: () => state.color,
      stroke: () => state.stroke,
      dash: () => false,
      brush: () => "grafito",
      draw: (svg) => void onInkDone(item, svg),
      onScore: (row) => openSavedScore(row),
      onRebuttal: (row) => openSavedRebuttal(row),
    });
    drawAnswerGuides(answerBox, item, sheetLattice(state.section, currentPage()?.lattice));
    rememberAskItemBoxes(box);
    fitAskAnswer();
    paintZoomRail();
  });
  card.append(box);
  zoomPane.append(card);
  fitAskAnswer();
  requestAnimationFrame(() => fitAskAnswer());
}

function rememberAskItemBoxes(box) {
  for (const node of box.querySelectorAll(".v2-item")) {
    node.dataset.left = node.style.left;
    node.dataset.top = node.style.top;
    node.dataset.width = node.style.width;
    node.dataset.height = node.style.height;
  }
}

function askActivityWide() {
  if (state.mode !== "activity" || !zoomPane || zoomPane.hidden) return false;
  const width = zoomPane.clientWidth;
  const height = zoomPane.clientHeight;
  return width > 0 && height > 0 && width > height;
}

function askSheetGapMm() {
  return 3;
}

function layoutAskActivity() {
  const card = zoomPane?.querySelector(".v2-ask-card");
  const box = card?.querySelector(".v2-sheet--ask");
  if (!card || !box) return;
  const wide = askActivityWide();
  card.classList.toggle("v2-ask-card--side", wide);
  box.classList.toggle("v2-sheet--ask-side", wide);
  const items = [...box.querySelectorAll(".v2-item")];
  if (!wide) {
    box.dataset.compW = box.dataset.frameW;
    box.dataset.compH = box.dataset.frameH;
    box.style.aspectRatio = `${box.dataset.frameW} / ${box.dataset.frameH}`;
    for (const node of items) {
      if (!node.dataset.left) continue;
      node.style.left = node.dataset.left;
      node.style.top = node.dataset.top;
      node.style.width = node.dataset.width;
      node.style.height = node.dataset.height;
    }
    return;
  }
  const promptW = Number(box.dataset.promptW) || 0;
  const promptH = Number(box.dataset.promptH) || 0;
  const answerW = Number(box.dataset.answerW) || 0;
  const answerH = Number(box.dataset.answerH) || 0;
  const gap = promptW > 0 && answerW > 0 ? askSheetGapMm() : 0;
  const compW = promptW + gap + answerW;
  const compH = Math.max(promptH, answerH);
  if (!(compW > 0) || !(compH > 0)) return;
  box.dataset.compW = String(compW);
  box.dataset.compH = String(compH);
  box.style.aspectRatio = `${compW} / ${compH}`;
  const answer = items.find((node) => itemIsAnswer(node.dataset.kind) && node.dataset.kind !== "foto");
  const prompt = items.find((node) => node !== answer);
  if (prompt && promptW > 0 && promptH > 0) {
    prompt.style.left = "0";
    prompt.style.top = "0";
    prompt.style.width = `${(promptW / compW) * 100}%`;
    prompt.style.height = `${(promptH / compH) * 100}%`;
  }
  if (answer && answerW > 0 && answerH > 0) {
    answer.style.left = `${((promptW + gap) / compW) * 100}%`;
    answer.style.top = "0";
    answer.style.width = `${(answerW / compW) * 100}%`;
    answer.style.height = `${(answerH / compH) * 100}%`;
  }
}

function fitAskAnswer() {
  const card = zoomPane?.querySelector(".v2-ask-card");
  const box = card?.querySelector(".v2-sheet--ask");
  const frameW = Number(box?.dataset.frameW);
  const frameH = Number(box?.dataset.frameH);
  if (!card || !box || !(frameW > 0) || !(frameH > 0)) return;
  layoutAskActivity();
  const styles = getComputedStyle(card);
  const padX = (Number.parseFloat(styles.paddingLeft) || 0) + (Number.parseFloat(styles.paddingRight) || 0);
  const padY = (Number.parseFloat(styles.paddingTop) || 0) + (Number.parseFloat(styles.paddingBottom) || 0);
  const availW = Math.max(0, card.clientWidth - padX);
  const availH = Math.max(0, card.clientHeight - padY);
  const rootSize = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  const unitW = Number(box.dataset.compW) || frameW;
  const unitH = Number(box.dataset.compH) || frameH;
  let width = availW;
  let height = width * (unitH / unitW);
  if (height > availH && availH > 0) {
    height = availH;
    width = height * (unitW / unitH);
  }
  box.style.width = `${width / rootSize}rem`;
  box.style.height = `${height / rootSize}rem`;
  fitAskFont(box, unitW);
}

function fitAskFont(stage, frameW) {
  const width = stage.clientWidth;
  if (!(width > 0) || !(frameW > 0)) return;
  const root = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  const mm = width / frameW;
  const page = currentPage();
  const lattice = sheetLattice(state.section, page?.lattice);
  const step = lattice === "grid" ? 3 : lattice === "lines" ? 6 : 4;
  const type = lattice === "lines" ? 4 : 3;
  stage.style.fontSize = `${(type * mm) / root}rem`;
  stage.style.lineHeight = `${(step * mm) / root}rem`;
  const shrinkAsk = state.mode === "activity" || state.mode === "pair";
  for (const node of stage.querySelectorAll(".v2-item")) {
    const text = node.querySelector(".v2-item__text");
    if (!text) continue;
    if (shrinkAsk && !itemIsAnswer(node.dataset.kind)) {
      text.style.fontSize = `${((type * 0.765) * mm) / root}rem`;
    } else {
      text.style.fontSize = "";
    }
  }
}

function stepClassSlide(delta) {
  const last = classUnits().length - 1;
  if (last < 0) return;
  const next = Math.min(last, Math.max(0, state.classAt + delta));
  if (next === state.classAt) return;
  state.classAt = next;
  paintModes();
}

function paintProgress() {
  const classOn = state.mode === "class" || state.mode === "pair";
  const askOn = state.mode === "activity" || state.mode === "pair";
  fillProgress(progressRail, classOn ? classUnits() : askOn ? askUnits() : [], classOn ? state.classAt : state.askAt, (index, unit) => {
    if (classOn) state.classAt = index;
    else if (canOpenAsk(index)) state.askAt = index;
    hideScore();
    paintModes();
  }, () => {
    if (classOn) stepClassSlide(-1);
    else {
      hideScore();
      state.askAt = Math.max(0, state.askAt - 1);
      paintModes();
    }
  }, () => {
    if (classOn) stepClassSlide(1);
    else if (!askAdvanceLocked() || askPerfect(state.askAt)) {
      hideScore();
      state.askAt = Math.min(askUnits().length - 1, state.askAt + 1);
      paintModes();
    }
  }, classOn ? classSpeakButton() : null, !classOn && askOn);
  fillProgress(pairRail, state.mode === "pair" ? askUnits() : [], state.askAt, (index) => {
    state.askAt = index;
    hideScore();
    paintModes();
  }, () => {
    hideScore();
    state.askAt = Math.max(0, state.askAt - 1);
    paintModes();
  }, () => {
    hideScore();
    state.askAt = Math.min(askUnits().length - 1, state.askAt + 1);
    paintModes();
  });
}

function revealProgressDot(dots) {
  const current = dots?.querySelector("[aria-current='true']");
  if (!current || !dots) return;
  window.requestAnimationFrame(() => {
    const top = current.getBoundingClientRect().top - dots.getBoundingClientRect().top + dots.scrollTop;
    dots.scrollTop = Math.max(0, top - (dots.clientHeight - current.offsetHeight) / 2);
  });
}

function fillProgress(rail, units, at, onPick, onPrev, onNext, speak, questionRail) {
  if (!rail) return;
  const label = keepBarLabel(rail, rail === pairRail ? "Preguntas" : "Progreso");
  rail.replaceChildren(label);
  const dots = el("div", { class: "homework-progress-rail__dots" });
  const list = el("div", { class: "homework-task__zoom-dots" });
  const lockAsk = Boolean(questionRail) && askAdvanceLocked();
  units.forEach((unit, index) => {
    const button = el("button", { type: "button", class: "homework-task__zoom-dot", title: String(index + 1) }, String(index + 1));
    if (index === at) button.setAttribute("aria-current", "true");
    const score = unitScore(unit);
    if (lockAsk) {
      if (score === 100) {
        button.dataset.mark = "ok";
        button.title = `Pregunta ${index + 1}. Ver por qué quedó ${score}`;
      }
      if (!canOpenAsk(index)) button.disabled = true;
    } else {
      const band = score == null ? "" : scoreBand(score);
      if (band) {
        button.dataset.mark = band;
        button.title = `Pregunta ${index + 1}. Ver por qué quedó ${score}`;
      }
    }
    button.addEventListener("click", () => onPick(index, unit));
    list.append(button);
  });
  dots.append(list);
  const nav = el("div", { class: "homework-progress-rail__nav" });
  if (speak) nav.append(speak);
  const prev = railButton("Anterior", onPrev, { icon: "expand_less" });
  const next = railButton("Siguiente", onNext, { icon: "expand_more", disabled: lockAsk && !askPerfect(at) });
  nav.append(prev, next);
  rail.append(dots, nav);
  revealProgressDot(dots);
}

function classSpeakButton() {
  if (state.data?.access?.audio === false) return null;
  const button = railButton("Dictador", () => {
    const unit = classUnits()[state.classAt];
    void playSpeak(speakPlain(unitText(unit)));
  }, { icon: "volume_up" });
  const voice = el("span", { class: "homework-progress-rail__voice", "aria-hidden": "true" });
  voice.append(el("span"), el("span"), el("span"));
  button.append(voice);
  return button;
}

function paintDictateRail() {
  if (!dictateRail) return;
  dictateRail.replaceChildren(keepBarLabel(dictateRail, "Dictado"));
  const units = dictateUnits();
  const list = el("div", { class: "homework-dictate-rail__list" });
  const canVoice = state.data?.access?.dictado !== false && state.data?.access?.audio !== false;
  units.forEach((unit, index) => {
    const row = el("div", { class: "homework-dictate-rail__row" });
    row.append(el("span", { class: "homework-dictate-rail__n" }, String(unit.n)));
    if (canVoice) {
      const speak = railButton("Leer el párrafo", () => {
        state.dictateAt = index;
        void playSpeak(unit.text);
      }, { icon: "volume_up" });
      row.append(speak);
    }
    if (state.data?.access?.dictado !== false && state.data?.access?.revision !== false) {
      const answer = pageItems().find((item) => item.kind === "dictado-respuesta");
      const check = railButton("Revisar este párrafo", () => { reviewLog("click.dictate.line", { item: answer?.id }); if (answer) void reviewItem(answer); }, { icon: "fact_check" });
      row.append(check);
    }
    list.append(row);
  });
  dictateRail.append(list);
  layoutBars();
}

function paintZoomRail() {
  if (!zoomRail) return;
  const tools = el("div", { class: "homework-task__zoom-tools" });
  if (sheetHandOnly()) {
    if (state.tool !== "pan") state.tool = "pan";
    if (stage) stage.dataset.tool = "pan";
    tools.append(railButton("Mover", () => setTool("pan"), { icon: "pan_tool", pressed: true }));
    zoomRail.replaceChildren(keepBarLabel(zoomRail, "Actividad"), tools);
    layoutBars();
    return;
  }
  const debate = debateChrome();
  tools.append(
    railButton("Mover", () => setTool(state.tool === "pan" ? "draw" : "pan"), { icon: "pan_tool", pressed: state.tool === "pan" }),
    pencilControl(),
    colorButton(),
    railButton("Goma", () => setTool("erase"), { icon: "ink_eraser", ink: "erase", pressed: state.tool === "erase", disabled: !canInk() }),
    strokeButton(),
    railButton("Deshacer", undoLast, { icon: "undo", disabled: debate ? (state.rebuttalUndo || []).length === 0 : state.undo.length === 0 }),
  );
  if (debate) {
    tools.append(railButton("Borrar este fragmento", () => { void clearCurrentFragment(); }, {
      icon: "delete",
      disabled: !debateWritable() || !rebuttalHasInk(),
    }));
  } else if (state.mode === "activity" || state.mode === "pair") {
    const item = askUnits()[state.askAt];
    tools.append(railButton("Borrar este fragmento", () => { void clearCurrentFragment(); }, {
      icon: "delete",
      disabled: !canInk() || state.data?.access?.guardar === false || !fragmentHasInk(item),
    }));
  }
  if (!debate) {
    if (isDictatePage() && state.data?.access?.dictado !== false) {
      tools.append(railButton("Revisar el dictado", () => {
        const answer = pageItems().find((item) => item.kind === "dictado-respuesta");
        reviewLog("click.dictate.all", { item: answer?.id });
        if (answer) void reviewItem(answer);
      }, { icon: "fact_check" }));
    } else {
      tools.append(railButton("Revisar", () => {
        const item = askUnits()[state.askAt];
        reviewLog("click.item", { item: item?.id, askAt: state.askAt });
        if (item) void reviewItem(item);
      }, { icon: "fact_check", disabled: state.data?.access?.revision === false || reviewing }));
      if ((state.mode === "pair" || state.mode === "activity") && state.data?.access?.chat) {
        tools.append(railButton("Chat", toggleChat, { icon: "forum", pressed: Boolean(state.chat?.isOpen?.()) }));
      }
    }
  }
  zoomRail.replaceChildren(keepBarLabel(zoomRail, "Actividad"), tools);
  layoutBars();
}

function undoLast() {
  if (debateChrome()) {
    undoRebuttal();
    return;
  }
  const last = state.undo.pop();
  if (!last) return;
  const item = (state.data.class.items || []).find((row) => row.id === last.id);
  if (!item) return;
  const svg = last.svg || emptyInk(item);
  state.inkLive.set(itemInkKey(item), svg);
  syncInk(item, svg);
  void rememberInk(item, svg).then(() => saveItem(item, svg, false));
  paintRail();
  paintZoomRail();
}

function fragmentHasInk(item) {
  if (!item) return false;
  const key = itemInkKey(item);
  const marks = (svg) => String(svg || "").includes("<path") || String(svg || "").includes("<circle");
  if (state.inkLive.has(key)) return marks(state.inkLive.get(key));
  const work = (state.data?.works || []).find((row) => row.sheet === item.sheet && row.itemId === item.id);
  if (marks(work?.svg)) return true;
  const node = document.querySelector(`[data-item="${CSS.escape(item.id)}"] .v2-item__ink`);
  return marks(node ? node.innerHTML : "");
}

async function clearCurrentFragment() {
  if (debateChrome()) {
    clearRebuttalPad();
    return;
  }
  if (state.mode !== "activity" && state.mode !== "pair") return;
  if (state.data?.access?.guardar === false) return;
  const item = askUnits()[state.askAt];
  if (!item) return;
  const key = itemInkKey(item);
  const hadLive = state.inkLive.has(key);
  const beforeLive = state.inkLive.get(key);
  const local = hadLive ? null : await readV2Item(key);
  const work = (state.data.works || []).find((row) => row.sheet === item.sheet && row.itemId === item.id);
  const before = hadLive ? (beforeLive || "") : (local?.svg || work?.svg || "");
  if (!before.includes("<path") && !before.includes("<circle")) return;
  const svg = emptyInk(item);
  state.undo.push({ id: item.id, svg: before });
  state.inkLive.set(key, svg);
  syncInk(item, svg);
  await rememberInk(item, svg);
  await saveItem(item, svg, false);
  paintRail();
  paintZoomRail();
}

function askChatContext() {
  const item = askUnits()[state.askAt] || askUnits()[0];
  if (!item) return null;
  return {
    studentKey: state.studentKey,
    planDay: state.planDay,
    section: state.section,
    page: item.sheet,
    region: item.pairId || item.id,
  };
}

async function captureAskShot() {
  const item = askUnits()[state.askAt] || askUnits()[0];
  if (!item) return null;
  const prompt = (state.data?.class?.items || []).find((row) => row.id === item.pairId);
  const promptText = unitText(prompt);
  const ink = zoomPane?.querySelector(".v2-ask-card .v2-item__ink");
  const drawAt = async (scale) => {
    const canvas = document.createElement("canvas");
    const textH = promptText ? Math.round(56 * (scale / 4)) : 0;
    canvas.width = Math.max(1, Math.round(Math.max(item.w, 40) * scale));
    canvas.height = Math.max(1, Math.round(item.h * scale) + textH);
    const ctx = canvas.getContext("2d");
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    if (promptText) {
      ctx.fillStyle = "#0b0b0c";
      ctx.font = `${Math.round(20 * (scale / 4))}px Raleway, sans-serif`;
      ctx.fillText(promptText.slice(0, 80), Math.round(8 * (scale / 4)), Math.round(32 * (scale / 4)));
    }
    if (ink) {
      const xml = new XMLSerializer().serializeToString(ink);
      const url = URL.createObjectURL(new Blob([xml], { type: "image/svg+xml" }));
      try {
        const img = await new Promise((resolve, reject) => {
          const node = new Image();
          node.onload = () => resolve(node);
          node.onerror = reject;
          node.src = url;
        });
        ctx.drawImage(img, 0, textH, canvas.width, canvas.height - textH);
      } finally {
        URL.revokeObjectURL(url);
      }
    }
    return canvas;
  };
  let canvas = null;
  let blob = null;
  for (let scale = REVIEW_PX_PER_MM; scale >= 8; scale -= 1) {
    canvas = await drawAt(scale);
    blob = await new Promise((resolve) => canvas.toBlob(resolve, "image/png"));
    if (!blob || blob.size <= 2500000) return blob;
  }
  if (canvas) {
    const jpeg = await new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.92));
    if (jpeg && jpeg.size <= 2500000) return jpeg;
  }
  return blob;
}

function toggleChat() {
  if (legacyClass()) return;
  if (!state.chat) {
    state.chat = createChatTray(() => state.chat.close(), {
      immerse: true,
      capture: captureAskShot,
      context: askChatContext,
    });
    document.body.append(state.chat.tray);
    new MutationObserver(() => layoutBars()).observe(state.chat.tray, { attributes: true, attributeFilter: ["hidden"] });
  }
  if (state.chat.isOpen()) state.chat.close();
  else state.chat.open();
  paintZoomRail();
  layoutBars();
}

function paintRail() {
  paintSheetRail();
  paintDrawRail();
  const rail = document.querySelector("[data-site-rail-tools]");
  if (!rail) return;
  const fullscreen = railButton(document.fullscreenElement ? "Salir de pantalla completa" : "Pantalla completa", toggleFullscreen, {
    icon: document.fullscreenElement ? "fullscreen_exit" : "fullscreen",
    pressed: Boolean(document.fullscreenElement),
  });
  const classOpen = !document.body.classList.contains("homework-plan-sheet") && Boolean(state.data?.class);
  const side = ensureBarsSideButton();
  const nodes = [];
  if (!phoneClassLayout()) nodes.push(side);
  nodes.push(fullscreen);
  if (!legacyClass()) {
    nodes.push(railButton("Fragmentos", toggleTray, { icon: "view_agenda", pressed: state.trayOpen }));
  }
  if (classOpen && !legacyClass()) {
    nodes.push(railButton("Abrir en creador", openCreator, { icon: "edit_note" }));
  }
  if (!document.body.classList.contains("homework-plan-sheet")) {
    nodes.push(railButton("Imprimir", () => window.print(), { icon: "print" }));
    if (state.planDay && state.section) {
      nodes.push(railButton("Criterios generales", () => { void openGeneralCriteria(); }, { icon: "rule" }));
      if (!legacyClass()) {
        nodes.push(paintSync());
        nodes.push(railButton("Subir", () => { void confirmUpload(); }, { icon: "cloud_upload" }));
      }
    }
    if (state.reviewView && !legacyClass()) {
      nodes.push(railButton("Tarea del niño", () => {
        state.reviewView = false;
        paintRail();
      }, { icon: "draw" }));
    }
  }
  rail.replaceChildren(...nodes);
  placePhoneSideButton();
  layoutBars();
}

function paintSheetRail() {
  const dock = document.querySelector("[data-site-rail-dock]");
  if (!dock) return;
  if (document.body.classList.contains("homework-plan-sheet")) {
    dock.replaceChildren();
    return;
  }
  const nodes = [];
  if (state.planDay && state.section) {
    nodes.push(railButton("Criterios de esta clase", () => { void openClassCriteria(); }, { icon: "smart_toy" }));
  }
  nodes.push(
    railButton("Clases", openBoard, { icon: "calendar_view_week", className: "site-rail__classes", pressed: !modal.hidden }),
    railButton("Comparación", () => { void openCompare(); }, { icon: "compare", pressed: !compareModal.hidden }),
  );
  dock.replaceChildren(...nodes);
  if (state.data?.class && !legacyClass() && !debateChrome()) {
    const button = el("button", {
      type: "button",
      class: "site-rail__review",
      title: "revisar",
      "aria-label": "revisar",
    });
    button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "fact_check"));
    button.disabled = state.data.access?.revision === false || reviewing;
    button.addEventListener("click", () => { reviewLog("click.all", { disabled: button.disabled }); void reviewAll(); });
    dock.append(button);
  }
  paintRailBalance(dock);
}

function paintDrawRail() {
  if (!inkRail) return;
  if (stage) stage.dataset.tool = state.tool;
  if (document.body.classList.contains("homework-plan-sheet") || debateChrome()) {
    inkRail.replaceChildren(keepBarLabel(inkRail, "Clase"));
    inkRail.hidden = true;
    layoutBars();
    return;
  }
  inkRail.hidden = false;
  const readable = !legacyClass() && classUnits().length > 0;
  const asking = !legacyClass() && askUnits().length > 0;
  const modes = el("div", { class: "homework-ink-rail__modes", role: "group", "aria-label": "Modo de la clase" });
  modes.append(
    railButton("Clase inmersiva", () => setMode("class"), { icon: "auto_stories", pressed: state.mode === "class", disabled: !readable }),
    railButton("Par inmersivo", () => setMode("pair"), { icon: "vertical_split", pressed: state.mode === "pair", disabled: !readable || !asking }),
    railButton("Actividad inmersiva", () => setMode(isDictatePage() ? "dictate" : "activity"), {
      icon: "quiz",
      pressed: state.mode === "activity" || state.mode === "dictate",
      disabled: legacyClass() || (!asking && !isDictatePage()),
    }),
    railButton("Hoja", () => setMode("sheet"), { icon: "description", pressed: state.mode === "sheet" }),
  );
  const sheets = el("div", { class: "homework-ink-rail__sheets", role: "group", "aria-label": "Hojas" });
  for (const page of state.data?.class?.sheets || []) {
    const kind = page.kind === "clase" || page.kind === "actividad" || page.kind === "evidencia" ? page.kind : "hoja";
    sheets.append(railButton(`Hoja ${page.index}, ${kind}`, () => {
      state.sheet = page.index;
      state.mode = "sheet";
      state.tool = "pan";
      resetView();
      rememberURL();
      void paint();
      paintRail();
    }, { mark: `h${page.index}`, pressed: state.sheet === page.index }));
  }
  inkRail.replaceChildren(keepBarLabel(inkRail, "Clase"), modes, sheets);
  layoutBars();
}

function paintClock() {
  if (!clock) return;
  if (!state.data?.class || document.body.classList.contains("homework-plan-sheet")) {
    clock.hidden = true;
    return;
  }
  const seconds = Math.max(0, Math.floor((Date.now() - (clockStart || Date.now())) / 1000));
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  const parts = [];
  if (h) parts.push(`${h} h`);
  parts.push(`${m} min`, `${s} s`);
  clock.hidden = false;
  clock.textContent = `Tiempo efectivo ${parts.join(" ")}`;
}

function paintSync() {
  if (!syncButton) {
    syncButton = railButton("Sincronización", openSaveProgress, { icon: "cloud", className: "homework-task__sync" });
  }
  const icon = syncButton.querySelector(".material-symbols-outlined");
  if (!navigator.onLine) {
    if (icon) icon.textContent = "cloud_off";
    syncButton.dataset.sync = "off";
  } else if (state.saving || state.pending) {
    if (icon) icon.textContent = "cloud_sync";
    syncButton.dataset.sync = "busy";
  } else {
    if (icon) icon.textContent = "cloud_done";
    syncButton.dataset.sync = "live";
  }
  if (state.pending) syncButton.dataset.count = String(state.pending);
  else delete syncButton.dataset.count;
  syncButton.title = state.pending ? `Sincronización, ${state.pending} pendientes` : "Sincronización";
  return syncButton;
}

function toggleFullscreen() {
  if (document.fullscreenElement) void document.exitFullscreen();
  else void document.documentElement.requestFullscreen();
}

function hsvToRgb(h, s, v) {
  const c = v * s;
  const hh = (((h % 360) + 360) % 360) / 60;
  const x = c * (1 - Math.abs((hh % 2) - 1));
  let r = 0;
  let g = 0;
  let b = 0;
  if (hh < 1) [r, g, b] = [c, x, 0];
  else if (hh < 2) [r, g, b] = [x, c, 0];
  else if (hh < 3) [r, g, b] = [0, c, x];
  else if (hh < 4) [r, g, b] = [0, x, c];
  else if (hh < 5) [r, g, b] = [x, 0, c];
  else [r, g, b] = [c, 0, x];
  const m = v - c;
  return [r, g, b].map((n) => Math.round((n + m) * 255));
}

function rgbToHex(r, g, b) {
  return `#${[r, g, b].map((n) => n.toString(16).padStart(2, "0")).join("")}`;
}

function hexToHsv(hex) {
  let body = String(hex || "").trim().toLowerCase().replace(/^#/, "");
  if (body.length === 3) body = body.split("").map((ch) => ch + ch).join("");
  const r = parseInt(body.slice(0, 2), 16) / 255;
  const g = parseInt(body.slice(2, 4), 16) / 255;
  const b = parseInt(body.slice(4, 6), 16) / 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const d = max - min;
  let hue = 0;
  if (d) {
    if (max === r) hue = ((g - b) / d) % 6;
    else if (max === g) hue = (b - r) / d + 2;
    else hue = (r - g) / d + 4;
    hue *= 60;
    if (hue < 0) hue += 360;
  }
  return { h: hue, s: max === 0 ? 0 : d / max, v: max };
}

function paletteColors() {
  const colors = [];
  for (let i = 0; i < 12; i++) {
    const n = Math.round((255 * (11 - i)) / 11);
    colors.push(rgbToHex(n, n, n));
  }
  for (const v of [1, 0.82, 0.64, 0.46, 0.28]) {
    for (let i = 0; i < 12; i++) colors.push(rgbToHex(...hsvToRgb(i * 30, 1, v)));
  }
  return colors;
}

function syncInkHsv() {
  const hsv = hexToHsv(state.color);
  inkH = hsv.h;
  inkS = hsv.s;
  inkV = hsv.v;
}

function paintWheel(canvas) {
  if (!canvas) return;
  const size = canvas.width;
  const ctx = canvas.getContext("2d");
  const cx = (size - 1) / 2;
  const img = ctx.createImageData(size, size);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const dx = x - cx;
      const dy = y - cx;
      const dist = Math.hypot(dx, dy) / cx;
      const i = (y * size + x) * 4;
      if (dist > 1) continue;
      let hue = (Math.atan2(dy, dx) * 180) / Math.PI;
      if (hue < 0) hue += 360;
      const [r, g, b] = hsvToRgb(hue, dist, inkV);
      img.data[i] = r;
      img.data[i + 1] = g;
      img.data[i + 2] = b;
      img.data[i + 3] = 255;
    }
  }
  ctx.clearRect(0, 0, size, size);
  ctx.putImageData(img, 0, 0);
  const ang = (inkH * Math.PI) / 180;
  ctx.beginPath();
  ctx.arc(cx + Math.cos(ang) * inkS * cx, cx + Math.sin(ang) * inkS * cx, size * 0.035, 0, Math.PI * 2);
  ctx.strokeStyle = inkV > 0.55 ? "#111111" : "#ffffff";
  ctx.lineWidth = Math.max(2, size * 0.012);
  ctx.stroke();
}

function paintValueBar(canvas) {
  if (!canvas) return;
  const w = canvas.width;
  const h = canvas.height;
  const ctx = canvas.getContext("2d");
  const img = ctx.createImageData(w, h);
  for (let y = 0; y < h; y++) {
    const [r, g, b] = hsvToRgb(inkH, inkS, 1 - y / (h - 1));
    for (let x = 0; x < w; x++) {
      const i = (y * w + x) * 4;
      img.data[i] = r;
      img.data[i + 1] = g;
      img.data[i + 2] = b;
      img.data[i + 3] = 255;
    }
  }
  ctx.putImageData(img, 0, 0);
  const y = (1 - inkV) * (h - 1);
  ctx.lineWidth = 2;
  ctx.strokeStyle = "#111111";
  ctx.strokeRect(1, y - 4, w - 2, 8);
  ctx.strokeStyle = "#ffffff";
  ctx.strokeRect(2, y - 2, w - 4, 4);
}

function paintColorUi() {
  paintWheel(colorWheel);
  paintValueBar(colorValue);
  colorModal?.querySelectorAll("[data-ink-color]").forEach((node) => {
    node.setAttribute("aria-pressed", String(node.getAttribute("data-ink-color") === state.color));
  });
}

function syncSwatch() {
  document.querySelectorAll(".homework-task__swatch").forEach((swatch) => {
    swatch.style.background = state.color;
  });
}

function setInkFromHsv(arm) {
  const [r, g, b] = hsvToRgb(inkH, inkS, inkV);
  state.color = rgbToHex(r, g, b);
  paintColorUi();
  syncSwatch();
  if (!arm) return;
  setTool("draw");
}

function readWheel(event) {
  const rect = colorWheel.getBoundingClientRect();
  const x = ((event.clientX - rect.left) / rect.width) * colorWheel.width;
  const y = ((event.clientY - rect.top) / rect.height) * colorWheel.height;
  const cx = (colorWheel.width - 1) / 2;
  const dx = x - cx;
  const dy = y - cx;
  let hue = (Math.atan2(dy, dx) * 180) / Math.PI;
  if (hue < 0) hue += 360;
  inkH = hue;
  inkS = Math.min(1, Math.hypot(dx, dy) / cx);
}

function readValue(event) {
  const rect = colorValue.getBoundingClientRect();
  inkV = 1 - Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height));
}

function bindPicker(canvas, read) {
  const apply = (event, arm) => {
    read(event);
    setInkFromHsv(arm);
  };
  canvas.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    canvas.setPointerCapture(event.pointerId);
    apply(event, false);
  });
  canvas.addEventListener("pointermove", (event) => {
    if (!canvas.hasPointerCapture(event.pointerId)) return;
    apply(event, false);
  });
  canvas.addEventListener("pointerup", (event) => {
    if (!canvas.hasPointerCapture(event.pointerId)) return;
    apply(event, true);
  });
}

function pickSwatch(color) {
  const hsv = hexToHsv(color);
  inkH = hsv.h;
  inkS = hsv.s;
  inkV = hsv.v;
  state.color = color;
  paintColorUi();
  syncSwatch();
  setTool("draw");
}

function strokeMmText(mm) {
  return mm.toFixed(2).replace(/0+$/, "").replace(/\.$/, "").replace(".", ",");
}

function strokeWidth() {
  const mm = Number(state.stroke);
  if (mm >= STROKE_MIN && mm <= STROKE_MAX) return Math.round(mm * 100) / 100;
  return 0.17;
}

function paintStrokeWidths(host) {
  if (!host) return;
  const label = el("span", {});
  const input = el("input", {
    type: "range",
    min: String(STROKE_MIN),
    max: String(STROKE_MAX),
    step: "0.01",
    value: String(strokeWidth()),
    "aria-label": "Grosor del trazo",
  });
  const show = (mm) => {
    label.textContent = `${strokeMmText(mm)} mm`;
    input.value = String(mm);
    input.title = `Grosor ${strokeMmText(mm)} mm`;
  };
  input.addEventListener("input", () => {
    state.stroke = Math.round(Number(input.value) * 100) / 100;
    show(state.stroke);
    paintRail();
    paintZoomRail();
  });
  host.replaceChildren(label, input);
  show(strokeWidth());
}

function buildColorModal() {
  colorModal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "v2-color-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "v2-color-title" }, "Color");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeColorModal);
  head.append(title, close);
  const palette = el("div", { class: "homework-task__colors" });
  for (const color of INK_COLORS) {
    const swatch = el("button", {
      type: "button",
      title: color,
      "aria-label": color,
      "data-ink-color": color,
    });
    swatch.style.background = color;
    swatch.addEventListener("click", () => pickSwatch(color));
    palette.append(swatch);
  }
  const picker = el("div", { class: "homework-task__picker" });
  colorWheel = el("canvas", {
    class: "homework-task__wheel",
    width: "256",
    height: "256",
    "aria-label": "Círculo de color",
    tabindex: "0",
  });
  colorValue = el("canvas", {
    class: "homework-task__value",
    width: "32",
    height: "256",
    "aria-label": "Intensidad",
    tabindex: "0",
  });
  bindPicker(colorWheel, readWheel);
  bindPicker(colorValue, readValue);
  picker.append(colorWheel, colorValue);
  dialog.append(head, palette, picker);
  colorModal.append(dialog);
  colorModal.addEventListener("click", (event) => {
    if (event.target === colorModal) closeColorModal();
  });
  document.body.append(colorModal);
}

function buildStrokeModal() {
  strokeModal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "v2-stroke-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "v2-stroke-title" }, "Grosor");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeStrokeModal);
  head.append(title, close);
  const widths = el("div", {
    class: "homework-task__widths",
    role: "group",
    "aria-label": "Grosor del trazo",
    "data-stroke-widths": "",
  });
  dialog.append(head, widths);
  strokeModal.append(dialog);
  strokeModal.addEventListener("click", (event) => {
    if (event.target === strokeModal) closeStrokeModal();
  });
  document.body.append(strokeModal);
}

function openColorModal() {
  if (!colorModal) return;
  if (strokeModal) strokeModal.hidden = true;
  syncInkHsv();
  paintColorUi();
  colorModal.hidden = false;
}

function closeColorModal() {
  if (!colorModal) return;
  colorModal.hidden = true;
}

function openStrokeModal() {
  if (!strokeModal) return;
  if (colorModal) colorModal.hidden = true;
  paintStrokeWidths(strokeModal.querySelector("[data-stroke-widths]"));
  strokeModal.hidden = false;
  strokeModal.querySelector("input")?.focus();
}

function closeStrokeModal() {
  if (!strokeModal) return;
  strokeModal.hidden = true;
}

function countLabel(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return "—";
  return new Intl.NumberFormat("es-VE").format(n);
}

function paintProviderBalances() {
  const node = document.querySelector("[data-site-rail-balance]");
  if (!node || node.hidden) return;
  const deep = node.querySelector("[data-balance-deep]");
  const eleven = node.querySelector("[data-balance-eleven]");
  if (deep) deep.textContent = deepSeekBalanceText || "DpSk\n…";
  if (eleven) eleven.textContent = elevenBalanceText || "Elvn\n…";
}

function ensureDeepSeekBalance(force) {
  if (!isPlatformAdmin()) return;
  const now = Date.now();
  if (!force && deepSeekBalanceText && elevenBalanceText && now - deepSeekBalanceAt < 45000) return;
  deepSeekBalanceAt = now;
  void apiSend("/eoschool/curriculum/homework/deepseek-balance").then((res) => {
    const ok = res.status >= 200 && res.status < 300;
    const total = String(res.data?.total || "").trim();
    deepSeekBalanceText = ok && total ? `DpSk\n${total}` : "DpSk\n—";
    const left = Number(res.data?.elevenRemaining);
    elevenBalanceText = `Elvn\n${ok && Number.isFinite(left) ? countLabel(Math.max(0, left)) : "0"}`;
    paintProviderBalances();
  });
}

function paintRailBalance(dock) {
  if (!dock) return;
  let node = dock.querySelector("[data-site-rail-balance]");
  if (!isPlatformAdmin() || document.body.classList.contains("homework-plan-sheet") || !state.data?.class) {
    if (node) node.remove();
    return;
  }
  if (!node) {
    node = el("div", {
      class: "site-rail__balance",
      title: "Saldo de DeepSeek y de Eleven Labs",
    });
    node.dataset.siteRailBalance = "";
    node.append(
      el("p", { "data-balance-deep": "" }, "DpSk\n…"),
      el("p", { "data-balance-eleven": "" }, "Elvn\n…"),
    );
  }
  dock.append(node);
  paintProviderBalances();
  ensureDeepSeekBalance(false);
}

async function openGeneralCriteria() {
  const host = dialogShell("v2-general-title", "Criterios generales");
  host.hidden = false;
  const res = await apiSend("/eoschool/curriculum/review-criteria");
  const doc = res.data || {};
  const global = el("ol", { class: "agent-criteria" });
  for (const line of doc.global || []) global.append(el("li", {}, line));
  const section = el("ol", { class: "agent-criteria" });
  for (const line of doc.sections?.[state.section] || []) section.append(el("li", {}, line));
  host._body.replaceChildren(el("p", {}, "Todas las materias"), global, el("p", {}, SUBJECTS.find((row) => row[0] === state.section)?.[1] || state.section), section);
}

async function openClassCriteria() {
  const host = dialogShell("v2-class-title", "Criterios de esta clase");
  host.hidden = false;
  const res = await apiSend(`/eoschool/curriculum/review-class-criteria?day=${state.planDay}&section=${encodeURIComponent(state.section)}`);
  const list = el("ol", { class: "agent-criteria" });
  for (const line of res.data?.lines || []) list.append(el("li", {}, line));
  host._body.replaceChildren(list);
}

function compareNote(text) {
  compareModal._body.replaceChildren(el("p", { class: "eoschool-curriculum-modal__copy" }, text));
}

function setCompareLoading(on) {
  const dialog = compareModal?.querySelector(".homework-task__dialog--compare");
  if (!dialog) return;
  if (on) dialog.dataset.loading = "true";
  else delete dialog.dataset.loading;
}

function showCompareLoader() {
  const loaderBox = el("div", {
    class: "homework-task__loading homework-task__loading--inline",
    role: "status",
    "aria-live": "polite",
  });
  loaderBox.classList.add("page-loader");
  loaderBox.append(
    el("span", { class: "page-loader__spinner homework-task__spinner", "aria-hidden": "true" }),
    el("span", { class: "page-loader__label" }, "Cargando"),
  );
  compareModal._body.replaceChildren(loaderBox);
}

async function openCompare() {
  if (!compareModal) return;
  const ticket = ++compareTicket;
  const day = state.planDay;
  const id = state.section;
  const label = SUBJECTS.find((row) => row[0] === id)?.[1] || id;
  compareModal._title.textContent = day > 0 && id ? `Día ${day} · ${label}` : "Comparar";
  setCompareLoading(true);
  showCompareLoader();
  compareModal.hidden = false;
  paintRail();
  if (!day || !id) {
    setCompareLoading(false);
    compareNote("Abre una clase primero.");
    return;
  }
  try {
    const row = await loadComparisonClass(day, id);
    if (ticket !== compareTicket) return;
    const places = Array.isArray(row?.places) ? row.places : [];
    if (!row || !places.length) {
      compareNote("Sin comparación para esta clase.");
      return;
    }
    paintComparisonRow(compareModal._body, row);
  } catch {
    if (ticket !== compareTicket) return;
    compareNote("No se pudo cargar la comparación.");
  } finally {
    if (ticket === compareTicket) setCompareLoading(false);
  }
}

async function openSaveProgress() {
  const host = dialogShell("v2-save-title", "Progreso de guardado");
  host.hidden = false;
  const rows = await listV2Queue();
  const mine = rows.filter((row) => row.studentKey === state.studentKey && row.planDay === state.planDay && row.section === state.section);
  if (!mine.length) host._body.replaceChildren(el("p", {}, "Nada pendiente."));
  else {
    const list = el("ol");
    for (const row of mine) list.append(el("li", {}, row.itemId || row.fragmentId));
    host._body.replaceChildren(list);
  }
}

async function confirmUpload() {
  if (legacyClass()) return;
  const host = dialogShell("v2-upload-title", "Subir");
  host.hidden = false;
  const rows = await listV2Queue();
  const mine = rows.filter((row) => row.studentKey === state.studentKey);
  const go = el("button", { type: "button" }, "Subir ahora");
  go.addEventListener("click", async () => {
    await flushQueue();
    host.hidden = true;
  });
  host._body.replaceChildren(el("p", {}, mine.length ? `${mine.length} fragmentos en cola.` : "No hay nada por subir."), go);
}

async function playSpeak(text) {
  if (state.data?.access?.audio === false) return;
  const said = String(text || "").trim();
  if (!said) return;
  const res = await apiSend("/chat/speak", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ text: said.slice(0, 4000) }),
  });
  if (res.status !== 200 || !res.data?.audio) {
    apiFail(res.data?.message || "No se pudo leer en voz.");
    return;
  }
  const audio = new Audio(`data:${res.data.mime || "audio/mpeg"};base64,${res.data.audio}`);
  void audio.play();
}

async function reportPresence() {
  if (legacyClass() || !state.studentKey || !state.planDay || !state.section) return;
  await apiSend("/eoschool/curriculum/homework-v2/presence", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey,
      planDay: state.planDay,
      section: state.section,
      deviceId,
      label: deviceLabel,
    }),
  });
}

async function reportFragment(item, svg, queued) {
  await apiSend("/eoschool/curriculum/homework-v2/fragment", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey,
      planDay: state.planDay,
      section: state.section,
      deviceId,
      fragmentId: item.id,
      sheet: item.sheet,
      svg: svg || "",
      queued: Boolean(queued),
    }),
  });
}

async function reportAllFragments() {
  for (const item of state.data?.class?.items || []) {
    const local = await readV2Item(v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id));
    const svg = local?.svg || "";
    if (!svg.includes("<path") && !svg.includes("<circle")) continue;
    await reportFragment(item, svg, false);
  }
}

async function toggleTray() {
  if (legacyClass()) return;
  state.trayOpen = !state.trayOpen;
  fragTray.hidden = !state.trayOpen;
  if (state.trayOpen) await paintTray();
  paintRail();
}

function openCreator() {
  if (legacyClass() || !state.planDay || !state.section) return;
  const q = new URLSearchParams({ planDay: String(state.planDay), section: state.section });
  location.href = `/app/v2/creador?${q}`;
}

async function paintTray() {
  const q = new URLSearchParams({
    studentKey: state.studentKey,
    planDay: String(state.planDay),
    section: state.section,
  });
  const res = await apiSend(`/eoschool/curriculum/homework-v2/fragments?${q}`);
  state.fragments = res.data;
  fragTray.replaceChildren(el("p", { class: "v2-frag-tray__title" }, "Fragmentos"));
  const groups = res.data?.groups || [];
  if (!groups.length) {
    fragTray.append(el("p", {}, "Todavía no hay copias de fragmentos."));
    return;
  }
  for (const group of groups) {
    const block = el("section", { class: "v2-frag-group" });
    block.append(el("h2", {}, group.fragmentId));
    for (const copy of group.copies || []) {
      const card = el("article", { class: "v2-frag-copy" });
      card.append(el("p", {}, `${copy.label || copy.deviceId} · rev ${copy.rev || 0}${copy.queued ? " · en cola" : ""}`));
      const preview = el("div", { class: "v2-frag-preview" });
      preview.innerHTML = copy.svg || "";
      card.append(preview);
      const setBtn = el("button", { type: "button" }, "Setear");
      setBtn.addEventListener("click", () => void setFragment(group.fragmentId, copy.deviceId));
      const cmp = el("button", { type: "button" }, "Previsualizar comparación");
      cmp.addEventListener("click", () => previewCompare(group, copy));
      card.append(setBtn, cmp);
      if (copy.queued) card.append(el("p", {}, "Cola: este fragmento todavía no se guardó."));
      block.append(card);
    }
    fragTray.append(block);
  }
}

function previewCompare(group, copy) {
  const host = dialogShell("v2-frag-cmp-title", "Comparar fragmento");
  host.hidden = false;
  const canonical = group.canonicalSvg || "";
  const row = el("div", { class: "v2-frag-compare" });
  row.append(previewBox("Copia del niño", canonical), previewBox(copy.label || copy.deviceId, copy.svg || ""));
  host._body.replaceChildren(el("p", {}, group.fragmentId), row);
}

async function setFragment(fragmentId, fromDevice) {
  const res = await apiSend("/eoschool/curriculum/homework-v2/fragment/set", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey,
      planDay: state.planDay,
      section: state.section,
      fragmentId,
      deviceId: fromDevice,
    }),
  });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo setear el fragmento.");
    return;
  }
  await openClass();
  if (state.trayOpen) await paintTray();
}
