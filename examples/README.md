# 시작하기

## 계정과 API 키 설정

계정 ID와 API 키를 확인한 뒤 각각 `KOREAAITEL_ACCOUNT_ID`, `KOREAAITEL_API_KEY` 환경변수로 설정합니다. CI에서는 API 키를 Secret으로 전달합니다. [API 키 화면](https://platform.koreaaitel.com/api-keys)

`api_key` 인자로 전달할 수도 있습니다. [인증 설정](../docs/index.md#인증-설정)

## 번호 발급

아래 예제 중 하나를 새 디렉터리에 `main.tf`로 저장하고 실행합니다.

- [070 한 개](phone-number/main.tf)
- [070 여러 개](multiple-phone-numbers/main.tf)
- [대표번호](representative-number/main.tf)
- [050·080](safety-and-toll-free/main.tf)

```sh
terraform init
terraform apply
```

발급된 번호는 `terraform apply` 출력에서 확인합니다. [번호 설정](../docs/resources/phone_number.md)

## ElevenLabs 에이전트

ElevenLabs 에이전트 엔진으로 상담 에이전트를 만들고 새 070 번호에 연결합니다. [main.tf](elevenlabs-agent/main.tf) · [엔진 설정](../docs/resources/agent.md#엔진)

## 콜 플로우

안내 후 종료하는 콜 플로우를 만들려면 두 파일을 같은 디렉터리에 저장하고 `terraform init`, `terraform apply`를 실행합니다. [main.tf](call-flow/main.tf) · [call-flow.json](call-flow/call-flow.json)

콜 플로우를 번호에 연결할 수도 있습니다. [착신 연결 예제](../docs/resources/call_flow.md#terraform에서-정의하기)
