import {t} from "./i18n.js";

const word = new Set(["http://schemas.openxmlformats.org/wordprocessingml/2006/main", "http://purl.oclc.org/ooxml/wordprocessingml/main"]);
const omml = new Set(["http://schemas.openxmlformats.org/officeDocument/2006/math", "http://purl.oclc.org/ooxml/officeDocument/math"]);
const mathNS = "http://www.w3.org/1998/Math/MathML";
const child = (node, name) => Array.from(node.children).find(el => el.localName === name);
const attribute = (node, name) => node && Array.from(node.attributes).find(a => a.localName === name)?.value;
const prop = (node, name) => attribute(child(node, name), "val");

// Import only the structure and text we render. Package elements, attributes
// and relationship URLs never become live HTML.
function mathNode(source, depth = 0) {
  if (depth > 100) throw new Error("수식 구조가 너무 깊습니다.");
  const make = (tag, ...children) => {
    const el = document.createElementNS(mathNS, tag);
    el.append(...children);
    return el;
  };
  const group = name => {
    const n = child(source, name);
    return n ? mathNode(n, depth + 1) : make("mrow");
  };
  switch (source.localName) {
    case "t": return make("mtext", source.textContent);
    case "f": return make("mfrac", group("num"), group("den"));
    case "sSub": return make("msub", group("e"), group("sub"));
    case "sSup": return make("msup", group("e"), group("sup"));
    case "sSubSup": return make("msubsup", group("e"), group("sub"), group("sup"));
    case "rad": return child(source, "deg")?.textContent
      ? make("mroot", group("e"), group("deg")) : make("msqrt", group("e"));
    case "d": {
      const pr = child(source, "dPr");
      return make("mrow", make("mo", (pr && prop(pr, "begChr")) ?? "("), group("e"), make("mo", (pr && prop(pr, "endChr")) ?? ")"));
    }
    case "nary": {
      const pr = child(source, "naryPr");
      const op = make("mo", (pr && prop(pr, "chr")) || "∫");
      return make("mrow", make("munderover", op, group("sub"), group("sup")), group("e"));
    }
    case "m": return make("mtable", ...Array.from(source.children).filter(el => el.localName === "mr").map(el => mathNode(el, depth + 1)));
    case "mr": return make("mtr", ...Array.from(source.children).filter(el => el.localName === "e").map(el => make("mtd", mathNode(el, depth + 1))));
    default: return make("mrow", ...Array.from(source.children)
      .filter(el => omml.has(el.namespaceURI) && !el.localName.endsWith("Pr")).map(el => mathNode(el, depth + 1)));
  }
}

function renderPart(xml, parent, pictures) {
  if (!xml) return;
  const root = new DOMParser().parseFromString(xml, "application/xml").documentElement;
  if (root.localName === "parsererror") throw new Error("Word 문서를 표시할 수 없습니다.");
  function walk(node, target, depth) {
    if (depth > 100) throw new Error("Word 문서 구조가 너무 깊습니다.");
    const name = node.localName;
    if (omml.has(node.namespaceURI) && (name === "oMath" || name === "oMathPara" || name === "r")) {
      const math = document.createElementNS(mathNS, "math");
      if (name === "oMathPara") math.setAttribute("display", "block");
      math.append(mathNode(node));
      target.append(math);
      return;
    }
    if (!word.has(node.namespaceURI)) return;
    function content(element) {
      for (const nested of node.children) walk(nested, element, depth + 1);
    }
    function wrap(tag, cls) {
      const el = document.createElement(tag);
      if (cls) el.className = cls;
      content(el);
      target.append(el);
    }
    switch (name) {
      case "document": case "body": case "ins": case "moveTo": case "sdt": case "sdtContent":
      case "hyperlink": case "smartTag": case "fldSimple": case "footnotes": case "endnotes":
        content(target); break;
      case "footnote": case "endnote":
        if (!attribute(node, "type")) content(target);
        break;
      case "p": {
        const pr = child(node, "pPr");
        const style = pr ? prop(pr, "pStyle") || "" : "";
        const heading = style.match(/^(?:heading|제목)\s*([1-6])$/i);
        const outline = pr ? prop(pr, "outlineLvl") : null;
        const title = /^(?:title|제목)$/i.test(style);
        const level = heading ? Number(heading[1]) : /^[0-5]$/.test(outline) ? Number(outline) + 1 : 0;
        const tag = title ? "h1" : level ? "h" + Math.min(6, level + 1) : "p";
        const paragraph = document.createElement(tag);
        if (pr && child(pr, "numPr")) paragraph.classList.add("word-item");
        if (pr && prop(pr, "jc") === "center") paragraph.classList.add("centered");
        content(paragraph);
        target.append(paragraph);
        break;
      }
      case "r": {
        const pr = child(node, "rPr");
        const on = n => pr && child(pr, n) && !["0", "false", "off"].includes(prop(pr, n));
        let inner = target;
        for (const tag of [on("b") && "strong", on("i") && "em", pr && ({superscript:"sup",subscript:"sub"})[prop(pr, "vertAlign")]]) {
          if (tag) { const next = document.createElement(tag); inner.append(next); inner = next; }
        }
        content(inner);
        break;
      }
      case "t": target.append(node.textContent); break;
      case "br": case "cr": target.append(document.createElement("br")); break;
      case "tab": target.append("\u2003"); break;
      case "tbl": wrap("table"); break;
      case "tr": wrap("tr"); break;
      case "tc": wrap("td"); break;
      case "footnoteReference": case "endnoteReference": {
        const ref = document.createElement("sup");
        ref.textContent = attribute(node, "id") || "";
        target.append(ref);
        break;
      }
      case "drawing": {
        const link = node.getElementsByTagNameNS("*", "blip")[0];
        const id = attribute(link, "embed");
        if (!id || !pictures.has(id)) break;
        const img = document.createElement("img");
        img.src = pictures.get(id);
        img.alt = attribute(node.getElementsByTagNameNS("*", "docPr")[0], "descr") || "";
        img.loading = "lazy";
        target.append(img);
        break;
      }
    }
  }
  walk(root, parent, 0);
}

export function renderWord(sheet, preview, pictures) {
  for (const [id, pic] of Object.entries(preview.images || {})) {
    if (!["image/jpeg", "image/png", "image/gif"].includes(pic.type)) continue;
    const bytes = Uint8Array.from(atob(pic.data), c => c.charCodeAt(0));
    pictures.set(id, URL.createObjectURL(new Blob([bytes], {type: pic.type})));
  }
  renderPart(preview.document, sheet, pictures);
  for (const [part, title] of [[preview.footnotes, "각주"], [preview.endnotes, "미주"]]) {
    if (!part) continue;
    const notes = document.createElement("section");
    renderPart(part, notes, new Map());
    if (!notes.textContent.trim()) continue;
    const heading = document.createElement("h2");
    // This is a UI-generated label, not a heading in the original manuscript.
    heading.dataset.readerLabel = "";
    heading.dataset.i18n = title;
    heading.textContent = t(title);
    sheet.append(heading, notes);
  }
}
