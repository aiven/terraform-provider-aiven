package azureprivatelinkconnectionapproval

import (
	"context"
	"io"
	"maps"
	"net/http"
	"os"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/privatelink"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

const (
	testProject      = "test-project"
	testService      = "test-service"
	testConnectionID = "plc-one"
	testIP           = "10.0.2.4"
	testNewIP        = "10.0.2.5"
	testEndpoint     = "/subscriptions/00000000-0000-4000-8000-000000000000/resourceGroups/rg/providers/Microsoft.Network/privateEndpoints/first"
)

func TestMain(m *testing.M) {
	// Terraform runs the provider in real time. Live acceptance tests keep the delay.
	if live, _ := strconv.ParseBool(os.Getenv("TF_ACC")); !live {
		connectionRefreshDelay = 0
	}
	os.Exit(m.Run())
}

// Not parallel: it changes the package delay before the parallel tests resume.
func TestRefreshDelay(t *testing.T) {
	defer func(delay time.Duration) { connectionRefreshDelay = delay }(connectionRefreshDelay)
	connectionRefreshDelay = 10 * time.Second
	for name, write := range map[string]func(*testing.T, avngen.Client) error{
		"create": func(t *testing.T, c avngen.Client) error { return createView(t.Context(), c, createData(t, testIP)) },
		"update": func(t *testing.T, c avngen.Client) error { return updateView(t.Context(), c, updateData(t, testNewIP)) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := avngen.NewMockClient(t)
				var refreshed time.Time
				expectRefresh(client).Run(func(context.Context, string, string) { refreshed = time.Now() }).Once()
				client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).
					Run(func(context.Context, string, string) {
						require.GreaterOrEqual(t, time.Since(refreshed), 10*time.Second)
					}).
					Return(nil, avngen.Error{Status: http.StatusNotFound, Message: "Privatelink does not exist"}).Once()
				require.Error(t, write(t, client))
			})
		})
	}
}

func TestCreate(t *testing.T) {
	t.Parallel()
	t.Run("approves and activates the only connection", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client)
			// Discovery finds the connection, then approval reads it by its ID.
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			expectList(client, connection(privatelink.ConnectionStateTypeUserApproved, ""))
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testIP)
			d := createData(t, testIP)
			require.NoError(t, createView(t.Context(), client, d))
			checkConnection(t, d, testIP)
		})
	})
	t.Run("doesn't choose between several connections", func(t *testing.T) {
		// Approval can't be revoked: as in SDKv2, the service must have exactly one connection.
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, otherConnection(privatelink.ConnectionStateTypeActive, "10.0.2.9"), connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
		require.ErrorIs(t, createView(t.Context(), client, createData(t, testIP)), errMultipleConnections)
	})
	t.Run("a second endpoint prevents adopting an untracked active connection", func(t *testing.T) {
		for _, ip := range []string{testIP, ""} {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			active := connection(privatelink.ConnectionStateTypeActive, testIP)
			expectList(client, active)
			expectList(client, active, otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			require.ErrorIs(t, createView(t.Context(), client, createData(t, ip)), errMultipleConnections)
		}
	})
	t.Run("waits for the configured endpoint even if the old endpoint has the same IP", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, otherConnection(privatelink.ConnectionStateTypeActive, testIP))
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
			d := createData(t, testIP)
			require.NoError(t, d.Set("private_endpoint_id", testEndpoint))
			require.NoError(t, createView(t.Context(), client, d))
			checkConnection(t, d, testIP)
		})
	})
	t.Run("never approves a different sole endpoint", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).
				Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{otherConnection(privatelink.ConnectionStateTypePendingUserApproval, "")}, nil)
			d := createData(t, testIP)
			require.NoError(t, d.Set("private_endpoint_id", testEndpoint))
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			err := createView(ctx, client, d)
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.ErrorContains(t, err, "private_endpoint_id")
		})
	})
	t.Run("stops when another connection appears before the IP is set", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""), otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			require.ErrorIs(t, createView(t.Context(), client, createData(t, testIP)), errMultipleConnections)
		})
	})
	t.Run("missing IP prevents approval or activation", func(t *testing.T) {
		for _, state := range []privatelink.ConnectionStateType{
			privatelink.ConnectionStateTypePendingUserApproval, privatelink.ConnectionStateTypeUserApproved, privatelink.ConnectionStateTypeConnected,
		} {
			t.Run(string(state), func(t *testing.T) {
				client := avngen.NewMockClient(t)
				expectRefresh(client).Once()
				expectList(client, connection(state, ""))
				expectList(client, connection(state, ""))
				require.ErrorIs(t, createView(t.Context(), client, createData(t, "")), errIPRequired)
			})
		}
	})
	t.Run("existing connection", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			configIP   string
			connection privatelink.ServicePrivatelinkAzureConnectionListOut
			wantIP     string
			put        bool
		}{
			{"active with the same IP needs no write", testIP, connection(privatelink.ConnectionStateTypeActive, testIP), testIP, false},
			{"active keeps its IP when the configuration has none", "", connection(privatelink.ConnectionStateTypeActive, "10.0.2.9"), "10.0.2.9", false},
			{"connected gets its IP", testIP, connection(privatelink.ConnectionStateTypeConnected, ""), testIP, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					client := avngen.NewMockClient(t)
					expectRefresh(client).Once()
					expectList(client, tc.connection)
					expectList(client, tc.connection)
					if tc.put {
						expectUpdate(client, testIP)
					}
					d := createData(t, tc.configIP)
					require.NoError(t, createView(t.Context(), client, d))
					checkConnection(t, d, tc.wantIP)
				})
			})
		}
	})
	t.Run("doesn't change the IP of an active connection it didn't save", func(t *testing.T) {
		// The plan shows a create, not the IP it would replace. Another client sets the IP between the reads.
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
		expectList(client, connection(privatelink.ConnectionStateTypeActive, "10.0.2.9"))
		err := createView(t.Context(), client, createData(t, testIP))
		require.ErrorIs(t, err, errActiveConnection)
		require.NotContains(t, err.Error(), "10.0.2.9")
		require.NotContains(t, err.Error(), testConnectionID)
	})
	t.Run("an incomplete PUT response is verified by ID even if a second connection appears", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			updateCall(client, testIP).Return(&privatelink.ServicePrivatelinkAzureConnectionUpdateOut{}, nil).Once()
			expectList(client, otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""), connection(privatelink.ConnectionStateTypeActive, testIP))
			d := createData(t, testIP)
			require.NoError(t, createView(t.Context(), client, d))
			checkConnection(t, d, testIP)
		})
	})
	t.Run("a complete PUT response finishes before the next poll", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testIP)
			// The initial refresh delay has elapsed and there is no time for another poll.
			ctx, cancel := context.WithTimeout(t.Context(), connectionRefreshDelay+time.Second)
			defer cancel()
			d := createData(t, testIP)
			require.NoError(t, createView(ctx, client, d))
			checkConnection(t, d, testIP)
		})
	})
	t.Run("a pending read cannot repeat an accepted approval", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			pending := connection(privatelink.ConnectionStateTypePendingUserApproval, "")
			connected := connection(privatelink.ConnectionStateTypeConnected, "")
			expectList(client, pending)
			expectList(client, pending)
			expectApprove(client, nil)
			expectList(client, pending)
			expectList(client, connected)
			expectUpdate(client, testIP)
			d := createData(t, testIP)
			require.NoError(t, createView(t.Context(), client, d))
			checkConnection(t, d, testIP)
		})
	})
	t.Run("refreshes once a minute until the connection is listed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			start := time.Now()
			var refreshes []time.Duration
			expectRefresh(client).Run(func(context.Context, string, string) { refreshes = append(refreshes, time.Since(start)) })
			// The connection appears 155 seconds after the first poll. Approval takes another minute.
			client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(nil, nil).Times(31)
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).
				Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeUserApproved, "")}, nil).Times(12)
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testIP)
			require.NoError(t, createView(t.Context(), client, createData(t, testIP)))
			// A refresh while the approval build runs would discard its result.
			firstRetry := connectionRefreshDelay + time.Minute
			require.Equal(t, []time.Duration{0, firstRetry, firstRetry + time.Minute}, refreshes)
		})
	})
	t.Run("timeout reports the last state", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).
				Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeUserApproved, "")}, nil)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
			defer cancel()
			err := createView(ctx, client, createData(t, testIP))
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.ErrorContains(t, err, testConnectionID)
			require.ErrorContains(t, err, "user-approved")
		})
	})
	t.Run("missing parent is not pending discovery", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		errAPI := avngen.Error{Status: http.StatusNotFound, Message: "Privatelink does not exist"}
		expectRefresh(client).Once()
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(nil, errAPI).Once()
		require.ErrorIs(t, createView(t.Context(), client, createData(t, testIP)), errAPI)
	})
	t.Run("unexpected state", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection("unexpected", ""))
		expectList(client, connection("unexpected", ""))
		require.ErrorContains(t, createView(t.Context(), client, createData(t, testIP)), "unexpected state")
	})
	t.Run("rejected requests are fatal", func(t *testing.T) {
		forbidden := avngen.Error{Status: http.StatusForbidden}
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
		expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
		expectApprove(client, forbidden)
		require.ErrorIs(t, createView(t.Context(), client, createData(t, testIP)), forbidden)

		rejected := avngen.Error{Status: http.StatusBadRequest, Message: "user_ip_address 8.8.8.8 is not a private IP address"}
		client = avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
		expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
		updateCall(client, testIP).Return(nil, rejected).Once()
		require.ErrorIs(t, createView(t.Context(), client, createData(t, testIP)), rejected)
	})
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	t.Run("a first endpoint check protects writes after SDK import", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
		d := updateData(t, testNewIP)
		require.NoError(t, d.Set("private_endpoint_id", testEndpoint+"-other"))
		require.ErrorContains(t, updateView(t.Context(), client, d), "private_endpoint_id does not match")
	})
	t.Run("changes the IP of the active connection", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			// An endpoint gets another IP when it is recreated: the list is refreshed before the write.
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
			expectUpdate(client, testNewIP)
			d := updateData(t, testNewIP)
			require.NoError(t, updateView(t.Context(), client, d))
			checkConnection(t, d, testNewIP)
		})
	})
	t.Run("approves the saved pending connection", func(t *testing.T) {
		// An import can save a connection that isn't approved yet.
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testNewIP)
			d := updateData(t, testNewIP)
			require.NoError(t, updateView(t.Context(), client, d))
			checkConnection(t, d, testNewIP)
		})
	})
	t.Run("stops when the service has another connection", func(t *testing.T) {
		// The configured IP may belong to the other endpoint. SDKv2 stopped here too.
		for _, state := range []privatelink.ConnectionStateType{
			privatelink.ConnectionStateTypePendingUserApproval, privatelink.ConnectionStateTypeConnected, privatelink.ConnectionStateTypeActive,
		} {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(state, ""), otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			require.ErrorIs(t, updateView(t.Context(), client, updateData(t, testNewIP)), errMultipleConnections, state)
		}
	})
	t.Run("does not adopt another connection when the saved one disappears", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, otherConnection(privatelink.ConnectionStateTypeActive, testIP))
		err := updateView(t.Context(), client, updateData(t, testNewIP))
		require.ErrorIs(t, err, protocore.ErrNotFound)
		require.ErrorContains(t, err, testConnectionID)
		require.ErrorContains(t, err, "Verify private_endpoint_id")
	})
	t.Run("nothing to write without an IP change", func(t *testing.T) {
		// E.g., only the timeouts change, or the configuration leaves the IP to Aiven.
		for _, ip := range []string{testIP, ""} {
			require.ErrorIs(t, updateView(t.Context(), avngen.NewMockClient(t), updateData(t, ip)), protocore.ErrNoChanges)
		}
	})
}

func TestWriteVerification(t *testing.T) {
	t.Parallel()
	t.Run("a lost approval response is checked before assigning the IP", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			pending := connection(privatelink.ConnectionStateTypePendingUserApproval, "")
			expectList(client, pending)
			expectList(client, pending)
			expectApprove(client, io.ErrUnexpectedEOF)
			expectList(client, connection(privatelink.ConnectionStateTypeUserApproved, ""))
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testIP)
			d := createData(t, testIP)
			require.NoError(t, createView(t.Context(), client, d))
			checkConnection(t, d, testIP)
		})
	})
	t.Run("a failed verification preserves both the approval and read errors", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectApprove(client, io.ErrUnexpectedEOF)
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).
			Return(nil, context.DeadlineExceeded).Once()

		err := requestApproval(t.Context(), client, createData(t, testIP), testConnectionID)
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
	t.Run("a replayed PUT is confirmed by the saved ID and IP", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		old := connection(privatelink.ConnectionStateTypeActive, testIP)
		expectList(client, old)
		updateCall(client, testNewIP).Return(nil, avngen.Error{Status: http.StatusConflict, Message: "No changes to apply"}).Once()
		expectList(client, otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""), connection(privatelink.ConnectionStateTypeActive, testNewIP))
		d := updateData(t, testNewIP)
		require.NoError(t, updateView(t.Context(), client, d))
		checkConnection(t, d, testNewIP)
	})
	t.Run("an incomplete PUT response still requires the requested IP", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		current := connection(privatelink.ConnectionStateTypeActive, testIP)
		updateCall(client, testNewIP).Return(&privatelink.ServicePrivatelinkAzureConnectionUpdateOut{}, nil).Once()
		expectList(client, current)

		err := assignIP(t.Context(), client, updateData(t, testNewIP), current, testNewIP)
		require.ErrorContains(t, err, "could not confirm IP assignment")
	})
	t.Run("the same IP on another connection cannot confirm a lost PUT", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		old := connection(privatelink.ConnectionStateTypeActive, testIP)
		expectList(client, old)
		updateCall(client, testNewIP).Return(nil, io.ErrUnexpectedEOF).Once()
		other := otherConnection(privatelink.ConnectionStateTypeActive, testNewIP)
		expectList(client, old, other)
		require.ErrorIs(t, updateView(t.Context(), client, updateData(t, testNewIP)), io.ErrUnexpectedEOF)
	})
	t.Run("a deleting parent is a definitive failure", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
		deleting := avngen.Error{Status: http.StatusConflict, Message: "Privatelink state is deleting"}
		updateCall(client, testNewIP).Return(nil, deleting).Once()
		require.ErrorIs(t, updateView(t.Context(), client, updateData(t, testNewIP)), deleting)
	})
}

func TestRead(t *testing.T) {
	t.Parallel()
	t.Run("warns when the same endpoint needs approval again", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, testIP))
		d := stateData(t, map[string]any{"privatelink_connection_id": testConnectionID, "state": "active"})
		var warnings []protocore.Warning
		ctx := protocore.WithWarnings(t.Context(), func(w protocore.Warning) { warnings = append(warnings, w) })
		require.NoError(t, readView(ctx, client, d))
		require.Equal(t, "pending-user-approval", d.Get("state"))
		require.Len(t, warnings, 1)
		require.Contains(t, warnings[0].Detail, "-replace")
	})
	t.Run("warns when a different endpoint survives removal of the saved connection", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""))
		d := stateData(t, map[string]any{"privatelink_connection_id": testConnectionID})
		var warnings []protocore.Warning
		ctx := protocore.WithWarnings(t.Context(), func(w protocore.Warning) { warnings = append(warnings, w) })
		require.ErrorIs(t, readView(ctx, client, d), protocore.ErrNotFound)
		require.Len(t, warnings, 1)
		require.Contains(t, warnings[0].Detail, "private_endpoint_id")
	})
	for _, tc := range []struct {
		name, id    string
		connections []privatelink.ServicePrivatelinkAzureConnectionListOut
		wantErr     error
	}{
		{"import the only connection", "", []privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeActive, testIP)}, nil},
		{"import without connections", "", nil, protocore.ErrNotFound},
		{"ambiguous import", "", []privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeActive, testIP), otherConnection(privatelink.ConnectionStateTypeConnected, "")}, errMultipleConnections},
		{"saved connection among multiple", testConnectionID, []privatelink.ServicePrivatelinkAzureConnectionListOut{otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""), connection(privatelink.ConnectionStateTypeActive, testIP)}, nil},
		{"saved connection disappeared", testConnectionID, []privatelink.ServicePrivatelinkAzureConnectionListOut{otherConnection(privatelink.ConnectionStateTypeActive, testIP)}, protocore.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectList(client, tc.connections...)
			d := stateData(t, map[string]any{"privatelink_connection_id": tc.id})
			err := readView(t.Context(), client, d)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			checkConnection(t, d, testIP)
			require.Equal(t, testProject, d.Get("project"))
			require.Equal(t, testService, d.Get("service_name"))
		})
	}
	t.Run("an unset IP clears the saved address", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
		d := stateData(t, map[string]any{"privatelink_connection_id": testConnectionID, "endpoint_ip_address": testIP, "state": "active"})
		require.NoError(t, readView(t.Context(), client, d))
		require.Equal(t, "connected", d.Get("state"))
		_, hasIP := d.GetOk("endpoint_ip_address")
		require.False(t, hasIP)
	})
	t.Run("API failure is not treated as absence", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(nil, io.ErrUnexpectedEOF).Once()
		err := readView(t.Context(), client, stateData(t, map[string]any{"privatelink_connection_id": testConnectionID}))
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		require.False(t, protocore.IsNotFound(err))
	})
}

// The planned IP is validated only when the configuration sets the attribute.
func TestModifyPlan(t *testing.T) {
	t.Parallel()
	const invalidIP = "endpoint_ip_address must be a valid IPv4 address"
	for _, tc := range []struct {
		name    string
		config  any // endpoint_ip_address in the configuration, nil when omitted
		planned any
		wantErr string
	}{
		{"IPv4", testNewIP, testNewIP, ""},
		{"RFC 1918 class B", "172.31.0.1", "172.31.0.1", ""},
		{"RFC 1918 class C", "192.168.0.1", "192.168.0.1", ""},
		{"carrier-grade NAT", "100.64.0.4", "100.64.0.4", "endpoint_ip_address must be a private IPv4 address"},
		{"public IPv4", "172.32.0.1", "172.32.0.1", "endpoint_ip_address must be a private IPv4 address"},
		{"IPv6", "::1", "::1", invalidIP},
		{"IPv4-mapped IPv6", "::ffff:10.0.2.4", "::ffff:10.0.2.4", invalidIP},
		{"empty", "", "", invalidIP},
		{"invalid input stays private", "private-value", "private-value", invalidIP},
		{"known after apply", protocore.Unknown, protocore.Unknown, ""},
		{"ignore_changes keeps the IP of the state, as SDKv2 did", "", testIP, ""},
		{"omitted keeps the IP of the state", nil, testIP, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := map[string]any{
				"id": testProject + "/" + testService, "project": testProject, "service_name": testService,
				"endpoint_ip_address": testIP, "privatelink_connection_id": testConnectionID, "state": "active",
			}
			plan := maps.Clone(state)
			plan["endpoint_ip_address"] = tc.planned
			config := map[string]any{"project": testProject, "service_name": testService}
			if tc.config != nil {
				config["endpoint_ip_address"] = tc.config
			}
			d, err := Resource.NewData(protocore.WithConfig(config, config),
				protocore.WithPreservePlanValues(), protocore.WithPlan(plan), protocore.WithState(state))
			require.NoError(t, err)
			err = modifyPlan(t.Context(), nil, d)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
}

// createData plans a new resource. An empty IP is omitted from the configuration.
func createData(t *testing.T, ip string) protocore.ResourceData {
	t.Helper()
	config := map[string]any{"project": testProject, "service_name": testService}
	if ip != "" {
		config["endpoint_ip_address"] = ip
	}
	d, err := Resource.NewData(protocore.WithConfig(config, config), protocore.WithPlan(config))
	require.NoError(t, err)
	return d
}

// updateData plans an IP for the active test connection. An empty IP is omitted from the configuration:
// the plan keeps the IP of the state.
func updateData(t *testing.T, ip string) protocore.ResourceData {
	t.Helper()
	state := map[string]any{
		"id": testProject + "/" + testService, "project": testProject, "service_name": testService,
		"endpoint_ip_address": testIP, "privatelink_connection_id": testConnectionID, "state": "active",
	}
	config := map[string]any{"project": testProject, "service_name": testService}
	plan := maps.Clone(state)
	if ip != "" {
		config["endpoint_ip_address"], plan["endpoint_ip_address"] = ip, ip
	}
	d, err := Resource.NewData(protocore.WithConfig(config, config), protocore.WithPlan(plan), protocore.WithState(state))
	require.NoError(t, err)
	return d
}

// stateData has only the composite ID, as an import or an old SDKv2 state does, plus the given values.
func stateData(t *testing.T, values map[string]any) protocore.ResourceData {
	t.Helper()
	state := map[string]any{"id": testProject + "/" + testService}
	for k, v := range values {
		if v != "" {
			state[k] = v
		}
	}
	d, err := Resource.NewData(protocore.WithState(state))
	require.NoError(t, err)
	return d
}

func checkConnection(t *testing.T, d protocore.ResourceData, ip string) {
	t.Helper()
	require.Equal(t, testProject+"/"+testService, d.ID())
	require.Equal(t, testConnectionID, d.Get("privatelink_connection_id"))
	require.Equal(t, "active", d.Get("state"))
	require.Equal(t, ip, d.Get("endpoint_ip_address"))
}

func connection(state privatelink.ConnectionStateType, ip string) privatelink.ServicePrivatelinkAzureConnectionListOut {
	return privatelink.ServicePrivatelinkAzureConnectionListOut{PrivatelinkConnectionId: testConnectionID, PrivateEndpointId: testEndpoint, State: state, UserIPAddress: ip}
}

func otherConnection(state privatelink.ConnectionStateType, ip string) privatelink.ServicePrivatelinkAzureConnectionListOut {
	return privatelink.ServicePrivatelinkAzureConnectionListOut{PrivatelinkConnectionId: "plc-other", PrivateEndpointId: testEndpoint + "-other", State: state, UserIPAddress: ip}
}

func expectRefresh(client *avngen.MockClient) *avngen.MockClient_ServicePrivatelinkAzureRefresh_Call {
	return client.EXPECT().ServicePrivatelinkAzureRefresh(mock.Anything, testProject, testService).Return(nil)
}

func expectList(client *avngen.MockClient, connections ...privatelink.ServicePrivatelinkAzureConnectionListOut) {
	client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(connections, nil).Once()
}

func expectApprove(client *avngen.MockClient, err error) {
	client.EXPECT().ServicePrivatelinkAzureConnectionApproval(mock.Anything, testProject, testService, testConnectionID).
		Return(&privatelink.ServicePrivatelinkAzureConnectionApprovalOut{}, err).Once()
}

func updateCall(client *avngen.MockClient, ip string) *avngen.MockClient_ServicePrivatelinkAzureConnectionUpdate_Call {
	return client.EXPECT().ServicePrivatelinkAzureConnectionUpdate(mock.Anything, testProject, testService, testConnectionID,
		&privatelink.ServicePrivatelinkAzureConnectionUpdateIn{UserIPAddress: ip})
}

func expectUpdate(client *avngen.MockClient, ip string) {
	updateCall(client, ip).Return(&privatelink.ServicePrivatelinkAzureConnectionUpdateOut{
		PrivatelinkConnectionId: testConnectionID, PrivateEndpointId: testEndpoint,
		State: privatelink.ServicePrivatelinkAzureConnectionStateTypeActive, UserIPAddress: ip,
	}, nil).Once()
}
