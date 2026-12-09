---
page_title: 한국AI통신 프로바이더
description: 한국AI통신 서비스를 Terraform으로 관리합니다.
---

# 한국AI통신 프로바이더

Terraform에서 한국AI통신 서비스를 관리합니다. 프로바이더 주소는 `koreaaitel/koreaaitel`입니다.

## 시작하기

API 키를 설정하고 첫 번호를 발급합니다. [시작하기](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/README.md)

## 인증 설정

- `account_id` 계정 ID입니다. 생략하면 `KOREAAITEL_ACCOUNT_ID`를 사용합니다.
- `api_key` API 키입니다. 생략하면 `KOREAAITEL_API_KEY`를 사용합니다.

번호 발급에는 전체 권한 키 또는 번호 발급·조회 권한이 있는 관리 키를 사용합니다. 관리 키는 허용 IP에서 사용하세요.

### API 키를 인자로 전달

Terraform 1.10 이상에서 `ephemeral` 입력 변수를 사용하세요. 아래 예제는 `TF_VAR_koreaaitel_api_key` 또는 대화형 입력으로 키를 받습니다.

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
