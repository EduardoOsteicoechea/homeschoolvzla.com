import { initCompareRail } from "./compare-rail.js?v=4";
import { initComparisonLoad } from "./eoschool-comparison-load.js?v=4";

try {
  initCompareRail();
} catch {
  /* la lista de la materia sigue cargando aunque el riel falle */
}
initComparisonLoad();
