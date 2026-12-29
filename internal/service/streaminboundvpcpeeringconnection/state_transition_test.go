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
		expiredConnection  = admin.VPCPeeringConnection{Name: new("pcx-expired"), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("expired")}
		pendingConnection  = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("pending-acceptance")}
		otherVpcConnection = admin.VPCPeeringConnection{Name: new("pcx-other"), RequesterVpcId: new("vpc-other"), CloudStatus: new("pending-acceptance")}
	)

	// First poll: no connection from the requester VPC yet (Atlas scan has not run).
	// Second poll: an expired old request and the new request are both listed; the
	// pending-acceptance one must be preferred over the expired one.
	expectList(m,
		paginated(otherVpcConnection),
		paginated(expiredConnection, pendingConnection),
	)

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", "", time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredIgnoresStaleConnections(t *testing.T) {
	var (
		m                  = mockadmin.NewStreamsAPI(t)
		expiredConnection  = admin.VPCPeeringConnection{Name: new("pcx-expired"), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("expired")}
		rejectedConnection = admin.VPCPeeringConnection{Name: new("pcx-rejected"), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("rejected")}
		pendingConnection  = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("pending-acceptance")}
	)

	// Stale terminal connections from the same VPC must not be treated as the new
	// request: discovery only completes once the pending-acceptance request shows up,
	// even when no other connection matches.
	expectList(m,
		paginated(expiredConnection, rejectedConnection),
		paginated(expiredConnection, pendingConnection),
	)

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", "", time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

// TestWaitConnectionDiscoveredActiveFallback was removed: without a bound
// aws_peering_connection_id, an already active connection now fails closed (see
// TestWaitConnectionDiscoveredUnboundActiveFailsClosed) instead of being adopted; the
// recovery of a previously accepted request is covered by
// TestWaitConnectionDiscoveredBoundIDActiveRecovery.

func TestWaitConnectionDiscoveredAccepterFilter(t *testing.T) {
	var (
		m                   = mockadmin.NewStreamsAPI(t)
		usEastAccepterVpcID = "vpc-atlas-us-east-1"
		euWestAccepterVpcID = "vpc-atlas-eu-west-1"
		usEastConnection    = admin.VPCPeeringConnection{Name: new("pcx-us-east"), RequesterVpcId: new(dummyRequesterVpcID), AccepterVpcId: new(usEastAccepterVpcID), CloudStatus: new("active")}
		euWestPendingConn   = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new(dummyRequesterVpcID), AccepterVpcId: new(euWestAccepterVpcID), CloudStatus: new("pending-acceptance")}
	)

	// The requester VPC is already active with one Atlas region and sent a new request to
	// another: with the accepter VPC filter set, the active connection must not be adopted
	// as the new request (that would skip its acceptance and delete the wrong connection on
	// destroy).
	expectList(m, paginated(usEastConnection), paginated(usEastConnection, euWestPendingConn))

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, euWestAccepterVpcID, "", time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredAccepterFilterSkipsOtherAccepters(t *testing.T) {
	var (
		m                   = mockadmin.NewStreamsAPI(t)
		usEastAccepterVpcID = "vpc-atlas-us-east-1"
		euWestAccepterVpcID = "vpc-atlas-eu-west-1"
		usEastPendingConn   = admin.VPCPeeringConnection{Name: new("pcx-us-east"), RequesterVpcId: new(dummyRequesterVpcID), AccepterVpcId: new(usEastAccepterVpcID), CloudStatus: new("pending-acceptance")}
	)

	// A pending request for a different accepter VPC must not count as discovered: only the
	// request toward the configured accepter VPC ends the wait.
	expectListAlways(m, paginated(usEastPendingConn))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, euWestAccepterVpcID, "", 300*time.Millisecond, testPollInterval)
	require.Error(t, err)
}

func TestWaitConnectionDiscoveredTimeout(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	expectListAlways(m, paginated())

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", "", 300*time.Millisecond, testPollInterval)
	require.Error(t, err)
}

func TestWaitConnectionDiscoveredBoundID(t *testing.T) {
	var (
		m                = mockadmin.NewStreamsAPI(t)
		activeSamePair   = admin.VPCPeeringConnection{Name: new("pcx-stale"), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("active")}
		boundPendingConn = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("pending-acceptance")}
		otherPendingConn = admin.VPCPeeringConnection{Name: new("pcx-other"), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("pending-acceptance")}
	)

	// With the request bound by ID, an already active connection for the same VPC pair (a
	// stale record from an out-of-band deletion and recreation of the request) must not be
	// adopted, and other pending requests for the same VPC are ignored: only the record
	// named after the bound ID ends the wait.
	expectList(m,
		paginated(activeSamePair, otherPendingConn),
		paginated(activeSamePair, boundPendingConn),
	)

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", dummyConnectionID, time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredBoundIDActiveRecovery(t *testing.T) {
	var (
		m               = mockadmin.NewStreamsAPI(t)
		boundActiveConn = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("active")}
	)

	// A previous run accepted the bound request but did not record the state: the active
	// record for the exact bound ID counts as discovered, so Create stays idempotent.
	expectList(m, paginated(boundActiveConn))

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", dummyConnectionID, time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredBoundIDTerminal(t *testing.T) {
	var (
		m                = mockadmin.NewStreamsAPI(t)
		boundExpiredConn = admin.VPCPeeringConnection{
			Name:           new(dummyConnectionID),
			RequesterVpcId: new(dummyRequesterVpcID),
			CloudStatus:    new("expired"),
			StatusMessage:  new("the request expired before it was accepted"),
		}
	)

	// A terminal status for the bound ID ends the wait immediately: the request can never
	// be accepted again, so polling until the timeout would be pointless.
	expectList(m, paginated(boundExpiredConn))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", dummyConnectionID, time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), dummyConnectionID)
	assert.Contains(t, err.Error(), "expired")
}

func TestWaitConnectionDiscoveredBoundIDRequesterVpcMismatch(t *testing.T) {
	var (
		m                = mockadmin.NewStreamsAPI(t)
		boundPendingConn = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new("vpc-other"), CloudStatus: new("pending-acceptance")}
	)

	// The bound record exists but its requester VPC differs from the configuration: the
	// VPC pair of a peering connection is fixed, so discovery fails immediately with the
	// conflicting values instead of polling until the timeout or accepting the connection.
	expectList(m, paginated(boundPendingConn))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", dummyConnectionID, time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), dummyConnectionID)
	assert.Contains(t, err.Error(), "vpc-other")
	assert.Contains(t, err.Error(), dummyRequesterVpcID)
	assert.Contains(t, err.Error(), "was not accepted")
}

func TestWaitConnectionDiscoveredBoundIDAccepterVpcMismatch(t *testing.T) {
	var (
		m                   = mockadmin.NewStreamsAPI(t)
		usEastAccepterVpcID = "vpc-atlas-us-east-1"
		euWestAccepterVpcID = "vpc-atlas-eu-west-1"
		boundPendingConn    = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new(dummyRequesterVpcID), AccepterVpcId: new(usEastAccepterVpcID), CloudStatus: new("pending-acceptance")}
	)

	// The bound record targets a different Atlas VPC than the configured accepter_vpc_id:
	// accepting it would peer the wrong Atlas VPC and then fail apply with an inconsistent
	// result, so discovery fails immediately.
	expectList(m, paginated(boundPendingConn))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, euWestAccepterVpcID, dummyConnectionID, time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), dummyConnectionID)
	assert.Contains(t, err.Error(), usEastAccepterVpcID)
	assert.Contains(t, err.Error(), euWestAccepterVpcID)
	assert.Contains(t, err.Error(), "was not accepted")
}

func TestWaitConnectionDiscoveredBoundIDAccepterFilter(t *testing.T) {
	var (
		m                   = mockadmin.NewStreamsAPI(t)
		euWestAccepterVpcID = "vpc-atlas-eu-west-1"
		boundPendingConn    = admin.VPCPeeringConnection{Name: new(dummyConnectionID), RequesterVpcId: new(dummyRequesterVpcID), AccepterVpcId: new(euWestAccepterVpcID), CloudStatus: new("pending-acceptance")}
	)

	// A bound record matching the configured accepter VPC counts as discovered: the
	// accepter filter narrows discovery without changing the bound-ID behavior.
	expectList(m, paginated(boundPendingConn))

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, euWestAccepterVpcID, dummyConnectionID, time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredBoundIDMissingVpcData(t *testing.T) {
	var (
		m              = mockadmin.NewStreamsAPI(t)
		incompleteConn = admin.VPCPeeringConnection{Name: new(dummyConnectionID), CloudStatus: new("pending-acceptance")}
	)

	// The bound record has no VPC fields populated yet: there is nothing to validate
	// against, so the record is adopted as before. Only a populated field that differs
	// from the configuration fails fast; a later requester VPC mismatch is still caught
	// because the accept challenge pins requester_vpc_id.
	expectList(m, paginated(incompleteConn))

	conn, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "vpc-atlas-eu-west-1", dummyConnectionID, time.Minute, testPollInterval)
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.Equal(t, dummyConnectionID, conn.GetName())
}

func TestWaitConnectionDiscoveredUnboundActiveFailsClosed(t *testing.T) {
	var (
		m              = mockadmin.NewStreamsAPI(t)
		activeSamePair = admin.VPCPeeringConnection{Name: new("pcx-stale"), RequesterVpcId: new(dummyRequesterVpcID), CloudStatus: new("active")}
	)

	// Without a bound ID, an already active connection for the same VPC pair may be a stale
	// record: discovery must fail closed with actionable guidance instead of adopting it.
	expectList(m, paginated(activeSamePair))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionDiscovered(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyRequesterVpcID, "", "", time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pcx-stale")
	assert.Contains(t, err.Error(), "aws_peering_connection_id")
}

func TestWaitConnectionActive(t *testing.T) {
	var (
		m                 = mockadmin.NewStreamsAPI(t)
		pendingConnection = admin.VPCPeeringConnection{Name: new(dummyConnectionID), CloudStatus: new("pending-acceptance"), LocalStatus: new("REQUEST_ACCEPT")}
		activeConnection  = admin.VPCPeeringConnection{Name: new(dummyConnectionID), CloudStatus: new("active"), LocalStatus: new("ACTIVE")}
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
		Name:           new(dummyConnectionID),
		CloudStatus:    new("expired"),
		LocalStatus:    new("REQUEST_ACCEPT"),
		StatusMessage:  new("the request expired before it was accepted"),
		ExpirationTime: new(time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)),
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
		Name:          new(dummyConnectionID),
		CloudStatus:   new(streaminboundvpcpeeringconnection.CloudStatusPendingAcceptance),
		LocalStatus:   new(streaminboundvpcpeeringconnection.LocalStatusUpdateFailed),
		StatusMessage: new("acceptance failed: route table update error"),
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

func TestWaitConnectionActiveWithLocalFailed(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	// A connection whose cloud status is already active but whose Atlas-side processing
	// failed: success must not suppress the local failure and its status message.
	mixedConnection := admin.VPCPeeringConnection{
		Name:          new(dummyConnectionID),
		CloudStatus:   new(streaminboundvpcpeeringconnection.CloudStatusActive),
		LocalStatus:   new(streaminboundvpcpeeringconnection.LocalStatusUpdateFailed),
		StatusMessage: new("acceptance failed: route table update error"),
	}
	expectList(m, paginated(mixedConnection))

	_, err := streaminboundvpcpeeringconnection.WaitConnectionActive(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, time.Minute, testPollInterval)
	require.Error(t, err)
	assert.Contains(t, err.Error(), streaminboundvpcpeeringconnection.LocalStatusUpdateFailed)
	assert.Contains(t, err.Error(), "acceptance failed: route table update error")
}

func TestFindConnectionProjectNotFound(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	// A deleted project fails the list with a 404: the connection counts as absent, so
	// Read and Delete treat it like any other missing connection.
	notFoundErr := admin.GenericOpenAPIError{}
	notFoundErr.SetError(`{"errorCode": "RESOURCE_NOT_FOUND", "detail": "Cannot find resource"}`)

	m.EXPECT().ListVpcPeeringConnectionsWithParams(mock.Anything, mock.Anything).
		Return(admin.ListVpcPeeringConnectionsApiRequest{ApiService: m}).Once()
	m.EXPECT().ListVpcPeeringConnectionsExecute(mock.Anything).Once().
		Return(nil, &http.Response{StatusCode: http.StatusNotFound}, &notFoundErr)

	conn, err := streaminboundvpcpeeringconnection.FindConnection(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID)
	require.NoError(t, err)
	assert.Nil(t, conn)
}

func TestFindConnectionOtherErrorsPropagated(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	// List errors other than GROUP_NOT_FOUND must not be turned into an absent connection.
	forbiddenErr := admin.GenericOpenAPIError{}
	forbiddenErr.SetError(`{"errorCode": "USER_UNAUTHORIZED", "detail": "forbidden"}`)

	m.EXPECT().ListVpcPeeringConnectionsWithParams(mock.Anything, mock.Anything).
		Return(admin.ListVpcPeeringConnectionsApiRequest{ApiService: m}).Once()
	m.EXPECT().ListVpcPeeringConnectionsExecute(mock.Anything).Once().
		Return(nil, &http.Response{StatusCode: http.StatusForbidden}, &forbiddenErr)

	_, err := streaminboundvpcpeeringconnection.FindConnection(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID)
	require.Error(t, err)
}

func TestWaitConnectionDeleted(t *testing.T) {
	var (
		m             = mockadmin.NewStreamsAPI(t)
		deletingState = admin.VPCPeeringConnection{Name: new(dummyConnectionID), CloudStatus: new("deleted")}
	)

	// The record is removed asynchronously: the first poll still lists it (with a
	// deleted cloud status), the second one no longer does.
	expectList(m, paginated(deletingState), paginated())

	err := streaminboundvpcpeeringconnection.WaitConnectionDeleted(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, time.Minute, testPollInterval)
	assert.NoError(t, err)
}

func TestWaitConnectionDeletedTimeout(t *testing.T) {
	m := mockadmin.NewStreamsAPI(t)
	persistentConnection := admin.VPCPeeringConnection{Name: new(dummyConnectionID), CloudStatus: new("deleted")}

	// The connection never disappears from the list: the wait must end with the timeout error.
	expectListAlways(m, paginated(persistentConnection))

	err := streaminboundvpcpeeringconnection.WaitConnectionDeleted(t.Context(), m, dummyProjectID, dummyRequesterAccountID, dummyConnectionID, 300*time.Millisecond, testPollInterval)
	require.Error(t, err)
}
