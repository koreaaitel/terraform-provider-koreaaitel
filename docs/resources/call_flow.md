---
page_title: koreaaitel_call_flow 리소스
description: 한국AI통신 콜 플로우를 관리합니다.
---

# koreaaitel_call_flow

한국AI통신 콜 플로우를 관리합니다.

## 사용 예제

### Terraform에서 정의하기

에이전트 ID처럼 다른 Terraform 리소스의 값을 참조하려면 `jsonencode()`를 사용합니다.

평일 한국시간 09:00부터 18:00까지는 에이전트가 전화를 받고, 그 외에는 영업시간을 안내한 뒤 통화를 종료합니다.

```hcl
resource "koreaaitel_agent" "support" {
  name = "고객센터"
}

resource "koreaaitel_call_flow" "support" {
  name = "고객센터 영업시간"

  graph = jsonencode({
    version = 1
    start   = "business_hours"
    nodes = {
      business_hours = {
        type = "hours"
        days = {
          for day in ["mon", "tue", "wed", "thu", "fri"] : day => [{ start = "09:00", end = "18:00" }]
        }
        openNext   = "support"
        closedNext = "closed"
      }
      support = {
        type    = "managed_agent"
        agentId = koreaaitel_agent.support.agent_id
      }
      closed = {
        type    = "hangup"
        message = "영업시간은 평일 오전 9시부터 오후 6시까지입니다."
      }
    }
  })
}

resource "koreaaitel_phone_number" "support" {
  inbound_routing = {
    type   = "CALLFLOW"
    target = koreaaitel_call_flow.support.call_flow_id
  }
}
```

수신 콜 플로우의 `managed_agent`는 영업시간 분기처럼 전화에 응답하기 전 단계에 배치합니다. [에이전트 연결 동작](https://platform.koreaaitel.com/docs/voice-agent/managed)

### JSON 파일로 관리하기

그래프를 별도 파일로 관리하려면 `file()`로 읽습니다. [예제 `main.tf`](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/call-flow/main.tf) · [예제 `call-flow.json`](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/examples/call-flow/call-flow.json)

```hcl
resource "koreaaitel_call_flow" "support" {
  name  = "고객센터 안내"
  graph = file("${path.module}/call-flow.json")
}
```

콘솔에서 만든 콜 플로우를 이어서 관리하려면 조회 응답의 `graph` 객체를 파일에 저장하고 기존 콜 플로우를 가져옵니다. `name`에는 조회 응답의 이름을 사용합니다. [콜 플로우 조회 API](https://docs.koreaaitel.com/api-reference/claw-ops-api/call-flows/get-call-flow)

## 인자

- `name` (필수) 콜 플로우 이름입니다. 최대 80자입니다.
- `graph` (필수) `version`, `start`, `nodes`를 포함하는 JSON 문자열입니다. [콜 플로우 API](https://docs.koreaaitel.com/api-reference/claw-ops-api/call-flows/create-call-flow)

## 출력 속성

- `call_flow_id`는 콜 플로우 ID입니다. 번호의 착신 대상으로 사용할 수 있습니다.
- `account_id`는 콜 플로우를 보유한 계정 ID입니다.

## 가져오기

가져오기 ID는 `<계정 ID>/<콜 플로우 ID>` 형식입니다.

생성 확인 대기 중이면 콘솔에서 생성 여부를 확인하세요. 대기 상태를 정리한 뒤 생성된 콜 플로우는 가져오고, 미생성을 확인한 경우 다시 적용합니다. [상태 정리 방법](https://developer.hashicorp.com/terraform/cli/commands/state/rm)

## 삭제

착신 번호나 진행 중인 발신 배치에서 사용하는 콜 플로우를 삭제하려면 연결을 먼저 해제하거나 배치를 완료하세요.
