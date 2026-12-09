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
- `instructions` 에이전트 지침입니다. 최대 16,000자입니다.
- `greeting`을 `true`로 설정하면 통화 연결 직후 에이전트가 먼저 인사합니다.
- `configuration` [모델 내장 음성](#모델-내장-음성) · [지식 검색](#지식-검색)
- `transfer` [상담원 전환 설정](#상담원-전환)

## 모델 내장 음성

내장 음성을 설정할 때는 `output_mode`, `llm.model`, `llm.voice`가 필수입니다. [지원 모델과 음성](#내장-음성-id)

```hcl
resource "koreaaitel_agent" "realtime" {
  name = "GPT Realtime 상담"

  configuration = {
    output_mode = "realtime_voice"
    llm = {
      model = "gpt-realtime-2.1-mini"
      voice = "marin"
    }
  }
}

resource "koreaaitel_agent" "live" {
  name = "GPT-Live 상담"

  configuration = {
    output_mode = "live"
    llm = {
      model = "gpt-live-1.1"
      voice = "noeul"
    }
  }
}
```

`llm.provider`의 기본값은 `realtime_voice`에서 `openai-realtime`, `live`에서 `openai-live`입니다.

`configuration`을 생략하면 신규 에이전트는 GPT Realtime Mini와 Cartesia 기본 음성을 사용합니다. 기존 에이전트는 현재 실행 설정을 유지합니다. 모드를 변경해도 언어와 생략한 지식 검색 설정은 유지됩니다.

## 지식 검색

```hcl
resource "koreaaitel_agent" "support" {
  name = "고객센터"

  configuration = {
    knowledge = {
      enabled = true
    }
  }
}
```

`enabled`는 지식 검색을 켜거나 끕니다. `knowledge`를 생략하면 현재 설정을 유지합니다.

검색할 문서는 에이전트에 등록합니다. [Terraform 지식 문서 리소스](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/docs/resources/agent_knowledge_document.md) · [공개 API](https://docs.koreaaitel.com/agents#지식-문서-등록)

## 상담원 전환

```hcl
variable "support_phone_number" {
  type = string
}

resource "koreaaitel_agent" "support" {
  name         = "고객센터"
  instructions = "상담원 연결을 요청하면 상담팀으로 연결하세요."

  transfer = {
    enabled = true
    targets = [
      { label = "상담팀", number = var.support_phone_number }
    ]
    on_failure = { action = "return" }
  }
}
```

- `enabled` (필수) `true`는 전환을 켭니다. `false`는 대상과 세부 설정을 보존한 채 전환을 끕니다.
- `targets` 전환을 켤 때 1~5개가 필요합니다. 대상마다 `label`(중복 없는 1~20자 이름)과 `number`(국내 전화번호)를 지정합니다.
- `timeout` 응답 대기 시간입니다. 10~60초를 정수로 지정합니다.
- `on_failure.action` 연결 실패 시 `return`은 AI가 이어받고 `hangup`은 통화를 종료합니다. `on_failure`를 설정할 때 필수입니다.

`transfer`를 생략하면 기존 설정을 유지합니다.

발신번호 범위를 지정한 API 키는 전환 설정을 변경할 수 없습니다. [상담원 전환 API](https://docs.koreaaitel.com/api-reference/claw-ops-api/agents/put-agent-transfer)

## 출력 속성

- `agent_id` 에이전트 ID입니다. 번호의 착신 대상으로 사용할 수 있습니다.
- `account_id` 에이전트를 보유한 계정 ID입니다.

## 가져오기

가져오기 ID는 `<계정 ID>/<에이전트 ID>`입니다.

생성 확인 대기 중이면 콘솔에서 결과를 확인한 뒤 대기 상태를 정리하세요. 생성됐다면 가져오고, 미생성이면 다시 적용합니다. [대기 상태 정리](https://developer.hashicorp.com/terraform/cli/commands/state/rm)

## 삭제

착신에 사용 중인 에이전트를 삭제하려면 연결된 번호의 착신 대상을 먼저 변경하세요.

## 내장 음성 ID

### GPT Realtime

`output_mode = "realtime_voice"`에서 `gpt-realtime-2.1`과 `gpt-realtime-2.1-mini`를 사용할 수 있습니다.

`marin`, `cedar`, `alloy`, `ash`, `ballad`, `coral`, `echo`, `sage`, `shimmer`, `verse`

### GPT-Live

`output_mode = "live"`에서 `gpt-live-1.1`을 사용할 수 있습니다.

`quartz`, `ripple`, `vesper`, `willow`, `stone`, `gleam`, `meridian`, `bossa`, `tempo`, `beacon`, `delta`, `cinder`, `noeul`, `marin`, `cedar`, `alloy`, `ash`, `ballad`, `coral`, `echo`, `sage`, `shimmer`, `verse`, `brise`, `calandria`, `compas`, `destello`, `flitz`, `halo`, `harema`, `hornero`, `juni`, `luciernaga`, `nira`, `nuri`, `pearl`, `shida`, `sillage`
