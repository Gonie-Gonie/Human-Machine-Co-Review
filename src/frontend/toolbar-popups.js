// The four toolbar buttons remain usable while a single settings/usage dialog
// is open. A shared overlay and inert workspace retain modal-like interaction
// without putting the dialog above the toolbar in the browser's top layer.
export function createToolbarPopups(beforeOpen) {
  const toolbar = document.querySelector(".toolbar");
  const buttons = toolbar.querySelector(".toolbar-settings");
  const overlay = document.querySelector("#toolbar-popup-overlay");
  const entries = [];
  const watched = new Set();
  const inertBefore = new Map();
  let active;

  function update() {
    for (const entry of entries) entry.button.setAttribute("aria-expanded", String(entry === active));
    overlay.hidden = !active;
    document.body.classList.toggle("toolbar-popup-open", Boolean(active));
    for (const [node, value] of inertBefore) node.inert = value;
    inertBefore.clear();
    if (!active) return;
    for (const node of [...toolbar.children, ...document.body.children]) {
      if (!(node instanceof HTMLElement) || [toolbar, buttons, overlay, active.dialog].includes(node)) continue;
      inertBefore.set(node, node.inert);
      node.inert = true;
    }
  }

  function deactivate(restoreFocus) {
    const previous = active;
    active = undefined;
    update();
    if (restoreFocus && previous && !previous.button.disabled) previous.button.focus({preventScroll: true});
  }

  function closeActive(restoreFocus = true) {
    if (!active) return true;
    // A save/key removal already in progress is not an unsaved edit and must
    // finish before switching views. Each dialog owns its cancellation logic.
    if (!active.close()) return false;
    deactivate(restoreFocus);
    return true;
  }

  function toggle(entry) {
    if (active === entry) return closeActive();
    if (!closeActive(false)) return;
    beforeOpen();
    active = entry;
    update();
    entry.open();
    if (!entry.dialog.open) deactivate(true);
  }

  function register(button, dialog, open, close) {
    const entry = {button, dialog, open, close};
    entries.push(entry);
    button.setAttribute("aria-expanded", "false");
    button.addEventListener("click", () => toggle(entry));
    if (watched.has(dialog)) return;
    watched.add(dialog);
    dialog.addEventListener("close", () => {
      // A close event from a switched settings page can arrive after the same
      // dialog was reopened. Do not tear down the newly-opened page.
      if (active?.dialog === dialog && !dialog.open) deactivate(true);
    });
  }

  // Close on the completed click, not pointerdown: dismissing a popup must not
  // also click or activate the underlying manuscript/review controls.
  overlay.addEventListener("click", () => closeActive());
  toolbar.addEventListener("click", event => {
    if (active && !buttons.contains(event.target)) closeActive();
  });
  document.addEventListener("keydown", event => {
    if (!active || event.key !== "Escape" || event.isComposing) return;
    event.preventDefault();
    closeActive();
  });

  return {register};
}
