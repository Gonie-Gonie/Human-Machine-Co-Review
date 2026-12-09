# human-machine-co-review

Word, PDF, LaTeX 논문을 불러와 선택한 AI 모델에 검토를 요청하는 Windows 데스크톱 앱입니다. Go와 Wails를 사용하며 HTML·CSS·JavaScript 화면이 EXE에 포함됩니다.

## 다운로드

[GitHub Releases](https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases)에서 최신 버전의 Windows x64 ZIP을 내려받습니다. [v0.1.1 릴리스](https://github.com/Gonie-Gonie/Human-Machine-Co-Review/releases/tag/v0.1.1)의 배포 파일은 `human-machine-co-review-v0.1.1-windows-amd64.zip`과 검증용 `human-machine-co-review-v0.1.1-windows-amd64.zip.sha256`입니다.

ZIP을 풀고 `human-machine-co-review.exe`를 실행하세요. Microsoft Edge WebView2 Runtime이 필요하며 앱 설정에서 사용할 AI 공급자와 개인 API 키를 등록합니다. 실행 파일을 사용하는 데 Go 개발 환경은 필요하지 않습니다. [릴리스 노트](docs/releases/v0.1.1.md) · [변경 이력](CHANGELOG.md)

## 논문 검토

1. 가운데 폴더 아이콘으로 논문을 열면 왼쪽에 원문이 표시됩니다. 원문, 분석·의견 정리, 최종 작성의 세 패널 사이에서 구분선을 드래그해 너비를 조절할 수 있습니다. 가운데 패널은 분석 결과와 고정폭의 의견 정리 영역으로 나뉩니다. 구분선에 키보드 초점을 두고 좌우 방향키로도 조절할 수 있습니다. 창이 좁으면 가로로 스크롤할 수 있습니다. 시작 창은 화면 배율을 반영한 QHD(2560×1440) 크기이며 해당 크기가 들어가지 않는 모니터에서는 작업 표시줄을 유지하고 최대화합니다.
2. 오른쪽 위 **AI 관리**에서 회사, 모델, 추론 수준을 선택하고 API 키를 저장합니다. OpenAI(GPT), Google(Gemini), Anthropic(Claude), xAI(Grok)를 지원합니다. 개인 지시사항도 설정할 수 있습니다. **일반 설정**에서 앱 인터페이스의 언어, 검토 의견의 언어, 최종 리뷰 언어를 각각 선택합니다. 기본값은 영어, 자동, 영어입니다. 앱 언어는 영어·한국어·일본어·스페인어·프랑스어·독일어·포르투갈어·이탈리아어·러시아어·인도네시아어를 지원하며, 생성할 답변 언어와 별도로 저장됩니다.
3. 원문 패널 하단의 검색형 저널 선택창에서 투고처를 선택한 뒤 **분석 항목** 팝업에서 보낼 항목을 체크합니다. 항목에 마우스를 올리면 팝업의 별도 영역에 지시사항이 표시됩니다. 우하단 **AI 분석**이나 **Ctrl+Enter**로 요청을 보내면 가운데 패널에 분석 결과가 표시됩니다. 같은 버튼으로 다시 분석할 수 있습니다.

체크한 항목의 이름·지시사항과 원문 전체의 텍스트를 보냅니다. 분석·작성·다듬기 중에는 경과 시간, 현재 진행 상태와 공급자가 반환하는 공개 추론 요약·중간 안내의 최근 한 줄을 표시합니다. 공개 안내 없이 최종 응답을 수신하는 경우에는 그 상태를 별도로 표시합니다. 제공 여부는 모델, 설정, API 계정에 따라 달라집니다. [스트리밍 API 참고](docs/streaming.md) 분석이 완료되면 메시지, 실험 방법론과 데이터, 정량적 결과로 구분된 요약과 검토 항목별 의견 카드를 표시합니다. 응답 형식이 맞지 않거나 결과 전송이 중단되면 경고와 함께 받은 답변 원문을 표시합니다.

의견 카드를 선택하면 관련 본문 범위가 강조되고 원문 스크롤바 옆에 번호가 표시됩니다. 번호나 카드의 참고 본문을 클릭하면 해당 위치로 이동하며, 참고 본문 위에 마우스를 올리면 관련성 설명을 볼 수 있습니다. 위치를 확인할 수 없는 의견에는 이동 링크를 제공하지 않습니다.

카드 오른쪽 위의 수락·거절 버튼으로 의견을 결정하고 아래에 메모를 남길 수 있습니다. 반대 버튼을 누르면 결정이 전환되고, 선택한 버튼을 다시 누르면 보류로 돌아갑니다. 하단에 각 결정의 건수가 표시됩니다. 결정과 메모는 현재 분석 결과에서 유지됩니다.

4. 분석이 완료되면 가운데 패널 오른쪽에 의견 정리 영역이 나타납니다. 수락한 의견의 제목은 **Minor**에 추가되며 제목을 클릭하면 분석 결과의 해당 카드로 이동합니다. 카드 사이의 가로선에 드롭하면 순서와 Major/Minor를 바꿀 수 있고, 카드 가운데에 드롭하면 의견이 하나의 그룹으로 묶입니다. 그룹 전체는 상단 손잡이로 옮기고, 개별 제목은 드래그해 분리할 수 있습니다. 필요하면 종합 메모와 묶음 메모를 작성합니다.
5. 가운데 패널 하단의 **AI 작성**을 누르면 수락한 의견만 현재 순서와 분류에 따라 개별·묶음·종합 메모와 함께 전송합니다. 원문 전체를 다시 보내지 않습니다. 오른쪽 패널에는 총평과 번호가 붙은 Major/Minor 의견이 설정한 언어로 작성되어 일반 텍스트로 표시됩니다. 최종 리뷰 패널 하단의 복사 아이콘으로 메모나 경고를 제외한 리뷰 본문만 클립보드에 복사할 수 있습니다. 의견 구성이나 메모를 수정하면 다시 작성하라는 안내가 표시됩니다.
6. 최종 리뷰의 문장을 선택한 뒤 메모 아이콘을 누르면 선택 범위에 메모를 달 수 있습니다. 메모 표시를 가리키면 내용과 수정·삭제 버튼이 나타납니다. 하단에 종합 메모를 입력할 수도 있습니다. **AI 다듬기**는 현재 리뷰와 선택 범위별 메모, 종합 메모를 전송해 수정본을 작성합니다. 성공하면 수정본으로 대체하고 메모를 초기화하며, 요청이 실패하면 기존 리뷰와 메모를 유지합니다.

| 입력 형식 | 읽는 내용 |
| --- | --- |
| Word `.docx` | 제목, 문단, 표, 기본 수식과 내장 그림을 읽기용 지면에 배치합니다. 구형 `.doc`는 Word에서 `.docx`로 저장하세요. |
| PDF `.pdf` | 원본 페이지를 도표·수식과 함께 표시합니다. 스캔본도 볼 수 있으며 본문 분석에는 텍스트 레이어 또는 OCR이 필요합니다. 암호가 걸린 파일은 잠금을 해제하세요. |
| LaTeX `.tex` | 선택한 UTF-8 소스의 제목, 절, 목록, 표와 수식을 조판합니다. 외부 그림, 사용자 매크로, 여러 원본 파일이 필요한 논문은 컴파일한 PDF로 열면 전체 지면을 볼 수 있습니다. |

파일당 최대 32 MiB, 분석 본문은 UTF-8 기준 1 MiB, PDF는 300쪽까지 지원합니다. PDF 지면은 **Ctrl+마우스 휠**로 확대하거나 축소할 수 있습니다. 분석에는 그림을 제외한 텍스트가 사용됩니다.

## 검토 지시문

`src/prompts/`에는 직접 편집할 JSON 두 파일이 있습니다.

| 파일 | 내용 | 형식 |
| --- | --- | --- |
| [general.json](src/prompts/general.json) | 답변 언어, 문체, 근거 제시 방식 및 최종 작성·다듬기 지시 | `{"항목명": "지시사항"}` |
| [criteria.json](src/prompts/criteria.json) | 공통 항목과 투고할 저널의 추가 검토 항목 | `{"common": {"항목명": "지시사항"}, "저널명": {"항목명": "지시사항"}}` |

새 논문을 열면 공통 항목이 체크된 상태로 시작합니다. 저널을 선택하면 해당 저널의 항목이 추가되고, 각 항목을 개별적으로 해제할 수 있습니다. `general.json`에서 응답 형식과 일반 검토 지시를 편집할 수 있습니다. 구조화된 출력을 지원하는 모델에는 JSON 스키마도 함께 보냅니다. [저널별 공식 지침과 확인일](docs/journal-sources.md)

**리뷰 항목**에서 이름과 지시사항을 입력해 개인 검토 항목을 추가·수정·삭제할 수 있습니다. 저장한 항목은 모든 투고처에서 **일반** 다음에 나타나며, 새 논문을 열면 기본으로 체크됩니다. 항목은 PC의 암호화된 설정에 저장되고 EXE를 다시 빌드해도 유지됩니다. **AI 관리**의 Personal instruction은 분석과 최종 작성에 함께 적용됩니다.

두 파일을 UTF-8로 저장하세요. `run.cmd test`로 지시문과 요청 구성을 검사하고 `run.cmd build`로 새 EXE에 반영합니다. 빌드한 EXE는 지시문 파일을 내장하므로 다른 폴더로 옮겨 실행할 수 있습니다.

## 설정과 API 키

**AI 관리**에서 키를 저장하거나 저장된 키가 있는 회사를 선택하면 해당 회사의 모델 목록을 조회합니다. 모델 드롭다운에는 논문 텍스트 요청에 쓸 수 있는 모델이 표시됩니다. 조회에는 원고나 검토 항목이 전송되지 않습니다. 연결에 실패하면 마지막으로 받은 목록을 사용하고, 첫 조회 전에는 앱에 포함된 목록을 표시합니다.

새 설정의 OpenAI 기본 모델은 GPT-6 Luna입니다. 저장한 모델은 다시 열어도 유지됩니다. 지원 모델과 요금은 각 회사의 공식 문서에서 확인할 수 있습니다. [OpenAI](https://developers.openai.com/api/docs/models) · [Google](https://aistudio.google.com/docs/models) · [Anthropic](https://platform.claude.com/docs/en/models/overview) · [xAI](https://docs.grok.com/developers/pricing)

회사별 API 키와 현재 선택한 설정은 Windows 사용자별 DPAPI로 암호화해 `%LOCALAPPDATA%\human-machine-co-review\settings-v1.dpapi`에 저장합니다. 저장 디렉터리의 접근 권한은 현재 사용자와 Windows 시스템으로 제한합니다. 설정을 다시 열면 키의 저장 여부를 표시합니다. 같은 회사의 키를 바꾸려면 새 키를 입력하고 저장하세요. **키 삭제**(저장 버튼 왼쪽 휴지통)는 선택한 회사의 로컬 키만 삭제하며 다른 설정을 저장하지 않습니다.

API 요청은 Go에서 선택한 회사의 공식 HTTPS 주소로 직접 보냅니다. 저장된 키는 요청 시 메모리에서 복호화합니다. 같은 Windows 사용자 권한으로 실행되는 프로그램도 DPAPI 복호화를 호출할 수 있습니다. [Microsoft DPAPI 문서](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata)

이전 버전의 `env/.env`에 키를 입력했다면 앱 설정에 다시 등록한 뒤 기존 평문 키를 제거하세요. 현재 버전의 키 저장과 API 호출은 앱 설정을 사용합니다.

## 사용량

우상단 **사용량**에서 세션별 날짜·문서명·모델·추론 수준과 분석, 작성, 다듬기의 호출 횟수·토큰·비용을 확인할 수 있습니다. 문서를 열거나 열린 문서의 모델 또는 추론 수준을 변경하면 새 세션을 기록합니다. 시작일과 종료일로 기록을 필터링하며 맨 오른쪽 및 하단에 합계를 표시합니다. 요청 응답에서 받은 실제 토큰 수를 사용하고, 공급자가 비용을 직접 제공하지 않으면 공식 표준 요율에 따른 USD 추정치를 저장합니다. 비용은 저장된 정확한 값을 합산한 뒤 화면에서 소수점 네 자리로 반올림합니다. 미확인 값은 `—`, 알려진 부분의 합계에 미확인 요청이 섞이면 `+ ?`로 표시합니다. 실제 청구서와의 차이 및 가격표 출처는 [비용 계산 기준](docs/usage-pricing.md)을 참고하세요.

사용량은 `%LOCALAPPDATA%\human-machine-co-review\usage-v1.dpapi`에 현재 Windows 사용자 계정으로 암호화해 저장합니다. 문서의 파일명만 기록하며 원문, 메모, API 키, 전체 경로는 저장하지 않습니다.

API 요청이 끝나기 전에 앱을 종료하면 사용량 응답을 받거나 기록을 저장하지 못할 수 있습니다. 앱에 기록이 없더라도 이미 처리한 입력·추론·출력 토큰에 대해 공급자가 과금할 수 있으므로 실제 청구 내역은 해당 API 공급자의 사용량 대시보드에서 확인하세요.

## 개발과 배포

Windows에서 Go와 Microsoft Edge WebView2 Runtime을 사용합니다. Go 1.21 이상에서 도구 체인 자동 선택을 사용하면 `src/go.mod`가 지정한 최소 버전인 Go 1.27.3을 내려받습니다. [Go 다운로드](https://go.dev/dl/) · [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)

```powershell
.\run.cmd setup
.\run.cmd dev
```

| 명령 | 동작 |
| --- | --- |
| `.\run.cmd help` | 명령 목록 표시 |
| `.\run.cmd setup` | Go 의존성과 저장소 전용 Wails CLI 설치 |
| `.\run.cmd dev` | 개발 창 실행 및 변경 사항 자동 반영 |
| `.\run.cmd test` | 문서 추출, 키 저장, 공급자별 요청·응답 테스트 |
| `.\run.cmd build` | `output/human-machine-co-review.exe` 생성 |
| `.\run.cmd release` | 테스트와 빌드 후 `output/release/`에 버전별 ZIP과 SHA-256 체크섬 생성 |

릴리스 버전은 `src/wails.json`의 `info.productVersion`에서 관리합니다. v0.1.1의 배포 파일을 Windows amd64 환경에서 재현하려면 다음 명령을 실행하세요.

```powershell
.\run.cmd setup
.\run.cmd release
Get-FileHash .\output\release\human-machine-co-review-v0.1.1-windows-amd64.zip -Algorithm SHA256
```

생성된 `output/release/human-machine-co-review-v0.1.1-windows-amd64.zip.sha256`의 해시와 비교해 ZIP의 무결성을 확인할 수 있습니다. ZIP에는 EXE, `RELEASE_NOTES.md`, `NOTICE.txt` 및 `licenses/` 아래의 번들된 프런트엔드·Go 의존성의 라이선스 고지가 포함됩니다. 원본 릴리스 노트는 `docs/releases/v0.1.1.md`이며 버전별 변경 이력은 `CHANGELOG.md`에 기록합니다.

새 릴리스는 버전 변경과 문서를 커밋·푸시한 다음 같은 커밋에 `v<version>` 태그를 만들고 GitHub Release의 제목·태그·릴리스 노트를 해당 버전과 일치시키세요. 생성한 ZIP과 SHA-256 체크섬을 Release assets에 첨부합니다. 로컬 환경 파일이나 API 키, 사용량 기록은 배포 ZIP에 포함하지 않습니다.

```text
CHANGELOG.md             버전별 변경 이력
docs/releases/           버전별 릴리스 노트
run.cmd                  Windows 명령 진입점
scripts/                 설치, 빌드, 릴리스 스크립트
src/                     앱 코드와 Wails 설정
  go.mod, go.sum         Go 모듈과 의존성 버전
  prompts/               일반 지시, 공통 항목, 저널별 검토 항목 JSON
  assets/icon/           EXE 아이콘 SVG, PNG, ICO 원본
  frontend/              파일 선택, 논문 미리보기, AI 설정 화면
  internal/paper/        Word, PDF, LaTeX 본문 추출
  internal/prompts/      검토 지시문 읽기와 조합
  internal/provider/     회사·모델별 추론 옵션과 공식 API 연동
  internal/settings/     Windows 사용자별 암호화 저장소
  internal/usage/        암호화된 문서별 사용량 기록
  internal/usagepricing/ API 표준 토큰 요율과 비용 추정
env/                     개발용 로컬 파일
temp/                    Wails CLI, 생성된 JS 바인딩, 빌드 중간 파일
output/                  Windows 실행 파일과 배포용 ZIP
```

개발 도구와 릴리스 스크립트는 [semantic-idf](https://github.com/Gonie-Gonie/semantic-idf/tree/HEAD/scripts), Windows 명령 진입점은 [pdf-reformatter](https://github.com/Gonie-Gonie/pdf-reformatter/blob/HEAD/run.cmd)를 참고했습니다.
