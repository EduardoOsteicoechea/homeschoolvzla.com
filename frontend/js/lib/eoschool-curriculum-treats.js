import corpus from "./jokes-riddles-1000.json.js";
import { DEFAULT_CURRICULUM_STUDENT_KEY } from "./eoschool-curriculum-api.js";
const SAMPLE_TREATS = [
  {
    key: "sample:joke",
    dayId: "d0",
    sectionId: "len",
    kind: "joke",
    setup: "\xBFQu\xE9 le dice un pez a otro pez?",
    punchline: "\xA1Nada!",
    locale: "es-VE"
  },
  {
    key: "sample:riddle",
    dayId: "d0",
    sectionId: "mat",
    kind: "riddle",
    setup: "Tiene agujas pero no cose, da la hora pero no habla. \xBFQu\xE9 es?",
    punchline: "Un reloj.",
    locale: "es-VE"
  }
];
function isTreat(raw) {
  if (!raw || typeof raw !== "object") return false;
  const t = raw;
  return typeof t.key === "string" && typeof t.dayId === "string" && typeof t.sectionId === "string" && (t.kind === "joke" || t.kind === "riddle") && typeof t.setup === "string" && typeof t.punchline === "string" && t.punchline.trim() !== "";
}
function buildMap(items) {
  const map = /* @__PURE__ */ new Map();
  for (const item of items) {
    const key = item.key.trim();
    if (!key) continue;
    map.set(key, item);
  }
  return map;
}
const CORPUS_TREATS = Array.isArray(corpus) ? corpus.filter(isTreat) : [];
let treatsByKey = null;
function treatsMap() {
  if (!treatsByKey) {
    treatsByKey = buildMap(CORPUS_TREATS.length ? CORPUS_TREATS : SAMPLE_TREATS);
  }
  return treatsByKey;
}
function treatKey(dayId, sectionId) {
  return `${dayId}:${sectionId}`;
}
async function getCurriculumTreat(dayId, sectionId) {
  const hit = treatsMap().get(treatKey(dayId, sectionId));
  if (hit) return hit;
  const n = Number.parseInt(dayId.replace(/^d/, ""), 10);
  const sample = SAMPLE_TREATS[(Number.isFinite(n) ? n : 0) % SAMPLE_TREATS.length];
  return {
    ...sample,
    key: treatKey(dayId, sectionId),
    dayId,
    sectionId
  };
}
function setCurriculumTreatsForTests(items) {
  treatsByKey = buildMap(items);
}
function treatStudent(studentKey) {
  const named = typeof studentKey === "string" ? studentKey.trim() : "";
  if (named) return named;
  const root = document.querySelector("[data-curriculum-progress]");
  const fromPage = root?.dataset.curriculumStudentKey?.trim() || "";
  return fromPage || DEFAULT_CURRICULUM_STUDENT_KEY;
}
function treatStoreName(studentKey) {
  return `hs-treats:${treatStudent(studentKey)}`;
}
function rememberedTreats(studentKey) {
  try {
    const raw = localStorage.getItem(treatStoreName(studentKey));
    const list = raw ? JSON.parse(raw) : [];
    if (!Array.isArray(list)) return [];
    return list.filter((id) => typeof id === "string" && id.includes(":"));
  } catch {
    return [];
  }
}
function rememberTreats(studentKey, keys) {
  const list = rememberedTreats(studentKey);
  let changed = false;
  for (const id of keys) {
    if (typeof id !== "string" || !id.includes(":") || list.includes(id)) continue;
    list.push(id);
    changed = true;
  }
  if (!changed) return;
  try {
    localStorage.setItem(treatStoreName(studentKey), JSON.stringify(list));
  } catch {
    /* the line on the page still shows this visit */
  }
}
function treatText(treat) {
  const setup = (treat?.setup || "").trim();
  const punch = (treat?.punchline || "").trim();
  if (!setup) return punch;
  if (!punch || setup.includes(punch)) return setup;
  return `${setup} ${punch}`;
}
function mountKeptTreat(host, text) {
  if (!host || !text) return;
  let line = host.querySelector("[data-curriculum-treat-kept]");
  if (!line) {
    line = document.createElement("p");
    line.className = "eoschool-curriculum-treat__kept";
    line.dataset.curriculumTreatKept = "true";
    host.prepend(line);
  }
  line.textContent = text;
}
async function paintKeptTreats(root, done) {
  if (!root) return;
  const studentKey = root.dataset.curriculumStudentKey || DEFAULT_CURRICULUM_STUDENT_KEY;
  const keys = new Set(done);
  for (const id of rememberedTreats(studentKey)) keys.add(id);
  rememberTreats(studentKey, keys);
  for (const id of keys) {
    const sep = id.indexOf(":");
    if (sep < 1) continue;
    const dayId = id.slice(0, sep);
    const sectionId = id.slice(sep + 1);
    const sectionEl = root.querySelector(
      `[data-curriculum-day="${dayId}"] [data-curriculum-section="${sectionId}"]`
    );
    const host = sectionEl?.querySelector(".eoschool-curriculum__subject-copy");
    if (!host) continue;
    const treat = await getCurriculumTreat(dayId, sectionId);
    mountKeptTreat(host, treatText(treat));
  }
}
export {
  getCurriculumTreat,
  mountKeptTreat,
  paintKeptTreats,
  rememberTreats,
  rememberedTreats,
  setCurriculumTreatsForTests,
  treatKey,
  treatText
};
