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
  const notes = createDraftNotes({onChange});
  let stream;
  let complete = false, stale = false;
  overall.addEventListener("input", onChange);

  function setWarning(message = "") {
    warning.dataset.i18n = message;
    warning.textContent = t(message);
    warning.hidden = !message;
  }
  function reset() {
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
    notes.setEnabled(false);
    noteArea.hidden = true;
    content.hidden = true;
    progress.hidden = false;
    pane.setAttribute("aria-busy", "true");
    stream = createProgress(progress, polishing ? "다듬는 중…" : "작성 중…", "응답 대기 중…", "리뷰 정리 중…");
    return stream;
  }
  function finish() {
    stream = undefined;
    progress.replaceChildren();
    progress.hidden = true;
    content.hidden = false;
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
