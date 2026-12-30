package codespec_test

import (
	"bytes"
	"log"
	"os"
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(os.Stderr); log.SetFlags(log.LstdFlags) })
	return &buf
}

func TestExtractNestedDiscriminator_Ignored(t *testing.T) {
	nested := &codespec.DiscriminatorExtension{
		PropertyName: "authType",
		Mapping: map[string]codespec.DiscriminatorExtensionType{
			"HEADER": {Properties: []string{"headers", "authType"}},
		},
	}

	t.Run("property not among the variant properties fails generation with context", func(t *testing.T) {
		variant := codespec.DiscriminatorExtensionType{
			Discriminator: nested,
			Properties:    []string{"endpoint", "type"},
		}
		got, err := codespec.ExtractNestedDiscriminatorForTest(
			nil, &codespec.DiscriminatorExtension{PropertyName: "type"}, "OTEL", variant, "test_resource", "",
		)

		assert.Nil(t, got)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `resource "test_resource", schema path "", discriminator "type", variant "OTEL": nested discriminator "authType" is not among the properties of variant "OTEL" of discriminator "type"`)
	})
}

func TestBuildDiscriminator_NestedConditionalRequired(t *testing.T) {
	// The parent OTEL variant requires endpoint (nested-independent), commonHeaders (allowed by every
	// nested variant) and specialHeaders (allowed only by the HEADER nested variant).
	parent := &codespec.DiscriminatorExtension{
		PropertyName: "type",
		Mapping: map[string]codespec.DiscriminatorExtensionType{
			"OTEL": {
				Properties: []string{"endpoint", "authType", "commonHeaders", "specialHeaders", "type"},
				Required:   []string{"endpoint", "commonHeaders", "specialHeaders"},
				Discriminator: &codespec.DiscriminatorExtension{
					PropertyName: "authType",
					Mapping: map[string]codespec.DiscriminatorExtensionType{
						"HEADER": {Properties: []string{"authType", "commonHeaders", "specialHeaders"}, Required: []string{"specialHeaders"}},
						"OAUTH2": {Properties: []string{"authType", "commonHeaders"}},
					},
				},
			},
			"S3": {Properties: []string{"bucket", "type"}, Required: []string{"bucket"}},
		},
	}

	names := func(in []codespec.DiscriminatorAttrName) []string {
		out := make([]string, len(in))
		for i, n := range in {
			out[i] = n.TFSchemaName
		}
		return out
	}

	t.Run("attribute required by the parent and allowed by every nested variant stays required", func(t *testing.T) {
		disc, err := codespec.BuildDiscriminatorForTest(nil, parent, "test_resource", "")
		require.NoError(t, err)
		otel := disc.Mapping["OTEL"]
		assert.Contains(t, names(otel.Required), "common_headers")
		assert.Contains(t, names(otel.Allowed), "common_headers")
		assert.Contains(t, names(otel.Required), "endpoint", "an attribute no nested variant allows stays required")
	})

	t.Run("conditional attribute required by a nested variant is dropped from the parent required without a log", func(t *testing.T) {
		buf := captureLog(t)

		disc, err := codespec.BuildDiscriminatorForTest(nil, parent, "test_resource", "")
		require.NoError(t, err)
		otel := disc.Mapping["OTEL"]
		assert.NotContains(t, names(otel.Required), "special_headers")
		assert.Contains(t, names(otel.Allowed), "special_headers")
		assert.NotContains(t, buf.String(), "special_headers", "nested HEADER requires it, so it stays enforced")
	})

	t.Run("conditional attribute required by no nested variant fails generation", func(t *testing.T) {
		withOrphan := &codespec.DiscriminatorExtension{
			PropertyName: "type",
			Mapping: map[string]codespec.DiscriminatorExtensionType{
				"OTEL": {
					Properties: []string{"orphanHeaders", "authType", "type"},
					Required:   []string{"orphanHeaders"},
					Discriminator: &codespec.DiscriminatorExtension{
						PropertyName: "authType",
						Mapping: map[string]codespec.DiscriminatorExtensionType{
							"HEADER": {Properties: []string{"authType", "orphanHeaders"}},
							"OAUTH2": {Properties: []string{"authType"}},
						},
					},
				},
				"S3": {Properties: []string{"bucket", "type"}, Required: []string{"bucket"}},
			},
		}
		disc, err := codespec.BuildDiscriminatorForTest(nil, withOrphan, "test_resource", "")

		assert.Nil(t, disc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `resource "test_resource", schema path "", discriminator "type", variant "OTEL": attribute "orphanHeaders" is conditional on the nested "authType" value but required by no nested variant`)
	})

	t.Run("requirement moved down two levels stays enforced", func(t *testing.T) {
		// OTEL requires headers; the HEADER variant requires it too, but only its FAST mode allows it,
		// so building the auth_type level already moves it down to FAST before OTEL is checked.
		threeLevel := &codespec.DiscriminatorExtension{
			PropertyName: "type",
			Mapping: map[string]codespec.DiscriminatorExtensionType{
				"OTEL": {
					Properties: []string{"type", "authType", "mode", "headers"},
					Required:   []string{"headers"},
					Discriminator: &codespec.DiscriminatorExtension{
						PropertyName: "authType",
						Mapping: map[string]codespec.DiscriminatorExtensionType{
							"HEADER": {
								Properties: []string{"authType", "mode", "headers"},
								Required:   []string{"headers"},
								Discriminator: &codespec.DiscriminatorExtension{
									PropertyName: "mode",
									Mapping: map[string]codespec.DiscriminatorExtensionType{
										"FAST": {Properties: []string{"mode", "headers"}, Required: []string{"headers"}},
										"SLOW": {Properties: []string{"mode"}},
									},
								},
							},
							"OAUTH2": {Properties: []string{"authType", "token"}},
						},
					},
				},
				"S3": {Properties: []string{"type", "bucket"}},
			},
		}
		disc, err := codespec.BuildDiscriminatorForTest(nil, threeLevel, "test_resource", "")

		require.NoError(t, err)
		assert.NotContains(t, names(disc.Mapping["OTEL"].Required), "headers")
		assert.NotContains(t, names(disc.Mapping["OTEL"].Discriminator.Mapping["HEADER"].Required), "headers")
		assert.Contains(t, names(disc.Mapping["OTEL"].Discriminator.Mapping["HEADER"].Discriminator.Mapping["FAST"].Required), "headers")
	})
}

func TestCloneDiscriminator_DeepCopy(t *testing.T) {
	disc := &codespec.Discriminator{
		PropertyName:   codespec.NewDiscriminatorAttrName("authType"),
		SkipValidation: true,
		Mapping: map[string]codespec.DiscriminatorType{
			"HEADER": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: &codespec.Discriminator{
					PropertyName:   codespec.NewDiscriminatorAttrName("mode"),
					SkipValidation: true,
					Mapping:        map[string]codespec.DiscriminatorType{"AUTO": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("threshold")}}},
				},
			},
		},
	}

	got := codespec.CloneDiscriminatorForTest(disc)
	assert.Equal(t, *disc, *got, "clone must copy every field at every level")

	// Mutating the clone must not touch the original.
	got.SkipValidation = false
	got.Mapping["HEADER"].Allowed[0].TFSchemaName = "mutated"
	got.Mapping["HEADER"].Discriminator.SkipValidation = false
	assert.True(t, disc.SkipValidation, "top-level flag must not be shared")
	assert.Equal(t, "headers", disc.Mapping["HEADER"].Allowed[0].TFSchemaName)
	assert.True(t, disc.Mapping["HEADER"].Discriminator.SkipValidation, "nested flag must not be shared")
}
