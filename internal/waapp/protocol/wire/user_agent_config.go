package wire

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	modelv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/model/v1"
	protocolv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/protocol/v1"
	"go.mau.fi/whatsmeow/proto/waWa6"
	"google.golang.org/protobuf/proto"
)

type UserAgentConfig struct {
	Platform      protocolv1.ClientPlatform
	AccountType   modelv1.WAAccountType
	Version       string
	OsVersion     string
	Manufacturer  string
	Device        string
	OsBuildNumber string
	PhoneID       string
	LocaleLang    string
	LocaleCountry string
	DeviceBoard   string
	DeviceExpID   string
	DeviceType    waWa6.ClientPayload_UserAgent_DeviceType
	ModelType     string
	Mcc           string
	Mnc           string
}

type LoginPayloadConfig struct {
	SessionID           int32
	Passive             bool
	PushName            string
	ShortConnect        bool
	ConnectType         waWa6.ClientPayload_ConnectType
	ConnectReason       waWa6.ClientPayload_ConnectReason
	ConnectAttemptCount uint32
	DeviceID            *uint32
	Product             waWa6.ClientPayload_Product
	Oc                  bool
	Lc                  int32
}

func appVersion(version string) (*waWa6.ClientPayload_UserAgent_AppVersion, error) {
	var values [5]uint32
	parts := strings.Split(version, ".")
	if len(parts) > len(values) {
		return nil, errors.New("invalid WhatsApp app version")
	}
	for index, part := range parts {
		value, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return nil, errors.New("invalid WhatsApp app version")
		}
		values[index] = uint32(value)
	}
	return &waWa6.ClientPayload_UserAgent_AppVersion{
		Primary: proto.Uint32(values[0]), Secondary: proto.Uint32(values[1]), Tertiary: proto.Uint32(values[2]),
		Quaternary: proto.Uint32(values[3]), Quinary: proto.Uint32(values[4]),
	}, nil
}

func userAgent(cfg UserAgentConfig) (*waWa6.ClientPayload_UserAgent, error) {
	for _, value := range []string{cfg.OsVersion, cfg.Manufacturer, cfg.Device, cfg.OsBuildNumber, cfg.PhoneID,
		cfg.LocaleLang, cfg.LocaleCountry, cfg.DeviceBoard, cfg.DeviceExpID, cfg.ModelType, cfg.Mcc, cfg.Mnc} {
		if !utf8.ValidString(value) {
			return nil, errors.New("WhatsApp client metadata contains invalid UTF-8")
		}
	}
	version, err := appVersion(cfg.Version)
	if err != nil {
		return nil, err
	}
	platform := waWa6.ClientPayload_UserAgent_ANDROID
	if cfg.Platform == protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS {
		platform = waWa6.ClientPayload_UserAgent_IOS
	}
	if cfg.AccountType == modelv1.WAAccountType_WA_ACCOUNT_TYPE_BUSINESS {
		platform = waWa6.ClientPayload_UserAgent_SMB_ANDROID
		if cfg.Platform == protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS {
			platform = waWa6.ClientPayload_UserAgent_SMB_IOS
		}
	}
	return &waWa6.ClientPayload_UserAgent{
		Platform: platform.Enum(), AppVersion: version, Mcc: proto.String(cfg.Mcc), Mnc: proto.String(cfg.Mnc),
		OsVersion: proto.String(cfg.OsVersion), Manufacturer: proto.String(cfg.Manufacturer), Device: proto.String(cfg.Device),
		OsBuildNumber: proto.String(cfg.OsBuildNumber), PhoneID: proto.String(cfg.PhoneID),
		ReleaseChannel: waWa6.ClientPayload_UserAgent_RELEASE.Enum(), LocaleLanguageIso6391: proto.String(cfg.LocaleLang),
		LocaleCountryIso31661Alpha2: proto.String(cfg.LocaleCountry), DeviceBoard: proto.String(cfg.DeviceBoard),
		DeviceExpID: proto.String(cfg.DeviceExpID), DeviceType: cfg.DeviceType.Enum(), DeviceModelType: proto.String(cfg.ModelType),
	}, nil
}

func BuildUserAgentPayload(cfg UserAgentConfig) ([]byte, error) {
	agent, err := userAgent(cfg)
	if err != nil {
		return nil, err
	}
	return proto.Marshal(agent)
}

func BuildLoginPayload(identity LoginIdentity, ua UserAgentConfig, cfg LoginPayloadConfig) ([]byte, error) {
	if !utf8.ValidString(cfg.PushName) {
		return nil, errors.New("WhatsApp push name contains invalid UTF-8")
	}
	agent, err := userAgent(ua)
	if err != nil {
		return nil, err
	}
	return proto.Marshal(&waWa6.ClientPayload{
		Username: proto.Uint64(identity.Username), Passive: proto.Bool(cfg.Passive), UserAgent: agent, PushName: proto.String(cfg.PushName),
		SessionID: proto.Int32(cfg.SessionID), ShortConnect: proto.Bool(cfg.ShortConnect), ConnectType: cfg.ConnectType.Enum(),
		ConnectReason: cfg.ConnectReason.Enum(), ConnectAttemptCount: proto.Uint32(cfg.ConnectAttemptCount), Device: cfg.DeviceID,
		Product: cfg.Product.Enum(), Oc: proto.Bool(cfg.Oc), Lc: proto.Int32(cfg.Lc),
	})
}

func CompressMaybeDecodeNodePayload(plaintext []byte) ([]byte, error) {
	if len(plaintext) == 0 {
		return nil, NewChatdError("empty decrypted frame")
	}
	if len(plaintext) == 1 {
		return nil, NewChatdError("header-only decrypted frame")
	}
	header := plaintext[0]
	body := plaintext[1:]
	if header&2 != 0 {
		zr, err := zlib.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		decompressed, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil {
			return nil, err
		}
		body = decompressed
	}
	if header&1 != 0 {
		return nil, NewChatdError("fragmented stanza is not supported")
	}
	return body, nil
}

func WaitDeadline(timeout time.Duration) time.Time {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return time.Now().Add(timeout)
}
