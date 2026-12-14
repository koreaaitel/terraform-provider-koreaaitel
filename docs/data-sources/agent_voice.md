---
page_title: koreaaitel_agent_voice 데이터 소스
description: 에이전트에 쓸 수 있는 음성을 이름으로 찾습니다.
---

# koreaaitel_agent_voice

에이전트에 쓸 수 있는 음성을 이름으로 찾아 음성 ID를 돌려줍니다. 기본 제공 음성과 계정에서 복제한 음성을 찾습니다. 찾은 ID는 엔진 블록의 `voice`나 `tts.voice`에 지정합니다.

## 사용 예제

```hcl
data "koreaaitel_agent_voice" "anna" {
  voice_provider = "elevenlabs"
  name           = "Anna Kim - Tender, Calm and Clear"
}

resource "koreaaitel_agent" "support" {
  name = "상담"

  elevenlabs_agent = {
    llm   = "deepseek-v41-flash"
    voice = data.koreaaitel_agent_voice.anna.id
  }
}
```

## 인자

| 인자 | 설명 |
| --- | --- |
| `voice_provider` | 필수. `elevenlabs`, `cartesia`, `google`, `typecast`. |
| `name` | 필수. 음성의 정확한 이름. 같은 이름이 여러 개면 오류가 나므로 음성 ID를 직접 지정하세요. |

ElevenLabs는 기본 제공 음성(`Han - Conversational`, `Anna Kim - Tender, Calm and Clear`, `Rosa Oh - Calm, Polished and Measured`)과 계정에서 복제한 음성만 찾습니다. Typecast는 전체 목록을 이름으로 검색합니다.

## 출력 속성

| 속성 | 설명 |
| --- | --- |
| `id` | 음성 ID. |
| `model` | 이 음성의 기본 TTS 모델. |
| `description` | 음성 설명. |
| `is_custom` | 계정에서 복제한 음성이면 `true`. |
