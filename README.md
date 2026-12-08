# 한국AI통신 Terraform 프로바이더

한국AI통신 서비스를 Terraform으로 관리할 수 있습니다.

## 시작하기

프로바이더 소스 주소는 `koreaaitel/koreaaitel`입니다.\
계정 준비, API 키 설정, 설치 및 실행 방법은 [시작하기](examples/README.md)를 참고하세요.

## 지원 리소스

| 할 수 있는 일 | Terraform 리소스 | 예제 |
| --- | --- | --- |
| 070 번호 발급·조회·반납, 별칭 관리, 기존 번호 가져오기 | [`koreaaitel_phone_number`](docs/resources/phone_number.md) | [번호 한 개](examples/phone-number/main.tf) · [번호 여러 개](examples/multiple-phone-numbers/main.tf) |
| 대표번호 발급·조회·반납, 별칭 관리, 기존 대표번호 가져오기 | [`koreaaitel_representative_number`](docs/resources/representative_number.md) | [대표번호 한 개](examples/representative-number/main.tf) |

## 개발 및 릴리스

[로컬 개발](CONTRIBUTING.md) · [릴리스와 Terraform Registry 등록](RELEASE.md)
