package onboarding

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	protocolv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/protocol/v1"
	waappv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/v1"
	"github.com/pood1e/wa-app/internal/waapp/protocol/onboarding/ios"
	"github.com/pood1e/wa-app/internal/waapp/shared"
)

func TestIOSFailuresIdentifyTheBoundaryWithoutLeakingRPCDetails(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want string
	}{
		{"signer", fmt.Errorf("attest key: %w", status.Error(codes.Unavailable, "PRIVATE_SENTINEL")), "iOS signing service is unavailable"},
		{"locked", fmt.Errorf("create context: %w", status.Error(codes.FailedPrecondition, "device_locked")), "iOS signing device is locked"},
		{"busy", status.Error(codes.ResourceExhausted, "PRIVATE_SENTINEL"), "iOS signing device is busy"},
		{"HTTP", &ios.HTTPStatusError{StatusCode: 502}, "iOS registration server returned HTTP 502"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := shared.ToProtoError(iosResultError(nil, test.err))
			if result.GetMessage() != test.want || strings.Contains(result.GetMessage(), "PRIVATE_SENTINEL") {
				t.Fatal("iOS error lost its source or leaked private RPC details")
			}
		})
	}
}

func TestIOSRecaptchaErrorsPreserveRetrySemantics(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response *protocolv1.IOSRegistrationResponse
		err      error
		code     waappv1.WaErrorCode
	}{
		{"missing SDK", nil, ios.ErrRecaptchaUnavailable, waappv1.WaErrorCode_WA_ERROR_CODE_ROUTE_UNAVAILABLE},
		{"challenge", &protocolv1.IOSRegistrationResponse{Status: "fail", Reason: "challenge"}, nil, waappv1.WaErrorCode_WA_ERROR_CODE_VERIFICATION_REQUIRED},
		{"challenge cooldown", &protocolv1.IOSRegistrationResponse{Status: "fail", Reason: "challenge", RecaptchaWait: proto.Int64(60)}, nil, waappv1.WaErrorCode_WA_ERROR_CODE_RATE_LIMITED},
		{"retained cooldown", nil, ios.ErrCodeCooldown, waappv1.WaErrorCode_WA_ERROR_CODE_RATE_LIMITED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := shared.ToProtoError(iosResultError(tc.response, tc.err))
			if result.GetCode() != tc.code || !result.GetRetryable() {
				t.Fatal("reCAPTCHA error lost its retry semantics")
			}
		})
	}
}
