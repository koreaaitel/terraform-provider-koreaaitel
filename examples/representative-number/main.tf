terraform {
  required_providers {
    koreaaitel = {
      source = "koreaaitel/koreaaitel"
    }
  }
}

resource "koreaaitel_representative_number" "main" {}

output "representative_number" {
  value = koreaaitel_representative_number.main.number
}
