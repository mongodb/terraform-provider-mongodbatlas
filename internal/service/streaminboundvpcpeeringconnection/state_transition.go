package streaminboundvpcpeeringconnection

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/dsschema"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

// Cloud status values reported by the API for an incoming VPC peering connection.
const (
	CloudStatusPendingAcceptance = "pending-acceptance"
	CloudStatusActive            = "active"
	CloudStatusFailed            = "failed"
	CloudStatusExpired           = "expired"
	CloudStatusRejected          = "rejected"
	CloudStatusDeleted           = "deleted"
)

// Local status values reported by the API when the Atlas-side processing of the
// connection failed, e.g. when the acceptance plan exhausted its retries.
const (
	LocalStatusScanFailed   = "SCAN_FAILED"
	LocalStatusUpdateFailed = "UPDATE_FAILED"
)

// Virtual states used by the pollers.
const (
	StateNotFound = "NOT_FOUND" // connection is absent from the list of incoming connections
	StateFound    = "FOUND"     // connection is present in the list of incoming connections
	StatePending  = "PENDING"   // connection exists but has not reached a terminal cloud status yet
)

// Poll intervals used by the resource's pollers. Discovery and deletion only progress
// with the periodic Atlas scan (about every 5 minutes), so faster polling would add API
// load without speeding anything up. Activation is confirmed quickly once Atlas
// schedules the accept move, so it polls more often to fail fast on errors.
const (
	discoveryPollInterval = 30 * time.Second
	activePollInterval    = 10 * time.Second
	deletePollInterval    = 30 * time.Second
)

// listConnections returns all incoming VPC peering connections that the given requester
// AWS account sent toward the project's Atlas VPC, iterating all pages.
func listConnections(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID string) ([]admin.VPCPeeringConnection, error) {
	return dsschema.AllPages(ctx, func(ctx context.Context, pageNum int) (dsschema.PaginateResponse[admin.VPCPeeringConnection], *http.Response, error) {
		return api.ListVpcPeeringConnectionsWithParams(ctx, &admin.ListVpcPeeringConnectionsApiParams{
			GroupId:            projectID,
			RequesterAccountId: &requesterAccountID,
		}).PageNum(pageNum).Execute()
	})
}

// FindConnection returns the incoming connection with the given name (the AWS `pcx-...`
// peering connection ID), or nil when it is absent from the list.
func FindConnection(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, connectionID string) (*admin.VPCPeeringConnection, error) {
	connections, err := listConnections(ctx, api, projectID, requesterAccountID)
	if err != nil {
		return nil, err
	}
	return findConnectionByName(connections, connectionID), nil
}

// findConnectionByName returns the connection whose name matches, or nil when absent.
func findConnectionByName(connections []admin.VPCPeeringConnection, name string) *admin.VPCPeeringConnection {
	for i := range connections {
		if conversion.SafeValue(connections[i].Name) == name {
			return &connections[i]
		}
	}
	return nil
}

// findConnectionByVpc returns the connection whose requester VPC matches and that the
// resource can act on: a pending-acceptance request (the normal case), or an already
// active one (e.g. a previous run accepted the request but did not record the state, and
// AWS blocks a second request between the same VPC pair). Older connections with
// terminal cloud statuses are ignored, so a stale record cannot be mistaken for the new
// request while the Atlas scan has not discovered it yet. When accepterVpcID is not
// empty, only connections accepted by that Atlas VPC match, so a requester VPC that peers
// with several Atlas stream processing regions cannot pick the wrong connection.
func findConnectionByVpc(connections []admin.VPCPeeringConnection, requesterVpcID, accepterVpcID string) *admin.VPCPeeringConnection {
	var activeMatch *admin.VPCPeeringConnection
	for i := range connections {
		if conversion.SafeValue(connections[i].RequesterVpcId) != requesterVpcID {
			continue
		}
		if accepterVpcID != "" && conversion.SafeValue(connections[i].AccepterVpcId) != accepterVpcID {
			continue
		}
		switch conversion.SafeValue(connections[i].CloudStatus) {
		case CloudStatusPendingAcceptance:
			return &connections[i]
		case CloudStatusActive:
			if activeMatch == nil {
				activeMatch = &connections[i]
			}
		}
	}
	return activeMatch
}

// WaitConnectionDiscovered polls the list of incoming connections until the peering
// request from the given requester VPC appears. Atlas merges discovered AWS requests
// into the list with a periodic server-side scan, so the request only shows up
// asynchronously after AWS created it. When accepterVpcID is not empty, only requests
// accepted by that Atlas VPC count as discovered.
func WaitConnectionDiscovered(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, requesterVpcID, accepterVpcID string, timeout, pollInterval time.Duration) (*admin.VPCPeeringConnection, error) {
	stateConf := &retry.StateChangeConf{
		Pending: []string{StateNotFound},
		Target:  []string{StateFound},
		Refresh: func() (any, string, error) {
			connections, err := listConnections(ctx, api, projectID, requesterAccountID)
			if err != nil {
				return nil, "", err
			}
			if conn := findConnectionByVpc(connections, requesterVpcID, accepterVpcID); conn != nil {
				return conn, StateFound, nil
			}
			// The marker result must be non-nil: retry.StateChangeConf ignores the state
			// string for nil results and instead counts "not found" ticks, failing after
			// 20 consecutive ones. Discovery can take longer than that, so absence has to
			// be expressed as a pending state.
			return struct{}{}, StateNotFound, nil
		},
		Timeout:      timeout,
		PollInterval: pollInterval,
	}
	result, err := stateConf.WaitForStateContext(ctx)
	if err != nil {
		return nil, err
	}
	conn, ok := result.(*admin.VPCPeeringConnection)
	if !ok {
		return nil, fmt.Errorf("did not obtain a valid result when waiting for the inbound VPC peering connection request to be discovered")
	}
	return conn, nil
}

// WaitConnectionActive polls the connection until its cloud status is active. Terminal
// cloud statuses and failed Atlas-side local statuses also end the wait and are reported
// as errors including the API's status message and expiration time so failures are
// debuggable.
func WaitConnectionActive(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, connectionID string, timeout, pollInterval time.Duration) (*admin.VPCPeeringConnection, error) {
	stateConf := &retry.StateChangeConf{
		Pending: []string{StatePending},
		Target: []string{
			CloudStatusActive,
			CloudStatusFailed,
			CloudStatusExpired,
			CloudStatusRejected,
			CloudStatusDeleted,
			LocalStatusScanFailed,
			LocalStatusUpdateFailed,
		},
		Refresh: func() (any, string, error) {
			conn, err := FindConnection(ctx, api, projectID, requesterAccountID, connectionID)
			if err != nil {
				return nil, "", err
			}
			if conn == nil {
				return nil, "", fmt.Errorf("inbound VPC peering connection %s (project %s) not found while waiting for it to become active", connectionID, projectID)
			}
			state, terminal := connectionState(conn)
			if terminal {
				return conn, state, nil
			}
			return conn, StatePending, nil
		},
		Timeout:      timeout,
		PollInterval: pollInterval,
	}
	result, err := stateConf.WaitForStateContext(ctx)
	if err != nil {
		return nil, err
	}
	conn, _ := result.(*admin.VPCPeeringConnection)
	if conn == nil || conversion.SafeValue(conn.CloudStatus) != CloudStatusActive {
		return nil, terminalStateError(projectID, conn)
	}
	return conn, nil
}

// connectionState maps the connection's cloud status to the state used by the pollers
// and reports whether the status is terminal. A terminal cloud status is any value other
// than active and the AWS in-progress values (pending-acceptance, provisioning, and any
// status the API has not reported yet). An Atlas-side failed local status is also
// terminal: e.g. when the acceptance plan exhausts its retries, localStatus becomes
// UPDATE_FAILED with a status message while cloudStatus stays pending-acceptance.
func connectionState(conn *admin.VPCPeeringConnection) (string, bool) {
	switch cloudStatus := conversion.SafeValue(conn.CloudStatus); cloudStatus {
	case CloudStatusActive, CloudStatusFailed, CloudStatusExpired, CloudStatusRejected, CloudStatusDeleted:
		return cloudStatus, true
	}
	switch localStatus := conversion.SafeValue(conn.LocalStatus); localStatus {
	case LocalStatusScanFailed, LocalStatusUpdateFailed:
		return localStatus, true
	}
	return StatePending, false
}

// terminalStateError describes a connection that ended the wait without becoming active.
func terminalStateError(projectID string, conn *admin.VPCPeeringConnection) error {
	if conn == nil {
		return fmt.Errorf("inbound VPC peering connection (project %s) did not become active", projectID)
	}
	expirationTime := "unknown"
	if conn.ExpirationTime != nil {
		expirationTime = conversion.TimeToString(*conn.ExpirationTime)
	}
	return fmt.Errorf("inbound VPC peering connection %s (project %s) did not become active: cloud status %q, local status %q, status message %q, expiration time %s",
		conversion.SafeValue(conn.Name), projectID,
		conversion.SafeValue(conn.CloudStatus), conversion.SafeValue(conn.LocalStatus), conversion.SafeValue(conn.StatusMessage), expirationTime)
}

// WaitConnectionDeleted polls until the connection disappears from the list of incoming
// connections. Atlas removes the record asynchronously once its scan observes the peering gone
// in AWS, so a successful DELETE response alone does not mean the connection is gone.
func WaitConnectionDeleted(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, connectionID string, timeout, pollInterval time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Pending: []string{StateFound},
		Target:  []string{}, // absence of the connection is the target: a nil refresh result completes the wait
		Refresh: func() (any, string, error) {
			conn, err := FindConnection(ctx, api, projectID, requesterAccountID, connectionID)
			if err != nil {
				return nil, "", err
			}
			if conn != nil {
				return conn, StateFound, nil
			}
			return nil, "", nil
		},
		Timeout:      timeout,
		PollInterval: pollInterval,
	}
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}
