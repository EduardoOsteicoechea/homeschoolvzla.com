const MANIFEST_URL = "/eoschool/requirements/curriculum/day-sheets-manifest.json";
let manifestCache = null;
let manifestLoad = null;
async function loadManifest() {
  if (manifestCache) return manifestCache;
  if (!manifestLoad) {
    manifestLoad = fetch(MANIFEST_URL, { credentials: "same-origin", cache: "no-store" }).then(async (res) => {
      if (!res.ok) throw new Error(`Manifiesto ${res.status}`);
      const raw = await res.json();
      const revision = raw.contentRevision ?? raw.version ?? 1;
      const map = /* @__PURE__ */ new Map();
      for (const row of raw.planDays ?? []) {
        map.set(row.planDay, row.jsonUrl);
      }
      return { revision, urlByDay: map };
    }).then((loaded) => {
      manifestCache = loaded;
      return loaded;
    });
  }
  return manifestLoad;
}
async function fetchMppeDaySheet(planDay) {
  const { revision, urlByDay } = await loadManifest();
  const base = urlByDay.get(planDay);
  if (!base) return null;
  const url = `${base}?v=${revision}`;
  const res = await fetch(url, { credentials: "same-origin", cache: "no-store" });
  if (!res.ok) return null;
  return await res.json();
}
const MPPE_CURRICULUM_SECTION_IDS = ["bib", "ide", "len", "mat", "cie"];
export {
  MPPE_CURRICULUM_SECTION_IDS,
  fetchMppeDaySheet
};
