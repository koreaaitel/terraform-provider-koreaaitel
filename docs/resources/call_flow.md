---
page_title: koreaaitel_call_flow 리소스
description: 한국AI통신 콜 플로우를 관리합니다.
---

# koreaaitel_call_flow

한국AI통신 콜 플로우를 관리합니다.

## 사용 예제

### Terraform에서 정의하기

평일 09:00~18:00(한국시간)에는 에이전트로 연결하고, 그 외에는 영업시간을 안내한 뒤 종료합니다.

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

`main.tf`와 `call-flow.json`을 같은 디렉터리에 둡니다. [전체 예제](https://github.com/koreaaitel/terraform-provider-koreaaitel/tree/main/examples/call-flow)

```hcl
resource "koreaaitel_call_flow" "support" {
  name  = "고객센터 안내"
  graph = file("${path.module}/call-flow.json")
}
```

## 인자

- `name` (필수) 콜 플로우 이름입니다. 최대 80자입니다.
- `graph` (필수) `version`, `start`, `nodes`를 포함하는 JSON 문자열입니다. 다른 리소스의 값을 참조할 때는 `jsonencode()`를 사용합니다. [그래프 스키마](https://docs.koreaaitel.com/api-reference/claw-ops-api/call-flows/create-call-flow)

## 출력 속성

- `call_flow_id`는 콜 플로우 ID입니다. 번호의 착신 대상으로 사용할 수 있습니다.
- `account_id`는 콜 플로우를 보유한 계정 ID입니다.

## 가져오기

가져오기 ID는 `<계정 ID>/<콜 플로우 ID>`입니다. 기존 `name`과 `graph`는 조회 응답에서 확인합니다. [콜 플로우 조회 API](https://docs.koreaaitel.com/api-reference/claw-ops-api/call-flows/get-call-flow)

생성 확인 대기 중이면 콘솔에서 결과를 확인한 뒤 대기 상태를 정리하세요. 생성됐다면 가져오고, 미생성이면 다시 적용합니다. [대기 상태 정리](https://developer.hashicorp.com/terraform/cli/commands/state/rm)

## 삭제

착신 번호나 진행 중인 발신 배치에서 사용하는 콜 플로우를 삭제하려면 연결을 먼저 해제하거나 배치를 완료하세요.
