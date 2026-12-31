package protocore

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	avngen "github.com/aiven/go-client-codegen"
)

// View calls the API for one operation of a resource.
type View func(ctx context.Context, client avngen.Client, d ResourceData) error

// Resource describes a resource or a data source for every tool, see Hub.
// The generator builds it from the manifest in definitions/.
type Resource struct {
	// TypeName is the manifest name, e.g. "aiven_organization_address".
	TypeName string
	Schema   *Schema

	// DataSource types have Read only, and Data reads them from the config, see Data.IsDataSource.
	DataSource bool

	// Beta types are gated by each tool, e.g. Terraform requires `PROVIDER_AIVEN_ENABLE_BETA`.
	// The hub doesn't read it.
	Beta bool

	// IdentityFields build the string ID: ["project", "service_name"] gives "my-project/my-service".
	IdentityFields []string

	// IdentityFieldsOptional are the trailing IdentityFields that may be unset.
	// Unset ones are left out of the ID: "foo/bar" instead of "foo/bar/baz".
	IdentityFieldsOptional []string

	// Create and Update must not call Read: the lifecycle reads after them, see RefreshState.
	// Update isn't called when nothing but the timeouts changed, see ResourceData.IsUnchanged.
	// It returns ErrNoChanges when the change needs no request, e.g., a reformatted schema.
	// Delete may return 404: the client retries a Delete the API applied.
	Create, Read, Update, Delete View

	// ValidateConfig checks the input against the API, e.g. that a referenced entity exists.
	// It may run before the tool has the plan or state, see Hub.Validate.
	ValidateConfig View

	// ModifyPlan checks and adjusts the plan of a write before it runs, e.g. it refuses fewer
	// partitions. Terraform runs it in its plan. It must not write: a plan changes nothing.
	ModifyPlan func(ctx context.Context, client avngen.Client, d PlanData) error

	// RefreshState configures the Read after Create and Update. Nil reads until the resource is visible.
	RefreshState *RefreshStateOptions

	// RefreshStateCheck validates the state the refresh read, for conditions RefreshState can't express.
	// An error wrapping ErrRefreshStateDesired polls again; any other error stops the refresh:
	//
	//	if d.Get("password").(string) == "" {
	//		return fmt.Errorf("%w: password is not available yet", protocore.ErrRefreshStateDesired)
	//	}
	//
	// Runs only after Create and Update, never on a plain Read.
	RefreshStateCheck func(d ResourceData) error

	// RefreshStateDisabled skips the Read after Create and Update, except after a Create that
	// adopted the resource on a 409: its state comes only from the Read.
	RefreshStateDisabled bool

	// DeleteState polls Read after Delete when non-nil, see DeleteStateOptions.
	DeleteState *DeleteStateOptions

	// RemoveMissing is for a resource the API may delete on its own, e.g. a database of a service
	// that was powered off and on again: Hub.Read returns gone when it's missing.
	RemoveMissing bool

	// AlreadyExists is what Create does when the resource exists.
	AlreadyExists AlreadyExists

	// CheckConflict checks for an existing object when a normal Read can't distinguish
	// it from an empty collection. On success Create claims the identity in the cache
	// as with AlreadyExistsConflict. AlreadyExists still decides how to handle a 409.
	CheckConflict View

	// RequireServiceReady lists the accepted service types, e.g. ["kafka"]: Create, Read and Update
	// then check the service with CheckServiceReady, and Read retries a few 404s, see WithoutNotFoundRetry.
	// Requires `project` and `service_name` string attributes.
	RequireServiceReady []string
}

// RefreshStateOptions configure the Read after Create and Update. 404 and 403 are retried until the
// resource is visible. Empty options then complete; otherwise Attribute must reach one of Desired.
type RefreshStateOptions struct {
	// Attribute is checked after Read.
	Attribute string
	// Desired values complete the refresh.
	Desired []string
	// Failed values stop it with ErrRefreshStateFailed.
	Failed []string

	// Delay is waited out before the first Read, to let the backend catch up.
	Delay time.Duration

	// RetryDelay is the delay between Read attempts. Zero means 5s.
	RetryDelay time.Duration
}

// DeleteStateOptions configure the delete poller: Delete is issued until it succeeds once, then
// Read is polled until 404 or Attribute reaches one of Desired. Empty Desired waits for 404.
type DeleteStateOptions struct {
	Attribute string
	Desired   []string

	// RetryDelay is the delay between attempts. Zero means 5s.
	RetryDelay time.Duration
}

// AlreadyExists is what Create does when the resource exists.
type AlreadyExists int

const (
	// AlreadyExistsFail fails Create on a 409 Conflict.
	AlreadyExistsFail AlreadyExists = iota

	// AlreadyExistsAdopt is for an idempotent Create, e.g. a one-shot provisioning action: any 409
	// adopts the existing entity, and a failed Create or post-Create refresh saves nothing, so the
	// next run adopts it too instead of replacing a half-created resource.
	// Doesn't work for server-assigned IDs: a 409 has no response to read the ID from.
	AlreadyExistsAdopt

	// AlreadyExistsUpsert is for a Create the API applies to an existing entity, e.g. a schema
	// registration: its 409s fail, and a failed Create or post-Create refresh saves nothing, so a
	// replacement can't delete the entity's history.
	AlreadyExistsUpsert

	// AlreadyExistsConflict fails Create with ErrConflict when Read finds the resource by its identity
	// fields, unless it's in a DeleteState.Desired state, or when another resource of the type claimed
	// them in the Cache. A Create claims them, even if it fails, as it may have made the resource,
	// e.g. before a later call of the view failed. Delete releases them, as does a Read that finds the
	// resource gone.
	// After the check, an "already exists" 409 adopts the resource: the client retried a Create the
	// API applied, or another client made it in between. Such a 409 from any call of Create adopts,
	// skipping the calls after it; any other 409 fails.
	AlreadyExistsConflict
)

// NewData builds the data for r: the schema, identity fields and DataSource come from r,
// the plan, state and config from opts.
func (r *Resource) NewData(opts ...DataOpt) (*Data, error) {
	base := []DataOpt{WithIdentityFieldsOptional(r.IdentityFieldsOptional)}
	if r.DataSource {
		base = append(base, WithIsDataSource())
	}
	return NewData(r.Schema, r.IdentityFields, append(base, opts...)...)
}

// Check returns the first option that contradicts the others or names a field missing in Schema.
func (r *Resource) Check() error {
	refresh, del := r.RefreshState, r.DeleteState
	var problem string
	switch {
	case r.Schema == nil:
		problem = "Schema is required"
	case r.Read == nil:
		problem = "Read is required"
	case !r.DataSource && r.Create == nil:
		problem = "Create is required"
	case r.DataSource && (r.Create != nil || r.Update != nil || r.Delete != nil):
		problem = "a DataSource has no Create, Update or Delete"
	case r.DataSource && r.CheckConflict != nil:
		problem = "a DataSource can't check for create conflicts"
	case r.DataSource && r.RemoveMissing:
		problem = "a DataSource can't be RemoveMissing: there is no state to remove it from"
	case del != nil && r.Delete == nil:
		problem = "DeleteState requires Delete"
	case refresh != nil && (refresh.Attribute != "" || refresh.Failed != nil || refresh.Desired != nil) && len(refresh.Desired) == 0:
		problem = fmt.Sprintf("refresh state condition for %q has no desired values", refresh.Attribute)
	case refresh != nil && len(refresh.Desired) > 0 && refresh.Attribute == "":
		problem = "refresh state condition has no attribute"
	case del != nil && len(del.Desired) > 0 && del.Attribute == "":
		problem = "delete state condition has no attribute"
	case r.CheckConflict != nil && len(r.IdentityFields) == 0:
		problem = "CheckConflict requires IdentityFields"
	case r.checksExisting() && len(r.IdentityFields) == 0:
		problem = "AlreadyExists requires IdentityFields"
	default:
		problem = r.checkFields()
	}
	if problem == "" {
		return nil
	}
	return fmt.Errorf("%s: %s", r.TypeName, problem)
}

// checkFields returns the first field the options name that Schema doesn't have.
func (r *Resource) checkFields() string {
	fields := map[string][]string{
		"ResourceData.ID": {idField},
		"IdentityFields":  r.IdentityFields,
	}
	if r.RefreshState != nil && r.RefreshState.Attribute != "" {
		fields["RefreshState.Attribute"] = []string{r.RefreshState.Attribute}
	}
	if r.DeleteState != nil && r.DeleteState.Attribute != "" {
		fields["DeleteState.Attribute"] = []string{r.DeleteState.Attribute}
	}
	if len(r.RequireServiceReady) > 0 {
		fields["RequireServiceReady"] = []string{"project", "service_name"}
	}
	for _, option := range slices.Sorted(maps.Keys(fields)) {
		for _, name := range fields[option] {
			if _, ok := r.Schema.Properties[name]; !ok {
				return fmt.Sprintf("%s names %q, which Schema doesn't have", option, name)
			}
		}
	}
	for _, name := range r.IdentityFieldsOptional {
		if !slices.Contains(r.IdentityFields, name) {
			return fmt.Sprintf("IdentityFieldsOptional names %q, which IdentityFields doesn't have", name)
		}
	}
	for _, t := range r.RequireServiceReady {
		if !slices.Contains(serviceTypes, t) {
			return fmt.Sprintf("RequireServiceReady names %q, which isn't a service type", t)
		}
	}
	return ""
}

func MustParseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		panic(fmt.Errorf("failed to parse duration: %w", err))
	}
	return d
}

// Equal compares an API value with a configured one as text, dereferencing pointers:
// an enum matches its string, and 7 matches "7". nil, or a nil pointer, matches only nil.
func Equal(a, b any) bool {
	a, b = deref(a), deref(b)
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

// deref returns what a points to, nil for a nil pointer, or a itself.
func deref(a any) any {
	v := reflect.ValueOf(a)
	if v.Kind() != reflect.Pointer {
		return a
	}
	if v.IsNil() {
		return nil
	}
	return v.Elem().Interface()
}
