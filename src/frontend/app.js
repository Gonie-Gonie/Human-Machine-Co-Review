import { backend, openSettings } from "./settings.js";

const source = document.querySelector("#source");
const submit = document.querySelector("#submit");
const submitIcon = document.querySelector("#submit-icon");
const destination = document.querySelector("#destination");
const form = document.querySelector("#review-form");
const start = document.querySelector("#start");
const openFile = document.querySelector("#open-paper");
const replace = document.querySelector("#replace-paper");
const preferences = document.querySelector("#open-settings");
const status = document.querySelector("#status");
const review = document.querySelector("#review-text");
const notice = document.querySelector("#notice");
let settings;
let importing = false;
let reviewing = false;

function refresh() {
  const p = settings?.providers.find(p => p.id === settings.selection.provider);
  const m = p?.models.find(m => m.id === settings.selection.model);
  const ready = m && settings.hasKey[p.id];
  destination.textContent = ready ? m.name : "API 키 필요";
  submitIcon.setAttribute("href", ready ? "#send" : "#gear");
  const action = ready ? "검토" : "API 키 설정";
  submit.setAttribute("aria-label", action);
  submit.title = ready ? "검토 (Ctrl+Enter)" : action;
  submit.disabled = reviewing || importing || !source.value.trim();
  preferences.disabled = openFile.disabled = replace.disabled = reviewing || importing;
  source.readOnly = reviewing || importing;
}

function setSettings(view) { settings = view; refresh(); }
function showSettings() { return openSettings(setSettings); }
preferences.addEventListener("click", showSettings);
openFile.addEventListener("click", pickPaper);
replace.addEventListener("click", pickPaper);

async function pickPaper() {
  if (importing || reviewing) return;
  importing = true;
  notice.hidden = true;
  refresh();
  try {
    const app = backend();
    const paper = await app.OpenPaper();
    if (!paper) return;
    source.value = paper.text;
    const filename = document.querySelector("#file-name");
    filename.textContent = filename.title = paper.name;
    document.querySelector("#workspace").hidden = document.querySelector("#current-file").hidden = false;
    start.hidden = true;
    status.textContent = "";
    status.className = "";
    review.hidden = true;
    review.textContent = "";
    source.focus();
    settings = undefined;
    setSettings(await app.GetSettings());
  } catch (error) {
    notice.textContent = String(error);
    notice.hidden = false;
  } finally {
    importing = false;
    refresh();
  }
}

source.addEventListener("input", refresh);
source.addEventListener("keydown", event => {
  if (event.ctrlKey && event.key === "Enter" && !event.isComposing) {
    event.preventDefault();
    if (!submit.disabled) form.requestSubmit();
  }
});

form.addEventListener("submit", async event => {
  event.preventDefault();
  if (reviewing || importing || !source.value.trim()) return;
  const selected = settings?.selection;
  const validModel = settings?.providers.find(p => p.id === selected.provider)?.models.some(m => m.id === selected.model);
  if (!validModel || !settings.hasKey[selected.provider]) return showSettings();
  reviewing = true;
  refresh();
  notice.hidden = true;
  status.className = "";
  status.textContent = "검토 중…";
  review.hidden = true;
  review.textContent = "";
  try {
    review.textContent = await backend().Review(source.value, selected);
    review.hidden = false;
    status.textContent = "검토 완료";
    status.className = "sr-only";
  } catch (error) {
    status.textContent = String(error);
    status.className = "error";
  } finally {
    reviewing = false;
    refresh();
  }
});
