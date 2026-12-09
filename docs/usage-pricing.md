# API 사용량 비용

사용량 로그에서 공급자가 직접 보고하는 비용이 있으면 그 값을 사용합니다. 그 외의 비용은 API 응답의 토큰 수와 `src/internal/usagepricing/rates.json`에 내장한 표준 유료 요율에 따른 **USD 추정치**입니다. 가격 확인일은 2026-12-09입니다. 실제 청구서에는 계정별 무료 할당량, 약정 할인, 세금 등으로 차이가 생길 수 있습니다. 앱은 요금 확인을 위한 별도 API 요청을 하지 않습니다.

## 요율 출처

- [OpenAI API 가격표](https://developers.openai.com/api/docs/pricing.md), [모델별 요율 및 스냅샷](https://developers.openai.com/api/docs/models/all), [캐시 정책](https://developers.openai.com/api/docs/guides/prompt-caching). 공식 가격표의 표준 텍스트 입력·출력·캐시 요율을 사용합니다. 해당 GPT 모델은 입력 272,000토큰 초과 시 긴 문맥 요율이 적용됩니다. GPT-5.6 이상 캐시 쓰기는 기본 30분과 별도 12시간 요율을 구분합니다.
- [Gemini Developer API 요금](https://aistudio.google.com/docs/pricing). 표준 유료 텍스트 입력·출력·캐시 요율이며, Gemini 3.1 Pro Preview는 입력 200,000토큰 초과 시 높은 요율을 적용합니다. Gemini 3.8/3.6 Flash의 공시된 2027-01-01 요율 변경도 포함했습니다(날짜 경계는 UTC 기준으로 추정). Gemma 4는 유료 요율이 공시되지 않았으므로 비용을 추정하지 않습니다.
- [Claude 가격표](https://platform.claude.com/docs/en/about-claude/pricing), [캐시 정책](https://platform.claude.com/docs/en/build-with-claude/prompt-caching). 모델별 입력·출력·캐시 읽기 및 5분/1시간 쓰기 값을 사용합니다. Claude Haiku 5.5는 입력 100,000토큰 초과 시 높은 요율이 적용됩니다.
- [Grok 가격표](https://docs.grok.com/developers/pricing), [비용 추적](https://docs.grok.com/developers/cost-tracking). 전역 표준 텍스트 요율은 입력이 200,000토큰 이상이면 장문 요율을 적용합니다. 공급자 보고 비용을 우선하고, 그 값이 없을 때만 토큰 요율을 이용합니다.

## 계산 및 한계

- 입력 토큰에서 캐시 읽기·쓰기 토큰을 각각 제외하여 중복 청구를 방지합니다. 캐시 쓰기 상세 구분이 없는 경우에는 앱의 기본 요청에 맞는 기본 캐시 수명(OpenAI 30분, Anthropic 5분)을 적용합니다.
- 출력 토큰 수에는 공급자가 요금에 포함하는 추론/생각 토큰이 포함되어 있습니다. 이를 다시 합산하지 않습니다.
- 앱의 일반적인 텍스트 API 요청만 대상으로 합니다. 배치, 별도 속도 등급, 지역 프리미엄, 명시적 캐시 보관료, 외부 도구 등 다른 청구 항목은 포함하지 않습니다. 공급자가 비표준 서비스 등급을 보고하면 요율 추정을 생략합니다.
- 등록된 ID 또는 공식 문서에서 명시된 스냅샷/별칭만 일치시킵니다. 가격표에 없는 모델, 불완전한 토큰 메타데이터 또는 알 수 없는 청구 항목은 0으로 표시하지 않고 비용 미확인 상태로 기록합니다.
- 최신 요율을 반영하려면 `rates.json`을 수정해 다시 빌드합니다. 과거에 저장된 비용은 호출 당시의 공급자 보고값 또는 추정값을 유지합니다.
