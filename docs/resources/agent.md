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

| 인자 | 설명 |
| --- | --- |
| `name` | 에이전트 이름. 필수, 최대 80자. |
| `instructions` | 에이전트 지침. 최대 16,000자. |
| `greeting` | 연결 직후 에이전트가 먼저 인사할지 지정합니다. |
| `max_duration_seconds` | 연결 후 최대 통화 시간. 10~7,200초, `0`은 제한 해제. |
| `begin_message_delay_ms` | 발신 전화가 연결된 뒤 첫 인사까지 기다리는 시간. `greeting = true`일 때 적용되며 0~5,000ms를 지정합니다. |
| `outbound_prewarm` | 발신 전화에 상대가 응답하기 전에 첫 인사를 준비할지 지정합니다. 신규 에이전트 기본값은 `true`. |
| `configuration` | [모델 내장 음성과 기본 언어](#모델-내장-음성), [지식 검색](#지식-검색) |
| `live_events` | [통화 중 이벤트](#통화-중-이벤트) |
| `transfer` | [상담원 전환](#상담원-전환) |
| `idle` | [무응답 처리](#무응답-처리) |

통화 설정을 생략하면 현재 값을 따릅니다. 신규 에이전트는 최대 시간 제한 없이 대기 시간 0ms로 시작합니다.

## 모델 내장 음성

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

| `configuration` 인자 | 설명 |
| --- | --- |
| `output_mode` | 음성 설정 시 필수. `realtime_voice` 또는 `live`. |
| `llm.model` | 음성 설정 시 필수. [지원 모델](#내장-음성-id) |
| `llm.voice` | 음성 설정 시 필수. [내장 음성 ID](#내장-음성-id) |
| `llm.provider` | 기본값은 `realtime_voice`에서 `openai-realtime`, `live`에서 `openai-live`. |
| `language` | 기본 언어 코드. 신규 에이전트 기본값은 `ko`. |

`language`만 지정할 수 있습니다. 음성 설정을 생략하면 기존 에이전트는 현재 음성을 유지하고 신규 에이전트는 GPT Realtime Mini와 Cartesia 기본 음성을 사용합니다.

## 지식 검색

```hcl
resource "koreaaitel_agent" "support" {
  name = "고객센터"

  configuration = {
    knowledge = {
      enabled = true
      top_k   = 3
    }
  }
}
```

| `configuration.knowledge` 인자 | 설명 |
| --- | --- |
| `enabled` | 등록한 지식 문서를 통화 중 검색할지 지정합니다. 신규 에이전트 기본값은 `false`. |
| `top_k` | 한 번에 검색할 문서 조각 수. 1~10, 신규 에이전트 기본값은 5. |

각 인자를 독립적으로 지정할 수 있습니다. 생략한 설정은 현재 값을 유지합니다. [지식 문서 리소스](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/docs/resources/agent_knowledge_document.md)

## 통화 중 이벤트

```hcl
resource "koreaaitel_agent" "support" {
  name = "고객센터"

  live_events = {
    events = ["transcript.final", "dtmf.received"]
  }
}
```

| 이벤트 | 설명 |
| --- | --- |
| `transcript.final` | 확정된 발화 텍스트 |
| `transcript.partial` | 발화 중간의 텍스트 |
| `dtmf.received` | 상대방이 누른 키 |
| `dtmf.sent` | 에이전트가 전송한 키 |

`events = []`로 수집을 끕니다. `live_events`를 생략하면 현재 설정을 유지합니다. [이벤트 조회 API](https://docs.koreaaitel.com/api-reference/claw-ops-api/calls/list-call-live-events) · [실시간 스트림 API](https://docs.koreaaitel.com/api-reference/claw-ops-api/calls/stream-call-live-events)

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

| `transfer` 인자 | 설명 |
| --- | --- |
| `enabled` | 필수. `false`로 설정하면 대상과 세부 설정을 보존한 채 전환을 끕니다. |
| `targets` | 활성화 시 1~5개 필요. 항목마다 중복 없는 `label`(1~20자)과 국내 전화번호 `number`를 지정합니다. |
| `timeout` | 응답 대기 시간. 10~60초, 정수. |
| `on_failure.action` | `on_failure`를 지정할 때 필수. 연결 실패 시 `return`은 AI가 이어받고, `hangup`은 통화를 종료합니다. |

`transfer`를 생략하면 기존 설정을 유지합니다.

발신번호 범위를 지정한 API 키는 전환 설정을 변경할 수 없습니다. [상담원 전환 API](https://docs.koreaaitel.com/api-reference/claw-ops-api/agents/put-agent-transfer)

## 무응답 처리

```hcl
resource "koreaaitel_agent" "support" {
  name = "고객센터"

  idle = {
    enabled    = true
    timeout    = 8
    prompt     = "제 목소리가 들리시나요?"
    max_nudges = 1
  }
}
```

| `idle` 인자 | 설명 |
| --- | --- |
| `enabled` | 무응답 처리 사용 여부. 기본값 `false`. |
| `timeout` | 양쪽이 조용해진 뒤 기다리는 시간. 3~120초, 기본값 8초. |
| `prompt` | 다시 물을 때 참고할 문구. 최대 100자, 기본값 `여보세요?`. 실제 문장은 에이전트가 생성합니다. |
| `max_nudges` | 다시 묻는 최대 횟수. 0~5회, 기본값 1회. 0이면 첫 무응답에서 종료 단계로 넘어갑니다. |

기본값은 신규 에이전트에 적용됩니다. 기존 에이전트에서 생략한 필드는 현재 설정을 따릅니다.

## 출력 속성

| 속성 | 설명 |
| --- | --- |
| `agent_id` | 에이전트 ID. 번호 착신 대상으로 사용할 수 있습니다. |
| `account_id` | 에이전트를 보유한 계정 ID. |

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
