import { createProgress } from "./progress.js";
import { createDraftNotes } from "./draft-notes.js";
import { t } from "./i18n.js";

export function createDraftView(onChange) {
  const pane = document.querySelector("#draft-pane");
  const progress = document.querySelector("#draft-progress");
  const content = document.querySelector("#draft-content");
  const warning = document.querySelector("#draft-warning");
  const text = document.querySelector("#draft-text");
  const noteArea = document.querySelector("#polish-notes");
  const overall = document.querySelector("#polish-overall");
  const copy = document.querySelector("#copy-review");
  const copyStatus = document.querySelector("#copy-review-status");
  const copyIcon = copy.querySelector("use");
  const notes = createDraftNotes({onChange});
  let stream;
  let complete = false, stale = false;
  let copyTimer, copyRevision = 0;
  overall.addEventListener("input", onChange);

  function copyFeedback(key = "리뷰 복사", symbol = "copy", state = "") {
    copy.dataset.i18nTitle = copy.dataset.i18nLabel = key;
    copy.title = t(key);
    copy.setAttribute("aria-label", t(key));
    copyIcon.setAttribute("href", "#" + symbol);
    copy.dataset.feedback = state;
    copyStatus.textContent = state ? t(key) : "";
  }
  function resetCopy(disabled) {
    ++copyRevision;
    clearTimeout(copyTimer);
    copyFeedback();
    copy.disabled = disabled;
  }
  copy.addEventListener("click", async () => {
    if (copy.disabled || content.hidden || !text.textContent.trim()) return;
    const value = text.textContent;
    const revision = ++copyRevision;
    clearTimeout(copyTimer);
    copyFeedback();
    copy.disabled = true;
    let success = false;
    try {
      success = await window.runtime.ClipboardSetText(value) === true;
    } catch { /* The native clipboard may be temporarily unavailable. */ }
    // A new draft or reset may have replaced the text during the native call.
    if (revision !== copyRevision) return;
    copy.disabled = false;
    if (success) copyFeedback("복사됨", "accept", "success");
    else copyFeedback("복사할 수 없습니다.", "close", "error");
    copyTimer = setTimeout(() => copyFeedback(), 1500);
  });

  function setWarning(message = "") {
    warning.dataset.i18n = message;
    warning.textContent = t(message);
    warning.hidden = !message;
  }
  function reset() {
    resetCopy(true);
    stream?.dispose();
    stream = undefined;
    complete = stale = false;
    notes.setEnabled(false);
    notes.reset();
    overall.value = "";
    noteArea.hidden = true;
    pane.removeAttribute("aria-busy");
    progress.replaceChildren();
    progress.hidden = content.hidden = true;
    text.textContent = "";
    setWarning();
  }
  function begin(polishing = false) {
    resetCopy(true);
    stream?.dispose();
    notes.setEnabled(false);
    noteArea.hidden = true;
    content.hidden = true;
    progress.hidden = false;
    pane.setAttribute("aria-busy", "true");
    stream = createProgress(progress, polishing ? "다듬는 중…" : "작성 중…", "응답 대기 중…", "리뷰 정리 중…");
    return stream;
  }
  function finish() {
    stream?.dispose();
    stream = undefined;
    progress.replaceChildren();
    progress.hidden = true;
    content.hidden = false;
    resetCopy(!text.textContent.trim());
    pane.setAttribute("aria-busy", "false");
    content.scrollTop = 0;
    noteArea.hidden = !complete;
    notes.setEnabled(complete);
  }
  function render(result) {
    notes.reset();
    overall.value = "";
    text.textContent = result.text;
    complete = Boolean(result.text?.trim() && !result.warning);
    stale = false;
    setWarning(result.warning);
    finish();
  }
  function fail(error) {
    const partial = stream?.streamedAnswer();
    if (partial?.trim()) return render({warning: String(error), text: partial});
    setWarning(String(error));
    finish();
  }
  function markChanged() {
    if (text.textContent && !content.hidden) {
      stale = true;
      setWarning("리뷰 구성이 바뀌었습니다. 다시 작성하세요.");
    }
  }
  function polishInput() {
    return {text: text.textContent, annotations: notes.payload(), overall: overall.value.trim()};
  }
  function canPolish() {
    return complete && !stale && Boolean(notes.payload().length || overall.value.trim());
  }
  function polishFailed(error) {
    // Keep the last complete draft and every annotation if refinement fails.
    setWarning(String(error));
    finish();
  }
  return {reset, begin, render, fail, markChanged, polishInput, canPolish, polishFailed};
}
