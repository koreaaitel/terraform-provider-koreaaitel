terraform {
  required_providers {
    koreaaitel = {
      source = "koreaaitel/koreaaitel"
    }
  }
}

resource "koreaaitel_phone_number" "representative" {
  type = "REPRESENTATIVE"
}

output "representative_number" {
  value = koreaaitel_phone_number.representative.number
}
