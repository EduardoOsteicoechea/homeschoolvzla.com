const APP = "/app";

const STUDENT_ROUTES = [
  { prefix: ["progreso"], tail: [] },
  { prefix: ["salidas"], tail: [] },
  { prefix: ["portafolio"], tail: ["1"] },
  { prefix: ["trabajosemestral"], tail: ["1"] },
  // { prefix: ["clases"], tail: [] },
  // { prefix: ["actividades", "editor"], tail: [] },
];

function appParts() {
  const parts = location.pathname.split("/").filter(Boolean).map((part) => decodeURIComponent(part));
  const at = parts.indexOf("app");
  return at >= 0 ? parts.slice(at + 1) : [];
}

function matchRoute() {
  const parts = appParts();
  for (const route of STUDENT_ROUTES) {
    if (route.prefix.every((part, i) => parts[i] === part)) {
      return { route, rest: parts.slice(route.prefix.length) };
    }
  }
  return null;
}

export function isStudentRoute() {
  return matchRoute() !== null;
}

export function routeStudentKey() {
  return matchRoute()?.rest[0] || "";
}

export function routeSemester() {
  const semester = Number(matchRoute()?.rest[1] || "1");
  return semester === 2 ? 2 : 1;
}

export function routeTail() {
  return matchRoute()?.rest.slice(1) || [];
}

export function clasesPath(studentKey, tail = []) {
  const q = new URLSearchParams();
  if (studentKey) q.set("studentKey", studentKey);
  if (tail[2]) q.set("planDay", String(tail[2]));
  if (tail[3]) q.set("section", String(tail[3]));
  const qs = q.toString();
  return qs ? `/app/v2/clases?${qs}` : "/app/v2/clases";
}

export function studentPath(studentKey, tail) {
  const match = matchRoute();
  if (!match) return location.pathname;
  const rest = tail ?? (match.rest.length > 1 ? match.rest.slice(1) : match.route.tail);
  return [APP, ...match.route.prefix, studentKey, ...rest].map((part, i) => (i === 0 ? part : encodeURIComponent(part))).join("/");
}

export function syncStudentSelect(select) {
  const key = routeStudentKey();
  if (key && [...select.options].some((option) => option.value === key)) select.value = key;
}

document.addEventListener("change", (event) => {
  const target = event.target;
  if (!(target instanceof HTMLSelectElement) || !target.matches("[data-student-select]")) return;
  if (!isStudentRoute() || !target.value) return;
  history.replaceState(null, "", studentPath(target.value));
});
