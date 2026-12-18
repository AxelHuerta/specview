// Full screen viewer for diagrams: wheel or buttons to zoom, drag to pan.
(function () {
  "use strict";

  const MIN = 0.1;
  const MAX = 12;

  const dialog = document.getElementById("viewer");
  const stage = document.getElementById("viewer-stage");
  const level = document.getElementById("viewer-level");

  let svg = null;
  let width = 0;
  let height = 0;
  let scale = 1;
  let x = 0;
  let y = 0;
  let drag = null;

  // The SVG is resized rather than CSS-scaled so that it stays sharp.
  function draw() {
    svg.style.width = width * scale + "px";
    svg.style.height = height * scale + "px";
    svg.style.transform = `translate(${x}px, ${y}px)`;
    level.textContent = Math.round(scale * 100) + "%";
  }

  function fit() {
    scale = Math.min(MAX, Math.max(MIN, Math.min(stage.clientWidth / width, stage.clientHeight / height) * 0.95));
    x = (stage.clientWidth - width * scale) / 2;
    y = (stage.clientHeight - height * scale) / 2;
    draw();
  }

  // zoom keeps the point (px, py) of the stage in place.
  function zoom(factor, px = stage.clientWidth / 2, py = stage.clientHeight / 2) {
    const next = Math.min(MAX, Math.max(MIN, scale * factor));
    x = px - ((px - x) * next) / scale;
    y = py - ((py - y) * next) / scale;
    scale = next;
    draw();
  }

  function open(source) {
    svg = source.cloneNode(true);
    const box = source.viewBox.baseVal;
    const rect = source.getBoundingClientRect();
    width = (box && box.width) || rect.width;
    height = (box && box.height) || rect.height;
    svg.removeAttribute("width");
    svg.removeAttribute("height");
    svg.style.maxWidth = "none";
    stage.replaceChildren(svg);
    dialog.showModal();
    fit();
  }

  stage.addEventListener(
    "wheel",
    (e) => {
      e.preventDefault();
      const r = stage.getBoundingClientRect();
      zoom(Math.exp(-e.deltaY * (e.deltaMode ? 0.05 : 0.0015)), e.clientX - r.left, e.clientY - r.top);
    },
    { passive: false },
  );
  stage.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    drag = { x: e.clientX - x, y: e.clientY - y };
    stage.setPointerCapture(e.pointerId);
  });
  stage.addEventListener("pointermove", (e) => {
    if (!drag) return;
    x = e.clientX - drag.x;
    y = e.clientY - drag.y;
    draw();
  });
  for (const type of ["pointerup", "pointercancel"]) stage.addEventListener(type, () => (drag = null));

  const actions = { in: () => zoom(1.25), out: () => zoom(0.8), fit, close: () => dialog.close() };
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close(); // click on the backdrop
    else actions[e.target.dataset.action]?.();
  });
  dialog.addEventListener("keydown", (e) => {
    const key = { "+": "in", "=": "in", "-": "out", 0: "fit" }[e.key];
    if (key && !e.ctrlKey && !e.metaKey) actions[key]();
  });
  dialog.addEventListener("close", () => stage.replaceChildren());
  window.addEventListener("hashchange", () => dialog.close());

  window.Viewer = { open };
})();
