terraform {
  required_providers {
    koreaaitel = {
      source  = "koreaaitel/koreaaitel"
      version = "~> 0.3.0"
    }
  }
}

resource "koreaaitel_phone_number" "main" {}

output "phone_number" {
  value = koreaaitel_phone_number.main.number
}
