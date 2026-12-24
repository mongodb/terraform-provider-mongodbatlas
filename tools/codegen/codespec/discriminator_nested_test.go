//nolint:testpackage // tests the unexported extractNestedDiscriminator
package codespec

import (
	"bytes"
	"log"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

// testConversionOpts returns conversion options matching what the mapper passes to buildDiscriminator
// in production (a non-nil opts with the default target env).
func testConversionOpts() *conversionOptions {
	return &conversionOptions{ResourceName: "test_resource", TargetEnv: DefaultTargetEnv}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(os.Stderr); log.SetFlags(log.LstdFlags) })
	return &buf
}

func TestExtractNestedDiscriminator_Ignored(t *testing.T) {
	nested := &DiscriminatorExtension{
		PropertyName: "authType",
		Mapping: map[string]DiscriminatorExtensionType{
			"HEADER": {Properties: []string{"headers", "authType"}},
		},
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

func TestBuildDiscriminator_NestedConditionalRequired(t *testing.T) {
	// The parent OTEL variant requires endpoint (nested-independent), commonHeaders (allowed by every
	// nested variant) and specialHeaders (allowed only by the HEADER nested variant).
	parent := &DiscriminatorExtension{
		PropertyName: "type",
		Mapping: map[string]DiscriminatorExtensionType{
			"OTEL": {
				Properties: []string{"endpoint", "authType", "commonHeaders", "specialHeaders", "type"},
				Required:   []string{"endpoint", "commonHeaders", "specialHeaders"},
				Discriminator: &DiscriminatorExtension{
					PropertyName: "authType",
					Mapping: map[string]DiscriminatorExtensionType{
						"HEADER": {Properties: []string{"authType", "commonHeaders", "specialHeaders"}, Required: []string{"specialHeaders"}},
						"OAUTH2": {Properties: []string{"authType", "commonHeaders"}},
					},
				},
			},
			"S3": {Properties: []string{"bucket", "type"}, Required: []string{"bucket"}},
		},
	}

	names := func(in []DiscriminatorAttrName) []string {
		out := make([]string, len(in))
		for i, n := range in {
			out[i] = n.TFSchemaName
		}
		return out
	}

	t.Run("attribute required by the parent and allowed by every nested variant stays required", func(t *testing.T) {
		otel := buildDiscriminator(testConversionOpts(), nil, parent).Mapping["OTEL"]
		assert.Contains(t, names(otel.Required), "common_headers")
		assert.Contains(t, names(otel.Allowed), "common_headers")
		assert.Contains(t, names(otel.Required), "endpoint", "an attribute no nested variant allows stays required")
	})

	t.Run("conditional attribute required by a nested variant is dropped from the parent required without a warning", func(t *testing.T) {
		buf := captureLog(t)

		otel := buildDiscriminator(testConversionOpts(), nil, parent).Mapping["OTEL"]
		assert.NotContains(t, names(otel.Required), "special_headers")
		assert.Contains(t, names(otel.Allowed), "special_headers")
		assert.NotContains(t, buf.String(), "special_headers", "nested HEADER requires it, so it stays enforced")
	})

	t.Run("conditional attribute required by no nested variant is dropped with a warning", func(t *testing.T) {
		buf := captureLog(t)

		withOrphan := &DiscriminatorExtension{
			PropertyName: "type",
			Mapping: map[string]DiscriminatorExtensionType{
				"OTEL": {
					Properties: []string{"orphanHeaders", "authType", "type"},
					Required:   []string{"orphanHeaders"},
					Discriminator: &DiscriminatorExtension{
						PropertyName: "authType",
						Mapping: map[string]DiscriminatorExtensionType{
							"HEADER": {Properties: []string{"authType", "orphanHeaders"}},
							"OAUTH2": {Properties: []string{"authType"}},
						},
					},
				},
				"S3": {Properties: []string{"bucket", "type"}, Required: []string{"bucket"}},
			},
		}
		otel := buildDiscriminator(testConversionOpts(), nil, withOrphan).Mapping["OTEL"]
		assert.NotContains(t, names(otel.Required), "orphan_headers")
		assert.Contains(t, buf.String(), `Dropping "orphanHeaders" from the required list of variant "OTEL" of discriminator "type" of resource test_resource`)
		assert.Contains(t, buf.String(), `conditional on the nested "authType" value but required by no nested variant`)
	})
}

func TestCloneDiscriminator_DeepCopy(t *testing.T) {
	disc := &Discriminator{
		PropertyName:   NewDiscriminatorAttrName("authType"),
		SkipValidation: true,
		Mapping: map[string]DiscriminatorType{
			"HEADER": {
				Allowed:  []DiscriminatorAttrName{NewDiscriminatorAttrName("headers")},
				Required: []DiscriminatorAttrName{NewDiscriminatorAttrName("headers")},
				Discriminator: &Discriminator{
					PropertyName:   NewDiscriminatorAttrName("mode"),
					SkipValidation: true,
					Mapping:        map[string]DiscriminatorType{"AUTO": {Allowed: []DiscriminatorAttrName{NewDiscriminatorAttrName("threshold")}}},
				},
			},
		},
	}

	got := cloneDiscriminator(disc)
	assert.Equal(t, *disc, *got, "clone must copy every field at every level")

	// Mutating the clone must not touch the original.
	got.SkipValidation = false
	got.Mapping["HEADER"].Allowed[0].TFSchemaName = "mutated"
	got.Mapping["HEADER"].Discriminator.SkipValidation = false
	assert.True(t, disc.SkipValidation, "top-level flag must not be shared")
	assert.Equal(t, "headers", disc.Mapping["HEADER"].Allowed[0].TFSchemaName)
	assert.True(t, disc.Mapping["HEADER"].Discriminator.SkipValidation, "nested flag must not be shared")
}
