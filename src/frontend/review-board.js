import {t, onLanguageChange} from "./i18n.js";

export function createReviewBoard({onChange, onSelect}) {
  const panel = document.querySelector("#review-board");
  const content = panel.querySelector("#board-content");
  const overall = panel.querySelector("#overall-comment");
  const lists = {
    major: panel.querySelector("#major-list"),
    minor: panel.querySelector("#minor-list")
  };
  const submit = document.querySelector("#compose-submit");
  const groups = {major: [], minor: []};
  let nextGroup = 0;
  let visible = false;
  let busy = false;
  let drag = null;
  let dropHint = null;
  let dragPointer = null;
  let scrollFrame = 0;
  let lastScrollTime = 0;

  function newGroup(items, comment = "") {
    return {id: String(++nextGroup), items, comment};
  }

  function payload() {
    const section = kind => groups[kind].map(group => ({
      items: group.items.map(({finding, memo}) => ({finding, memo})),
      comment: group.comment
    }));
    return {overall: overall.value, major: section("major"), minor: section("minor")};
  }

  function findGroup(id) {
    for (const kind of ["major", "minor"]) {
      const index = groups[kind].findIndex(group => group.id === id);
      if (index >= 0) return {kind, index, group: groups[kind][index]};
    }
    return null;
  }

  function clearDropHint() {
    dropHint?.node.classList.remove(dropHint.className);
    dropHint = null;
  }

  function showDropHint(node, className) {
    if (dropHint?.node === node && dropHint.className === className) return;
    clearDropHint();
    node.classList.add(className);
    dropHint = {node, className};
  }

  function finishDrag() {
    stopAutoScroll();
    drag?.element.classList.remove("dragging");
    drag = null;
    clearDropHint();
  }

  function stopAutoScroll() {
    if (scrollFrame) cancelAnimationFrame(scrollFrame);
    scrollFrame = 0;
    lastScrollTime = 0;
    dragPointer = null;
  }

  // Native drag scrolling is inconsistent for nested overflow containers,
  // especially while a card is held just above/below the scrollable area.
  function edgeSpeed() {
    if (!drag || busy || !dragPointer || content.hidden) return 0;
    const rect = content.getBoundingClientRect();
    const {x, y} = dragPointer;
    if (x < rect.left - 12 || x > rect.right + 12) return 0;
    const edge = Math.min(64, rect.height / 3);
    if (!edge) return 0;
    const maximum = content.scrollHeight - content.clientHeight;
    if (maximum <= 0) return 0;
    const velocity = distance => {
      const strength = Math.min(1, Math.max(0, distance / edge));
      return strength ? 70 + 680 * strength * strength : 0;
    };
    if (content.scrollTop > 0 && y < rect.top + edge) {
      return -velocity(rect.top + edge - y);
    }
    if (content.scrollTop < maximum - 1 && y > rect.bottom - edge) {
      return velocity(y - (rect.bottom - edge));
    }
    return 0;
  }

  function updateScrolledHint() {
    if (!dragPointer) return;
    const {x, y} = dragPointer;
    const node = document.elementFromPoint(x, y);
    const kind = ["major", "minor"].find(key => node && lists[key].contains(node));
    if (!kind) return clearDropHint();
    const target = dropTarget({target: node, clientY: y}, kind);
    showDropHint(target.node, target.className);
  }

  function autoScroll(now) {
    scrollFrame = 0;
    const speed = edgeSpeed();
    if (!speed) {
      lastScrollTime = 0;
      return;
    }
    const elapsed = lastScrollTime ? Math.min(40, now - lastScrollTime) : 16;
    lastScrollTime = now;
    const before = content.scrollTop;
    content.scrollTop += speed * elapsed / 1000;
    if (content.scrollTop !== before) updateScrolledHint();
    if (edgeSpeed()) scrollFrame = requestAnimationFrame(autoScroll);
    else lastScrollTime = 0;
  }

  // Track the pointer across the whole window, not only inside the lists.
  // This lets users hold a card over the toolbar or footer to scroll.
  function trackDragPointer(event) {
    if (!drag || busy) return;
    dragPointer = {x: event.clientX, y: event.clientY};
    if (edgeSpeed()) {
      if (!scrollFrame) scrollFrame = requestAnimationFrame(autoScroll);
    } else {
      if (scrollFrame) cancelAnimationFrame(scrollFrame);
      scrollFrame = 0;
      lastScrollTime = 0;
    }
  }
  document.addEventListener("dragenter", trackDragPointer, true);
  document.addEventListener("dragover", trackDragPointer, true);
  document.addEventListener("dragleave", event => {
    if (drag && !event.relatedTarget && (event.target === document.documentElement ||
        event.clientX < 0 || event.clientY < 0 || event.clientX >= innerWidth || event.clientY >= innerHeight)) {
      stopAutoScroll();
      clearDropHint();
    }
  }, true);
  window.addEventListener("blur", stopAutoScroll);

  function startDrag(event, group, item, element) {
    if (busy) {
      event.preventDefault();
      return;
    }
    finishDrag();
    drag = {groupId: group.id, itemId: item?.id, element};
    event.stopPropagation();
    event.dataTransfer.setData("text/plain", "review-card");
    event.dataTransfer.effectAllowed = "move";
    element.classList.add("dragging");
  }

  function mergeComments(first, second) {
    return [first, second].filter(comment => comment.trim()).join("\n\n");
  }

  // Removing an item from a stack leaves that stack's comment with its
  // remaining members. Moving an entire stack carries its comment with it.
  function takeGroup(source) {
    const {group, kind, index} = findGroup(source.groupId);
    if (source.itemId && group.items.length > 1) {
      const itemIndex = group.items.findIndex(item => item.id === source.itemId);
      return newGroup(group.items.splice(itemIndex, 1));
    }
    return groups[kind].splice(index, 1)[0];
  }

  function move(source, target, keyboard = false) {
    if (busy) return;
    const from = findGroup(source.groupId);
    if (!from || (source.itemId && !from.group.items.some(item => item.id === source.itemId))) return;
    const into = target.groupId ? findGroup(target.groupId) : null;
    const sameGroup = into?.group === from.group;
    const partial = source.itemId && from.group.items.length > 1;

    if (sameGroup && (!partial || target.mode === "merge")) return;
    const before = JSON.stringify(payload());
    if (target.mode === "member" && sameGroup && partial) {
      if (target.itemId === source.itemId) return;
      const index = from.group.items.findIndex(item => item.id === source.itemId);
      const [item] = from.group.items.splice(index, 1);
      const other = from.group.items.findIndex(entry => entry.id === target.itemId);
      from.group.items.splice(other + (target.after ? 1 : 0), 0, item);
    } else {
      if (target.groupId && !into) return;
      const moved = takeGroup(source);
      if (target.mode === "merge") {
        into.group.items.push(...moved.items);
        into.group.comment = mergeComments(into.group.comment, moved.comment);
      } else if (into) {
        const location = findGroup(into.group.id);
        groups[location.kind].splice(location.index + (target.mode === "after" ? 1 : 0), 0, moved);
      } else {
        groups[target.kind].push(moved);
      }
    }
    if (before !== JSON.stringify(payload())) {
      const focusId = source.itemId || from.group.items[0]?.id;
      renderLists();
      if (keyboard && focusId) {
        for (const row of content.querySelectorAll("[data-item]")) {
          if (row.dataset.item === focusId) row.focus();
        }
      }
      onChange();
    }
  }

  function dropTarget(event, kind) {
    const node = event.target.closest(".board-unit");
    if (node && lists[kind].contains(node)) {
      const groupId = node.dataset.group;
      const rect = node.getBoundingClientRect();
      const fraction = (event.clientY - rect.top) / rect.height;
      const mode = fraction < .25 ? "before" : fraction > .75 ? "after" : "merge";
      const row = event.target.closest("[data-item]");
      if (mode === "merge" && drag?.groupId === groupId && drag.itemId && row) {
        const rowRect = row.getBoundingClientRect();
        const after = event.clientY > rowRect.top + rowRect.height / 2;
        return {node: row, groupId, mode: "member", itemId: row.dataset.item, after,
          className: after ? "drop-after" : "drop-before"};
      }
      return {node, groupId, mode, className: "drop-" + mode};
    }
    // Padding and gaps between cards are insertion targets too.
    for (const unit of lists[kind].children) {
      if (event.clientY < unit.getBoundingClientRect().top) {
        return {node: unit, groupId: unit.dataset.group, mode: "before", className: "drop-before"};
      }
    }
    return {node: lists[kind], kind, mode: "append", className: "drop-append"};
  }

  function keyboardMove(event, group, item) {
    if (busy || !event.altKey) return;
    const {kind, index} = findGroup(group.id);
    const list = groups[kind];
    const source = {groupId: group.id, itemId: item?.id};
    let target;
    if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
      const destination = event.key === "ArrowLeft" ? "major" : "minor";
      if (destination !== kind) target = {kind: destination, mode: "append"};
    } else if (event.key === "ArrowUp" || event.key === "ArrowDown") {
      const after = event.key === "ArrowDown";
      const direction = after ? 1 : -1;
      if (item && group.items.length > 1) {
        const itemIndex = group.items.findIndex(entry => entry.id === item.id);
        const neighbour = group.items[itemIndex + direction];
        if (neighbour) target = {groupId: group.id, mode: "member", itemId: neighbour.id, after};
      } else if (list[index + direction]) {
        target = {groupId: list[index + direction].id, mode: after ? "after" : "before"};
      }
    } else if (event.key === "Enter") {
      const neighbour = list[index - 1] || list[index + 1];
      if (neighbour) target = {groupId: neighbour.id, mode: "merge"};
    } else if (event.key === "Backspace" && item && group.items.length > 1) {
      target = {groupId: group.id, mode: "after"};
    } else {
      return;
    }
    event.preventDefault();
    if (target) move(source, target, true);
  }

  function dragHandle(group, item) {
    const button = document.createElement("button");
    button.type = "button";
    button.draggable = !busy;
    button.disabled = busy;
    button.className = item ? "board-item" : "board-group-handle";
    // A handle has no visible text when moving a whole stack.
    if (item) {
      button.textContent = item.finding.title;
      button.dataset.item = item.id;
      button.addEventListener("click", () => {
        if (!busy && !drag) onSelect?.(item.id);
      });
    } else {
      button.dataset.i18nLabel = "묶음 이동";
      button.setAttribute("aria-label", t("묶음 이동"));
    }
    localizeHandle(button, Boolean(item));
    button.setAttribute("aria-keyshortcuts", "Alt+ArrowUp Alt+ArrowDown Alt+ArrowLeft Alt+ArrowRight Alt+Enter Alt+Backspace");
    button.addEventListener("dragstart", event => startDrag(event, group, item, button));
    button.addEventListener("dragend", finishDrag);
    button.addEventListener("keydown", event => keyboardMove(event, group, item));
    return button;
  }

  function localizeHandle(button, item) {
    button.title = (item ? t("클릭하여 분석 의견 보기") + " / " : "") +
      t("드래그하여 이동·묶기 / Alt+방향키 이동 / Alt+Enter 묶기 / Alt+Backspace 분리");
  }

  function renderGroup(group) {
    const unit = document.createElement("article");
    unit.className = "board-unit";
    unit.dataset.group = group.id;
    if (group.items.length > 1) {
      unit.classList.add("grouped");
      unit.append(dragHandle(group));
    }
    for (const item of group.items) unit.append(dragHandle(group, item));
    if (group.items.length > 1 || group.comment) {
      const note = document.createElement("textarea");
      note.className = "board-group-comment";
      note.rows = 2;
      note.dataset.i18nPlaceholder = note.dataset.i18nLabel = "묶음 메모";
      note.placeholder = t("묶음 메모");
      note.setAttribute("aria-label", t("묶음 메모"));
      note.value = group.comment;
      note.disabled = busy;
      note.addEventListener("input", () => {
        if (group.comment === note.value) return;
        group.comment = note.value;
        onChange();
      });
      unit.append(note);
    }
    return unit;
  }

  function renderLists() {
    finishDrag();
    for (const kind of ["major", "minor"]) {
      lists[kind].replaceChildren(...groups[kind].map(renderGroup));
    }
  }

  for (const kind of ["major", "minor"]) {
    const list = lists[kind];
    list.classList.add("board-list");
    list.addEventListener("dragover", event => {
      if (!drag || busy) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = "move";
      const target = dropTarget(event, kind);
      showDropHint(target.node, target.className);
    });
    list.addEventListener("dragleave", event => {
      if (!list.contains(event.relatedTarget)) clearDropHint();
    });
    list.addEventListener("drop", event => {
      if (!drag || busy) return;
      event.preventDefault();
      const source = drag;
      const target = dropTarget(event, kind);
      finishDrag();
      move(source, target);
    });
  }

  overall.addEventListener("input", () => onChange());

  function setBusy(value) {
    busy = Boolean(value);
    if (busy) finishDrag();
    overall.disabled = busy;
    content.setAttribute("aria-busy", String(busy));
    for (const el of content.querySelectorAll(".board-item, .board-group-handle, .board-group-comment")) {
      el.disabled = busy;
      if (el instanceof HTMLButtonElement) el.draggable = !busy;
    }
    if (busy) submit.disabled = true;
  }

  function reset() {
    const hadContent = overall.value !== "" || groups.major.length !== 0 || groups.minor.length !== 0;
    groups.major = [];
    groups.minor = [];
    overall.value = "";
    nextGroup = 0;
    visible = false;
    panel.hidden = true;
    content.hidden = true;
    panel.parentElement.classList.remove("with-board");
    submit.disabled = true;
    setBusy(false);
    renderLists();
    if (hadContent) onChange();
  }

  function show() {
    visible = true;
    panel.hidden = false;
    content.hidden = false;
    panel.parentElement.classList.add("with-board");
  }

  function update(accepted) {
    if (!visible) return;
    const incoming = new Map(accepted.map(item => [item.id, item]));
    let changed = false;
    let layoutChanged = false;
    for (const kind of ["major", "minor"]) {
      for (const group of groups[kind]) {
        const retained = [];
        for (const item of group.items) {
          const next = incoming.get(item.id);
          if (!next) {
            layoutChanged = changed = true;
            continue;
          }
          incoming.delete(item.id);
          if (next.finding.title !== item.finding.title) layoutChanged = true;
          if (next.memo !== item.memo || (next.finding !== item.finding &&
              JSON.stringify(next.finding) !== JSON.stringify(item.finding))) changed = true;
          item.finding = next.finding;
          item.memo = next.memo;
          retained.push(item);
        }
        group.items = retained;
      }
      groups[kind] = groups[kind].filter(group => group.items.length);
    }
    for (const item of incoming.values()) {
      groups.minor.push(newGroup([{...item}]));
      changed = layoutChanged = true;
    }
    if (layoutChanged) renderLists();
    if (changed) onChange();
  }

  reset();
  onLanguageChange(() => {
    for (const button of content.querySelectorAll(".board-item,.board-group-handle")) localizeHandle(button, button.classList.contains("board-item"));
  });
  return {reset, show, update, payload, setBusy};
}
