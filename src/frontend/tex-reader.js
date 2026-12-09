import temml from "./vendor/temml/temml.min.js";

const headings = {part:"h2", chapter:"h2", section:"h2", subsection:"h3", subsubsection:"h4", paragraph:"h4", subparagraph:"h5"};
const fontCommands = {textbf:"strong", emph:"em", textit:"em", texttt:"code", textsuperscript:"sup", textsubscript:"sub", underline:"u"};
const equations = new Set(["equation", "displaymath", "align", "alignat", "gather", "multline", "flalign"]);

function group(source, index, opening = "{", closing = "}") {
  while (/\s/.test(source[index] || "!")) index++;
  if (source[index] !== opening) return null;
  const start = ++index;
  let depth = 1;
  for (; index < source.length; index++) {
    if (source[index] === "\\") { index++; continue; }
    if (source[index] === opening) depth++;
    if (source[index] === closing && --depth === 0) return {text:source.slice(start, index), end:index+1};
  }
  return null;
}

function math(source, display) {
  const el = document.createElement(display ? "div" : "span");
  if (display) el.className = "equation";
  try {
    if (source.length > 16384) throw new Error("long equation");
    temml.render(source, el, {displayMode:display, trust:false, throwOnError:true, maxExpand:200, maxSize:[20, 20]});
  } catch {
    el.classList.add("literal-math");
    el.textContent = source;
  }
  return el;
}

// Read the common typesetting constructs directly. User macros, packages and
// include directives are never invoked, and no file or URL is resolved.
function layout(source, target, metadata, depth = 0, inline = false) {
  if (depth >= 32) { target.append(source); return; }
  let line = inline ? target : null;
  const paragraph = () => {
    if (!line) { line = document.createElement("p"); target.append(line); }
    return line;
  };
  const addBlock = (tag, content) => {
    line = inline ? target : null;
    const el = document.createElement(tag);
    layout(content, el, metadata, depth+1, true);
    target.append(el);
  };
  let i = 0;
  const take = (open = "{", close = "}") => {
    const found = group(source, i, open, close);
    if (found) i = found.end;
    return found?.text ?? "";
  };
  const command = /[a-zA-Z@]+\*?|[\s\S]/y;
  const text = /[^\\$~{}\n]+/y;
  while (i < source.length) {
    const c = source[i++];
    if (c === "\n") {
      let next = i;
      while (source[next] === " " || source[next] === "\t") next++;
      if (source[next] === "\n" && !inline) { line = null; i = next+1; }
      else if (line) line.append(" ");
      continue;
    }
    if (c === "~") { paragraph().append("\u00a0"); continue; }
    if (c === "{" || c === "}") continue;
    if (c === "$") {
      const display = source[i] === "$";
      if (display) i++;
      const delimiter = display ? "$$" : "$";
      let end = source.indexOf(delimiter, i);
      while (end > i && source[end-1] === "\\") end = source.indexOf(delimiter, end+delimiter.length);
      if (end < 0) { paragraph().append(delimiter); continue; }
      const el = math(source.slice(i, end), display);
      if (display && !inline) { target.append(el); line = null; } else paragraph().append(el);
      i = end+delimiter.length;
      continue;
    }
    if (c !== "\\") {
      text.lastIndex = i-1;
      const token = text.exec(source)[0];
      if (token.trim() || line) paragraph().append(token.replace(/---/g,"—").replace(/--/g,"–").replace(/``/g,"“").replace(/''/g,"”"));
      i = text.lastIndex;
      continue;
    }
    command.lastIndex = i;
    const match = command.exec(source);
    if (!match) break;
    const cmd = match[0].replace(/\*$/, "");
    i = command.lastIndex;
    if (cmd === "[" || cmd === "(") {
      const end = source.indexOf(cmd === "[" ? "\\]" : "\\)", i);
      if (end < 0) { paragraph().append("\\"+cmd); continue; }
      const display = cmd === "[" && !inline;
      (display ? target : paragraph()).append(math(source.slice(i,end), display));
      if (display) line = null;
      i = end+2;
    } else if (cmd === "begin") {
      const env = take();
      const name = env.replace(/\*$/, "");
      if (!env) continue;
      const terminator = "\\end{" + env + "}";
      const end = source.indexOf(terminator, i);
      if (end < 0) continue;
      let body = source.slice(i, end);
      i = end + terminator.length;
      line = inline ? target : null;
      if (equations.has(name)) {
        if (["align", "alignat", "flalign"].includes(name)) body = "\\begin{aligned}" + body + "\\end{aligned}";
        else if (["gather", "multline"].includes(name)) body = "\\begin{gathered}" + body + "\\end{gathered}";
        target.append(math(body.replace(/\\label\{[^}]*\}/g, ""), true));
      } else if (name === "itemize" || name === "enumerate") {
        const list = document.createElement(name === "itemize" ? "ul" : "ol");
        for (const item of body.split(/\\item(?![a-zA-Z])/).slice(1)) {
          const li = document.createElement("li"); layout(item, li, metadata, depth+1, true); list.append(li);
        }
        target.append(list);
      } else if (name === "tabular" || name === "tabularx") {
        const width = group(body, 0);
        const spec = name === "tabularx" && width ? group(body, width.end) : width;
        if (spec) body = body.slice(spec.end);
        const table = document.createElement("table");
        for (const row of body.replace(/\\(?:hline|toprule|midrule|bottomrule)\b/g,"").split(/\\\\/)) {
          if (!row.trim()) continue;
          const tr = table.insertRow();
          for (const cell of row.split(/(?<!\\)&/)) layout(cell.trim(), tr.insertCell(), metadata, depth+1, true);
        }
        target.append(table);
      } else if (name === "verbatim" || name === "lstlisting") {
        const pre = document.createElement("pre"); pre.textContent = body.trim(); target.append(pre);
      } else {
        if (name === "abstract") addBlock("h2", "Abstract");
        if (["figure","table"].includes(name)) body = body.replace(/^\s*\[[^\]]*\]/, "");
        layout(body, target, metadata, depth+1, inline);
      }
    } else if (cmd === "end" || cmd === "label" || cmd === "bibliographystyle" || cmd === "pagestyle" || cmd === "usepackage" || cmd === "documentclass") {
      take("[", "]"); take();
    } else if (cmd === "title" || cmd === "author" || cmd === "date") {
      metadata[cmd] = take();
    } else if (cmd === "maketitle") {
      if (metadata.title) addBlock("h1", metadata.title);
      if (metadata.author) addBlock("address", metadata.author);
      if (metadata.date) addBlock("small", metadata.date);
    } else if (Object.hasOwn(headings,cmd) || cmd === "caption") {
      take("[", "]"); addBlock(headings[cmd] || "figcaption", take());
    } else if (Object.hasOwn(fontCommands,cmd)) {
      const el = document.createElement(fontCommands[cmd]);
      layout(take(), el, metadata, depth+1, true); paragraph().append(el);
    } else if (cmd === "href") {
      take(); layout(take(), paragraph(), metadata, depth+1, true);
    } else if (cmd === "includegraphics") {
      take("[", "]"); const name = take();
      if (name) { const em = document.createElement("em"); em.textContent = name; paragraph().append(em); }
    } else if (/^(?:cite\w*|ref|eqref)$/.test(cmd)) {
      take("[", "]"); paragraph().append("[" + take() + "]");
    } else if (cmd === "\\" || cmd === "newline" || cmd === "linebreak") {
      paragraph().append(document.createElement("br")); take("[", "]");
    } else if (cmd === "par" || cmd === "newpage" || cmd === "clearpage") {
      if (!inline) line = null;
    } else if (cmd === "and") paragraph().append(" · ");
    else if (["noindent","centering","smallskip","medskip","bigskip","tableofcontents"].includes(cmd)) continue;
    else if (cmd.length === 1) paragraph().append(cmd);
    else if (source[i] !== "{") paragraph().append("\\"+cmd);
  }
}

export function renderTeX(sheet, source) {
  const uncommented = source.replace(/(^|[^\\])(?:\\\\)*%[^\n]*/gm, m => m.slice(0, m.indexOf("%")));
  const marker = /\\begin\s*\{document\}/.exec(uncommented);
  const metadata = {};
  if (marker) {
    const preamble = uncommented.slice(0, marker.index);
    for (const match of preamble.matchAll(/\\(title|author|date)\b/g)) {
      const found = group(preamble, match.index + match[0].length);
      if (found) metadata[match[1]] = found.text;
    }
  }
  const body = marker ? uncommented.slice(marker.index+marker[0].length).split(/\\end\s*\{document\}/, 1)[0] : uncommented;
  layout(body, sheet, metadata);
}
