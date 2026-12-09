// Searchable enhancement that keeps the native select as the source of truth.
// The popup stays in the select's DOM subtree (including modal dialogs), while
// the Popover API places it above scrollable/overflow-clipped containers.
import {t, onLanguageChange} from "./i18n.js";

const enhanced = new WeakMap();

function fold(value) {
  return String(value || "").normalize("NFKD").replace(/\p{M}/gu, "").toLocaleLowerCase();
}

export function enhanceSearchSelect(select) {
  const existing = enhanced.get(select);
  if (existing) return existing;

  const baseID = select.id || `search-select-${Math.random().toString(36).slice(2)}`;
  const wrapper = document.createElement("div");
  wrapper.className = "search-select";
  if (select.id === "journal") wrapper.classList.add("journal-select");
  select.before(wrapper);
  wrapper.append(select);
  select.hidden = true;
  const trigger = document.createElement("button");
  trigger.type = "button";
  trigger.className = "search-select-trigger";
  trigger.setAttribute("aria-expanded", "false");
  trigger.setAttribute("aria-controls", `${baseID}-popup`);
  trigger.setAttribute("aria-haspopup", "listbox");
  const label = () => select.getAttribute("aria-label") || [...(select.labels || [])].map(item => item.textContent.trim()).join(" ") || t("항목");
  const valueLabel = document.createElement("span");
  valueLabel.className = "search-select-value";
  trigger.append(valueLabel);
  wrapper.append(trigger);

  const popup = document.createElement("div");
  popup.id = `${baseID}-popup`;
  popup.className = "search-select-popup";
  popup.setAttribute("popover", "manual");
  popup.hidden = true;
  const input = document.createElement("input");
  input.type = "search";
  input.className = "search-select-filter";
  input.placeholder = t("검색");
  input.autocomplete = "off";
  input.spellcheck = false;
  input.setAttribute("role", "combobox");
  input.setAttribute("aria-label", t("{label} 검색", {label: label()}));
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-expanded", "true");
  input.setAttribute("aria-controls", `${baseID}-options`);
  const list = document.createElement("div");
  list.id = `${baseID}-options`;
  list.className = "search-select-options";
  list.setAttribute("role", "listbox");
  list.setAttribute("aria-label", label());
  popup.append(input, list);
  wrapper.append(popup);

  let opened = false;
  let rows = [];
  let active = -1;
  let topLayer = false;

  function contains(target) {
    return wrapper.contains(target) || popup.contains(target);
  }

  function position() {
    if (!opened) return;
    const rect = trigger.getBoundingClientRect();
    const viewportWidth = document.documentElement.clientWidth;
    const viewportHeight = document.documentElement.clientHeight;
    if (!rect.width || !rect.height || rect.bottom < 0 || rect.top > viewportHeight ||
        rect.right < 0 || rect.left > viewportWidth) {
      close(false);
      return;
    }
    const minWidth = select.id === "journal" ? 320 : 240;
    const width = Math.min(Math.max(rect.width, minWidth), viewportWidth - 16);
    const below = viewportHeight - rect.bottom - 12;
    const toolbarBottom = wrapper.closest("dialog") && document.body.classList.contains("toolbar-popup-open")
      ? document.querySelector(".toolbar").getBoundingClientRect().bottom : 0;
    const above = rect.top - toolbarBottom - 12;
    const openAbove = below < 245 && above > below;
    popup.style.width = `${width}px`;
    popup.style.left = `${Math.max(8, Math.min(rect.left, viewportWidth - width - 8))}px`;
    popup.style.maxHeight = `${Math.max(72, Math.min(332, openAbove ? above : below))}px`;
    popup.style.top = openAbove ? "auto" : `${rect.bottom + 4}px`;
    popup.style.bottom = openAbove ? `${viewportHeight - rect.top + 4}px` : "auto";
  }

  function setActive(index, scroll = true) {
    if (active >= 0) rows[active]?.element.classList.remove("is-active");
    active = index;
    if (active < 0) {
      input.removeAttribute("aria-activedescendant");
      return;
    }
    const row = rows[active].element;
    row.classList.add("is-active");
    input.setAttribute("aria-activedescendant", row.id);
    if (scroll) {
      const top = row.offsetTop;
      const bottom = top + row.offsetHeight;
      if (top < list.scrollTop) list.scrollTop = top;
      else if (bottom > list.scrollTop + list.clientHeight) list.scrollTop = bottom - list.clientHeight;
    }
  }

  function renderOptions() {
    const query = fold(input.value).trim().split(/\s+/).filter(Boolean);
    rows = [];
    active = -1;
    const fragment = document.createDocumentFragment();
    for (const option of select.options) {
      if (option.hidden || option.disabled || (option.parentElement.tagName === "OPTGROUP" && option.parentElement.disabled)) continue;
      const haystack = fold(`${option.textContent} ${option.value} ${option.dataset.i18n || ""} ${option.dataset.search || ""}`);
      if (!query.every(term => haystack.includes(term))) continue;
      const element = document.createElement("div");
      element.id = `${baseID}-option-${rows.length}`;
      element.className = "search-select-option";
      element.setAttribute("role", "option");
      element.setAttribute("aria-selected", String(option.selected));
      element.textContent = option.textContent;
      const rowIndex = rows.length;
      rows.push({element, value: option.value});
      element.addEventListener("pointermove", () => setActive(rowIndex, false));
      // Keep keyboard focus in the filter while selecting an option with a mouse.
      element.addEventListener("mousedown", event => event.preventDefault());
      element.addEventListener("click", () => choose(rowIndex));
      fragment.append(element);
    }
    if (!rows.length) {
      const message = document.createElement("p");
      message.className = "search-select-empty";
      message.textContent = t("검색 결과 없음");
      fragment.append(message);
    }
    list.replaceChildren(fragment);
    const selectedIndex = rows.findIndex(row => row.value === select.value);
    setActive(selectedIndex >= 0 ? selectedIndex : rows.length ? 0 : -1);
  }

  function refresh() {
    const value = select.selectedOptions[0]?.textContent || t("선택");
    valueLabel.textContent = value;
    trigger.title = value;
    trigger.setAttribute("aria-label", `${label()}: ${value}`);
    input.placeholder = t("검색");
    input.setAttribute("aria-label", t("{label} 검색", {label: label()}));
    list.setAttribute("aria-label", label());
    trigger.disabled = select.matches(":disabled");
    if (opened) {
      if (trigger.disabled) close(false);
      else renderOptions();
    }
  }

  function open() {
    if (opened || trigger.disabled || !select.options.length) return;
    opened = true;
    input.value = "";
    popup.hidden = false;
    if (typeof popup.showPopover === "function") {
      try {
        popup.showPopover();
        topLayer = true;
      } catch { topLayer = false; }
    }
    if (!topLayer) {
      // Older WebViews: fixed overlay at the dialog or document root.
      popup.removeAttribute("popover");
      (wrapper.closest("dialog") || document.body).append(popup);
    }
    trigger.setAttribute("aria-expanded", "true");
    position();
    if (!opened) return;
    renderOptions();
    input.focus({preventScroll: true});
  }

  function close(restoreFocus = false) {
    if (!opened) return;
    opened = false;
    if (topLayer) popup.hidePopover();
    popup.hidden = true;
    trigger.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
    if (restoreFocus && !trigger.disabled && trigger.getClientRects().length) trigger.focus({preventScroll: true});
  }

  function choose(index) {
    const row = rows[index];
    if (!row) return;
    const previous = select.value;
    select.value = row.value;
    close(true);
    refresh();
    if (select.value !== previous) {
      select.dispatchEvent(new Event("input", {bubbles: true}));
      select.dispatchEvent(new Event("change", {bubbles: true}));
    }
  }

  trigger.addEventListener("click", () => opened ? close(true) : open());
  trigger.addEventListener("keydown", event => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      open();
    }
  });
  input.addEventListener("input", renderOptions);
  input.addEventListener("keydown", event => {
    if (event.isComposing || event.keyCode === 229) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close(true);
    } else if (event.key === "Enter") {
      event.preventDefault();
      event.stopPropagation();
      choose(active);
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (rows.length) setActive((active + (event.key === "ArrowDown" ? 1 : -1) + rows.length) % rows.length);
    }
  });
  for (const item of select.labels || []) {
    item.addEventListener("click", event => {
      if (contains(event.target)) return;
      event.preventDefault();
      if (!trigger.disabled) trigger.focus();
    });
  }
  select.addEventListener("change", refresh);
  select.addEventListener("input", refresh);
  new MutationObserver(refresh).observe(select, {childList: true, subtree: true, attributes: true, characterData: true});
  if (select.closest("fieldset")) new MutationObserver(refresh).observe(select.closest("fieldset"), {attributes: true, attributeFilter: ["disabled"]});
  document.addEventListener("pointerdown", event => {
    if (opened && !contains(event.target)) close(false);
  });
  document.addEventListener("focusin", event => {
    if (opened && !contains(event.target)) close(false);
  });
  window.addEventListener("resize", position);
  document.addEventListener("scroll", position, true);
  if (typeof ResizeObserver === "function") new ResizeObserver(position).observe(trigger);
  wrapper.closest("dialog")?.addEventListener("close", () => close(false));
  const controller = {refresh, close, contains, trigger, popup};
  enhanced.set(select, controller);
  onLanguageChange(refresh);
  refresh();
  return controller;
}
