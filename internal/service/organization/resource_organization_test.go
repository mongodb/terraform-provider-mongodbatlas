package organization_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/atlas-sdk/v20261209001/admin"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	terraformsdk "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/organization"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

var (
	resourceName   = "mongodbatlas_organization.test"
	pluralDSName   = "data.mongodbatlas_organizations.test"
	datasourceName = "data.mongodbatlas_organization.test"

	defaultSettings = &admin.OrganizationSettings{
		ApiAccessListRequired:   new(false),
		MultiFactorAuthRequired: new(false),
		RestrictEmployeeAccess:  new(false),
		GenAIFeaturesEnabled:    new(true),
	}

	settingsUpdated = &admin.OrganizationSettings{
		ApiAccessListRequired:   new(false),
		MultiFactorAuthRequired: new(true),
		RestrictEmployeeAccess:  new(true),
		GenAIFeaturesEnabled:    new(false),
		SecurityContact:         conversion.StringPtr("test@mongodb.com"),
	}
)

func TestAccConfigRSOrganization_Basic(t *testing.T) {
	acc.SkipTestForCI(t) // affects the org

	var (
		orgOwnerID  = os.Getenv("MONGODB_ATLAS_ORG_OWNER_ID")
		name        = acc.RandomName()
		updatedName = acc.RandomName()
		description = "test Key for Acceptance tests"
		roleName    = "ORG_OWNER"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configBasic(orgOwnerID, name, description, roleName, false, nil),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "skip_default_alerts_settings", "true")),
			},
			{
				Config: configBasic(orgOwnerID, updatedName, description, roleName, true, new(false)),
				Check: checkAggr(orgOwnerID, updatedName, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "skip_default_alerts_settings", "false")),
			},
			{
				Config: configBasic(orgOwnerID, updatedName, description, roleName, true, new(true)),
				Check: checkAggr(orgOwnerID, updatedName, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "skip_default_alerts_settings", "true")),
			},
		},
	})
}

func TestAccConfigRSOrganization_BasicAccess(t *testing.T) {
	acc.SkipTestForCI(t) // affects the org

	var (
		orgOwnerID            = os.Getenv("MONGODB_ATLAS_ORG_OWNER_ID")
		name                  = acc.RandomName()
		description           = "test Key for Acceptance tests"
		roleName              = "ORG_BILLING_ADMIN"
		roleNameCorrectAccess = "ORG_OWNER"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config:      configBasic(orgOwnerID, name, description, roleName, false, nil),
				ExpectError: regexp.MustCompile("API Key must have the ORG_OWNER role"),
			},
			{
				Config: configBasic(orgOwnerID, name, description, roleNameCorrectAccess, true, new(false)),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "skip_default_alerts_settings", "false")),
			},
		},
	})
}

func TestAccConfigRSOrganization_Settings(t *testing.T) {
	acc.SkipTestForCI(t) // affects the org

	var (
		orgOwnerID  = os.Getenv("MONGODB_ATLAS_ORG_OWNER_ID")
		name        = acc.RandomName()
		description = "test Key for Acceptance tests"
		roleName    = "ORG_OWNER"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configWithSettings(orgOwnerID, name, description, roleName, defaultSettings),
				Check:  checkAggr(orgOwnerID, name, description, defaultSettings),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, settingsUpdated),
				Check:     checkAggr(orgOwnerID, name, description, settingsUpdated),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, settingsUpdated),
				PlanOnly:  true,
			},
		},
	})
}

func TestAccConfigRSOrganization_Settings_OperationsContact(t *testing.T) {
	acc.SkipTestForCI(t) // affects the org

	var (
		orgOwnerID  = os.Getenv("MONGODB_ATLAS_ORG_OWNER_ID")
		name        = acc.RandomName()
		description = "test Key for Acceptance tests"
		roleName    = "ORG_OWNER"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configWithSettings(orgOwnerID, name, description, roleName, withOperationsContact(defaultSettings, "test@mongodb.com")),
				Check:  checkAggr(orgOwnerID, name, description, withOperationsContact(defaultSettings, "test@mongodb.com")),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, withOperationsContact(defaultSettings, "test-updated@mongodb.com")),
				Check:     checkAggr(orgOwnerID, name, description, withOperationsContact(defaultSettings, "test-updated@mongodb.com")),
			},
			{
				PreConfig:   sleepForSettingsRateLimit,
				Config:      configWithSettings(orgOwnerID, name, description, roleName, withOperationsContact(defaultSettings, "")),
				ExpectError: regexp.MustCompile(`INVALID_OPERATIONS_CONTACT_EMAIL`),
			},
			{
				// Remove the operations contact from the config: cleared with an explicit null.
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, defaultSettings),
				Check:     checkAggr(orgOwnerID, name, description, defaultSettings),
			},
		},
	})
}

func TestAccConfigRSOrganization_Settings_OperationsContacts(t *testing.T) {
	acc.SkipTestForCI(t) // affects the org

	var (
		orgOwnerID     = os.Getenv("MONGODB_ATLAS_ORG_OWNER_ID")
		name           = acc.RandomName()
		description    = "test Key for Acceptance tests"
		roleName       = "ORG_OWNER"
		alertsDisabled = withOperationsContacts(defaultSettings, new(false))
		scalarOnly     = withOperationsContact(alertsDisabled, "test@mongodb.com")
		oneContact     = withOperationsContacts(defaultSettings, new(true), "test@mongodb.com")
		twoContacts    = withOperationsContacts(defaultSettings, new(true), "test@mongodb.com", "test2@mongodb.com")
		alertsOnly     = withOperationsContacts(defaultSettings, new(true))
	)

	step := func(settings *admin.OrganizationSettings) resource.TestStep {
		return resource.TestStep{
			PreConfig: sleepForSettingsRateLimit,
			Config:    configWithSettings(orgOwnerID, name, description, roleName, settings),
			Check:     checkAggr(orgOwnerID, name, description, settings),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			step(alertsDisabled), // Flag set without contacts must converge.
			step(scalarOnly),
			step(oneContact), // Migrates from operations_contact to operations_contacts.
			step(twoContacts),
			step(alertsOnly), // Clearing the contacts must keep the alerts preference.
			step(twoContacts),
			{
				// Removing both attributes clears the contacts and keeps the alerts preference.
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, defaultSettings),
				Check:     checkAggr(orgOwnerID, name, description, alertsOnly),
			},
		},
	})
}

func TestAccConfigRSOrganization_Settings_Timeouts(t *testing.T) {
	acc.SkipTestForCI(t) // affects the org

	var (
		orgOwnerID  = os.Getenv("MONGODB_ATLAS_ORG_OWNER_ID")
		name        = acc.RandomName()
		description = "test Key for Acceptance tests"
		roleName    = "ORG_OWNER"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configWithSettings(orgOwnerID, name, description, roleName, withTimeouts(defaultSettings, conversion.IntPtr(3600), conversion.IntPtr(300))),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.0.absolute_session_timeout_in_seconds", "3600"),
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.0.idle_session_timeout_in_seconds", "300")),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, withTimeouts(defaultSettings, conversion.IntPtr(3600), nil)),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.0.absolute_session_timeout_in_seconds", "3600"),
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.0.idle_session_timeout_in_seconds", "0")),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, withTimeouts(defaultSettings, conversion.IntPtr(7200), conversion.IntPtr(600))),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.0.absolute_session_timeout_in_seconds", "7200"),
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.0.idle_session_timeout_in_seconds", "600")),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, defaultSettings),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.#", "0")),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, withTimeouts(defaultSettings, conversion.IntPtr(3600), nil)),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.0.absolute_session_timeout_in_seconds", "3600")),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, withTimeouts(defaultSettings, nil, nil)),
				Check: checkAggr(orgOwnerID, name, description, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "custom_session_timeouts.#", "0")),
			},
			{
				PreConfig: sleepForSettingsRateLimit,
				Config:    configWithSettings(orgOwnerID, name, description, roleName, withTimeouts(defaultSettings, nil, nil)),
				PlanOnly:  true,
			},
		},
	})
}

// sleepForSettingsRateLimit spaces out steps hitting the org settings endpoint, whose rate
// limit (5 requests/60s, per https://www.mongodb.com/docs/atlas/api/api-rate-limit/#organization-settings) is easily
// exceeded by consecutive apply steps, each of which reads and writes it multiple times.
func sleepForSettingsRateLimit() {
	time.Sleep(60 * time.Second)
}

func TestAccConfigRSOrganization_ServiceAccount(t *testing.T) {
	acc.SkipTestForCI(t) // affects the org

	var (
		orgOwnerID = os.Getenv("MONGODB_ATLAS_ORG_OWNER_ID")
		name       = acc.RandomName()
		saName     = "test-sa"
		saDesc     = "test SA for Acceptance tests"
		saRole     = "ORG_OWNER"
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configServiceAccount(orgOwnerID, name, saName, saDesc, saRole),
				Check: checkAggrSA(orgOwnerID, name, defaultSettings,
					resource.TestCheckResourceAttr(resourceName, "service_account.0.name", saName),
					resource.TestCheckResourceAttr(resourceName, "service_account.0.description", saDesc),
					resource.TestCheckResourceAttr(resourceName, "service_account.0.secret_expires_after_hours", "8760"),
				),
			},
		},
	})
}

func TestAccConfigRSOrganizationCreate_Errors(t *testing.T) {
	var (
		roleName    = "ORG_OWNER"
		unknownUser = "65def6160f722a1507105aaa"
	)
	acc.SkipTestForCI(t) // test will fail in CI since API_KEY_MUST_BE_ASSOCIATED_WITH_PAYING_ORG is returned
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config:      configBasic(unknownUser, acc.RandomName(), "should fail since user is not found", roleName, false, nil),
				ExpectError: regexp.MustCompile(`USER_NOT_FOUND`),
			},
		},
	})
}

func TestAccConfigDSOrganization_noAccessShouldFail(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config:      configWithPluralDS("555") + acc.ConfigOrgMemberProvider(),
				ExpectError: regexp.MustCompile("error getting organizations information:"),
			},
		},
	})
}

func TestAccConfigDSOrganization_basic(t *testing.T) {
	acc.SkipInUnitTest(t)
	orgID := os.Getenv("MONGODB_ATLAS_ORG_ID")
	const (
		operationsContact  = "test@mongodb.com"
		operationsContacts = "test-list@mongodb.com"
	)

	t.Cleanup(func() {
		settings := &admin.OrganizationSettings{}
		settings.SetOperationsContactNil()
		settings.SetOperationsContactsNil()
		settings.SetOperationsContactAlertsEnabledNil()
		_, _, _ = acc.ConnV2().OrganizationsAPI.UpdateOrgSettings(context.Background(), orgID, settings).Execute()
	})

	// Serial test: the second step mutates the operations contact settings on the shared
	// test org via a direct SDK call. The value is set via the SDK rather than through the
	// resource because a paying org's key can't read an org it just created.
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config: configWithPluralDS(orgID),
				Check: checkAggrDS(resource.TestCheckResourceAttr(datasourceName, "gen_ai_features_enabled", "true"),
					resource.TestCheckResourceAttrSet(datasourceName, "users.#"),
					resource.TestCheckResourceAttrSet(datasourceName, "users.0.id")),
				ConfigStateChecks: []statecheck.StateCheck{
					// The plural data source is unfiltered; find the test org by id instead of assuming results.0.
					acc.PluralResultCheck(pluralDSName, "id", knownvalue.StringExact(orgID), map[string]knownvalue.Check{
						"gen_ai_features_enabled": knownvalue.Bool(true),
					}),
				},
			},
			{
				PreConfig: func() {
					sleepForSettingsRateLimit()
					setOrgOperationsContacts(t, orgID, operationsContact, operationsContacts)
				},
				Config: configWithPluralDS(orgID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(datasourceName, "operations_contact", operationsContact),
					resource.TestCheckResourceAttr(datasourceName, "operations_contacts.#", "1"),
					resource.TestCheckTypeSetElemAttr(datasourceName, "operations_contacts.*", operationsContacts),
					resource.TestCheckResourceAttr(datasourceName, "operations_contact_alerts_enabled", "true"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					acc.PluralResultCheck(pluralDSName, "id", knownvalue.StringExact(orgID), map[string]knownvalue.Check{
						"operations_contact":                knownvalue.StringExact(operationsContact),
						"operations_contacts":               knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact(operationsContacts)}),
						"operations_contact_alerts_enabled": knownvalue.Bool(true),
					}),
				},
			},
		},
	})
}

func setOrgOperationsContacts(t *testing.T, orgID, contact string, contacts ...string) {
	t.Helper()
	_, _, err := acc.ConnV2().OrganizationsAPI.UpdateOrgSettings(context.Background(), orgID, &admin.OrganizationSettings{
		OperationsContact:              &contact,
		OperationsContacts:             &contacts,
		OperationsContactAlertsEnabled: new(true),
	}).Execute()
	if err != nil {
		t.Fatalf("PreConfig: error setting operations contacts for org %s: %s", orgID, err)
	}
}

func TestAccConfigDSOrganization_users(t *testing.T) {
	var (
		orgID = os.Getenv("MONGODB_ATLAS_ORG_ID")
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config: configWithPluralDS(orgID),
				Check: checkAggrDS(
					resource.TestCheckResourceAttrWith(datasourceName, "users.#", acc.IntGreatThan(0)),
					resource.TestCheckResourceAttrSet(datasourceName, "users.0.id"),
					resource.TestCheckResourceAttrSet(datasourceName, "users.0.roles.0.org_roles.#"),
					resource.TestCheckResourceAttrSet(datasourceName, "users.0.roles.0.project_role_assignments.#"),
					resource.TestCheckResourceAttrWith(datasourceName, "users.0.username", acc.IsUsername()),
					resource.TestCheckResourceAttrWith(datasourceName, "users.0.last_auth", acc.IsTimestamp()),
					resource.TestCheckResourceAttrWith(datasourceName, "users.0.created_at", acc.IsTimestamp()),

					resource.TestCheckResourceAttrWith(pluralDSName, "results.0.users.#", acc.IntGreatThan(0)),
					resource.TestCheckResourceAttrSet(pluralDSName, "results.0.users.0.id"),
					resource.TestCheckResourceAttrSet(pluralDSName, "results.0.users.0.roles.0.org_roles.#"),
					resource.TestCheckResourceAttrSet(pluralDSName, "results.0.users.0.roles.0.project_role_assignments.#"),
					resource.TestCheckResourceAttrWith(pluralDSName, "results.0.users.0.username", acc.IsUsername()),
					resource.TestCheckResourceAttrWith(pluralDSName, "results.0.users.0.last_auth", acc.IsTimestamp()),
				),
			},
		},
	})
}

func TestAccConfigDSOrganizations_withPagination(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config: configWithPagination(1, 5),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(pluralDSName, "results.#"),
				),
			},
		},
	})
}

func TestAccConfigRSOrganization_import(t *testing.T) {
	acc.SkipInUnitTest(t) // needed so OrganizationsAPI is not called in unit tests
	orgID := os.Getenv("MONGODB_ATLAS_ORG_ID")
	resp, _, _ := acc.ConnV2().OrganizationsAPI.GetOrg(t.Context(), orgID).Execute()
	orgName := resp.GetName()
	require.NotEmpty(t, orgName)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		Steps: []resource.TestStep{
			{
				Config: configImportSet(orgID, orgName), // Use import so a new organization is not created, the resource must exist in a step before import state is verified.
			},
			{
				ResourceName:                         resourceName,
				ImportStateId:                        orgID,
				ImportState:                          true, // Do the import check.
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "org_id",
			},
			{
				// Use removed block so the organization is not deleted.
				// Even if something goes wrong, the organization wouldn't be deleted if it has some projects, it would return ORG_NOT_EMPTY error.
				Config: acc.ConfigRemove(resourceName),
			},
		},
	})
}

func configWithPluralDS(orgID string) string {
	cfg := fmt.Sprintf(`
		
		data "mongodbatlas_organization" "test" {
			org_id = %[1]q
		}
	`, orgID)
	return fmt.Sprintf(`	
		data "mongodbatlas_organizations" "test" {
		}

		%s
	`, cfg)
}

func configWithPagination(pageNum, itemPage int) string {
	return fmt.Sprintf(`
		data "mongodbatlas_organizations" "test" {
			page_num = %d
			items_per_page = %d
		}
	`, pageNum, itemPage)
}

func configImportSet(orgID, orgName string) string {
	return fmt.Sprintf(`
		import {
			id = %[1]q
			to = mongodbatlas_organization.test
		}

		resource "mongodbatlas_organization" "test" {
			name = %[2]q
			lifecycle {
   		 prevent_destroy = true
  		}
		}
	`, orgID, orgName)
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
		conn, err := getTestClientWithNewOrgCreds(rs)
		if err != nil {
			return err
		}

		orgs, _, err := conn.OrganizationsAPI.ListOrgs(context.Background()).Execute()
		if err == nil {
			for _, val := range orgs.GetResults() {
				if val.GetId() == ids["org_id"] {
					return nil
				}
			}
			return fmt.Errorf("Organization (%s) doesn't exist", ids["org_id"])
		}

		return nil
	}
}

func checkDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "mongodbatlas_organization" {
			continue
		}

		ids := conversion.DecodeStateID(rs.Primary.ID)
		conn, err := getTestClientWithNewOrgCreds(rs)
		if err != nil {
			return err
		}

		orgs, _, err := conn.OrganizationsAPI.ListOrgs(context.Background()).Execute()
		if err == nil {
			for _, val := range orgs.GetResults() {
				if val.GetId() == ids["org_id"] {
					return fmt.Errorf("Organization (%s) still exists", ids["org_id"])
				}
			}
			return nil
		}
	}

	return nil
}

func configBasic(orgOwnerID, name, description, roleNames string, useSkipDefaultAlertSettings bool, skipDefaultAlertSettings *bool) string {
	skipDefaultAlertSettingsStr := ""

	if useSkipDefaultAlertSettings && skipDefaultAlertSettings != nil {
		skipDefaultAlertSettingsStr = fmt.Sprintf("skip_default_alerts_settings = %t", *skipDefaultAlertSettings)
	}

	return fmt.Sprintf(`
	  resource "mongodbatlas_organization" "test" {
		org_owner_id = %q
		name = %q
		description = %q
		role_names = [%q]
		
		%s
	  }
	`, orgOwnerID, name, description, roleNames, skipDefaultAlertSettingsStr)
}

func configServiceAccount(orgOwnerID, name, saName, saDesc, saRole string) string {
	return fmt.Sprintf(`
	  resource "mongodbatlas_organization" "test" {
		org_owner_id = %q
		name = %q
		service_account {
			name = %q
			description = %q
			roles = [%q]
			secret_expires_after_hours = 8760
		}
	  }
	`, orgOwnerID, name, saName, saDesc, saRole)
}

func configWithSettings(orgOwnerID, name, description, roleNames string, settingsConfig *admin.OrganizationSettings) string {
	settingsStr := getSettingsConfig(settingsConfig)

	return fmt.Sprintf(`
	  resource "mongodbatlas_organization" "test" {
		org_owner_id = %q
		name = %q
		description = %q
		role_names = [%q]
		%s
	  }
	`, orgOwnerID, name, description, roleNames, settingsStr)
}

// withOperationsContact copies settings with a different operations contact, so a test step
// only changes that attribute.
// withOperationsContact returns settings with a different operations contact, so a test step only
// changes that attribute. It takes the address of the parameter directly rather than
// conversion.StringPtr, because StringPtr("") returns nil and would drop the attribute from the
// emitted HCL, silently turning an intended empty string into "field absent".
func withOperationsContact(settings *admin.OrganizationSettings, operationsContact string) *admin.OrganizationSettings {
	updated := *settings
	updated.OperationsContact = &operationsContact
	return &updated
}

// withOperationsContacts returns settings with different operations contacts and alerts preference.
func withOperationsContacts(settings *admin.OrganizationSettings, alertsEnabled *bool, contacts ...string) *admin.OrganizationSettings {
	updated := *settings
	updated.OperationsContactAlertsEnabled = alertsEnabled
	updated.OperationsContacts = nil
	if len(contacts) > 0 {
		updated.OperationsContacts = &contacts
	}
	return &updated
}

// withTimeouts returns settings with the custom session timeouts block replaced, so a test step
// only changes those two attributes.
func withTimeouts(settings *admin.OrganizationSettings, absolute, idle *int) *admin.OrganizationSettings {
	updated := *settings
	updated.CustomSessionTimeouts = &admin.CustomSessionTimeouts{
		AbsoluteSessionTimeoutInSeconds: absolute,
		IdleSessionTimeoutInSeconds:     idle,
	}
	return &updated
}

func getSettingsConfig(settings *admin.OrganizationSettings) string {
	var configs []string

	if settings.ApiAccessListRequired != nil {
		configs = append(configs, fmt.Sprintf("api_access_list_required = %t", *settings.ApiAccessListRequired))
	}
	if settings.MultiFactorAuthRequired != nil {
		configs = append(configs, fmt.Sprintf("multi_factor_auth_required = %t", *settings.MultiFactorAuthRequired))
	}
	if settings.RestrictEmployeeAccess != nil {
		configs = append(configs, fmt.Sprintf("restrict_employee_access = %t", *settings.RestrictEmployeeAccess))
	}
	if settings.GenAIFeaturesEnabled != nil {
		configs = append(configs, fmt.Sprintf("gen_ai_features_enabled = %t", *settings.GenAIFeaturesEnabled))
	}
	if settings.SecurityContact != nil {
		configs = append(configs, fmt.Sprintf("security_contact = %q", *settings.SecurityContact))
	}
	if settings.OperationsContact != nil {
		configs = append(configs, fmt.Sprintf("operations_contact = %q", *settings.OperationsContact))
	}
	if settings.OperationsContacts != nil {
		configs = append(configs, fmt.Sprintf("operations_contacts = [%s]", acc.JoinQuotedStrings(*settings.OperationsContacts)))
	}
	if settings.OperationsContactAlertsEnabled != nil {
		configs = append(configs, fmt.Sprintf("operations_contact_alerts_enabled = %t", *settings.OperationsContactAlertsEnabled))
	}
	if settings.CustomSessionTimeouts != nil {
		var fields []string
		if settings.CustomSessionTimeouts.AbsoluteSessionTimeoutInSeconds != nil {
			fields = append(fields, fmt.Sprintf("absolute_session_timeout_in_seconds = %d", *settings.CustomSessionTimeouts.AbsoluteSessionTimeoutInSeconds))
		}
		if settings.CustomSessionTimeouts.IdleSessionTimeoutInSeconds != nil {
			fields = append(fields, fmt.Sprintf("idle_session_timeout_in_seconds = %d", *settings.CustomSessionTimeouts.IdleSessionTimeoutInSeconds))
		}
		block := "custom_session_timeouts {\n"
		if len(fields) > 0 {
			block += "\t" + strings.Join(fields, "\n\t") + "\n"
		}
		block += "}"
		configs = append(configs, block)
	}

	return strings.Join(configs, "\n")
}

// getTestClientWithNewOrgCreds creates a new Atlas client with credentials for the newly created organization which
// is required to call relevant API methods for the new organization, for example ListOrganizations requires that the requesting API
// key must have the Organization Member role. So we cannot invoke API methods on the new organization with credentials configured in the provider.
// It tries PAK credentials first, then SA credentials.
func getTestClientWithNewOrgCreds(rs *terraform.ResourceState) (*admin.APIClient, error) {
	publicKey := rs.Primary.Attributes["public_key"]
	privateKey := rs.Primary.Attributes["private_key"]
	if publicKey != "" && privateKey != "" {
		c := &config.Credentials{
			PublicKey:  publicKey,
			PrivateKey: privateKey,
			BaseURL:    acc.MongoDBClient.BaseURL,
		}
		client, err := config.NewClient(c, acc.MongoDBClient.TerraformVersion)
		if err != nil {
			return nil, fmt.Errorf("error creating client with PAK credentials: %s", err)
		}
		return client.AtlasV2, nil
	}

	clientID := rs.Primary.Attributes["service_account.0.client_id"]
	clientSecret := rs.Primary.Attributes["service_account.0.secrets.0.secret"]
	if clientID != "" && clientSecret != "" {
		c := &config.Credentials{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			BaseURL:      acc.MongoDBClient.BaseURL,
		}
		client, err := config.NewClient(c, acc.MongoDBClient.TerraformVersion)
		if err != nil {
			return nil, fmt.Errorf("error creating client with SA credentials: %s", err)
		}
		return client.AtlasV2, nil
	}

	return nil, fmt.Errorf("no credentials available (neither PAK nor SA)")
}

func TestValidateAPIKeyIsOrgOwner(t *testing.T) {
	tests := []struct {
		name    string
		roles   []string
		wantErr bool
	}{
		{
			name:    "Contains OrgOwner",
			roles:   []string{"ORG_MEMBER", "ORG_OWNER", "ORG_READ_ONLY"},
			wantErr: false,
		},
		{
			name:    "Does Not Contain OrgOwner",
			roles:   []string{"ORG_MEMBER", "READ_ONLY"},
			wantErr: true,
		},
		{
			name:    "Empty Roles",
			roles:   []string{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := organization.ValidateAPIKeyIsOrgOwner(tt.roles)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateAPIKeyIsOrgOwner() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewOrganizationSettings_OperationsContacts(t *testing.T) {
	tests := map[string]struct {
		state   map[string]cty.Value
		config  map[string]cty.Value
		want    map[string]any // Expected operations contact keys in the PATCH body, nil is an explicit null.
		ignored []string       // Attributes whose diff entries are dropped, simulating lifecycle.ignore_changes.
	}{
		"never set": {
			want: map[string]any{},
		},
		"contacts set": {
			config: map[string]cty.Value{"operations_contacts": ctySet("a@mongodb.com")},
			want:   map[string]any{"operationsContacts": []any{"a@mongodb.com"}},
		},
		"contacts removed": {
			state: map[string]cty.Value{"operations_contacts": ctySet("a@mongodb.com")},
			want:  map[string]any{"operationsContacts": nil},
		},
		"contacts unknown": {
			state:  map[string]cty.Value{"operations_contacts": ctySet("a@mongodb.com")},
			config: map[string]cty.Value{"operations_contacts": cty.UnknownVal(cty.Set(cty.String))},
			want:   map[string]any{},
		},
		"moved from operations_contact": {
			state:  map[string]cty.Value{"operations_contact": cty.StringVal("a@mongodb.com")},
			config: map[string]cty.Value{"operations_contacts": ctySet("a@mongodb.com")},
			want:   map[string]any{"operationsContact": nil, "operationsContacts": []any{"a@mongodb.com"}},
		},
		"alerts enabled": {
			config: map[string]cty.Value{"operations_contact_alerts_enabled": cty.True},
			want:   map[string]any{"operationsContactAlertsEnabled": true},
		},
		"alerts disabled": {
			state:  map[string]cty.Value{"operations_contact_alerts_enabled": cty.True},
			config: map[string]cty.Value{"operations_contact_alerts_enabled": cty.False},
			want:   map[string]any{"operationsContactAlertsEnabled": false},
		},
		"alerts omitted keeps the server value": {
			state: map[string]cty.Value{"operations_contact_alerts_enabled": cty.True},
			want:  map[string]any{},
		},
		"alerts ignored keeps the server value": {
			state:   map[string]cty.Value{"operations_contact_alerts_enabled": cty.True},
			config:  map[string]cty.Value{"operations_contact_alerts_enabled": cty.False},
			ignored: []string{"operations_contact_alerts_enabled"},
			want:    map[string]any{"operationsContactAlertsEnabled": true},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			body, err := json.Marshal(organization.NewOrganizationSettingsForTest(resourceData(t, tc.state, tc.config, tc.ignored...)))
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, json.Unmarshal(body, &got))
			maps.DeleteFunc(got, func(key string, _ any) bool { return !strings.HasPrefix(key, "operationsContact") })
			require.Equal(t, tc.want, got)
		})
	}
}

func TestOrganizationSchema_OperationsContactsEmpty(t *testing.T) {
	diags := organization.Resource().Validate(terraformsdk.NewResourceConfigRaw(map[string]any{
		"name":                "org",
		"operations_contacts": []any{},
	}))
	require.Len(t, diags, 1)
	require.Contains(t, diags[0].Summary+diags[0].Detail, "operations_contacts")
}

func ctySet(values ...string) cty.Value {
	elems := make([]cty.Value, len(values))
	for i, v := range values {
		elems[i] = cty.StringVal(v)
	}
	return cty.SetVal(elems)
}

// resourceData builds the ResourceData an apply receives when moving from state to config, raw config
// included. Ignored keys simulate lifecycle.ignore_changes: their diff entries are dropped, so Get and
// HasChange fall back to the state value while raw config still shows the HCL value.
func resourceData(t *testing.T, stateValues, configValues map[string]cty.Value, ignored ...string) *schema.ResourceData {
	t.Helper()
	res := organization.Resource()
	ty := res.CoreConfigSchema().ImpliedType()
	object := func(values map[string]cty.Value) cty.Value {
		attrs := map[string]cty.Value{}
		for name, attrType := range ty.AttributeTypes() {
			attrs[name] = cty.NullVal(attrType)
		}
		attrs["id"] = cty.StringVal("id") // Without an ID the SDK drops the whole state.
		attrs["name"] = cty.StringVal("org")
		maps.Copy(attrs, values)
		return cty.ObjectVal(attrs)
	}
	instanceState, err := res.ShimInstanceStateFromValue(object(stateValues))
	require.NoError(t, err)
	rawConfig := object(configValues)
	diff, err := res.SimpleDiff(t.Context(), instanceState, terraformsdk.NewResourceConfigShimmed(rawConfig, res.CoreConfigSchema()), nil)
	require.NoError(t, err)
	if diff == nil {
		diff = terraformsdk.NewInstanceDiff()
	}
	for _, k := range ignored {
		delete(diff.Attributes, k)
	}
	diff.RawConfig = rawConfig
	d, err := schema.InternalMap(res.Schema).Data(instanceState, diff)
	require.NoError(t, err)
	return d
}

func checkAggr(orgOwnerID, name, description string, settings *admin.OrganizationSettings, extra ...resource.TestCheckFunc) resource.TestCheckFunc {
	attributes := map[string]string{
		"name":                              name,
		"org_owner_id":                      orgOwnerID,
		"description":                       description,
		"api_access_list_required":          strconv.FormatBool(settings.GetApiAccessListRequired()),
		"multi_factor_auth_required":        strconv.FormatBool(settings.GetMultiFactorAuthRequired()),
		"restrict_employee_access":          strconv.FormatBool(settings.GetRestrictEmployeeAccess()),
		"gen_ai_features_enabled":           strconv.FormatBool(settings.GetGenAIFeaturesEnabled()),
		"security_contact":                  settings.GetSecurityContact(),
		"operations_contact":                settings.GetOperationsContact(),
		"operations_contacts.#":             strconv.Itoa(len(settings.GetOperationsContacts())),
		"operations_contact_alerts_enabled": strconv.FormatBool(settings.GetOperationsContactAlertsEnabled()),
	}
	checks := []resource.TestCheckFunc{
		checkExists(resourceName),
	}
	checks = acc.AddAttrChecks(resourceName, checks, attributes)
	checks = acc.AddAttrSetChecks(resourceName, checks, "role_names.#", "public_key", "private_key")
	for _, contact := range settings.GetOperationsContacts() {
		checks = append(checks, resource.TestCheckTypeSetElemAttr(resourceName, "operations_contacts.*", contact))
	}
	checks = append(checks, extra...)
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func checkAggrSA(orgOwnerID, name string, settings *admin.OrganizationSettings, extra ...resource.TestCheckFunc) resource.TestCheckFunc {
	attributes := map[string]string{
		"name":                              name,
		"org_owner_id":                      orgOwnerID,
		"api_access_list_required":          strconv.FormatBool(settings.GetApiAccessListRequired()),
		"multi_factor_auth_required":        strconv.FormatBool(settings.GetMultiFactorAuthRequired()),
		"restrict_employee_access":          strconv.FormatBool(settings.GetRestrictEmployeeAccess()),
		"gen_ai_features_enabled":           strconv.FormatBool(settings.GetGenAIFeaturesEnabled()),
		"security_contact":                  settings.GetSecurityContact(),
		"operations_contact":                settings.GetOperationsContact(),
		"operations_contacts.#":             strconv.Itoa(len(settings.GetOperationsContacts())),
		"operations_contact_alerts_enabled": strconv.FormatBool(settings.GetOperationsContactAlertsEnabled()),
	}
	checks := []resource.TestCheckFunc{
		checkExists(resourceName),
	}
	checks = acc.AddAttrChecks(resourceName, checks, attributes)
	checks = acc.AddAttrSetChecks(resourceName, checks,
		"service_account.0.client_id", "service_account.0.created_at",
		"service_account.0.secrets.0.secret", "service_account.0.secrets.0.created_at",
		"service_account.0.secrets.0.expires_at", "service_account.0.secrets.0.secret_id")
	checks = append(checks, extra...)
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func checkAggrDS(extra ...resource.TestCheckFunc) resource.TestCheckFunc {
	var checks []resource.TestCheckFunc

	singularKeys := []string{
		"name",
		"id",
		"restrict_employee_access",
		"multi_factor_auth_required",
		"api_access_list_required",
		"skip_default_alerts_settings",
		"custom_session_timeouts.#",
	}
	checks = acc.AddAttrSetChecks(datasourceName, checks, singularKeys...)

	pluralKeys := getPluralDSAttrKeys(singularKeys)
	checks = acc.AddAttrSetChecks(pluralDSName, checks, pluralKeys...)

	checks = append(checks, extra...)
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func getPluralDSAttrKeys(singularKeys []string) []string {
	pluralKeys := []string{"results.#"}
	for _, key := range singularKeys {
		pluralKeys = append(pluralKeys, "results.0."+key)
	}
	return pluralKeys
}
