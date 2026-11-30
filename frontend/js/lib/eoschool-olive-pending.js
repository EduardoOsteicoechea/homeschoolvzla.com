const EVIDENCE_PHOTOS_PER_SUBJECT = 5;
const EVIDENCE_SUBJECTS = [
  { id: "bib", label: "Biblia" },
  { id: "mat", label: "Matem\xE1ticas" },
  { id: "len", label: "Arte de la Comunicaci\xF3n" },
  { id: "cie", label: "Ciencias Naturales" },
  { id: "ide", label: "Ciencias Sociales" }
];
function photosForSubject(files, sectionId) {
  if (!files) return 0;
  const suffix = `:${sectionId}`;
  let count = 0;
  for (const [key, names] of Object.entries(files)) {
    if (key.endsWith(suffix)) count += names?.length ?? 0;
  }
  return count;
}
function olivePendingItems(input) {
  const works = input.semesterWorks ?? [];
  const items = [1, 2].map((semester) => {
    const loaded = works.some((work) => work.semester === semester && work.driveUrl.trim() !== "");
    return {
      label: semester === 1 ? "Trabajo del 1.er semestre" : "Trabajo del 2.\xBA semestre",
      pending: !loaded,
      detail: loaded ? "Enlace cargado en eoschool" : "Pendiente: falta el enlace del PDF"
    };
  });
  for (const subject of EVIDENCE_SUBJECTS) {
    const photos = photosForSubject(input.activityPhotoFiles, subject.id);
    const pending = photos < EVIDENCE_PHOTOS_PER_SUBJECT;
    items.push({
      label: subject.label,
      pending,
      detail: pending ? `Pendiente: ${photos} fotos, hacen falta ${EVIDENCE_PHOTOS_PER_SUBJECT}` : `${photos} fotos, alcanza para el PDF`
    });
  }
  const outingCount = input.outings?.length ?? 0;
  items.push({
    label: "Planilla de salidas",
    pending: outingCount === 0,
    detail: outingCount === 0 ? "Pendiente: no hay filas en eoschool" : `${outingCount} filas cargadas`
  });
  return items;
}
export {
  EVIDENCE_PHOTOS_PER_SUBJECT,
  EVIDENCE_SUBJECTS,
  olivePendingItems,
  photosForSubject
};
