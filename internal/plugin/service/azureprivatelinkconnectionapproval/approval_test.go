package azureprivatelinkconnectionapproval

import (
	"context"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aiven/aiven-go-client/v2"
	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/privatelink"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/adapter"
)

const (
	testProject      = "test-project"
	testService      = "test-service"
	testConnectionID = "plc-one"
	testIP           = "10.0.2.4"
	testNewIP        = "10.0.2.5"
	testEndpointID   = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/test/providers/Microsoft.Network/privateEndpoints/one"
)

func TestCreate(t *testing.T) {
	t.Parallel()
	t.Run("discovers, approves and activates the selected connection", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client)
			// Discovery finds the connection, then approval reads it by its ID.
			expectList(client, otherConnection(privatelink.ConnectionStateTypeActive, "10.0.2.9"), connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectList(client, otherConnection(privatelink.ConnectionStateTypeActive, "10.0.2.9"), connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			expectList(client, connection(privatelink.ConnectionStateTypeUserApproved, ""))
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testIP, nil)
			d := createData(t, testEndpointID)
			require.NoError(t, createView(t.Context(), client, d))
			checkConnection(t, d, testIP)
			require.Equal(t, testEndpointID, d.Get("private_endpoint_id"))
		})
	})
	t.Run("requires a selector", func(t *testing.T) {
		// Approval can't be revoked: the only listed connection may be of another endpoint.
		err := createView(t.Context(), avngen.NewMockClient(t), createData(t, ""))
		require.ErrorIs(t, err, errSelectorRequired)
	})
	t.Run("an update response without the connection is confirmed by the list", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			client.EXPECT().ServicePrivatelinkAzureConnectionUpdate(mock.Anything, testProject, testService, testConnectionID,
				&privatelink.ServicePrivatelinkAzureConnectionUpdateIn{UserIPAddress: testIP}).
				Return(&privatelink.ServicePrivatelinkAzureConnectionUpdateOut{}, nil).Once()
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
			d := createData(t, testEndpointID)
			require.NoError(t, createView(t.Context(), client, d))
			checkConnection(t, d, testIP)
		})
	})
	t.Run("selector ignores the ARM ID case and keeps the configured spelling", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
		expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
		expectUpdate(client, testIP, nil)
		d := createData(t, strings.ToLower(testEndpointID))
		require.NoError(t, createView(t.Context(), client, d))
		require.Equal(t, strings.ToLower(testEndpointID), d.Get("private_endpoint_id"))
	})
	t.Run("existing connection", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			connection privatelink.ServicePrivatelinkAzureConnectionListOut
			put        bool
		}{
			{"active with the same IP needs no write", connection(privatelink.ConnectionStateTypeActive, testIP), false},
			{"active with another IP gets the configured one", connection(privatelink.ConnectionStateTypeActive, "10.0.2.9"), true},
			{"connected gets its IP", connection(privatelink.ConnectionStateTypeConnected, ""), true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				client := avngen.NewMockClient(t)
				expectRefresh(client).Once()
				expectList(client, tc.connection)
				expectList(client, tc.connection)
				if tc.put {
					expectUpdate(client, testIP, nil)
				}
				d := createData(t, testEndpointID)
				require.NoError(t, createView(t.Context(), client, d))
				checkConnection(t, d, testIP)
			})
		}
	})
	t.Run("refreshes once a minute until the endpoint is listed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			start := time.Now()
			var refreshes []time.Duration
			expectRefresh(client).Run(func(context.Context, string, string) { refreshes = append(refreshes, time.Since(start)) })
			// The endpoint appears 150 seconds later, then its approval build takes another minute.
			client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(nil, nil).Times(31)
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).
				Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeUserApproved, "")}, nil).Times(12)
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testIP, nil)
			require.NoError(t, createView(t.Context(), client, createData(t, testEndpointID)))
			// A refresh while the approval build runs would discard its result.
			require.Equal(t, []time.Duration{0, time.Minute, 2 * time.Minute}, refreshes)
		})
	})
	t.Run("doesn't refresh again once the endpoint is listed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			// The endpoint is listed by the read at the minute mark, when the next refresh is due.
			client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(nil, nil).Times(12)
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
			require.NoError(t, createView(t.Context(), client, createData(t, testEndpointID)))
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
			err := createView(ctx, client, createData(t, testEndpointID))
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.ErrorContains(t, err, testConnectionID)
			require.ErrorContains(t, err, "user-approved")
		})
	})
	t.Run("does not switch to another connection once one is selected", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypeUserApproved, ""))
			// The endpoint is recreated with the same ARM ID: its new connection is not the discovered one.
			recreated := connection(privatelink.ConnectionStateTypeConnected, "")
			recreated.PrivatelinkConnectionId = "plc-recreated"
			expectList(client, recreated)
			err := createView(t.Context(), client, createData(t, testEndpointID))
			require.ErrorIs(t, err, adapter.ErrNotFound)
			require.ErrorContains(t, err, testConnectionID)
		})
	})
	t.Run("missing parent is not pending discovery", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		errAPI := avngen.Error{Status: http.StatusNotFound, Message: "Privatelink does not exist"}
		expectRefresh(client).Once()
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(nil, errAPI).Once()
		require.ErrorIs(t, createView(t.Context(), client, createData(t, testEndpointID)), errAPI)
	})
	t.Run("unexpected state", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection("unexpected", ""))
		expectList(client, connection("unexpected", ""))
		require.ErrorContains(t, createView(t.Context(), client, createData(t, testEndpointID)), "unexpected state")
	})
}

func TestWriteRetries(t *testing.T) {
	t.Parallel()
	conflict := avngen.Error{Status: http.StatusConflict, Message: "Privatelink connection state is user-approved"}
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"committed approval retried by the HTTP client", conflict},
		{"lost response", io.ErrUnexpectedEOF},
		{"gateway error", avngen.Error{Status: http.StatusBadGateway}},
	} {
		t.Run("approve: "+tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := avngen.NewMockClient(t)
				expectRefresh(client).Once()
				expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
				expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
				expectApprove(client, tc.err)
				expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
				expectUpdate(client, testIP, nil)
				d := createData(t, testEndpointID)
				require.NoError(t, createView(t.Context(), client, d))
				checkConnection(t, d, testIP)
			})
		})
		t.Run("set IP: "+tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := avngen.NewMockClient(t)
				expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
				expectUpdate(client, testNewIP, tc.err)
				expectList(client, connection(privatelink.ConnectionStateTypeActive, testNewIP))
				d := updateData(t, testNewIP)
				require.NoError(t, updateView(t.Context(), client, d))
				checkConnection(t, d, testNewIP)
			})
		})
	}
	t.Run("approves again when the request was not applied", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectRefresh(client).Once()
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, io.EOF)
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testIP, nil)
			require.NoError(t, createView(t.Context(), client, createData(t, testEndpointID)))
		})
	})
	t.Run("the same IP conflict is confirmed by a read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
			expectUpdate(client, testNewIP, avngen.Error{Status: http.StatusConflict, Message: "No changes to apply"})
			expectList(client, connection(privatelink.ConnectionStateTypeActive, testNewIP))
			d := updateData(t, testNewIP)
			require.NoError(t, updateView(t.Context(), client, d))
			checkConnection(t, d, testNewIP)
		})
	})
	t.Run("rejected requests are fatal", func(t *testing.T) {
		rejected := avngen.Error{Status: http.StatusBadRequest, Message: "user_ip_address 8.8.8.8 is not a private IP address"}
		client := avngen.NewMockClient(t)
		expectRefresh(client).Once()
		expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
		expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
		expectApprove(client, avngen.Error{Status: http.StatusForbidden})
		require.ErrorIs(t, createView(t.Context(), client, createData(t, testEndpointID)), avngen.Error{Status: http.StatusForbidden})

		client = avngen.NewMockClient(t)
		expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
		expectUpdate(client, testNewIP, rejected)
		require.ErrorIs(t, updateView(t.Context(), client, updateData(t, testNewIP)), rejected)
	})
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	t.Run("changes the IP of the saved connection without a refresh", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""), connection(privatelink.ConnectionStateTypeActive, testIP))
		expectUpdate(client, testNewIP, nil)
		d := updateData(t, testNewIP)
		require.NoError(t, updateView(t.Context(), client, d))
		checkConnection(t, d, testNewIP)
	})
	t.Run("approves an imported pending connection selected in the configuration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			expectList(client, connection(privatelink.ConnectionStateTypePendingUserApproval, ""))
			expectApprove(client, nil)
			expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
			expectUpdate(client, testNewIP, nil)
			d := updateData(t, testNewIP, "private_endpoint_id", testEndpointID)
			require.NoError(t, updateView(t.Context(), client, d))
			checkConnection(t, d, testNewIP)
		})
	})
	t.Run("doesn't approve or activate a saved connection without a selector", func(t *testing.T) {
		for _, state := range []privatelink.ConnectionStateType{
			privatelink.ConnectionStateTypePendingUserApproval, privatelink.ConnectionStateTypeUserApproved, privatelink.ConnectionStateTypeConnected,
		} {
			client := avngen.NewMockClient(t)
			expectList(client, connection(state, ""))
			err := updateView(t.Context(), client, updateData(t, testNewIP))
			require.ErrorIs(t, err, errSelectorRequired, state)
			require.ErrorContains(t, err, testEndpointID)
		}
	})
	t.Run("does not adopt another connection when the saved one disappears", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, otherConnection(privatelink.ConnectionStateTypeActive, testIP))
		require.ErrorIs(t, updateView(t.Context(), client, updateData(t, testNewIP)), adapter.ErrNotFound)
	})
	t.Run("rejects a selector of another endpoint", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
		d := updateData(t, testNewIP, "private_endpoint_id", testEndpointID+"-other")
		require.ErrorContains(t, updateView(t.Context(), client, d), "replace the resource")
	})
	t.Run("selector or timeouts only", func(t *testing.T) {
		d := updateData(t, testIP, "private_endpoint_id", strings.ToLower(testEndpointID))
		require.ErrorIs(t, updateView(t.Context(), avngen.NewMockClient(t), d), adapter.ErrNoChanges)
	})
}

func TestRead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, id    string
		connections []privatelink.ServicePrivatelinkAzureConnectionListOut
		wantErr     error
	}{
		{"import the only connection", "", []privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeActive, testIP)}, nil},
		{"import without connections", "", nil, adapter.ErrNotFound},
		{"ambiguous import", "", []privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeActive, testIP), otherConnection(privatelink.ConnectionStateTypeConnected, "")}, errMultipleConnections},
		{"saved connection among multiple", testConnectionID, []privatelink.ServicePrivatelinkAzureConnectionListOut{otherConnection(privatelink.ConnectionStateTypePendingUserApproval, ""), connection(privatelink.ConnectionStateTypeActive, testIP)}, nil},
		{"saved connection disappeared", testConnectionID, []privatelink.ServicePrivatelinkAzureConnectionListOut{otherConnection(privatelink.ConnectionStateTypeActive, testIP)}, adapter.ErrNotFound},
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
			require.Equal(t, testEndpointID, d.Get("private_endpoint_id"))
		})
	}
	t.Run("keeps the saved ARM ID spelling", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, connection(privatelink.ConnectionStateTypeActive, testIP))
		d := stateData(t, map[string]any{"privatelink_connection_id": testConnectionID, "private_endpoint_id": strings.ToUpper(testEndpointID)})
		require.NoError(t, readView(t.Context(), client, d))
		require.Equal(t, strings.ToUpper(testEndpointID), d.Get("private_endpoint_id"))
	})
	t.Run("an unset IP clears the saved address", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		expectList(client, connection(privatelink.ConnectionStateTypeConnected, ""))
		d := stateData(t, map[string]any{"privatelink_connection_id": testConnectionID, "endpoint_ip_address": testIP, "state": "active"})
		require.NoError(t, readView(t.Context(), client, d))
		require.Equal(t, "connected", d.Get("state"))
		require.Nil(t, d.Get("endpoint_ip_address"))
	})
	t.Run("API failure is not treated as absence", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, testProject, testService).Return(nil, io.ErrUnexpectedEOF).Once()
		err := readView(t.Context(), client, stateData(t, map[string]any{"privatelink_connection_id": testConnectionID}))
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		require.False(t, adapter.IsNotFound(err))
	})
}

func TestModifyPlan(t *testing.T) {
	t.Parallel()
	unknown := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	for _, tc := range []struct {
		name        string
		saved       any // private_endpoint_id in the state
		planned     any // private_endpoint_id in the plan
		ip          string
		wantReplace bool
		wantUnknown bool // the apply fills in the ARM ID
	}{
		{"unchanged", testEndpointID, testEndpointID, testIP, false, false},
		{"another spelling of the same ARM ID", testEndpointID, strings.ToLower(testEndpointID), testIP, false, false},
		{"another endpoint", testEndpointID, testEndpointID + "-other", testIP, true, false},
		{"endpoint known after apply", testEndpointID, unknown, testIP, true, false},
		{"SDKv2 state gets its first ARM ID", nil, testEndpointID, testIP, false, false},
		{"SDKv2 state without a selector", nil, nil, testIP, false, false},
		{"SDKv2 state discovers the ARM ID on an IP update", nil, nil, testNewIP, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := map[string]any{
				"id": testProject + "/" + testService, "project": testProject, "service_name": testService,
				"endpoint_ip_address": testIP, "privatelink_connection_id": testConnectionID, "state": "active",
			}
			plan := map[string]any{
				"id": testProject + "/" + testService, "project": testProject, "service_name": testService,
				"endpoint_ip_address": tc.ip, "privatelink_connection_id": testConnectionID, "state": "active",
			}
			if tc.saved != nil {
				state["private_endpoint_id"] = tc.saved
			}
			if tc.planned != nil {
				plan["private_endpoint_id"] = tc.planned
			}
			d, err := newResourceData(
				adapter.WithPreservePlanValues(), adapter.WithTestPlan(plan), adapter.WithTestState(state))
			require.NoError(t, err)
			require.NoError(t, modifyPlan(t.Context(), nil, d))
			require.Equal(t, tc.wantReplace, len(adapter.RequiresReplaceKeys(d)) > 0)
			require.Equal(t, tc.wantUnknown, tc.planned == nil && d.HasChange("private_endpoint_id"))
		})
	}
	t.Run("new resource", func(t *testing.T) {
		d, err := newResourceData(
			adapter.WithPreservePlanValues(), adapter.WithTestPlan(map[string]any{
				"project": testProject, "service_name": testService, "endpoint_ip_address": testIP, "private_endpoint_id": unknown,
			}))
		require.NoError(t, err)
		require.NoError(t, modifyPlan(t.Context(), nil, d))
		require.Empty(t, adapter.RequiresReplaceKeys(d))
	})
}

func TestImport(t *testing.T) {
	t.Parallel()
	t.Run("valid ID", func(t *testing.T) {
		for _, id := range []string{testProject + "/" + testService, testProject + "/" + testService + "/" + testConnectionID} {
			t.Run(id, func(t *testing.T) {
				client := avngen.NewMockClient(t)
				r := configuredResource(t, client)
				sch := resourceSchema(t.Context())
				response := resource.ImportStateResponse{State: tfsdk.State{Schema: sch, Raw: tftypes.NewValue(sch.Type().TerraformType(t.Context()), nil)}}
				r.(resource.ResourceWithImportState).ImportState(t.Context(), resource.ImportStateRequest{ID: id}, &response)
				require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)

				// The connection ID selects one of several connections. Without it the service must have one.
				connections := []privatelink.ServicePrivatelinkAzureConnectionListOut{connection(privatelink.ConnectionStateTypeActive, testIP)}
				if strings.HasSuffix(id, testConnectionID) {
					connections = append(connections, otherConnection(privatelink.ConnectionStateTypeActive, "10.0.2.9"))
				}
				expectList(client, connections...)
				read := resource.ReadResponse{State: response.State}
				r.Read(t.Context(), resource.ReadRequest{State: response.State}, &read)
				require.False(t, read.Diagnostics.HasError(), "%v", read.Diagnostics)
				for name, want := range map[string]string{
					"id": testProject + "/" + testService, "privatelink_connection_id": testConnectionID,
					"private_endpoint_id": testEndpointID, "endpoint_ip_address": testIP,
				} {
					var got string
					require.False(t, read.State.GetAttribute(t.Context(), path.Root(name), &got).HasError())
					require.Equal(t, want, got, name)
				}
			})
		}
	})
	t.Run("invalid ID", func(t *testing.T) {
		for _, id := range []string{"", "project"} {
			t.Run(id, func(t *testing.T) {
				r := configuredResource(t, avngen.NewMockClient(t))
				sch := resourceSchema(t.Context())
				response := resource.ImportStateResponse{State: tfsdk.State{Schema: sch, Raw: tftypes.NewValue(sch.Type().TerraformType(t.Context()), nil)}}
				r.(resource.ResourceWithImportState).ImportState(t.Context(), resource.ImportStateRequest{ID: id}, &response)
				require.True(t, response.Diagnostics.HasError())
			})
		}
	})
}

// The connection ID belongs to the identity, while the ID keeps the SDKv2 format.
func TestIdentity(t *testing.T) {
	t.Parallel()
	require.Equal(t, []string{"project", "service_name", "privatelink_connection_id"}, ResourceOptions.IdentityFields)
	require.Equal(t, []string{"privatelink_connection_id"}, ResourceOptions.IdentityFieldsOptional)
	id := resourceSchema(t.Context()).Attributes["id"]
	require.Equal(t, "Resource ID composed as: `project/service_name`.", id.GetMarkdownDescription())
}

func createData(t *testing.T, endpointID string) adapter.ResourceData {
	t.Helper()
	config := map[string]any{"project": testProject, "service_name": testService, "endpoint_ip_address": testIP}
	if endpointID != "" {
		config["private_endpoint_id"] = endpointID
	}
	d, err := newResourceData(adapter.WithTestConfig(config), adapter.WithTestPlan(maps.Clone(config)))
	require.NoError(t, err)
	return d
}

// updateData plans an IP for the active test connection, saved without a selector in the configuration.
// The pairs set other configured values.
func updateData(t *testing.T, ip string, pairs ...string) adapter.ResourceData {
	t.Helper()
	config := map[string]any{"project": testProject, "service_name": testService, "endpoint_ip_address": ip}
	for i := 0; i < len(pairs); i += 2 {
		config[pairs[i]] = pairs[i+1]
	}
	plan := map[string]any{"private_endpoint_id": testEndpointID, "privatelink_connection_id": testConnectionID}
	maps.Copy(plan, config)
	d, err := newResourceData(
		adapter.WithTestConfig(config),
		adapter.WithTestPlan(plan),
		adapter.WithTestState(map[string]any{
			"id": testProject + "/" + testService, "project": testProject, "service_name": testService,
			"endpoint_ip_address": testIP, "private_endpoint_id": testEndpointID,
			"privatelink_connection_id": testConnectionID, "state": "active",
		}),
	)
	require.NoError(t, err)
	return d
}

// stateData has only the composite ID, as an import or an old SDKv2 state does, plus the given values.
func stateData(t *testing.T, values map[string]any) adapter.ResourceData {
	t.Helper()
	state := map[string]any{"id": testProject + "/" + testService}
	for k, v := range values {
		if v != "" {
			state[k] = v
		}
	}
	d, err := newResourceData(adapter.WithTestState(state))
	require.NoError(t, err)
	return d
}

// newResourceData builds the data as the resource adapter does.
func newResourceData(opts ...adapter.ResourceDataOpt) (adapter.ResourceData, error) {
	opts = append([]adapter.ResourceDataOpt{adapter.WithIdentityFieldsOptional(ResourceOptions.IdentityFieldsOptional)}, opts...)
	return adapter.NewResourceData(resourceSchemaInternal(), ResourceOptions.IdentityFields, opts...)
}

func checkConnection(t *testing.T, d adapter.ResourceData, ip string) {
	t.Helper()
	require.Equal(t, testProject+"/"+testService, d.ID())
	require.Equal(t, testConnectionID, d.Get("privatelink_connection_id"))
	require.Equal(t, "active", d.Get("state"))
	require.Equal(t, ip, d.Get("endpoint_ip_address"))
}

func connection(state privatelink.ConnectionStateType, ip string) privatelink.ServicePrivatelinkAzureConnectionListOut {
	return privatelink.ServicePrivatelinkAzureConnectionListOut{
		PrivatelinkConnectionId: testConnectionID, PrivateEndpointId: testEndpointID, State: state, UserIPAddress: ip,
	}
}

func otherConnection(state privatelink.ConnectionStateType, ip string) privatelink.ServicePrivatelinkAzureConnectionListOut {
	return privatelink.ServicePrivatelinkAzureConnectionListOut{
		PrivatelinkConnectionId: "plc-other", PrivateEndpointId: testEndpointID + "-other", State: state, UserIPAddress: ip,
	}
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

func expectUpdate(client *avngen.MockClient, ip string, err error) {
	client.EXPECT().ServicePrivatelinkAzureConnectionUpdate(mock.Anything, testProject, testService, testConnectionID,
		&privatelink.ServicePrivatelinkAzureConnectionUpdateIn{UserIPAddress: ip}).Return(&privatelink.ServicePrivatelinkAzureConnectionUpdateOut{
		PrivatelinkConnectionId: testConnectionID, PrivateEndpointId: testEndpointID,
		State: privatelink.ServicePrivatelinkAzureConnectionStateTypeActive, UserIPAddress: ip,
	}, err).Once()
}

type testProviderData struct{ client avngen.Client }

func (testProviderData) GetClient() *aiven.Client      { return nil }
func (p testProviderData) GetGenClient() avngen.Client { return p.client }

func configuredResource(t *testing.T, client avngen.Client) resource.Resource {
	t.Helper()
	r := adapter.NewResource(ResourceOptions)
	response := resource.ConfigureResponse{}
	r.(resource.ResourceWithConfigure).Configure(t.Context(), resource.ConfigureRequest{ProviderData: testProviderData{client}}, &response)
	require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
	return r
}
