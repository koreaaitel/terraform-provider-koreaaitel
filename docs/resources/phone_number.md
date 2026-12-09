---
page_title: koreaaitel_phone_number 리소스
description: 한국AI통신 전화번호를 관리합니다.
---

# koreaaitel_phone_number

한국AI통신 전화번호를 관리합니다.

## 사용 예제

```hcl
resource "koreaaitel_phone_number" "main" {
  friendly_name = "고객센터"
}
```

[번호 유형별 발급 예제](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/README.md#번호-발급) · [에이전트 착신 예제](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/docs/resources/agent.md#사용-예제)

## 인자

리소스의 인자는 모두 선택입니다.

- `type` 기본값은 `DID`입니다. 유형을 변경하면 번호가 교체됩니다. [번호 유형](#번호-유형)
- `friendly_name` 최대 50자의 별칭입니다. 빈 문자열로 별칭을 지웁니다.
- `inbound_routing` [착신 설정](#착신-설정)
- `recording_enabled` 통화 녹음 여부입니다. 녹음하려면 계정에서도 녹음을 켜야 합니다.
- `reject_caller_id_restricted`가 `true`이면 발신번호가 표시제한된 수신 통화를 거절합니다.

별칭·착신·통화 옵션을 생략하면 현재 값을 유지합니다. 050의 녹음과 표시제한 거절은 한국AI통신을 거쳐 연결되는 통화에 적용됩니다.

### 번호 유형

- `DID` 070 번호
- `REPRESENTATIVE` 전국 대표번호
- `SAFETY` 050 안심번호
- `TOLL_FREE` 080 수신자부담 번호

### 착신 설정

`inbound_routing`에 `type`과 해당 `target`을 지정합니다. 계정 리소스를 연결할 때는 같은 계정의 ID를 사용합니다.

- `AGENT` 에이전트 ID
- `CALLFLOW` 콜 플로우 ID
- `FORWARD` 하이픈 없는 국내 번호(080 제외)
- `SIP` 활성 SIP 엔드포인트 ID(활성 라우트 1개 이상)
- `SOFTPHONE` 활성 SIP 단말 자격 증명 ID
- `WEBHOOK` 수신 시 VoiceML을 반환하는 HTTP(S) URL. [VoiceML](https://koreaaitel.com/docs/build/voiceml)

대표번호와 050은 `FORWARD`를 사용합니다. 050은 같은 계정의 070 또는 대표번호로 연결합니다. 050 통신사 직결과 다중 착신은 콘솔에서 설정합니다.

## 출력 속성

- `number`는 발급된 번호입니다. 발급 확인 대기 중에는 비어 있습니다.
- `account_id`는 번호를 보유한 계정 ID입니다.

## 가져오기

기존 번호와 같은 `type`을 선언하고, 가져오기 ID로 `<계정 ID>/<번호>`를 지정합니다.

발급 확인 대기 중이면 콘솔에서 결과를 확인한 뒤 대기 상태를 정리하세요. 발급된 번호는 가져오고, 미발급이면 다시 적용합니다. [대기 상태 정리](https://developer.hashicorp.com/terraform/cli/commands/state/rm)

## 반납

리소스를 삭제하면 번호를 반납합니다. [번호를 유지한 채 Terraform 관리만 해제하는 방법](https://developer.hashicorp.com/terraform/language/block/removed)
