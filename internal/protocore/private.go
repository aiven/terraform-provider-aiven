package protocore

import (
	"bytes"
	"context"
)

// PrivateState is the Terraform private state of a resource: values kept with it that the
// user doesn't see. Views reach it through GetPrivate and SetPrivate.
type PrivateState interface {
	GetKey(ctx context.Context, key string) ([]byte, error)
	SetKey(ctx context.Context, key string, value []byte) error
}

type privateKey struct{}

// WithPrivateState returns ctx whose GetPrivate and SetPrivate use p.
func WithPrivateState(ctx context.Context, p PrivateState) context.Context {
	return context.WithValue(ctx, privateKey{}, p)
}

// GetPrivate reads a private value. Without private state, e.g. outside Terraform, it's nil.
func GetPrivate(ctx context.Context, key string) ([]byte, error) {
	if p, ok := ctx.Value(privateKey{}).(PrivateState); ok {
		return p.GetKey(ctx, key)
	}
	return nil, nil
}

// SetPrivate stores a private value. Without private state, e.g. outside Terraform, it does nothing.
func SetPrivate(ctx context.Context, key string, value []byte) error {
	if p, ok := ctx.Value(privateKey{}).(PrivateState); ok {
		return p.SetKey(ctx, key, value)
	}
	return nil
}

// PrivateValues is a PrivateState in memory, for tests.
type PrivateValues map[string][]byte

func (p PrivateValues) GetKey(_ context.Context, key string) ([]byte, error) {
	return bytes.Clone(p[key]), nil
}

func (p PrivateValues) SetKey(_ context.Context, key string, value []byte) error {
	p[key] = bytes.Clone(value)
	return nil
}
