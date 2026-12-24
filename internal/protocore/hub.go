package protocore

import (
	"context"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
)

// Hub runs the operations of every [Resource] of a tool; every adapter connects to it. Each
// tool builds [ResourceData] from its own plan/state/input, see [Resource.NewData], and maps
// errors to its own diagnostics.
// Every method returns its errors as an [*Error]. What a successful operation did, e.g. nothing to
// update, is a result, not an error:
//
//	changed, err := h.Update(ctx, r, d, checkpoint)
//	switch {
//	case err != nil: // failed
//	case !changed: // nothing to send: keep the stored values
//	default: // store d
//	}
type Hub struct {
	client        avngen.Client
	cache         *Cache
	retryNotFound bool
}

// Option configures a [Hub] for the whole process, see [New].
type Option func(*Hub)

// WithoutNotFoundRetry makes Read report a missing resource at once. By default, Read retries a few
// 404s of a [Resource.RequireServiceReady] resource, which the API may not show right after its
// creation.
func WithoutNotFoundRetry() Option {
	return func(h *Hub) {
		h.retryNotFound = false
	}
}

// New returns the Hub every resource of the tool shares, so they share the cache too.
// A nil cache is a private one. The resources aren't checked here: check each with
// [Resource.Check] when the tool loads it.
func New(client avngen.Client, cache *Cache, opts ...Option) *Hub {
	if cache == nil {
		cache = &Cache{}
	}
	h := &Hub{client: client, cache: cache, retryNotFound: true}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// Validate checks the input against the schema rules, see [Schema.Check], then against the API with
// [Resource.ValidateConfig], if set, e.g. that a referenced entity exists. Without a client, e.g. before
// Terraform configures the provider, it checks only the rules.
func (h *Hub) Validate(ctx context.Context, r *Resource, d ResourceData) error {
	if err := r.Schema.Check(d.RawConfig()); err != nil {
		return h.on(r).fail(d, fmt.Errorf("%w: %w", ErrInvalid, err))
	}
	if r.ValidateConfig == nil || h.client == nil {
		return nil
	}
	return h.on(r).run(ctx, d, TimeoutRead, func(ctx context.Context) error {
		return r.ValidateConfig(ctx, h.client, d)
	})
}

// Create checks service readiness, handles [AlreadyExists], and polls [RefreshStateOptions].
// checkpoint runs once the resource exists but a later step may still fail.
func (h *Hub) Create(ctx context.Context, r *Resource, d ResourceData, checkpoint Checkpoint) error {
	g := h.on(r)
	return g.run(ctx, d, TimeoutCreate, func(ctx context.Context) error {
		return g.create(ctx, d, checkpoint)
	})
}

// ModifyPlan runs [Resource.ModifyPlan] alone, within the read timeout: Terraform's plan, whose
// checks run at apply. A resource without one leaves d as it is.
func (h *Hub) ModifyPlan(ctx context.Context, r *Resource, d PlanData) error {
	if r.ModifyPlan == nil {
		return nil
	}
	g := h.on(r)
	return g.run(ctx, d, TimeoutRead, func(ctx context.Context) error {
		return r.ModifyPlan(ctx, g.client, d)
	})
}

// Read reads the resource into d. gone is true when the resource is missing and
// [Resource.RemoveMissing] is set: the tool forgets it, e.g. Terraform plans to create it again.
func (h *Hub) Read(ctx context.Context, r *Resource, d ResourceData) (gone bool, err error) {
	g := h.on(r)
	err = g.run(ctx, d, TimeoutRead, func(ctx context.Context) (err error) {
		gone, err = g.read(ctx, d)
		return err
	})
	return gone, err
}

// Update sends the changes of d. changed is false when there was nothing to send, see
// [ErrNoChanges]: the API wasn't called, and the tool keeps the stored values.
func (h *Hub) Update(ctx context.Context, r *Resource, d ResourceData, checkpoint Checkpoint) (changed bool, err error) {
	g := h.on(r)
	err = g.run(ctx, d, TimeoutUpdate, func(ctx context.Context) (err error) {
		changed, err = g.update(ctx, d, checkpoint)
		return err
	})
	return changed && err == nil, err
}

// Delete ignores a missing resource (404) and polls [DeleteStateOptions].
func (h *Hub) Delete(ctx context.Context, r *Resource, d ResourceData) error {
	g := h.on(r)
	return g.run(ctx, d, TimeoutDelete, func(ctx context.Context) error {
		return g.delete(ctx, d)
	})
}

// Checkpoint persists the operation's data mid-operation. Terraform uses it to keep a
// half-created resource in state; Create runs it once the resource exists, before any refresh.
// A nil Checkpoint does nothing.
type Checkpoint func()
