package protocore

import (
	"strings"
	"sync"
	"time"

	"github.com/aiven/go-client-codegen/handler/service"
)

// serviceTTL is how long CheckServiceReady trusts a service it read. Someone may power it off
// meanwhile, e.g. in the console. A powered-off service isn't cached at all, so powering it on
// takes effect at once.
const serviceTTL = 30 * time.Second

// Cache keeps what operations learn from the API between calls: the services
// CheckServiceReady reads and the identities Create claims. Claims last as long as the
// Cache, so a tool keeps one per run: Terraform has one per process and shares it with its SDK
// resources.
// The zero value is ready to use.
type Cache struct {
	services  doOnce[*service.ServiceGetOut]
	conflicts sync.Map

	// now is time.Now, or a fake clock in tests.
	now func() time.Time
}

// SharedCache is the provider's Cache. The SDK service resources keep its services fresh,
// so the Plugin Framework resources on them see a new service and its power state.
var SharedCache = &Cache{}

func (c *Cache) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// StoreService caches s for CheckServiceReady, e.g. after the service is created or updated.
func (c *Cache) StoreService(project, serviceName string, s *service.ServiceGetOut) {
	if s.State == service.ServiceStateTypePoweroff {
		c.ForgetService(project, serviceName)
		return
	}
	c.services.Store(s, c.clock(), project, serviceName)
}

// ForgetService makes CheckServiceReady read the service again, e.g. after it's deleted.
func (c *Cache) ForgetService(project, serviceName string) {
	c.services.Forget(project, serviceName)
}

// doOnce is sync.Once per key whose result expires: Do calls fn once while its result is fresh.
// Errors aren't cached, so the next call retries.
type doOnce[T any] struct {
	mutexes sync.Map
	results sync.Map // key -> stamped[T]
}

// stamped is a result and the time it was cached.
type stamped[T any] struct {
	val T
	at  time.Time
}

// Do returns the result cached for key less than maxAge ago, else calls fn. fn tells whether to cache
// its result, stamped when it returns; a result it doesn't keep also drops the cached one. All of it
// runs under the key's lock, so a concurrent Store is never lost.
//
//	s, err := d.Do(time.Minute, time.Now, func() (*Service, bool, error) {
//		s, err := read()
//		return s, err == nil && s.Running, err // cache only a running service
//	}, "project", "service")
func (d *doOnce[T]) Do(maxAge time.Duration, now func() time.Time, fn func() (T, bool, error), key ...string) (T, error) {
	k, unlock := d.lock(key)
	defer unlock()
	if v, ok := d.results.Load(k); ok && now().Sub(v.(stamped[T]).at) < maxAge {
		return v.(stamped[T]).val, nil
	}
	val, keep, err := fn()
	switch {
	case err != nil:
	case keep:
		d.results.Store(k, stamped[T]{val: val, at: now()})
	default:
		d.results.Delete(k)
	}
	return val, err
}

// Store caches val for key at now, so later Do calls skip fn.
func (d *doOnce[T]) Store(val T, now time.Time, key ...string) {
	k, unlock := d.lock(key)
	defer unlock()
	d.results.Store(k, stamped[T]{val: val, at: now})
}

func (d *doOnce[T]) Forget(key ...string) {
	k, unlock := d.lock(key)
	defer unlock()
	d.results.Delete(k)
}

// lock locks the key. The mutexes are never removed: there is one per service the process uses.
func (d *doOnce[T]) lock(key []string) (string, func()) {
	k := strings.Join(key, "\x00")
	mtx, _ := d.mutexes.LoadOrStore(k, &sync.Mutex{})
	m := mtx.(*sync.Mutex)
	m.Lock()
	return k, m.Unlock
}
