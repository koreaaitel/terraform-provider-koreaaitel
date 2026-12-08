# 개발과 배포

## 로컬 빌드와 테스트

저장소 루트에서 테스트하고 프로바이더 바이너리를 빌드합니다. 번호 발급 통합 테스트에는 Terraform CLI가 필요합니다.

```sh
go test ./...
go build -o bin/terraform-provider-koreaaitel .
```

로컬에서 빌드한 바이너리를 사용하려면 `dev.tfrc`를 만들고 `bin`의 절대 경로를 지정합니다.

```hcl
provider_installation {
  dev_overrides {
    "koreaaitel/koreaaitel" = "/absolute/path/to/terraform-provider-koreaaitel/bin"
  }
  direct {}
}
```

[계정과 API 키](../../examples/README.md#계정과-api-키-설정)를 설정하고, `TF_CLI_CONFIG_FILE`에 `dev.tfrc`의 절대 경로를 지정합니다. 예제 디렉터리에서 `terraform plan`을 실행해 설정을 확인합니다.

## 릴리스

릴리스 전 검증, 바이너리 서명, GitHub 릴리스, Terraform Registry 등록과 설치 확인은 [릴리스 절차](../../RELEASE.md)를 따릅니다.

[프로바이더 홈](../../README.md)
