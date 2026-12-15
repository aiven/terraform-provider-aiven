package protocore

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	avngen "github.com/aiven/go-client-codegen"
)

// on binds r to the client and cache for one operation.
func (h *Hub) on(r *Resource) *lifecycle {
	return &lifecycle{
		client:        h.client,
		r:             r,
		cache:         h.cache,
		retryNotFound: h.retryNotFound,
	}
}

// lifecycle runs one operation of r.
type lifecycle struct {
	client        avngen.Client
	r             *Resource
	cache         *Cache
	retryNotFound bool
}

// run calls fn with ctx bounded by the timeout of op, see [WithTimeout], and returns its error as fail does.
func (g *lifecycle) run(ctx context.Context, d ResourceData, op Timeout, fn func(context.Context) error) error {
	ctx, cancel, err := WithTimeout(ctx, d, op)
	if err != nil {
		return g.fail(d, err)
	}
	defer cancel()
	return g.fail(d, withCtxErr(ctx, fn(ctx)))
}

// withCtxErr adds ctx.Err() to an error that ctx's end caused but doesn't wrap, so kindOf tells a
// cancel: net/http and poll return the cause, and signal.NotifyContext's doesn't wrap context.Canceled.
func withCtxErr(ctx context.Context, err error) error {
	if ctx.Err() == nil || errors.Is(err, ctx.Err()) || !errors.Is(err, context.Cause(ctx)) {
		return err
	}
	return fmt.Errorf("%w: %w", err, ctx.Err())
}

// fail returns err as an *Error with the resource it's about.
// A Kind set inside err, e.g. KindRefreshFailed, wins over the one of its cause.
func (g *lifecycle) fail(d ResourceData, err error) error {
	if err == nil {
		return nil
	}
	e := &Error{
		Kind:     kindOf(err),
		TypeName: g.r.TypeName,
		ID:       d.ID(),
		Fields:   make(map[string]string),
		Err:      err,
	}
	var inner *Error
	if errors.As(err, &inner) {
		e.Kind = inner.Kind
	}
	for _, name := range g.r.IdentityFields {
		if v, ok := d.GetOk(name); ok {
			e.Fields[name] = fmt.Sprint(v)
		}
	}
	return e
}

func (g *lifecycle) create(ctx context.Context, d ResourceData, checkpoint Checkpoint) error {
	if checkpoint == nil {
		checkpoint = func() {}
	}
	if err := g.checkCreate(ctx, d); err != nil {
		return err
	}

	// A saved half-created resource is replaced on the next run. Adopting and upserting resources
	// save none, so the next run creates them again.
	mode := g.r.AlreadyExists
	keep := mode != AlreadyExistsAdopt && mode != AlreadyExistsUpsert
	err := g.r.Create(ctx, g.client, d)
	adopted := mode == AlreadyExistsAdopt && isConflict(err) || mode == AlreadyExistsConflict && IsAlreadyExists(err)
	if err != nil && !adopted {
		// A failed Create call made the resource only if the create response set the ID.
		if keep && d.ID() != "" {
			checkpoint()
		}
		return err
	}

	if g.r.RefreshStateDisabled && !adopted {
		return nil
	}
	// Checkpoint before the refresh: a failed Read may leave partial data in d.
	saved := keep && g.ensureID(d)
	if saved {
		checkpoint()
	}
	if err := g.refreshState(ctx, d); err != nil {
		// A Read may set a server-assigned ID the first save didn't have.
		if keep && !saved && g.ensureID(d) {
			checkpoint()
		}
		return &Error{Kind: KindRefreshFailed, Err: err}
	}
	return nil
}

// checkCreate fails if Create can't make d: the service isn't ready, or the resource exists.
// Otherwise it claims the identity, see AlreadyExistsConflict.
func (g *lifecycle) checkCreate(ctx context.Context, d ResourceData) error {
	if err := g.checkServiceReady(ctx, d); err != nil {
		return err
	}
	if !g.r.checksExisting() {
		return nil
	}
	// Claims last: a failed read would keep the keys and fail the next Create with ErrConflict.
	if err := g.checkMissing(ctx, d); err != nil {
		return err
	}
	return g.cache.claimConflict(g.r, d)
}

// checkMissing fails with ErrConflict if Read finds the resource by its identity fields, unless it's
// deleted, see AlreadyExistsConflict. It reads a copy of them, so d keeps the plan, and skips the 404 retry:
// a new resource is missing.
func (g *lifecycle) checkMissing(ctx context.Context, d ResourceData) error {
	state := make(map[string]any, len(g.r.IdentityFields))
	for _, name := range g.r.IdentityFields {
		if v, ok := d.GetOk(name); ok {
			state[name] = v
		}
	}
	existing, err := g.r.NewData(WithState(state))
	if err != nil {
		return err
	}
	if err := SetIDFromFields(existing, g.r.IdentityFields, g.r.IdentityFieldsOptional); err != nil {
		return err
	}
	err = g.r.Read(ctx, g.client, existing)
	switch {
	case IsNotFound(err):
		return nil
	case err != nil:
		return fmt.Errorf("checking %s for conflicts: %w", g.r.TypeName, err)
	case g.r.DeleteState.deleted(existing):
		return nil
	}
	return g.r.conflictError(d)
}

// ensureID reports whether d has a complete ID that is safe to save. Create views without a
// response rely on Read to set the ID, though every part of it is known from the input.
func (g *lifecycle) ensureID(d ResourceData) bool {
	return d.ID() != "" || (SetIDFromFields(d, g.r.IdentityFields, g.r.IdentityFieldsOptional) == nil && d.ID() != "")
}

// read returns gone for a missing RemoveMissing resource, see Hub.Read.
func (g *lifecycle) read(ctx context.Context, d ResourceData) (gone bool, err error) {
	if err := g.checkServiceReady(ctx, d); err != nil {
		return false, err
	}
	read := g.r.Read
	if len(g.r.RequireServiceReady) > 0 && g.retryNotFound {
		read = retryNotFound(read, readNotFoundRetryDelay)
	}
	err = read(ctx, g.client, d)
	// A canceled retry still wraps the last 404, but the resource may just not be visible yet.
	if g.r.RemoveMissing && IsNotFound(err) && ctx.Err() == nil {
		// Deleted outside the tool: the next Create may make it again.
		g.cache.releaseConflict(g.r, d)
		return true, nil
	}
	return false, err
}

// update returns changed = false when the Update view has nothing to send, see Hub.Update.
// Only the view's ErrNoChanges counts: after the write, it's a plain error.
func (g *lifecycle) update(ctx context.Context, d ResourceData, checkpoint Checkpoint) (changed bool, err error) {
	if checkpoint == nil {
		checkpoint = func() {}
	}
	// Terraform plans a replacement instead, so it never gets here.
	if path := changedForceNew(g.r.Schema, d, ""); path != "" {
		return false, fmt.Errorf("%w: %s: can't be changed after creation", ErrInvalid, path)
	}
	if err := g.checkServiceReady(ctx, d); err != nil {
		return false, err
	}

	// Some resources have only "virtual" fields, e.g. "termination_protection", with no API call.
	if g.r.Update != nil {
		err := g.r.Update(ctx, g.client, d)
		if errors.Is(err, ErrNoChanges) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}

	if g.r.RefreshStateDisabled {
		return true, nil
	}

	// The API applied the update: save it before the refresh, which may leave partial data in d.
	checkpoint()
	if err := g.refreshState(ctx, d); err != nil {
		return false, &Error{Kind: KindRefreshFailed, Err: err}
	}
	return true, nil
}

func (g *lifecycle) delete(ctx context.Context, d ResourceData) error {
	if g.r.Delete == nil {
		g.cache.releaseConflict(g.r, d)
		return nil
	}

	var err error
	if g.r.DeleteState != nil {
		err = g.deleteState(ctx, d)
	} else {
		err = g.r.Delete(ctx, g.client, d)
	}
	if err != nil && (errors.Is(err, ErrDeleteStateFailed) || !IsNotFound(err)) {
		return err
	}
	g.cache.releaseConflict(g.r, d)
	return nil
}

func (g *lifecycle) checkServiceReady(ctx context.Context, d ResourceData) error {
	if len(g.r.RequireServiceReady) == 0 {
		return nil
	}
	return g.cache.CheckServiceReady(
		ctx,
		g.client,
		d.Get("project").(string),
		d.Get("service_name").(string),
		g.r.RequireServiceReady...,
	)
}

const (
	readNotFoundRetries    = 2
	readNotFoundRetryDelay = 5 * time.Second
)

// retryNotFound retries read on 404 for RequireServiceReady resources: right after
// creation, the API may not return them yet due to eventual consistency. See WithoutNotFoundRetry.
func retryNotFound(read View, delay time.Duration) View {
	return func(ctx context.Context, client avngen.Client, d ResourceData) error {
		retries := readNotFoundRetries
		return poll(ctx, delay, func(ctx context.Context) (pollResult, error) {
			err := read(ctx, client, d)
			switch {
			case err == nil:
				return pollDone, nil
			case IsNotFound(err) && retries > 0:
				retries--
				return pollRetry, err
			}
			return pollFail, err
		})
	}
}

// changedForceNew returns the first ForceNew field d changes. It looks into objects, but not into
// lists, sets or maps of them.
func changedForceNew(s *Schema, d ResourceData, path string) string {
	for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
		prop, key := s.Properties[name], joinPath(path, name)
		switch {
		case prop.ForceNew && d.HasChange(key):
			return key
		case prop.IsObject:
			if changed := changedForceNew(prop.Items, d, key+".0"); changed != "" {
				return changed
			}
		}
	}
	return ""
}
