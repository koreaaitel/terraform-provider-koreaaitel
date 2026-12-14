terraform {
  required_providers {
    koreaaitel = {
      source  = "koreaaitel/koreaaitel"
      version = "~> 0.4.0"
    }
  }
}

resource "koreaaitel_agent" "support" {
  name = "지식 문서 예제"

  knowledge = { enabled = true }
}

resource "koreaaitel_agent_knowledge_document" "pickup" {
  agent_id = koreaaitel_agent.support.agent_id
  title    = "픽업 안내"
  text     = "주문 확인 문자를 받은 뒤 매장 픽업 데스크에서 주문 번호를 알려주세요."
}

resource "koreaaitel_agent_knowledge_document" "refund" {
  agent_id = koreaaitel_agent.support.agent_id
  title    = "환불 정책"
  text     = file("${path.module}/refund.md")
}
