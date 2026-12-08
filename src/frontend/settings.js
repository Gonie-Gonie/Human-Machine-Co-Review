const dialog = document.querySelector("#settings-dialog");
const fields = document.querySelector("#settings-fields");
const company = document.querySelector("#provider");
const model = document.querySelector("#model");
const effort = document.querySelector("#effort");
const key = document.querySelector("#api-key");
const remove = document.querySelector("#remove-key");
const save = document.querySelector("#save-settings");
const close = document.querySelector("#close-settings");
const status = document.querySelector("#settings-status");
const levels = {
  default: "기본", none: "없음", minimal: "최소", low: "낮음",
  medium: "중간", high: "높음", xhigh: "매우 높음", max: "최대",
};
let snapshot;
let onChange;
let saving = false;
let loadID = 0;

export function backend() {
  const app = window.go?.main?.App;
  if (!app) throw new Error("앱 연결을 준비 중입니다. 잠시 뒤 다시 시도하세요.");
  return app;
}

function selectOptions(select, entries, preferred) {
  select.replaceChildren(...entries.map(([value, label]) => new Option(label, value)));
  if (entries.some(([value]) => value === preferred)) select.value = preferred;
}

function fillEfforts(preferred) {
  const p = snapshot.providers.find(p => p.id === company.value);
  const m = p.models.find(m => m.id === model.value);
  selectOptions(effort, m.efforts.map(value => [value, levels[value] || value]), preferred);
}

function fillCompany(preferredModel, preferredEffort) {
  const p = snapshot.providers.find(p => p.id === company.value);
  selectOptions(model, p.models.map(m => [m.id, m.name]), preferredModel);
  fillEfforts(preferredEffort);
  key.value = "";
  key.disabled = false;
  remove.checked = false;
  const saved = snapshot.hasKey[company.value];
  document.querySelector("#key-status").textContent = saved ? "저장됨" : "";
  key.placeholder = saved ? "새 키로 교체" : "";
  document.querySelector("#remove-row").hidden = !saved;
}

company.addEventListener("change", () => {
  const current = snapshot.selection;
  if (company.value === current.provider) fillCompany(current.model, current.effort);
  else fillCompany(undefined, "default");
});
model.addEventListener("change", () => fillEfforts("default"));
remove.addEventListener("change", () => {
  key.value = "";
  key.disabled = remove.checked;
});
function closeDialog() {
  loadID++;
  key.value = "";
  remove.checked = false;
  dialog.close();
}
close.addEventListener("click", closeDialog);
dialog.addEventListener("cancel", event => {
  event.preventDefault();
  if (!saving) closeDialog();
});

export async function openSettings(changed) {
  onChange = changed;
  const id = ++loadID;
  key.value = "";
  fields.disabled = save.disabled = true;
  status.hidden = true;
  dialog.showModal();
  try {
    const data = await backend().GetSettings();
    if (id !== loadID) return;
    snapshot = data;
    onChange(data);
    selectOptions(company, data.providers.map(p => [p.id, p.name]), data.selection.provider);
    fillCompany(data.selection.model, data.selection.effort);
    fields.disabled = save.disabled = false;
    company.focus();
  } catch (error) {
    if (id !== loadID) return;
    status.textContent = String(error);
    status.hidden = false;
  }
}

save.addEventListener("click", async () => {
  if (saving || fields.disabled) return;
  saving = true;
  status.hidden = true;
  fields.disabled = close.disabled = save.disabled = true;
  try {
    const selected = {provider: company.value, model: model.value, effort: effort.value};
    const pending = backend().SaveSettings(selected, key.value, remove.checked);
    key.value = "";
    snapshot = await pending;
    onChange(snapshot);
    closeDialog();
  } catch (error) {
    status.textContent = String(error);
    status.hidden = false;
  } finally {
    key.value = "";
    saving = false;
    fields.disabled = close.disabled = save.disabled = false;
  }
});
