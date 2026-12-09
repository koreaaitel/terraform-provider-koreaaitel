# 로컬 개발

## 로컬 빌드와 테스트

Terraform CLI를 설치한 뒤 저장소 루트에서 실행합니다.

```sh
go test ./...
go build -o bin/terraform-provider-koreaaitel .
```

번호 발급·조회·별칭 수정·반납 테스트만 실행하려면 다음 명령을 사용합니다. 모의 API를 사용하므로 API 키가 필요 없습니다.

```sh
go test -count=1 -run '^TestPhoneNumber' -v .
```

번호 통합 테스트에 새 시나리오를 추가할 때는 `newNumberScenario`로 테스트 환경을 격리합니다. `respond`로 API 응답을 지정하고 `applyPlan`으로 계획을 검증한 뒤 적용합니다.

## 로컬 프로바이더 사용

`dev.tfrc`에 빌드한 바이너리가 있는 디렉터리의 절대 경로를 넣습니다.

```hcl
provider_installation {
  dev_overrides {
    "koreaaitel/koreaaitel" = "/absolute/path/to/terraform-provider-koreaaitel/bin"
  }
  direct {}
}
```

1. [계정과 API 키](examples/README.md#계정과-api-키-설정)를 설정합니다.
2. `TF_CLI_CONFIG_FILE`에 `dev.tfrc`의 절대 경로를 지정합니다.
3. 예제 디렉터리에서 `terraform plan`을 실행해 설정을 확인합니다.

코드를 수정하면 바이너리를 다시 빌드하세요. 번호 예제에 `terraform apply`를 실행하면 테스트 계정에 실제 번호가 발급됩니다.

## 릴리스

[릴리스 절차](RELEASE.md)
