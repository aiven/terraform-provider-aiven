package azureprivatelinkconnectionapproval

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/privatelink"
	"github.com/avast/retry-go/v4"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/adapter"
)

const (
	connectionPollInterval = 5 * time.Second
	// Refresh queues a background build of the whole Private Link service. A new refresh
	// invalidates a build in progress, so discovery polls the saved list more often than it refreshes.
	connectionRefreshInterval = time.Minute
)

var (
	errConnectionPending = errors.New("waiting for Azure Private Link connection")
	// Approval can't be revoked, and the connection list lags behind Azure: the only listed
	// connection may belong to another endpoint than the one the configured IP comes from.
	errSelectorRequired    = errors.New("set private_endpoint_id to the ARM ID of the Azure private endpoint to approve")
	errMultipleConnections = errors.New("multiple Azure Private Link connections found; import PROJECT/SERVICE_NAME/PRIVATELINK_CONNECTION_ID")
)

func modifyPlan(_ context.Context, _ avngen.Client, d adapter.ResourceData) error {
	if d.IsNewResource() {
		return nil
	}
	saved, _ := d.GetState("private_endpoint_id").(string)
	if !d.HasChange("private_endpoint_id") {
		if saved == "" && d.HasChange("endpoint_ip_address") {
			// SDKv2 didn't store the ARM ID. Without a refresh the plan keeps its null,
			// while the update writes the ID of the connection it finds.
			return d.SetUnknown("private_endpoint_id")
		}
		return nil
	}
	// SDKv2 state gets its first ARM ID, or the same ID is spelled differently:
	// the resource keeps its connection, selected by the saved privatelink_connection_id.
	if selector, ok := d.GetOk("private_endpoint_id"); saved == "" || ok && strings.EqualFold(selector.(string), saved) {
		return nil
	}
	// An unknown selector may resolve to a different endpoint at apply time.
	d.RequiresReplace("private_endpoint_id")
	return nil
}

func createView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	endpointID := configuredEndpointID(d)
	if endpointID == "" {
		return errSelectorRequired
	}
	connectionID, err := discoverConnection(ctx, client, d.Get("project").(string), d.Get("service_name").(string), endpointID)
	if err != nil {
		return err
	}
	return approveConnection(ctx, client, d, connectionID)
}

func updateView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	if !d.HasChange("endpoint_ip_address") {
		// A changed selector either replaces the resource or names the same endpoint, see modifyPlan.
		return adapter.ErrNoChanges
	}
	// Keep the managed connection selected even when another endpoint has appeared since the last Read.
	connectionID, _ := d.GetState("privatelink_connection_id").(string)
	return approveConnection(ctx, client, d, connectionID)
}

// configuredEndpointID returns the selector. The state has the ARM ID of the managed connection too,
// but only the configuration tells which endpoint the user wants to approve.
func configuredEndpointID(d adapter.ResourceData) string {
	selector, _ := d.GetConfigOk("private_endpoint_id")
	endpointID, _ := selector.(string)
	return endpointID
}

// discoverConnection waits until Aiven lists the connection of the endpoint and returns its ID.
func discoverConnection(ctx context.Context, client avngen.Client, project, serviceName, endpointID string) (string, error) {
	// Aiven lists a new endpoint only after a refresh.
	var nextRefresh time.Time
	refresh := func() error {
		if time.Now().Before(nextRefresh) {
			return nil
		}
		nextRefresh = time.Now().Add(connectionRefreshInterval)
		return client.ServicePrivatelinkAzureRefresh(ctx, project, serviceName)
	}
	if err := refresh(); err != nil {
		return "", err
	}

	var connectionID string
	err := waitConnection(ctx, func() error {
		connections, err := client.ServicePrivatelinkAzureConnectionList(ctx, project, serviceName)
		if err != nil {
			return err
		}
		connection, err := adapter.FindOne(connections, func(i int) bool {
			return strings.EqualFold(connections[i].PrivateEndpointId, endpointID)
		})
		if errors.Is(err, adapter.ErrNotFound) {
			// Refresh again only while the endpoint is still missing.
			if err := refresh(); err != nil {
				return err
			}
			return fmt.Errorf("%w with private_endpoint_id %q: %w", errConnectionPending, endpointID, err)
		}
		connectionID = connection.PrivatelinkConnectionId
		return err
	})
	return connectionID, err
}

// approveConnection brings the connection to the active state with the configured IP:
// pending-user-approval -> user-approved -> connected -> active.
// It follows the connection by its ID and never switches to another one.
func approveConnection(ctx context.Context, client avngen.Client, d adapter.ResourceData, connectionID string) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	ip := d.Get("endpoint_ip_address").(string)
	endpointID := configuredEndpointID(d)
	return waitConnection(ctx, func() error {
		connections, err := client.ServicePrivatelinkAzureConnectionList(ctx, project, serviceName)
		if err != nil {
			return err
		}
		connection, err := connectionByID(connections, connectionID)
		if err != nil {
			return err
		}
		if endpointID == "" && connection.State != privatelink.ConnectionStateTypeActive {
			// An active connection was approved before: its IP is updated by the saved ID.
			return fmt.Errorf("connection %q of endpoint %q is %s: %w",
				connectionID, connection.PrivateEndpointId, connection.State, errSelectorRequired)
		}
		if endpointID != "" && !strings.EqualFold(endpointID, connection.PrivateEndpointId) {
			return fmt.Errorf("private_endpoint_id %q doesn't match the endpoint %q of the managed connection %q; replace the resource to approve another endpoint",
				endpointID, connection.PrivateEndpointId, connectionID)
		}

		switch connection.State {
		case privatelink.ConnectionStateTypePendingUserApproval:
			// Approve queues the build that accepts the endpoint in Azure. It is not idempotent:
			// a committed request retried by the HTTP client returns 409. Always read again.
			_, err := client.ServicePrivatelinkAzureConnectionApproval(ctx, project, serviceName, connectionID)
			switch {
			case err == nil:
				return fmt.Errorf("%w %q: approval requested", errConnectionPending, connectionID)
			case retryableWriteError(err):
				return fmt.Errorf("%w %q: %w", errConnectionPending, connectionID, err)
			default:
				return err
			}
		case privatelink.ConnectionStateTypeUserApproved:
			return fmt.Errorf("%w %q: state is %s", errConnectionPending, connectionID, connection.State)
		case privatelink.ConnectionStateTypeConnected, privatelink.ConnectionStateTypeActive:
			if connection.State == privatelink.ConnectionStateTypeActive && connection.UserIPAddress == ip {
				// Sending the same IP again returns 409.
				return flattenConnection(d, connection)
			}
			// The IP activates the connection in the same request. DNS and service
			// configuration converge separately, and the API doesn't report their progress.
			updated, err := client.ServicePrivatelinkAzureConnectionUpdate(ctx, project, serviceName, connectionID,
				&privatelink.ServicePrivatelinkAzureConnectionUpdateIn{UserIPAddress: ip})
			switch {
			case err == nil && string(updated.State) == string(privatelink.ConnectionStateTypeActive) && updated.UserIPAddress == ip:
				connection.State = privatelink.ConnectionStateTypeActive
				connection.UserIPAddress = ip
				return flattenConnection(d, connection)
			case err == nil:
				// The response doesn't confirm the write: read the connection again.
				return fmt.Errorf("%w %q: IP address requested", errConnectionPending, connectionID)
			case retryableWriteError(err):
				return fmt.Errorf("%w %q: %w", errConnectionPending, connectionID, err)
			default:
				return err
			}
		default:
			return fmt.Errorf("unexpected state %q of Azure Private Link connection %q", connection.State, connectionID)
		}
	})
}

// waitConnection polls while the step reports errConnectionPending.
func waitConnection(ctx context.Context, step func() error) error {
	return retry.Do(step,
		retry.Context(ctx),
		retry.Attempts(0),
		retry.Delay(connectionPollInterval),
		retry.DelayType(retry.FixedDelay),
		retry.LastErrorOnly(true),
		retry.WrapContextErrorWithLastError(true),
		retry.RetryIf(func(err error) bool { return errors.Is(err, errConnectionPending) }),
	)
}

// retryableWriteError tells that the write may have been applied or may succeed later:
// read the connection again before deciding what to send.
func retryableWriteError(err error) bool {
	if apiError, ok := errors.AsType[avngen.Error](err); ok {
		return apiError.Status == http.StatusConflict || apiError.Status == http.StatusNotFound ||
			apiError.Status == http.StatusRequestTimeout || apiError.Status == http.StatusTooManyRequests ||
			apiError.Status >= http.StatusInternalServerError
	}
	var networkError net.Error
	return errors.As(err, &networkError) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func readView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	// List is the only connection read endpoint. Refresh requires write permissions
	// and queues cloud changes, so it belongs only to Create discovery.
	connections, err := client.ServicePrivatelinkAzureConnectionList(ctx, d.Get("project").(string), d.Get("service_name").(string))
	if err != nil {
		return err
	}
	var connection privatelink.ServicePrivatelinkAzureConnectionListOut
	if connectionID, _ := d.Get("privatelink_connection_id").(string); connectionID != "" {
		connection, err = connectionByID(connections, connectionID)
	} else {
		// An import by PROJECT/SERVICE_NAME names no connection: the service must have exactly one.
		connection, err = adapter.FindOne(connections, func(int) bool { return true })
		if errors.Is(err, adapter.ErrMultiple) {
			err = errMultipleConnections
		}
	}
	if err != nil {
		return err
	}
	return flattenConnection(d, connection)
}

func flattenConnection(d adapter.ResourceData, connection privatelink.ServicePrivatelinkAzureConnectionListOut) error {
	endpointID := connection.PrivateEndpointId
	// ARM IDs are case-insensitive. Keep the spelling used in Terraform.
	if saved, ok := d.GetOk("private_endpoint_id"); ok && strings.EqualFold(saved.(string), endpointID) {
		endpointID = saved.(string)
	}
	project, serviceName := d.Get("project").(string), d.Get("service_name").(string)
	err := d.Flatten(map[string]any{
		// Older SDK imports stored these only in the composite ID. Get recovers its parts.
		"project":                   project,
		"service_name":              serviceName,
		"private_endpoint_id":       endpointID,
		"privatelink_connection_id": connection.PrivatelinkConnectionId,
		"state":                     string(connection.State),
		// The client decodes a null IP as ""; Flatten writes it as Terraform null.
		"endpoint_ip_address": connection.UserIPAddress,
	})
	if err != nil {
		return err
	}
	// Flatten builds the ID from all identity fields. Keep the SDKv2 format:
	// the connection ID belongs to the identity only.
	return d.SetID(project, serviceName)
}

// connectionByID looks up the managed connection. It never falls back to another one.
func connectionByID(connections []privatelink.ServicePrivatelinkAzureConnectionListOut, connectionID string) (privatelink.ServicePrivatelinkAzureConnectionListOut, error) {
	connection, err := adapter.FindOne(connections, func(i int) bool {
		return connections[i].PrivatelinkConnectionId == connectionID
	})
	if err != nil {
		return connection, fmt.Errorf("lookup privatelink_connection_id %q: %w", connectionID, err)
	}
	return connection, nil
}
