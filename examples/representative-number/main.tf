terraform {
  required_providers {
    koreaaitel = {
      source  = "koreaaitel/koreaaitel"
      version = "~> 0.2.0"
    }
  }
}

resource "koreaaitel_phone_number" "representative" {
  type = "REPRESENTATIVE"
}

output "representative_number" {
  value = koreaaitel_phone_number.representative.number
}
