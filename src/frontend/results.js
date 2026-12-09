import { createProgress } from "./progress.js";
import {t, onLanguageChange} from "./i18n.js";

function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function localElement(tag, key, className) {
  const node = element(tag, t(key), className);
  node.dataset.i18n = key;
  return node;
}

function localLabel(node, key, title = false) {
  node.dataset.i18nLabel = key;
  node.setAttribute("aria-label", t(key));
  if (title) {
    node.dataset.i18nTitle = key;
    node.title = t(key);
  }
}

function location(ref) {
  const label = id => /^p\d+$/.test(id) ? t("{count}쪽", {count:id.slice(1)}) :
    /^b\d+$/.test(id) ? t("본문 {count}", {count:id.slice(1)}) : id;
  if (!ref.startId || !ref.endId) return t("위치 확인 불가");
  return ref.startId === ref.endId ? label(ref.startId) : label(ref.startId) + " – " + label(ref.endId);
}

function decisionButton(decision, label, symbol) {
  const button = element("button", undefined, "decision-button");
  button.type = "button";
  button.dataset.decision = decision;
  button.title = t(label);
  button.setAttribute("aria-label", t(label));
  button.setAttribute("aria-pressed", "false");
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS(svg.namespaceURI, "use");
  use.setAttribute("href", "#" + symbol);
  svg.append(use);
  button.append(svg);
  return button;
}

// Response text is always inserted as text. Only verified references become jump targets.
export function createResults(container, rail, reader, getPreview, decisionSummary, onAcceptedChange) {
  let active, revision = 0;
  let stream;
  const cards = [];
  function notifyAccepted() {
    onAcceptedChange(cards.filter(card => card.node.dataset.decision === "accept").map(card => ({
      id: card.id, finding: card.finding, memo: card.comment.value
    })));
  }
  function setLocked(locked) {
    for (const card of cards) {
      card.comment.readOnly = locked;
      for (const button of card.node.querySelectorAll(".decision-button")) button.disabled = locked;
    }
  }
  function updateDecisionSummary() {
    const counts = {accept: 0, reject: 0, pending: 0};
    for (const {node} of cards) counts[node.dataset.decision || "pending"]++;
    for (const [key, symbol, label] of [["accept", "✓", "수락"], ["reject", "×", "거절"], ["pending", "보류", "보류"]]) {
      const item = decisionSummary.querySelector(`[data-count="${key}"]`);
      item.textContent = (key === "pending" ? t(symbol) : symbol) + " " + counts[key];
      item.title = t("{label} {count}개", {label:t(label), count:counts[key]});
      item.setAttribute("aria-label", item.title);
    }
  }
  let currentMarkers = [];
  const tooltip = element("div", undefined, "reference-tooltip");
  tooltip.id = "reference-tooltip";
  tooltip.setAttribute("role", "tooltip");
  tooltip.hidden = true;
  document.body.append(tooltip);
  let tooltipTarget;

  function hideTooltip() {
    tooltipTarget?.removeAttribute("aria-describedby");
    tooltipTarget = undefined;
    tooltip.hidden = true;
  }

  function positionTooltip() {
    if (!tooltipTarget || tooltip.hidden) return;
    if (!tooltipTarget.isConnected || !tooltipTarget.matches(":hover,:focus-visible")) {
      hideTooltip();
      return;
    }
    const rect = tooltipTarget.getBoundingClientRect();
    const readerRect = reader.getBoundingClientRect();
    const left = Math.max(8, readerRect.left + 8);
    const right = readerRect.width ? Math.min(rect.left - 10, readerRect.right - 8) : rect.left - 10;
    tooltip.style.maxWidth = Math.min(380, Math.max(80, right - left)) + "px";
    tooltip.style.left = Math.max(left, right - tooltip.offsetWidth) + "px";
    tooltip.style.top = Math.max(8, Math.min(window.innerHeight - tooltip.offsetHeight - 8, rect.top)) + "px";
  }

  function attachTooltip(button, ref) {
    function show() {
      hideTooltip();
      const where = button.getAttribute("aria-disabled") === "true" ? t("원문 위치 확인 불가") : location(ref);
      tooltip.replaceChildren(element("div", where, "reference-tooltip-location"), element("p", ref.relevance));
      tooltipTarget = button;
      button.setAttribute("aria-describedby", tooltip.id);
      tooltip.hidden = false;
      positionTooltip();
    }
    button.addEventListener("pointerenter", show);
    button.addEventListener("pointerleave", () => {
      if (!button.matches(":focus-visible")) hideTooltip();
    });
    button.addEventListener("focus", show);
    button.addEventListener("blur", hideTooltip);
  }

  document.addEventListener("scroll", positionTooltip, true);
  window.addEventListener("resize", positionTooltip);
  document.addEventListener("keydown", event => {
    if (event.key === "Escape") hideTooltip();
  });

  function setLinked(button, linked) {
    button.setAttribute("aria-disabled", String(!linked));
    button.classList.toggle("unlinked", !linked);
  }

  function placeMarkers() {
    const buttons = currentMarkers;
    const height = rail.clientHeight;
    if (!height || !buttons.length) return;
    const radius = Math.min(11, height / 2);
    const end = height - radius;
    const spacing = buttons.length > 1
      ? Math.min(25, (end - radius) / (buttons.length - 1))
      : 25;
    let previous = radius - spacing;
    for (const item of buttons) {
      item.tick = height * Math.max(0.005, Math.min(0.995, item.top));
      item.center = Math.max(radius, item.tick, previous + spacing);
      previous = item.center;
    }
    // Keep labels in bounds and spread nearby anchors without moving their ticks.
    previous = end + spacing;
    for (let i = buttons.length - 1; i >= 0; i--) {
      const item = buttons[i];
      item.center = Math.min(item.center, previous - spacing);
      previous = item.center;
      item.button.style.top = item.center + "px";
      item.button.style.setProperty("--tick-offset", (item.tick - item.center) + "px");
    }
  }

  new ResizeObserver(placeMarkers).observe(rail);

  function drawMarkers(markers) {
    if (tooltipTarget && rail.contains(tooltipTarget)) hideTooltip();
    rail.replaceChildren();
    currentMarkers = [];
    if (!active || reader.hidden) {
      rail.hidden = true;
      return;
    }
    const fragment = document.createDocumentFragment();
    for (const marker of markers) {
      if (!Number.isFinite(marker.top)) continue;
      const ref = active.refs[marker.index];
      if (!ref) continue;
      const button = element("button", String(marker.index + 1), "reference-marker");
      button.type = "button";
      button.setAttribute("aria-label", (marker.index + 1) + ". " + ref.summary + " · " + location(ref));
      attachTooltip(button, ref);
      button.addEventListener("click", () => jump(marker.index));
      fragment.append(button);
      currentMarkers.push({button, top: marker.top, index: marker.index, ref});
    }
    currentMarkers.sort((a, b) => a.top - b.top);
    rail.append(fragment);
    rail.hidden = currentMarkers.length === 0;
    placeMarkers();
    const valid = new Set(markers.map(marker => marker.index));
    for (const [i, entry] of active.links.entries()) {
      setLinked(entry, active.refs[i].resolved && valid.has(i));
    }
  }

  reader.addEventListener("referencepositions", event => {
    if (active) drawMarkers(event.detail);
  });

  async function jump(index) {
    const card = active;
    const preview = getPreview();
    if (!card || !preview || !card.refs[index]?.resolved || reader.hidden) return;
    if (!(await preview.jump(index).catch(() => false)) && card === active) {
      const link = card.links[index];
      if (link) setLinked(link, false);
    }
  }

  async function select(card, jumpTo) {
    const id = ++revision;
    active = card;
    for (const item of cards) {
      const selected = card === item;
      item.node.classList.toggle("selected", selected);
      item.heading.setAttribute("aria-pressed", String(selected));
    }
    rail.hidden = true;
    rail.replaceChildren();
    const preview = getPreview();
    if (!preview || reader.hidden) return;
    const markers = await preview.setReferences(card.refs).catch(() => []);
    if (id !== revision || active !== card) return;
    drawMarkers(markers);
    const first = markers[0]?.index;
    if (jumpTo !== undefined && markers.some(m => m.index === jumpTo)) await jump(jumpTo);
    else if (jumpTo === -1 && first !== undefined) await jump(first);
  }

  function reveal(id) {
    const card = cards.find(item => item.id === id);
    const panel = container.closest("#result");
    if (!card || !panel) return;
    const inset = parseFloat(getComputedStyle(panel).paddingTop) || 0;
    panel.scrollTop += card.node.getBoundingClientRect().top - panel.getBoundingClientRect().top - inset;
    void select(card);
  }

  function renderCard(finding) {
    const node = element("article", undefined, "finding-card");
    const heading = element("button", finding.title, "finding-heading");
    heading.type = "button";
    heading.setAttribute("aria-pressed", "false");
    const header = element("div", undefined, "finding-header");
    const controls = element("div", undefined, "finding-decision");
    controls.setAttribute("role", "group");
    localLabel(controls, "검토 의견 결정");
    const accept = decisionButton("accept", "수락", "accept");
    const reject = decisionButton("reject", "거절", "close");
    controls.append(accept, reject);
    for (const button of [accept, reject]) {
      button.addEventListener("click", event => {
        event.stopPropagation();
        const choice = node.dataset.decision === button.dataset.decision ? "" : button.dataset.decision;
        node.dataset.decision = choice;
        for (const candidate of [accept, reject]) {
          const pressed = choice === candidate.dataset.decision;
          candidate.setAttribute("aria-pressed", String(pressed));
          const label = candidate === accept ? "수락" : "거절";
          candidate.title = pressed ? t("{label} 취소", {label:t(label)}) : t(label);
          candidate.setAttribute("aria-label", candidate.title);
        }
        updateDecisionSummary();
        notifyAccepted();
      });
    }
    header.append(heading, controls);
    node.append(header);
    const fields = element("dl", undefined, "finding-fields");
    for (const [label, value] of [["현재 작성", finding.current], ["평가", finding.evaluation], ["수정 방향", finding.revision]]) {
      fields.append(localElement("dt", label), element("dd", value));
    }
    node.append(fields);
    const refs = finding.references || [];
    const links = [];
    const card = {node, heading, refs, links, id: String(cards.length + 1), finding};
    if (refs.length) {
      node.append(localElement("h4", "참고 본문", "reference-heading"));
      const list = element("ul", undefined, "reference-list");
      refs.forEach((ref, index) => {
        const li = element("li");
        const button = element("button", undefined, "reference-link");
        button.type = "button";
        button.append(element("span", String(index + 1), "reference-number"),
          element("span", ref.summary, "reference-summary"));
        button.setAttribute("aria-label", (index + 1) + ". " + ref.summary + " · " + location(ref));
        setLinked(button, ref.resolved);
        attachTooltip(button, ref);
        button.addEventListener("click", event => {
          event.stopPropagation();
          if (button.getAttribute("aria-disabled") === "true") return;
          if (card === active) void jump(index);
          else void select(card, index);
        });
        links.push(button);
        li.append(button);
        list.append(li);
      });
      node.append(list);
    }
    const comment = element("textarea", undefined, "finding-comment");
    comment.rows = 2;
    comment.dataset.i18nPlaceholder = "메모";
    comment.placeholder = t("메모");
    localLabel(comment, "메모");
    node.append(comment);
    card.comment = comment;
    comment.addEventListener("input", () => {
      if (node.dataset.decision === "accept") notifyAccepted();
    });
    heading.addEventListener("click", () => void select(card, -1));
    node.addEventListener("click", event => {
      if (!event.target.closest("button, textarea")) void select(card, -1);
    });
    cards.push(card);
    return node;
  }

  function clear() {
    ++revision;
    active = undefined;
    cards.length = 0;
    decisionSummary.hidden = true;
    updateDecisionSummary();
    hideTooltip();
    currentMarkers = [];
    stream?.dispose();
    stream = undefined;
    container.closest("#result")?.classList.remove("showing-progress");
    container.replaceChildren();
    rail.replaceChildren();
    rail.hidden = true;
    const preview = getPreview();
    if (preview) void preview.setReferences([]).catch(() => {});
  }

  function beginProgress() {
    clear();
    container.closest("#result")?.classList.add("showing-progress");
    stream = createProgress(container, "분석 중…", "본문 준비 중…", "검토 결과 정리 중…");
  }

  function setProgress(text) {
    stream?.setProgress(text);
  }

  function appendProgress(type, text) {
    stream?.appendProgress(type, text);
  }

  function streamedAnswer() {
    return stream?.streamedAnswer() || "";
  }

  function render(result) {
    clear();
    if (result.warning || (!result.groups?.length && result.raw)) {
      const warning = localElement("p", result.warning || "검토 결과 형식을 확인할 수 없습니다.", "review-warning");
      warning.setAttribute("role", "alert");
      container.append(warning);
    }
    if (!result.groups?.length) {
      if (result.raw) container.append(element("div", result.raw, "review-raw"));
      return;
    }
    const overview = element("section", undefined, "review-summary");
    overview.append(localElement("h3", "요약"));
    if (result.summary && typeof result.summary === "object") {
      const fields = element("dl", undefined, "summary-fields");
      for (const [label, key] of [["메시지", "message"], ["실험 방법론과 데이터", "methodologyData"], ["결과", "results"]]) {
        fields.append(localElement("dt", label), element("dd", result.summary[key]));
      }
      overview.append(fields);
    } else if (typeof result.summary === "string") {
      overview.append(element("p", result.summary));
    }
    container.append(overview);
    for (const group of result.groups) {
      const section = element("section", undefined, "finding-group");
      // The category distinguishes identical criterion names in different groups.
      const name = group.kind === "custom" ? element("h3", group.name) : localElement("h3", group.name);
      name.dataset.i18nTitle = ({common: "일반", custom: "사용자 항목", specific: "저널별 기준"})[group.kind] || "";
      name.title = t(name.dataset.i18nTitle);
      section.append(name);
      if (!group.findings?.length) section.append(localElement("p", "검토 의견 없음", "no-findings"));
      else for (const finding of group.findings) section.append(renderCard(finding));
      container.append(section);
    }
    updateDecisionSummary();
    decisionSummary.hidden = false;
  }

  function previewChanged() {
    rail.hidden = true;
    if (active && !reader.hidden) void select(active);
  }

  onLanguageChange(() => {
    updateDecisionSummary();
    hideTooltip();
    for (const card of cards) {
      for (const button of card.node.querySelectorAll(".decision-button")) {
        const label = t(button.dataset.decision === "accept" ? "수락" : "거절");
        button.title = button.getAttribute("aria-pressed") === "true" ? t("{label} 취소", {label}) : label;
        button.setAttribute("aria-label", button.title);
      }
      card.links.forEach((button, index) => {
        const ref = card.refs[index];
        button.setAttribute("aria-label", (index + 1) + ". " + ref.summary + " · " + location(ref));
      });
    }
    for (const {button, index, ref} of currentMarkers) {
      button.setAttribute("aria-label", (index + 1) + ". " + ref.summary + " · " + location(ref));
    }
  });

  return {clear, render, beginProgress, setProgress, appendProgress, streamedAnswer, previewChanged, setLocked, reveal};
}
