# Streaming progress

Last checked: 2026-12-09.

The application displays only provider-supplied public reasoning summaries and assistant commentary. The streamed final answer is assembled in the background, not shown as an intermediate status. A running clock and the actual response phase remain visible when no public update is sent.

| Provider | Streaming API | Public progress |
| --- | --- | --- |
| OpenAI | Responses SSE | `reasoning.summary: "auto"`; `response.reasoning_summary_text.*` and `response.reasoning_summary_part.*`; separate assistant messages with `phase: "commentary"`. GPT-6 models receive optional commentary-only progress guidance. |
| Google | `streamGenerateContent?alt=sse` | `thinkingConfig.includeThoughts: true`; candidate text parts with `thought: true`. The Interactions API has a different event format and is not used here. |
| Anthropic | Messages SSE | Adaptive thinking with `display: "summarized"`; `thinking` blocks and `thinking_delta`. Summaries may be omitted or arrive in bursts. |
| xAI | Responses SSE | Public summary events; Grok 4.7 also documents `response.reasoning_text.delta` as a public-summary alias. Only the documented model/provider route accepts that alias. |

Model, reasoning effort, account permissions, and provider behavior affect whether public summaries are available. OpenAI may require organization verification for summaries; an explicit pre-generation summary-parameter rejection is retried without that option, keeping the selected model and effort. No private reasoning, encrypted content, or raw final-answer deltas are displayed as progress. A message such as “Receiving final response (no public updates)…” means answer text is arriving, but the provider has not supplied a visible update. It does not indicate that the app has stopped.

## Official references

- [OpenAI reasoning models (summary and phase)](https://developers.openai.com/api/docs/guides/reasoning)
- [OpenAI Responses streaming events](https://developers.openai.com/api/reference/resources/responses/streaming-events)
- [Google thinking / thought summaries](https://aistudio.google.com/docs/thinking?generate-content=true#summaries)
- [Google GenerateContent API](https://aistudio.google.com/api-reference/generate-content)
- [Anthropic extended thinking](https://platform.claude.com/docs/en/build-with-claude/thinking)
- [Anthropic Messages streaming](https://platform.claude.com/docs/en/build-with-claude/streaming)
- [xAI reasoning / summarized reasoning content](https://docs.grok.com/developers/model-capabilities/text/reasoning#summarized-reasoning-content)
- [xAI streaming](https://docs.grok.com/developers/model-capabilities/text/streaming)
