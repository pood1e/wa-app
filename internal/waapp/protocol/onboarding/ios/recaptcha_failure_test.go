package ios

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	waappv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/v1"
)

func TestRegisterRecaptchaFailuresPreserveKnownOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, token string
		err         error
		provider    bool
	}{
		{name: "missing provider"},
		{name: "SDK unavailable", provider: true, err: errors.New("synthetic SDK failure")},
		{name: "canceled SDK", provider: true, err: context.Canceled},
		{name: "empty proof", provider: true},
		{name: "oversized proof", provider: true, token: strings.Repeat("x", 16*1024+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests, proofs int
			flow, _, _ := beginSyntheticFlow(t, challengeTransport(func() (*http.Response, error) {
				requests++
				if requests == 1 {
					return jsonResponse(`{"status":"fail","reason":"challenge"}`), nil
				}
				return jsonResponse(`{"status":"ok","login":"synthetic-login"}`), nil
			}))
			flow.recaptchaSiteKey = "synthetic-site-key"
			if tc.provider {
				flow.recaptcha = recaptchaClient(func(context.Context, *waappv1.RecaptchaLoginTokenRequest) (*waappv1.RecaptchaLoginToken, error) {
					proofs++
					return &waappv1.RecaptchaLoginToken{Token: tc.token}, tc.err
				})
			}
			requestSyntheticCode(t, flow)
			result, err := flow.SubmitCode(t.Context(), smsMethod, "123456")
			if err == nil || result.GetReason() != "challenge" || requests != 1 || proofs > 1 || flow.OutcomeUnknown() || flow.stage != registrationAwaitingRecaptcha {
				t.Fatal("SDK failure lost a known challenge or sent a malformed proof")
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatal("SDK error lost its cancellation or failure cause")
			}
			if !tc.provider && !errors.Is(err, ErrRecaptchaUnavailable) {
				t.Fatal("missing SDK provider was not identified")
			}
			previous := proofs
			flow.recaptcha = recaptchaClient(func(context.Context, *waappv1.RecaptchaLoginTokenRequest) (*waappv1.RecaptchaLoginToken, error) {
				proofs++
				return &waappv1.RecaptchaLoginToken{Token: "synthetic-fresh-proof"}, nil
			})
			result, err = flow.SubmitCode(t.Context(), smsMethod, "123456")
			if err != nil || result.GetStatus() != "ok" || requests != 2 || proofs != previous+1 {
				t.Fatal("SDK recovery replayed the OTP instead of continuing the proof challenge")
			}
		})
	}
}

func TestRegisterRecaptchaDoesNotReplayUnknownResult(t *testing.T) {
	var requests, proofs int
	flow, _, _ := beginSyntheticFlow(t, challengeTransport(func() (*http.Response, error) {
		requests++
		if requests == 1 {
			return jsonResponse(`{"status":"fail","reason":"challenge"}`), nil
		}
		if requests == 2 {
			return nil, io.ErrUnexpectedEOF
		}
		return jsonResponse(`{"status":"ok","login":"synthetic-login"}`), nil
	}))
	flow.recaptchaSiteKey = "synthetic-site-key"
	flow.recaptcha = recaptchaClient(func(context.Context, *waappv1.RecaptchaLoginTokenRequest) (*waappv1.RecaptchaLoginToken, error) {
		proofs++
		return &waappv1.RecaptchaLoginToken{Token: "synthetic-proof"}, nil
	})
	requestSyntheticCode(t, flow)
	result, err := flow.SubmitCode(t.Context(), smsMethod, "123456")
	if !errors.Is(err, io.ErrUnexpectedEOF) || result != nil || requests != 2 || proofs != 1 || !flow.OutcomeUnknown() {
		t.Fatal("unknown register result was replayed or replaced by the earlier challenge")
	}
	result, err = flow.SubmitCode(t.Context(), smsMethod, "123456")
	if err != nil || result.GetStatus() != "ok" || requests != 3 || proofs != 2 || flow.OutcomeUnknown() {
		t.Fatal("explicit retry failed to resolve the proof submission with a fresh token")
	}
}

func challengeTransport(register func() (*http.Response, error)) *http.Client {
	return &http.Client{Transport: registrationTransport(func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/v2/exist":
			return jsonResponse(`{"status":"fail","reason":"incorrect"}`), nil
		case "/v2/code":
			return jsonResponse(`{"status":"sent","method":"sms","length":6}`), nil
		default:
			return register()
		}
	})}
}
