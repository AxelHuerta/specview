const test = require("node:test");
const assert = require("node:assert");
const { parse } = require("../static/gherkin.js");

test("features, scenarios and steps", () => {
  const blocks = parse(`Feature: A
  Como usuario
  @smoke
  Scenario: uno
    Given x
      | a | b |
      | 1 | 2 |
    When y
      """
      Scenario: not a header
      """
    Then z
    And w

Feature: B
  Scenario Outline: dos
    Given <n>
    Examples:
      | n |
      | 1 |
`);
  assert.deepStrictEqual(blocks.map((b) => b.type), ["feature", "scenario", "feature", "scenario"]);
  const [feature, one, , two] = blocks;
  assert.deepStrictEqual(feature.description, ["Como usuario"]);
  assert.deepStrictEqual(one.tags, ["@smoke"]);
  assert.deepStrictEqual(one.steps.map((s) => s.keyword), ["Given", "When", "Then", "And"]);
  assert.deepStrictEqual(one.steps[0].table, [["a", "b"], ["1", "2"]]);
  assert.strictEqual(one.steps[1].doc, "Scenario: not a header");
  assert.deepStrictEqual(two.examples[0].rows, [["n"], ["1"]]);
});

test("steps without a header and unknown text are kept", () => {
  const [block] = parse("Given a\nsomething else");
  assert.strictEqual(block.steps.length, 1);
  assert.deepStrictEqual(block.notes, ["something else"]);
});
