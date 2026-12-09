import {t} from "./i18n.js";

export function createProgress(container, title, initialPhase, answerPhase) {
  const progress = document.createElement("div");
  progress.className = "review-progress";
  const heading = document.createElement("h3");
  const headingText = document.createElement("span");
  headingText.dataset.i18n = title;
  headingText.textContent = t(title);
  const elapsed = document.createElement("time");
  elapsed.className = "review-progress-elapsed";
  elapsed.setAttribute("aria-hidden", "true");
  heading.append(headingText, elapsed);
  const phase = document.createElement("p");
  phase.className = "review-progress-phase";
  phase.setAttribute("role", "status");
  const summary = document.createElement("p");
  summary.className = "review-progress-phase";
  summary.setAttribute("role", "status");
  summary.hidden = true;
  progress.append(heading, phase, summary);
  container.replaceChildren(progress);

  const started = performance.now();
  let progressKind = "", currentLine = [];
  let pendingLine, renderTimer;
  let showPhase = true, disposed = false, hasPublicProgress = false;
  const answer = [];

  function updateElapsed() {
    const seconds = Math.floor((performance.now() - started) / 1000);
    const minutes = Math.floor(seconds / 60);
    const clock = minutes + ":" + String(seconds % 60).padStart(2, "0");
    elapsed.textContent = clock;
  }
  updateElapsed();
  const elapsedTimer = setInterval(updateElapsed, 1000);

  function setProgress(text) {
    if (disposed || typeof text !== "string" || !text) return;
    if (phase.dataset.i18n !== text) phase.dataset.i18n = text;
    const display = t(text);
    if (phase.textContent !== display) phase.textContent = display;
    showPhase = true;
    phase.hidden = false;
  }
  setProgress(initialPhase);

  function renderSummary() {
    renderTimer = undefined;
    if (disposed || !pendingLine) return;
    const latest = pendingLine.join("").trim();
    pendingLine = undefined;
    if (summary.textContent !== latest) summary.textContent = latest;
    summary.hidden = false;
    phase.hidden = !showPhase;
  }

  function appendProgress(type, text) {
    if (disposed || !["thought", "commentary", "answer"].includes(type) || typeof text !== "string" || !text) return;
    if (type === "answer") {
      answer.push(text);
      if (progressKind !== type) {
        progressKind = type;
        setProgress(hasPublicProgress ? answerPhase : "공개 중간 안내 없이 최종 응답 수신 중…");
      }
      return;
    }
    if (progressKind !== type) {
      progressKind = type;
      currentLine = [];
    }
    // Scan only new fragments. Keep the latest nonempty logical line,
    // including unfinished fragments, and paint at most ten times a second.
    const lines = text.split(/\r\n|\r|\n/u);
    let latest;
    for (const [index, line] of lines.entries()) {
      if (line) {
        currentLine.push(line);
        if (/\S/u.test(line)) latest = currentLine;
      }
      if (index < lines.length - 1) currentLine = [];
    }
    if (latest) {
      hasPublicProgress = true;
      pendingLine = latest;
      showPhase = false;
      if (renderTimer === undefined) renderTimer = setTimeout(renderSummary, 100);
    }
  }

  function dispose() {
    disposed = true;
    clearInterval(elapsedTimer);
    clearTimeout(renderTimer);
    pendingLine = undefined;
  }

  return {setProgress, appendProgress, streamedAnswer: () => answer.join(""), dispose};
}
