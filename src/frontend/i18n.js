import { messages } from "./i18n-data.js";
import { criteriaMessages } from "./i18n-criteria.js";

// Korean source strings are stable translation keys. The UI locale is
// independent of the languages requested for analysis and final review.
const order = ["en", "ja", "es", "fr", "de", "pt", "it", "ru", "id"];
const supported = new Set(["ko", ...order]);
const listeners = new Set();
let language = "en";

const formattedErrors = [
  [/^모델 목록을 조회할 수 없습니다 \(HTTP (\d+)\)\.$/, "모델 목록을 조회할 수 없습니다 (HTTP {status}).", "status"],
  [/^검토 요청 실패 \(HTTP (\d+)\)$/, "검토 요청 실패 (HTTP {status})", "status"],
  [/^검토 결과 형식 불일치 \((.+)\)$/, "검토 결과 형식 불일치 ({reason})", "reason"],
];

export function getLanguage() { return language; }

export function t(source, params = {}) {
  const key = String(source ?? "");
  let translated = key;
  if (language !== "ko") {
    const index = order.indexOf(language);
    const rawKey = key.startsWith("Error: ") ? key.slice(7) : key;
    const entry = messages[rawKey] || criteriaMessages[rawKey];
    translated = entry?.[index] || key;
    // Error objects stringify with an English prefix even when the backend
    // message is a localized source phrase.
    if (translated === key) {
      for (const [pattern, label, name] of formattedErrors) {
        const match = rawKey.match(pattern);
        if (match && messages[label]?.[index]) {
          return t(label, {...params, [name]: name === "reason" ? t(match[1]) : match[1]});
        }
      }
    }
  }
  return translated.replace(/\{([a-zA-Z\d_]+)\}/g, (whole, name) =>
    Object.hasOwn(params, name) ? String(params[name]) : whole);
}

const attributes = [
  ["data-i18n-title", "title"],
  ["data-i18n-label", "aria-label"],
  ["data-i18n-placeholder", "placeholder"],
];
const selector = ["[data-i18n]", ...attributes.map(([key]) => "[" + key + "]")].join(",");

export function translateDOM(root = document) {
  const nodes = [...root.querySelectorAll(selector)];
  if (root.matches?.(selector)) nodes.unshift(root);
  for (const node of nodes) {
    if (node.hasAttribute("data-i18n")) node.textContent = t(node.getAttribute("data-i18n"));
    for (const [key, attribute] of attributes) {
      if (node.hasAttribute(key)) node.setAttribute(attribute, t(node.getAttribute(key)));
    }
  }
  // Template content doesn't participate in document.querySelectorAll.
  for (const template of root.querySelectorAll("template")) translateDOM(template.content);
}

function applyLanguage() {
  document.documentElement.lang = language;
  translateDOM(document);
  // The HTML title and the native window title are separate in Wails.
  window.runtime?.WindowSetTitle?.(t("논문 검토"));
}

export function setLanguage(next) {
  const chosen = supported.has(next) ? next : "en";
  if (language === chosen) return;
  language = chosen;
  applyLanguage();
  for (const listener of listeners) listener(language);
}

export function onLanguageChange(listener) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

applyLanguage();
