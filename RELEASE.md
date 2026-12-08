# Terraform 프로바이더 배포

프로바이더는 `GET /v1/accounts/{accountId}/numbers/available`과 `POST /v1/accounts/{accountId}/numbers`로 070 번호를 조회하고 발급합니다.\
대표번호·050·080은 각각 `/representative-numbers`, `/safety-numbers`, `/toll-free-numbers`에 발급을 요청합니다.\
발급된 번호는 `GET`, `PUT`, `DELETE /v1/accounts/{accountId}/numbers/{number}`로 조회·수정·반납합니다.

## 1. 릴리스 전 검증

```sh
go test ./...
go vet ./...
terraform fmt -check -recursive
```

Terraform CLI 테스트는 070·대표번호·050·080 발급, 후보 충돌, 발급 응답 유실, 기존 번호 가져오기, 별칭 수정, 반납을 확인합니다.\
출시 전에는 운영 테스트 계정에서 발급·조회 권한과 배정된 번호를 확인합니다.

## 2. GitHub 릴리스

1. GitHub `koreaaitel` 조직의 공개 `terraform-provider-koreaaitel` 저장소에 코드를 반영합니다.
2. 릴리스용 RSA GPG 개인 키를 GitHub Actions Secret `GPG_PRIVATE_KEY`에 등록합니다.\
   키에 암호가 있으면 `GPG_PASSPHRASE`도 등록합니다.
3. 프로바이더 저장소의 `main`에 버전 태그를 생성하고 푸시합니다.

   ```sh
   git tag v0.1.0
   git push origin v0.1.0
   ```

4. [릴리스 워크플로](.github/workflows/release.yml)가 테스트 후 GitHub Releases에 플랫폼별 ZIP, SHA-256 체크섬, GPG 서명, 프로토콜 매니페스트를 올렸는지 확인합니다.

## 3. Terraform Registry 등록

1. Registry의 **User Settings → Signing Keys**에서 `koreaaitel` 조직의 GPG 공개 키를 추가합니다.
2. **Publish → Provider**에서 `koreaaitel/terraform-provider-koreaaitel`을 선택합니다.

등록 이후에는 GitHub 릴리스 이벤트가 새 버전을 Registry에 전달합니다.

[HashiCorp 공개 절차](https://developer.hashicorp.com/terraform/registry/providers/publishing)

## 4. 설치 확인

새 디렉터리에 [번호 발급 예제](examples/phone-number/main.tf)를 저장합니다.\
테스트 계정 ID와 API 키를 환경변수로 설정한 뒤 다음 명령을 실행합니다.

```sh
terraform init
terraform apply
terraform plan -detailed-exitcode
```

- `init`에서 Registry의 서명된 바이너리가 설치되는지 확인합니다.
- `apply`에 출력된 번호가 테스트 계정에 배정됐는지 확인합니다.
- 마지막 `plan`의 종료 코드가 `0`이면 변경할 항목이 없습니다.

공개 버전을 수정할 때는 다음 버전으로 릴리스합니다.
