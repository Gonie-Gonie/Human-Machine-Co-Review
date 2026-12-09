# Changelog

Notable changes to human-machine-co-review are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses semantic version numbers.

## [0.1.1] - 2026-12-09

### Added

- Three-part manuscript analysis summary covering the message, experimental methodology and data, and results with an emphasis on quantitative findings.
- A copy button for the final review text, with success and failure feedback.
- An elapsed-time clock during AI analysis, drafting, and refinement, including an explicit status when the final response arrives without public progress updates.

### Changed

- The four toolbar buttons toggle their corresponding popups and switch directly between popups.
- Renamed the final review refinement action to **AI Refine**.
- Extended public progress compatibility for Responses API events and GPT-6 model variants, Google Gemini model aliases, and Grok 4.7.

### Fixed

- Batched streaming events and limited progress rendering updates to reduce interface load during long AI responses.
- Reconciled public reasoning summary snapshots and commentary events, preserved the latest public progress text, and improved timeout reporting.
- Increased the bounded total stream size to accommodate longer response event sequences and completed Claude responses at their terminal event.
- Set the custom native large and small Windows icons for the taskbar and title bar.

## [0.1.0] - 2026-12-09

Initial GitHub release.

### Added

- Windows desktop application with a resizable three-panel manuscript review workspace.
- Reading support for Word (`.docx`), PDF (`.pdf`), and LaTeX (`.tex`), with evidence highlights and navigation to supporting passages.
- AI-assisted structured analysis through OpenAI, Google Gemini, Anthropic Claude, and xAI Grok, with model discovery and streaming progress where supported.
- Searchable journal and review-criteria selection: 7 common criteria, 59 journals, and 124 journal-specific criteria, plus custom criteria and personal instructions.
- A reviewer-controlled accept, reject, or pending workflow, drag-and-drop Major/Minor grouping, and drafting from accepted findings and reviewer notes.
- Refinement of the final review using selected-text annotations and overall notes.
- Ten interface languages, defaulting to English, and independently configurable analysis and final-review languages.
- Windows user-specific DPAPI encryption for saved API keys, settings, and usage records.
- Per-document usage sessions, model and reasoning-level records, token and estimated cost totals, and period selection.
- Versioned Windows release archives, SHA-256 checksums, and accompanying third-party notices.

### Limitations

- The review uses extracted text, not images. Scanned PDF analysis requires a text layer or prior OCR.
- Provider-specific model availability, structured output, reasoning summaries, token data, and billing information vary by API and account.
- AI suggestions need independent reviewer verification; usage estimates may differ from provider invoices.

[0.1.1]: https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/tag/v0.1.1
[0.1.0]: https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/tag/v0.1.0
