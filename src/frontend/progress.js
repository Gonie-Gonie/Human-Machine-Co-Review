import {t} from "./i18n.js";

export function createProgress(container, title, initialPhase, answerPhase) {
  const progress = document.createElement("div");
  progress.className = "review-progress";
  const heading = document.createElement("h3");
  heading.dataset.i18n = title;
  heading.textContent = t(title);
  const phase = document.createElement("p");
  phase.className = "review-progress-phase";
  phase.setAttribute("role", "status");
  progress.append(heading, phase);
  container.replaceChildren(progress);
  let progressKind = "", progressLine = "", hasProgressText = false;
  const answer = [];

  function setProgress(text, local = true) {
    if (text && typeof text === "string") {
      if (local) phase.dataset.i18n = text;
      else delete phase.dataset.i18n;
      const display = local ? t(text) : text;
      if (phase.textContent !== display) phase.textContent = display;
    }
  }
  setProgress(initialPhase);

  function appendProgress(type, text) {
    if (!["thought", "commentary", "answer"].includes(type) || typeof text !== "string" || !text) return;
    if (type === "answer") {
      answer.push(text);
      if (!hasProgressText) setProgress(answerPhase);
      progressKind = "";
      return;
    }
    if (progressKind !== type) {
      progressKind = type;
      progressLine = "";
    }
    // Keep the latest nonempty logical line, including unfinished fragments.
    const lines = (progressLine + text).split(/\r\n|\r|\n/u);
    progressLine = lines.at(-1);
    const latest = lines.reverse().find(line => line.trim());
    if (latest) {
      hasProgressText = true;
      setProgress(latest.trim(), false);
    }
  }
  return {setProgress, appendProgress, streamedAnswer: () => answer.join("")};
}
