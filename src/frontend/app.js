import "./split-pane.js";
import { renderDocument } from "./reader.js";
import { backend, openSettings, closeSettings } from "./settings.js";
import { createResults } from "./results.js";
import { createReviewBoard } from "./review-board.js";
import { createDraftView } from "./draft-view.js";
import { enhanceSearchSelect } from "./search-select.js";
import { createUsageHistory } from "./usage-history.js";
import { createToolbarPopups } from "./toolbar-popups.js";
import { t, setLanguage, onLanguageChange, translateDOM } from "./i18n.js";

const reader = document.querySelector("#reader");
const sourcePane = document.querySelector("#source-pane");
const submit = document.querySelector("#submit");
const feedback = document.querySelector("#feedback");
const reviewScroll = document.querySelector("#review-scroll");
const criteriaToggle = document.querySelector("#criteria-toggle");
const criteriaClose = document.querySelector("#criteria-close");
const criteriaPanel = document.querySelector("#criteria-panel");
const criteriaGroups = document.querySelector("#criteria-groups");
const journal = document.querySelector("#journal");
const journalSearch = enhanceSearchSelect(journal);
const resultPanel = document.querySelector("#result");
const resultTitle = document.querySelector("#result-title");
const analysisWaiting = document.querySelector("#analysis-waiting");
const boardPanel = document.querySelector("#review-board");
const tip = document.querySelector("#criterion-tip");
const tipScroll = tip.parentElement;
const openFile = document.querySelector("#open-paper");
const replace = document.querySelector("#replace-paper");
const aiSettings = document.querySelector("#open-ai-settings");
const reviewItems = document.querySelector("#open-review-items");
const generalSettings = document.querySelector("#open-general-settings");
const status = document.querySelector("#status");
const review = document.querySelector("#review-text");
const notice = document.querySelector("#notice");
const composeSubmit = document.querySelector("#compose-submit");
const polishSubmit = document.querySelector("#polish-submit");
const draftPane = document.querySelector("#draft-pane");
const draftWaiting = document.querySelector("#draft-waiting");
const draftContent = document.querySelector("#draft-content");
let paper;
let settings;
let previewController;
let hasText = false;
let importing = false;
let reviewing = false;
let composing = false;
let reviewSequence = 0;
let settingsRevision = 0;
let tipFor;
const usageHistory = createUsageHistory();
const draft = createDraftView(() => refresh());
const board = createReviewBoard({
  onChange: () => {
    draft.markChanged();
    refresh();
  },
  onSelect: id => results.reveal(id)
});
const results = createResults(review, document.querySelector("#reference-rail"), reader, () => previewController,
  document.querySelector("#decision-summary"), accepted => board.update(accepted));

function localText(node, key) {
  node.dataset.i18n = key;
  node.textContent = t(key);
}

function hideTip() {
  tipFor = undefined;
  tip.hidden = true;
}

function showTip(label) {
  const instruction = label?.querySelector("input")?.getAttribute("aria-description");
  if (!instruction || criteriaPanel.disabled) return hideTip();
  if (label === tipFor) return;
  tipFor = label;
  tip.textContent = label.closest('[data-section="custom"]') ? instruction : t(instruction);
  tip.hidden = false;
  tipScroll.scrollTop = 0;
}

function setCriteriaOpen(open, restoreFocus = false) {
  const visible = open && !criteriaToggle.disabled;
  reviewScroll.hidden = !visible;
  criteriaToggle.setAttribute("aria-expanded", String(visible));
  hideTip();
  if (visible) {
    (criteriaGroups.querySelector('fieldset:not([hidden]) input') || criteriaClose).focus({preventScroll: true});
  } else if (restoreFocus && !criteriaToggle.disabled) {
    criteriaToggle.focus({preventScroll: true});
  }
}

criteriaToggle.addEventListener("click", () => setCriteriaOpen(reviewScroll.hidden));
criteriaClose.addEventListener("click", () => setCriteriaOpen(false, true));
document.addEventListener("pointerdown", event => {
  if (!reviewScroll.hidden && !reviewScroll.contains(event.target) &&
      !criteriaToggle.contains(event.target) && !journalSearch.contains(event.target)) setCriteriaOpen(false);
});

document.addEventListener("pointerover", event => {
  if (event.pointerType === "touch") return;
  const label = event.target.closest("#criteria-groups label");
  if (label) return showTip(label);
  // The dedicated detail area never covers another checklist item.
  if (tipFor && !reviewScroll.contains(event.target)) hideTip();
});
document.addEventListener("pointerout", event => {
  if (!event.relatedTarget) hideTip();
});
criteriaGroups.addEventListener("focusin", event => {
  if (event.target.matches(":focus-visible")) showTip(event.target.closest("label"));
});
criteriaGroups.addEventListener("focusout", hideTip);
criteriaGroups.addEventListener("keydown", event => {
  if (!tipFor || tipScroll.scrollHeight <= tipScroll.clientHeight) return;
  if (event.key === "PageDown" || event.key === "PageUp") {
    event.preventDefault();
    tipScroll.scrollTop += (event.key === "PageDown" ? 1 : -1) * tipScroll.clientHeight;
  }
});
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && !reviewScroll.hidden) {
    event.preventDefault();
    setCriteriaOpen(false, true);
  }
});
criteriaPanel.addEventListener("scroll", hideTip);

function addGroup(section, title, names, instructions, checked, journalName = "") {
  const group = document.createElement("fieldset");
  group.dataset.section = section;
  if (section === "specific") group.dataset.journal = journalName;
  const heading = document.createElement("legend");
  localText(heading, title);
  group.append(heading);
  for (const name of names) {
    const label = document.createElement("label");
    const checkbox = document.createElement("input");
    checkbox.type = "checkbox";
    checkbox.value = name;
    checkbox.checked = checked ? checked.has(name) : true;
    checkbox.setAttribute("aria-description", instructions[name] || "");
    const caption = document.createElement("span");
    if (section === "custom") caption.textContent = name;
    else localText(caption, name);
    label.append(checkbox, caption);
    group.append(label);
  }
  return group;
}

function updateCustom(items, previous = []) {
  const old = criteriaGroups.querySelector('[data-section="custom"]');
  const checked = new Set(items.map(item => item.name));
  if (old) {
    const oldInstructions = new Map(previous.map(it => [it.name, it.instruction]));
    const unchanged = new Set(items.filter(it => oldInstructions.get(it.name) === it.instruction).map(it => it.name));
    for (const input of old.querySelectorAll("input:not(:checked)")) {
      if (unchanged.has(input.value)) checked.delete(input.value);
    }
    old.remove();
  }
  if (items.length) {
    const instructions = Object.fromEntries(items.map(({name, instruction}) => [name, instruction]));
    const custom = addGroup("custom", "사용자 항목", items.map(item => item.name), instructions, checked);
    criteriaGroups.querySelector('[data-section="common"]').after(custom);
  }
}

function renderCriteria(groups, custom) {
  const commonOption = new Option(t("공통 검토"), "");
  commonOption.dataset.i18n = "공통 검토";
  journal.replaceChildren(commonOption);
  criteriaGroups.replaceChildren();
  for (const {name, items, instructions} of groups) {
    const common = name === "common";
    if (!common) journal.add(new Option(name, name));
    const group = addGroup(common ? "common" : "specific", common ? "일반" : "저널별 기준", items, instructions || {}, null, name);
    group.hidden = !common;
    criteriaGroups.append(group);
  }
  updateCustom(custom);
  journalSearch.refresh();
}

function selectedCriteria() {
  const choice = {journal: journal.value, common: [], custom: [], specific: []};
  for (const group of criteriaGroups.children) {
    if (group.hidden) continue;
    const checked = group.querySelectorAll("input:checked");
    const items = choice[group.dataset.section];
    for (const input of checked) items.push(input.value);
  }
  return choice;
}

function setWaiting(panel, visible, message) {
  panel.hidden = !visible;
  const label = panel.querySelector("span");
  localText(label, message);
}

function refresh() {
  const selected = settings?.selection;
  const company = settings?.providers.find(p => p.id === selected?.provider);
  const model = company?.models.find(m => m.id === selected.model && m.efforts.includes(selected.effort));
  const ready = Boolean(paper && model && settings.hasKey[company.id]);
  const busy = reviewing || importing || composing;
  const {common, custom, specific} = selectedCriteria();
  const criterionCount = common.length + custom.length + specific.length;
  resultTitle.hidden = reviewing;
  criteriaPanel.disabled = criteriaToggle.disabled = journal.disabled = busy || !settings;
  journalSearch.refresh();
  if (criteriaToggle.disabled && !reviewScroll.hidden) setCriteriaOpen(false);
  submit.disabled = busy || !hasText || !ready || criterionCount === 0;
  submit.title = t(!hasText && paper?.textUnavailable ? paper.textUnavailable : "AI 분석 (Ctrl+Enter)");
  aiSettings.disabled = reviewItems.disabled = generalSettings.disabled = openFile.disabled = replace.disabled = busy;
  const composition = board.payload();
  const hasComposition = Boolean(composition.major.length || composition.minor.length);
  composeSubmit.disabled = busy || !ready || !hasComposition;
  polishSubmit.disabled = busy || !ready || !draft.canPolish();
  let analysisMessage = "분석 대기";
  if (importing) analysisMessage = "문서 준비 중…";
  else if (!paper) analysisMessage = "논문 선택";
  else if (!settings) analysisMessage = "AI 설정 필요";
  else if (!company) analysisMessage = "AI 회사 설정 필요";
  else if (!settings.hasKey[company.id]) analysisMessage = "API 키 필요";
  else if (!model) analysisMessage = "AI 모델 설정 필요";
  else if (!hasText) analysisMessage = "본문 텍스트 필요";
  else if (!criterionCount) analysisMessage = "분석 항목 선택";
  else if (status.classList.contains("error")) analysisMessage = "재분석 대기";
  setWaiting(analysisWaiting, resultPanel.hidden, analysisMessage);

  let draftMessage = "분석 결과 대기";
  if (!reviewing && !resultPanel.hidden && boardPanel.hidden) draftMessage = "재분석 필요";
  else if (!boardPanel.hidden) {
    if (hasComposition) draftMessage = "작성 대기";
    else if (review.querySelector(".finding-card")) draftMessage = "의견 수락 대기";
    else draftMessage = "검토 의견 없음";
  }
  setWaiting(draftWaiting, !composing && draftContent.hidden, draftMessage);
  feedback.setAttribute("aria-busy", String(reviewing));
}

function clearResult() {
  resultPanel.hidden = true;
  results.clear();
  board.reset();
  draft.reset();
  localText(status, "");
  status.className = "";
}

function setSettings(view) {
  settingsRevision++;
  const previous = settings?.selection;
  const items = view.customItems || [];
  const oldItems = settings?.customItems || [];
  const itemsChanged = items.length !== oldItems.length || items.some((it, i) =>
    it.name !== oldItems[i].name || it.instruction !== oldItems[i].instruction);
  if (!previous && paper) renderCriteria(view.criteria, items);
  else if (paper && itemsChanged) updateCustom(items, oldItems);
  settings = view;
  if (previous && (itemsChanged || !view.hasKey[view.selection.provider] ||
      ["provider", "model", "effort"].some(key => previous[key] !== view.selection[key]))) {
    clearResult();
    criteriaPanel.scrollTop = 0;
  }
  setLanguage(view.appLanguage || "en");
  refresh();
}

function showPreview() {
  previewController?.dispose();
  reader.replaceChildren();
  previewController = renderDocument(reader, paper);
  reader.scrollTop = 0;
}

const toolbarPopups = createToolbarPopups(() => {
  setCriteriaOpen(false);
  journalSearch.close(false);
});
const settingsDialog = document.querySelector("#settings-dialog");
for (const [button, page] of [[aiSettings, "api"], [reviewItems, "items"], [generalSettings, "general"]]) {
  toolbarPopups.register(button, settingsDialog, () => openSettings(page, setSettings), closeSettings);
}
toolbarPopups.register(document.querySelector("#open-usage"), document.querySelector("#usage-dialog"), usageHistory.open, usageHistory.close);
openFile.addEventListener("click", pickPaper);
replace.addEventListener("click", pickPaper);

async function pickPaper() {
  if (importing || reviewing || composing) return;
  setCriteriaOpen(false);
  importing = true;
  notice.hidden = true;
  refresh();
  try {
    const app = backend();
    const next = await app.OpenPaper();
    if (!next) return;
    paper = next;
    hasText = /\S/.test(paper.text) || Boolean(paper.pdfURL);
    const filename = document.querySelector("#file-name");
    filename.textContent = filename.title = paper.name;
    document.querySelector("#workspace").hidden = document.querySelector("#current-file").hidden = false;
    document.querySelector("#start").hidden = true;
    sourcePane.scrollIntoView({block: "nearest", inline: "nearest"});
    clearResult();
    criteriaPanel.scrollTop = 0;
    settings = undefined;
    showPreview();
    setSettings(await app.GetSettings());
  } catch (error) {
    localText(notice, String(error));
    notice.hidden = false;
  } finally {
    importing = false;
    refresh();
    usageHistory.refreshIfOpen();
  }
}

journal.addEventListener("change", () => {
  for (const group of criteriaGroups.querySelectorAll("[data-journal]")) group.hidden = group.dataset.journal !== journal.value;
  hideTip();
  refresh();
});
criteriaGroups.addEventListener("change", () => {
  hideTip();
  refresh();
});
document.addEventListener("keydown", event => {
  if (event.ctrlKey && event.key === "Enter" && !event.isComposing && !document.querySelector("#settings-dialog").open &&
      !document.querySelector("#usage-dialog").open &&
      !event.target.closest?.('textarea, input[type="search"], [contenteditable="true"]')) {
    event.preventDefault();
    if (!event.repeat && !submit.disabled) analyze();
  }
});
submit.addEventListener("click", analyze);
composeSubmit.addEventListener("click", compose);
polishSubmit.addEventListener("click", polish);
async function analyze() {
  if (!paper || submit.disabled || reviewing || importing || composing) return;
  setCriteriaOpen(false);
  reviewing = true;
  board.reset();
  draft.reset();
  results.beginProgress();
  resultPanel.hidden = false;
  resultPanel.scrollTop = 0;
  refresh();
  feedback.scrollIntoView({block: "nearest", inline: "nearest"});
  notice.hidden = true;
  status.className = "";
  localText(status, "");
  const id = Date.now() + "-" + (++reviewSequence);
  let stopProgress;
  try {
    const segments = await previewController.segments();
    if (!segments.length) throw new Error("분석할 텍스트가 없습니다. OCR을 적용하거나 본문을 확인하세요.");
    results.setProgress("응답 대기 중…");
    stopProgress = watchProgress("review:progress", id, results);
    const result = await backend().Review(segments, settings.selection, selectedCriteria(), id);
    results.render(result);
    if (result.groups?.length) board.show();
    resultPanel.hidden = false;
    refresh();
    resultPanel.scrollTop = 0;
    review.focus({preventScroll: true});
    localText(status, "분석 완료");
    status.className = "sr-only";
  } catch (error) {
    const raw = results.streamedAnswer();
    if (raw.trim()) {
      results.render({warning: String(error), raw});
      resultPanel.hidden = false;
      resultPanel.scrollTop = 0;
      localText(status, "");
    } else {
      clearResult();
      localText(status, String(error));
      status.className = "error";
      sourcePane.scrollIntoView({block: "nearest", inline: "nearest"});
    }
  } finally {
    stopProgress?.();
    reviewing = false;
    refresh();
    usageHistory.refreshIfOpen();
  }
}

onLanguageChange(() => {
  journalSearch.refresh();
  if (tipFor) {
    const label = tipFor;
    tipFor = undefined;
    showTip(label);
  }
  refresh();
});
translateDOM();
// The runtime attaches the bridge before most module loads, but do not let a
// delayed language lookup overwrite a newer settings/import response.
async function loadInitialLanguage() {
  const revision = settingsRevision;
  for (let retry = 0; retry < 30 && !window.go?.main?.App; retry++) {
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  try {
    const view = await backend().GetSettings();
    if (settingsRevision === revision) setLanguage(view.appLanguage || "en");
  } catch { /* English remains the default when the bridge is unavailable. */ }
}
void loadInitialLanguage();

function watchProgress(name, id, view) {
  if (typeof window.runtime?.EventsOn !== "function") return () => {};
  let accepting = true;
  const off = window.runtime.EventsOn(name, payload => {
    if (!accepting) return;
    const events = Array.isArray(payload) ? payload : [payload];
    for (const event of events) {
      if (event?.id !== id) continue;
      if (event.type === "status" && typeof event.text === "string") view.setProgress(event.text);
      else view.appendProgress(event.type, event.text);
    }
  });
  return () => {
    accepting = false;
    if (typeof off === "function") off();
    else window.runtime?.EventsOff?.(name);
  };
}

async function compose() {
  if (composeSubmit.disabled || reviewing || importing || composing) return;
  const input = board.payload();
  if (!input.major.length && !input.minor.length) return;
  composing = true;
  hideTip();
  results.setLocked(true);
  board.setBusy(true);
  refresh();
  const progress = draft.begin();
  draftPane.scrollIntoView({block: "nearest", inline: "nearest"});
  const id = Date.now() + "-" + (++reviewSequence);
  let stopProgress;
  try {
    stopProgress = watchProgress("draft:progress", id, progress);
    draft.render(await backend().Draft(input, settings.selection, id));
  } catch (error) {
    draft.fail(error);
  } finally {
    stopProgress?.();
    composing = false;
    board.setBusy(false);
    results.setLocked(false);
    refresh();
    usageHistory.refreshIfOpen();
  }
}

async function polish() {
  if (polishSubmit.disabled || reviewing || importing || composing) return;
  const input = draft.polishInput();
  if (!input.text.trim() || (!input.annotations.length && !input.overall)) return;
  composing = true;
  hideTip();
  results.setLocked(true);
  board.setBusy(true);
  refresh();
  const progress = draft.begin(true);
  const id = Date.now() + "-" + (++reviewSequence);
  let stopProgress;
  try {
    stopProgress = watchProgress("polish:progress", id, progress);
    const result = await backend().Polish(input, settings.selection, id);
    if (result.warning || !result.text?.trim()) draft.polishFailed(result.warning || "다듬기 응답이 비어 있습니다.");
    else draft.render(result);
  } catch (error) {
    draft.polishFailed(error);
  } finally {
    stopProgress?.();
    composing = false;
    board.setBusy(false);
    results.setLocked(false);
    refresh();
    usageHistory.refreshIfOpen();
  }
}
