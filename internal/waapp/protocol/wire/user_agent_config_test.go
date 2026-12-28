package wire

import (
	"math"
	"testing"

	protocolv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/protocol/v1"
	"go.mau.fi/whatsmeow/proto/waWa6"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestLoginSessionIDUsesNativeSignedFixed32(t *testing.T) {
	for _, sessionID := range []int32{math.MinInt32, -1, 0, 1, math.MaxInt32} {
		data, err := BuildLoginPayload(LoginIdentity{Username: 42}, UserAgentConfig{
			Platform: protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS, Version: "2.26.49.75", Manufacturer: "Apple", Device: "fixture-device",
		}, LoginPayloadConfig{SessionID: sessionID})
		if err != nil {
			t.Fatal(err)
		}
		var decoded waWa6.ClientPayload
		if err := proto.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.SessionID == nil || decoded.GetSessionID() != sessionID || len(decoded.ProtoReflect().GetUnknown()) != 0 {
			t.Fatal("native decoder lost the login session ID or retained an unknown wire field")
		}
		found := false
		for len(data) > 0 {
			number, kind, size := protowire.ConsumeTag(data)
			if size < 0 {
				t.Fatal("invalid login payload tag")
			}
			data = data[size:]
			if number == 9 {
				if found || kind != protowire.Fixed32Type {
					t.Fatal("session ID does not use the native sfixed32 field")
				}
				value, size := protowire.ConsumeFixed32(data)
				if size != 4 || int32(value) != sessionID {
					t.Fatal("session ID changed its signed 32-bit value")
				}
				found = true
			}
			size = protowire.ConsumeFieldValue(number, kind, data)
			if size < 0 {
				t.Fatal("invalid login payload value")
			}
			data = data[size:]
		}
		if !found {
			t.Fatal("session ID is missing from the login payload")
		}
	}
}

func TestLoginPayloadPreservesNativeFieldsAndRejectsInvalidMetadata(t *testing.T) {
	agent := UserAgentConfig{Version: "2.26.49.75", OsVersion: "18.4.1", PhoneID: "fixture-phone-id", LocaleLang: "zh", LocaleCountry: "CN"}
	data, err := BuildLoginPayload(LoginIdentity{Username: 42}, agent, LoginPayloadConfig{
		SessionID: 123, Passive: true, ShortConnect: true, ConnectType: waWa6.ClientPayload_WIFI_UNKNOWN,
		ConnectReason: waWa6.ClientPayload_USER_ACTIVATED, DeviceID: proto.Uint32(math.MaxUint32), Lc: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	var payload waWa6.ClientPayload
	if err := proto.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	version := payload.GetUserAgent().GetAppVersion()
	if payload.GetUsername() != 42 || !payload.GetPassive() || !payload.GetShortConnect() || payload.GetDevice() != math.MaxUint32 || payload.GetLc() != -1 ||
		version.GetPrimary() != 2 || version.GetSecondary() != 26 || version.GetTertiary() != 49 || version.GetQuaternary() != 75 || payload.GetUserAgent().GetPhoneID() != agent.PhoneID {
		t.Fatal("generated login payload changed supplied client metadata")
	}
	for _, version := range []string{"", "2.26.invalid", "2.4294967296", "2.26.49.75.0.1"} {
		agent.Version = version
		if _, err := BuildLoginPayload(LoginIdentity{}, agent, LoginPayloadConfig{}); err == nil {
			t.Fatal("invalid version was silently encoded into a login payload")
		}
	}
	agent.Version, agent.Device = "2.26.49.75", string([]byte{0xff})
	if _, err := BuildUserAgentPayload(agent); err == nil {
		t.Fatal("invalid UTF-8 client metadata was accepted")
	}
}
