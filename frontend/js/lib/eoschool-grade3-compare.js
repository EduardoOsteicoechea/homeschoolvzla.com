import { apiSend } from "./api.js";

const areas = new Map();
const SLUG_STOP = new Set(`a al con de del el en entre la las lo los para por que se sin su sus un una y o u e sobre desde como mas pero hasta cuando donde cada todo toda muy tambien no ni si hay son este esta eso esa ese esto`.split(/\s+/));

function foldSlug(value) {
  return String(value || "")
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/ñ/g, "n")
    .replace(/[^a-z0-9]+/g, " ")
    .trim();
}

function levelSlug(grade) {
  return foldSlug(grade || "3er grado").replace(/ /g, "") || "3ergrado";
}

function slugWords(value) {
  return foldSlug(value).split(/\s+/).filter((word) => word && !SLUG_STOP.has(word) && (word.length >= 3 || /\d/.test(word)));
}

function temaWords(title) {
  const end = title.lastIndexOf(")");
  const start = title.lastIndexOf("(");
  const inner = start >= 0 && end > start + 1 ? title.slice(start + 1, end).trim() : "";
  const words = slugWords(inner || title).slice(0, 3);
  if (words.length) return words;
  const fallback = slugWords(title).slice(0, 3);
  return fallback.length ? fallback : ["tema"];
}

function subWords(learning, tema) {
  const known = new Set(tema);
  const extra = slugWords(learning).filter((word) => !known.has(word)).slice(0, 2);
  if (extra.length) return extra;
  const fallback = slugWords(learning).slice(0, 2);
  return fallback.length ? fallback : ["subtema"];
}

function takeCode(base, used) {
  let code = base;
  if (used.has(code)) {
    let n = 2;
    while (used.has(`${base}_${n}`)) n += 1;
    code = `${base}_${n}`;
  }
  used.add(code);
  return code;
}
const BAND = /Y3-4|Y3–4|KS2|3-5|3–5|Spoken|MS-|AC9HP4|AC9TD[EI]4|AC9A(?:DA|DR|MA|MU|VA)4/;
const FIT_LABEL = { directo: "Directo", parcial: "Parcial", nacional: "Nacional", anterior: "Anterior" };

function foreignStars(cell) {
  if (cell?.fit === "directo") return BAND.test(cell.code || "") ? 4 : 5;
  if (cell?.fit === "parcial") return 3;
  return 2;
}

function venezuelaStars(cells) {
  if (cells.length && cells.every((cell) => cell?.fit === "nacional")) return 5;
  if (cells.length && cells.every((cell) => cell?.fit === "anterior")) return 2;
  if (cells.some((cell) => cell?.fit === "anterior")) return 3;
  return 4;
}

const STOP = new Set(
  `a al como con de del el en entre esa ese esta este esto la las lo los mas
   para por que se sin su sus un una sobre desde cuando donde cada todo toda
   muy pero tambien no ni si hay son esta grade year years key stage marco
   grados`.split(/\s+/),
);
const FRAME = /^(?:en\s+)?(?:grade\s+\d+|years?\s+\d+(?:\s*[–-]\s*\d+)?|key\s+stage\s+\d+|el\s+marco\s+c3,\s+grados\s+[\d\s–-]+,|los\s+grados\s+[\d\s–-]+)\s+/i;
const ABSENCE = /\bno\s+(?:está|estan|están|es\b|son\b|pide|piden|se\s+nombra|queda|quedan|hay|está\s+nombrad|están\s+nombrad)\b|\bno\s+es\s+un\b|\bno\s+están\b|\bno\s+está\s+en\b/i;

function plain(value) {
  return value.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "").replace(/[^a-z0-9\s]/g, " ");
}

function words(value) {
  return new Set(plain(value).split(/\s+/).filter((word) => word.length > 3 && !STOP.has(word)));
}

function signature(value) {
  return [...words(value)].sort().join(" ");
}

function requirementOf(text) {
  const kept = text.replace(/\s+/g, " ").trim().split(/(?<=\.)\s+/)
    .map((part) => part.trim())
    .filter((part) => part && !ABSENCE.test(part))
    .join(" ")
    .replace(FRAME, "")
    .trim();
  if (!kept) return "";
  return kept.charAt(0).toUpperCase() + kept.slice(1);
}

function holdsSkill(cell) {
  return cell?.fit === "directo" && requirementOf(cell.text || "").length > 0;
}

function novelEnough(base, clause) {
  const foreign = words(clause);
  if (foreign.size === 0) return false;
  const known = words(base);
  let shared = 0;
  for (const word of foreign) if (known.has(word)) shared += 1;
  return foreign.size - shared >= 2 && shared / foreign.size < 0.55;
}

function uniqueClauses(clauses) {
  const kept = [];
  for (const clause of clauses) {
    const sign = signature(clause);
    if (!sign) continue;
    const next = new Set(sign.split(" "));
    const duplicate = kept.some((previous) => {
      const prev = new Set(signature(previous).split(" "));
      let shared = 0;
      for (const word of next) if (prev.has(word)) shared += 1;
      const union = new Set([...prev, ...next]).size;
      return union > 0 && shared / union >= 0.7;
    });
    if (!duplicate) kept.push(clause.endsWith(".") ? clause : `${clause}.`);
  }
  return kept;
}

function additionsTo(learning, cells) {
  const found = [];
  let acc = learning;
  for (const cell of cells) {
    if (!holdsSkill(cell)) continue;
    const clause = requirementOf(cell.text || "");
    if (!novelEnough(acc, clause)) continue;
    found.push(clause);
    acc = `${acc} ${clause}`;
  }
  return uniqueClauses(found);
}

function homeschoolDecision(learning, cells) {
  const extras = additionsTo(learning, cells);
  if (!extras.length) return learning;
  const base = learning.trim().replace(/[.。…]+$/, "");
  const tail = extras
    .map((extra) => {
      const sentence = extra.replace(/[.。]\s*$/, "");
      return sentence.charAt(0).toLowerCase() + sentence.slice(1);
    })
    .join("; ");
  return `${base}. Además, ${tail}.`;
}

const ENGLISH_HOMESCHOOL = "Meta propia. La clase pide producir en inglés; no se califica la traducción memorizada.";

function markPlaces(places) {
  const best = Math.max(...places.map((place) => place.stars));
  for (const place of places) place.best = best > 0 && place.stars === best;
  return places;
}

function englishPlaces(row) {
  const chile = row.cl || {};
  const spain = row.es || {};
  return markPlaces([
    { title: "Chile", text: chile.text || row.learning || "", code: chile.code || "", href: chile.href || "", fit: chile.fit || "", fitLabel: FIT_LABEL[chile.fit] || "", stars: foreignStars(chile) },
    { title: "España", text: spain.text || "", code: spain.code || "", href: spain.href || "", fit: spain.fit || "", fitLabel: FIT_LABEL[spain.fit] || "", stars: foreignStars(spain) },
    { title: "Homeschool Venezuela", text: ENGLISH_HOMESCHOOL, stars: 3 },
  ]);
}

function shapeArea(area, grade) {
  const tones = ["a", "b", "c", "d"];
  const level = levelSlug(grade);
  const groups = [];
  const used = new Set();
  let flat = 0;
  for (const row of area.rows || []) {
    const title = row.unitTitle || "";
    if (!groups.length || groups[groups.length - 1].title !== title) {
      const tema = temaWords(title);
      groups.push({
        id: `${area.id}-${groups.length}`,
        code: takeCode(`${level}_${area.id}_${tema.join("_")}`, used),
        title,
        rows: [],
      });
    }
    const group = groups[groups.length - 1];
    const learning = row.learning || "";
    let places;
    if (area.id === "eng") {
      places = englishPlaces(row);
    } else {
      const foreign = [row.us || {}, row.uk || {}, row.au || {}];
      const vz = venezuelaStars(foreign);
      const ours = homeschoolDecision(learning, foreign);
      places = markPlaces([
        { title: "Venezuela", text: learning, stars: vz },
        { title: "Estados Unidos", text: row.us?.text || "", code: row.us?.code || "", href: row.us?.href || "", fit: row.us?.fit || "", fitLabel: FIT_LABEL[row.us?.fit] || "", stars: foreignStars(row.us) },
        { title: "Inglaterra", text: row.uk?.text || "", code: row.uk?.code || "", href: row.uk?.href || "", fit: row.uk?.fit || "", fitLabel: FIT_LABEL[row.uk?.fit] || "", stars: foreignStars(row.uk) },
        { title: "Australia", text: row.au?.text || "", code: row.au?.code || "", href: row.au?.href || "", fit: row.au?.fit || "", fitLabel: FIT_LABEL[row.au?.fit] || "", stars: foreignStars(row.au) },
        { title: "Homeschool Venezuela", text: ours, stars: ours && ours !== learning ? 5 : ours ? vz : 0 },
      ]);
    }
    const sub = subWords(learning, temaWords(group.title));
    group.rows.push({
      id: `${group.id}-${group.rows.length}`,
      code: takeCode(`${group.code}_${sub.join("_")}`, used),
      tone: tones[flat % tones.length],
      learning: row.learning || "",
      places,
    });
    flat += 1;
  }
  return { area: area.id, title: area.title || "", grade: grade || "3er grado", groups };
}

async function areaFromFile(area) {
  const res = await fetch("/eoschool/requirements/curriculum/grade3-standards-crosswalk.json", { cache: "no-store" });
  if (!res.ok) throw new Error("No se pudo cargar la comparación.");
  const data = await res.json();
  const found = (data.areas || []).find((item) => item.id === area);
  if (!found) throw new Error("No se pudo cargar la comparación.");
  return shapeArea(found, data.meta?.grade || "3er grado");
}

export async function loadComparisonArea(area) {
  if (areas.has(area)) return areas.get(area);
  const pending = (async () => {
    const res = await apiSend(`/eoschool/curriculum/comparison?${new URLSearchParams({ area })}`);
    if (res.status >= 200 && res.status < 300 && Array.isArray(res.data?.groups)) return res.data;
    return areaFromFile(area);
  })().catch((error) => {
    areas.delete(area);
    throw error;
  });
  areas.set(area, pending);
  return pending;
}

export async function loadComparisonClass(planDay, section) {
  const res = await apiSend(`/eoschool/curriculum/comparison?${new URLSearchParams({
    planDay: String(planDay),
    section,
  })}`);
  if (res.status === 404) return null;
  if (res.status < 200 || res.status >= 300) {
    const error = new Error(res.data?.message || "No se pudo cargar la comparación.");
    error.requestId = res.requestId;
    throw error;
  }
  return res.data;
}
