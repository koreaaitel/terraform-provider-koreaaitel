---
page_title: koreaaitel_phone_number 리소스
description: 한국AI통신 번호 한 개를 발급하고 관리합니다.
---

# koreaaitel_phone_number

한국AI통신 번호 한 개를 발급하고 착신 대상과 통화 설정을 관리합니다.

## 사용 예제

번호를 발급하고 같은 계정의 에이전트로 연결합니다.

```hcl
resource "koreaaitel_phone_number" "main" {
  friendly_name = "고객센터"

  inbound_routing = {
    type   = "AGENT"
    target = "agent-id"
  }
}
```

[번호 유형별 발급과 여러 번호 예제](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/README.md)

## 인자

리소스의 인자는 모두 선택입니다.

- `type`은 번호 유형입니다. 기본값은 `DID`이며, 변경하면 번호가 교체됩니다.
- `friendly_name`은 최대 50자의 별칭입니다. 빈 문자열로 별칭을 지웁니다.
- `inbound_routing`은 착신 방식과 대상입니다.
- `recording_enabled`가 `false`이면 번호의 통화 녹음을 끕니다. 녹음은 계정에서도 활성화되어 있어야 합니다.
- `reject_caller_id_restricted`가 `true`이면 발신번호 표시제한 수신 통화를 거절합니다.

별칭·착신·통화 옵션을 생략하면 현재 값을 유지합니다. 050의 녹음과 표시제한 거절은 한국AI통신을 거쳐 연결되는 통화에 적용됩니다.

### 번호 유형

번호 유형과 착신 방식은 각 표의 대문자 값으로 지정합니다.

| `type` | 번호 |
| --- | --- |
| `DID` | 070 |
| `REPRESENTATIVE` | 전국 대표번호 |
| `SAFETY` | 050 안심번호 |
| `TOLL_FREE` | 080 수신자부담 |

### 착신 설정

`inbound_routing`을 지정할 때는 `type`과 `target`을 모두 입력합니다.

| `inbound_routing.type` | `inbound_routing.target` |
| --- | --- |
| `AGENT` | 같은 계정의 에이전트 ID |
| `CALLFLOW` | 같은 계정의 콜 플로우 ID |
| `FORWARD` | 하이픈 없는 국내 번호. 080은 전환 대상에서 제외됩니다. |
| `SIP` | 같은 계정의 활성 SIP 엔드포인트 ID. 활성 라우트 1개 이상 필요 |
| `SOFTPHONE` | 같은 계정의 활성 SIP 단말 자격 증명 ID |
| `WEBHOOK` | 수신 시 [VoiceML](https://koreaaitel.com/docs/build/voiceml)을 반환하는 HTTP(S) URL |

070·080은 표의 모든 방식을 지원합니다. 대표번호·050은 `FORWARD`를 사용합니다. 050은 같은 계정의 070 또는 대표번호로 전환할 수 있습니다.

050 통신사 직결과 다중 착신은 콘솔에서 설정합니다.

## 출력 속성

- `number`는 발급된 번호입니다. 발급 확인 대기 중에는 비어 있습니다.
- `account_id`는 번호를 보유한 계정 ID입니다.

## 가져오기

기존 번호와 같은 `type`을 선언하고, 가져오기 ID로 `<계정 ID>/<번호>`를 지정합니다.

발급 확인 대기 중이면 콘솔에서 발급 여부를 먼저 확인하세요. 대기 상태를 정리한 뒤 발급된 번호는 가져오고, 미발급을 확인한 경우 다시 적용합니다. [상태 정리 방법](https://developer.hashicorp.com/terraform/cli/commands/state/rm)

## 반납

리소스를 삭제하면 번호를 반납합니다. [번호를 유지한 채 Terraform 관리만 해제하는 방법](https://developer.hashicorp.com/terraform/language/block/removed)
