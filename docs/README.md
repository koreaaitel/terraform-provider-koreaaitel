# 번호 관리

`koreaaitel_phone_number` 리소스마다 070 번호가 하나씩 배정됩니다. 번호를 추가하려면 별도 리소스를 선언하거나 `for_each`에 이름을 추가합니다. 발급 한도는 한국AI통신 계정 설정을 따릅니다. [여러 번호 예제](../examples/multiple-phone-numbers/main.tf)

번호 발급은 [한국AI통신 공개 번호 API](https://koreaaitel.com/docs/phone-numbers#번호-고르기)의 후보 조회와 지정 발급을 사용합니다.

- [발급 확인 대기](resources/phone_number.md#발급-확인-대기)에서 응답을 받지 못했을 때 재시도하는 방법을 확인하세요.
- [기존 번호 가져오기](resources/phone_number.md#기존-번호-가져오기)에서 보유한 번호를 Terraform에 연결하는 방법을 확인하세요.
- `terraform destroy`로 번호를 반납할 수 없습니다. 번호를 유지하면서 Terraform 관리에서 빼거나 콘솔에서 반납하려면 [관리 해제와 반납](resources/phone_number.md#관리-해제와-반납)을 참고하세요.

[시작하기](../examples/README.md) · [프로바이더 홈](../README.md)
