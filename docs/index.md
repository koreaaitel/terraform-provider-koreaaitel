---
page_title: 한국AI통신 프로바이더
description: Terraform으로 한국AI통신 070 번호를 발급하고 조회합니다.
---

# 한국AI통신 프로바이더

Terraform 리소스 하나에 한국AI통신 070 번호 하나가 배정됩니다. 번호가 여러 개 필요하면 [여러 번호 예제](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/multiple-phone-numbers/main.tf)를 사용하세요.

## 시작하기

1. [한국AI통신 API 키 화면](https://platform.koreaaitel.com/api-keys)에서 계정 ID와 API 키를 확인합니다. 개인 계정은 본인확인, 사업자 계정은 사업자 인증이 필요합니다.
2. 계정 ID와 API 키를 각각 `KOREAAITEL_ACCOUNT_ID`, `KOREAAITEL_API_KEY` 환경변수로 설정합니다. CI에서는 API 키를 Secret으로 전달합니다.
3. [번호 발급 예제](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/phone-number/main.tf)를 `main.tf`로 저장한 뒤 아래 두 명령을 실행합니다.

```sh
terraform init
terraform apply
```

## 인증 설정

일반 전체 권한 키와 번호 발급·조회가 허용된 관리 키를 사용할 수 있습니다. 관리 키는 등록한 허용 IP에서 실행합니다.

- `account_id`를 생략하면 `KOREAAITEL_ACCOUNT_ID`를 사용합니다.
- `api_key`를 생략하면 `KOREAAITEL_API_KEY`를 사용합니다.

API 키를 프로바이더에 직접 전달할 때는 Terraform 1.10 이상의 `ephemeral` 입력 변수를 사용하세요. 예제의 키는 `TF_VAR_koreaaitel_api_key` 환경변수나 Terraform의 대화형 입력으로 전달할 수 있습니다.

```hcl
variable "koreaaitel_api_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

provider "koreaaitel" {
  api_key = var.koreaaitel_api_key
}
```
