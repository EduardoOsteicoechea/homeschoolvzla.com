const FIT_LABEL = {
  directo: "Directo",
  parcial: "Parcial",
  nacional: "Nacional",
  anterior: "Anterior",
};

const BAND_CODE = /Y3-4|Y3–4|KS2|3-5|3–5|Spoken|MS-|AC9HP4|AC9TD[EI]4|AC9A(?:DA|DR|MA|MU|VA)4/;

function norm(value) {
  return String(value || "").replace(/\s+/g, " ").trim();
}

function foreignStars(cell) {
  if (cell.fit === "directo") return BAND_CODE.test(cell.code) ? 4 : 5;
  if (cell.fit === "parcial") return 3;
  return 2;
}

function venezuelaStars(cells) {
  if (cells.length && cells.every((cell) => cell.fit === "nacional")) return 5;
  if (cells.length && cells.every((cell) => cell.fit === "anterior")) return 2;
  if (cells.some((cell) => cell.fit === "anterior")) return 3;
  return 4;
}

let catalog;

export function grade3Crosswalk() {
  if (!catalog) {
    catalog = fetch("/eoschool/requirements/curriculum/grade3-standards-crosswalk.json")
      .then((res) => {
        if (!res.ok) throw new Error("No se pudo cargar la comparación.");
        return res.json();
      })
      .then((data) => {
        const byLearning = new Map();
        for (const area of data.areas || []) {
          for (const row of area.rows || []) {
            const key = norm(row.learning);
            if (key && !byLearning.has(key)) byLearning.set(key, row);
          }
        }
        return byLearning;
      });
  }
  return catalog;
}

export function matchLearning(index, learning) {
  const whole = norm(learning);
  if (!whole) return null;
  if (index.has(whole)) return index.get(whole);
  const parts = whole.split("·").map((part) => norm(part)).filter(Boolean);
  return parts.map((part) => index.get(part)).find(Boolean) || null;
}

export function placesOf(row) {
  const foreign = [row.us, row.uk, row.au];
  const scored = [
    { title: "Venezuela", text: row.learning, stars: venezuelaStars(foreign) },
    { title: "Estados Unidos", text: row.us.text, stars: foreignStars(row.us), cell: row.us },
    { title: "Inglaterra", text: row.uk.text, stars: foreignStars(row.uk), cell: row.uk },
    { title: "Australia", text: row.au.text, stars: foreignStars(row.au), cell: row.au },
  ];
  const best = Math.max(...scored.map((place) => place.stars));
  return scored.map((place) => ({ ...place, best: place.stars === best }));
}

export function fitLabel(fit) {
  return FIT_LABEL[fit] || "";
}
