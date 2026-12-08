# 시작하기

## 계정과 API 키 설정

1. [API 키 화면](https://platform.koreaaitel.com/api-keys)에서 계정 ID와 API 키를 확인합니다.
2. 계정 ID와 API 키를 각각 `KOREAAITEL_ACCOUNT_ID`, `KOREAAITEL_API_KEY` 환경변수로 설정합니다.\
   CI에서는 API 키를 Secret으로 전달합니다.

API 키를 Terraform 설정에서 전달하는 방법과 지원하는 키 종류는 [인증 설정](../docs/index.md#인증-설정)을 참고하세요.

## 번호 발급

[070 한 개 예제](phone-number/main.tf), [070 여러 개 예제](multiple-phone-numbers/main.tf), [대표번호 한 개 예제](representative-number/main.tf), [050·080 예제](safety-and-toll-free/main.tf) 중 원하는 예제를 새 디렉터리에 `main.tf`로 저장한 뒤 실행합니다.

```sh
terraform init
terraform apply
```

번호 한 개를 발급한 경우 `phone_number` 출력에서 결과를 확인합니다.\
여러 개를 발급한 경우 `phone_numbers`에 회선 이름별로 표시됩니다.\
대표번호는 `representative_number`, 050과 080은 각각 `safety_number`와 `toll_free_number` 출력에서 확인합니다.

Registry 게시 전에 소스로 빌드해 확인하려면 [로컬 개발 안내](../CONTRIBUTING.md)를 참고하세요.

[`koreaaitel_phone_number` 리소스](../docs/resources/phone_number.md) · [프로바이더 홈](../README.md)

## 콜 플로우

[`main.tf`](call-flow/main.tf)와 [`call-flow.json`](call-flow/call-flow.json)을 같은 디렉터리에 둡니다. 이 예제는 안내 후 통화를 종료하는 콜 플로우를 만들고 `call_flow_id`를 출력합니다. [번호 착신 연결 예제](../docs/resources/call_flow.md#terraform에서-정의하기)
