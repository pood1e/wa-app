// Package security implements native account password and two-step verification operations.
package security

import (
	_ "embed"
	"fmt"
	"sync"

	"github.com/beeper/argo-go/pkg/directives"
	"github.com/beeper/argo-go/typer"
	"github.com/beeper/argo-go/wire"
	protocolv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/protocol/v1"
	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
)

type Operation string

type Definition struct {
	DocumentID   string
	ResponseType wire.Type
}

type operationProfiles struct {
	android map[Operation]Definition
	ios     map[Operation]Definition
}

const (
	GetTwofa          Operation = "GetTwofaQuery"
	HasPassword       Operation = "HasPasswordQuery"
	SetTwofa          Operation = "SetTwofaMutation"
	GetCertificates   Operation = "WWWGetCertificates"
	CreateUser        Operation = "WWWCreateUser"
	CreateAccessToken Operation = "WWWCreateAccessToken"
	TriggerRecovery   Operation = "WWWTriggerAcountRecovery"
	ExchangeNonce     Operation = "WWWExchangeNonceForAccessToken"
)

//go:embed schema.graphql
var schemaText string

//go:embed operations.graphql
var operationsText string

//go:embed operations-android.graphql
var androidOperationsText string

//go:embed operations-ios.graphql
var iosOperationsText string

var profiles = sync.OnceValues(func() (operationProfiles, error) {
	document, err := parser.ParseSchemas(validator.Prelude, &ast.Source{Input: schemaText})
	if err != nil {
		return operationProfiles{}, err
	}
	document.Definitions = append(document.Definitions, directives.ArgoCodecType)
	document.Directives = append(document.Directives, typer.ArgoDirectives...)
	schema, err := validator.ValidateSchemaDocument(document)
	if err != nil {
		return operationProfiles{}, err
	}
	android, err := loadOperations(schema, androidOperationsText, protocolv1.ClientPlatform_CLIENT_PLATFORM_ANDROID)
	if err != nil {
		return operationProfiles{}, err
	}
	ios, err := loadOperations(schema, iosOperationsText, protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS)
	return operationProfiles{android: android, ios: ios}, err
})

func loadOperations(schema *ast.Schema, platformOperations string, platform protocolv1.ClientPlatform) (map[Operation]Definition, error) {
	queries, queryErr := gqlparser.LoadQueryWithRules(schema, operationsText+"\n"+platformOperations, nil)
	if queryErr != nil {
		return nil, queryErr
	}
	result := make(map[Operation]Definition, len(queries.Operations))
	for _, op := range queries.Operations {
		t, err := typer.NewTyper(schema, queries, op.Name)
		if err != nil {
			return nil, err
		}
		data, err := t.DataWireType()
		if err != nil {
			return nil, err
		}
		response := wire.RecordType{Fields: []wire.Field{
			{Name: "data", Of: wire.NewNullableType(data)},
			{Name: "errors", Of: wire.ArrayType{Of: wire.Error}, Omittable: true},
			{Name: "extensions", Of: wire.Extensions, Omittable: true},
		}}
		result[Operation(op.Name)] = Definition{DocumentID: Operation(op.Name).documentID(platform), ResponseType: response}
	}
	return result, nil
}

func (op Operation) documentID(platform protocolv1.ClientPlatform) string {
	switch op {
	case GetTwofa:
		return "27607098285573573"
	case HasPassword:
		return "25386132944400003"
	case SetTwofa:
		if platform == protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS {
			return "33895710723405864"
		}
		return "28092515560345874"
	case GetCertificates:
		return "26134625216181237"
	case CreateUser:
		return "8548056818544135"
	case CreateAccessToken:
		return "7956082757804344"
	case TriggerRecovery:
		if platform == protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS {
			return "24515152461499880"
		}
		return "24896267680055094"
	case ExchangeNonce:
		if platform == protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS {
			return "27732216689772267"
		}
		return "25727187160203620"
	default:
		return ""
	}
}

// Resolve binds the persisted document and response layout to the account platform.
func (op Operation) Resolve(platform protocolv1.ClientPlatform) (Definition, error) {
	current, err := profiles()
	if err != nil {
		return Definition{}, err
	}
	var definitions map[Operation]Definition
	switch platform {
	case protocolv1.ClientPlatform_CLIENT_PLATFORM_ANDROID:
		definitions = current.android
	case protocolv1.ClientPlatform_CLIENT_PLATFORM_IOS:
		definitions = current.ios
	default:
		return Definition{}, fmt.Errorf("unsupported account security platform %s", platform)
	}
	definition, ok := definitions[op]
	if !ok {
		return Definition{}, fmt.Errorf("unsupported account security operation")
	}
	return definition, nil
}
