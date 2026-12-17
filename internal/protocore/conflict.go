package protocore

import (
	"fmt"
	"strings"
)

// checksExisting reports whether Create checks and claims the identity, see AlreadyExistsConflict.
func (r *Resource) checksExisting() bool {
	return r.AlreadyExists == AlreadyExistsConflict
}

func (r *Resource) conflictKey(d ResourceData) string {
	values := make([]string, 0, 1+len(r.IdentityFields))
	values = append(values, r.TypeName)
	for _, name := range r.IdentityFields {
		values = append(values, fmt.Sprint(d.Get(name)))
	}
	// Quoted, so empty values or ones with separators don't collide.
	return fmt.Sprintf("%q", values)
}

func (r *Resource) conflictError(d ResourceData) error {
	fields := make([]string, len(r.IdentityFields))
	for i, name := range r.IdentityFields {
		fields[i] = fmt.Sprintf("%s=%v", name, d.Get(name))
	}
	return fmt.Errorf("%s %s: %w", r.TypeName, strings.Join(fields, ", "), ErrConflict)
}

// claimConflict claims the identity of d, or fails with ErrConflict when it's taken.
func (c *Cache) claimConflict(r *Resource, d ResourceData) error {
	if _, taken := c.conflicts.LoadOrStore(r.conflictKey(d), struct{}{}); taken {
		return r.conflictError(d)
	}
	return nil
}

func (c *Cache) releaseConflict(r *Resource, d ResourceData) {
	if r.checksExisting() {
		c.conflicts.Delete(r.conflictKey(d))
	}
}
