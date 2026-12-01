import { apiSend } from "./api.js";

const areas = new Map();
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

function shapeArea(area) {
  const tones = ["a", "b", "c", "d"];
  const groups = [];
  let flat = 0;
  for (const row of area.rows || []) {
    const title = row.unitTitle || "";
    if (!groups.length || groups[groups.length - 1].title !== title) {
      groups.push({ id: `${area.id}-${groups.length}`, title, rows: [] });
    }
    const group = groups[groups.length - 1];
    const foreign = [row.us || {}, row.uk || {}, row.au || {}];
    const places = [
      { title: "Venezuela", text: row.learning || "", stars: venezuelaStars(foreign) },
      { title: "Estados Unidos", text: row.us?.text || "", code: row.us?.code || "", href: row.us?.href || "", fit: row.us?.fit || "", fitLabel: FIT_LABEL[row.us?.fit] || "", stars: foreignStars(row.us) },
      { title: "Inglaterra", text: row.uk?.text || "", code: row.uk?.code || "", href: row.uk?.href || "", fit: row.uk?.fit || "", fitLabel: FIT_LABEL[row.uk?.fit] || "", stars: foreignStars(row.uk) },
      { title: "Australia", text: row.au?.text || "", code: row.au?.code || "", href: row.au?.href || "", fit: row.au?.fit || "", fitLabel: FIT_LABEL[row.au?.fit] || "", stars: foreignStars(row.au) },
    ];
    const best = Math.max(...places.map((place) => place.stars));
    for (const place of places) place.best = place.stars === best;
    group.rows.push({
      id: `${group.id}-${group.rows.length}`,
      tone: tones[flat % tones.length],
      learning: row.learning || "",
      places,
    });
    flat += 1;
  }
  return { area: area.id, title: area.title || "", groups };
}

async function areaFromFile(area) {
  const res = await fetch("/eoschool/requirements/curriculum/grade3-standards-crosswalk.json", { cache: "no-store" });
  if (!res.ok) throw new Error("No se pudo cargar la comparación.");
  const data = await res.json();
  const found = (data.areas || []).find((item) => item.id === area);
  if (!found) throw new Error("No se pudo cargar la comparación.");
  return shapeArea(found);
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
