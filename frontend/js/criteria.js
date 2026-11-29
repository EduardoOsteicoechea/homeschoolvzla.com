async function render() {
  const host = document.querySelector("[data-criteria]");
  if (!host) return;
  const res = await fetch("/data/criteria.json");
  const data = await res.json();
  host.innerHTML = `<div class="grade3-criteria"><p class="lede">Cada línea es algo que un niño de tercer grado muestra con un trabajo.</p>${
    data.groups.map((group) => `<article class="product-dash__card" id="${group.id}"><h2 class="product-dash__card-title">${group.title}</h2><p class="lede">${group.lede}</p><ol class="grade3-criteria__list">${
      group.items.map((item) => `<li id="${item.id}"><p class="item-title">${item.text}</p><p class="grade3-criteria__source">${item.source}</p></li>`).join("")
    }</ol></article>`).join("")
  }</div>`;
}

render();
