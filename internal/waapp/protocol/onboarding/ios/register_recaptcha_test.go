package ios

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	waappv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/v1"
)

func TestRegisterContinuesNativeRecaptchaChallenge(t *testing.T) {
	for _, tc := range []struct {
		name, challenge, final string
		challenges, proofs     int
		stage                  registrationStage
	}{
		{"accepted without next method", `{"status":"fail","reason":"challenge"}`, `{"status":"ok","login":"synthetic-login"}`, 1, 1, registrationComplete},
		{"accepted with next method", `{"status":"fail","reason":"challenge","next_method":"recaptcha"}`, `{"status":"ok","login":"synthetic-login"}`, 1, 1, registrationComplete},
		{"password follows proof", `{"status":"fail","reason":"challenge"}`, `{"status":"fail","reason":"security_code","guess_wait":30}`, 1, 1, registrationAwaitingPassword},
		{"stale follows proof", `{"status":"fail","reason":"challenge"}`, `{"status":"fail","reason":"stale"}`, 1, 1, registrationProbed},
		{"fresh proof for rechallenge", `{"status":"fail","reason":"challenge"}`, `{"status":"ok","login":"synthetic-login"}`, 2, 2, registrationComplete},
		{"bounded rechallenge", `{"status":"fail","reason":"challenge"}`, `{"status":"ok","login":"synthetic-login"}`, 3, 2, registrationAwaitingRecaptcha},
		{"different challenge", `{"status":"fail","reason":"challenge","next_method":"email_otp"}`, "", 1, 0, registrationAwaitingCode},
		{"proof cooldown", `{"status":"fail","reason":"challenge","recaptcha_wait":60}`, `{"status":"ok","login":"synthetic-login"}`, 1, 0, registrationAwaitingRecaptcha},
		{"retry cooldown", `{"status":"fail","reason":"challenge","retry_after":60}`, `{"status":"ok","login":"synthetic-login"}`, 1, 0, registrationAwaitingRecaptcha},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key, err := ecdh.X25519().GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			var requests, proofs int
			var initial url.Values
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				query, err := openRegistrationRequest(request, key)
				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch request.URL.Path {
				case "/exist":
					_, _ = io.WriteString(w, `{"status":"fail","reason":"incorrect"}`)
				case "/code":
					_, _ = io.WriteString(w, `{"status":"sent","method":"sms","length":6}`)
				case "/register":
					requests++
					if requests == 1 {
						initial = query
						if query.Get("code") != "123456" || query.Get("entered") != "1" || query.Has("context") || query.Has("method") {
							t.Error("initial verification changed its native parameters")
						}
					} else {
						assertRegisterRecaptchaQuery(t, initial, query, requests-1)
					}
					body := tc.final
					if requests <= tc.challenges {
						body = tc.challenge
					}
					_, _ = io.WriteString(w, body)
				default:
					t.Error("challenge used an unexpected endpoint")
				}
			}))
			defer server.Close()
			flow, _, _ := beginSyntheticFlow(t, server.Client())
			flow.http.baseURL, flow.http.serverKey = server.URL+"/", key.PublicKey().Bytes()
			flow.recaptchaSiteKey = "synthetic-site-key"
			flow.recaptcha = recaptchaClient(func(ctx context.Context, request *waappv1.RecaptchaLoginTokenRequest) (*waappv1.RecaptchaLoginToken, error) {
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 75*time.Second || request.GetSiteKey() != flow.recaptchaSiteKey {
					t.Error("SDK request lost its deadline or build configuration")
				}
				proofs++
				return &waappv1.RecaptchaLoginToken{Token: syntheticRecaptchaToken(proofs)}, nil
			})
			requestSyntheticCode(t, flow)
			response, err := flow.SubmitCode(t.Context(), smsMethod, "123456")
			if err != nil || response == nil || flow.stage != tc.stage || flow.OutcomeUnknown() || requests != tc.proofs+1 || proofs != tc.proofs {
				t.Fatalf("stage=%d requests=%d proofs=%d error=%v", flow.stage, requests, proofs, err)
			}
			if tc.stage == registrationComplete {
				if _, err := flow.KeyMaterial(); err != nil {
					t.Fatal(err)
				}
			}
			if tc.stage == registrationAwaitingPassword {
				if required, next := flow.PasswordChallenge(); !required || !next.After(time.Now()) {
					t.Fatal("proof continuation lost the two-step verification challenge")
				}
			}
			if flow.registerRetryAt.After(time.Now()) {
				if _, err := flow.SubmitCode(t.Context(), smsMethod, "123456"); !errors.Is(err, ErrCodeCooldown) || requests != 1 || proofs != 0 {
					t.Fatal("verification ignored the server cooldown")
				}
				flow.registerRetryAt = time.Now().Add(-time.Second)
			}
			if tc.stage == registrationAwaitingRecaptcha {
				response, err = flow.SubmitCode(t.Context(), smsMethod, "123456")
				if err != nil || response.GetStatus() != "ok" || proofs != tc.proofs+1 || requests != tc.proofs+2 {
					t.Fatal("explicit retry lost the pending SDK challenge")
				}
			}
		})
	}
}

func syntheticRecaptchaToken(attempt int) string {
	return fmt.Sprintf("synthetic+proof /?%%=&-%d", attempt)
}

func assertRegisterRecaptchaQuery(t *testing.T, initial, query url.Values, attempt int) {
	t.Helper()
	for _, field := range []string{"authkey", "e_regid", "e_keytype", "e_ident", "e_skey_id", "e_skey_val", "e_skey_sig", "fdid", "expid", "access_session_id", "id", "ios_id"} {
		if initial.Get(field) == "" || initial.Get(field) != query.Get(field) {
			t.Errorf("challenge changed registration field %s", field)
		}
	}
	if query.Get("context") != "challenge" || query.Get("method") != "recaptcha" || query.Get("entered") != "2" || query.Has("recaptcha") {
		t.Error("register challenge did not use the native code/method/context/entered fields")
	}
	var payload struct {
		Token       string `json:"token"`
		TokenLength int    `json:"token_length"`
		TokenAge    *int   `json:"token_age"`
	}
	token := syntheticRecaptchaToken(attempt)
	if err := json.Unmarshal([]byte(query.Get("code")), &payload); err != nil || payload.Token != token || payload.TokenLength != len(token) || payload.TokenAge == nil || *payload.TokenAge != 0 {
		t.Error("register challenge lost or reused its SDK proof")
	}
}

func requestSyntheticCode(t *testing.T, flow *Flow) {
	t.Helper()
	if _, err := flow.Probe(t.Context()); err != nil {
		t.Fatal(err)
	}
	if response, err := flow.RequestCode(t.Context(), smsMethod); err != nil || response.GetStatus() != "sent" {
		t.Fatalf("request verification code: %v", err)
	}
}
