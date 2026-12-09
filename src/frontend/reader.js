import { textController } from "./text-anchors.js";
import {t} from "./i18n.js";

function plainPage(container, text, message = "") {
  const page = document.createElement("article");
  page.className = "plain-sheet";
  if (message) {
    const notice = document.createElement("p");
    notice.className = "reader-notice";
    notice.dataset.i18n = message;
    notice.textContent = t(message);
    page.append(notice);
  }
  page.append(document.createTextNode(text));
  container.replaceChildren(page);
  return textController(container, page, () => page.remove());
}

// Load the renderer for the chosen format. A replaced view must never paint
// over the next paper, even when a module or PDF page is still loading.
export function renderDocument(container, paper) {
  container.replaceChildren();
  container.scrollTop = 0;
  let active = true;
  let controller;
  function fallback(reason) {
    if (!active) return;
    const message = typeof reason === "string" ? reason : "문서를 표시할 수 없습니다.";
    controller?.dispose();
    controller = plainPage(container, paper.text, paper.text ? "텍스트 보기" : message);
    container.dispatchEvent(new CustomEvent("referencepositions", {detail: []}));
  }
  async function render() {
    if (paper.plain) {
      controller = plainPage(container, paper.text);
    } else if (paper.pdfURL) {
      const {renderPDF} = await import("./pdf-reader.js");
      if (active) controller = renderPDF(container, paper.pdfURL, fallback);
    } else {
      const {renderManuscript} = await import("./manuscript.js");
      if (active) {
        const release = renderManuscript(container, paper);
        controller = textController(container, container.firstElementChild, release);
      }
    }
  }
  const ready = render().catch(fallback);

  async function use(operation) {
    await ready;
    if (!active) throw new Error("문서 미리보기가 변경되었습니다.");
    const original = controller;
    try {
      return await operation(original);
    } catch (error) {
      // A PDF with an unsupported encoding may switch to its text preview
      // while the caller is awaiting the initial indexing operation.
      if (active && controller !== original) return operation(controller);
      throw error;
    }
  }

  return {
    segments: () => use(view => view.segments()),
    setReferences: refs => use(view => view.setReferences(refs)),
    jump: index => use(view => view.jump(index)),
    dispose() {
      active = false;
      controller?.dispose();
    }
  };
}
