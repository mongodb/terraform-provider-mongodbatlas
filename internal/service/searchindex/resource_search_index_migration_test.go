package searchindex_test

import (
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/mig"
)

func TestMigSearchIndex_basic(t *testing.T) {
	mig.SkipIfVersionBelow(t, "1.17.4")
	// assertStatus=false: the first step runs the latest released provider, which does not
	// populate `status` yet (fixed by CLOUDP-484570 in the current provider).
	mig.CreateAndRunTest(t, basicTestCase(t, false))
}

func TestMigSearchIndex_withVector(t *testing.T) {
	// See TestMigSearchIndex_basic for why status is not asserted.
	mig.CreateAndRunTest(t, basicVectorTestCase(t, false))
}
