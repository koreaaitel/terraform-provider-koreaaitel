---
page_title: koreaaitel_phone_number 리소스
description: 070 번호 또는 대표번호 한 개를 발급하고 관리합니다.
---

# koreaaitel_phone_number

리소스마다 070 번호 또는 대표번호 한 개가 배정됩니다.\
필요한 번호 개수만큼 리소스를 선언하세요.

```hcl
resource "koreaaitel_phone_number" "main" {}
```

## 번호 유형

| `type` | 발급되는 번호 |
| --- | --- |
| `DID` | 070 번호. 유형을 생략하면 이 값이 적용됩니다. |
| `REPRESENTATIVE` | 전국 대표번호. 발급 가능한 번호 중 하나가 자동 배정됩니다. |

```hcl
resource "koreaaitel_phone_number" "representative" {
  type = "REPRESENTATIVE"
}

output "representative_number" {
  value = koreaaitel_phone_number.representative.number
}
```

기존 리소스의 `type`을 변경하면 사용 중인 번호를 반납하고 새 번호를 발급합니다.\
기존 번호와 새 번호를 모두 유지하려면 리소스를 하나 더 선언하세요.\
대표번호의 이용 조건과 착신 설정은 [대표번호 발급 안내](https://koreaaitel.com/docs/phone-numbers#대표번호-발급)를 참고하세요.

## 여러 번호 발급하기

```hcl
resource "koreaaitel_phone_number" "lines" {
  for_each = toset(["sales", "support", "billing"])
}

output "phone_numbers" {
  value = { for name, line in koreaaitel_phone_number.lines : name => line.number }
}
```

이름별로 번호 한 개씩 총 세 개를 발급합니다.\
계정의 번호 발급 한도가 적용됩니다.

## 별칭 설정

```hcl
resource "koreaaitel_phone_number" "main" {
  friendly_name = "고객센터"
}
```

`friendly_name`은 콘솔에서 번호의 용도를 구분할 때 사용하는 별칭입니다.\
값을 바꾸고 `terraform apply`를 실행하면 기존 번호의 별칭만 수정합니다.\
속성을 생략하면 콘솔에 저장된 별칭을 유지합니다.\
별칭을 지우려면 `friendly_name = ""`로 설정하세요.\
별칭은 앞뒤 공백을 제외해 최대 50자이며 줄바꿈과 제어문자를 사용할 수 없습니다.

## 출력 속성

- `number`는 배정된 번호입니다.
- `account_id`는 번호를 보유한 한국AI통신 계정 ID입니다.
- `friendly_name`은 번호의 별칭입니다. 별칭이 없으면 빈 문자열입니다.

## 발급 확인 대기

070 번호를 발급할 때 프로바이더는 [공개 API](https://koreaaitel.com/docs/phone-numbers#번호-고르기)에서 후보 번호를 조회한 뒤 그 번호를 지정해 발급합니다.\
발급 전에 다른 사용자가 후보를 받으면 다음 후보를 시도합니다.

발급 응답을 받지 못하면 선택한 후보를 Terraform 상태에 저장합니다.\
발급 확인 대기 중에는 `number`가 비어 있습니다.\
같은 상태에서 `terraform apply`를 다시 실행하면 저장한 후보만 확인합니다.

후보가 이미 계정에 표시되거나 발급 결과가 요청한 번호와 다르면 콘솔에서 이번 요청으로 발급된 번호를 확인하세요.\
확인한 번호를 연결하려면 해당 리소스의 대기 상태를 `terraform state rm`으로 제거한 뒤 `terraform import`를 실행합니다.

대표번호는 서버가 자동으로 배정합니다.\
발급 요청의 결과를 확인할 수 없으면 Terraform에 대기 상태를 저장하고, 다음 `apply`에서도 발급 요청을 보내지 않습니다.\
콘솔에서 발급 내역을 확인한 뒤 `terraform state rm`으로 대기 상태를 제거하세요.\
번호가 배정됐다면 그 번호를 가져오고, 발급되지 않았음을 확인했다면 다시 적용합니다.

프로세스가 강제 종료돼 상태를 저장하지 못한 경우에도 콘솔에서 최근 발급 내역을 먼저 확인하세요.

## 기존 번호 가져오기

이미 보유한 번호는 리소스를 선언하고 `<계정 ID>/<번호>` 형식으로 가져옵니다.\
대표번호를 가져올 리소스에는 `type = "REPRESENTATIVE"`를 먼저 지정하세요.

```sh
terraform import koreaaitel_phone_number.main ACxxxxxxxx/07000000000
terraform import koreaaitel_phone_number.representative ACxxxxxxxx/15880000
```

여러 번호를 발급하는 구성에서는 각 번호의 Terraform 주소를 사용합니다.\
위 예제에서 영업 회선의 주소는 `koreaaitel_phone_number.lines["sales"]`입니다.

## 관리 해제와 반납

`terraform destroy`를 실행하거나 리소스 선언을 제거하고 `terraform apply`를 실행하면 번호가 [반납](https://koreaaitel.com/docs/api/numbers/deleteNumber)됩니다.\
반납한 번호는 다른 계정에 배정될 수 있으므로 Terraform 계획에서 대상 번호를 확인하세요.

발급 확인 대기 중인 리소스는 콘솔에서 발급 결과를 먼저 확인하세요.\
번호가 배정됐다면 해당 번호를 Terraform에 가져온 뒤 반납할 수 있습니다.

번호를 보유한 채 Terraform 관리에서 제거하려면 리소스 선언과 해당 리소스를 참조하는 출력을 제거한 뒤 다음 블록을 추가합니다.

```hcl
removed {
  from = koreaaitel_phone_number.main

  lifecycle {
    destroy = false
  }
}
```

중요한 번호의 리소스 선언에 `lifecycle { prevent_destroy = true }`를 설정하면 Terraform이 해당 선언을 유지하는 동안 삭제를 막습니다.
