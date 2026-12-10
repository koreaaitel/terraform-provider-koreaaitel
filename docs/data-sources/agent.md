---
page_title: koreaaitel_agent 데이터 소스
description: 한국AI통신 계정에 등록된 에이전트를 조회합니다.
---

# koreaaitel_agent

계정에 등록된 에이전트를 조회합니다. 조회한 ID는 전화번호의 에이전트 착신 대상이나 지식 문서 등록에 사용할 수 있습니다.

## 사용 예제

```hcl
data "koreaaitel_agent" "support" {
  name = "고객센터"
}

resource "koreaaitel_agent_knowledge_document" "refund" {
  agent_id = data.koreaaitel_agent.support.agent_id
  title    = "환불 정책"
  text     = "미사용 상품은 구매일로부터 7일 이내에 환불을 신청할 수 있습니다."
}
```

## 인자

`name` 또는 `agent_id` 중 하나를 지정합니다.

| 인자 | 설명 |
| --- | --- |
| `name` | 에이전트의 정확한 이름. 같은 이름이 여러 개면 `agent_id`를 지정하세요. |
| `agent_id` | 에이전트 ID. |

## 출력 속성

| 속성 | 설명 |
| --- | --- |
| `agent_id` | 조회한 에이전트의 ID. |
| `name` | 조회한 에이전트의 이름. |
| `account_id` | 에이전트를 보유한 계정 ID. |
