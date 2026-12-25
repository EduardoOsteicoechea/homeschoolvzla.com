import { shellReady, firstStudentKey } from "/js/app.js?v=2";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
import { initStandardsDots } from "/js/lib/standards-dots.js?v=5";
import { initCurriculumDayCollapse } from "/js/lib/eoschool-curriculum-day-collapse.js";
import { initCurriculumDayHeights } from "/js/lib/eoschool-curriculum-day-heights.js";
import { initCurriculumCompareModal } from "/js/lib/eoschool-curriculum-compare-modal.js?v=7";
import { initComparisonLoad } from "/js/lib/eoschool-comparison-load.js?v=14";
import { initCompareRail } from "/js/lib/compare-rail.js?v=15";
import { initCurriculumDayModal } from "/js/lib/eoschool-curriculum-day-modal.js";
import { initCurriculumProgress } from "/js/lib/eoschool-curriculum-progress.js";
import { initCurriculumSubjectCollapse } from "/js/lib/eoschool-curriculum-subject-collapse.js";
import { bindCurriculumTreatModal } from "/js/lib/eoschool-curriculum-treat-modal.js";
import { initCurriculumWeekPrint } from "/js/lib/eoschool-curriculum-week-print.js";
import { initCurriculumWeekCollapse } from "/js/lib/eoschool-curriculum-week-collapse.js";
initStandardsDots();
initCompareRail();
initComparisonLoad();
if (!(await shellReady)) await new Promise(() => {});
function bootCurriculumChrome() {
  const params = new URLSearchParams(location.search);
  const view = params.get("view");
  const preset = document.querySelector("[data-curriculum-progress]")?.dataset.curriculumView;
  const planRadio = document.querySelector("#curriculum-view-plan");
  const standardsRadio = document.querySelector("#curriculum-view-standards");
  const gapsRadio = document.querySelector("#curriculum-view-gaps");
  if (preset === "standards" && standardsRadio) standardsRadio.checked = true;
  else if (preset === "gaps" && gapsRadio) gapsRadio.checked = true;
  else if (preset === "plan" && planRadio) planRadio.checked = true;
  else if (view === "standards" && standardsRadio) standardsRadio.checked = true;
  else if (view === "gaps" && gapsRadio) gapsRadio.checked = true;
  else if (planRadio) planRadio.checked = true;
  const root = document.querySelector("[data-curriculum-progress]");
  if (root && params.get("mode") === "browse") root.dataset.curriculumMode = "browse";
  bindCurriculumTreatModal();
  const mode = root?.dataset.curriculumMode || "study";
  if (mode === "browse") {
    const banner = root?.querySelector("[data-curriculum-student-banner]");
    if (banner) {
      banner.hidden = false;
      banner.textContent = "Modo consulta: sin seguimiento de progreso.";
    }
  } else {
    void initCurriculumProgress(root);
  }
  initCurriculumSubjectCollapse(root);
  initCurriculumWeekCollapse(root);
  initCurriculumDayModal(root);
  initCurriculumCompareModal(root);
  initCompareRail();
  initComparisonLoad();
  initCurriculumDayCollapse(root);
  initCurriculumWeekPrint(root);
  initCurriculumDayHeights(root);
  initStandardsDots();
}
bootCurriculumChrome();
document.addEventListener("astro:page-load", bootCurriculumChrome);
