import {enhanceSearchSelect} from "./search-select.js";
import {t, getLanguage, onLanguageChange, translateDOM} from "./i18n.js";

const dialog = document.querySelector("#settings-dialog");
const fields = document.querySelector("#settings-fields");
const company = document.querySelector("#provider");
const model = document.querySelector("#model");
const effort = document.querySelector("#effort");
const key = document.querySelector("#api-key");
const personalInstruction = document.querySelector("#personal-instruction");
const remove = document.querySelector("#remove-key");
const save = document.querySelector("#save-settings");
const close = document.querySelector("#close-settings");
const status = document.querySelector("#settings-status");
const title = document.querySelector("#settings-title");
const apiPage = document.querySelector("#api-page");
const itemsPage = document.querySelector("#items-page");
const generalPage = document.querySelector("#general-page");
const generalFields = document.querySelector("#general-fields");
const reviewLanguage = document.querySelector("#review-language");
const draftLanguage = document.querySelector("#draft-language");
const appLanguage = document.querySelector("#app-language");
const reviewLanguagePicker = enhanceSearchSelect(reviewLanguage);
const draftLanguagePicker = enhanceSearchSelect(draftLanguage);
const appLanguagePicker = enhanceSearchSelect(appLanguage);
const customFields = document.querySelector("#custom-items");
const template = document.querySelector("#custom-editor");
const addCustom = document.querySelector("#add-custom");
const levels = {
  default: "기본", none: "없음", minimal: "최소", low: "낮음",
  medium: "중간", high: "높음", xhigh: "매우 높음", max: "최대",
};
let snapshot;
let onChange;
let saving = false;
let loadID = 0;
let modelRequest = 0;
let page = "api";
let originalCustom = [];

function localText(node, key) {
  node.dataset.i18n = key;
  node.textContent = t(key);
}

function pageTitle() {
  localText(title, page === "api" ? "AI 관리" : page === "general" ? "일반 설정" : "리뷰 항목");
}

function showPage(next) {
  page = next;
  const isAPI = page === "api";
  const isGeneral = page === "general";
  const isItems = page === "items";
  pageTitle();
  apiPage.hidden = !isAPI;
  itemsPage.hidden = !isItems;
  generalPage.hidden = !isGeneral;
  addCustom.hidden = !isItems;
  remove.hidden = !isAPI;
  localText(status, "");
  status.hidden = true;
}

function addRow(item = {name: "", instruction: ""}) {
  const row = template.content.firstElementChild.cloneNode(true);
  const name = row.querySelector(".custom-name");
  name.value = item.name;
  row.querySelector("textarea").value = item.instruction;
  row.querySelector("button").addEventListener("click", () => {
    const adjacent = row.nextElementSibling || row.previousElementSibling;
    row.remove();
    (adjacent?.querySelector("input") || addCustom).focus();
  });
  customFields.append(row);
  translateDOM(row);
  return name;
}

function fillCustom(items) {
  originalCustom = items || [];
  customFields.replaceChildren();
  for (const item of originalCustom) addRow(item);
  if (!originalCustom.length) addRow();
}

function customDraft() {
  return [...customFields.children].map(row => ({
    name: row.querySelector("input").value.trim(),
    instruction: row.querySelector("textarea").value.trim(),
  })).filter(item => item.name || item.instruction);
}

function apiDraft() {
  return {provider: company.value, model: model.value, effort: effort.value};
}

function disableControls(disabled) {
  fields.disabled = customFields.disabled = generalFields.disabled = save.disabled = addCustom.disabled = disabled;
  remove.disabled = disabled || page !== "api" || !snapshot?.hasKey[company.value];
  reviewLanguagePicker.refresh();
  draftLanguagePicker.refresh();
  appLanguagePicker.refresh();
}

addCustom.addEventListener("click", () => addRow().focus());

export function backend() {
  const app = window.go?.main?.App;
  if (!app) throw new Error("앱 연결을 준비 중입니다. 잠시 뒤 다시 시도하세요.");
  return app;
}

function selectOptions(select, entries, preferred) {
  select.replaceChildren(...entries.map(([value, label]) => new Option(label, value)));
  if (entries.some(([value]) => value === preferred)) select.value = preferred;
}

function fillLanguages(data, preserveDraft = false) {
  const languages = data.languages?.length ? data.languages : [
    {id: "auto", name: "원고 언어", search: "auto manuscript"},
    {id: "en", name: "영어", search: "English"},
  ];
  const defaultUILanguages = [
    ["en", "English"], ["ko", "한국어"], ["ja", "日本語"], ["es", "Español"],
    ["fr", "Français"], ["de", "Deutsch"], ["pt", "Português"],
    ["it", "Italiano"], ["ru", "Русский"], ["id", "Bahasa Indonesia"],
  ].map(([id, name]) => ({id, name}));
  const appLanguages = data.appLanguages?.length ? data.appLanguages : defaultUILanguages;
  let names;
  try { names = new Intl.DisplayNames([getLanguage()], {type:"language", fallback:"none"}); } catch {}
  function languageName(id, name) {
    if (id === "auto") return t(name);
    try { return names?.of(id) || name; } catch { return t(name); }
  }
  for (const [select, preferred, fallback, picker, choices, native] of [
    [reviewLanguage, data.reviewLanguage, "auto", reviewLanguagePicker, languages, false],
    [draftLanguage, data.draftLanguage, "en", draftLanguagePicker, languages, false],
    [appLanguage, data.appLanguage, "en", appLanguagePicker, appLanguages, true],
  ]) {
    const selected = preserveDraft ? select.value : preferred;
    const options = choices.map(({id, name, search}) => {
      const option = new Option(native ? name : languageName(id, name), id);
      option.dataset.search = [name, Array.isArray(search) ? search.join(" ") : search].filter(Boolean).join(" ");
      return option;
    });
    select.replaceChildren(...options);
    select.value = choices.some(item => item.id === selected) ? selected : fallback;
    picker.refresh();
  }
}

function fillEfforts(preferred) {
  const p = snapshot.providers.find(p => p.id === company.value);
  const m = p.models.find(m => m.id === model.value);
  selectOptions(effort, m.efforts.map(value => [value, t(levels[value] || value)]), preferred);
}

function fillModels(preferredModel, preferredEffort) {
  const p = snapshot.providers.find(p => p.id === company.value);
  selectOptions(model, p.models.map(m => [m.id, m.name]), preferredModel);
  fillEfforts(model.value === preferredModel ? preferredEffort : "default");
}

async function refreshModels() {
  if (page !== "api" || !dialog.open) return;
  const id = ++modelRequest;
  const provider = company.value;
  status.hidden = true;
  if (!snapshot.hasKey[provider]) return;
  const initial = apiDraft();
  const saved = snapshot.selection;
  try {
    const models = await backend().RefreshModels(provider);
    if (id !== modelRequest) return;
    if (!models?.length) throw new Error();
    let selected = apiDraft();
    // A saved account-specific model may be absent from the offline list on open.
    if (saved.provider === provider && selected.model === initial.model && selected.effort === initial.effort &&
        models.some(m => m.id === saved.model)) {
      selected = saved;
    }
    snapshot = {...snapshot, providers: snapshot.providers.map(p => p.id === provider ? {...p, models} : p)};
    fillModels(selected.model, selected.effort);
    onChange(snapshot);
  } catch {
    if (id !== modelRequest) return;
    localText(status, "모델 목록을 갱신하지 못했습니다. 기존 목록을 표시합니다.");
    status.hidden = false;
  }
}

function fillCompany(preferredModel, preferredEffort) {
  fillModels(preferredModel, preferredEffort);
  key.value = "";
  const saved = snapshot.hasKey[company.value];
  localText(document.querySelector("#key-status"), saved ? "저장됨" : "");
  key.dataset.i18nPlaceholder = saved ? "새 키로 교체" : "";
  key.placeholder = t(key.dataset.i18nPlaceholder);
  remove.disabled = fields.disabled || !saved;
}

company.addEventListener("change", () => {
  const current = snapshot.selection;
  if (company.value === current.provider) fillCompany(current.model, current.effort);
  else fillCompany(undefined, "default");
  refreshModels();
});
model.addEventListener("change", () => fillEfforts("default"));
function closeDialog() {
  loadID++;
  modelRequest++;
  reviewLanguagePicker.close();
  draftLanguagePicker.close();
  appLanguagePicker.close();
  key.value = "";
  personalInstruction.value = "";
  remove.disabled = true;
  customFields.replaceChildren();
  dialog.close();
}

export function closeSettings() {
  if (saving) return false;
  if (dialog.open) closeDialog();
  return true;
}
close.addEventListener("click", closeDialog);
dialog.addEventListener("cancel", event => {
  event.preventDefault();
  if (!saving) closeDialog();
});

export async function openSettings(next, changed) {
  onChange = changed;
  const id = ++loadID;
  modelRequest++;
  showPage(next);
  key.value = "";
  personalInstruction.value = "";
  customFields.replaceChildren();
  disableControls(true);
  dialog.show();
  try {
    const data = await backend().GetSettings();
    if (id !== loadID) return;
    snapshot = data;
    onChange(data);
    if (page === "api") {
      selectOptions(company, data.providers.map(p => [p.id, p.name]), data.selection.provider);
      fillCompany(data.selection.model, data.selection.effort);
      personalInstruction.value = data.personalInstruction || "";
    } else if (page === "general") {
      fillLanguages(data);
    } else {
      fillCustom(data.customItems);
    }
    disableControls(false);
    if (page === "api") {
      company.focus();
      refreshModels();
    } else if (page === "general") {
      reviewLanguagePicker.trigger.focus();
    } else {
      customFields.querySelector("input")?.focus();
    }
  } catch (error) {
    if (id !== loadID) return;
    localText(status, String(error));
    status.hidden = false;
  }
}

save.addEventListener("click", async () => {
  if (saving || save.disabled || !dialog.open) return;
  const savingCustom = page === "items";
  const savingGeneral = page === "general";
  const savingAPI = page === "api";
  const replacingKey = savingAPI && key.value !== "";
  saving = true;
  modelRequest++;
  status.hidden = true;
  disableControls(true);
  close.disabled = true;
  try {
    if (savingCustom) {
      snapshot = await backend().SaveCustomItems(customDraft(), originalCustom);
    } else if (savingGeneral) {
      const app = backend();
      snapshot = typeof app.SaveLanguageSettings === "function"
        ? await app.SaveLanguageSettings(reviewLanguage.value, draftLanguage.value, appLanguage.value)
        : await app.SaveGeneralSettings(reviewLanguage.value, draftLanguage.value);
    } else {
      const pending = backend().SaveAISettings(apiDraft(), key.value, false, personalInstruction.value);
      key.value = "";
      snapshot = await pending;
      fillCompany(snapshot.selection.model, snapshot.selection.effort);
      personalInstruction.value = snapshot.personalInstruction || "";
    }
    onChange(snapshot);
    if (replacingKey) {
      refreshModels();
    } else {
      closeDialog();
    }
  } catch (error) {
    localText(status, String(error));
    status.hidden = false;
  } finally {
    if (savingAPI) key.value = "";
    saving = false;
    disableControls(false);
    close.disabled = false;
    if (dialog.open && status.hidden) save.focus();
  }
});

remove.addEventListener("click", async () => {
  if (saving || remove.disabled || !dialog.open || page !== "api") return;
  const selected = apiDraft();
  saving = true;
  modelRequest++;
  status.hidden = true;
  disableControls(true);
  close.disabled = true;
  try {
    snapshot = await backend().RemoveAPIKey(selected.provider);
    // Keep unsaved personal instructions and other edits in the dialog.
    // The deleted provider's cached model list is no longer available.
    fillCompany(selected.model, selected.effort);
    onChange(snapshot);
  } catch (error) {
    localText(status, String(error));
    status.hidden = false;
  } finally {
    saving = false;
    disableControls(false);
    close.disabled = false;
    if (dialog.open && status.hidden) save.focus();
  }
});

onLanguageChange(() => {
  pageTitle();
  if (!dialog.open || !snapshot) return;
  if (page === "api" && effort.options.length) fillEfforts(effort.value);
  else if (page === "general" && appLanguage.options.length) fillLanguages(snapshot, true);
});
