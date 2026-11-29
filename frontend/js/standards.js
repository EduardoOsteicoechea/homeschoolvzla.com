async function render() {
  const host = document.querySelector("[data-standards]");
  if (!host || !window.hs) return;
  if (host.dataset.standards === "gaps") {
    host.innerHTML = '<p class="lede">Las carencias son lo que el programa de Venezuela no pide y sí piden Estados Unidos e Inglaterra. La comparación tema por tema está en Comparación de programas.</p>';
    return;
  }
  const res = await fetch("/data/standards.json");
  const data = await res.json();
  host.innerHTML = data.areas.map((area) => {
    const rows = area.rows.map((row) =>
      `<li class="item-row"><span class="item-title">${row.learning}</span><span class="item-meta">${row.us.code} · ${row.uk.code}</span></li>`
    ).join("");
    return `<article class="product-dash__card"><h2 class="product-dash__card-title">${area.title}</h2><ul class="item-list">${rows}</ul></article>`;
  }).join("");
}

render();
