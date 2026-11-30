function clearWeekHeights(weekDays) {
  const cards = weekDays.querySelectorAll(".eoschool-curriculum__day-card");
  for (const card of cards) {
    card.style.height = "";
    card.style.maxHeight = "";
  }
}
function refreshCurriculumDayHeights(root) {
  if (!root || typeof window === "undefined") return;
  const weeks = root.querySelectorAll(".eoschool-curriculum__week-days");
  for (const week of weeks) clearWeekHeights(week);
}
function initCurriculumDayHeights(root) {
  refreshCurriculumDayHeights(root);
}
export {
  initCurriculumDayHeights,
  refreshCurriculumDayHeights
};
