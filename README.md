# 한국AI통신 Terraform 프로바이더

Terraform에서 한국AI통신 서비스를 관리합니다. 프로바이더 주소는 `koreaaitel/koreaaitel`입니다.

## 시작하기

API 키를 설정하고 첫 번호를 발급합니다. [시작하기](examples/README.md)

## 지원 리소스

- 전화번호 발급·반납과 착신 설정. [`koreaaitel_phone_number`](docs/resources/phone_number.md)
- 음성 에이전트와 내장 음성 설정. [`koreaaitel_agent`](docs/resources/agent.md)
- 에이전트가 검색할 지식 문서 등록. [`koreaaitel_agent_knowledge_document`](docs/resources/agent_knowledge_document.md)
- 영업시간 분기와 통화 흐름 설정. [`koreaaitel_call_flow`](docs/resources/call_flow.md)

## 개발 및 릴리스

[로컬 개발](CONTRIBUTING.md) · [릴리스와 Terraform Registry 등록](RELEASE.md)
