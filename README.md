# 한국AI통신 Terraform 프로바이더

한국AI통신 서비스를 Terraform으로 관리할 수 있습니다.

## 시작하기

프로바이더 소스 주소는 `koreaaitel/koreaaitel`입니다.\
계정 준비, API 키 설정, 설치 및 실행 방법은 [시작하기](examples/README.md)를 참고하세요.

## 지원 리소스

| 할 수 있는 일 | Terraform 리소스 | 예제 |
| --- | --- | --- |
| 070·대표번호·050·080 발급과 반납, 별칭·착신·통화 설정 | [`koreaaitel_phone_number`](docs/resources/phone_number.md) | [070 한 개](examples/phone-number/main.tf) · [070 여러 개](examples/multiple-phone-numbers/main.tf) · [대표번호 한 개](examples/representative-number/main.tf) · [050·080](examples/safety-and-toll-free/main.tf) |
| 음성 에이전트 관리 | [`koreaaitel_agent`](docs/resources/agent.md) | [에이전트와 전화번호 연결](docs/resources/agent.md#사용-예제) |
| 콜 플로우와 영업시간 분기 관리 | [`koreaaitel_call_flow`](docs/resources/call_flow.md) | [영업시간에 에이전트 연결](docs/resources/call_flow.md#terraform에서-정의하기) · [JSON 파일 예제](examples/call-flow) |

## 개발 및 릴리스

[로컬 개발](CONTRIBUTING.md) · [릴리스와 Terraform Registry 등록](RELEASE.md)
