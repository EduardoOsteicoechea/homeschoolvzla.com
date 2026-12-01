import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { mountSheetPreview } from "/js/lib/sheet-preview.js";
import { onAstroPageLoad } from "/js/lib/productGate.js";

onAstroPageLoad("sheet-semester-work", () => mountSheetPreview(document.querySelector("[data-sheet]")));
