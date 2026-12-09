import { renderWord } from "./word-reader.js";
import { renderTeX } from "./tex-reader.js";

export function renderManuscript(container, paper) {
  const sheet = document.createElement("article");
  sheet.className = "manuscript-sheet";
  sheet.lang = "ko";
  const pictures = new Map();
  const release = () => {
    for (const url of pictures.values()) URL.revokeObjectURL(url);
    sheet.remove();
  };
  try {
    if (paper.preview?.document) renderWord(sheet, paper.preview, pictures);
    else if (/\.tex$/i.test(paper.name)) renderTeX(sheet, paper.text);
    if (!sheet.hasChildNodes()) {
      const body = document.createElement("div");
      body.className = "manuscript-plain";
      body.textContent = paper.text;
      sheet.append(body);
    }
    container.replaceChildren(sheet);
  } catch (error) {
    release();
    throw error;
  }
  return release;
}
