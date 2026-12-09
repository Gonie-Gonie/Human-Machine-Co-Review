import {t, onLanguageChange} from "./i18n.js";

function iconButton(label, symbol) {
  const button = document.createElement("button");
  button.type = "button";
  button.dataset.i18nTitle = button.dataset.i18nLabel = label;
  button.title = t(label);
  button.setAttribute("aria-label", t(label));
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS(svg.namespaceURI, "use");
  use.setAttribute("href", "#" + symbol);
  svg.append(use);
  button.append(svg);
  return button;
}

// Keep the review as a single plain-text node. The separate marker layer never
// changes the text's offsets, selection, copy behavior, or content sent to AI.
export function createDraftNotes({onChange}) {
  const content = document.querySelector("#draft-content");
  const doc = document.querySelector("#draft-document");
  const text = document.querySelector("#draft-text");
  const layer = document.querySelector("#draft-comment-layer");
  const add = iconButton("메모 추가", "comment-add");
  add.id = "draft-add-note";
  add.setAttribute("aria-keyshortcuts", "Control+Alt+M");
  const popup = document.createElement("div");
  popup.id = "draft-note-popup";
  popup.setAttribute("role", "dialog");
  popup.dataset.i18nLabel = "리뷰 메모";
  popup.setAttribute("aria-label", t("리뷰 메모"));
  add.hidden = popup.hidden = true;
  document.body.append(add, popup);

  let enabled = false, selecting = false, selection, active, nextId = 0;
  let notes = [], geometry = [], frame = 0, hideTimer;
  const markers = new Map();

  function rangeFor(note) {
    const node = text.firstChild;
    if (!node || node.nodeType !== Node.TEXT_NODE || note.end > node.length) return;
    const range = document.createRange();
    range.setStart(node, note.start);
    range.setEnd(node, note.end);
    return range;
  }

  function readSelection() {
    const selected = window.getSelection();
    if (!enabled || !selected || selected.isCollapsed || !selected.rangeCount) return;
    const range = selected.getRangeAt(0);
    if (!text.contains(range.startContainer) || !text.contains(range.endContainer)) return;
    const before = document.createRange();
    before.selectNodeContents(text);
    before.setEnd(range.startContainer, range.startOffset);
    const start = before.toString().length;
    const end = start + range.toString().length;
    const quote = text.textContent.slice(start, end);
    if (!quote.trim()) return;
    return {start, end, quote};
  }

  function anchorFor(note) {
    const marker = markers.get(note.id);
    if (marker) return marker.getBoundingClientRect();
    const rects = rangeFor(note)?.getClientRects();
    return rects?.length ? rects[rects.length - 1] : undefined;
  }

  function visibleRect(rect) {
    const bounds = content.getBoundingClientRect();
    return rect && rect.bottom > Math.max(bounds.top, 0) && rect.top < Math.min(bounds.bottom, innerHeight) &&
      rect.right > Math.max(bounds.left, 0) && rect.left < Math.min(bounds.right, innerWidth);
  }

  function placeFloating(node, rect) {
    const panel = content.getBoundingClientRect();
    const left = Math.max(8, panel.left + 6);
    const right = Math.min(innerWidth - 8, panel.right - 6);
    const top = Math.max(8, panel.top + 6);
    const bottom = Math.min(innerHeight - 8, panel.bottom - 6);
    // Keep the editor/tooltip anchored inside the visible review column when possible.
    const width = node === popup ? Math.min(300, Math.max(180, right - left)) : node.offsetWidth;
    if (node === popup) node.style.width = width + "px";
    const x = Math.max(8, Math.min(Math.max(left, rect.right - node.offsetWidth), innerWidth - node.offsetWidth - 8, right - node.offsetWidth));
    const below = rect.bottom + 6;
    const y = below + node.offsetHeight <= bottom ? below : Math.max(top, rect.top - node.offsetHeight - 6);
    node.style.left = x + "px";
    node.style.top = Math.max(8, Math.min(y, innerHeight - node.offsetHeight - 8)) + "px";
  }

  function updateSelection() {
    if (!enabled || selecting || active?.mode === "edit") {
      add.hidden = true;
      return;
    }
    selection = readSelection();
    const rect = selection && anchorFor(selection);
    add.hidden = !visibleRect(rect);
    if (!add.hidden) placeFloating(add, rect);
  }

  function hidePopup() {
    clearTimeout(hideTimer);
    active = undefined;
    popup.hidden = true;
    popup.replaceChildren();
    for (const marker of markers.values()) marker.classList.remove("active");
  }

  function scheduleHide() {
    clearTimeout(hideTimer);
    if (active?.mode === "view" && !active.pinned) hideTimer = setTimeout(hidePopup, 160);
  }

  function positionPopup() {
    if (!active || popup.hidden) return;
    const rect = anchorFor(active.note);
    if (!rect || (!visibleRect(rect) && !active.pinned)) return hidePopup();
    placeFloating(popup, rect);
  }

  function showViewer(note, pinned = false) {
    if (!enabled || active?.mode === "edit" || (active?.pinned && !pinned)) return;
    clearTimeout(hideTimer);
    if (active?.note.id === note.id && active.mode === "view" && active.pinned === pinned) return;
    hidePopup();
    active = {note, mode: "view", pinned};
    const memo = document.createElement("p");
    memo.textContent = note.memo;
    const actions = document.createElement("div");
    actions.className = "draft-note-actions";
    const edit = iconButton("메모 수정", "edit");
    const remove = iconButton("메모 삭제", "trash");
    edit.addEventListener("click", () => showEditor(note));
    remove.addEventListener("click", () => {
      notes = notes.filter(item => item.id !== note.id);
      hidePopup();
      renderMarks();
      onChange();
    });
    actions.append(edit, remove);
    popup.append(memo, actions);
    popup.hidden = false;
    markers.get(note.id)?.classList.add("active");
    positionPopup();
  }

  function showEditor(note) {
    if (!enabled) return;
    hidePopup();
    add.hidden = true;
    window.getSelection()?.removeAllRanges();
    active = {note, mode: "edit", pinned: true};
    const input = document.createElement("textarea");
    input.rows = 3;
    input.maxLength = 4000;
    input.dataset.i18nPlaceholder = "메모";
    input.dataset.i18nLabel = "선택한 본문 메모";
    input.placeholder = t("메모");
    input.setAttribute("aria-label", t("선택한 본문 메모"));
    input.value = note.memo || "";
    const actions = document.createElement("div");
    actions.className = "draft-note-actions";
    const cancel = iconButton("닫기", "close");
    const save = iconButton("메모 저장", "save");
    save.classList.add("primary");
    save.disabled = !input.value.trim();
    input.addEventListener("input", () => { save.disabled = !input.value.trim(); });
    cancel.addEventListener("click", hidePopup);
    const commit = () => {
      const memo = input.value.trim();
      if (!memo) return;
      if (note.id) note.memo = memo;
      else notes.push({...note, id: ++nextId, memo});
      hidePopup();
      renderMarks();
      onChange();
    };
    save.addEventListener("click", commit);
    input.addEventListener("keydown", event => {
      if (event.ctrlKey && event.key === "Enter") { event.preventDefault(); event.stopPropagation(); commit(); }
    });
    actions.append(cancel, save);
    popup.append(input, actions);
    popup.hidden = false;
    markers.get(note.id)?.classList.add("active");
    positionPopup();
    input.focus({preventScroll: true});
  }

  function renderMarks() {
    doc.classList.toggle("has-notes", Boolean(notes.length));
    layer.replaceChildren();
    markers.clear();
    geometry = [];
    if (!enabled || !notes.length) return;
    const origin = doc.getBoundingClientRect();
    const positions = [];
    const ordered = [...notes].sort((a, b) => a.start - b.start || a.id - b.id);
    for (const [index, note] of ordered.entries()) {
      const range = rangeFor(note);
      const rects = range && [...range.getClientRects()].filter(rect => rect.width > 0 && rect.height > 0);
      if (!rects?.length) continue;
      for (const rect of rects) {
        const box = {x: rect.left - origin.left, y: rect.top - origin.top, w: rect.width, h: rect.height};
        geometry.push({note, ...box});
        const highlight = document.createElement("span");
        highlight.className = "draft-note-highlight";
        highlight.style.left = box.x + "px";
        highlight.style.top = box.y + "px";
        highlight.style.width = box.w + "px";
        highlight.style.height = box.h + "px";
        layer.append(highlight);
      }
      positions.push({note, index, top: rects[rects.length - 1].top - origin.top});
    }
    let nextTop = 0;
    for (const {note, index, top} of positions.sort((a, b) => a.top - b.top)) {
      const marker = document.createElement("button");
      marker.type = "button";
      marker.className = "draft-note-marker";
      marker.textContent = String(index + 1);
      marker.setAttribute("aria-label", t("메모 {count}", {count:index + 1}));
      marker.style.top = Math.max(nextTop, top) + "px";
      nextTop = Math.max(nextTop, top) + 25;
      marker.classList.toggle("active", active?.note.id === note.id);
      marker.addEventListener("pointerenter", () => showViewer(note));
      marker.addEventListener("pointerleave", scheduleHide);
      marker.addEventListener("focus", () => showViewer(note));
      marker.addEventListener("click", () => showViewer(note, true));
      markers.set(note.id, marker);
      layer.append(marker);
    }
    positionPopup();
  }

  function scheduleLayout() {
    if (frame) return;
    frame = requestAnimationFrame(() => { frame = 0; renderMarks(); updateSelection(); positionPopup(); });
  }

  add.addEventListener("pointerdown", event => event.preventDefault());
  add.addEventListener("click", () => { if (selection) showEditor(selection); });
  popup.addEventListener("pointerenter", () => clearTimeout(hideTimer));
  popup.addEventListener("pointerleave", scheduleHide);
  text.addEventListener("pointerdown", () => { selecting = true; add.hidden = true; });
  document.addEventListener("pointerup", () => { selecting = false; updateSelection(); });
  document.addEventListener("selectionchange", updateSelection);
  text.addEventListener("pointermove", event => {
    if (!enabled || selecting || readSelection() || active?.pinned) return;
    const origin = doc.getBoundingClientRect();
    const x = event.clientX - origin.left, y = event.clientY - origin.top;
    const hit = geometry.find(box => x >= box.x && x <= box.x + box.w && y >= box.y && y <= box.y + box.h);
    if (hit) showViewer(hit.note);
    else scheduleHide();
  });
  text.addEventListener("pointerleave", scheduleHide);
  document.addEventListener("pointerdown", event => {
    if (!popup.hidden && !popup.contains(event.target) && !layer.contains(event.target) && !add.contains(event.target)) hidePopup();
  });
  document.addEventListener("keydown", event => {
    if (event.key === "Escape" && !popup.hidden) { hidePopup(); event.preventDefault(); }
    if (enabled && event.ctrlKey && event.altKey && event.key.toLowerCase() === "m") {
      const selected = readSelection();
      if (selected) { event.preventDefault(); showEditor(selected); }
    }
  });
  content.addEventListener("scroll", () => { updateSelection(); positionPopup(); }, {passive: true});
  document.querySelector("#workspace").addEventListener("scroll", () => { updateSelection(); positionPopup(); }, {passive: true});
  new ResizeObserver(scheduleLayout).observe(doc);
  window.addEventListener("resize", scheduleLayout);
  onLanguageChange(() => {
    for (const marker of markers.values()) marker.setAttribute("aria-label", t("메모 {count}", {count:marker.textContent}));
    positionPopup();
  });

  function reset() {
    notes = [];
    nextId = 0;
    selection = undefined;
    add.hidden = true;
    hidePopup();
    renderMarks();
  }
  function setEnabled(value) {
    enabled = Boolean(value);
    if (!enabled) { hidePopup(); add.hidden = true; }
    else scheduleLayout();
  }
  function payload() {
    return [...notes].sort((a, b) => a.start - b.start || a.id - b.id)
      .map(({start, end, quote, memo}) => ({start, end, quote, memo}));
  }
  return {reset, setEnabled, payload};
}
