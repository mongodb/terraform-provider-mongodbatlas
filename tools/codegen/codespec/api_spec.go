package codespec

import (
	"context"
	"fmt"
	"log"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	high "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
)

var (
	errSchemaNotFound = fmt.Errorf("schema not found")
)

// This function only builds the schema from a proxy and returns the basic type and format without handling oneOf, anyOf, allOf, or nullable types.
func BuildSchema(proxy *base.SchemaProxy) (*APISpecSchema, error) {
	resp := &APISpecSchema{}
	schema, err := proxy.BuildSchema()
	if err != nil {
		return nil, fmt.Errorf("failed to build schema from proxy: %w", err)
	}
	if refBranch, annotations := matchSiblingRefAllOf(schema); refBranch != nil {
		inner, err := BuildSchema(refBranch)
		if err != nil {
			return nil, err
		}
		merged := *inner.Schema // copy so overrides don't leak into the shared referenced schema
		if annotations.Description != "" {
			merged.Description = annotations.Description
		}
		if annotations.ReadOnly != nil {
			merged.ReadOnly = annotations.ReadOnly
		}
		if annotations.Nullable != nil {
			merged.Nullable = annotations.Nullable
		}
		mergeExtensions(&merged, annotations) // keep x-xgen-* annotations (e.g. x-xgen-hidden-env) that sit on the wrapper
		inner.Schema = &merged
		return inner, nil
	}
	switch {
	case len(schema.Type) > 0:
		resp.Type = schema.Type[0]
	case schema.Properties != nil && schema.Properties.Len() > 0:
		// Infer object type when type is not explicitly defined but properties exist.
		// This handles cases like BaseSearchIndexCreateRequestDefinition and BaseSearchIndexResponseLatestDefinition which have properties but no explicit type.
		// This case can be removed after CLOUDP-355777 is done.
		schemaName := getSchemaName(proxy, schema)
		log.Printf("[WARN] Schema missing explicit type, inferring 'object' type from properties (schema: %s, properties: %d)", schemaName, schema.Properties.Len())
		resp.Type = OASTypeObject
	default:
		schemaName := getSchemaName(proxy, schema)
		return nil, fmt.Errorf("invalid schema. no values for schema.Type found and type cannot be inferred (schema: %s)", schemaName)
	}
	resp.Schema = schema
	return resp, nil
}

func getSchemaFromMediaType(mediaTypes *orderedmap.Map[string, *high.MediaType], configuredVersion *string) (*APISpecSchema, error) {
	if mediaTypes == nil {
		return nil, errSchemaNotFound
	}

	// If a configured version is provided, attempt to select the exact match or the closest older available version.
	// Fuzzy matching allows defining a single configured version per resource, handling case in which all operations do not having the same version.
	if configuredVersion != nil {
		target := *configuredVersion

		// Find the closest version by comparing the Atlas date segment (exact match or closest older version)
		targetDate := extractAtlasDateFromMediaType(target)
		var bestKey string
		var bestDate string

		for pair := range orderedmap.Iterate(context.Background(), mediaTypes) {
			key := pair.Key()
			mt := pair.Value()
			if mt == nil || mt.Schema == nil {
				continue
			}
			keyDate := extractAtlasDateFromMediaType(key)
			if keyDate == "" || targetDate == "" {
				continue
			}
			// We want the greatest keyDate such that keyDate <= targetDate.
			if keyDate <= targetDate && (bestDate == "" || keyDate > bestDate) {
				bestKey = key
				bestDate = keyDate
			}
		}

		if bestKey != "" {
			if mt, ok := mediaTypes.Get(bestKey); ok {
				s, err := BuildSchema(mt.Schema)
				if err != nil {
					return nil, err
				}
				return s, nil
			}
		}
		// If no suitable version was found using the configuredVersion, return an explicit error.
		return nil, fmt.Errorf("no suitable media type found for configured version %q", target)
	}

	if _, mt := newestMediaType(mediaTypes); mt != nil && mt.Schema != nil {
		s, err := BuildSchema(mt.Schema)
		if err != nil {
			return nil, err
		}
		return s, nil
	}

	return nil, errSchemaNotFound
}

// newestMediaType returns the newest versioned media type (key and value), ordering media types alphabetically,
// which sorts the Atlas date segment chronologically. It is the single rule used to select the schema when no version
// is configured, and to derive the version header in that same case, so both always refer to the same version.
func newestMediaType(mediaTypes *orderedmap.Map[string, *high.MediaType]) (string, *high.MediaType) {
	if mediaTypes == nil {
		return "", nil
	}
	newest := orderedmap.SortAlpha(mediaTypes).Newest()
	if newest == nil {
		return "", nil
	}
	return newest.Key, newest.Value
}

// extractAtlasDateFromMediaType extracts the YYYY-MM-DD date segment from Atlas media types like:
// "application/vnd.atlas.2023-01-01+json". Returns empty string if not found.
func extractAtlasDateFromMediaType(mediaType string) string {
	const marker = "vnd.atlas."
	idx := strings.Index(mediaType, marker)
	if idx == -1 {
		return ""
	}
	start := idx + len(marker)
	rest := mediaType[start:]
	end := strings.IndexByte(rest, '+')
	if end == -1 {
		end = len(rest)
	}
	date := rest[:end]
	return date
}

func buildSchemaFromRequest(op *high.Operation, configuredVersion *string) (*APISpecSchema, error) {
	if op == nil || op.RequestBody == nil || op.RequestBody.Content == nil || op.RequestBody.Content.Len() == 0 {
		return nil, errSchemaNotFound
	}

	return getSchemaFromMediaType(op.RequestBody.Content, configuredVersion)
}

func buildSchemaFromResponse(op *high.Operation, configuredVersion *string) (*APISpecSchema, error) {
	if op == nil || op.Responses == nil || op.Responses.Codes == nil || op.Responses.Codes.Len() == 0 {
		return nil, errSchemaNotFound
	}

	okResponse, ok := op.Responses.Codes.Get(OASResponseCodeOK)
	if ok {
		return getSchemaFromMediaType(okResponse.Content, configuredVersion)
	}

	createdResponse, ok := op.Responses.Codes.Get(OASResponseCodeCreated)
	if ok {
		return getSchemaFromMediaType(createdResponse.Content, configuredVersion)
	}

	sortedCodes := orderedmap.SortAlpha(op.Responses.Codes)
	for pair := range orderedmap.Iterate(context.Background(), sortedCodes) {
		responseCode := pair.Value()
		statusCode, err := strconv.Atoi(pair.Key())
		if err != nil {
			continue
		}

		if statusCode >= 200 && statusCode <= 299 {
			return getSchemaFromMediaType(responseCode.Content, configuredVersion)
		}
	}

	return nil, errSchemaNotFound
}

// matchSiblingRefAllOf detects allOf wrappers that only annotate a single `$ref` and returns the ref
// plus the schema holding the annotations. Supported shapes: the 2-branch wrapper libopenapi emits for
// a `$ref` with a `description` sibling, and `allOf: [$ref]` with `description`, `nullable`, `readOnly`
// or x-xgen-* extension siblings. Other shapes return nil so the "type cannot be inferred" error
// surfaces them.
// The spec flattener only resolves polymorphic allOf (inheritance under a oneOf parent), so these wrappers reach codegen.
func matchSiblingRefAllOf(schema *base.Schema) (refBranch *base.SchemaProxy, annotations *base.Schema) {
	if len(schema.Type) > 0 || (schema.Properties != nil && schema.Properties.Len() > 0) {
		return nil, nil
	}

	if len(schema.AllOf) == 1 {
		if schema.AllOf[0].GetReference() == "" {
			return nil, nil
		}
		if !hasOnlyKeys(schema, "allOf", "description", "nullable", "readOnly") {
			return nil, nil
		}
		return schema.AllOf[0], schema
	}

	if len(schema.AllOf) != 2 {
		return nil, nil
	}
	for _, branch := range schema.AllOf {
		if branch.GetReference() != "" {
			if refBranch != nil {
				return nil, nil
			}
			refBranch = branch
			continue
		}
		carrier, err := branch.BuildSchema()
		if err != nil || !hasOnlyKeys(carrier, "description") {
			return nil, nil
		}
		annotations = carrier
	}
	if refBranch == nil {
		return nil, nil
	}
	return refBranch, annotations
}

// hasOnlyKeys reports whether the schema's YAML node defines no keys beyond allowed, so any
// unrecognized sibling (format, validations, ...) is rejected rather than dropped.
// x-xgen-* extension keys are always accepted: they are vendor extensions that must be preserved
// (BuildSchema merges them onto the unwrapped schema) and never change the shape being matched.
func hasOnlyKeys(s *base.Schema, allowed ...string) bool {
	low := s.GoLow()
	if low == nil || low.RootNode == nil {
		return false
	}
	content := low.RootNode.Content
	for i := 0; i < len(content); i += 2 {
		if key := content[i].Value; !slices.Contains(allowed, key) && !strings.HasPrefix(key, xgenExtensionPrefix) {
			return false
		}
	}
	return true
}

// getSchemaName extracts a human-readable schema name from the proxy reference or schema title.
func getSchemaName(proxy *base.SchemaProxy, schema *base.Schema) string {
	if ref := proxy.GetReference(); ref != "" { // Try to get the name from the $ref.
		return path.Base(ref)
	}
	if schema.Title != "" { // Fall back to the schema title if available.
		return schema.Title
	}
	return "unknown"
}

// mergeExtensions copies the x-xgen-* (and other) extension entries from src onto dst so
// annotations declared on an allOf wrapper survive the unwrap done by BuildSchema.
//
// Precedence for the same extension key: the wrapper (the reference site) wins over the referenced
// component. This wrapper is the OpenAPI 3.0 `$ref`-sibling override idiom (single-ref `allOf`
// wrapper), not `allOf` composition, so it must follow the same precedence already implemented for
// the `description`/`nullable`/`readOnly` siblings in BuildSchema (outer overrides inner) —
// otherwise one wrapper would be governed by two different rules. This does not affect the
// x-xgen-hidden-env decision: hiding is evaluated on the RAW proxy before the unwrap
// (proxyIsHiddenForEnv), which walks the allOf/oneOf/anyOf branches and sees both the wrapper and
// the component markers regardless of merge order. Precedence only matters for the other x-xgen-*
// annotations (e.g. x-xgen-array-semantic), and is pinned by TestBuildSchema_extensionMergePrecedence.
//
// The entries are collected into a fresh map: dst may share the referenced component schema's
// extension map, and mutating it would leak the wrapper's extensions onto every other property
// referencing the same component.
func mergeExtensions(dst, src *base.Schema) {
	if src.Extensions == nil || src.Extensions.Len() == 0 {
		return
	}
	merged := orderedmap.New[string, *yaml.Node]()
	if dst.Extensions != nil {
		for pair := range orderedmap.Iterate(context.Background(), dst.Extensions) {
			merged.Set(pair.Key(), pair.Value())
		}
	}
	for pair := range orderedmap.Iterate(context.Background(), src.Extensions) {
		merged.Set(pair.Key(), pair.Value())
	}
	dst.Extensions = merged
}
