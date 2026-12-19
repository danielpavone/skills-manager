import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const script = readFileSync(new URL("../docs/demo.js", import.meta.url), "utf8");
const markup = readFileSync(new URL("../docs/index.html", import.meta.url), "utf8");

class FakeControl extends EventTarget {
  hidden = false;
  textContent = "";
  focused = false;
  children = new Map();
  onReset = null;
  focus() {
    this.focused = true;
  }
  reset() {
    if (this.onReset) this.onReset();
  }
  /** @param {string} selector */
  querySelector(selector) {
    return this.children.get(selector) ?? null;
  }
}

class FakeSkill {
  nextElementSibling = new FakeControl();
  focused = false;
  /** @param {string} name @param {boolean} installed @param {boolean} [defaultChecked] */
  constructor(name, installed, defaultChecked = true) {
    this.defaultChecked = defaultChecked;
    this.checked = defaultChecked;
    this.installed = installed;
    this.nextSibling = { textContent: name };
  }
  focus() {
    this.focused = true;
  }
  /** @param {string} attribute @returns {boolean} */
  hasAttribute(attribute) {
    return attribute === "data-installed" && this.installed;
  }
}

class FakeSelection {
  selectedNode = null;
  /** @param {unknown} node */
  selectAllChildren(node) {
    this.selectedNode = node;
  }
}

class FakePage {
  skills = [new FakeSkill("code-review", true, true), new FakeSkill("api-design", false, true)];
  selection = new FakeSelection();
  controls = new Map(Array.from(markup.matchAll(/id="([^"]+)"/g), ([, id]) => [id, new FakeControl()]));
  constructor() {
    const sandbox = this.getElementById("sandbox");
    sandbox.children.set("input", this.skills[0]);
    sandbox.onReset = () => {
      for (const skill of this.skills) skill.checked = skill.defaultChecked;
    };
    const clipboardCaption = new FakeControl();
    this.getElementById("clipboard").children.set("span", clipboardCaption);
  }
  /** @param {string} selector @returns {FakeSkill[]} */
  querySelectorAll(selector) {
    assert.equal(selector, "#choices input");
    return this.skills;
  }
  /** @param {string} id @returns {FakeControl} */
  getElementById(id) {
    const control = this.controls.get(id);
    assert.ok(control, `Expected element #${id}`);
    return control;
  }
  getSelection() {
    return this.selection;
  }
  /** @param {string} id @param {string} [event] */
  trigger(id, event = "click") {
    this.getElementById(id).dispatchEvent(new Event(event));
  }
}

class FakeClipboard {
  command = "";
  shouldFail = false;
  /** @param {string} text @returns {Promise<void>} */
  async writeText(text) {
    if (this.shouldFail) throw new Error("clipboard denied");
    this.command = text;
  }
}

test("reviews additions and removals, returns, confirms and restarts", () => {
  const document = new FakePage();
  runInNewContext(script, { document, navigator: { clipboard: new FakeClipboard() } });
  assert.equal(document.getElementById("total").textContent, "Selecionadas 2");
  document.skills[0].checked = false;
  document.trigger("sandbox", "change");
  assert.equal(document.skills[0].nextElementSibling.textContent, "remover");
  document.trigger("sandbox", "submit");
  assert.match(document.getElementById("report").textContent, /− code-review\n\+ api-design/);
  document.trigger("back");
  assert.equal(document.getElementById("choices").hidden, false);
  document.trigger("sandbox", "submit");
  document.trigger("sandbox", "submit");
  assert.match(document.getElementById("report").textContent, /Simulação concluída/);
  document.trigger("sandbox", "submit");
  assert.equal(document.getElementById("report").hidden, true);
  assert.equal(document.skills[0].checked, true);
  assert.equal(document.skills[0].focused, true);
});

test("resets selections and restores initial state via #reset", () => {
  const document = new FakePage();
  runInNewContext(script, { document, navigator: { clipboard: new FakeClipboard() } });
  document.skills[0].checked = false;
  document.skills[1].checked = false;
  document.trigger("sandbox", "change");
  assert.equal(document.getElementById("total").textContent, "Selecionadas 0");
  document.trigger("reset");
  assert.equal(document.skills[0].checked, true);
  assert.equal(document.skills[1].checked, true);
  assert.equal(document.getElementById("total").textContent, "Selecionadas 2");
});

test("copies the README installer as one line and updates caption", async () => {
  const document = new FakePage();
  const clipboard = new FakeClipboard();
  const readme = readFileSync(new URL("../README.md", import.meta.url), "utf8");
  const command = markup.match(/<code id="install"\s*>([^<]+)<\/code/);
  assert.ok(command);
  document.getElementById("install").textContent = command[1];
  runInNewContext(script, { document, navigator: { clipboard } });
  document.trigger("clipboard");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.ok(clipboard.command.startsWith("curl -fsSL "));
  assert.ok(readme.includes(clipboard.command));
  assert.equal(document.getElementById("clipboard").querySelector("span").textContent, "Copiado!");
});

test("falls back to text selection when clipboard writeText rejects", async () => {
  const document = new FakePage();
  const clipboard = new FakeClipboard();
  clipboard.shouldFail = true;
  document.getElementById("install").textContent = "curl -fsSL https://example.com/install.sh | sh";
  runInNewContext(script, { document, navigator: { clipboard } });
  document.trigger("clipboard");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(document.selection.selectedNode, document.getElementById("install"));
  assert.equal(document.getElementById("clipboard").querySelector("span").textContent, "Copie a seleção");
});
