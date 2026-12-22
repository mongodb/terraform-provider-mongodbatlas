package streaminboundvpcpeeringconnection_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
	"go.mongodb.org/atlas-sdk/v20250312029/mockadmin"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/streaminboundvpcpeeringconnection"
)

// testPollInterval keeps the pollers fast in unit tests: the first refresh is
// immediate and subsequent ones wait this interval.
const testPollInterval = 10 * time.Millisecond

func paginated(connections ...admin.VPCPeeringConnection) *admin.PaginatedApiStreamsVPCPeeringConnection {
	resp := admin.NewPaginatedApiStreamsVPCPeeringConnection(connections)
	resp.SetTotalCount(len(connections))
	return resp
}

func expectList(m *mockadmin.StreamsAPI, responses ...*admin.PaginatedApiStreamsVPCPeeringConnection) {
	m.EXPECT().ListVpcPeeringConnectionsWithParams(mock.Anything, mock.Anything).
		Return(admin.ListVpcPeeringConnectionsApiRequest{ApiService: m}).Times(len(responses))
	for _, resp := range responses {
		m.EXPECT().ListVpcPeeringConnectionsExecute(mock.Anything).Once().Return(resp, nil, nil)
	}
}

// expectListAlways allows any number of list calls that always return resp, for tests
// that poll until a timeout.
func expectListAlways(m *mockadmin.StreamsAPI, resp *admin.PaginatedApiStreamsVPCPeeringConnection) {
	m.EXPECT().ListVpcPeeringConnectionsWithParams(mock.Anything, mock.Anything).
		RunAndReturn(func(context.Context, *admin.ListVpcPeeringConnectionsApiParams) admin.ListVpcPeeringConnectionsApiRequest {
			return admin.ListVpcPeeringConnectionsApiRequest{ApiService: m}
		}).Maybe()
	m.EXPECT().ListVpcPeeringConnectionsExecute(mock.Anything).
		RunAndReturn(func(admin.ListVpcPeeringConnectionsApiRequest) (*admin.PaginatedApiStreamsVPCPeeringConnection, *http.Response, error) {
			return resp, nil, nil
		}).Maybe()
}

func TestWaitConnectionDiscovered(t *testing.T) {
	var (
		m                  = mockadmin.NewStreamsAPI(t)
		expiredConnection  = admin.VPCPeeringConnection{Name: strPtr("pcx-expired"), RequesterVpcId: strPtr(dummyRequesterVpcID), CloudStatus: strPtr("expired")}
		pendingConnection  = admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), RequesterVpcId: strPtr(dummyRequesterVpcID), CloudStatus: strPtr("pending-acceptance")}
		otherVpcConnection = admin.VPCPeeringConnection{Name: strPtr("pcx-other"), RequesterVpcId: strPtr("vpc-other"), CloudStatus: strPtr("pending-acceptance")}
	)

	// First poll: no connection from the requester VPC yet (Atlas scan has not run).
	// Second poll: an expired old request and the new request are both listed; the
	// pending-acceptance one must be preferred over the expired one.
	expectList(m,
		paginated(otherVpcConnection),
		paginated(expiredConnection, pendingConnection),
	)

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredIgnoresStaleConnections(t *testing.T) {
	var (
		m                  = mockadmin.NewStreamsAPI(t)
		expiredConnection  = admin.VPCPeeringConnection{Name: strPtr("pcx-expired"), RequesterVpcId: strPtr(dummyRequesterVpcID), CloudStatus: strPtr("expired")}
		rejectedConnection = admin.VPCPeeringConnection{Name: strPtr("pcx-rejected"), RequesterVpcId: strPtr(dummyRequesterVpcID), CloudStatus: strPtr("rejected")}
		pendingConnection  = admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), RequesterVpcId: strPtr(dummyRequesterVpcID), CloudStatus: strPtr("pending-acceptance")}
	)

	// Stale terminal connections from the same VPC must not be treated as the new
	// request: discovery only completes once the pending-acceptance request shows up,
	// even when no other connection matches.
	expectList(m,
		paginated(expiredConnection, rejectedConnection),
		paginated(expiredConnection, pendingConnection),
	)

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredActiveFallback(t *testing.T) {
	var (
		m               = mockadmin.NewStreamsAPI(t)
		activeConn      = admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), RequesterVpcId: strPtr(dummyRequesterVpcID), CloudStatus: strPtr("active")}
		expiredPrevious = admin.VPCPeeringConnection{Name: strPtr("pcx-expired"), RequesterVpcId: strPtr(dummyRequesterVpcID), CloudStatus: strPtr("expired")}
	)

	// A previous run accepted the connection but did not record the state: the active
	// connection counts as discovered so Create is idempotent, and an expired one from
	// the same VPC does not win.
	expectList(m, paginated(expiredPrevious, activeConn))

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredAccepterFilter(t *testing.T) {
	var (
		m                   = mockadmin.NewStreamsAPI(t)
		usEastAccepterVpcID = "vpc-atlas-us-east-1"
		euWestAccepterVpcID = "vpc-atlas-eu-west-1"
		usEastConnection    = admin.VPCPeeringConnection{Name: strPtr("pcx-us-east"), RequesterVpcId: strPtr(dummyRequesterVpcID), AccepterVpcId: strPtr(usEastAccepterVpcID), CloudStatus: strPtr("active")}
		euWestPendingConn   = admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), RequesterVpcId: strPtr(dummyRequesterVpcID), AccepterVpcId: strPtr(euWestAccepterVpcID), CloudStatus: strPtr("pending-acceptance")}
	)

	// The requester VPC is already active with one Atlas region and sent a new request to
	// another: with the accepter VPC filter set, the active connection must not be adopted
	// as the new request (that would skip its acceptance and delete the wrong connection on
	// destroy).
	expectList(m, paginated(usEastConnection), paginated(usEastConnection, euWestPendingConn))

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, euWestAccepterVpcID, time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredAccepterFilterSkipsOtherAccepters(t *testing.T) {
	var (
		m                   = mockadmin.NewStreamsAPI(t)
		usEastAccepterVpcID = "vpc-atlas-us-east-1"
		euWestAccepterVpcID = "vpc-atlas-eu-west-1"
		usEastPendingConn   = admin.VPCPeeringConnection{Name: strPtr("pcx-us-east"), RequesterVpcId: strPtr(dummyRequesterVpcID), AccepterVpcId: strPtr(usEastAccepterVpcID), CloudStatus: strPtr("pending-acceptance")}
	)

	// A pending request for a different accepter VPC must not count as discovered: only the
	// request toward the configured accepter VPC ends the wait.
	expectListAlways(m, paginated(usEastPendingConn))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, euWestAccepterVpcID, 300*time.Millisecond, testPollInterval)
	require.Error(t, err)
}

func TestWaitConnectionDiscoveredTimeout(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	expectListAlways(m, paginated())

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", 300*time.Millisecond, testPollInterval)
	require.Error(t, err)
}

func TestWaitConnectionActive(t *testing.T) {
	var (
		m                 = mockadmin.NewStreamsAPI(t)
		pendingConnection = admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), CloudStatus: strPtr("pending-acceptance"), LocalStatus: strPtr("REQUEST_ACCEPT")}
		activeConnection  = admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), CloudStatus: strPtr("active"), LocalStatus: strPtr("ACTIVE")}
	)

	expectList(m, paginated(pendingConnection), paginated(activeConnection))

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionActive(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, streaminboundvpcpeeringconnection.CloudStatusActive, conn.GetCloudStatus())
}

func TestWaitConnectionActiveTerminalState(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	expiredConnection := admin.VPCPeeringConnection{
		Name:           strPtr(dummyConnectionID),
		CloudStatus:    strPtr("expired"),
		LocalStatus:    strPtr("REQUEST_ACCEPT"),
		StatusMessage:  strPtr("the request expired before it was accepted"),
		ExpirationTime: timePtr(time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)),
	}
	expectList(m, paginated(expiredConnection))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionActive(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), dummyConnectionID)
	assert.Contains(t, err.Error(), "expired")
	assert.Contains(t, err.Error(), "the request expired before it was accepted")
	assert.Contains(t, err.Error(), "2027-01-02T03:04:05Z")
}

func TestWaitConnectionActiveLocalStatusFailed(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	// The Atlas-side acceptance failed after exhausting its retries: the wait must end
	// immediately with the API's status message instead of polling until the timeout.
	failedConnection := admin.VPCPeeringConnection{
		Name:          strPtr(dummyConnectionID),
		CloudStatus:   strPtr(streaminboundvpcpeeringconnection.CloudStatusPendingAcceptance),
		LocalStatus:   strPtr(streaminboundvpcpeeringconnection.LocalStatusUpdateFailed),
		StatusMessage: strPtr("acceptance failed: route table update error"),
	}
	expectList(m, paginated(failedConnection))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionActive(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), streaminboundvpcpeeringconnection.LocalStatusUpdateFailed)
	assert.Contains(t, err.Error(), "acceptance failed: route table update error")
}

func TestWaitConnectionActiveDisappeared(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	expectList(m, paginated())

	_, err := streaminboundvpcpeeringconnection.WaitConnectionActive(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found while waiting for it to become active")
}

func TestWaitConnectionDeleted(t *testing.T) {
	var (
		m             = mockadmin.NewStreamsAPI(t)
		deletingState = admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), CloudStatus: strPtr("deleted")}
	)

	// The record is removed asynchronously: the first poll still lists it (with a
	// deleted cloud status), the second one no longer does.
	expectList(m, paginated(deletingState), paginated())

	err := streaminboundvpcpeeringconnection.WaitConnectionDeleted(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, time.Minute, testPollInterval)
	assert.NoError(t, err)
}

func TestWaitConnectionDeletedTimeout(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	persistentConnection := admin.VPCPeeringConnection{Name: strPtr(dummyConnectionID), CloudStatus: strPtr("deleted")}

	// The connection never disappears from the list: the wait must end with the timeout error.
	expectListAlways(m, paginated(persistentConnection))

	err := streaminboundvpcpeeringconnection.WaitConnectionDeleted(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, 300*time.Millisecond, testPollInterval)
	require.Error(t, err)
}
