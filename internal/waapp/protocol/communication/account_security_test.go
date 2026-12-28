package communication

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	protocolv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/protocol/v1"
	"github.com/pood1e/wa-app/internal/waapp/protocol/security"
	"github.com/pood1e/wa-app/internal/waapp/protocol/state"
	"github.com/pood1e/wa-app/internal/waapp/protocol/wire"
	"github.com/pood1e/wa-app/internal/waapp/shared"
	"github.com/pood1e/wa-app/internal/waapp/wacore"
)

func TestAccountSecurityMEXUsesSavedAccountPlatform(t *testing.T) {
	for _, profile := range []struct {
		name     string
		platform protocolv1.ClientPlatform
	}{
		{"android", protocolv1.ClientPlatform_CLIENT_PLATFORM_ANDROID},
		{"ios", protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS},
	} {
		raw, err := os.ReadFile("../security/testdata/" + profile.name + "_mex_responses.json")
		if err != nil {
			t.Fatal(err)
		}
		var fixtures []struct {
			Name       string             `json:"name"`
			Operation  security.Operation `json:"operation"`
			DocumentID string             `json:"document_id"`
			Data       json.RawMessage    `json:"data"`
			ArgoHex    string             `json:"argo_hex"`
		}
		if err := json.Unmarshal(raw, &fixtures); err != nil {
			t.Fatal(err)
		}
		for _, fixture := range fixtures {
			t.Run(profile.name+"/"+fixture.Name, func(t *testing.T) {
				body, err := hex.DecodeString(fixture.ArgoHex)
				if err != nil {
					t.Fatal(err)
				}
				calls := 0
				sender := businessSender(func(request wire.ChatdNode) (wire.ChatdNode, error) {
					calls++
					query, ok := ChatdChild(request, "query")
					if !ok || query.Attrs["query_id"] != fixture.DocumentID || request.Attrs["xmlns"] != "w:mex" {
						t.Fatal("account security request used another platform's native document")
					}
					return wire.ChatdNode{Tag: "iq", Attrs: map[string]string{"type": "result"}, Content: []wire.ChatdNode{{Tag: "result", Attrs: map[string]string{"format": "argo"}, Content: body}}}, nil
				})
				engine := &engineCore{ids: shared.RandomIDGenerator{}}
				current := state.NativeState{Client: &protocolv1.ClientMetadata{Platform: profile.platform}}
				data, err := engine.accountSecurityMEX(t.Context(), wacore.EngineAccountSettingsInput{}, &current, sender, fixture.Operation, struct{}{})
				if err != nil {
					t.Fatal("native account security response did not decode through IQ exchange", err)
				}
				var got, want any
				if err := json.Unmarshal(data, &got); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(fixture.Data, &want); err != nil {
					t.Fatal(err)
				}
				if calls != 1 || !reflect.DeepEqual(got, want) {
					t.Fatal("account security IQ exchange lost native response fields")
				}
			})
		}
	}
}

func TestAccountSecurityMEXRequiresSavedPlatform(t *testing.T) {
	sender := businessSender(func(wire.ChatdNode) (wire.ChatdNode, error) {
		t.Fatal("account security request was sent without a saved platform")
		return wire.ChatdNode{}, nil
	})
	engine := &engineCore{}
	current := state.NativeState{}
	if _, err := engine.accountSecurityMEX(t.Context(), wacore.EngineAccountSettingsInput{}, &current, sender, security.SetTwofa, struct{}{}); err == nil {
		t.Fatal("missing account platform was accepted")
	}
}
