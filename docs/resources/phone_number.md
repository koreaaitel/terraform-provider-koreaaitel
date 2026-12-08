---
page_title: koreaaitel_phone_number 리소스
description: 한국AI통신 번호 한 개를 발급하고 관리합니다.
---

# koreaaitel_phone_number

## 사용 예제

```hcl
resource "koreaaitel_phone_number" "main" {
  friendly_name = "고객센터"
}

output "phone_number" {
  value = koreaaitel_phone_number.main.number
}
```

[번호 여러 개](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/multiple-phone-numbers/main.tf) · [대표번호](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/representative-number/main.tf) · [050·080](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/safety-and-toll-free/main.tf)

## 인자

- `type` (선택) 번호 유형입니다. 기본값은 `DID`이며, 변경하면 번호가 교체됩니다.
- `friendly_name` (선택) 최대 50자의 별칭입니다. 생략하면 현재 별칭을 유지하고, 빈 문자열을 지정하면 별칭을 지웁니다.

| `type` | 번호 |
| --- | --- |
| `DID` | 070 |
| `REPRESENTATIVE` | 전국 대표번호 |
| `SAFETY` | 050 안심번호 |
| `TOLL_FREE` | 080 수신자부담 |

## 출력 속성

- `number`는 발급된 번호입니다. 발급 확인 대기 중에는 비어 있습니다.
- `account_id`는 번호를 보유한 계정 ID입니다.

## 가져오기

기존 번호와 같은 `type`으로 리소스를 선언하고 `<계정 ID>/<번호>`를 지정합니다.

```sh
terraform import koreaaitel_phone_number.main ACxxxxxxxx/07000000000
```

발급 확인 대기 상태라면 콘솔에서 발급 여부를 먼저 확인하세요. 번호가 발급됐다면 `terraform state rm`으로 대기 상태를 정리한 뒤 가져오세요. 발급되지 않았음을 확인했다면 대기 상태를 정리한 뒤 다시 적용합니다.

## 반납

`terraform destroy`를 실행하거나 리소스 선언을 지우고 적용하면 번호를 반납합니다. 번호를 보유한 채 관리만 해제하려면 리소스 선언을 `removed` 블록으로 바꾸고 `destroy = false`를 설정하세요.
