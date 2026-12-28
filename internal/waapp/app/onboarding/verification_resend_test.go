package onboarding

import (
	"testing"
	"time"

	waappv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/v1"
	"github.com/pood1e/wa-app/internal/waapp/wacore"
)

func TestVerificationResendRetainsFlowAndHonorsCooldowns(t *testing.T) {
	for _, transfer := range []bool{false, true} {
		t.Run(map[bool]string{false: "sms", true: "wa_old"}[transfer], func(t *testing.T) {
			service, protocol, acceptor := testService(t)
			clock := &verificationClock{now: time.Now()}
			service.clock = clock
			response, _ := service.BeginAccountAdd(t.Context(), beginRequest(transfer))
			id := response.GetFlow().GetFlowId()
			material := service.lookup(id).material
			method := sms
			if transfer {
				method = waappv1.VerificationDeliveryMethod_VERIFICATION_DELIVERY_METHOD_WA_OLD
			}
			protocol.codeResult = &wacore.EngineCodeResult{
				Status:             waappv1.VerificationRequestStatus_VERIFICATION_REQUEST_STATUS_SENT,
				ExpectedCodeLength: 6, RetryAfter: 2 * time.Minute,
				MethodStatuses: []wacore.VerificationMethodStatus{{Method: method, Available: false, CooldownSeconds: 300}},
			}
			request := func(key string) *waappv1.AccountAddResponse {
				response, _ := service.RequestAccountAddCode(t.Context(), &waappv1.RequestAccountAddCodeRequest{Context: requestContext(key), FlowId: id, DeliveryMethod: method})
				return response
			}
			response = request("first-code")
			if response.GetError() != nil || response.GetFlow().GetStatus() != waappv1.AccountAddStatus_ACCOUNT_ADD_STATUS_WAITING_CODE {
				t.Fatal("initial verification did not enter the waiting-code state")
			}
			firstID := response.GetFlow().GetVerification().GetVerificationRequestId()
			for _, advance := range []time.Duration{time.Minute, time.Minute} {
				clock.now = clock.now.Add(advance)
				if response := request("early-" + clock.now.String()); response.GetError() == nil || protocol.codes.Load() != 1 {
					t.Fatal("resend ignored the global or method cooldown")
				}
			}
			clock.now = clock.now.Add(3 * time.Minute)
			for range 2 {
				response = request("resend-code")
				if response.GetError() != nil || response.GetFlow().GetStatus() != waappv1.AccountAddStatus_ACCOUNT_ADD_STATUS_WAITING_CODE {
					t.Fatal("explicit resend failed after the cooldown ended")
				}
			}
			current := service.lookup(id)
			if response.GetFlow().GetFlowId() != id || response.GetFlow().GetVerification().GetVerificationRequestId() == firstID ||
				current.protocol != protocol || current.material != material || protocol.probes.Load() != 1 || protocol.codes.Load() != 2 || protocol.closes.Load() != 0 {
				t.Fatal("resend replaced account material or replayed a request")
			}
			response, _ = service.SubmitAccountAddCode(t.Context(), &waappv1.SubmitAccountAddCodeRequest{Context: requestContext("submit-fresh-code"), FlowId: id, Code: "123456"})
			if response.GetError() != nil || response.GetFlow().GetStatus() != waappv1.AccountAddStatus_ACCOUNT_ADD_STATUS_ACCEPTED || protocol.submits.Load() != 1 || acceptor.calls.Load() != 1 {
				t.Fatal("fresh verification after resend did not complete the original flow")
			}
		})
	}
}
