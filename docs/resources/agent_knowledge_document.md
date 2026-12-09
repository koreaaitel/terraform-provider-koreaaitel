---
page_title: koreaaitel_agent_knowledge_document 리소스
description: 한국AI통신 에이전트의 지식 문서를 관리합니다.
---

# koreaaitel_agent_knowledge_document

에이전트에 검색용 지식 문서를 등록합니다. 통화 중 문서를 사용하려면 에이전트에서 지식 검색을 켜세요.

## 사용 예제

```hcl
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
```

[에이전트와 Markdown 파일을 포함한 예제](https://github.com/koreaaitel/terraform-provider-koreaaitel/tree/main/examples/agent-knowledge-document)

## 인자

- `agent_id` (필수) 문서를 등록할 에이전트 ID입니다.
- `title` (필수) 최대 200자의 문서 제목입니다.
- `text` (필수) 최대 200,000자의 본문입니다. `file()`로 읽은 본문도 Terraform 상태에 저장됩니다.

인자를 변경하면 해당 문서가 교체됩니다.

## 출력 속성

- `document_id` 지식 문서 ID입니다.
- `status` 검색 색인 상태입니다. `ready`인 문서를 검색할 수 있습니다.
- `account_id` 에이전트를 보유한 계정 ID입니다.

## 삭제

리소스를 삭제하면 문서와 검색 색인이 함께 삭제됩니다.

등록 확인 대기 중이면 콘솔에서 이번 요청의 결과를 확인하세요. 등록됐다면 해당 문서를 정리하고, 대기 상태를 해제한 뒤 다시 적용합니다. [대기 상태 정리](https://developer.hashicorp.com/terraform/cli/commands/state/rm)
