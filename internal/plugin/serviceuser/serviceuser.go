// Package serviceuser holds logic shared by the Aiven service user resources
// (aiven_kafka_user, aiven_pg_user, aiven_mysql_user, aiven_opensearch_user, aiven_valkey_user).
//
// All of them are backed by the same generic service-user API
// (ServiceUserCreate/Get/Delete + ServiceUserCredentialsModify), so the create
// flow and password/credentials handling are identical. Update also sets the
// access control hoisted from access_control (e.g. pg_allow_replication).
// README.md has the password rules.
package serviceuser

import (
	"context"
	"errors"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// Create creates the user, applying the given expand modifiers, then runs ResetPassword.
func Create(ctx context.Context, client avngen.Client, d protocore.ResourceData, expandMods ...protocore.MapModifier) error {
	var req service.ServiceUserCreateIn
	if err := d.Expand(&req, expandMods...); err != nil {
		return err
	}

	_, err := client.ServiceUserCreate(ctx, d.Get("project").(string), d.Get("service_name").(string), &req)
	created := err == nil
	// A retried create the API applied, see protocore.AlreadyExistsConflict: the password reset must still run.
	if err != nil && !protocore.IsAlreadyExists(err) {
		return err
	}

	err = ResetPassword(ctx, client, d)
	if err != nil && created {
		// The ID saves the user as tainted, so the next apply replaces it.
		// A user that already existed may be someone else's.
		return errors.Join(err, d.SetID(
			d.Get("project").(string),
			d.Get("service_name").(string),
			d.Get("username").(string),
		))
	}
	return err
}

// Update runs SetAccessControl, then ResetPassword.
func Update(ctx context.Context, client avngen.Client, d protocore.ResourceData, expandMods ...protocore.MapModifier) error {
	sent, err := SetAccessControl(ctx, client, d, expandMods...)
	if err != nil {
		return err
	}

	err = ResetPassword(ctx, client, d)
	if sent && errors.Is(err, protocore.ErrNoChanges) {
		// The access control was sent
		return nil
	}
	return err
}

// SetAccessControl sends the whole access_control object if any field hoisted from it changed.
// Reports whether it was sent.
func SetAccessControl(ctx context.Context, client avngen.Client, d protocore.ResourceData, expandMods ...protocore.MapModifier) (bool, error) {
	if !d.HasChangeHoisted(AccessControlField) {
		return false, nil
	}

	var plan service.ServiceUserCredentialsModifyIn
	if err := d.Expand(&plan, expandMods...); err != nil {
		return false, err
	}

	// The plan may hold other request fields, e.g. MySQL authentication
	req := service.ServiceUserCredentialsModifyIn{
		Operation:     service.ServiceUserCredentialsModifyOperationTypeSetAccessControl,
		AccessControl: plan.AccessControl,
	}
	_, err := client.ServiceUserCredentialsModify(ctx, d.Get("project").(string), d.Get("service_name").(string), d.Get("username").(string), &req)
	return err == nil, err
}

// AccessControlField is the API object whose children the definitions hoist, e.g. "pg_allow_replication".
const AccessControlField = "access_control"

// ResetPassword sends the password, and the authentication if the resource has it (aiven_mysql_user).
// The API generates a password if none is sent.
// Returns ErrNoChanges on update when neither has changed.
func ResetPassword(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	password := d.Get("password").(string)
	if password == protocore.Redacted {
		// Not a real password, never send it. With `ignore_changes = [password]`,
		// Terraform copies it from the state to the plan.
		password = ""
	}
	req := &service.ServiceUserCredentialsModifyIn{
		Operation:   service.ServiceUserCredentialsModifyOperationTypeResetCredentials,
		NewPassword: util.NilIfZero(password, d.Get("password_wo").(string)),
	}
	if _, ok := d.Schema().Properties["authentication"]; ok {
		req.Authentication = service.AuthenticationType(d.Get("authentication").(string))
	}

	if d.IsNewResource() {
		if req.NewPassword == nil && req.Authentication == "" {
			// The API has generated the password already, the RefreshState phase reads it.
			return nil
		}
	} else {
		if !resetsPassword(d) {
			return protocore.ErrNoChanges
		}

		if req.NewPassword == nil {
			// U4: only the authentication changes. The API generates a password if the state has none.
			if current, _ := d.GetStateOk("password"); current != protocore.Redacted {
				req.NewPassword = util.NilIfZero(current.(string))
			}
		}
	}

	_, err := client.ServiceUserCredentialsModify(ctx, d.Get("project").(string), d.Get("service_name").(string), d.Get("username").(string), req)
	return err
}

// resetsPassword reports whether an update resets the password, see the U rows of README.md.
// An unknown password is no change: the config doesn't have it, and another field changes.
func resetsPassword(d protocore.ResourceData) bool {
	if _, known := d.GetOk("password"); known && d.HasChange("password") || d.HasChange("password_wo_version") {
		return true
	}
	_, ok := d.Schema().Properties["authentication"]
	return ok && d.Get("authentication").(string) != "" && d.HasChange("authentication")
}

// PasswordFlatten is a MapModifier that sets the password to store, see README.md.
// It stores "" as null. After a create or a reset, it fails on "" with ErrRefreshStateDesired to repeat the read.
func PasswordFlatten(d protocore.ResourceData, dto map[string]any) error {
	if _, ok := d.Schema().Properties["password_wo_version"]; ok && d.Get("password_wo_version").(int) != 0 {
		dto["password"] = ""
		return nil
	}

	password, _ := dto["password"].(string)
	if d.HasPlan() {
		// The create has set the ID by now, but only in the plan
		_, exists := d.GetStateOk("id")
		if password == "" && (!exists || resetsPassword(d)) {
			return fmt.Errorf("%w: password is not available yet", protocore.ErrRefreshStateDesired)
		}
		if planned := d.Get("password").(string); planned != "" {
			dto["password"] = planned
			return nil
		}
	}

	if current, ok := d.GetStateOk("password"); ok && password == protocore.Redacted {
		password = current.(string)
	}
	dto["password"] = password
	return nil
}
