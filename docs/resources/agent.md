---
page_title: koreaaitel_agent 리소스
description: 한국AI통신 음성 에이전트를 관리합니다.
---

# koreaaitel_agent

한국AI통신 음성 에이전트를 관리합니다.

## 사용 예제

```hcl
resource "koreaaitel_agent" "support" {
  name         = "고객센터"
  instructions = "고객의 문의를 확인하고 필요한 정보를 안내하세요."
}

resource "koreaaitel_phone_number" "support" {
  inbound_routing = {
    type   = "AGENT"
    target = koreaaitel_agent.support.agent_id
  }
}
```

## 인자

- `name` (필수) 에이전트 이름입니다. 최대 80자입니다.
- `instructions` (선택) 에이전트 지침입니다. 최대 16,000자입니다.
- `greeting` (선택) 통화 연결 직후 에이전트가 먼저 인사할지 지정합니다.

선택 인자는 생성 시 생략하면 서비스 기본값을 사용하고, 기존 에이전트에서는 현재 값을 유지합니다.

## 출력 속성

- `agent_id`는 에이전트 ID입니다. 번호의 착신 대상으로 사용할 수 있습니다.
- `account_id`는 에이전트를 보유한 계정 ID입니다.

## 가져오기

가져오기 ID는 `<계정 ID>/<에이전트 ID>` 형식입니다.

생성 확인 대기 중이면 콘솔에서 생성 여부를 확인하세요. 대기 상태를 정리한 뒤 생성된 에이전트는 가져오고, 미생성을 확인한 경우 다시 적용합니다. [상태 정리 방법](https://developer.hashicorp.com/terraform/cli/commands/state/rm)

## 삭제

착신에 사용 중인 에이전트를 삭제하려면 연결된 번호의 착신 대상을 먼저 변경하세요.
