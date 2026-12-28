package security_test

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	protocolv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/protocol/v1"
	"github.com/pood1e/wa-app/internal/waapp/protocol/graph"
	"github.com/pood1e/wa-app/internal/waapp/protocol/security"
)

func TestNativeMEXDocumentIDsAndArgoResponses(t *testing.T) {
	for _, profile := range []struct {
		name     string
		platform protocolv1.ClientPlatform
	}{
		{"android", protocolv1.ClientPlatform_CLIENT_PLATFORM_ANDROID},
		{"ios", protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS},
	} {
		t.Run(profile.name, func(t *testing.T) {
			t.Parallel()
			for _, file := range []string{"native_mex_responses.json", profile.name + "_mex_responses.json"} {
				testNativeMEXResponses(t, profile.platform, filepath.Join("testdata", file))
			}
		})
	}
}

func testNativeMEXResponses(t *testing.T, platform protocolv1.ClientPlatform, file string) {
	t.Helper()
	raw, err := os.ReadFile(file)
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
		name := string(fixture.Operation)
		if fixture.Name != "" {
			name += "/" + fixture.Name
		}
		t.Run(name, func(t *testing.T) {
			operation, err := fixture.Operation.Resolve(platform)
			if err != nil {
				t.Fatal(err)
			}
			if operation.DocumentID != fixture.DocumentID {
				t.Error("account security query does not use the native persisted document")
			}
			body, err := hex.DecodeString(fixture.ArgoHex)
			if err != nil {
				t.Fatal(err)
			}
			data, err := graph.Decode(body, "argo", operation.ResponseType)
			if err != nil {
				t.Fatal("native account security response did not decode", err)
			}
			var got, want any
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(fixture.Data, &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("native account security response changed field order, values or nullability")
			}
		})
	}
}

func TestAccountSecurityRejectsUnsupportedProfiles(t *testing.T) {
	for _, platform := range []protocolv1.ClientPlatform{protocolv1.ClientPlatform_CLIENT_PLATFORM_UNSPECIFIED, protocolv1.ClientPlatform(999)} {
		if _, err := security.SetTwofa.Resolve(platform); err == nil {
			t.Fatal("unsupported platform selected an account security document")
		}
	}
	for _, platform := range []protocolv1.ClientPlatform{protocolv1.ClientPlatform_CLIENT_PLATFORM_ANDROID, protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS} {
		if _, err := security.Operation("unknown").Resolve(platform); err == nil {
			t.Fatal("unsupported account security operation was accepted")
		}
	}
}
