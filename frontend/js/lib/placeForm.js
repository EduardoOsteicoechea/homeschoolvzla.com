let ready = null;
let countries = [];
let tree = {};

const PROFILE_FIELDS = [
  ["nationality", "Nacionalidad"],
  ["country", "País"],
  ["state", "Estado"],
  ["city", "Ciudad"],
  ["municipality", "Municipio"],
  ["parish", "Parroquia"],
];

const FILTER_FIELDS = [
  ["country", "País"],
  ["state", "Estado"],
  ["city", "Ciudad"],
  ["parish", "Parroquia"],
];

export function loadPlaces() {
  if (!ready) {
    ready = Promise.all([
      fetch("/js/data/countries.json").then((res) => res.json()),
      fetch("/js/data/ve-places.json").then((res) => res.json()),
    ]).then(([nextCountries, nextTree]) => {
      countries = nextCountries;
      tree = nextTree;
    });
  }
  return ready;
}

export function appendPlaceFields(parent, values) {
  const box = document.createElement("div");
  box.className = "place-fields";
  for (const [key, labelText] of PROFILE_FIELDS) box.append(placeLabel(key, labelText));
  parent.append(box);
  mountPlaceFields(box, values, "profile");
  return box;
}

export function appendPlaceFilter(parent) {
  const box = document.createElement("div");
  box.className = "eoschool-tutors__filters";
  box.hidden = true;
  for (const [key, labelText] of FILTER_FIELDS) box.append(placeLabel(key, labelText));
  parent.append(box);
  mountPlaceFields(box, {}, "filter");
  return box;
}

export function readPlace(root) {
  const out = {};
  for (const key of ["nationality", "country", "state", "city", "municipality", "parish"]) {
    const select = root.querySelector(`[data-place="${key}"]`);
    out[key] = select instanceof HTMLSelectElement ? select.value : "";
  }
  return out;
}

function placeLabel(key, labelText) {
  const label = document.createElement("label");
  label.dataset.placeRow = key;
  label.append(document.createTextNode(labelText));
  const select = document.createElement("select");
  select.name = key;
  select.dataset.place = key;
  label.append(select);
  return label;
}

const wired = new WeakMap();

export function mountPlaceFields(root, values, mode) {
  const existing = wired.get(root);
  if (existing) {
    existing(values);
    return;
  }
  const select = (key) => root.querySelector(`[data-place="${key}"]`);
  const row = (key) => root.querySelector(`[data-place-row="${key}"]`);
  const current = {
    state: values.state || "",
    city: values.city || "",
    municipality: values.municipality || "",
    parish: values.parish || "",
  };
  const applyLists = (next) => {
    current.state = next.state || "";
    current.city = next.city || "";
    current.municipality = next.municipality || "";
    current.parish = next.parish || "";
    if (select("nationality") instanceof HTMLSelectElement) fill(select("nationality"), countries, next.nationality || "");
    fill(select("country"), countries, next.country || "");
    sync();
  };
  const sync = () => {
    const ve = select("country").value === "Venezuela";
    const state = ve ? current.state : "";
    const city = ve && state ? current.city : "";
    const municipality = ve && city ? current.municipality : "";
    const parish = ve && (mode === "filter" ? city : municipality) ? current.parish : "";
    if (row("state") instanceof HTMLElement) row("state").hidden = !ve;
    if (row("city") instanceof HTMLElement) row("city").hidden = !ve || !state;
    if (row("municipality") instanceof HTMLElement) row("municipality").hidden = !ve || !city;
    if (row("parish") instanceof HTMLElement) row("parish").hidden = !ve || (mode === "filter" ? !city : !municipality);
    fill(select("state"), ve ? Object.keys(tree) : [], state);
    current.state = select("state").value;
    const cities = Object.keys(tree[current.state] || {});
    fill(select("city"), current.state ? cities : [], city);
    current.city = select("city").value;
    const municipalities = (tree[current.state] || {})[current.city] || {};
    if (select("municipality") instanceof HTMLSelectElement) {
      fill(select("municipality"), current.city ? Object.keys(municipalities) : [], municipality);
      current.municipality = select("municipality").value;
    }
    const parishes = mode === "filter"
      ? parishesOfCity(current.state, current.city)
      : (municipalities[current.municipality] || []);
    fill(select("parish"), (mode === "filter" ? current.city : current.municipality) ? parishes : [], parish);
    current.parish = select("parish").value;
  };
  select("country").addEventListener("change", () => {
    current.state = "";
    current.city = "";
    current.municipality = "";
    current.parish = "";
    sync();
    root.dispatchEvent(new Event("place-change", { bubbles: true }));
  });
  bind(select("state"), () => {
    current.state = select("state").value;
    current.city = "";
    current.municipality = "";
    current.parish = "";
  }, sync, root);
  bind(select("city"), () => {
    current.city = select("city").value;
    current.municipality = "";
    current.parish = "";
  }, sync, root);
  bind(select("municipality"), () => {
    current.municipality = select("municipality").value;
    current.parish = "";
  }, sync, root);
  bind(select("parish"), () => {
    current.parish = select("parish").value;
  }, sync, root);
  wired.set(root, applyLists);
  applyLists(values);
}

function bind(select, apply, sync, root) {
  if (!(select instanceof HTMLSelectElement)) return;
  select.addEventListener("change", () => {
    apply();
    sync();
    root.dispatchEvent(new Event("place-change", { bubbles: true }));
  });
}

function parishesOfCity(state, city) {
  const municipalities = (tree[state] || {})[city] || {};
  const names = [];
  for (const list of Object.values(municipalities)) names.push(...list);
  return [...new Set(names)].sort((a, b) => a.localeCompare(b, "es"));
}

function fill(select, options, current) {
  if (!(select instanceof HTMLSelectElement)) return;
  select.replaceChildren();
  const blank = document.createElement("option");
  blank.value = "";
  blank.textContent = "—";
  select.append(blank);
  for (const name of options) {
    const option = document.createElement("option");
    option.value = name;
    option.textContent = name;
    if (name === current) option.selected = true;
    select.append(option);
  }
  if (current && ![...select.options].some((option) => option.value === current)) {
    const extra = document.createElement("option");
    extra.value = current;
    extra.textContent = current;
    extra.selected = true;
    select.append(extra);
  }
}
