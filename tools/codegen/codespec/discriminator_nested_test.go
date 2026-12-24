//nolint:testpackage // tests the unexported extractNestedDiscriminator
package codespec

import (
	"bytes"
	"log"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractNestedDiscriminator_Ignored(t *testing.T) {
	nested := &DiscriminatorExtension{
		PropertyName: "authType",
		Mapping: map[string]DiscriminatorExtensionType{
			"HEADER": {Properties: []string{"headers", "authType"}},
		},
	}

	captureLog := func(t *testing.T) *bytes.Buffer {
		t.Helper()
		var buf bytes.Buffer
		log.SetOutput(&buf)
		log.SetFlags(0)
		t.Cleanup(func() { log.SetOutput(os.Stderr); log.SetFlags(log.LstdFlags) })
		return &buf
	}

	t.Run("property not among the variant properties is dropped with context", func(t *testing.T) {
		buf := captureLog(t)

		variant := DiscriminatorExtensionType{
			Discriminator: nested,
			Properties:    []string{"endpoint", "type"},
		}
		got := extractNestedDiscriminator(
			&conversionOptions{ResourceName: "test_resource", TargetEnv: DefaultTargetEnv},
			nil, &DiscriminatorExtension{PropertyName: "type"}, "OTEL", variant,
		)

		assert.Nil(t, got)
		assert.Contains(t, buf.String(), `Ignoring nested discriminator "authType" of resource test_resource`)
		assert.Contains(t, buf.String(), `property is not among the properties of variant "OTEL" of discriminator "type"`)
	})
}
