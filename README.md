# human-machine-co-review

**A Windows desktop workbench for human-led, AI-assisted manuscript peer review.**

Read a manuscript, request a structured assessment from your chosen AI model, inspect the supporting passages, and decide which findings belong in the review. Organize accepted findings and your own notes into major and minor comments, then draft, refine, and copy the final review. The reviewer, not the model, controls what is included.

Built with Go and Wails, the standalone Windows app connects directly to OpenAI, Google Gemini, Anthropic Claude, or xAI Grok using your own API key.

[Download Windows x64 (v0.1.1)](https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/download/v0.1.1/human-machine-co-review-v0.1.1-windows-amd64.zip) · [All releases](https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases) · [Changelog](CHANGELOG.md)

[![Manuscript, evidence-linked analysis cards, review outline, and final review displayed together in the three-panel workspace](docs/images/workspace.png)](docs/images/workspace.png)

*Example workspace using a fictional manuscript and simulated AI responses. No real manuscript, API key, or usage record appears in the screenshots. Click any screenshot for the full-size view.*

## How the review works

![Workflow from manuscript and selected criteria through AI analysis, human review and organization, and AI-assisted drafting and refinement to the final review](docs/images/workflow.svg)

| Step | What you do | What the application does |
| --- | --- | --- |
| **1. Open** | Select a Word, PDF, or LaTeX manuscript. Choose a journal and analysis criteria. | Renders the manuscript in a readable document view and prepares its extracted text. |
| **2. Analyze** | Select an AI provider, model, and reasoning level; run **AI analysis**. | Requests a three-part summary and structured findings, with references to relevant passages when verifiable. |
| **3. Assess and organize** | Accept, reject, or leave each finding pending. Add notes, reorder and group accepted findings, and classify them as Major or Minor. | Highlights referenced passages in the manuscript, tracks decisions, and builds the reviewer-controlled outline. |
| **4. Draft and refine** | Run **AI draft**, annotate the draft, and use **AI Refine** when needed. Copy the final text when satisfied. | Writes an overall assessment and numbered major/minor comments using the selected findings and your notes. Refines the current review based on your annotations. |

### 1. Select the criteria

<a href="docs/images/analysis-criteria.png"><img src="docs/images/analysis-criteria.png" width="720" alt="Analysis criteria popup with common, custom, and journal-specific criteria and the selected criterion's instructions"></a>

Choose from common criteria, criteria for 59 journals (with an emphasis on building energy and related fields), and your own custom criteria. The searchable journal selector and individually selectable criteria let you control the scope of each review. Hover over an item to read its instructions. Run the analysis using the bottom-right button of the manuscript panel, or **Ctrl+Enter**.

### 2. Examine the AI analysis against the manuscript

<a href="docs/images/evidence-review.png"><img src="docs/images/evidence-review.png" width="780" alt="An AI finding with numbered references and the corresponding highlighted passages in the manuscript"></a>

The analysis begins with three separate sections:

- **Message:** the research question, contribution, and central claims.
- **Experimental methodology and data:** the methods, dataset, samples, comparisons, and validation design.
- **Results:** reported quantitative findings, emphasizing values, units, comparison conditions, and uncertainty.

Each finding describes the current manuscript, the evaluation, and a proposed revision. Select a finding to highlight supporting passages; numbered references and markers alongside the manuscript scrollbar let you jump directly to them. References that cannot be verified against the extracted text are not linked to a location.

### 3. Make the review your own

<a href="docs/images/review-outline.png"><img src="docs/images/review-outline.png" width="740" alt="Accepted and pending finding cards, decision totals, and a reviewer-organized Major and Minor outline with grouped notes"></a>

Use the accept/reject buttons on findings and leave optional comments. Accepted findings appear in the outline, initially under **Minor**. Drag them between positions or into **Major**; drop one finding onto another to group them. You can add individual, group, and overall notes. Selecting an outline item brings its analysis card into view.

### 4. Produce the final review

<a href="docs/images/final-review.png"><img src="docs/images/final-review.png" width="620" alt="Final author-facing review with numbered comments, a passage annotation, overall notes, Copy and AI Refine controls"></a>

The **AI draft** action sends only the accepted findings, their order and grouping, and your notes, rather than resending the full manuscript. The resulting review contains an overall assessment and numbered major and minor comments. Select text to add a refinement annotation, optionally add an overall note, and run **AI Refine**. An unsuccessful refinement preserves the previous draft and notes.

The copy icon copies the displayed review text, without notes or warning messages. The default final-review language is English, independently of the interface or analysis language.

## Download and get started

1. Download the [Windows x64 ZIP](https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/download/v0.1.1/human-machine-co-review-v0.1.1-windows-amd64.zip).
2. Extract it and run `human-machine-co-review.exe`. The application requires the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) but does not require a Go development environment.
3. Open **AI settings** in the upper-right toolbar. Choose a provider and model, enter your own API key, and save it.
4. Open a manuscript and select the criteria for your review.

Release assets: [v0.1.1](https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/tag/v0.1.1) · [SHA-256 checksum](https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/download/v0.1.1/human-machine-co-review-v0.1.1-windows-amd64.zip.sha256) · [Release notes](docs/releases/v0.1.1.md)

### Supported documents

| Format | Document view |
| --- | --- |
| Word (`.docx`) | Headings, paragraphs, tables, basic equations, and embedded images in a readable page layout. Convert legacy `.doc` files to `.docx` first. |
| PDF (`.pdf`) | Original pages, figures, and equations. Use **Ctrl+mouse wheel** to zoom. Scanned PDFs need a text layer or prior OCR for analysis; unlock password-protected files first. |
| LaTeX (`.tex`) | Renders UTF-8 source with titles, sections, lists, tables, and equations. For full projects with external figures, custom macros, or multiple source files, open the compiled PDF. |

Limits: **32 MiB per file**, **1 MiB of extracted UTF-8 text for analysis**, and **300 PDF pages**. Analysis uses extracted text, not image or figure contents.

The workspace has three resizable panels: manuscript, analysis/outline, and final review. The outline is a fixed-width column inside the middle panel. Drag the panel dividers or focus them and use the arrow keys. The default window size targets physical QHD (2560 × 1440), with maximization within the usable work area on smaller displays.

## AI providers and settings

| Provider | Official model documentation |
| --- | --- |
| OpenAI (GPT) | [Models](https://developers.openai.com/api/docs/models) |
| Google (Gemini) | [Models](https://aistudio.google.com/docs/models) |
| Anthropic (Claude) | [Models](https://platform.claude.com/docs/en/models/overview) |
| xAI (Grok) | [Models and pricing](https://docs.grok.com/developers/pricing) |

The app discovers text-capable models using the selected provider's API when a key is saved or an existing provider is selected. If discovery fails, it uses the last successful list or its built-in catalog. Model discovery does not upload the manuscript. Available reasoning levels depend on the model; the default OpenAI model in a new configuration is GPT-6 Luna.

- **AI settings:** provider, model, reasoning, API key, and personal instructions.
- **Review criteria:** add, edit, or delete personal criteria. Custom criteria are shown after common criteria for every journal and are selected by default for new manuscripts.
- **General settings:** choose the interface, analysis, and final-review languages independently. The ten interface languages are English, Korean, Japanese, Spanish, French, German, Portuguese, Italian, Russian, and Indonesian.
- **Usage:** calls, tokens, estimated costs, and per-document sessions.

During generation, the app displays elapsed time and the current response phase, plus the latest public reasoning summary or commentary when the provider supplies it. Public updates are model- and account-dependent; the streamed final answer is kept out of the progress display. If a response is interrupted or fails structured validation, a warning and any received answer text are preserved where available. See [Streaming API notes](docs/streaming.md).

## Review criteria and prompts

The embedded prompts are editable, UTF-8 JSON files in [`src/prompts/`](src/prompts/).

| File | Purpose | Structure |
| --- | --- | --- |
| [general.json](src/prompts/general.json) | General review, evidence, structured output, drafting, and refinement instructions | `{"name": "instruction"}` |
| [criteria.json](src/prompts/criteria.json) | Common and journal-specific review criteria | `{"common": {"name": "instruction"}, "journal": {"name": "instruction"}}` |

Select a journal to add its criteria to the common checklist. The built-in catalog contains seven common criteria and 124 journal-specific criteria across 59 journals; see the [official journal guidance and source notes](docs/journal-sources.md). Compatible models receive a structured-output schema as well as the selected instructions. Personal instructions and user-defined criteria are saved in the app's encrypted settings.

After editing the embedded JSON, run `.\run.cmd test` and `.\run.cmd build` to validate the changes and embed them in a new standalone executable.

## Privacy, API keys, and usage

- Requests go directly from the Go backend to the chosen provider's official HTTPS API. Analysis sends the extracted manuscript text and selected instructions; drafting sends accepted findings and notes, and refinement sends the current review and annotations.
- API keys and settings are stored using Windows user-specific DPAPI at `%LOCALAPPDATA%\human-machine-co-review\settings-v1.dpapi`. They persist across builds and upgrades. The storage directory is restricted to the current user and Windows SYSTEM. Saved keys are decrypted in memory for requests; programs running as the same Windows user can also call DPAPI. See [Microsoft DPAPI](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata).
- In AI settings, replace a key by saving a new one, or remove only the selected provider's local key using the delete-key button. If upgrading from an older version that used `env/.env`, re-enter keys in the app and remove the old plaintext file yourself.
- Usage is stored locally at `%LOCALAPPDATA%\human-machine-co-review\usage-v1.dpapi`. It records document filenames (not full paths), selected models and reasoning levels, call counts, tokens, and estimated costs for analysis, drafting, and refinement. It does not store manuscript contents, keys, or review notes.
- In **Usage**, select a date range and inspect session and aggregate totals. A new session begins when a document is opened or the model/reasoning level changes. Monetary values are displayed to four decimal places. Unknown usage is marked rather than treated as zero; see [pricing and estimation notes](docs/usage-pricing.md).
- Closing the application before a request finishes can interrupt local usage recording, but the provider may still charge for processing already performed. The provider's billing dashboard is authoritative.

**Reviewer responsibility:** Only upload manuscripts you are authorized to share with the chosen provider, and follow the journal's confidentiality and AI-use policies. Independently verify AI findings, cited evidence, and final review text before submission. The tool assists peer review; it does not make a publication decision.

## Development and release

The application uses Go and Wails with an embedded HTML/CSS/JavaScript frontend. On Windows, install [Go](https://go.dev/dl/) and the [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). Go 1.21 or newer with toolchain auto-selection can obtain the minimum version specified in `src/go.mod` (currently Go 1.27.3).

```powershell
.\run.cmd setup
.\run.cmd dev
```

| Command | Action |
| --- | --- |
| `.\run.cmd help` | List commands |
| `.\run.cmd setup` | Install Go dependencies and the repository-local Wails CLI |
| `.\run.cmd dev` | Launch the development window with live reload |
| `.\run.cmd test` | Run Go tests covering document extraction, settings, prompts, and provider requests and responses |
| `.\run.cmd build` | Build `output/human-machine-co-review.exe` |
| `.\run.cmd release` | Test, build, and package the versioned ZIP and SHA-256 checksum in `output/release/` |

The release version is configured in `src/wails.json` under `info.productVersion`. To reproduce the v0.1.1 package on Windows amd64:

```powershell
.\run.cmd setup
.\run.cmd release
Get-FileHash .\output\release\human-machine-co-review-v0.1.1-windows-amd64.zip -Algorithm SHA256
```

Compare the hash with the adjacent `.zip.sha256` file. The archive contains the executable, `RELEASE_NOTES.md`, `NOTICE.txt`, and the bundled frontend and Go dependency licenses in `licenses/`. It excludes local environment files, credentials, and usage history. For a new release, commit and push the version and changelog, tag that commit with `v<version>`, and attach the ZIP and checksum to the corresponding GitHub Release.

### Repository layout

```text
CHANGELOG.md             Version history
docs/                    Documentation, workflow images, and release notes
run.cmd                  Windows command entry point
scripts/                 Setup, build, and release scripts
src/                     Go application and Wails configuration
  go.mod, go.sum         Go module and dependency versions
  prompts/               General and journal-specific JSON instructions
  assets/icon/           Application icon sources (SVG, PNG, ICO)
  frontend/              Document reader and review workspace
  internal/paper/        Word, PDF, and LaTeX text extraction
  internal/prompts/      Prompt loading and request construction
  internal/provider/     Official provider APIs and model/reasoning options
  internal/settings/     Encrypted Windows user settings
  internal/usage/        Encrypted per-document usage tracking
  internal/usagepricing/ Standard API pricing and cost estimation
env/                     Ignored local development files
temp/                    Ignored tools, generated bindings, and build files
output/                  Ignored executable and release archives
```

Development and release tooling follows patterns from [semantic-idf](https://github.com/Gonie-Gonie/semantic-idf/tree/HEAD/scripts) and [pdf-reformatter](https://github.com/Gonie-Gonie/pdf-reformatter/blob/HEAD/run.cmd).
