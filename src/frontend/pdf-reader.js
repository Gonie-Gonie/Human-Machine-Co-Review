import { resolveReference } from "./text-anchors.js";
import { pageText, layerText, estimateY, pageHighlight } from "./pdf-anchors.js";
import {t, onLanguageChange} from "./i18n.js";

const assets = new URL("./vendor/pdfjs/", import.meta.url);
const maxPages = 300;
const maxCanvasPixels = 4_000_000;

// Only the current, locally selected manuscript is served by the Go asset handler.
export function renderPDF(container, url, onError) {
  const stack = document.createElement("div");
  stack.className = "pdf-pages";
  container.replaceChildren(stack);
  container.scrollTo(0, 0);

  const visible = new Set();
  const jobs = new Map();
  const pageInfo = new Map();
  const sheets = [];
  let pdfjs, loading, doc, observer;
  let disposed = false;
  let queue = Promise.resolve();
  let indexed;
  let references = [];
  let selectionID = 0;
  let zoom = 1;
  let width = 0;
  const stopLanguageListener = onLanguageChange(() => {
    if (disposed) return;
    for (const sheet of sheets) sheet.setAttribute("aria-label", t("{count}쪽", {count:sheet.dataset.page}));
    publishPositions();
  });

  function release(sheet) {
    const job = jobs.get(sheet);
    if (!job) return;
    jobs.delete(sheet);
    job.render?.cancel();
    job.text?.cancel();
    job.page?.cleanup();
    if (job.canvas) job.canvas.width = job.canvas.height = 0;
    sheet.replaceChildren();
  }

  async function paint(sheet, job) {
    if (jobs.get(sheet) !== job) return;
    const page = await doc.getPage(Number(sheet.dataset.page));
    if (jobs.get(sheet) !== job) return;
    job.page = page;
    const original = page.getViewport({ scale: 1 });
    if (!(original.width > 0 && original.height > 0)) throw new Error();
    sheet.style.aspectRatio = original.width + " / " + original.height;
    const viewport = page.getViewport({ scale: width / original.width });
    const ratio = Math.min(window.devicePixelRatio || 1, 2,
      Math.sqrt(maxCanvasPixels / (viewport.width * viewport.height)),
      8192 / Math.max(viewport.width, viewport.height));
    const canvas = document.createElement("canvas");
    job.canvas = canvas;
    canvas.width = Math.max(1, Math.round(viewport.width * ratio));
    canvas.height = Math.max(1, Math.round(viewport.height * ratio));
    canvas.setAttribute("aria-hidden", "true");
    sheet.replaceChildren(canvas);
    // Paint annotation appearances but never create action links or execute PDF scripts.
    job.render = page.render({ canvas, viewport, transform: [ratio, 0, 0, ratio, 0, 0] });
    await job.render.promise;
    if (jobs.get(sheet) !== job) return;
    const text = document.createElement("div");
    text.className = "pdf-text-layer";
    text.style.setProperty("--total-scale-factor", viewport.scale * viewport.userUnit);
    sheet.append(text);
    // Use one text extraction for the layer and its index. No rasterization
    // is required for text indexing of other pages.
    try {
      const content = await page.getTextContent();
      if (jobs.get(sheet) !== job) return;
      const number = Number(sheet.dataset.page);
      if (!pageInfo.has(number)) pageInfo.set(number, pageText(content, original));
      job.text = new pdfjs.TextLayer({ container: text, viewport, textContentSource: content });
      await job.text.render();
      if (jobs.get(sheet) !== job) return;
      job.index = layerText(content, job.text);
      markPage(sheet, job);
      publishPositions();
    } catch {
      // A faulty character map need not hide the rasterized original.
      text.remove();
    }
  }

  function schedule(sheet) {
    release(sheet);
    const job = {};
    jobs.set(sheet, job);
    // Serialize paints. Fast scrolling can invalidate queued pages before they allocate a canvas.
    queue = job.promise = queue.then(() => paint(sheet, job)).catch(() => {
      if (jobs.get(sheet) === job) fail("PDF 페이지를 표시할 수 없습니다.");
    });
  }

  function setWidth() {
    const next = Math.max(1, Math.floor((container.clientWidth - 24) * zoom));
    if (next === width) return;
    width = next;
    stack.style.width = width + "px";
    for (const sheet of visible) schedule(sheet);
    publishPositions();
  }

  function changeZoom(next, anchorX, anchorY) {
    const previous = zoom;
    zoom = Math.min(4, Math.max(0.75, next));
    if (zoom === previous) return;
    const left = (container.scrollLeft + anchorX) * zoom / previous - anchorX;
    const top = (container.scrollTop + anchorY) * zoom / previous - anchorY;
    setWidth();
    container.scrollTo(left, top);
  }

  function wheel(event) {
    if (!event.ctrlKey || !event.deltaY) return;
    event.preventDefault();
    const box = container.getBoundingClientRect();
    changeZoom(zoom * (event.deltaY < 0 ? 1.15 : 1 / 1.15), event.clientX - box.left, event.clientY - box.top);
  }

  function keydown(event) {
    if (!event.ctrlKey || !["+", "=", "-", "0"].includes(event.key)) return;
    event.preventDefault();
    const next = event.key === "0" ? 1 : zoom * (event.key === "-" ? 1 / 1.25 : 1.25);
    changeZoom(next, container.clientWidth / 2, container.clientHeight / 2);
  }

  const resize = new ResizeObserver(setWidth);
  resize.observe(container);
  setWidth();
  container.addEventListener("wheel", wheel, { passive: false });
  container.addEventListener("keydown", keydown);

  function dispose() {
    if (disposed) return;
    disposed = true;
    if (typeof stopLanguageListener === "function") stopLanguageListener();
    selectionID++;
    references = [];
    resize.disconnect();
    observer?.disconnect();
    container.removeEventListener("wheel", wheel);
    container.removeEventListener("keydown", keydown);
    for (const sheet of jobs.keys()) release(sheet);
    visible.clear();
    pageInfo.clear();
    void loading?.destroy().catch(() => {});
    stack.remove();
  }

  function fail(message) {
    if (disposed) return;
    dispose();
    if (onError) onError(message);
    else {
      const notice = document.createElement("p");
      notice.dataset.i18n = message;
      notice.textContent = t(message);
      container.replaceChildren(notice);
    }
  }

  async function open() {
    const local = new URL(url, document.baseURI);
    if (local.origin !== location.origin || !local.pathname.startsWith("/paper-preview/")) throw new Error();
    pdfjs = await import("./vendor/pdfjs/pdf.min.mjs");
    if (disposed) return;
    pdfjs.GlobalWorkerOptions.workerSrc = new URL("pdf.worker.min.mjs", assets).href;
    loading = pdfjs.getDocument({
      url: local.href,
      cMapUrl: new URL("cmaps/", assets).href, cMapPacked: true,
      standardFontDataUrl: new URL("standard_fonts/", assets).href,
      iccUrl: new URL("iccs/", assets).href, wasmUrl: new URL("wasm/", assets).href,
      useWasm: false, enableXfa: false, canvasMaxAreaInBytes: 32 << 20,
      verbosity: pdfjs.VerbosityLevel.ERRORS,
    });
    doc = await loading.promise;
    if (disposed) return;
    if (doc.numPages > maxPages) throw new Error("page limit");
    const first = await doc.getPage(1);
    if (disposed) return;
    const size = first.getViewport({ scale: 1 });
    observer = new IntersectionObserver(entries => {
      if (disposed) return;
      for (const { target, isIntersecting } of entries) {
        if (isIntersecting) {
          visible.add(target);
          if (!jobs.has(target)) schedule(target);
        } else {
          visible.delete(target);
          release(target);
        }
      }
    }, { root: container, rootMargin: "160px 0px" });
    const fragment = document.createDocumentFragment();
    for (let number = 1; number <= doc.numPages; number++) {
      const sheet = document.createElement("section");
      sheet.className = "pdf-sheet";
      sheet.dataset.page = number;
      sheet.setAttribute("aria-label", t("{count}쪽", {count:number}));
      sheet.style.aspectRatio = size.width + " / " + size.height;
      sheets.push(sheet);
      fragment.append(sheet);
      observer.observe(sheet);
    }
    stack.append(fragment);
  }

  const ready = open().then(() => !disposed).catch(error => {
    fail(error.message === "page limit" ? "PDF를 300쪽 이하로 나누어 여세요." :
      error.name === "PasswordException" ? "잠금을 해제한 PDF를 여세요." : "PDF를 표시할 수 없습니다.");
    return false;
  });

  async function indexDocument() {
    if (!await ready || disposed) throw new Error("PDF 본문을 읽을 수 없습니다.");
    const result = [];
    let totalBytes = 0;
    const encoder = new TextEncoder();
    for (let number = 1; number <= doc.numPages; number++) {
      if (disposed) throw new Error("PDF 보기가 닫혔습니다.");
      let info = pageInfo.get(number);
      if (!info) {
        const page = await doc.getPage(number);
        const size = page.getViewport({ scale: 1 });
        const content = await page.getTextContent();
        if (disposed) throw new Error("PDF 보기가 닫혔습니다.");
        info = pageText(content, size);
        pageInfo.set(number, info);
        sheets[number - 1].style.aspectRatio = size.width + " / " + size.height;
      }
      if (!info.text) continue;
      totalBytes += encoder.encode(info.text).byteLength;
      if (totalBytes > 1 << 20) throw new Error("본문을 1 MiB 이하로 줄이세요.");
      result.push({ id: "p" + number, text: info.text });
    }
    if (!result.length) throw new Error("PDF에 분석할 텍스트가 없습니다.");
    return result;
  }

  function segments() {
    if (!indexed) indexed = indexDocument().catch(error => {
      indexed = undefined;
      throw error;
    });
    return indexed;
  }

  function rangeOnPage(reference, number, job) {
    const info = pageInfo.get(number);
    // If the displayed text layer differs from the submitted index, never
    // apply an offset to a different passage.
    if (!info?.text || job?.index?.text !== info.text) return null;
    if (number < reference.startPage || number > reference.endPage) return null;
    const start = number === reference.startPage ? reference.startOffset : 0;
    const end = number === reference.endPage ? reference.endOffset : info.text.length;
    return job.index.range(start, end);
  }

  function markPage(sheet, job) {
    const number = Number(sheet.dataset.page);
    const rect = sheet.getBoundingClientRect();
    const ranges = [];
    for (const reference of references) {
      const range = rangeOnPage(reference, number, job);
      if (!range) continue;
      ranges.push(range);
      if (number === reference.startPage) {
        const first = Array.from(range.getClientRects()).find(r => r.width && r.height);
        if (first && rect.height) reference.startY = Math.max(0, Math.min(1, (first.top - rect.top) / rect.height));
      }
    }
    pageHighlight(sheet, ranges);
  }

  function documentY(reference) {
    const sheet = sheets[reference.startPage - 1];
    const box = sheet.getBoundingClientRect();
    return container.scrollTop + box.top - container.getBoundingClientRect().top + reference.startY * box.height;
  }

  function positions() {
    return references.map(reference => ({
      index: reference.index,
      top: Math.max(0, Math.min(1, documentY(reference) / Math.max(1, container.scrollHeight))),
      label: reference.startPage === reference.endPage
        ? t("{count}쪽", {count:reference.startPage})
        : t("{start}–{end}쪽", {start:reference.startPage, end:reference.endPage}),
    }));
  }

  function publishPositions() {
    if (references.length) container.dispatchEvent(new CustomEvent("referencepositions", { detail: positions() }));
  }

  async function setReferences(refs) {
    const id = ++selectionID;
    references = [];
    for (const [sheet, job] of jobs) markPage(sheet, job);
    if (disposed || !refs.length) return [];
    const all = await segments();
    if (disposed || id !== selectionID) return [];
    references = refs.flatMap((ref, index) => {
      const resolved = ref.resolved ? resolveReference(all, ref) : null;
      if (!resolved) return [];
      const number = ix => Number(all[ix].id.slice(1));
      const startPage = number(resolved.startIndex);
      return [{
        index, startPage, endPage: number(resolved.endIndex),
        startOffset: resolved.startOffset, endOffset: resolved.endOffset,
        startY: estimateY(pageInfo.get(startPage), resolved.startOffset),
      }];
    });
    for (const [sheet, job] of jobs) markPage(sheet, job);
    return positions();
  }

  async function jump(index) {
    const reference = references.find(ref => ref.index === index);
    if (disposed || !reference) return false;
    const id = selectionID;
    const sheet = sheets[reference.startPage - 1];
    const align = y => container.scrollTo({ top: Math.max(0, y - container.clientHeight * 0.2), behavior: "instant" });
    align(documentY(reference));
    if (!jobs.has(sheet)) schedule(sheet);
    await jobs.get(sheet)?.promise;
    if (disposed || id !== selectionID || !references.includes(reference)) return false;
    const job = jobs.get(sheet);
    const range = rangeOnPage(reference, reference.startPage, job);
    const first = range && Array.from(range.getClientRects()).find(r => r.width && r.height);
    if (!first) return false;
    const pane = container.getBoundingClientRect();
    align(container.scrollTop + first.top - pane.top);
    if (first.left < pane.left || first.right > pane.right) {
      container.scrollLeft += first.left - pane.left - 12;
    }
    return true;
  }

  return { dispose, segments, setReferences, jump };
}
