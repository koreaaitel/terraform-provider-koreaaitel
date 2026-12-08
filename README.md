# 한국AI통신 Terraform 프로바이더

Terraform으로 한국AI통신 리소스를 선언하고 관리할 수 있습니다.

## 시작하기

프로바이더 소스 주소는 `koreaaitel/koreaaitel`입니다. 계정 준비, API 키 설정, 설치 및 실행 방법은 [시작하기](examples/README.md)를 참고하세요.

## 지원 리소스

| 리소스 | 기능 | Terraform 예제 |
| --- | --- | --- |
| [`koreaaitel_phone_number`](docs/resources/phone_number.md) | 070 번호 발급·조회 및 기존 번호 가져오기 | [단일 번호](examples/phone-number/main.tf) · [여러 번호](examples/multiple-phone-numbers/main.tf) |

## 개발 및 릴리스

[로컬 개발](CONTRIBUTING.md) · [릴리스와 Terraform Registry 등록](RELEASE.md)
