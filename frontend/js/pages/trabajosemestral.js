import { shellReady } from "/js/app.js?v=2";
if (!(await shellReady)) await new Promise(() => {});
import { mountSheetPreview } from "/js/lib/sheet-preview.js";
import { onAstroPageLoad } from "/js/lib/productGate.js";

onAstroPageLoad("sheet-semester-work", () => mountSheetPreview(document.querySelector("[data-sheet]")));
