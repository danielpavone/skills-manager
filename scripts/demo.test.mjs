import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const script = readFileSync(new URL("../docs/demo.js", import.meta.url), "utf8");
const markup = readFileSync(new URL("../docs/index.html", import.meta.url), "utf8");

class FakeControl extends EventTarget {
  hidden = false;
  textContent = "";
  focus() {}
  reset() {}
  querySelector() {
    return this;
  }
}

class FakeSkill {
  nextElementSibling = new FakeControl();
  /** @param {string} name @param {boolean} installed */
  constructor(name, installed) {
    this.checked = true;
    this.installed = installed;
    this.nextSibling = { textContent: name };
  }
  /** @param {string} attribute @returns {boolean} */
  hasAttribute(attribute) {
    return attribute === "data-installed" && this.installed;
  }
}

class FakePage {
  skills = [new FakeSkill("code-review", true), new FakeSkill("api-design", false)];
  controls = new Map(Array.from(markup.matchAll(/id="([^"]+)"/g), ([, id]) => [id, new FakeControl()]));
  /** @returns {FakeSkill[]} */
  querySelectorAll() {
    return this.skills;
  }
  /** @param {string} id @returns {FakeControl} */
  getElementById(id) {
    const control = this.controls.get(id);
    assert.ok(control, `Expected element #${id}`);
    return control;
  }
  /** @param {string} id @param {string} [event] */
  trigger(id, event = "click") {
    this.getElementById(id).dispatchEvent(new Event(event));
  }
}

class FakeClipboard {
  command = "";
  /** @param {string} text @returns {Promise<void>} */
  async writeText(text) {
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
});

test("copies the README installer as one line", () => {
  const document = new FakePage();
  const clipboard = new FakeClipboard();
  const readme = readFileSync(new URL("../README.md", import.meta.url), "utf8");
  const command = markup.match(/<code id="install"\s*>([^<]+)<\/code/);
  assert.ok(command);
  document.getElementById("install").textContent = command[1];
  runInNewContext(script, { document, navigator: { clipboard } });
  document.trigger("clipboard");
  assert.ok(clipboard.command.startsWith("curl -fsSL "));
  assert.ok(readme.includes(clipboard.command));
});
