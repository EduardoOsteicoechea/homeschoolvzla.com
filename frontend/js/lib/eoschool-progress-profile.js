import { subjectProgressValue } from "./eoschool-curriculum-progress-status.js";
const ELIAS_STUDENT_KEY = "elias-osteicoechea";
const PROFILE_READ_ON = "2026-11-27";
const TOTAL_PLAN_DAYS = 200;
const DAYS_PER_WEEK = 5;
const SECTION_ORDER = ["bib", "ide", "len", "mat", "cie", "eng", "ia"];
const SECTION_LABEL = {
  bib: "Biblia",
  ide: "Identidad",
  len: "Lenguaje",
  mat: "Matem\xE1tica",
  cie: "Ciencias",
  eng: "Ingl\xE9s",
  ia: "IA"
};
const ELIAS_READ_SCORES = {
  "d38:bib": 100,
  "d38:cie": 89,
  "d38:eng": 83,
  "d38:ia": 100,
  "d38:len": 70,
  "d38:mat": 86,
  "d39:bib": 94,
  "d39:eng": 78,
  "d39:ia": 70,
  "d39:ide": 72,
  "d39:len": 75,
  "d39:mat": 84,
  "d40:bib": 86,
  "d40:cie": 88,
  "d40:eng": 84,
  "d40:ia": 90,
  "d40:ide": 74,
  "d40:len": 60,
  "d40:mat": 80
};
function roundMean(sum, count) {
  return Math.round(sum / count);
}
function scoreSignature(scores) {
  return Object.entries(scores).filter(([, value]) => typeof value === "number" && Number.isFinite(value)).map(([key, value]) => `${key}:${value}`).sort().join("|");
}
const ELIAS_READ_SIGNATURE = scoreSignature(ELIAS_READ_SCORES);
function planDayOnOrBefore(days, isoDate) {
  let best = 0;
  for (const day of days) {
    if (!day.calendarDate || day.calendarDate > isoDate) continue;
    if (day.planDay > best) best = day.planDay;
  }
  return best;
}
function localIsoDate(date) {
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${date.getFullYear()}-${month}-${day}`;
}
function paceLabel(completed, scheduled) {
  if (scheduled <= 0) return "";
  const ratio = completed / scheduled;
  if (ratio >= 0.9) return "Va con el d\xEDa.";
  if (ratio >= 0.7) return "Va un poco detr\xE1s del d\xEDa.";
  return "Va detr\xE1s del d\xEDa.";
}
function parseScores(scores) {
  const points = [];
  for (const [key, score] of Object.entries(scores)) {
    if (typeof score !== "number" || !Number.isFinite(score)) continue;
    const match = /^d(\d+):([a-z]+)$/.exec(key);
    if (!match) continue;
    const section = match[2];
    if (!SECTION_LABEL[section]) continue;
    points.push({ day: Number(match[1]), section, score });
  }
  points.sort((a, b) => a.day - b.day || a.section.localeCompare(b.section));
  return points;
}
function buildProgressStats(scores, input) {
  const points = parseScores(scores);
  const byDay = /* @__PURE__ */ new Map();
  const bySection = /* @__PURE__ */ new Map();
  let green = 0;
  let yellow = 0;
  let red = 0;
  let sum = 0;
  for (const point of points) {
    sum += point.score;
    const tone = subjectProgressValue(true, point.score).tone;
    if (tone === "green") green += 1;
    else if (tone === "yellow") yellow += 1;
    else red += 1;
    const dayScores = byDay.get(point.day) ?? [];
    dayScores.push(point.score);
    byDay.set(point.day, dayScores);
    const sectionScores = bySection.get(point.section) ?? [];
    sectionScores.push(point.score);
    bySection.set(point.section, sectionScores);
  }
  const dayLines = [...byDay.entries()].sort((a, b) => a[0] - b[0]).map(([day, values]) => ({
    day,
    mean: roundMean(values.reduce((total, value) => total + value, 0), values.length),
    count: values.length
  }));
  const subjects = [];
  for (const section of SECTION_ORDER) {
    const values = bySection.get(section);
    if (!values?.length) continue;
    const mean = roundMean(values.reduce((total, value) => total + value, 0), values.length);
    subjects.push({
      section,
      label: SECTION_LABEL[section],
      mean,
      tone: subjectProgressValue(true, mean).tone,
      trail: values.join(" \u2192 "),
      first: values[0],
      last: values[values.length - 1]
    });
  }
  const throughDay = input.throughDay;
  return {
    throughDay,
    week: throughDay > 0 ? Math.ceil(throughDay / DAYS_PER_WEEK) : 0,
    totalPlanDays: input.totalPlanDays ?? TOTAL_PLAN_DAYS,
    completed: input.completed,
    scheduled: input.scheduled,
    scoreCount: points.length,
    mean: points.length ? roundMean(sum, points.length) : null,
    green,
    yellow,
    red,
    dayLines,
    subjects,
    firstScoredDay: dayLines[0]?.day ?? null,
    lastScoredDay: dayLines[dayLines.length - 1]?.day ?? null
  };
}
function calendarText(stats) {
  if (stats.throughDay <= 0) return "El a\xF1o escolar todav\xEDa no llega al d\xEDa 1.";
  const counted = stats.scheduled > 0 ? `De las ${stats.scheduled} materias programadas hasta ese d\xEDa, ${stats.completed} est\xE1n hechas.` : "";
  const scored = stats.firstScoredDay != null && stats.lastScoredDay != null ? `Las notas van del d\xEDa ${stats.firstScoredDay} al d\xEDa ${stats.lastScoredDay}.` : "Todav\xEDa no hay notas.";
  return `Hoy corresponde el d\xEDa ${stats.throughDay} de ${stats.totalPlanDays}, semana ${stats.week}. ${counted} ${scored} Los criterios de tercer grado son la barra de fin de a\xF1o. En la semana ${stats.week} se mira si va con el d\xEDa y si lo ya pedido se sostiene.`;
}
function numbersText(stats) {
  if (stats.mean == null || stats.scoreCount === 0) return "Sin puntajes, no hay promedio.";
  const days = stats.dayLines.map((line) => `d\xEDa ${line.day} en ${line.mean}`).join(", ");
  const below = stats.red === 0 ? "Ninguna nota queda por debajo de 50." : `${stats.red} quedan por debajo de 50.`;
  return `Promedio ${stats.mean} en ${stats.scoreCount} notas. ${stats.green} en verde, desde 80. ${stats.yellow} en amarillo, desde 50. ${below} Por d\xEDa: ${days}.`;
}
function eliasManner() {
  return [
    {
      title: "Lectura",
      text: "Localizar el dato expl\xEDcito va en verde. Cuando falla, cambia ese dato por otro parecido: un \xE1ngel en el lugar del rostro de Mois\xE9s, o el tabern\xE1culo en el lugar de los muebles de Bezaleel. Ese es el criterio de tercer grado, y es el que hay que seguir practicando."
    },
    {
      title: "Lenguaje",
      text: "Es la franja m\xE1s atr\xE1s de lo que el texto ya le pidi\xF3. El promedio no llega a 80 y el d\xEDa 40 queda en 60. Encuentra varios hechos y suelta la frase exacta y la lecci\xF3n: amar al enemigo qued\xF3 en ser amable, y la casa del que oye y hace la puso en el suelo. El p\xE1rrafo tiene inicio, medio y fin, y se le va la idea que cierra el sentido."
    },
    {
      title: "Matem\xE1tica",
      text: "Las tablas, que son la barra de tercer grado, est\xE1n. La divisi\xF3n exacta la comprueba con la multiplicaci\xF3n. Sabe que 1/4 va antes que 1/2 y que es menor; en un \xEDtem dej\xF3 1/4 escrito como 4. La multiplicaci\xF3n que se le corre un d\xEDgito es de tres cifras. La barra del grado pide dos cifras por una: el error es de ejecuci\xF3n en una cuenta m\xE1s grande que esa barra. Figura plana y cuerpo todav\xEDa se le mezclan. Esa distinci\xF3n, a fin de a\xF1o, tiene que estar firme. En la semana 8 no lo est\xE1."
    },
    {
      title: "Ciencias",
      text: "El im\xE1n cumple el criterio de la fuerza: act\xFAa sin tocar, y los polos iguales se empujan. El grupo de alimentos se le cruza, entre l\xE1cteos, harina y calcio. Eso es contenido de estas semanas. El criterio de fin de a\xF1o, que el animal no fabrica su comida, no aparece en estas notas."
    },
    {
      title: "Ingl\xE9s",
      text: "Copia la oraci\xF3n y el orden de las palabras sale. La oraci\xF3n propia se traba en lo mismo: will deja el verbo en la forma base, falta la s de la tercera persona, y faltan to, in y on. Va en la barra de una oraci\xF3n simple, con la misma falla repetida."
    },
    {
      title: "Identidad",
      text: "Esto es del plan, no de la barra internacional. El orden de los hechos ya cuadra. El nombre propio y el a\xF1o, pegados a ese hecho, todav\xEDa no."
    },
    {
      title: "Dibujo",
      text: "Guarda el bulto de la pieza y deja fuera el detalle que no es el contorno: el grosor y la rampa. Al d\xEDa siguiente, cuando tiene que decir el m\xE9todo, la nota sube. Entiende el procedimiento al hablarlo. La mano todav\xEDa no registra cada rasgo."
    },
    {
      title: "La manera",
      text: "Avanza por el dato que se puede se\xF1alar y por el procedimiento que ya ensay\xF3. Ah\xED se le ve capaz. Se le afloja cuando la respuesta correcta no es la primera idea cercana, o cuando hay que guardar un detalle que no es el bulto principal. A los ocho a\xF1os se piensa con lo concreto que se tiene delante, y la segunda condici\xF3n se cae. El calendario lo lleva. La manera es precisa en el procedimiento visible y blanda en la frase y en el matiz. Termina las hojas. Despu\xE9s de un d\xEDa bajo en el dibujo, al siguiente recupera cuando la tarea pasa a palabras."
    },
    {
      title: "Qu\xE9 ense\xF1ar ahora",
      text: "Esta semana toca la frase exacta y la inferencia en lenguaje. En matem\xE1tica, revisar el d\xEDgito de la cuenta larga y nombrar la figura y el cuerpo con el objeto en la mano. En ingl\xE9s, repetir la misma oraci\xF3n hasta que will deje el verbo quieto. En identidad, pegar el nombre y el a\xF1o al hecho que ya ordena."
    },
    {
      title: "Qu\xE9 no se ve aqu\xED",
      text: "Estas notas no dicen nada del sue\xF1o, del movimiento, de la pantalla ni del trato con otros. Esas filas de los criterios quedan sin leer."
    }
  ];
}
function buildProgressProfile(studentKey, scores, input) {
  const stats = buildProgressStats(scores, input);
  const readings = [];
  if (studentKey === ELIAS_STUDENT_KEY && stats.scoreCount > 0) {
    if (scoreSignature(scores) === ELIAS_READ_SIGNATURE) {
      readings.push(...eliasManner());
    } else {
      readings.push({
        title: "Lectura en espera",
        text: `Los n\xFAmeros de arriba son los de ahora. La lectura de la manera se escribi\xF3 el ${PROFILE_READ_ON} sobre los d\xEDas 38 a 40. Esas notas ya no coinciden, as\xED que esa lectura no se muestra.`
      });
    }
  } else if (stats.scoreCount > 0) {
    readings.push({
      title: "Lectura",
      text: "La lectura de la manera de avanzar est\xE1 escrita para El\xEDas. Aqu\xED quedan los n\xFAmeros de este estudiante."
    });
  }
  return {
    calendar: calendarText(stats),
    pace: paceLabel(stats.completed, stats.scheduled),
    numbers: numbersText(stats),
    subjects: stats.subjects,
    readings,
    footnote: "Un criterio que falta se\xF1ala qu\xE9 ense\xF1ar. Esta lectura no es un diagn\xF3stico."
  };
}
export {
  DAYS_PER_WEEK,
  ELIAS_READ_SCORES,
  ELIAS_READ_SIGNATURE,
  ELIAS_STUDENT_KEY,
  PROFILE_READ_ON,
  TOTAL_PLAN_DAYS,
  buildProgressProfile,
  buildProgressStats,
  localIsoDate,
  paceLabel,
  planDayOnOrBefore,
  scoreSignature
};
