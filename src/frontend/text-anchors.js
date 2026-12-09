// The text given to the model and the offsets used to navigate it share the
// same whitespace normalization. Keep the original DOM text-node offsets.
export function normalizeText(text) {
  return text.replace(/\s+/gu, " ").trim();
}

export function indexText(parts) {
  const runs = [];
  let text = "";
  let space = false;
  for (const part of parts) {
    const node = typeof part === "string" ? null : part.node || part;
    const start = part.start ?? 0;
    const raw = node ? node.data.slice(start, part.end) : part;
    for (const match of raw.matchAll(/\s+|\S+/gu)) {
      const value = match[0];
      if (/^\s/u.test(value)) {
        space = true;
      } else {
        if (space && text) text += " ";
        space = false;
        const offset = text.length;
        text += value;
        if (node) runs.push({offset, length: value.length, node, start: start + match.index});
      }
    }
  }
  function at(offset) {
    let left = 0;
    let right = runs.length;
    while (left < right) {
      const mid = (left + right) >>> 1;
      const run = runs[mid];
      if (offset < run.offset) right = mid;
      else if (offset >= run.offset + run.length) left = mid + 1;
      else return [run.node, run.start + offset - run.offset];
    }
    return null;
  }
  return {
    text,
    range(start, end) {
      if (end <= start) return null;
      // Interior synthetic whitespace has no node. A range whose first or
      // last character is synthetic is not an exact display location.
      const first = at(start);
      const last = at(end - 1);
      if (!first || !last) return null;
      const range = document.createRange();
      range.setStart(first[0], first[1]);
      range.setEnd(last[0], last[1] + 1);
      return range;
    }
  };
}

function uniqueOffset(text, quote) {
  if (!quote) return -1;
  const offset = text.indexOf(quote);
  return offset < 0 || text.indexOf(quote, offset + 1) !== -1 ? -1 : offset;
}

export function resolveReference(segments, ref) {
  if (!ref.resolved) return null;
  const startIndex = segments.findIndex(segment => segment.id === ref.startId);
  const endIndex = segments.findIndex(segment => segment.id === ref.endId);
  if (startIndex < 0 || endIndex < startIndex) return null;
  const startQuote = normalizeText(ref.startQuote || "");
  const endQuote = normalizeText(ref.endQuote || "");
  const startOffset = uniqueOffset(segments[startIndex].text, startQuote);
  const endStart = uniqueOffset(segments[endIndex].text, endQuote);
  if (startOffset < 0 || endStart < 0) return null;
  if (startIndex === endIndex && endStart < startOffset + startQuote.length &&
      !(startOffset === endStart && startQuote === endQuote)) return null;
  return {startIndex, endIndex, startOffset, endOffset: endStart + endQuote.length};
}

// Group the displayed document into paragraphs, headings, cells, and other
// blocks. Inline formatting is traversed in DOM order without inserting spaces.
const blockTags = new Set([
  "address", "article", "aside", "blockquote", "caption", "dd", "div", "dl", "dt",
  "figcaption", "figure", "footer", "h1", "h2", "h3", "h4", "h5", "h6", "header",
  "li", "main", "ol", "p", "pre", "section", "table", "tbody", "td", "th",
  "thead", "tfoot", "tr", "ul"
]);

function blocks(root) {
  let parts = [];
  const entries = [];
  function flush() {
    const indexed = indexText(parts);
    if (indexed.text) entries.push({id: "b" + (entries.length + 1), ...indexed});
    parts = [];
  }
  function visit(node) {
    if (node.nodeType === Node.TEXT_NODE) {
      if (node.parentElement.matches(".plain-sheet, .manuscript-plain")) {
        // Keep a potentially large edited document in one DOM text node,
        // but expose stable nonempty source-line locations.
        for (const match of node.data.matchAll(/[^\r\n]+/gu)) {
          parts.push({node, start: match.index, end: match.index + match[0].length});
          flush();
        }
      } else {
        parts.push(node);
      }
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE || node.hidden ||
        node.matches(".reader-notice, [data-reader-label], annotation, annotation-xml")) return;
    const tag = node.localName;
    if (tag === "br") {
      parts.push(" ");
      return;
    }
    const boundary = blockTags.has(tag) || (tag === "math" && node.getAttribute("display") === "block");
    if (boundary) flush();
    for (const child of node.childNodes) visit(child);
    if (boundary) flush();
  }
  for (const child of root.childNodes) visit(child);
  flush();
  return entries;
}

// Match the exact visual text rather than using DOM mutations for highlights.
export function textController(container, root, release) {
  const entries = blocks(root);
  const segments = entries.map(({id, text}) => ({id, text}));
  const highlights = globalThis.CSS?.highlights && typeof Highlight === "function";
  let ranges = new Map();
  let disposed = false;
  let overlay;
  let frame = 0;

  function sourcePosition(rect) {
    const bounds = container.getBoundingClientRect();
    return {
      top: rect.top - bounds.top - container.clientTop + container.scrollTop,
      left: rect.left - bounds.left - container.clientLeft + container.scrollLeft
    };
  }

  function firstRect(reference) {
    return reference.ranges[0]?.getClientRects()[0];
  }

  function positions() {
    if (disposed || !container.clientHeight) return [];
    const found = [];
    for (const [index, reference] of ranges) {
      const rect = firstRect(reference);
      if (!rect) continue;
      const top = Math.max(0, Math.min(1, sourcePosition(rect).top / container.scrollHeight));
      const {startId, endId, summary} = reference.ref;
      found.push({index, top, label: summary || (startId === endId ? startId : startId + "–" + endId)});
    }
    return found;
  }

  function clearMarks() {
    if (highlights) CSS.highlights.delete("manuscript-reference");
    overlay?.remove();
    overlay = null;
  }

  function paintMarks() {
    clearMarks();
    if (!ranges.size || disposed || !container.clientHeight) return;
    const all = [...ranges.values()].flatMap(reference => reference.ranges);
    if (highlights) {
      const highlight = new Highlight();
      for (const range of all) highlight.add(range);
      CSS.highlights.set("manuscript-reference", highlight);
      return;
    }
    overlay = document.createElement("div");
    overlay.className = "manuscript-highlight-overlay";
    overlay.setAttribute("aria-hidden", "true");
    for (const range of all) {
      for (const rect of range.getClientRects()) {
        if (!rect.width || !rect.height) continue;
        const {left, top} = sourcePosition(rect);
        const mark = document.createElement("span");
        Object.assign(mark.style, {left: left + "px", top: top + "px", width: rect.width + "px", height: rect.height + "px"});
        overlay.append(mark);
      }
    }
    container.append(overlay);
  }

  function updatePositions() {
    if (disposed || frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0;
      if (disposed || !ranges.size) return;
      if (!highlights) paintMarks();
      container.dispatchEvent(new CustomEvent("referencepositions", {detail: positions()}));
    });
  }
  const observer = new ResizeObserver(updatePositions);
  observer.observe(root);
  observer.observe(container);
  root.addEventListener("load", updatePositions, true);

  return {
    async segments() {
      if (disposed) throw new Error("문서 미리보기가 변경되었습니다.");
      return segments;
    },
    async setReferences(refs) {
      if (disposed) return [];
      ranges = new Map();
      for (const [index, ref] of refs.entries()) {
        const resolved = resolveReference(segments, ref);
        if (!resolved) continue;
        const matched = [];
        for (let i = resolved.startIndex; i <= resolved.endIndex; i++) {
          const entry = entries[i];
          const start = i === resolved.startIndex ? resolved.startOffset : 0;
          const end = i === resolved.endIndex ? resolved.endOffset : entry.text.length;
          const range = entry.range(start, end);
          if (range) matched.push(range);
        }
        if (matched.length === resolved.endIndex - resolved.startIndex + 1) {
          ranges.set(index, {ref, ranges: matched});
        }
      }
      paintMarks();
      return positions();
    },
    async jump(index) {
      if (disposed || !container.clientHeight || !ranges.has(index)) return false;
      const rect = firstRect(ranges.get(index));
      if (!rect) return false;
      const {top, left} = sourcePosition(rect);
      container.scrollTop = Math.max(0, top - 24);
      if (left < container.scrollLeft || left + rect.width > container.scrollLeft + container.clientWidth) {
        container.scrollLeft = Math.max(0, left - 12);
      }
      return true;
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      observer.disconnect();
      cancelAnimationFrame(frame);
      root.removeEventListener("load", updatePositions, true);
      clearMarks();
      release();
    }
  };
}
