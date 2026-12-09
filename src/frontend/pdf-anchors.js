import { indexText, normalizeText } from "./text-anchors.js";

// PDF.js supplies both the submitted text and the selectable text layer. Keep
// their item order and line boundaries identical so IDs and quotes can be mapped.
function textItems(content) {
  return content.items.filter(item => typeof item.str === "string");
}

export function pageText(content, viewport) {
  const parts = [];
  const positions = [];
  let length = 0;
  let pendingSpace = false;
  for (const item of textItems(content)) {
    const cleaned = normalizeText(item.str);
    if (cleaned) {
      if (length && (pendingSpace || /^\s/u.test(item.str))) length++;
      const [, y] = viewport.convertToViewportPoint(item.transform[4], item.transform[5]);
      positions.push({ offset: length, y: Math.max(0, Math.min(1, y / viewport.height)) });
      length += cleaned.length;
      pendingSpace = /\s$/u.test(item.str) || item.hasEOL;
    } else if (item.str || item.hasEOL) {
      pendingSpace = true;
    }
    parts.push(item.str, item.hasEOL ? "\n" : "");
  }
  return { text: normalizeText(parts.join("")), positions };
}

export function layerText(content, layer) {
  const parts = [];
  const items = textItems(content);
  if (items.length !== layer.textDivs.length) return null;
  for (const [i, item] of items.entries()) {
    const div = layer.textDivs[i];
    if (item.str) {
      const node = div.firstChild;
      if (!node || !node.isConnected || node.textContent !== item.str) return null;
      parts.push(node);
    }
    if (item.hasEOL) parts.push("\n");
  }
  return indexText(parts);
}

export function estimateY(info, offset) {
  let y = 0;
  for (const position of info.positions) {
    if (position.offset > offset) break;
    y = position.y;
  }
  return y;
}

export function pageHighlight(sheet, ranges) {
  sheet.querySelector(".pdf-reference-layer")?.remove();
  if (!ranges.length) return;
  const layer = document.createElement("div");
  layer.className = "pdf-reference-layer";
  layer.setAttribute("aria-hidden", "true");
  const box = sheet.getBoundingClientRect();
  for (const range of ranges) {
    for (const rect of range.getClientRects()) {
      if (rect.width <= 0 || rect.height <= 0) continue;
      const mark = document.createElement("span");
      mark.style.left = rect.left - box.left + "px";
      mark.style.top = rect.top - box.top + "px";
      mark.style.width = rect.width + "px";
      mark.style.height = rect.height + "px";
      layer.append(mark);
    }
  }
  sheet.append(layer);
}
