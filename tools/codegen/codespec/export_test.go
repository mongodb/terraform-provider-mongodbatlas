package codespec

// Test helpers exported only for package codespec_test.

var (
	BuildDiscriminatorForTest         = buildDiscriminator
	CloneDiscriminatorForTest         = cloneDiscriminator
	ExtractNestedDiscriminatorForTest = extractNestedDiscriminator
)

// AttributeDefinitionSourcesForTest mirrors attributeDefinitionSources with exported fields.
type AttributeDefinitionSourcesForTest struct {
	CreatePathParams, CreateRequest, UpdateRequest, CreateResponse, ReadResponse Attributes
}

func MergeAttributesForTest(sources *AttributeDefinitionSourcesForTest, resourceName string) (Attributes, error) {
	return mergeAttributes(&attributeDefinitionSources{
		createPathParams: sources.CreatePathParams,
		createRequest:    sources.CreateRequest,
		updateRequest:    sources.UpdateRequest,
		createResponse:   sources.CreateResponse,
		readResponse:     sources.ReadResponse,
	}, resourceName)
}
