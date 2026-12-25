package eventtrigger_test

import (
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/mig"
)

// migResourceName is the resource name used in all event trigger test configurations.
const migResourceName = "mongodbatlas_event_trigger.test"

// The migration tests import with the local provider and compare with the state written by the last released version,
// as well as checking for an empty plan. Like the acceptance tests, they need a project configured for triggers.

func TestMigEventTrigger_basic(t *testing.T) {
	mig.CreateAndRunTestWithImportVerify(t, basicTestCase(t), migResourceName, importStateIDFunc(migResourceName))
}

func TestMigEventTrigger_authBasic(t *testing.T) {
	mig.CreateAndRunTestWithImportVerify(t, authBasicTestCase(t), migResourceName, importStateIDFunc(migResourceName))
}

func TestMigEventTrigger_scheduleBasic(t *testing.T) {
	mig.CreateAndRunTestWithImportVerify(t, scheduleBasicTestCase(t), migResourceName, importStateIDFunc(migResourceName))
}
