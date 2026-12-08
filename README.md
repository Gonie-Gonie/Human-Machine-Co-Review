# human-machine-co-review

Word, PDF, LaTeX 논문을 불러와 선택한 AI 모델에 검토를 요청하는 Windows 데스크톱 앱입니다. Go와 Wails를 사용하며 HTML·CSS·JavaScript 화면이 EXE에 포함됩니다.

## 논문 검토

1. 가운데 폴더 아이콘으로 파일을 엽니다. 본문 추출은 PC에서 이루어집니다.
2. 오른쪽 위 톱니바퀴를 눌러 회사, 모델, 추론 수준을 선택하고 API 키를 저장합니다. OpenAI(GPT), Google(Gemini), Anthropic(Claude), xAI(Grok)를 지원합니다.
3. 본문을 확인하고 필요한 부분을 편집합니다. 보내기 아이콘이나 **Ctrl+Enter**를 누르면 선택한 회사에 현재 본문을 보내고 검토 의견을 표시합니다. 아이콘 위에 마우스를 올리면 기능명이 나타납니다.

| 입력 형식 | 읽는 내용 |
| --- | --- |
| Word `.docx` | 본문, 표 안의 텍스트, 각주와 미주. 구형 `.doc`는 Word에서 `.docx`로 저장하세요. |
| PDF `.pdf` | 텍스트 레이어. 스캔본에는 먼저 OCR을 적용하고 암호가 걸린 파일은 잠금을 해제하세요. |
| LaTeX `.tex` | 선택한 UTF-8 소스 파일. 여러 파일로 구성된 논문 전체는 컴파일한 PDF로 열 수 있습니다. |

파일당 최대 32 MiB, 추출 본문은 UTF-8 기준 1 MiB, PDF는 300쪽까지 지원합니다. 도표 이미지, 복잡한 수식, 다단 편집은 원본과 추출 본문의 표현이 다를 수 있으므로 미리보기에서 확인하세요.

## 설정과 API 키

회사별 API 키와 현재 선택한 설정은 Windows 사용자별 DPAPI로 암호화해 `%LOCALAPPDATA%\human-machine-co-review\settings-v1.dpapi`에 저장합니다. 저장 디렉터리의 접근 권한은 현재 사용자와 Windows 시스템으로 제한합니다. 설정을 다시 열면 키의 저장 여부를 표시합니다. 같은 회사의 키를 바꾸려면 새 키를 입력하고, 제거하려면 **키 삭제**를 선택한 뒤 **저장**을 누르세요.

API 요청은 Go에서 선택한 회사의 공식 HTTPS 주소로 직접 보냅니다. 저장된 키는 요청 시 메모리에서 복호화합니다. 같은 Windows 사용자 권한으로 실행되는 프로그램도 DPAPI 복호화를 호출할 수 있습니다. [Microsoft DPAPI 문서](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata)

이전 버전의 `env/.env`에 키를 입력했다면 앱 설정에 다시 등록한 뒤 기존 평문 키를 제거하세요. 현재 버전의 키 저장과 API 호출은 앱 설정을 사용합니다.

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
| `.\run.cmd release` | 테스트와 빌드 후 `output/release/`에 EXE와 라이선스 고지를 담은 ZIP 생성 |

릴리스 버전은 `src/wails.json`의 `info.productVersion`에서 관리합니다.

```text
run.cmd                  Windows 명령 진입점
scripts/                 설치, 빌드, 릴리스 스크립트
src/                     Go 모듈과 Wails 설정
  frontend/              파일 선택, 논문 미리보기, AI 설정 화면
  internal/paper/        Word, PDF, LaTeX 본문 추출
  internal/provider/     회사·모델별 추론 옵션과 공식 API 연동
  internal/settings/     Windows 사용자별 암호화 저장소
env/                     개발용 로컬 파일
temp/                    Wails CLI, 생성된 JS 바인딩, 빌드 중간 파일
output/                  Windows 실행 파일과 배포용 ZIP
```

개발 도구와 릴리스 스크립트는 [semantic-idf](https://github.com/Gonie-Gonie/semantic-idf/tree/HEAD/scripts), Windows 명령 진입점은 [pdf-reformatter](https://github.com/Gonie-Gonie/pdf-reformatter/blob/HEAD/run.cmd)를 참고했습니다.
