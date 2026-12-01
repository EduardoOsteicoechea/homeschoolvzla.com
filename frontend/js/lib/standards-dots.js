const PROBE = 150;

function visibleRows(compare) {
  const panels = compare.querySelectorAll(".standards-panel");
  let panel = null;
  for (const candidate of panels) {
    if (getComputedStyle(candidate).display !== "none") {
      panel = candidate;
      break;
    }
  }
  if (!panel) return [];
  return [...panel.querySelectorAll(".standards-row")].filter((row) => {
    return getComputedStyle(row).display !== "none" && row.getClientRects().length > 0;
  });
}

function setup(compare) {
  if (compare.dataset.dotsReady === "1") return;
  compare.dataset.dotsReady = "1";
  const rail = document.createElement("div");
  rail.className = "standards-dots";
  const track = document.createElement("div");
  track.className = "standards-dots__track";
  rail.appendChild(track);
  const panel = compare.querySelector(".standards-body");
  if (panel) compare.insertBefore(rail, panel);
  else compare.appendChild(rail);
  let rows = [];

  function rebuild() {
    const next = visibleRows(compare);
    const same = next.length === rows.length && next.every((row, index) => row === rows[index]);
    rows = next;
    rail.hidden = rows.length === 0;
    if (same) return;
    track.replaceChildren();
    track.dataset.shift = "0";
    rows.forEach((row, index) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "standards-dots__dot";
      button.setAttribute("aria-label", `Ítem ${index + 1}`);
      button.addEventListener("click", () => {
        const top = row.getBoundingClientRect().top + window.scrollY - PROBE;
        window.scrollTo({ top: Math.max(0, top), behavior: "smooth" });
      });
      track.appendChild(button);
    });
  }

  function paint() {
    rebuild();
    const dots = track.children;
    if (!dots.length) return;
    let current = 0;
    for (let index = 0; index < rows.length; index += 1) {
      if (rows[index].getBoundingClientRect().top <= PROBE) current = index;
    }
    for (let index = 0; index < dots.length; index += 1) {
      dots[index].classList.toggle("standards-dots__dot--current", index === current);
    }
    const currentDot = dots[current];
    track.style.transform = "none";
    const railHeight = rail.clientHeight;
    const maxShift = Math.max(0, track.offsetHeight - railHeight);
    const dotCenter = currentDot.offsetTop + currentDot.offsetHeight / 2;
    const shift = Math.min(Math.max(0, dotCenter - railHeight / 2), maxShift);
    track.style.transform = `translateY(-${shift}px)`;
  }

  document.addEventListener("change", () => requestAnimationFrame(paint));
  window.addEventListener("scroll", paint, { passive: true });
  window.addEventListener("resize", paint);
  paint();
}

export function initStandardsDots() {
  if (document.body.dataset.page === "comparaciondeprogramas") return;
  document.querySelectorAll(".standards-compare").forEach(setup);
}

if (document.querySelector(".standards-compare")) initStandardsDots();
