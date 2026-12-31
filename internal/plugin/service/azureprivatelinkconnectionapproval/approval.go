package azureprivatelinkconnectionapproval

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/privatelink"
	"github.com/avast/retry-go/v4"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

const (
	connectionPollInterval = 5 * time.Second
	// Refresh queues a background build of the whole Private Link service. A new refresh
	// invalidates a build in progress, so discovery polls the saved list more often than it refreshes.
	connectionRefreshInterval = time.Minute
)

// Aiven reads the endpoints from Azure only in the build that a refresh queues, and the API
// doesn't tell when the build is done. SDKv2 waited this long before it read the list.
var connectionRefreshDelay = 10 * time.Second

var (
	errConnectionPending = errors.New("waiting for Azure Private Link connection")
	errIPRequired        = errors.New("set endpoint_ip_address to the private IPv4 address of the Azure private endpoint to activate the connection")
	// PROJECT/SERVICE_NAME identifies one approval for the entire service.
	errMultipleConnections = errors.New("the service must have exactly one Azure Private Link connection")
	errEndpointMismatch    = errors.New("private_endpoint_id does not match the saved Azure Private Link connection. Verify the endpoint ID. To approve a different endpoint, plan with -replace=ADDRESS for this approval resource")
	// A create plan doesn't show that it replaces the IP of an existing connection.
	errActiveConnection = errors.New("the connection is already active with a different IP address. Verify the endpoint before importing it. If it was recreated, synchronize Aiven with Azure first")
)

func endpointChanged(d protocore.ResourceData) bool {
	prior, ok := d.GetStateOk("private_endpoint_id")
	planned := d.Get("private_endpoint_id").(string)
	return ok && planned != "" && !strings.EqualFold(prior.(string), planned)
}

func modifyPlan(ctx context.Context, _ avngen.Client, d protocore.PlanData) error {
	// An unknown ARM ID can resolve to the same endpoint on an IP edit. Once
	// Terraform has planned an update, we can't turn it into a replacement.
	if endpointChanged(d) && !d.HasChange("project") && !d.HasChange("service_name") {
		protocore.AddWarning(ctx, "The Azure private endpoint ID has changed",
			"An in-place update cannot switch endpoints. If the plan shows an update, verify the endpoint ID and plan with -replace=ADDRESS for this approval resource.")
	}

	// ignore_changes can retain an empty IP from an SDKv2 import.
	if !d.HasChange("endpoint_ip_address") {
		return nil
	}
	// With -refresh=false, SDKv2 state has no ARM ID to carry into the plan.
	// An IP update discovers it, even when the IP is unknown until apply.
	if _, known := d.GetOk("private_endpoint_id"); d.HasState() && !known {
		if err := d.SetUnknown("private_endpoint_id"); err != nil {
			return err
		}
	}

	// Terraform plans again during apply when a computed address becomes known.
	ip, known := d.GetOk("endpoint_ip_address")
	if !known {
		return nil
	}
	address, err := netip.ParseAddr(ip.(string))
	if err != nil || !address.Is4() {
		return errors.New("endpoint_ip_address must be a valid IPv4 address")
	}
	if !address.IsPrivate() {
		return errors.New("endpoint_ip_address must be a private IPv4 address")
	}
	return nil
}

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	connectionID, err := discoverConnection(ctx, client, d)
	if err != nil {
		return err
	}
	return approveConnection(ctx, client, d, connectionID)
}

func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	if endpointChanged(d) {
		return errEndpointMismatch
	}
	connectionID := d.GetState("privatelink_connection_id").(string)
	if !d.HasChange("endpoint_ip_address") {
		// Adding the guard alone must verify the saved binding even with -refresh=false.
		if d.HasChange("private_endpoint_id") {
			if _, err := readSelectedConnection(ctx, client, d, connectionID); err != nil {
				return err
			}
		}
		return protocore.ErrNoChanges
	}
	// An endpoint gets another IP when it is recreated, and the list still has its previous connection.
	if err := refreshConnections(ctx, client, d.Get("project").(string), d.Get("service_name").(string)); err != nil {
		return err
	}
	return approveConnection(ctx, client, d, connectionID)
}

// refreshConnections makes Aiven read the endpoints from Azure and gives the build time to finish.
// Until then the list keeps the connections of removed and recreated endpoints.
func refreshConnections(ctx context.Context, client avngen.Client, project, serviceName string) error {
	if err := client.ServicePrivatelinkAzureRefresh(ctx, project, serviceName); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(connectionRefreshDelay):
		return nil
	}
}

// discoverConnection waits until Aiven lists the connection of the service and returns its ID.
func discoverConnection(ctx context.Context, client avngen.Client, d protocore.ResourceData) (string, error) {
	project, serviceName := d.Get("project").(string), d.Get("service_name").(string)
	expected := d.Get("private_endpoint_id").(string)
	if err := refreshConnections(ctx, client, project, serviceName); err != nil {
		return "", err
	}

	nextRefresh := time.Now().Add(connectionRefreshInterval)
	var connectionID string
	err := waitConnection(ctx, func() error {
		connections, err := listConnections(ctx, client, d)
		if err != nil {
			return err
		}
		if len(connections) > 1 {
			return fmt.Errorf("found %d: %w", len(connections), errMultipleConnections)
		}
		if len(connections) == 1 && (expected == "" || strings.EqualFold(expected, connections[0].PrivateEndpointId)) {
			connectionID = connections[0].PrivatelinkConnectionId
			return nil
		}
		// Aiven can still list the previous endpoint while discovery runs.
		if !time.Now().Before(nextRefresh) {
			if err := client.ServicePrivatelinkAzureRefresh(ctx, project, serviceName); err != nil {
				return err
			}
			nextRefresh = time.Now().Add(connectionRefreshInterval)
		}
		if expected != "" {
			return fmt.Errorf("%w matching private_endpoint_id", errConnectionPending)
		}
		return fmt.Errorf("%w: %w", errConnectionPending, protocore.ErrNotFound)
	})
	return connectionID, err
}

type azureConnection = privatelink.ServicePrivatelinkAzureConnectionListOut

func listConnections(ctx context.Context, client avngen.Client, d protocore.ResourceData) ([]azureConnection, error) {
	return client.ServicePrivatelinkAzureConnectionList(ctx, d.Get("project").(string), d.Get("service_name").(string))
}

func readSelectedConnection(ctx context.Context, client avngen.Client, d protocore.ResourceData, id string) (*azureConnection, error) {
	connections, err := listConnections(ctx, client, d)
	if err != nil {
		return nil, err
	}
	return selectedConnection(connections, id, d.Get("private_endpoint_id").(string))
}

// Keep following the selected Aiven ID, including when a selector is added after import.
func selectedConnection(connections []azureConnection, id, endpointID string) (*azureConnection, error) {
	connection, err := connectionByID(connections, id)
	if err != nil {
		return nil, fmt.Errorf("%w. Verify private_endpoint_id and review a new Terraform plan before applying again", err)
	}
	if endpointID != "" && !strings.EqualFold(endpointID, connection.PrivateEndpointId) {
		return nil, errEndpointMismatch
	}
	return &connection, nil
}

// Read follows the saved Aiven ID even if the configured ARM ID has changed.
func connectionByID(connections []azureConnection, connectionID string) (azureConnection, error) {
	connection, err := protocore.FindOne(connections, func(i int) bool {
		return connections[i].PrivatelinkConnectionId == connectionID
	})
	if err != nil {
		return connection, fmt.Errorf("lookup privatelink_connection_id %q: %w", connectionID, err)
	}
	return connection, nil
}

// The approval build advances pending-user-approval -> user-approved -> connected.
// Only the IP assignment takes the connection to active.
func approveConnection(ctx context.Context, client avngen.Client, d protocore.ResourceData, connectionID string) error {
	ip := d.Get("endpoint_ip_address").(string)
	endpointID := d.Get("private_endpoint_id").(string)
	saved, _ := d.GetStateOk("privatelink_connection_id")
	approvalRequested := false
	return waitConnection(ctx, func() error {
		connections, err := listConnections(ctx, client, d)
		if err != nil {
			return err
		}
		connection, err := selectedConnection(connections, connectionID, endpointID)
		if err != nil {
			return err
		}
		// An existing binding needs no new selection. A create must still be
		// unambiguous when it adopts a connection without making a write.
		active := connection.State == privatelink.ConnectionStateTypeActive && (ip == "" || connection.UserIPAddress == ip)
		if len(connections) > 1 && !(active && saved == connectionID) {
			return fmt.Errorf("found %d: %w", len(connections), errMultipleConnections)
		}
		if active {
			return flattenConnection(d, *connection)
		}
		if ip == "" {
			return fmt.Errorf("connection %q is %s: %w", connectionID, connection.State, errIPRequired)
		}
		switch connection.State {
		case privatelink.ConnectionStateTypePendingUserApproval:
			// Never repeat an accepted approval while waiting for Azure.
			if !approvalRequested {
				if err := requestApproval(ctx, client, d, connectionID); err != nil {
					return err
				}
			}
			fallthrough
		case privatelink.ConnectionStateTypeUserApproved:
			approvalRequested = true
			return fmt.Errorf("%w %q: state is %s", errConnectionPending, connectionID, connection.State)
		case privatelink.ConnectionStateTypeActive:
			// Only the connection saved in the state gets another IP: a create has none.
			if saved != connectionID {
				return errActiveConnection
			}
			fallthrough
		case privatelink.ConnectionStateTypeConnected:
			return assignIP(ctx, client, d, *connection, ip)
		}
		return fmt.Errorf("unexpected state %q of Azure Private Link connection %q", connection.State, connectionID)
	})
}

func requestApproval(ctx context.Context, client avngen.Client, d protocore.ResourceData, id string) error {
	_, approveErr := client.ServicePrivatelinkAzureConnectionApproval(ctx, d.Get("project").(string), d.Get("service_name").(string), id)
	if approveErr == nil || !needsVerification(approveErr) {
		return approveErr
	}

	connection, err := readSelectedConnection(ctx, client, d, id)
	if err != nil {
		return errors.Join(approveErr, err)
	}
	switch connection.State {
	case privatelink.ConnectionStateTypeUserApproved,
		privatelink.ConnectionStateTypeConnected,
		privatelink.ConnectionStateTypeActive:
		return nil
	default:
		return approveErr
	}
}

func assignIP(ctx context.Context, client avngen.Client, d protocore.ResourceData, connection azureConnection, ip string) error {
	id := connection.PrivatelinkConnectionId
	active := func(c azureConnection) bool {
		return c.State == privatelink.ConnectionStateTypeActive && c.UserIPAddress == ip
	}
	out, updateErr := client.ServicePrivatelinkAzureConnectionUpdate(ctx, d.Get("project").(string), d.Get("service_name").(string), id,
		&privatelink.ServicePrivatelinkAzureConnectionUpdateIn{UserIPAddress: ip})
	if updateErr != nil && !needsVerification(updateErr) {
		return updateErr
	}
	// PUT returns the committed state. DNS and service configuration converge separately.
	if updateErr == nil && out != nil && out.PrivatelinkConnectionId == id && strings.EqualFold(out.PrivateEndpointId, connection.PrivateEndpointId) {
		connection.State = privatelink.ConnectionStateType(out.State)
		connection.UserIPAddress = out.UserIPAddress
		if active(connection) {
			return flattenConnection(d, connection)
		}
	}

	// Confirm only the ID we wrote, even if a second endpoint appeared in the meantime.
	confirmed, err := readSelectedConnection(ctx, client, d, id)
	if err != nil {
		return errors.Join(updateErr, err)
	}
	if active(*confirmed) {
		return flattenConnection(d, *confirmed)
	}
	if updateErr != nil {
		return updateErr
	}
	return fmt.Errorf("could not confirm IP assignment for Azure Private Link connection %q", id)
}

// A response can be lost after a commit, and a transport retry can turn it into a conflict.
func needsVerification(err error) bool {
	var apiErr avngen.Error
	if !errors.As(err, &apiErr) {
		// Transport failure or undecodable response.
		return true
	}
	if apiErr.Status == http.StatusConflict {
		// These conflicts can follow a committed write. A service or parent link
		// conflict is a definitive rejection. The API has no separate error codes.
		return apiErr.Message == "No changes to apply" || strings.HasPrefix(apiErr.Message, "Privatelink connection state is ")
	}
	return apiErr.Status < 400 || apiErr.Status == http.StatusRequestTimeout || apiErr.Status >= http.StatusInternalServerError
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

func readView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	// List is the only connection read endpoint. Refresh requires write permissions
	// and queues cloud changes, so it belongs only to Create and Update.
	connections, err := listConnections(ctx, client, d)
	if err != nil {
		return err
	}
	var connection azureConnection
	if connectionID, _ := d.Get("privatelink_connection_id").(string); connectionID != "" {
		connection, err = connectionByID(connections, connectionID)
		if errors.Is(err, protocore.ErrNotFound) && len(connections) > 0 {
			protocore.AddWarning(ctx, "The saved Azure Private Link connection disappeared",
				"Another connection is visible. Verify private_endpoint_id before applying. Without it, a new approval can grant access to a different endpoint.")
		}
	} else {
		// An import names no connection: the service must have exactly one.
		connection, err = protocore.FindOne(connections, func(int) bool { return true })
		if errors.Is(err, protocore.ErrMultiple) {
			err = fmt.Errorf("found %d: %w", len(connections), errMultipleConnections)
		}
	}
	if err != nil {
		return err
	}
	if connection.State == privatelink.ConnectionStateTypePendingUserApproval && connection.UserIPAddress != "" {
		protocore.AddWarning(ctx, "The Azure private endpoint needs approval again",
			"The IP address was retained from an earlier connection. Verify the Azure endpoint ID, then run terraform apply -replace=ADDRESS with the address of this approval resource.")
	}
	return flattenConnection(d, connection)
}

func flattenConnection(d protocore.ResourceData, connection azureConnection) error {
	// Aiven and AzureRM can spell the same ARM ID differently. Keep the configured spelling.
	endpointID := connection.PrivateEndpointId
	if current := d.Get("private_endpoint_id").(string); strings.EqualFold(current, endpointID) {
		endpointID = current
	}
	values := map[string]any{
		// Older SDK imports stored these only in the composite ID. Get recovers its parts.
		"project":                   d.Get("project").(string),
		"service_name":              d.Get("service_name").(string),
		"private_endpoint_id":       endpointID,
		"privatelink_connection_id": connection.PrivatelinkConnectionId,
		"state":                     string(connection.State),
	}
	// SDKv2 imports stored a missing IP as "". Flatten converts "" to null,
	// so leave an absent address alone unless Aiven cleared a previous IP.
	if connection.UserIPAddress != "" || d.Get("endpoint_ip_address") != "" {
		values["endpoint_ip_address"] = connection.UserIPAddress
	}
	return d.Flatten(values)
}
