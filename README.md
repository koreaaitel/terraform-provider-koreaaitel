# 한국AI통신 Terraform 프로바이더

`koreaaitel/koreaaitel`로 한국AI통신 계정에 070 번호를 발급하고 조회할 수 있습니다. [공개 번호 API](https://koreaaitel.com/docs/phone-numbers#번호-고르기)에서 후보를 조회한 뒤 선택한 번호를 지정해 발급합니다.

## 시작하기

1. [API 키 화면](https://platform.koreaaitel.com/api-keys)에서 계정 ID와 API 키를 확인합니다. 개인 계정은 본인확인, 사업자 계정은 사업자 인증이 필요합니다.
2. 계정 ID와 API 키를 `KOREAAITEL_ACCOUNT_ID`, `KOREAAITEL_API_KEY` 환경변수로 설정합니다. CI의 API 키는 Secret으로 전달합니다.
3. [번호 한 개 예제](examples/phone-number/main.tf) 또는 [번호 여러 개 예제](examples/multiple-phone-numbers/main.tf)를 `main.tf`로 저장합니다.
4. Terraform Registry에 공개된 버전은 아래 명령으로 설치하고 적용합니다.

```sh
terraform init
terraform apply
```

번호 한 개는 `phone_number`, 여러 번호는 이름별 `phone_numbers` 출력에서 확인합니다. 사용 가능한 계정 인증 방식과 API 키를 명시적으로 전달하는 예제는 [인증과 설정](docs/index.md)을 확인하세요.

## 번호 관리

번호를 추가하려면 별도 리소스나 `for_each` 항목을 선언합니다. 번호 발급 한도는 한국AI통신 계정 설정을 따릅니다. [기존 번호 가져오기와 발급 확인 대기 처리](docs/resources/phone_number.md)

`terraform destroy`는 번호 반납을 차단합니다. 번호를 실제로 반납하려면 한국AI통신 콘솔에서 처리하세요.

## 개발과 배포

```sh
go test ./...
go build -o bin/terraform-provider-koreaaitel .
```

로컬 바이너리를 사용하려면 `dev.tfrc`에 아래 내용을 저장하고 빌드한 `bin`의 절대 경로를 지정합니다.

```hcl
provider_installation {
  dev_overrides {
    "koreaaitel/koreaaitel" = "/absolute/path/to/terraform-provider-koreaaitel/bin"
  }
  direct {}
}
```

`TF_CLI_CONFIG_FILE`에 `dev.tfrc`의 절대 경로를 지정한 뒤 예제 디렉터리에서 `terraform plan`으로 설정을 확인합니다. [GitHub 릴리스·Terraform Registry 등록 절차](RELEASE.md)
