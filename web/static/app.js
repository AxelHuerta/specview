// Routing, navigation tree, Kanban board and live reload.
(function () {
  "use strict";

  const { el, render } = window.Render;
  const $ = (id) => document.getElementById(id);
  const main = $("main");
  const panel = $("panel");

  const COLUMNS = [
    ["pending", "Pendiente"],
    ["in_progress", "En Progreso"],
    ["completed", "Completado"],
    ["archived", "Archivado"],
  ];

  async function api(url) {
    const res = await fetch(url);
    const body = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(body.error || "error " + res.status);
    return body;
  }

  // Routes: #/kanban, #/change?id=<path>&file=<rel>, #/doc?path=<p>&anchor=<a>
  function route() {
    const [name, query] = location.hash.replace(/^#\/?/, "").split("?");
    return { name: name || "kanban", params: new URLSearchParams(query) };
  }

  const href = (name, params) => "#/" + name + (params ? "?" + new URLSearchParams(params) : "");

  // ---- Tree -----------------------------------------------------------

  const openDirs = new Set(JSON.parse(localStorage.getItem("specview.open") || '["openspec","docs"]'));
  let treeJSON = "";

  function treeList(nodes) {
    const ul = el("ul");
    for (const node of nodes || []) {
      const li = el("li");
      if (node.dir) {
        const details = el("details");
        details.open = openDirs.has(node.path);
        details.dataset.path = node.path;
        details.addEventListener("toggle", () => {
          openDirs[details.open ? "add" : "delete"](node.path);
          localStorage.setItem("specview.open", JSON.stringify([...openDirs]));
        });
        details.append(el("summary", "", node.name), treeList(node.children));
        li.append(details);
      } else {
        const a = el("a", "file", node.name);
        a.href = href("doc", { path: node.path });
        a.dataset.path = node.path;
        a.title = node.path;
        li.append(a);
      }
      ul.append(li);
    }
    return ul;
  }

  function markActive() {
    const { name, params } = route();
    $("nav-kanban").classList.toggle("active", name !== "doc");
    for (const a of $("tree").querySelectorAll("a.file")) {
      const active = name === "doc" && a.dataset.path === params.get("path");
      a.classList.toggle("active", active);
      if (active) {
        for (let d = a.closest("details"); d; d = d.parentElement.closest("details")) d.open = true;
      }
    }
  }

  async function loadTree() {
    try {
      const tree = await api("/api/tree");
      $("project").textContent = tree.name;
      document.title = tree.name + " · specview";
      const json = JSON.stringify(tree);
      if (json === treeJSON) return;
      treeJSON = json;
      $("tree").replaceChildren(treeList(tree.children));
      markActive();
    } catch (err) {
      treeJSON = "";
      $("tree").replaceChildren(el("div", "error", err.message));
    }
  }

  // ---- Views ----------------------------------------------------------

  // Every navigation or reload takes a new sequence number; slower, older
  // requests are then discarded.
  let sequence = 0;
  let shown = ""; // identifies what the reader shows, to skip no-op renders

  const date = (iso) =>
    new Date(iso).toLocaleString("es", { dateStyle: "medium", timeStyle: "short" });

  function changeCard(change) {
    const a = el("a", "change");
    a.href = href("change", { id: change.path });
    a.append(el("h3", "", change.name));
    const bar = el("div", "progress");
    const fill = el("div", "progress-fill");
    fill.style.width = (change.total ? (100 * change.done) / change.total : 0) + "%";
    bar.append(fill);
    const meta = el("div", "change-meta");
    meta.append(el("span", "count", change.done + "/" + change.total), el("time", "", date(change.modified)));
    a.append(bar, meta);
    if (change.error) a.append(el("div", "error", change.error));
    return a;
  }

  function kanban(board) {
    const view = el("div", "board");
    for (const [status, title] of COLUMNS) {
      const changes = board.changes.filter((c) => c.status === status);
      const column = el("section", "column " + status);
      const head = el("h2", "", title);
      head.append(el("span", "column-count", String(changes.length)));
      column.append(head, ...changes.map(changeCard));
      view.append(column);
    }
    if (board.exists) return view;
    const wrap = el("div");
    wrap.append(el("p", "empty", "Este proyecto no tiene openspec/changes/."), view);
    return wrap;
  }

  // showDoc renders a document, keeping the scroll position on reloads.
  // It reports whether a different document is now shown.
  async function showDoc(seq, path, target, scroller, header) {
    const key = [location.hash, path];
    let doc = null;
    let failure = null;
    try {
      doc = await api("/api/doc?path=" + encodeURIComponent(path));
    } catch (err) {
      failure = err.message;
    }
    if (seq !== sequence) return false;
    const signature = JSON.stringify([...key, doc ? doc.content : failure, header.dataset.key]);
    if (signature === shown) return false;

    const body = doc ? await render(doc.content, path) : el("div", "error", path + ": " + failure);
    if (seq !== sequence) return false;
    const top = scroller.scrollTop;
    const same = shown.startsWith(JSON.stringify(key).slice(0, -1) + ",");
    target.replaceChildren(header, body);
    scroller.scrollTop = same ? top : 0;
    shown = signature;
    return !same;
  }

  async function showChange(seq, board, params) {
    const change = board.changes.find((c) => c.path === params.get("id"));
    panel.hidden = false;
    const header = el("div", "panel-header");
    const close = el("a", "close", "✕");
    close.href = href("kanban");
    close.title = "Cerrar (Esc)";
    header.append(el("h2", "", change ? change.name : "Cambio no encontrado"), close);
    if (!change) {
      shown = "";
      $("panel-body").replaceChildren(header, el("p", "empty", "El cambio se movió o ya no existe."));
      return;
    }
    const wanted = params.get("file");
    const file = change.files.includes(wanted) ? wanted : change.files[0];
    header.append(el("div", "path", change.path));
    const tabs = el("nav", "tabs");
    for (const f of change.files) {
      const a = el("a", f === file ? "active" : "", f);
      a.href = href("change", { id: change.path, file: f });
      tabs.append(a);
    }
    header.append(tabs);
    header.dataset.key = JSON.stringify([change.name, change.files]);
    if (!file) {
      shown = "";
      $("panel-body").replaceChildren(header, el("p", "empty", "Este cambio no tiene archivos Markdown."));
      return;
    }
    await showDoc(seq, change.path + "/" + file, $("panel-body"), panel.querySelector(".panel"), header);
  }

  async function update() {
    const seq = ++sequence;
    const { name, params } = route();
    markActive();
    try {
      if (name === "doc") {
        panel.hidden = true;
        const path = params.get("path") || "";
        const header = el("div", "path", path);
        const fresh = await showDoc(seq, path, main, main, header);
        const anchor = params.get("anchor");
        if (fresh && anchor) scrollToAnchor(main, anchor);
        return;
      }
      const board = await api("/api/kanban");
      if (seq !== sequence) return;
      const json = JSON.stringify(board);
      if (main.dataset.board !== json || !main.querySelector(".board")) {
        main.dataset.board = json;
        main.replaceChildren(kanban(board));
      }
      if (name === "change") await showChange(seq, board, params);
      else {
        panel.hidden = true;
        shown = "";
      }
    } catch (err) {
      if (seq !== sequence) return;
      shown = "";
      panel.hidden = true;
      main.replaceChildren(el("div", "error", err.message));
    }
  }

  function scrollToAnchor(scope, anchor) {
    scope.querySelector("#" + CSS.escape("h-" + anchor.toLowerCase()))?.scrollIntoView();
  }

  document.addEventListener("click", (event) => {
    const a = event.target.closest("a[data-anchor]");
    if (!a) return;
    event.preventDefault(); // the hash is used for routing
    scrollToAnchor(a.closest("article"), decodeURIComponent(a.dataset.anchor));
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !panel.hidden && !document.querySelector("dialog[open]")) location.hash = href("kanban");
  });
  $("backdrop").addEventListener("click", () => (location.hash = href("kanban")));
  window.addEventListener("hashchange", update);

  // ---- Live reload ----------------------------------------------------

  const events = new EventSource("/api/events");
  let connected = false;
  const refresh = () => {
    loadTree();
    update();
  };
  events.addEventListener("change", refresh);
  events.addEventListener("open", () => {
    // After a reconnection some changes may have been missed.
    if (connected) refresh();
    connected = true;
    $("status").className = "online";
    $("status").title = "Recarga en vivo activa";
  });
  events.addEventListener("error", () => {
    $("status").className = "offline";
    $("status").title = "Sin conexión con specview";
  });

  refresh();
})();
