terraform {
  required_providers {
    koreaaitel = {
      source  = "koreaaitel/koreaaitel"
      version = "~> 0.2.0"
    }
  }
}

resource "koreaaitel_phone_number" "safety" {
  type          = "SAFETY"
  friendly_name = "050 안심번호"
}

resource "koreaaitel_phone_number" "toll_free" {
  type          = "TOLL_FREE"
  friendly_name = "080 고객센터"
}

output "safety_number" {
  value = koreaaitel_phone_number.safety.number
}

output "toll_free_number" {
  value = koreaaitel_phone_number.toll_free.number
}
