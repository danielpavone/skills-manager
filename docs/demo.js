// @ts-check
/** @typedef {"list"|"review"|"done"} Phase */
/** @param {Document} page @param {string} id @returns {HTMLElement} */
function elementById(page, id) {
  const element = page.getElementById(id);
  if (!element) throw new Error(`Elemento ausente, esperado #${id}`);
  return element;
}

/** @param {HTMLInputElement[]} skills @returns {string[]} */
function pendingChanges(skills) {
  const changes = [];
  for (const skill of skills) {
    const installed = skill.hasAttribute("data-installed");
    const pending = skill.checked !== installed;
    const action = skill.checked ? "instalar" : "remover";
    const label = skill.nextElementSibling;
    if (!label) continue;
    label.textContent = pending ? action : installed ? "instalada" : "disponível";
    if (pending) changes.push((skill.checked ? "+ " : "− ") + skill.nextSibling?.textContent?.trim());
  }
  return changes;
}

/** @param {Document} page @param {Phase} phase @returns {void} */
function showPhase(page, phase) {
  /** @type {HTMLInputElement[]} */
  const skills = Array.from(page.querySelectorAll("#choices input"));
  const changes = pendingChanges(skills);
  const report = elementById(page, "report");
  elementById(page, "choices").hidden = phase !== "list";
  elementById(page, "back").hidden = phase !== "review";
  report.hidden = phase === "list";
  elementById(page, "total").textContent =
    phase === "list" ? "Selecionadas " + skills.filter((skill) => skill.checked).length : "";
  const title = phase === "done" ? "✓ Simulação concluída" : "Confirmar alterações";
  report.textContent = title + "\n\n" + (changes.join("\n") || "Nenhuma mudança necessária.");
  elementById(page, "advance").textContent = { list: "Revisar →", review: "Confirmar →", done: "Recomeçar ↻" }[
    phase
  ];
}

/** @param {Document} page @returns {void} */
function restartDemo(page) {
  const form = /** @type {HTMLFormElement} */ (elementById(page, "sandbox"));
  form.reset();
  showPhase(page, "list");
  form.querySelector("input")?.focus();
}

/** @param {Document} page @param {Clipboard} clipboard @returns {Promise<void>} */
async function copyInstall(page, clipboard) {
  const command = elementById(page, "install");
  const caption = elementById(page, "clipboard").querySelector("span");
  if (!caption) return;
  try {
    await clipboard.writeText((command.textContent || "").replace(/\s+/g, " ").trim());
    caption.textContent = "Copiado!";
  } catch {
    page.getSelection()?.selectAllChildren(command);
    caption.textContent = "Copie a seleção";
  }
}

/** @param {Document} page @param {Clipboard} clipboard @returns {void} */
function setupDemo(page, clipboard) {
  const form = elementById(page, "sandbox");
  const back = elementById(page, "back");
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const reviewing = elementById(page, "choices").hidden;
    if (reviewing && back.hidden) return restartDemo(page);
    showPhase(page, reviewing ? "done" : "review");
    elementById(page, "advance").focus();
  });
  form.addEventListener("change", () => showPhase(page, "list"));
  elementById(page, "reset").addEventListener("click", () => restartDemo(page));
  back.addEventListener("click", () => showPhase(page, "list"));
  elementById(page, "clipboard").addEventListener("click", () => copyInstall(page, clipboard));
  showPhase(page, "list");
}
setupDemo(document, navigator.clipboard);
