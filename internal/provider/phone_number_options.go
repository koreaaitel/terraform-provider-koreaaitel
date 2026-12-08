package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type phoneNumberOptions struct {
	RecordingEnabled         *bool `json:"recordingEnabled,omitempty"`
	RejectCallerIDRestricted *bool `json:"rejectCallerIdRestricted,omitempty"`
}

func (o phoneNumberOptions) empty() bool {
	return o.RecordingEnabled == nil && o.RejectCallerIDRestricted == nil
}

func (m *phoneNumberModel) readNumberOptions(options phoneNumberOptions) {
	m.RecordingEnabled = types.BoolPointerValue(options.RecordingEnabled)
	m.RejectCallerIDRestricted = types.BoolPointerValue(options.RejectCallerIDRestricted)
}

func (m phoneNumberModel) changedNumberOptions(current phoneNumberModel) phoneNumberOptions {
	return phoneNumberOptions{
		RecordingEnabled:         changedBool(m.RecordingEnabled, current.RecordingEnabled),
		RejectCallerIDRestricted: changedBool(m.RejectCallerIDRestricted, current.RejectCallerIDRestricted),
	}
}

func changedBool(planned, current types.Bool) *bool {
	if planned.IsUnknown() || planned.Equal(current) {
		return nil
	}
	return planned.ValueBoolPointer()
}

func (c *client) updateNumberOptions(ctx context.Context, number string, options phoneNumberOptions) (phoneNumber, error) {
	var saved phoneNumber
	body, err := json.Marshal(options)
	if err != nil {
		return saved, err
	}
	if err := c.apiRequest(ctx, http.MethodPut, "/numbers/"+url.PathEscape(number), bytes.NewReader(body), &saved); err != nil {
		return phoneNumber{}, err
	}
	if saved.Number != number ||
		!matchesBoolOption(options.RecordingEnabled, saved.RecordingEnabled) ||
		!matchesBoolOption(options.RejectCallerIDRestricted, saved.RejectCallerIDRestricted) {
		return phoneNumber{}, errors.New("API 응답에서 요청한 번호의 통화 설정을 확인하지 못했습니다.")
	}
	return saved, nil
}

func matchesBoolOption(requested, saved *bool) bool {
	return requested == nil || (saved != nil && *requested == *saved)
}

func (r *phoneNumberResource) finishNumberOptions(ctx context.Context, state *phoneNumberModel, record phoneNumber, diagnostics *diag.Diagnostics) {
	var previous phoneNumberModel
	previous.readNumberOptions(record.phoneNumberOptions)
	options := state.changedNumberOptions(previous)
	if !options.empty() {
		updated, err := r.client.updateNumberOptions(ctx, record.Number, options)
		if err == nil {
			record = updated
		} else {
			// 다음 refresh에서 실제 값을 읽을 수 있도록 발급된 번호는 상태에 남긴다.
			diagnostics.AddWarning("번호의 통화 설정 적용을 확인하지 못했습니다.", "번호는 발급됐습니다. 다음 terraform apply에서 통화 설정을 다시 확인하세요.\n\n"+err.Error())
		}
	}

	readRecording := state.RecordingEnabled.IsNull() || state.RecordingEnabled.IsUnknown()
	readRejectCallerID := state.RejectCallerIDRestricted.IsNull() || state.RejectCallerIDRestricted.IsUnknown()
	if (readRecording && record.RecordingEnabled == nil) || (readRejectCallerID && record.RejectCallerIDRestricted == nil) {
		// 일부 유형의 발급 응답에는 번호의 통화 설정이 포함되지 않는다.
		current, err := r.client.getNumber(ctx, record.Number)
		if err == nil {
			record = current
		} else {
			diagnostics.AddWarning("번호의 통화 설정을 조회하지 못했습니다.", "번호는 발급됐습니다. 다음 terraform plan에서 통화 설정을 다시 확인하세요.\n\n"+err.Error())
		}
	}
	if readRecording {
		state.RecordingEnabled = types.BoolPointerValue(record.RecordingEnabled)
	}
	if readRejectCallerID {
		state.RejectCallerIDRestricted = types.BoolPointerValue(record.RejectCallerIDRestricted)
	}
}
