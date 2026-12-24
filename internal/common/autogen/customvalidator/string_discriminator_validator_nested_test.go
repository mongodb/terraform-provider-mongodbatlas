package customvalidator_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	schemavalidator "github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customvalidator"
)

// nestedTestValues returns the value builders shared by the nested-discriminator validator tests.
func nestedTestValues() (str func(any) tftypes.Value, null, unknown tftypes.Value, obj func(typ, bucket, endpoint, authType, headers, tokenURL tftypes.Value) tftypes.Value) {
	objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"type":      tftypes.String,
		"bucket":    tftypes.String,
		"endpoint":  tftypes.String,
		"auth_type": tftypes.String,
		"headers":   tftypes.String,
		"token_url": tftypes.String,
	}}
	str = func(v any) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
	null = str(nil)
	unknown = str(tftypes.UnknownValue)
	obj = func(typ, bucket, endpoint, authType, headers, tokenURL tftypes.Value) tftypes.Value {
		return tftypes.NewValue(objType, map[string]tftypes.Value{
			"type": typ, "bucket": bucket, "endpoint": endpoint, "auth_type": authType, "headers": headers, "token_url": tokenURL,
		})
	}
	return str, null, unknown, obj
}

func TestValidateDiscriminator_Nested(t *testing.T) {
	def := customvalidator.DiscriminatorDefinition{Mapping: map[string]customvalidator.VariantDefinition{
		"S3": {Allowed: []string{"bucket"}, Required: []string{"bucket"}},
		"OTEL": {
			Allowed:  []string{"endpoint", "auth_type", "headers", "token_url"},
			Required: []string{"endpoint"},
			Nested: &customvalidator.NestedDiscriminator{
				Property: "auth_type",
				Definition: customvalidator.DiscriminatorDefinition{Mapping: map[string]customvalidator.VariantDefinition{
					"HEADER": {Allowed: []string{"headers"}, Required: []string{"headers"}},
					"OAUTH2": {Allowed: []string{"token_url"}, Required: []string{"token_url"}},
				}},
			},
		},
	}}

	str, null, unknown, obj := nestedTestValues()

	tests := map[string]struct {
		raw          tftypes.Value
		typeValue    string
		expectPaths  []string
		expectDetail []string
		expectErrors int
	}{
		"header variant with headers is valid":              {typeValue: "OTEL", raw: obj(str("OTEL"), null, str("e"), str("HEADER"), str("h"), null)},
		"oauth2 variant with token url is valid":            {typeValue: "OTEL", raw: obj(str("OTEL"), null, str("e"), str("OAUTH2"), null, str("u"))},
		"nested required missing":                           {typeValue: "OTEL", raw: obj(str("OTEL"), null, str("e"), str("HEADER"), null, null), expectErrors: 1, expectDetail: []string{`"headers" must be set when type is "OTEL" and auth_type is "HEADER"`}, expectPaths: []string{"auth_type"}},
		"attribute of other nested variant is not allowed":  {typeValue: "OTEL", raw: obj(str("OTEL"), null, str("e"), str("HEADER"), str("h"), str("u")), expectErrors: 1, expectDetail: []string{`"token_url" is not allowed when type is "OTEL" and auth_type is "HEADER"`}, expectPaths: []string{"auth_type"}},
		"parent and nested errors are both reported":        {typeValue: "OTEL", raw: obj(str("OTEL"), null, null, str("OAUTH2"), null, null), expectErrors: 2, expectDetail: []string{`"endpoint" must be set when type is "OTEL"`, `"token_url" must be set when type is "OTEL" and auth_type is "OAUTH2"`}},
		"null nested discriminator skips nested checks":     {typeValue: "OTEL", raw: obj(str("OTEL"), null, str("e"), null, str("h"), str("u"))},
		"unknown nested discriminator skips nested checks":  {typeValue: "OTEL", raw: obj(str("OTEL"), null, str("e"), unknown, str("h"), str("u"))},
		"unmapped nested discriminator value skips checks":  {typeValue: "OTEL", raw: obj(str("OTEL"), null, str("e"), str("OTHER"), str("h"), str("u"))},
		"other parent variant forbids nested attributes":    {typeValue: "S3", raw: obj(str("S3"), str("b"), null, null, null, str("u")), expectErrors: 1, expectDetail: []string{`"token_url" is not allowed when type is "S3"`}},
		"other parent variant forbids nested discriminator": {typeValue: "S3", raw: obj(str("S3"), str("b"), null, str("HEADER"), null, null), expectErrors: 1, expectDetail: []string{`"auth_type" is not allowed when type is "S3"`}},
		"variant without nested is unaffected":              {typeValue: "S3", raw: obj(str("S3"), str("b"), null, null, null, null)},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req := schemavalidator.StringRequest{
				ConfigValue: types.StringValue(tt.typeValue),
				Path:        path.Root("type"),
				Config:      tfsdk.Config{Raw: tt.raw},
			}
			resp := &schemavalidator.StringResponse{Diagnostics: diag.Diagnostics{}}
			customvalidator.ValidateDiscriminator(def).ValidateString(t.Context(), req, resp)

			errs := resp.Diagnostics.Errors()
			if len(errs) != tt.expectErrors {
				t.Fatalf("expected %d errors, got %d: %v", tt.expectErrors, len(errs), errs)
			}
			for i, p := range tt.expectPaths {
				if got := errs[i].(diag.DiagnosticWithPath).Path().String(); got != p {
					t.Errorf("expected diagnostic path %q, got %q", p, got)
				}
			}
			for _, msg := range tt.expectDetail {
				if !diagnosticContains(errs, msg) {
					t.Errorf("expected diagnostic detail containing %q, got: %v", msg, errs)
				}
			}
		})
	}
}

func TestValidateDiscriminator_NestedThreeLevels(t *testing.T) {
	def := customvalidator.DiscriminatorDefinition{Mapping: map[string]customvalidator.VariantDefinition{
		"OTEL": {
			Allowed: []string{"auth_type", "headers", "mode", "rate"},
			Nested: &customvalidator.NestedDiscriminator{
				Property: "auth_type",
				Definition: customvalidator.DiscriminatorDefinition{Mapping: map[string]customvalidator.VariantDefinition{
					"HEADER": {
						Allowed: []string{"headers", "mode", "rate"},
						Nested: &customvalidator.NestedDiscriminator{
							Property: "mode",
							Definition: customvalidator.DiscriminatorDefinition{Mapping: map[string]customvalidator.VariantDefinition{
								"FAST": {Allowed: []string{"rate"}, Required: []string{"rate"}},
								"SLOW": {},
							}},
						},
					},
				}},
			},
		},
	}}

	objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"type": tftypes.String, "auth_type": tftypes.String, "headers": tftypes.String, "mode": tftypes.String, "rate": tftypes.String,
	}}
	str := func(v any) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
	obj := func(mode, rate tftypes.Value) tftypes.Value {
		return tftypes.NewValue(objType, map[string]tftypes.Value{
			"type": str("OTEL"), "auth_type": str("HEADER"), "headers": str("h"), "mode": mode, "rate": rate,
		})
	}

	tests := map[string]struct {
		raw          tftypes.Value
		expectDetail string
		expectErrors int
	}{
		"third level required is set":     {raw: obj(str("FAST"), str("r"))},
		"third level required is missing": {raw: obj(str("FAST"), str(nil)), expectErrors: 1, expectDetail: `"rate" must be set when type is "OTEL" and auth_type is "HEADER" and mode is "FAST"`},
		"third level other variant":       {raw: obj(str("SLOW"), str("r")), expectErrors: 1, expectDetail: `"rate" is not allowed when type is "OTEL" and auth_type is "HEADER" and mode is "SLOW"`},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req := schemavalidator.StringRequest{
				ConfigValue: types.StringValue("OTEL"),
				Path:        path.Root("type"),
				Config:      tfsdk.Config{Raw: tt.raw},
			}
			resp := &schemavalidator.StringResponse{Diagnostics: diag.Diagnostics{}}
			customvalidator.ValidateDiscriminator(def).ValidateString(t.Context(), req, resp)

			errs := resp.Diagnostics.Errors()
			if len(errs) != tt.expectErrors {
				t.Fatalf("expected %d errors, got %d: %v", tt.expectErrors, len(errs), errs)
			}
			if tt.expectErrors == 0 {
				return
			}
			if got := errs[0].(diag.DiagnosticWithPath).Path().String(); got != "mode" {
				t.Errorf("expected diagnostic path %q, got %q", "mode", got)
			}
			if !diagnosticContains(errs, tt.expectDetail) {
				t.Errorf("expected diagnostic detail containing %q, got: %v", tt.expectDetail, errs)
			}
		})
	}
}
