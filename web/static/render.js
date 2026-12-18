// Turns Markdown into the styled DOM of the reader.
(function () {
  "use strict";

  const el = (tag, className, text) => {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text != null) node.textContent = text;
    return node;
  };

  mermaid.initialize({
    startOnLoad: false,
    securityLevel: "strict",
    theme: "base",
    fontFamily: "system-ui, sans-serif",
    themeVariables: {
      darkMode: true,
      background: "#1e1e2e",
      primaryColor: "#313244",
      primaryTextColor: "#cdd6f4",
      primaryBorderColor: "#cba6f7",
      secondaryColor: "#45475a",
      secondaryTextColor: "#cdd6f4",
      secondaryBorderColor: "#89b4fa",
      tertiaryColor: "#181825",
      tertiaryTextColor: "#cdd6f4",
      tertiaryBorderColor: "#45475a",
      lineColor: "#a6adc8",
      textColor: "#cdd6f4",
      mainBkg: "#313244",
      nodeBorder: "#cba6f7",
      clusterBkg: "#181825",
      clusterBorder: "#45475a",
      edgeLabelBackground: "#181825",
      actorBkg: "#313244",
      actorBorder: "#cba6f7",
      actorTextColor: "#cdd6f4",
      signalColor: "#a6adc8",
      signalTextColor: "#cdd6f4",
      labelBoxBkgColor: "#313244",
      labelBoxBorderColor: "#45475a",
      noteBkgColor: "#45475a",
      noteTextColor: "#cdd6f4",
      noteBorderColor: "#fab387",
    },
  });

  // ---- Scenario cards -------------------------------------------------

  const KIND = { given: "given", when: "when", then: "then", and: "and", but: "and", "*": "and" };

  function card(kind, title, tags) {
    const box = el("section", "scenario");
    const head = el("header", "scenario-head");
    head.append(el("span", "scenario-label", kind.toUpperCase()));
    const name = el("span", "scenario-title", title);
    head.append(name);
    for (const tag of tags || []) head.append(el("span", "tag", tag));
    box.append(head);
    return { box, name };
  }

  function stepRow(keyword, content) {
    const row = el("div", "step");
    const cell = el("div", "step-keyword");
    if (keyword) {
      cell.append(el("span", "badge " + (KIND[keyword.toLowerCase()] || "and"), keyword.toUpperCase()));
    }
    const text = el("div", "step-text");
    text.append(content);
    row.append(cell, text);
    return row;
  }

  // inline renders the `code` spans of a plain Gherkin line.
  function inline(text) {
    const frag = document.createDocumentFragment();
    text.split(/`([^`]+)`/).forEach((part, i) => {
      if (part) frag.append(i % 2 ? el("code", "", part) : part);
    });
    return frag;
  }

  function dataTable(rows) {
    const table = el("table");
    rows.forEach((cells, i) => {
      const tr = el("tr");
      for (const c of cells) tr.append(el(i ? "td" : "th", "", c));
      table.append(tr);
    });
    return table;
  }

  function gherkin(source) {
    const out = el("div", "gherkin");
    for (const block of Gherkin.parse(source)) {
      if (block.type !== "scenario") {
        const head = el("div", "feature " + block.type);
        head.append(el("span", "feature-label", block.type.toUpperCase()), el("span", "", block.title));
        for (const line of block.description) head.append(el("p", "feature-text", line));
        out.append(head);
        continue;
      }
      const { box } = card(block.kind, block.title, block.tags);
      for (const note of block.notes) box.append(el("p", "scenario-note", note));
      for (const step of block.steps) {
        const content = el("div");
        content.append(inline(step.text));
        if (step.table.length) content.append(dataTable(step.table));
        if (step.doc != null) content.append(el("pre", "", step.doc));
        box.append(stepRow(step.keyword, content));
      }
      for (const ex of block.examples) {
        box.append(el("div", "examples-title", ("EXAMPLES " + ex.title).trim()));
        box.append(dataTable(ex.rows));
      }
      out.append(box);
    }
    return out;
  }

  // keywordIn recognises a step keyword at the start of a Markdown node:
  // bold ("**WHEN** x") or plain ("WHEN x", "Given x").
  function keywordIn(node) {
    if (!node) return null;
    if (node.nodeName === "STRONG") {
      const m = node.textContent.trim().match(/^(given|when|then|and|but):?$/i);
      return m ? { keyword: m[1], strip: () => node.remove() } : null;
    }
    if (node.nodeType === Node.TEXT_NODE) {
      const m = node.data.match(/^\s*(GIVEN|WHEN|THEN|AND|BUT|Given|When|Then|And|But)\b:?\s*/);
      return m ? { keyword: m[1], strip: () => (node.data = node.data.slice(m[0].length)) } : null;
    }
    return null;
  }

  function firstMeaningful(parent) {
    return [...parent.childNodes].find((n) => n.nodeType !== Node.TEXT_NODE || n.data.trim());
  }

  function listRows(list) {
    const items = [...list.children];
    const parsed = items.map((li) => {
      // Loose lists wrap each item in a paragraph.
      const first = firstMeaningful(li);
      const holder = first && first.nodeName === "P" ? first : li;
      return { li, holder, found: keywordIn(firstMeaningful(holder)) };
    });
    if (!parsed.some((p) => p.found)) return null;
    return parsed.map(({ li, found }) => {
      if (found) found.strip();
      const content = el("div");
      content.append(...li.childNodes);
      return stepRow(found && found.keyword, content);
    });
  }

  // paragraphRows handles "**WHEN** a\n**THEN** b" written without a list.
  function paragraphRows(p) {
    if (!keywordIn(firstMeaningful(p))) return null;
    const rows = [];
    let content = null;
    for (const node of [...p.childNodes]) {
      const startsLine =
        node.nodeName === "STRONG" || !node.previousSibling || node.previousSibling.nodeName === "BR";
      const found = !content || startsLine ? keywordIn(node) : null;
      if (found) {
        found.strip();
        content = el("div");
        rows.push(stepRow(found.keyword, content));
        if (!node.parentNode) continue;
      }
      if (content && node.nodeName !== "BR") content.append(node);
    }
    return rows;
  }

  // openSpecScenarios wraps every "#### Scenario:" section in a card.
  function openSpecScenarios(root) {
    for (const heading of [...root.querySelectorAll("h1,h2,h3,h4,h5,h6")]) {
      const m = heading.textContent.trim().match(/^Scenario:\s*(.*)$/i);
      if (!m) continue;
      const { box, name } = card("Scenario", "", []);
      name.textContent = m[1];
      box.id = heading.id;
      let node = heading.nextSibling;
      heading.replaceWith(box);
      while (node && !/^(H[1-6]|HR)$/.test(node.nodeName) && !(node.classList && node.classList.contains("gherkin"))) {
        const next = node.nextSibling;
        let rows = null;
        if (node.nodeName === "UL" || node.nodeName === "OL") rows = listRows(node);
        else if (node.nodeName === "P") rows = paragraphRows(node);
        if (rows) {
          box.append(...rows);
          node.remove();
        } else {
          box.append(node);
        }
        node = next;
      }
    }
  }

  // ---- OpenSpec deltas ------------------------------------------------

  function deltaChips(root) {
    let delta = null;
    const chip = (kind) => el("span", "chip " + kind.toLowerCase(), kind);
    for (const h of root.querySelectorAll("h1,h2,h3")) {
      const text = h.textContent.trim();
      const section = text.match(/^(ADDED|MODIFIED|REMOVED|RENAMED)\s+Requirements$/i);
      if (section) {
        delta = section[1].toUpperCase();
        h.append(" ", chip(delta));
      } else if (h.tagName !== "H3") {
        delta = null;
      } else if (delta && /^Requirement:/i.test(text)) {
        h.append(" ", chip(delta));
      }
    }
  }

  // ---- Highlighting, links, mermaid -----------------------------------

  function highlightQuotes(root) {
    for (const scope of root.querySelectorAll(".step-text")) {
      const walker = document.createTreeWalker(scope, NodeFilter.SHOW_TEXT);
      const texts = [];
      while (walker.nextNode()) {
        if (!walker.currentNode.parentElement.closest("code,pre,.quoted")) texts.push(walker.currentNode);
      }
      for (const node of texts) {
        const parts = node.data.split(/("[^"\n]*"|“[^”\n]*”)/);
        if (parts.length < 2) continue;
        node.replaceWith(...parts.map((p, i) => (i % 2 ? el("span", "quoted", p) : p)));
      }
    }
  }

  function slug(text) {
    return text.trim().toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, "").replace(/\s/g, "-");
  }

  // resolvePath resolves a link relative to the document; null if external.
  function resolvePath(docPath, href) {
    if (/^[a-z][a-z0-9+.-]*:|^\/\//i.test(href)) return null;
    const base = "http://x/" + docPath.split("/").map(encodeURIComponent).join("/");
    const url = new URL(href, base);
    try {
      return { path: decodeURIComponent(url.pathname.slice(1)), anchor: decodeURIComponent(url.hash.slice(1)) };
    } catch {
      return null;
    }
  }

  function links(root, docPath) {
    for (const a of root.querySelectorAll("a[href]")) {
      const href = a.getAttribute("href");
      if (href.startsWith("#")) {
        a.dataset.anchor = href.slice(1);
        continue;
      }
      const target = resolvePath(docPath, href);
      if (!target) {
        a.target = "_blank";
        a.rel = "noopener noreferrer";
      } else if (/\.md$/i.test(target.path)) {
        a.href = "#/doc?path=" + encodeURIComponent(target.path) +
          (target.anchor ? "&anchor=" + encodeURIComponent(target.anchor) : "");
      } else {
        a.removeAttribute("href");
        a.title = "Solo se pueden abrir archivos Markdown";
      }
    }
    for (const img of root.querySelectorAll("img[src]")) {
      const target = resolvePath(docPath, img.getAttribute("src"));
      if (target) img.src = "/api/raw?path=" + encodeURIComponent(target.path);
    }
  }

  let diagramId = 0;
  const svgCache = new Map(); // avoids flicker on live reload

  async function diagrams(root) {
    for (const code of root.querySelectorAll("pre > code.language-mermaid")) {
      const source = code.textContent;
      const figure = el("figure", "mermaid-diagram");
      try {
        let svg = svgCache.get(source);
        if (!svg) {
          ({ svg } = await mermaid.render("mermaid-" + ++diagramId, source));
          svgCache.set(source, svg);
          if (svgCache.size > 100) svgCache.delete(svgCache.keys().next().value);
        }
        figure.innerHTML = svg; // sanitised by mermaid in strict mode
        const expand = el("button", "expand", "⤢ Ampliar");
        expand.type = "button";
        figure.append(expand);
        figure.addEventListener("click", () => Viewer.open(figure.querySelector("svg")));
        code.parentElement.replaceWith(figure);
      } catch (err) {
        document.getElementById("dmermaid-" + diagramId)?.remove();
        code.parentElement.before(el("div", "error", "Error en diagrama Mermaid: " + err.message));
      }
    }
  }

  // highlight colours the code blocks that declare a known language.
  function highlight(root) {
    for (const code of root.querySelectorAll("pre > code[class]")) {
      const language = code.className.replace(/^language-/, "").toLowerCase();
      if (!hljs.getLanguage(language)) continue;
      // highlight.js escapes the source text.
      code.innerHTML = hljs.highlight(code.textContent, { language, ignoreIllegals: true }).value;
    }
  }

  // render builds the reader content for one Markdown document.
  async function render(markdown, docPath) {
    const out = el("article", "markdown");
    let front = null;
    const body = markdown.replace(/^\uFEFF?---\r?\n([\s\S]*?)\r?\n---(\r?\n|$)/, (_, yaml) => {
      front = yaml;
      return "";
    });
    out.innerHTML = DOMPurify.sanitize(marked.parse(body, { gfm: true, async: false }), {
      FORBID_TAGS: ["style", "form", "button", "textarea", "select"],
      FORBID_ATTR: ["style", "id"], // classes are filtered below
    });
    if (front != null) out.prepend(el("pre", "frontmatter", front));

    // Only the language classes generated by marked may survive, so that a
    // document cannot impersonate the interface.
    for (const node of out.querySelectorAll("[class]")) {
      if (!(node.tagName === "CODE" && /^language-\S+$/.test(node.className))) node.removeAttribute("class");
    }
    for (const input of out.querySelectorAll("input")) {
      if (input.type !== "checkbox") input.remove();
      else input.closest("li")?.classList.add("task", ...(input.checked ? ["done"] : []));
    }

    const seen = new Map();
    for (const h of out.querySelectorAll("h1,h2,h3,h4,h5,h6")) {
      const base = slug(h.textContent);
      const n = seen.get(base) || 0;
      seen.set(base, n + 1);
      h.id = "h-" + base + (n ? "-" + n : "");
    }

    links(out, docPath);
    for (const code of out.querySelectorAll("pre > code")) {
      if (/^language-(gherkin|feature|cucumber)$/i.test(code.className)) {
        code.parentElement.replaceWith(gherkin(code.textContent));
      }
    }
    highlight(out);
    deltaChips(out);
    openSpecScenarios(out);
    highlightQuotes(out);
    await diagrams(out);
    return out;
  }

  window.Render = { render, el };
})();
