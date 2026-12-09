# Terraform 프로바이더 배포

## 1. 릴리스 전 검증

```sh
go test ./...
go vet ./...
terraform fmt -check -recursive
```

테스트 계정에서 변경한 기능을 실제로 적용하고 콘솔에서 결과를 확인합니다.

## 2. GitHub 릴리스

최초 릴리스 전에 GitHub Actions에 RSA GPG 개인 키를 `GPG_PRIVATE_KEY`로 등록합니다. 암호가 있으면 `GPG_PASSPHRASE`도 등록합니다.

1. 변경을 `main`에 머지하고 릴리스 커밋에 새 버전 태그(`vX.Y.Z`)를 생성해 푸시합니다.
2. GitHub Releases에 플랫폼별 ZIP, SHA-256 체크섬, GPG 서명, 프로토콜 매니페스트가 게시됐는지 확인합니다. [릴리스 워크플로](.github/workflows/release.yml)

## 3. Terraform Registry 등록

1. Registry의 **User Settings → Signing Keys**에서 `koreaaitel` 조직의 GPG 공개 키를 추가합니다.
2. **Publish → Provider**에서 `koreaaitel/terraform-provider-koreaaitel`을 선택합니다.

등록 이후에는 GitHub 릴리스 이벤트가 새 버전을 Registry에 전달합니다.

[HashiCorp 공개 절차](https://developer.hashicorp.com/terraform/registry/providers/publishing)

## 4. 설치 확인

새 디렉터리의 번호 발급 예제에 새 버전을 지정합니다. 테스트 계정 ID와 API 키를 설정한 뒤 실행합니다. [번호 발급 예제](examples/phone-number/main.tf)

```sh
terraform init
terraform apply
terraform plan -detailed-exitcode
```

서명된 새 버전이 설치되고 번호가 테스트 계정에 배정됐는지 확인합니다. 마지막 `plan`은 종료 코드 `0`이어야 합니다.
