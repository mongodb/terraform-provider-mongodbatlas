package searchindex_test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

func TestAccSearchIndex_basic(t *testing.T) {
	resource.Test(t, *basicTestCase(t, true))
}

func TestAccSearchIndex_withSearchType(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configBasic(projectID, clusterName, indexName, "search", ""),
				Check:  checkBasic(projectID, clusterName, indexName, "search", "", true),
			},
		},
	})
}

func TestAccSearchIndex_withMapping(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configWithMapping(projectID, indexName, clusterName),
				Check:  checkWithMapping(projectID, indexName, clusterName),
			},
		},
	})
}

func TestAccSearchIndex_withSynonyms(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configWithSynonyms(projectID, indexName, clusterName, with),
				Check:  checkWithSynonyms(projectID, indexName, clusterName, with),
			},
		},
	})
}

func TestAccSearchIndex_withTypeSets_ConfigurableDynamic(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configWithTypeSets(projectID, clusterName, indexName, dynamicTypeSet, typeSetsJSONOne),
				Check:  resource.ComposeAggregateTestCheckFunc(checkExists(resourceName), checkTypeSetsConfigurableDynamic(typeSetsJSONOne)),
			},
			{
				Config: configWithTypeSets(projectID, clusterName, indexName, dynamicTypeSet, typeSetsJSONTwo),
				Check:  resource.ComposeAggregateTestCheckFunc(checkExists(resourceName), checkTypeSetsConfigurableDynamic(typeSetsJSONTwo)),
			},
			{
				// Regression test for updating an unrelated field (search_analyzer)
				// must not reset type_sets, since the PATCH body is built from a fresh GET.
				Config: configWithTypeSetsAndSearchAnalyzer(projectID, clusterName, indexName, dynamicTypeSet, typeSetsJSONTwo, "lucene.english"),
				Check:  resource.ComposeAggregateTestCheckFunc(checkExists(resourceName), checkTypeSetsPreservedAfterOtherFieldUpdate(typeSetsJSONTwo, "lucene.english")),
			},
			{
				Config: configWithTypeSetsOmitted(projectID, clusterName, indexName, dynamicTypeSet),
				Check:  resource.ComposeAggregateTestCheckFunc(checkExists(resourceName), checkTypeSetsOmittedConfigDynamic()),
			},
		},
	})
}

func checkTypeSetsConfigurableDynamic(typeSetsJSON string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrWith(resourceName, "mappings_dynamic_config", acc.JSONEquals(dynamicTypeSet)),
		resource.TestCheckResourceAttr(resourceName, "type_sets.#", "1"),
		resource.TestCheckResourceAttr(resourceName, "type_sets.0.name", "ts_acc"),
		resource.TestCheckResourceAttrWith(resourceName, "type_sets.0.types", acc.JSONEquals(typeSetsJSON)),
		resource.TestCheckResourceAttrWith(datasourceName, "mappings_dynamic_config", acc.JSONEquals(dynamicTypeSet)),
		resource.TestCheckResourceAttr(datasourceName, "type_sets.#", "1"),
		resource.TestCheckResourceAttr(datasourceName, "type_sets.0.name", "ts_acc"),
		resource.TestCheckResourceAttrWith(datasourceName, "type_sets.0.types", acc.JSONEquals(typeSetsJSON)),
	)
}

func checkTypeSetsOmittedConfigDynamic() resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrWith(resourceName, "mappings_dynamic_config", acc.JSONEquals(dynamicTypeSet)),
		resource.TestCheckResourceAttr(resourceName, "type_sets.#", "0"),
		resource.TestCheckResourceAttrWith(datasourceName, "mappings_dynamic_config", acc.JSONEquals(dynamicTypeSet)),
		resource.TestCheckResourceAttr(datasourceName, "type_sets.#", "0"),
	)
}

func checkTypeSetsPreservedAfterOtherFieldUpdate(typeSetsJSON, searchAnalyzer string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(resourceName, "search_analyzer", searchAnalyzer),
		resource.TestCheckResourceAttrWith(resourceName, "mappings_dynamic_config", acc.JSONEquals(dynamicTypeSet)),
		resource.TestCheckResourceAttr(resourceName, "type_sets.#", "1"),
		resource.TestCheckResourceAttr(resourceName, "type_sets.0.name", "ts_acc"),
		resource.TestCheckResourceAttrWith(resourceName, "type_sets.0.types", acc.JSONEquals(typeSetsJSON)),
		resource.TestCheckResourceAttr(datasourceName, "type_sets.#", "1"),
		resource.TestCheckResourceAttr(datasourceName, "type_sets.0.name", "ts_acc"),
		resource.TestCheckResourceAttrWith(datasourceName, "type_sets.0.types", acc.JSONEquals(typeSetsJSON)),
	)
}

func TestAccSearchIndex_updatedToEmptySynonyms(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configWithSynonyms(projectID, indexName, clusterName, with),
				Check:  checkWithSynonyms(projectID, indexName, clusterName, with),
			},
			{
				Config: configWithSynonyms(projectID, indexName, clusterName, without),
				Check:  checkWithSynonyms(projectID, indexName, clusterName, without),
			},
		},
	})
}

func TestAccSearchIndex_updatedToEmptyAnalyzers(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configAdditional(projectID, indexName, clusterName, analyzersTF),
				Check:  checkAdditionalAnalyzers(projectID, indexName, clusterName, true),
			},
			{
				Config: configAdditional(projectID, indexName, clusterName, ""),
				Check:  checkAdditionalAnalyzers(projectID, indexName, clusterName, false),
			},
			{
				Config:      configAdditional(projectID, indexName, clusterName, incorrectFormatAnalyzersTF),
				ExpectError: regexp.MustCompile("cannot unmarshal search index attribute `analyzers` because it has an incorrect format"),
			},
		},
	})
}

func TestAccSearchIndex_withVector(t *testing.T) {
	resource.Test(t, *basicVectorTestCase(t, true))
}

func TestAccSearchIndex_withVectorAutoEmbed(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configVector(projectID, indexName, clusterName, autoEmbedFieldsJSON),
				Check:  checkVector(projectID, indexName, clusterName, autoEmbedFieldsJSON, true),
			},
			{
				Config:                  configVector(projectID, indexName, clusterName, autoEmbedFieldsJSON),
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateIDFunc(resourceName, "/"),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importStateVerifyIgnore,
			},
		},
	})
}
func TestAccSearchIndex_updatedToEmptyMappingsFields(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				// This is the test that sets wait_for_index_build_completion, so it covers the
				// create and update READY, STEADY waits in resource_search_index.go.
				Config: configAdditional(projectID, indexName, clusterName, waitForCompletionTF+mappingsFieldsTF),
				Check:  checkAdditionalMappingsFields(projectID, indexName, clusterName, true),
			},
			{
				Config: configAdditional(projectID, indexName, clusterName, waitForCompletionTF),
				Check:  checkAdditionalMappingsFields(projectID, indexName, clusterName, false),
			},
		},
	})
}

func TestAccSearchIndex_withSort(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
		expectAction           = func(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
			return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, action)}}
		}
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config:            configWithSort(projectID, clusterName, indexName, sortJSON, "lucene.standard"),
				Check:             checkWithSort(projectID, clusterName, indexName, sortJSON),
				ConfigStateChecks: []statecheck.StateCheck{pluralCheckWithSort(indexName, sortJSON)},
			},
			{
				// Updating an unrelated field must not reset sort.
				Config: configWithSort(projectID, clusterName, indexName, sortJSON, "lucene.english"),
				Check:  checkWithSort(projectID, clusterName, indexName, sortJSON),
			},
			{
				// Atlas ignores updates that only change the field order, so they must not generate a plan.
				Config:           configWithSort(projectID, clusterName, indexName, sortReorderedJSON, "lucene.english"),
				ConfigPlanChecks: expectAction(plancheck.ResourceActionNoop),
				Check:            checkWithSort(projectID, clusterName, indexName, sortJSON),
			},
			{
				Config:           configWithSort(projectID, clusterName, indexName, sortUpdatedJSON, "lucene.english"),
				ConfigPlanChecks: expectAction(plancheck.ResourceActionUpdate),
				Check:            checkWithSort(projectID, clusterName, indexName, sortUpdatedJSON),
			},
			{
				Config:                  configWithSort(projectID, clusterName, indexName, sortUpdatedJSON, "lucene.english"),
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateIDFunc(resourceName, "/"),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importStateVerifyIgnore,
			},
			{
				Config: configWithSort(projectID, clusterName, indexName, "", "lucene.english"),
				Check:  checkWithSort(projectID, clusterName, indexName, ""),
			},
		},
	})
}

func TestAccSearchIndex_withVectorNestedRoot(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configVectorNestedRoot(projectID, clusterName, indexName, "reviews", 1536),
				Check:  checkVectorNestedRoot(projectID, clusterName, indexName, "reviews", 1536),
			},
			{
				// Updating an unrelated field must not reset nested_root.
				Config: configVectorNestedRoot(projectID, clusterName, indexName, "reviews", 1024),
				Check:  checkVectorNestedRoot(projectID, clusterName, indexName, "reviews", 1024),
			},
			{
				Config: configVectorNestedRoot(projectID, clusterName, indexName, "", 1024),
				Check:  checkVectorNestedRoot(projectID, clusterName, indexName, "", 1024),
			},
		},
	})
}

func TestAccSearchIndex_withNumPartitions(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configSearchWithNumPartitions(projectID, indexName, clusterName, nil),
				Check:  checkSearchWithNumPartitions(projectID, indexName, clusterName, nil),
			},
			{
				Config: configSearchWithNumPartitions(projectID, indexName, clusterName, conversion.IntPtr(2)),
				Check:  checkSearchWithNumPartitions(projectID, indexName, clusterName, conversion.IntPtr(2)),
			},
			{
				Config: configSearchWithNumPartitions(projectID, indexName, clusterName, nil),
				Check:  checkSearchWithNumPartitions(projectID, indexName, clusterName, nil),
			},
		},
	})
}

func TestAccVectorSearchIndex_withNumPartitions(t *testing.T) {
	var (
		projectID, clusterName = acc.ClusterNameExecution(t, true)
		indexName              = acc.RandomName()
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configVectorSearchWithNumPartitions(projectID, indexName, clusterName, nil),
				Check:  checkVectorSearchWithNumPartitions(projectID, indexName, clusterName, nil),
			},
			{
				Config: configVectorSearchWithNumPartitions(projectID, indexName, clusterName, conversion.IntPtr(2)),
				Check:  checkVectorSearchWithNumPartitions(projectID, indexName, clusterName, conversion.IntPtr(2)),
			},
			{
				Config: configVectorSearchWithNumPartitions(projectID, indexName, clusterName, nil),
				Check:  checkVectorSearchWithNumPartitions(projectID, indexName, clusterName, nil),
			},
		},
	})
}
func basicTestCase(tb testing.TB, assertStatus bool) *resource.TestCase {
	tb.Helper()
	var (
		projectID, clusterName = acc.ClusterNameExecution(tb, true)
		indexName              = acc.RandomName()
	)
	return &resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(tb) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configBasic(projectID, clusterName, indexName, "", ""),
				Check:  checkBasic(projectID, clusterName, indexName, "", "", assertStatus),
			},
			{
				Config:                  configBasic(projectID, clusterName, indexName, "", ""),
				ResourceName:            resourceName,
				ImportStateIdFunc:       importStateIDFunc(resourceName, "/"),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importStateVerifyIgnore,
			},
		},
	}
}

func TestAccSearchIndex_withStoredSourceFalse(t *testing.T) {
	resource.Test(t, *storedSourceTestCase(t, "false"))
}

func TestAccSearchIndex_withStoredSourceTrue(t *testing.T) {
	resource.Test(t, *storedSourceTestCase(t, "true"))
}

func TestAccSearchIndex_withStoredSourceInclude(t *testing.T) {
	resource.Test(t, *storedSourceTestCase(t, storedSourceIncludeJSON))
}

func TestAccSearchIndex_withStoredSourceExclude(t *testing.T) {
	resource.Test(t, *storedSourceTestCase(t, storedSourceExcludeJSON))
}

func TestAccSearchIndex_withStoredSourceUpdateEmptyType(t *testing.T) {
	resource.Test(t, *storedSourceTestCaseUpdate(t, ""))
}

func TestAccSearchIndex_withStoredSourceUpdateSearchType(t *testing.T) {
	resource.Test(t, *storedSourceTestCaseUpdate(t, "search"))
}

func storedSourceTestCase(tb testing.TB, storedSource string) *resource.TestCase {
	tb.Helper()
	var (
		projectID, clusterName = acc.ClusterNameExecution(tb, true)
		indexName              = acc.RandomName()
	)
	return &resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(tb) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configBasic(projectID, clusterName, indexName, "search", storedSource),
				Check:  checkBasic(projectID, clusterName, indexName, "search", storedSource, true),
			},
		},
	}
}

func storedSourceTestCaseUpdate(tb testing.TB, searchType string) *resource.TestCase {
	tb.Helper()
	var (
		projectID, clusterName = acc.ClusterNameExecution(tb, true)
		indexName              = acc.RandomName()
	)
	return &resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(tb) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configBasic(projectID, clusterName, indexName, searchType, "false"),
				Check:  checkBasic(projectID, clusterName, indexName, searchType, "false", true),
			},
			{
				Config: configBasic(projectID, clusterName, indexName, searchType, "true"),
				Check:  checkBasic(projectID, clusterName, indexName, searchType, "true", true),
			},
		},
	}
}

func basicVectorTestCase(tb testing.TB, assertStatus bool) *resource.TestCase {
	tb.Helper()
	var (
		projectID, clusterName = acc.ClusterNameExecution(tb, true)
		indexName              = acc.RandomName()
	)
	return &resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(tb) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroySearchIndex,
		Steps: []resource.TestStep{
			{
				Config: configVector(projectID, indexName, clusterName, fieldsJSON),
				Check:  checkVector(projectID, indexName, clusterName, fieldsJSON, assertStatus),
			},
		},
	}
}

func checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic string, assertStatus bool, extra ...resource.TestCheckFunc) resource.TestCheckFunc {
	attributes := map[string]string{
		"project_id":      projectID,
		"cluster_name":    clusterName,
		"name":            indexName,
		"type":            indexType,
		"database":        database,
		"collection_name": collection,
	}
	if indexType != "vectorSearch" {
		attributes["mappings_dynamic"] = mappingsDynamic
	}
	checks := []resource.TestCheckFunc{
		checkExists(resourceName),
	}
	checks = acc.AddAttrChecks(resourceName, checks, attributes)
	checks = acc.AddAttrChecks(datasourceName, checks, attributes)
	checks = acc.AddAttrSetChecks(resourceName, checks, "index_id")
	checks = acc.AddAttrSetChecks(datasourceName, checks, "index_id")
	if assertStatus {
		// Only the current provider populates `status` (CLOUDP-484570), so migration tests
		// running the latest released provider in their first step must pass false here.
		checks = append(checks,
			resource.TestCheckResourceAttrSet(resourceName, "status"),
			resource.TestCheckResourceAttrSet(datasourceName, "status"),
		)
	}
	checks = append(checks, extra...)
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func checkExists(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}
		ids := conversion.DecodeStateID(rs.Primary.ID)
		_, _, err := acc.ConnV2().AtlasSearchAPI.GetClusterSearchIndex(context.Background(), ids["project_id"], ids["cluster_name"], ids["index_id"]).Execute()
		if err != nil {
			return fmt.Errorf("index (%s) does not exist", ids["index_id"])
		}
		return nil
	}
}

func configBasic(projectID, clusterName, indexName, indexType, storedSource string) string {
	var extra string
	if indexType != "" {
		extra += fmt.Sprintf("type=%q\n", indexType)
	}
	if storedSource != "" {
		if storedSource == "true" || storedSource == "false" {
			extra += fmt.Sprintf("stored_source=%q\n", storedSource)
		} else {
			extra += fmt.Sprintf("stored_source= <<-EOF\n%s\nEOF\n", storedSource)
		}
	}

	return fmt.Sprintf(`
		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q
			search_analyzer  = %[6]q
			mappings_dynamic = "true"
			%[7]s
			%[8]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, searchAnalyzer, extra, testTimeoutsBlock)
}

func checkBasic(projectID, clusterName, indexName, indexType, storedSource string, assertStatus bool) resource.TestCheckFunc {
	mappingsDynamic := "true"
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "stored_source", storedSource),
		resource.TestCheckResourceAttr(datasourceName, "stored_source", storedSource),
	}
	if storedSource != "" && storedSource != "true" && storedSource != "false" {
		checks = []resource.TestCheckFunc{
			resource.TestCheckResourceAttrWith(resourceName, "stored_source", acc.JSONEquals(storedSource)),
			resource.TestCheckResourceAttrWith(datasourceName, "stored_source", acc.JSONEquals(storedSource)),
		}
	}
	return checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic, assertStatus, checks...)
}

func configWithMapping(projectID, indexName, clusterName string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q
			search_analyzer  = %[6]q
			mappings_dynamic = false
			%[7]s
			%[8]s
			%[9]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, searchAnalyzer, analyzersTF, mappingsFieldsTF, testTimeoutsBlock)
}

func checkWithMapping(projectID, indexName, clusterName string) resource.TestCheckFunc {
	indexType := ""
	mappingsDynamic := "false"
	attrNames := []string{"mappings_fields", "analyzers"}
	checks := acc.AddAttrSetChecks(resourceName, nil, attrNames...)
	checks = acc.AddAttrSetChecks(datasourceName, checks, attrNames...)
	return checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic, true, checks...)
}

// Note: configWithSynonyms requires a synonyms source collection to be setup in the database (not being done in the test), current configuration returns successful creation but eventually reaches an error state.
func configWithSynonyms(projectID, indexName, clusterName string, has bool) string {
	var synonymsStr string
	if has {
		synonymsStr = fmt.Sprintf(`
			synonyms {
				analyzer          = "lucene.simple"
				name              = "synonym_test"
				source_collection = %q
			}
		`, collection)
	}

	return fmt.Sprintf(`
		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q
			search_analyzer  = %[6]q
			mappings_dynamic = true
			%[7]s
			%[8]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, searchAnalyzer, synonymsStr, testTimeoutsBlock)
}

func checkWithSynonyms(projectID, indexName, clusterName string, has bool) resource.TestCheckFunc {
	indexType := ""
	mappingsDynamic := "true"
	attrs := map[string]string{"synonyms.#": "0"}
	if has {
		attrs = map[string]string{
			"synonyms.#":                   "1",
			"synonyms.0.analyzer":          "lucene.simple",
			"synonyms.0.name":              "synonym_test",
			"synonyms.0.source_collection": collection,
		}
	}
	checks := acc.AddAttrChecks(resourceName, nil, attrs)
	checks = acc.AddAttrChecks(datasourceName, checks, attrs)
	return checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic, true, checks...)
}

func configAdditional(projectID, indexName, clusterName, additional string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q
			search_analyzer  = %[6]q
			mappings_dynamic = true
			%[7]s
			%[8]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, searchAnalyzer, additional, testTimeoutsBlock)
}

func checkAdditionalAnalyzers(projectID, indexName, clusterName string, has bool) resource.TestCheckFunc {
	indexType := ""
	mappingsDynamic := "true"
	check := resource.TestCheckResourceAttr(resourceName, "analyzers", "")
	if has {
		check = resource.TestCheckResourceAttrWith(resourceName, "analyzers", acc.JSONEquals(analyzersJSON))
	}
	return checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic, true, check)
}

func checkAdditionalMappingsFields(projectID, indexName, clusterName string, has bool) resource.TestCheckFunc {
	indexType := ""
	mappingsDynamic := "true"
	check := resource.TestCheckResourceAttr(resourceName, "mappings_fields", "")
	if has {
		check = resource.TestCheckResourceAttrWith(resourceName, "mappings_fields", acc.JSONEquals(mappingsFieldsJSON))
	}
	checks := []resource.TestCheckFunc{check}
	// These tests wait for the index to be built, so its build state is known.
	for _, name := range []string{resourceName, datasourceName} {
		checks = append(checks, resource.TestCheckResourceAttr(name, "queryable", "true"))
		checks = acc.AddAttrSetChecks(name, checks, "latest_definition_version.0.version", "latest_definition_version.0.created_at", "status_detail.0.hostname", "status_detail.0.status")
	}
	return checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic, true, checks...)
}

func configWithSort(projectID, clusterName, indexName, sort, searchAnalyzer string) string {
	var sortLine string
	if sort != "" {
		sortLine = fmt.Sprintf("sort = %q", sort)
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q
			type             = "search"
			search_analyzer  = %[6]q
			mappings_dynamic = false
			mappings_fields  = jsonencode({
				number_of_reviews = { type = "number" }
				last_review       = { type = "date" }
			})
			%[7]s
			%[8]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}

		data "mongodbatlas_search_indexes" "data_indexes" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			database         = mongodbatlas_search_index.test.database
			collection_name  = mongodbatlas_search_index.test.collection_name
			depends_on       = [mongodbatlas_search_index.test]
		}
	`, clusterName, projectID, indexName, database, collection, searchAnalyzer, sortLine, testTimeoutsBlock)
}

func checkWithSort(projectID, clusterName, indexName, sort string) resource.TestCheckFunc {
	resourceCheck := resource.TestCheckResourceAttr(resourceName, "sort", "")
	dataSourceCheck := resource.TestCheckResourceAttr(datasourceName, "sort", "")
	if sort != "" {
		resourceCheck = resource.TestCheckResourceAttrWith(resourceName, "sort", acc.JSONEquals(sort))
		dataSourceCheck = resource.TestCheckResourceAttrWith(datasourceName, "sort", acc.JSONEquals(sort))
	}
	return checkAggr(projectID, clusterName, indexName, "search", "false", true, resourceCheck, dataSourceCheck)
}

func pluralCheckWithSort(indexName, sort string) statecheck.StateCheck {
	return acc.PluralResultCheck(pluralDatasourceName, "name", knownvalue.StringExact(indexName), map[string]knownvalue.Check{
		"sort":        knownvalue.StringFunc(acc.JSONEquals(sort)),
		"nested_root": knownvalue.StringExact(""),
	})
}

func configVectorNestedRoot(projectID, clusterName, indexName, nestedRoot string, numDimensions int) string {
	var nestedRootLine string
	if nestedRoot != "" {
		nestedRootLine = fmt.Sprintf("nested_root = %q", nestedRoot)
	}
	return fmt.Sprintf(`
		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q
			type             = "vectorSearch"
			fields           = %[6]q
			%[7]s
			%[8]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, nestedFieldsJSON(numDimensions), nestedRootLine, testTimeoutsBlock)
}

func checkVectorNestedRoot(projectID, clusterName, indexName, nestedRoot string, numDimensions int) resource.TestCheckFunc {
	fields := nestedFieldsJSON(numDimensions)
	return checkAggr(projectID, clusterName, indexName, "vectorSearch", "", true,
		resource.TestCheckResourceAttr(resourceName, "nested_root", nestedRoot),
		resource.TestCheckResourceAttr(datasourceName, "nested_root", nestedRoot),
		resource.TestCheckResourceAttrWith(resourceName, "fields", acc.JSONEquals(fields)),
		resource.TestCheckResourceAttrWith(datasourceName, "fields", acc.JSONEquals(fields)),
	)
}

func nestedFieldsJSON(numDimensions int) string {
	return fmt.Sprintf(`[{"type":"vector","path":"reviews.comments_embedding","numDimensions":%d,"similarity":"euclidean"}]`, numDimensions)
}

func configVector(projectID, indexName, clusterName, fields string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q

			type = "vectorSearch"

			fields = <<-EOF
	    	%[6]s
			EOF
			%[7]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, fields, testTimeoutsBlock)
}

func configVectorSearchWithNumPartitions(projectID, indexName, clusterName string, numPartitions *int) string {
	var numPartitionsLine string
	hasNumPartitions := numPartitions != nil
	if hasNumPartitions {
		numPartitionsLine = fmt.Sprintf("num_partitions   = %d", *numPartitions)
	}
	return fmt.Sprintf(`

		resource "mongodbatlas_search_deployment" "test" {
			cluster_name = %[1]q
			project_id   = %[2]q
			specs = [
				{
					instance_size = "S20_HIGHCPU_NVME"
					node_count    = 2
				}
			]
		}

		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q

			type = "vectorSearch"
			%[6]s
			fields = <<-EOF
			%[7]s
			EOF

			depends_on = [mongodbatlas_search_deployment.test]
			%[8]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, numPartitionsLine, fieldsJSON, testTimeoutsBlock)
}
func configSearchWithNumPartitions(projectID, indexName, clusterName string, numPartitions *int) string {
	var numPartitionsLine string
	hasNumPartitions := numPartitions != nil
	if hasNumPartitions {
		numPartitionsLine = fmt.Sprintf("num_partitions   = %d", *numPartitions)
	}
	return fmt.Sprintf(`

		resource "mongodbatlas_search_deployment" "test" {
			cluster_name = %[1]q
			project_id   = %[2]q
			specs = [
				{
					instance_size = "S20_HIGHCPU_NVME"
					node_count    = 2
				}
			]
		}

		resource "mongodbatlas_search_index" "test" {
			cluster_name     = %[1]q
			project_id       = %[2]q
			name             = %[3]q
			database         = %[4]q
			collection_name  = %[5]q
			analyzer         = "lucene.standard"
			search_analyzer  = "lucene.standard"
			mappings_dynamic = true
			type             = "search"
			%[6]s

			depends_on = [mongodbatlas_search_deployment.test]
			%[7]s
		}

		data "mongodbatlas_search_index" "data_index" {
			cluster_name     = mongodbatlas_search_index.test.cluster_name
			project_id       = mongodbatlas_search_index.test.project_id
			index_id         = mongodbatlas_search_index.test.index_id
		}
	`, clusterName, projectID, indexName, database, collection, numPartitionsLine, testTimeoutsBlock)
}
func checkVectorSearchWithNumPartitions(projectID, indexName, clusterName string, numPartitions *int) resource.TestCheckFunc {
	indexType := "vectorSearch"
	mappingsDynamic := "true"
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttrWith(resourceName, "fields", acc.JSONEquals(fieldsJSON)),
		resource.TestCheckResourceAttrWith(datasourceName, "fields", acc.JSONEquals(fieldsJSON)),
	}

	if numPartitions != nil {
		checks = append(checks,
			resource.TestCheckResourceAttr(resourceName, "num_partitions", strconv.Itoa(*numPartitions)),
			resource.TestCheckResourceAttr(datasourceName, "num_partitions", strconv.Itoa(*numPartitions)),
		)
	} else {
		checks = append(checks,
			resource.TestCheckResourceAttr(resourceName, "num_partitions", "0"),
			resource.TestCheckResourceAttr(datasourceName, "num_partitions", "0"),
		)
	}

	return checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic, true, checks...)
}

func checkVector(projectID, indexName, clusterName, fields string, assertStatus bool) resource.TestCheckFunc {
	return checkAggr(projectID, clusterName, indexName, "vectorSearch", "", assertStatus,
		resource.TestCheckResourceAttrWith(resourceName, "fields", acc.JSONEquals(fields)),
		resource.TestCheckResourceAttrWith(datasourceName, "fields", acc.JSONEquals(fields)))
}

func checkSearchWithNumPartitions(projectID, indexName, clusterName string, numPartitions *int) resource.TestCheckFunc {
	indexType := "search"
	mappingsDynamic := "true"
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(resourceName, "analyzer", "lucene.standard"),
		resource.TestCheckResourceAttr(resourceName, "search_analyzer", "lucene.standard"),
		resource.TestCheckResourceAttr(datasourceName, "analyzer", "lucene.standard"),
		resource.TestCheckResourceAttr(datasourceName, "search_analyzer", "lucene.standard"),
	}

	if numPartitions != nil {
		checks = append(checks,
			resource.TestCheckResourceAttr(resourceName, "num_partitions", strconv.Itoa(*numPartitions)),
			resource.TestCheckResourceAttr(datasourceName, "num_partitions", strconv.Itoa(*numPartitions)),
		)
	} else {
		checks = append(checks,
			resource.TestCheckResourceAttr(resourceName, "num_partitions", "0"),
			resource.TestCheckResourceAttr(datasourceName, "num_partitions", "0"),
		)
	}
	return checkAggr(projectID, clusterName, indexName, indexType, mappingsDynamic, true, checks...)
}

func importStateIDFunc(resourceName, separator string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}

		ids := conversion.DecodeStateID(rs.Primary.ID)

		return strings.Join([]string{ids["project_id"], ids["cluster_name"], ids["index_id"]}, separator), nil
	}
}

// importStateVerifyIgnore has the attributes that are transient while the index is being built (e.g. status changes
// from BUILDING to READY), so they can be different in the apply and import reads.
var importStateVerifyIgnore = []string{"status", "status_detail", "queryable"}

const (
	resourceName         = "mongodbatlas_search_index.test"
	datasourceName       = "data.mongodbatlas_search_index.data_index"
	pluralDatasourceName = "data.mongodbatlas_search_indexes.data_indexes"
	database             = "sample_airbnb"
	collection           = "listingsAndReviews"
	searchAnalyzer       = "lucene.standard"
	with                 = true
	without              = false

	// testTimeoutsBlock bounds one Terraform operation at 60 minutes in acceptance tests, well below the
	// resource's 3-hour default and the CI job deadline.
	testTimeoutsBlock = `timeouts {
			create = "60m"
			update = "60m"
			delete = "60m"
		}`

	analyzersTF                = "\nanalyzers = <<-EOF\n" + analyzersJSON + "\nEOF\n"
	incorrectFormatAnalyzersTF = "\nanalyzers = <<-EOF\n" + incorrectFormatAnalyzersJSON + "\nEOF\n"
	mappingsFieldsTF           = "\nmappings_fields = <<-EOF\n" + mappingsFieldsJSON + "\nEOF\n"
	waitForCompletionTF        = "\nwait_for_index_build_completion = true\n"

	analyzersJSON = `
		[
			{
				"name":"index_analyzer_test_name",
				"charFilters":[
					{
							"type":"mapping",
							"mappings":{
								"\\":"/"
							}
					}
				],
				"tokenizer": {
							"type":"nGram",
							"minGram": 2,
							"maxGram": 5
				},
				"tokenFilters":[
					{
							"type":"length",
							"min":20,
							"max":33
					}
				]
			}
		]
	`

	incorrectFormatAnalyzersJSON = `
		[
			{
				"wrongField":[
					{
							"type":"length",
							"min":20,
							"max":33
					}
				]
			}
		]
	`

	mappingsFieldsJSON = `
		{
			"address":{
				"type":"document",
				"fields":{
					"city":{
							"type":"string",
							"analyzer":"lucene.simple",
							"ignoreAbove":255
					},
					"state":{
							"type":"string",
							"analyzer":"lucene.english"
					}
				}
			},
			"company":{
				"type":"string",
				"analyzer":"lucene.whitespace",
				"multi":{
					"mySecondaryAnalyzer":{
						"type":"string",
						"analyzer":"lucene.french"
					}
				}
			},
			"employees":{
				"type":"string",
				"analyzer":"lucene.standard"
			}
		}
	`

	fieldsJSON = `
		[{
			"type": "vector",
			"path": "plot_embedding",
			"numDimensions": 1536,
			"similarity": "euclidean"
		}]
	`

	autoEmbedFieldsJSON = `
		[{
			"type": "autoEmbed",
			"path": "description",
			"model": "voyage-4-lite",
			"modality": "text"
		},
		{
			"type": "filter",
			"path": "property_type"
		}]
	`

	storedSourceIncludeJSON = `
		{ 
			"include": ["include1","include2"]
		}	
	`

	storedSourceExcludeJSON = `
		{
			"exclude": ["exclude1", "exclude2"]
		}	
	`

	typeSetsJSONOne = `[{"type":"string"}]`
	typeSetsJSONTwo = `[{"type":"string"},{"type":"number"}]`
	dynamicTypeSet  = `{"typeSet":"ts_acc"}`

	// The fields are not in alphabetical order to check that create sends the order defined by the user.
	sortJSON          = `{"number_of_reviews":-1,"last_review":{"order":1,"noData":"highest"}}`
	sortReorderedJSON = `{"last_review":{"order":1,"noData":"highest"},"number_of_reviews":-1}`
	sortUpdatedJSON   = `{"last_review":1,"number_of_reviews":-1}`
)

func configWithTypeSets(projectID, clusterName, indexName, dynamicJSON, typeSetsJSON string) string {
	return fmt.Sprintf(`
        resource "mongodbatlas_search_index" "test" {
            cluster_name     = %[1]q
            project_id       = %[2]q
            name             = %[3]q
            database         = %[4]q
            collection_name  = %[5]q

            type = "search"

            mappings_dynamic_config = <<-EOF
            %[6]s
            EOF

            type_sets {
              name  = "ts_acc"
              types = <<-EOF
              %[7]s
              EOF
            }
            %[8]s
        }

        data "mongodbatlas_search_index" "data_index" {
            cluster_name     = mongodbatlas_search_index.test.cluster_name
            project_id       = mongodbatlas_search_index.test.project_id
            index_id         = mongodbatlas_search_index.test.index_id
        }
    `, clusterName, projectID, indexName, database, collection, dynamicJSON, typeSetsJSON, testTimeoutsBlock)
}

func configWithTypeSetsOmitted(projectID, clusterName, indexName, dynamicJSON string) string {
	return fmt.Sprintf(`
        resource "mongodbatlas_search_index" "test" {
            cluster_name     = %[1]q
            project_id       = %[2]q
            name             = %[3]q
            database         = %[4]q
            collection_name  = %[5]q

            type = "search"

            mappings_dynamic_config = <<-EOF
            %[6]s
            EOF
            %[7]s
        }

        data "mongodbatlas_search_index" "data_index" {
            cluster_name     = mongodbatlas_search_index.test.cluster_name
            project_id       = mongodbatlas_search_index.test.project_id
            index_id         = mongodbatlas_search_index.test.index_id
        }
    `, clusterName, projectID, indexName, database, collection, dynamicJSON, testTimeoutsBlock)
}

func configWithTypeSetsAndSearchAnalyzer(projectID, clusterName, indexName, dynamicJSON, typeSetsJSON, searchAnalyzer string) string {
	return fmt.Sprintf(`
        resource "mongodbatlas_search_index" "test" {
            cluster_name     = %[1]q
            project_id       = %[2]q
            name             = %[3]q
            database         = %[4]q
            collection_name  = %[5]q

            type = "search"

            mappings_dynamic_config = <<-EOF
            %[6]s
            EOF

            search_analyzer = %[7]q

            type_sets {
              name  = "ts_acc"
              types = <<-EOF
              %[8]s
              EOF
            }
            %[9]s
        }

        data "mongodbatlas_search_index" "data_index" {
            cluster_name     = mongodbatlas_search_index.test.cluster_name
            project_id       = mongodbatlas_search_index.test.project_id
            index_id         = mongodbatlas_search_index.test.index_id
        }
    `, clusterName, projectID, indexName, database, collection, dynamicJSON, searchAnalyzer, typeSetsJSON, testTimeoutsBlock)
}
