terraform {
  required_providers {
    koreaaitel = {
      source  = "koreaaitel/koreaaitel"
      version = "~> 0.4.0"
    }
  }
}

data "koreaaitel_agent_voice" "anna" {
  voice_provider = "elevenlabs"
  name           = "Anna Kim - Tender, Calm and Clear"
}

resource "koreaaitel_agent" "support" {
  name         = "고객센터"
  instructions = "고객의 문의를 확인하고 필요한 정보를 안내하세요."
  language     = "ko"

  elevenlabs_agent = {
    llm           = "deepseek-v41-flash"
    voice         = data.koreaaitel_agent_voice.anna.id
    first_message = "안녕하세요, 고객센터입니다. 무엇을 도와드릴까요?"
  }

  idle = {
    enabled    = true
    timeout    = 10
    max_nudges = 1
  }
}

resource "koreaaitel_phone_number" "support" {
  inbound_routing = {
    type   = "AGENT"
    target = koreaaitel_agent.support.agent_id
  }
}

output "phone_number" {
  value = koreaaitel_phone_number.support.number
}
