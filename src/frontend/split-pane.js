const workspace = document.querySelector("#workspace");
const panes = ["source-pane", "feedback", "draft-pane"].map(id => document.getElementById(id));
const dividers = ["panel-divider", "draft-divider"].map(id => document.getElementById(id));
const minimums = [340, 480, 220];
const minimumTotal = minimums.reduce((sum, width) => sum + width, 0);
let weights = [0.46, 0.30, 0.24];
let widths = [];

function availableWidth() {
  const separatorWidth = dividers.reduce((sum, divider) => sum + divider.offsetWidth, 0);
  return Math.max(minimumTotal, workspace.clientWidth - separatorWidth);
}

function render() {
  workspace.style.setProperty("--panel-columns", widths.map(width => width + "px").join(" var(--divider-width) "));
  for (const [index, divider] of dividers.entries()) {
    const pair = widths[index] + widths[index + 1];
    const percent = value => String(Math.round(100 * value / pair));
    divider.setAttribute("aria-valuemin", percent(minimums[index]));
    divider.setAttribute("aria-valuemax", percent(pair - minimums[index + 1]));
    divider.setAttribute("aria-valuenow", percent(widths[index]));
    divider.setAttribute("aria-valuetext", Math.round(widths[index]) + "px");
  }
}

function layout() {
  if (!workspace.clientWidth) return;
  const extra = availableWidth() - minimumTotal;
  widths = minimums.map((minimum, index) => minimum + extra * weights[index]);
  render();
}

function resizePair(index, requestedWidth) {
  if (!widths.length) return;
  const pair = widths[index] + widths[index + 1];
  const width = Math.max(minimums[index], Math.min(pair - minimums[index + 1], requestedWidth));
  widths[index] = width;
  widths[index + 1] = pair - width;
  const extra = widths.reduce((sum, value) => sum + value, 0) - minimumTotal;
  if (extra > 0) {
    weights = widths.map((value, i) => Math.max(0, value - minimums[i]) / extra);
  }
  render();
}

for (const [index, divider] of dividers.entries()) {
  let pointerOffset = 0;

  divider.addEventListener("pointerdown", event => {
    if (event.button !== 0 || !event.isPrimary) return;
    event.preventDefault();
    pointerOffset = event.clientX - divider.getBoundingClientRect().left;
    divider.focus({preventScroll: true});
    divider.setPointerCapture(event.pointerId);
    divider.classList.add("active");
    workspace.classList.add("resizing");
  });

  divider.addEventListener("pointermove", event => {
    if (!divider.hasPointerCapture(event.pointerId)) return;
    const left = panes[index].getBoundingClientRect().left;
    resizePair(index, event.clientX - left - pointerOffset);
  });

  divider.addEventListener("lostpointercapture", () => {
    divider.classList.remove("active");
    workspace.classList.remove("resizing");
  });

  divider.addEventListener("keydown", event => {
    const step = 16;
    let width;
    switch (event.key) {
      case "ArrowLeft": width = widths[index] - step; break;
      case "ArrowRight": width = widths[index] + step; break;
      case "Home": width = minimums[index]; break;
      case "End": width = widths[index] + widths[index + 1] - minimums[index + 1]; break;
      default: return;
    }
    event.preventDefault();
    resizePair(index, width);
  });
}

new ResizeObserver(layout).observe(workspace);
