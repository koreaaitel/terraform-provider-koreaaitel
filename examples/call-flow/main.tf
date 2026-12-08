terraform {
  required_providers {
    koreaaitel = {
      source = "koreaaitel/koreaaitel"
    }
  }
}

resource "koreaaitel_call_flow" "support" {
  name  = "고객센터 안내"
  graph = file("${path.module}/call-flow.json")
}

output "call_flow_id" {
  value = koreaaitel_call_flow.support.call_flow_id
}
