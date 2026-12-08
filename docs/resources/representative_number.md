---
page_title: koreaaitel_representative_number 리소스
description: 한국AI통신 대표번호 한 개를 발급하고 관리합니다.
---

# koreaaitel_representative_number

계정에 전국 대표번호 한 개를 발급합니다.\
번호는 발급 가능한 대표번호 중에서 자동으로 배정됩니다.\
[대표번호 이용 조건과 착신 설정](https://koreaaitel.com/docs/phone-numbers#대표번호-발급)을 확인하세요.

## 사용 예제

```hcl
resource "koreaaitel_representative_number" "main" {}

output "representative_number" {
  value = koreaaitel_representative_number.main.number
}
```

`friendly_name`을 지정해 별칭을 붙일 수 있습니다.\
값을 바꾸면 기존 번호의 별칭만 수정합니다.\
생략하면 콘솔에 저장된 별칭을 유지하고, 빈 문자열을 지정하면 별칭을 지웁니다.

## 출력 속성

- `number`는 배정된 대표번호입니다.
- `account_id`는 번호를 보유한 계정 ID입니다.
- `friendly_name`은 대표번호의 별칭입니다.

## 기존 대표번호 가져오기

```sh
terraform import koreaaitel_representative_number.main ACxxxxxxxx/15880000
```

## 발급 확인 대기

발급 요청의 결과를 확인할 수 없으면 Terraform은 발급 확인 대기 상태를 저장합니다.\
이 상태에서 다시 적용해도 발급 요청을 보내지 않습니다.\
콘솔에서 대표번호 발급 내역을 확인한 뒤 Terraform 상태에서 미확정 리소스를 관리 해제하세요.

```sh
terraform state rm koreaaitel_representative_number.main
```

번호가 배정됐다면 그 번호를 가져오세요.\
발급되지 않았음을 확인했다면 다시 적용할 수 있습니다.

## 반납

`terraform destroy`를 실행하거나 리소스 선언을 제거하고 적용하면 대표번호가 반납됩니다.\
반납된 번호는 다른 계정에 배정될 수 있습니다.\
번호를 보유한 채 Terraform 관리에서 제거하려면 `removed` 블록에 `destroy = false`를 설정하고, `from`에 대표번호 리소스 주소를 지정하세요. [번호 관리 해제 예제](phone_number.md#관리-해제와-반납)
