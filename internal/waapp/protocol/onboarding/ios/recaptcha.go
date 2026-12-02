package ios

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	protocolv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/protocol/v1"
	waappv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/v1"
)

// ErrRecaptchaUnavailable means the server requires an independent SDK proof provider.
var ErrRecaptchaUnavailable = errors.New("iOS registration requires a reCAPTCHA SDK provider")

func (f *Flow) registerRequest(ctx context.Context, method, code string) (*http.Request, error) {
	if f.stage == registrationAwaitingRecaptcha || f.stage == registrationRecaptchaUncertain {
		return f.recaptchaRequest(ctx, "register", "recaptcha")
	}
	return f.request(ctx, "register", method, code)
}

func (f *Flow) sendWithRecaptcha(ctx context.Context, request *http.Request, path, method string) (*protocolv1.IOSRegistrationResponse, error) {
	attempt := 0
	uncertain, ready := registrationCodeUncertain, registrationProbed
	if path == "register" {
		uncertain, ready = registrationVerifyUncertain, registrationAwaitingCode
		if f.stage == registrationAwaitingRecaptcha || f.stage == registrationRecaptchaUncertain {
			uncertain, attempt = registrationRecaptchaUncertain, 1
		}
	}
	for ; ; attempt++ {
		f.stage = uncertain
		result, err := f.http.send(request)
		if err != nil {
			return nil, err
		}
		if result.GetStatus() == "fail" {
			f.stage = ready
		}
		recaptcha := result.GetNextMethod() == "recaptcha" || (path == "register" && result.GetNextMethod() == "")
		if result.GetStatus() != "fail" || result.GetReason() != "challenge" || !recaptcha {
			return result, nil
		}
		wait := max(result.GetRecaptchaWait(), result.GetRetryAfter())
		if path == "register" {
			f.stage = registrationAwaitingRecaptcha
			uncertain = registrationRecaptchaUncertain
			f.registerRetryAt = time.Now().Add(verificationDelay(wait))
		}
		if wait > 0 || attempt >= 2 {
			return result, nil
		}
		request, err = f.recaptchaRequest(ctx, path, method)
		if err != nil {
			return result, err
		}
	}
}

func (f *Flow) recaptchaRequest(ctx context.Context, path, method string) (*http.Request, error) {
	if f.recaptcha == nil || f.recaptchaSiteKey == "" {
		return nil, ErrRecaptchaUnavailable
	}
	operation, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	proof, err := f.recaptcha.GenerateLoginToken(operation, &waappv1.RecaptchaLoginTokenRequest{SiteKey: f.recaptchaSiteKey})
	if err != nil {
		return nil, fmt.Errorf("generate registration reCAPTCHA token: %w", err)
	}
	token := proof.GetToken()
	if len(token) == 0 || len(token) > 16*1024 {
		return nil, errors.New("iOS registration reCAPTCHA token has invalid length")
	}
	payload, err := (protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}).Marshal(&protocolv1.IOSRecaptchaPayload{Token: token, TokenLength: int32(len(token))})
	if err != nil {
		return nil, errors.New("encode iOS registration reCAPTCHA payload")
	}
	if path == "register" {
		return f.request(ctx, path, "recaptcha", string(payload))
	}
	query := f.params.request(path, method, "", time.Now().Add(f.http.clockOffset))
	query = append(query, parameter{"recaptcha", strings.ReplaceAll(url.QueryEscape(string(payload)), "+", "%20")})
	return f.http.prepare(ctx, path, query, f.attestor, f.authorization)
}
