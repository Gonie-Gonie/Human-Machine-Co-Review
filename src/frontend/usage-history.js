import { backend } from "./settings.js";
import {t, onLanguageChange} from "./i18n.js";

const stages = ["analysis", "draft", "polish"];
const integer = new Intl.NumberFormat("en-US", {maximumFractionDigits: 0});
const currency = new Intl.NumberFormat("en-US", {
  style: "currency", currency: "USD", minimumFractionDigits: 4, maximumFractionDigits: 4
});
const effortLabels = {
  default: "기본", none: "없음", minimal: "최소", low: "낮음",
  medium: "중간", high: "높음", xhigh: "매우 높음", max: "최대"
};
const field = (value, key) => Number.isFinite(Number(value?.[key])) ? Math.max(0, Number(value[key])) : 0;
const zero = () => ({calls: 0, tokens: 0, unknownTokens: 0, costUSD: 0, unknownCosts: 0});

function addMetric(sum, value) {
  for (const key of Object.keys(sum)) sum[key] += field(value, key);
  return sum;
}

function localDate(value) {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return {date: "", display: "—"};
  const two = number => String(number).padStart(2, "0");
  const day = date.getFullYear() + "-" + two(date.getMonth() + 1) + "-" + two(date.getDate());
  return {date: day, display: day + "\n" + two(date.getHours()) + ":" + two(date.getMinutes())};
}

function cell(tag, value, className) {
  const node = document.createElement(tag);
  node.textContent = value;
  if (className) node.className = className;
  return node;
}

function valueCell(metric, key, unknownKey, formatter, label) {
  const count = field(metric, "calls"), unknown = field(metric, unknownKey), value = field(metric, key);
  const unavailable = unknown > 0 && unknown >= count && value === 0;
  const display = unavailable ? "—" : formatter(value) + (unknown ? " + ?" : "");
  const node = cell("td", display, unknown ? "usage-unknown" : "");
  if (unknown) node.title = t("{label} 미확인 요청 {count}회", {label:t(label), count:integer.format(unknown)});
  return node;
}

function costText(value) {
  return currency.format(value);
}

function metricCells(row, metric, showCalls = true) {
  if (showCalls) row.append(cell("td", integer.format(field(metric, "calls"))));
  row.append(valueCell(metric, "tokens", "unknownTokens", v => integer.format(v), "토큰"),
    valueCell(metric, "costUSD", "unknownCosts", costText, "비용"));
}

export function createUsageHistory() {
  const dialog = document.querySelector("#usage-dialog");
  const body = document.querySelector("#usage-rows");
  const footer = document.querySelector("#usage-total");
  const from = document.querySelector("#usage-from");
  const through = document.querySelector("#usage-through");
  const clear = document.querySelector("#usage-clear-period");
  const warning = document.querySelector("#usage-warning");
  let sessions = [], loadSequence = 0, loading = false, loadWarning = "";

  function render() {
    const start = from.value, end = through.value, invalid = start && end && start > end;
    clear.disabled = !start && !end;
    warning.textContent = t(invalid ? "기간을 확인하세요." : loadWarning);
    warning.hidden = !warning.textContent;
    const visible = invalid ? [] : sessions.filter(session => {
      const day = localDate(session.openedAt).date;
      return (!start || day >= start) && (!end || day <= end);
    });
    const rows = document.createDocumentFragment();
    const sum = Object.fromEntries(stages.map(stage => [stage, zero()]));
    for (const session of visible) {
      const row = document.createElement("tr");
      const date = cell("td", localDate(session.openedAt).display, "usage-date");
      const name = cell("td", session.document || "—", "usage-document");
      name.title = session.document || "";
      const models = Array.isArray(session.models) ? session.models : [];
      const model = cell("td", models.map(item => item.model).filter(Boolean).join("\n") || "—", "usage-model");
      const effort = cell("td", models.map(item => t(effortLabels[item.effort] || item.effort || "—")).join("\n") || "—", "usage-effort");
      row.append(date, name, model, effort);
      const total = zero();
      for (const stage of stages) {
        metricCells(row, session[stage]);
        addMetric(sum[stage], session[stage]);
        addMetric(total, session[stage]);
      }
      metricCells(row, total, false);
      rows.append(row);
    }
    if (!visible.length) {
      const row = document.createElement("tr");
      const empty = cell("td", t(loading ? "불러오는 중…" : "사용 내역 없음"), "usage-empty");
      empty.colSpan = 15;
      row.append(empty);
      rows.append(row);
    }
    body.replaceChildren(rows);
    const totalRow = document.createElement("tr");
    const title = cell("th", t("합계"));
    title.colSpan = 4;
    title.scope = "row";
    totalRow.append(title);
    const total = zero();
    for (const stage of stages) {
      metricCells(totalRow, sum[stage]);
      addMetric(total, sum[stage]);
    }
    metricCells(totalRow, total, false);
    footer.replaceChildren(totalRow);
  }

  async function refresh() {
    if (!dialog.open) return;
    const id = ++loadSequence;
    loading = true;
    loadWarning = "";
    render();
    try {
      const history = await backend().GetUsageHistory();
      if (id !== loadSequence || !dialog.open) return;
      sessions = Array.isArray(history?.sessions) ? [...history.sessions].sort((a, b) =>
        new Date(b.openedAt) - new Date(a.openedAt)) : [];
      loadWarning = history?.warning || "";
    } catch (error) {
      if (id !== loadSequence || !dialog.open) return;
      sessions = [];
      loadWarning = String(error);
    } finally {
      if (id === loadSequence && dialog.open) {
        loading = false;
        render();
      }
    }
  }

  function close() {
    loadSequence++;
    dialog.close();
  }

  document.querySelector("#open-usage").addEventListener("click", () => {
    if (dialog.open) return;
    dialog.showModal();
    refresh();
  });
  document.querySelector("#close-usage").addEventListener("click", close);
  dialog.addEventListener("cancel", event => { event.preventDefault(); close(); });
  from.addEventListener("input", render);
  through.addEventListener("input", render);
  clear.addEventListener("click", () => { from.value = through.value = ""; render(); });
  onLanguageChange(() => {
    const top = body.scrollTop;
    render();
    body.scrollTop = top;
  });
  render();
  return {refreshIfOpen: refresh};
}
