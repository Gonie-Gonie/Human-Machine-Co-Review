# Changelog

Notable changes to human-machine-co-review are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses semantic version numbers.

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

[0.1.0]: https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/tag/v0.1.0
