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

func TestShouldSkipDiscriminator(t *testing.T) {
	tests := map[string]struct {
		mapping  map[string]codespec.DiscriminatorType
		expected bool
	}{
		"all variants empty": {
			mapping: map[string]codespec.DiscriminatorType{
				"METRIC_A": {Allowed: nil},
				"METRIC_B": {Allowed: []codespec.DiscriminatorAttrName{}},
				"METRIC_C": {},
			},
			expected: true,
		},
		"single type mapping": {
			mapping: map[string]codespec.DiscriminatorType{
				"OnlyType": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")}},
			},
			expected: true,
		},
		"empty mapping": {
			mapping:  map[string]codespec.DiscriminatorType{},
			expected: true,
		},
		"multiple types with non-empty allowed": {
			mapping: map[string]codespec.DiscriminatorType{
				"TypeA": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")}},
				"TypeB": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrB")}},
			},
			expected: false,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, codespec.ShouldSkipDiscriminator(tc.mapping))
		})
	}
}

func TestMergeDiscriminators_BothNil(t *testing.T) {
	result := codespec.MergeDiscriminators(nil, nil, false, "test_resource")
	assert.Nil(t, result)
}

func TestMergeDiscriminators_ExistingNilIncomingRequest(t *testing.T) {
	incoming := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
			},
		},
	}
	result := codespec.MergeDiscriminators(nil, incoming, false, "test_resource")
	assert.Equal(t, incoming, result)
}

func TestMergeDiscriminators_ExistingNilIncomingResponse(t *testing.T) {
	incoming := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("computedAttr")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
			},
		},
	}
	result := codespec.MergeDiscriminators(nil, incoming, true, "test_resource")
	assert.Equal(t, codespec.NewDiscriminatorAttrName("type").TFSchemaName, result.PropertyName.TFSchemaName)
	assert.Equal(t, []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("computedAttr")}, result.Mapping["TypeA"].Allowed)
	assert.Empty(t, result.Mapping["TypeA"].Required)
}

func TestMergeDiscriminators_IncomingNil(t *testing.T) {
	existing := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
			},
		},
	}
	result := codespec.MergeDiscriminators(existing, nil, false, "test_resource")
	assert.Equal(t, existing, result)
}

func TestMergeDiscriminators_MergeAllowedUnion(t *testing.T) {
	existing := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("attrB")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
			},
		},
	}
	incoming := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrB"), codespec.NewDiscriminatorAttrName("attrC")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrB")},
			},
		},
	}

	result := codespec.MergeDiscriminators(existing, incoming, true, "test_resource")
	assert.Equal(t, []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("attrB"), codespec.NewDiscriminatorAttrName("attrC")}, result.Mapping["TypeA"].Allowed)
	assert.Equal(t, []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")}, result.Mapping["TypeA"].Required)
}

func TestMergeDiscriminators_MergeRequiredFromRequest(t *testing.T) {
	existing := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
			},
		},
	}
	incoming := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("attrB")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("attrB")},
			},
		},
	}

	result := codespec.MergeDiscriminators(existing, incoming, false, "test_resource")
	assert.Equal(t, []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("attrB")}, result.Mapping["TypeA"].Allowed)
	assert.Equal(t, []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("attrB")}, result.Mapping["TypeA"].Required)
}

func TestMergeDiscriminators_NewVariantFromResponse(t *testing.T) {
	existing := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
			},
		},
	}
	incoming := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"TypeA": {
				Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")},
			},
			"TypeB": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrB")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrB")},
			},
		},
	}

	result := codespec.MergeDiscriminators(existing, incoming, true, "test_resource")
	assert.Equal(t, []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA")}, result.Mapping["TypeA"].Required)
	assert.Equal(t, []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrB")}, result.Mapping["TypeB"].Allowed)
	assert.Empty(t, result.Mapping["TypeB"].Required)
}

func nestedDisc(propertyName string, mapping map[string]codespec.DiscriminatorType) *codespec.Discriminator {
	return &codespec.Discriminator{PropertyName: codespec.NewDiscriminatorAttrName(propertyName), Mapping: mapping}
}

func attrs(names ...string) []codespec.DiscriminatorAttrName {
	out := make([]codespec.DiscriminatorAttrName, len(names))
	for i, n := range names {
		out[i] = codespec.NewDiscriminatorAttrName(n)
	}
	return out
}

func TestMergeDiscriminators_Nested(t *testing.T) {
	request := nestedDisc("type", map[string]codespec.DiscriminatorType{
		"OTEL": {
			Allowed: attrs("authType", "headers"),
			Discriminator: nestedDisc("authType", map[string]codespec.DiscriminatorType{
				"HEADER": {Allowed: attrs("headers"), Required: attrs("headers")},
				"OAUTH2": {Allowed: attrs("oauthConfig"), Required: attrs("oauthConfig")},
			}),
		},
	})
	response := nestedDisc("type", map[string]codespec.DiscriminatorType{
		"OTEL": {
			Allowed: attrs("authType", "headers", "readOnlyAttr"),
			Discriminator: nestedDisc("authType", map[string]codespec.DiscriminatorType{
				"HEADER": {Allowed: attrs("headers", "headersSetAt")},
				"OAUTH2": {Allowed: attrs("oauthConfig")},
			}),
		},
	})

	t.Run("request then response: allowed union, required from request only", func(t *testing.T) {
		got := codespec.MergeDiscriminators(request, response, true, "test_resource").Mapping["OTEL"].Discriminator
		require.NotNil(t, got)
		assert.Equal(t, attrs("headers", "headersSetAt"), got.Mapping["HEADER"].Allowed)
		assert.Equal(t, attrs("headers"), got.Mapping["HEADER"].Required)
		assert.Equal(t, attrs("oauthConfig"), got.Mapping["OAUTH2"].Required)
	})

	t.Run("response only: nested required cleared", func(t *testing.T) {
		got := codespec.MergeDiscriminators(nil, request, true, "test_resource").Mapping["OTEL"].Discriminator
		require.NotNil(t, got)
		assert.Equal(t, attrs("headers"), got.Mapping["HEADER"].Allowed)
		assert.Empty(t, got.Mapping["HEADER"].Required)
	})

	t.Run("nested only on one side is kept", func(t *testing.T) {
		noNested := nestedDisc("type", map[string]codespec.DiscriminatorType{"OTEL": {Allowed: attrs("authType")}})
		got := codespec.MergeDiscriminators(noNested, request, false, "test_resource").Mapping["OTEL"].Discriminator
		require.NotNil(t, got)
		assert.Equal(t, attrs("oauthConfig"), got.Mapping["OAUTH2"].Required)
		got = codespec.MergeDiscriminators(request, noNested, true, "test_resource").Mapping["OTEL"].Discriminator
		require.NotNil(t, got)
	})
}

func TestMergeDiscriminators_DefaultMapping(t *testing.T) {
	withDefault := func(def string) *codespec.Discriminator {
		d := nestedDisc("authType", map[string]codespec.DiscriminatorType{
			"HEADER": {Allowed: attrs("headers"), Required: attrs("headers")},
			"OAUTH2": {Allowed: attrs("tokenUrl"), Required: attrs("tokenUrl")},
		})
		d.DefaultMapping = def
		return d
	}

	t.Run("response-only default is ignored when the request declares none", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		log.SetFlags(0)
		t.Cleanup(func() { log.SetOutput(os.Stderr); log.SetFlags(log.LstdFlags) })

		merged := codespec.MergeDiscriminators(withDefault(""), withDefault("HEADER"), true, "test_resource")

		assert.Empty(t, merged.DefaultMapping, "the merge is request-authoritative: users set discriminator_default in config instead")
		assert.Contains(t, buf.String(), `Ignoring defaultMapping "HEADER" declared only in the response schema of resource test_resource for discriminator "auth_type"`)
	})

	t.Run("request default kept when response declares none", func(t *testing.T) {
		merged := codespec.MergeDiscriminators(withDefault("HEADER"), withDefault(""), true, "test_resource")
		assert.Equal(t, "HEADER", merged.DefaultMapping)
	})

	t.Run("request default wins over a differing response default", func(t *testing.T) {
		merged := codespec.MergeDiscriminators(withDefault("HEADER"), withDefault("OAUTH2"), true, "test_resource")
		assert.Equal(t, "HEADER", merged.DefaultMapping)
	})

	t.Run("nested default merged through variant discriminators", func(t *testing.T) {
		request := nestedDisc("type", map[string]codespec.DiscriminatorType{
			"OTEL": {
				Allowed: attrs("authType", "headers", "tokenUrl"),
				Discriminator: func() *codespec.Discriminator {
					d := nestedDisc("authType", map[string]codespec.DiscriminatorType{
						"HEADER": {Allowed: attrs("headers"), Required: attrs("headers")},
						"OAUTH2": {Allowed: attrs("tokenUrl"), Required: attrs("tokenUrl")},
					})
					d.DefaultMapping = "HEADER"
					return d
				}(),
			},
		})
		response := nestedDisc("type", map[string]codespec.DiscriminatorType{
			"OTEL": {
				Allowed: attrs("authType", "headers", "tokenUrl"),
				Discriminator: nestedDisc("authType", map[string]codespec.DiscriminatorType{
					"HEADER": {Allowed: attrs("headers", "headersSetAt")},
					"OAUTH2": {Allowed: attrs("tokenUrl")},
				}),
			},
		})

		merged := codespec.MergeDiscriminators(request, response, true, "test_resource")
		assert.Equal(t, "HEADER", merged.Mapping["OTEL"].Discriminator.DefaultMapping)
	})

	t.Run("response-only discriminator keeps its default through clearRequired", func(t *testing.T) {
		merged := codespec.MergeDiscriminators(nil, withDefault("HEADER"), true, "test_resource")
		assert.Equal(t, "HEADER", merged.DefaultMapping)
	})
}
