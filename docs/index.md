---
page_title: 한국AI통신 프로바이더
description: Terraform으로 한국AI통신 070 번호를 발급하고 조회합니다.
---

# 한국AI통신 프로바이더

Terraform 리소스 하나에 한국AI통신 070 번호 하나가 배정됩니다.

## 시작하기

계정 준비부터 번호 한 개 또는 여러 개를 발급하고 결과를 확인하는 과정은 [시작하기](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/README.md)를 참고하세요.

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
