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
| `timezone` | 현재 날짜와 시각을 제공할 IANA 시간대(예: `Asia/Seoul`, `America/New_York`). 생성 시 생략하면 서울, 수정 시 생략하면 기존 설정 유지. `""`로 해제. `null`은 생략과 같습니다. |
| `instructions` | 에이전트 지침. 최대 16,000자. |
| `greeting` | 연결 직후 에이전트가 먼저 인사할지 지정합니다. |
| `max_duration_seconds` | 연결 후 최대 통화 시간. 10~7,200초, `0`은 제한 해제. |
| `begin_message_delay_ms` | 발신 전화가 연결된 뒤 첫 인사까지 기다리는 시간. `greeting = true`일 때 적용되며 0~5,000ms를 지정합니다. |
| `outbound_prewarm` | 발신 전화에 상대가 응답하기 전에 첫 인사를 준비할지 지정합니다. 신규 에이전트 기본값은 `true`. |
| `language` | 기본 언어 코드. 신규 에이전트 기본값은 `ko`. |
| 엔진 블록 | [엔진](#엔진) 중 하나: `openai_realtime`, `openai_live`, `gemini_duplex`, `xai_realtime`, `elevenlabs_realtime`, `elevenlabs_agent`, `pipeline` |
| `knowledge` | [지식 검색](#지식-검색) |
| `configuration` | 사용 중단 예정. [기존 configuration에서 옮기기](#기존-configuration에서-옮기기) |
| `live_events` | [통화 중 이벤트](#통화-중-이벤트) |
| `transfer` | [상담원 전환](#상담원-전환) |
| `idle` | [무응답 처리](#무응답-처리) |

통화 설정을 생략하면 현재 값을 따릅니다. 신규 에이전트는 최대 시간 제한 없이 대기 시간 0ms로 시작합니다.

## 엔진

에이전트가 듣고 말하는 방식을 엔진 블록 하나로 고릅니다. 엔진 블록은 하나만 지정할 수 있고, 다른 블록으로 바꾸면 같은 에이전트에서 엔진만 바뀝니다(에이전트 ID는 그대로입니다).

| 블록 | 엔진 | 목소리 |
| --- | --- | --- |
| `openai_realtime` | OpenAI Realtime | 모델 내장 음성(`voice`) 또는 외부 TTS(`tts`) |
| `openai_live` | OpenAI GPT-Live(전이중) | 모델 내장 음성 |
| `gemini_duplex` | Gemini Live Duplex 1(실험) | Fola, Kore, Puck |
| `xai_realtime` | xAI Grok Voice | 모델 내장 음성 |
| `elevenlabs_realtime` | ElevenLabs Realtime | ElevenLabs 음성 |
| `elevenlabs_agent` | ElevenLabs 에이전트 | ElevenLabs 음성 |
| `pipeline` | 음성 인식 → 텍스트 LLM → 음성 합성 | 외부 TTS(`tts`) |

엔진을 그대로 두고 일부 값만 생략하면 생략한 값은 현재 설정을 유지합니다. 다른 엔진으로 바꾸면 `language`와 `knowledge`를 뺀 실행 설정이 새 블록의 값으로 바뀝니다. 엔진 블록을 지우면 Terraform이 엔진을 관리하지 않고 현재 설정을 그대로 둡니다. 엔진 블록 없이 만든 에이전트는 GPT Realtime Mini와 Cartesia 기본 음성을 사용합니다.

아래 예제의 `data.koreaaitel_agent_voice.anna`는 ElevenLabs 기본 음성 `Anna Kim - Tender, Calm and Clear`를 찾은 데이터 소스입니다. 음성 ID는 [koreaaitel_agent_voice 데이터 소스](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/docs/data-sources/agent_voice.md)로 이름에서 찾을 수 있습니다.

### openai_realtime

```hcl
resource "koreaaitel_agent" "realtime" {
  name = "GPT Realtime 상담"

  openai_realtime = {
    model = "gpt-realtime-2.1-mini"
    voice = "marin"
  }
}

resource "koreaaitel_agent" "realtime_tts" {
  name = "GPT Realtime + 외부 목소리"

  openai_realtime = {
    model = "gpt-realtime-2.1"
    tts = {
      provider = "elevenlabs"
      model    = "eleven_v4_turbo"
      voice    = data.koreaaitel_agent_voice.anna.id
    }
  }
}
```

| 인자 | 설명 |
| --- | --- |
| `model` | 필수. `gpt-realtime-2.1` 또는 `gpt-realtime-2.1-mini`. |
| `voice` | [내장 음성 ID](#내장-음성-id). `tts`와 둘 중 하나만 지정합니다. |
| `tts` | 외부 TTS 목소리. [TTS 인자](#tts-인자) |
| `vad` | 우리 쪽 발화 감지. [VAD와 턴 인자](#vad와-턴-인자) |
| `turn` | 말 차례와 끼어들기. [VAD와 턴 인자](#vad와-턴-인자) |

### openai_live

```hcl
openai_live = {
  model = "gpt-live-1.1"
  voice = "noeul"
}
```

| 인자 | 설명 |
| --- | --- |
| `model` | 필수. `gpt-live-1.1`. |
| `voice` | 필수. [내장 음성 ID](#내장-음성-id) |

### gemini_duplex

```hcl
language = "ko"
greeting = true

gemini_duplex = {
  voice                  = "Kore"
  thinking_level         = "high"
  backchannel_frequency  = "high"
  interruption_frequency = "low"
}
```

모델은 `gemini-live-duplex-1`로 고정됩니다. 한국어는 실험 단계이며 `language`는 대화 지침에만 반영됩니다.
`greeting = true`는 먼저 인사하도록 요청합니다. 실제 인사 시점과 표현은 모델이 결정합니다.

| 설정 | 가능한 값 | 새 에이전트 기본값 |
| --- | --- | --- |
| `voice` | `Fola`, `Kore`, `Puck` | `Fola` |
| `thinking_level` | `low`, `medium`, `high` | `medium` |
| `backchannel_frequency` | `low`, `default`, `high` | `default` |
| `interruption_frequency` | `low`, `default`, `high` | `default` |

같은 엔진에서 생략한 값은 기존 설정을 유지합니다. 두 빈도는 모델 지침으로 전달되며 정확한 횟수를 보장하지 않습니다.
외부 STT·TTS, VAD, 무응답 재안내는 지원하지 않습니다.
무응답 재안내를 사용하던 에이전트는 `idle = { enabled = false }`로 꺼 주세요.

### xai_realtime

```hcl
xai_realtime = {
  model = "grok-voice-3.0"
  voice = "luna"
}
```

| 인자 | 설명 |
| --- | --- |
| `model` | 필수. `grok-voice-3.0`. |
| `voice` | 필수. Grok Voice 내장 음성 ID. |
| `speed` | 말하기 속도. 0.7~1.5. |

### elevenlabs_realtime

```hcl
elevenlabs_realtime = {
  model = "eleven_realtime_v1_max"
  voice = data.koreaaitel_agent_voice.anna.id
}
```

| 인자 | 설명 |
| --- | --- |
| `model` | 필수. `eleven_realtime_v1_max` 또는 `eleven_realtime_v1_mini`. |
| `voice` | 필수. ElevenLabs 음성 ID(20자 영숫자). |
| `turn_eagerness` | 상대 말이 끝났다고 보는 빠르기. `low`, `medium`, `high`. |

### elevenlabs_agent

한국AI통신이 에이전트 설정으로 ElevenLabs 에이전트를 만들어 관리합니다. ElevenLabs 계정이나 키는 필요 없습니다. 말 차례와 끼어들기는 ElevenLabs가 판단합니다.

```hcl
resource "koreaaitel_agent" "support" {
  name         = "상담"
  timezone     = "Asia/Seoul"
  instructions = file("prompt.md")
  language     = "ko"
  knowledge    = { enabled = true }

  elevenlabs_agent = {
    llm           = "deepseek-v41-flash"
    voice         = data.koreaaitel_agent_voice.anna.id
    first_message = "안녕하세요, 한국AI통신입니다."
  }

  idle = {
    enabled    = true
    timeout    = 10
    max_nudges = 1
  }
}
```

| 인자 | 설명 |
| --- | --- |
| `llm` | 필수. 응답을 만드는 LLM. `deepseek-v41-flash`, `gemini-3.5-flash`, `gemini-3.5-flash-lite`, `gpt-5.4-mini`, `claude-haiku-4-5`, `claude-sonnet-4-6`. |
| `voice` | 필수. ElevenLabs 음성 ID(20자 영숫자). |
| `first_message` | 연결 직후 먼저 하는 말. 최대 400자이며 `greeting = true`일 때 씁니다. 통화 변수(`{{call.customer_number}}` 등)를 쓸 수 있습니다. |

이 엔진에서는 `begin_message_delay_ms`, `outbound_prewarm`, `idle.prompt`를 쓰지 않으므로 지정하면 계획 단계에서 오류가 납니다. `idle`은 `enabled`, `timeout`, `max_nudges`만 씁니다. 상담원 전환, 지식 검색, 통화 중 이벤트, 최대 통화 시간은 다른 엔진과 같게 동작합니다.

에이전트를 삭제하면 ElevenLabs 쪽 에이전트는 통화 기록 보존을 위해 진행 중인 통화가 없고 마지막 통화 뒤 4시간이 지난 다음 정리됩니다.

### pipeline

```hcl
pipeline = {
  stt = { model = "gpt-4o-transcribe" }
  llm = { model = "gpt-5.4-mini" }
  tts = {
    provider = "elevenlabs"
    model    = "eleven_v4_turbo"
    voice    = data.koreaaitel_agent_voice.anna.id
  }
}
```

| 인자 | 설명 |
| --- | --- |
| `stt.model` | 필수. `gpt-4o-transcribe`, `gpt-4o-mini-transcribe`, `whisper-1`. |
| `stt.language` | 인식 언어 코드. |
| `llm.model` | 필수. OpenAI 텍스트 모델 ID. 예: `gpt-5.4-mini`. |
| `tts` | 필수. [TTS 인자](#tts-인자) |
| `vad`, `turn` | [VAD와 턴 인자](#vad와-턴-인자) |

### TTS 인자

| 인자 | 설명 |
| --- | --- |
| `provider` | 필수. `cartesia`, `elevenlabs`, `google`, `typecast`, `xai`. |
| `model` | 필수. 제공자의 TTS 모델. 예: `sonic-3.5`, `eleven_v4_turbo`, `chirp_3`, `ssfm-v31`. |
| `voice` | 필수. 음성 ID. |
| `speed` | 말하기 속도. 제공자마다 범위가 다릅니다. |

### VAD와 턴 인자

`openai_realtime`과 `pipeline`에서만 씁니다. `openai_realtime`에 `vad`를 지정하면 모델 서버의 턴 감지 대신 우리 쪽 발화 감지를 씁니다.

| `vad` 인자 | 설명 |
| --- | --- |
| `min_silence_duration` | 말이 끝났다고 볼 침묵 길이(초). 0~3. |
| `min_speech_duration` | 말로 인정할 최소 길이(초). 0~1. |
| `prefix_padding_duration` | 말 앞에 붙여 보낼 길이(초). 0~2. |
| `activation_threshold` | 말로 판정할 확률 기준. 0~1. |

| `turn` 인자 | 설명 |
| --- | --- |
| `allow_interruptions` | 상대가 말하면 에이전트 말을 멈출지 지정합니다. |
| `min_endpointing_delay` | 말이 끝난 뒤 응답 전 최소 대기(초). 0~5. |
| `max_endpointing_delay` | 말이 끝난 뒤 응답 전 최대 대기(초). 0~15. |
| `min_interruption_duration` | 끼어들기로 인정할 최소 길이(초). 0~2. |

## 지식 검색

```hcl
resource "koreaaitel_agent" "support" {
  name = "고객센터"

  knowledge = {
    enabled = true
    top_k   = 3
  }
}
```

| `knowledge` 인자 | 설명 |
| --- | --- |
| `enabled` | 등록한 지식 문서를 통화 중 검색할지 지정합니다. 신규 에이전트 기본값은 `false`. |
| `top_k` | 한 번에 검색할 문서 조각 수. 1~10, 신규 에이전트 기본값은 5. |

각 인자를 독립적으로 지정할 수 있습니다. 생략한 설정은 현재 값을 유지합니다. [지식 문서 리소스](https://github.com/koreaaitel/terraform-provider-koreaaitel/blob/main/docs/resources/agent_knowledge_document.md)

## 기존 configuration에서 옮기기

`configuration`은 다음 메이저 버전에서 제거됩니다. 엔진 블록, `language`, `knowledge`와 함께 쓸 수 없으므로 한 번에 옮기세요. 값이 같으면 옮겨도 API를 다시 호출하지 않습니다.

| 기존 | 새 인자 |
| --- | --- |
| `configuration.output_mode = "realtime_voice"`, `llm.model`, `llm.voice` | `openai_realtime = { model, voice }` |
| `configuration.output_mode = "live"`, `llm.model`, `llm.voice` | `openai_live = { model, voice }` |
| `configuration.language` | `language` |
| `configuration.knowledge` | `knowledge` |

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

`openai_realtime`에서 `gpt-realtime-2.1`과 `gpt-realtime-2.1-mini`를 사용할 수 있습니다.

`marin`, `cedar`, `alloy`, `ash`, `ballad`, `coral`, `echo`, `sage`, `shimmer`, `verse`

### GPT-Live

`openai_live`에서 `gpt-live-1.1`을 사용할 수 있습니다.

`quartz`, `ripple`, `vesper`, `willow`, `stone`, `gleam`, `meridian`, `bossa`, `tempo`, `beacon`, `delta`, `cinder`, `noeul`, `marin`, `cedar`, `alloy`, `ash`, `ballad`, `coral`, `echo`, `sage`, `shimmer`, `verse`, `brise`, `calandria`, `compas`, `destello`, `flitz`, `halo`, `harema`, `hornero`, `juni`, `luciernaga`, `nira`, `nuri`, `pearl`, `shida`, `sillage`
