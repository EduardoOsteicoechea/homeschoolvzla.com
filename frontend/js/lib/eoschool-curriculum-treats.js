import corpus from "./jokes-riddles-1000.json.js";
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
export {
  getCurriculumTreat,
  setCurriculumTreatsForTests,
  treatKey
};
