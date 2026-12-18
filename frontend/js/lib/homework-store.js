const DB_NAME = "hs-homework";
const DB_VERSION = 1;

let opening = null;

export function homeworkSheetKey(student, day, section) {
  return `${student}|${day}|${section}`;
}

export function homeworkInkKey(student, day, section, index) {
  return `${homeworkSheetKey(student, day, section)}|${index}`;
}

function requestOf(req) {
  return new Promise((resolve, reject) => {
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

function transactionDone(tx) {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onabort = () => reject(tx.error || new Error("aborted"));
    tx.onerror = () => reject(tx.error || new Error("failed"));
  });
}

function database() {
  if (opening) return opening;
  opening = new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const base = req.result;
      for (const name of ["payload", "ink", "outbox", "meta"]) {
        if (!base.objectStoreNames.contains(name)) base.createObjectStore(name);
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => {
      opening = null;
      reject(req.error);
    };
  });
  return opening;
}

async function readValue(storeName, key) {
  const base = await database();
  const tx = base.transaction(storeName, "readonly");
  const value = await requestOf(tx.objectStore(storeName).get(key));
  await transactionDone(tx);
  return value;
}

async function writeValue(storeName, key, value) {
  const base = await database();
  const tx = base.transaction(storeName, "readwrite");
  tx.objectStore(storeName).put(value, key);
  await transactionDone(tx);
}

function collect(store, prefix) {
  const rows = [];
  return new Promise((resolve, reject) => {
    const req = store.openCursor();
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const cursor = req.result;
      if (!cursor) {
        resolve(rows);
        return;
      }
      const key = String(cursor.key);
      if (!prefix || key.startsWith(prefix)) rows.push({ key, value: cursor.value });
      cursor.continue();
    };
  });
}

function dropPrefix(store, prefix) {
  return new Promise((resolve, reject) => {
    const req = store.openCursor();
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const cursor = req.result;
      if (!cursor) {
        resolve();
        return;
      }
      if (String(cursor.key).startsWith(prefix)) cursor.delete();
      cursor.continue();
    };
  });
}

export async function persistHomeworkStore() {
  try {
    if (navigator.storage?.persist) await navigator.storage.persist();
  } catch {
    /* the browser may keep the store anyway */
  }
}

export async function readPayload(student, day, section) {
  const value = await readValue("payload", homeworkSheetKey(student, day, section));
  if (!value || !Array.isArray(value.sheets) || !value.sheets.length) return null;
  return value;
}

export async function writePayload(student, day, section, payload) {
  if (!payload || !Array.isArray(payload.sheets) || !payload.sheets.length) return;
  const copy = JSON.parse(JSON.stringify(payload));
  await writeValue("payload", homeworkSheetKey(student, day, section), copy);
}

export async function readOpenSheet(student, day, section) {
  const value = Number(await readValue("meta", `open:${homeworkSheetKey(student, day, section)}`));
  return Number.isInteger(value) && value >= 1 ? value : 0;
}

export async function writeOpenSheet(student, day, section, index) {
  if (!Number.isInteger(index) || index < 1) return;
  await writeValue("meta", `open:${homeworkSheetKey(student, day, section)}`, index);
}

export async function readInk(student, day, section, index) {
  const value = await readValue("ink", homeworkInkKey(student, day, section, index));
  return typeof value === "string" ? value : "";
}

export async function listDayInk(student, day) {
  const rows = await prefixed("ink", `${student}|${day}|`);
  return rows.flatMap((row) => {
    const parts = String(row.key).split("|");
    const sheet = Number(parts.at(-1));
    const section = parts.at(-2) || "";
    const svg = typeof row.value === "string" ? row.value : "";
    if (!section || !(sheet >= 1) || !svg.includes("<path")) return [];
    return [{ key: row.key, day: Number(day), section, sheet, svg }];
  });
}

async function prefixed(storeName, prefix) {
  const base = await database();
  const tx = base.transaction(storeName, "readonly");
  const rows = await collect(tx.objectStore(storeName), prefix);
  await transactionDone(tx);
  return rows;
}

export async function loadSection(student, day, section) {
  const prefix = `${homeworkSheetKey(student, day, section)}|`;
  const [payload, openAt, inkRows, boxRows] = await Promise.all([
    readPayload(student, day, section),
    readOpenSheet(student, day, section),
    prefixed("ink", prefix),
    prefixed("outbox", prefix),
  ]);
  return {
    payload,
    openAt,
    inks: inkRows.map((row) => ({
      index: Number(row.key.slice(prefix.length)),
      svg: typeof row.value === "string" ? row.value : "",
    })).filter((row) => row.index >= 1 && row.svg),
    outbox: boxRows.map((row) => ({ key: row.key, ...(row.value || {}) })),
  };
}

export async function hasHomework(student, day, section) {
  const loaded = await loadSection(student, day, section);
  if (loaded.payload?.sheets?.length) return true;
  return loaded.inks.some((row) => row.svg.includes("<svg"));
}

// data-spine is repeated on every shape and pushes a full page over nginx's 1 MB limit.
// data-theme stays so a stroke remembers whether it was drawn in light or dark.
export function compactInkSvg(svg) {
  return String(svg || "").replace(/ data-(?:spine|brush|width|stamp)="[^"]*"/g, "");
}

export function homeworkInkBody(student, day, section, index, svg, merge = false) {
  return JSON.stringify({
    studentKey: student,
    planDay: day,
    section,
    sheet: index,
    svg: compactInkSvg(svg),
    ...(merge ? { merge: true } : {}),
  });
}

export function compactOutboxBody(body) {
  try {
    const data = JSON.parse(body);
    if (!data || typeof data.svg !== "string") return body;
    const svg = compactInkSvg(data.svg);
    if (svg === data.svg) return body;
    data.svg = svg;
    return JSON.stringify(data);
  } catch {
    return body;
  }
}

export async function writeInk(student, day, section, index, svg) {
  const key = homeworkInkKey(student, day, section, index);
  await writeValue("ink", key, svg);
}

export async function saveInk(student, day, section, index, svg, merge = false) {
  const key = homeworkInkKey(student, day, section, index);
  const base = await database();
  const tx = base.transaction(["ink", "outbox"], "readwrite");
  const box = tx.objectStore("outbox");
  const row = await new Promise((resolve, reject) => {
    const req = box.get(key);
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const previous = req.result;
      const next = {
        body: homeworkInkBody(student, day, section, index, svg, merge),
        stop: previous?.stop === "locked" ? "locked" : "",
        student,
        day,
        section,
        sheet: index,
      };
      tx.objectStore("ink").put(svg, key);
      box.put(next, key);
      resolve(next);
    };
  });
  await transactionDone(tx);
  return row;
}

export async function ackOutbox(key, body) {
  const base = await database();
  const tx = base.transaction("outbox", "readwrite");
  const store = tx.objectStore("outbox");
  const removed = await new Promise((resolve, reject) => {
    const req = store.get(key);
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const current = req.result;
      if (current && current.body === body) {
        store.delete(key);
        resolve(true);
        return;
      }
      resolve(false);
    };
  });
  await transactionDone(tx);
  return removed;
}

export async function replaceOutboxBody(key, previous, next) {
  const base = await database();
  const tx = base.transaction("outbox", "readwrite");
  const store = tx.objectStore("outbox");
  const replaced = await new Promise((resolve, reject) => {
    const req = store.get(key);
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const current = req.result;
      if (!current || current.body !== previous) {
        resolve(false);
        return;
      }
      store.put({ ...current, body: next, stop: current.stop === "locked" ? "locked" : "" }, key);
      resolve(true);
    };
  });
  await transactionDone(tx);
  return replaced;
}

export async function stopOutbox(key, stop) {
  const base = await database();
  const tx = base.transaction("outbox", "readwrite");
  const store = tx.objectStore("outbox");
  await new Promise((resolve, reject) => {
    const req = store.get(key);
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      if (req.result) store.put({ ...req.result, stop }, key);
      resolve();
    };
  });
  await transactionDone(tx);
}

function outboxRows(rows, includeLocked) {
  return rows.map((row) => ({ key: row.key, ...(row.value || {}) })).filter((row) => {
    if (!row.body || row.stop === "stuck") return false;
    if (!includeLocked && (row.stop === "locked" || row.stop === "invalid")) return false;
    return true;
  });
}

export async function pendingOutbox() {
  const base = await database();
  const tx = base.transaction("outbox", "readonly");
  const rows = await collect(tx.objectStore("outbox"), "");
  await transactionDone(tx);
  return outboxRows(rows, false);
}

// uploadOutbox is every sheet still on this device, including one the day-passed
// refusal had stopped. The Subir button sends these after the person confirms.
export async function uploadOutbox() {
  const base = await database();
  const tx = base.transaction("outbox", "readonly");
  const rows = await collect(tx.objectStore("outbox"), "");
  await transactionDone(tx);
  return outboxRows(rows, true);
}

function refillInks(store, prefix, items) {
  return new Promise((resolve, reject) => {
    const req = store.openCursor();
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const cursor = req.result;
      if (cursor) {
        if (String(cursor.key).startsWith(prefix)) cursor.delete();
        cursor.continue();
        return;
      }
      for (const item of items) store.put(item.svg, item.key);
      resolve();
    };
  });
}

export async function replaceFromServer(student, day, section, payload) {
  const sheet = homeworkSheetKey(student, day, section);
  const prefix = `${sheet}|`;
  const copy = JSON.parse(JSON.stringify(payload));
  const items = [];
  for (const item of copy.inks || []) {
    if (item && item.index >= 1 && typeof item.svg === "string" && item.svg) {
      items.push({ key: homeworkInkKey(student, day, section, item.index), svg: item.svg });
    }
  }
  const base = await database();
  const tx = base.transaction(["payload", "ink"], "readwrite");
  tx.objectStore("payload").put(copy, sheet);
  await refillInks(tx.objectStore("ink"), prefix, items);
  await transactionDone(tx);
}

export async function clearSection(student, day, section) {
  const sheet = homeworkSheetKey(student, day, section);
  const prefix = `${sheet}|`;
  const base = await database();
  const tx = base.transaction(["payload", "ink", "outbox", "meta"], "readwrite");
  tx.objectStore("payload").delete(sheet);
  tx.objectStore("meta").delete(`open:${sheet}`);
  const inkDone = dropPrefix(tx.objectStore("ink"), prefix);
  const boxDone = dropPrefix(tx.objectStore("outbox"), prefix);
  await Promise.all([inkDone, boxDone]);
  await transactionDone(tx);
}

function legacySvg(raw) {
  const svg = String(raw || "");
  return svg.includes("<svg") && svg.includes("</svg>") ? svg : "";
}

export async function absorbLegacyInk() {
  if (typeof localStorage === "undefined") return;
  const names = [];
  for (let i = 0; i < localStorage.length; i += 1) {
    const name = localStorage.key(i);
    if (name && (name.startsWith("hs-ink:") || name.startsWith("hs-sheet:"))) names.push(name);
  }
  for (const name of names) {
    const parts = name.split(":");
    const student = parts[1] || "";
    const day = Number(parts[2]);
    const section = parts[3] || "";
    if (!student || !(day > 0) || !section) continue;
    try {
      if (name.startsWith("hs-ink:")) {
        const index = Number(parts[4]);
        const svg = legacySvg(localStorage.getItem(name));
        if (index >= 1 && svg) {
          const current = await readInk(student, day, section, index);
          if (!current) await saveInk(student, day, section, index, svg);
        }
      } else {
        const raw = localStorage.getItem(name) || "";
        try {
          const data = JSON.parse(raw);
          if (data && Array.isArray(data.sheets) && data.sheets.length) {
            const current = await readPayload(student, day, section);
            if (!current) await writePayload(student, day, section, data);
          }
        } catch {
          /* a sheet number is not a payload */
        }
      }
      localStorage.removeItem(name);
    } catch {
      /* leave the old key until the store accepts it */
    }
  }
}
