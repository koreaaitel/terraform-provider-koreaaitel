terraform {
  required_providers {
    koreaaitel = {
      source  = "koreaaitel/koreaaitel"
      version = "~> 0.3.0"
    }
  }
}

resource "koreaaitel_phone_number" "lines" {
  for_each = toset(["sales", "support", "billing"])
}

output "phone_numbers" {
  value = { for name, line in koreaaitel_phone_number.lines : name => line.number }
}
