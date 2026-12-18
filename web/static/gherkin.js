// Pure Gherkin parser, shared by the browser and the Node tests.
(function (root) {
  "use strict";

  const HEADER = /^(Feature|Rule|Background|Scenario Outline|Scenario Template|Scenario|Example|Examples|Scenarios):\s*(.*)$/;
  const STEP = /^(Given|When|Then|And|But|\*)\s+(.*)$/;

  const splitRow = (line) =>
    line.replace(/^\||\|$/g, "").split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, "|"));

  // parse returns a list of blocks in document order:
  //   {type: "feature"|"rule", title, description: []}
  //   {type: "scenario", kind, title, tags: [], steps: [], examples: [], notes: []}
  // where a step is {keyword, text, table: [][], doc: string|null}.
  function parse(source) {
    const blocks = [];
    let block = null;
    let step = null;
    let table = null; // where "|" rows go
    let tags = [];
    let doc = null; // open docstring

    const scenario = (kind, title) => {
      block = { type: "scenario", kind, title, tags, steps: [], examples: [], notes: [] };
      tags = [];
      step = null;
      table = null;
      blocks.push(block);
    };

    for (const raw of source.replace(/\r\n?/g, "\n").split("\n")) {
      const line = raw.trim();
      if (doc) {
        if (line.startsWith(doc.fence)) {
          const text = doc.lines.join("\n");
          if (step) step.doc = text;
          doc = null;
        } else {
          doc.lines.push(raw.startsWith(doc.indent) ? raw.slice(doc.indent.length) : line);
        }
        continue;
      }
      if (!line || line.startsWith("#")) continue;

      const fence = line.match(/^("""|```)/);
      if (fence) {
        doc = { fence: fence[1], indent: raw.slice(0, raw.indexOf(fence[1])), lines: [] };
        continue;
      }
      if (line.startsWith("@")) {
        tags = tags.concat(line.split(/\s+/).filter((t) => t.startsWith("@")));
        continue;
      }

      let m = line.match(HEADER);
      if (m) {
        const [, kind, title] = m;
        if (kind === "Feature" || kind === "Rule") {
          block = { type: kind.toLowerCase(), title, description: [] };
          step = table = null;
          tags = [];
          blocks.push(block);
        } else if (kind === "Examples" || kind === "Scenarios") {
          if (!block || block.type !== "scenario") scenario("Scenario", "");
          const examples = { title, rows: [] };
          block.examples.push(examples);
          table = examples.rows;
          step = null;
          tags = [];
        } else {
          scenario(kind, title);
        }
        continue;
      }

      if (line.startsWith("|")) {
        if (table) table.push(splitRow(line));
        else if (step) step.table.push(splitRow(line));
        continue;
      }

      m = line.match(STEP);
      if (m && !(block && block.type !== "scenario" && m[1] === "*")) {
        if (!block || block.type !== "scenario") scenario("Scenario", "");
        step = { keyword: m[1], text: m[2], table: [], doc: null };
        table = null;
        block.steps.push(step);
        continue;
      }

      // Free text: a description, or something we do not understand. Keep it.
      if (!block) scenario("Scenario", "");
      (block.type === "scenario" ? block.notes : block.description).push(line);
    }
    if (doc && step) step.doc = doc.lines.join("\n");
    return blocks;
  }

  const api = { parse };
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.Gherkin = api;
})(this);
