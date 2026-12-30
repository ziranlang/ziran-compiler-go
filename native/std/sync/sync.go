// Package sync coordinates goroutines that share one thread. A goroutine runs
// until it waits, so a lock is only a state that others can wait for.
package sync

import "unsafe"

type Locker interface {
	Lock()
	Unlock()
}

// park waits until wake is called with the same key.
func park(key unsafe.Pointer)
func parkMutex(key unsafe.Pointer)
func wake(key unsafe.Pointer, all bool)

func fatal(s string) { panic("fatal error: " + s) }

type Mutex struct {
	held    bool
	waiting int
}

func (m *Mutex) Lock() {
	for m.held {
		m.waiting++
		parkMutex(unsafe.Pointer(m))
		m.waiting--
	}
	m.held = true
}

func (m *Mutex) TryLock() bool {
	if m.held {
		return false
	}
	m.held = true
	return true
}

func (m *Mutex) Unlock() {
	if !m.held {
		fatal("sync: unlock of unlocked mutex")
	}
	m.held = false
	if m.waiting > 0 {
		wake(unsafe.Pointer(m), false)
	}
}

// Writers serialize on w. Once a writer has w, new readers wait in the
// next batch while the writer waits for the current batch to finish.
type RWMutex struct {
	w       Mutex
	readers int
	blocked int
}

func (m *RWMutex) Lock() {
	m.w.Lock()
	if m.readers != 0 {
		parkMutex(unsafe.Pointer(&m.readers))
	}
}

func (m *RWMutex) TryLock() bool { return m.readers == 0 && m.w.TryLock() }

func (m *RWMutex) Unlock() {
	if !m.w.held || m.readers != 0 {
		fatal("sync: Unlock of unlocked RWMutex")
	}
	// Give the entire waiting batch its read locks before a second writer
	// can run, even if some of those readers have not resumed yet.
	if m.blocked != 0 {
		m.readers = m.blocked
		m.blocked = 0
		wake(unsafe.Pointer(&m.blocked), true)
	}
	m.w.Unlock()
}

func (m *RWMutex) RLock() {
	if !m.TryRLock() {
		m.blocked++
		parkMutex(unsafe.Pointer(&m.blocked))
	}
}

func (m *RWMutex) TryRLock() bool {
	if m.w.held {
		return false
	}
	m.readers++
	return true
}

func (m *RWMutex) RUnlock() {
	if m.readers == 0 {
		fatal("sync: RUnlock of unlocked RWMutex")
	}
	m.readers--
	if m.readers == 0 && m.w.held {
		wake(unsafe.Pointer(&m.readers), false)
	}
}

type rlocker struct{ m *RWMutex }

func (r rlocker) Lock()   { r.m.RLock() }
func (r rlocker) Unlock() { r.m.RUnlock() }

func (m *RWMutex) RLocker() Locker { return rlocker{m} }

type Once struct {
	done bool
	m    Mutex
}

func (o *Once) Do(f func()) {
	if !o.done {
		o.first(f)
	}
}

func (o *Once) first(f func()) {
	o.m.Lock()
	defer o.m.Unlock()
	if !o.done {
		defer func() { o.done = true }()
		f()
	}
}

type Pool struct {
	New  func() any
	free []any
}

func (p *Pool) Get() any {
	if n := len(p.free); n > 0 {
		v := p.free[n-1]
		p.free[n-1] = nil
		p.free = p.free[:n-1]
		return v
	}
	if p.New != nil {
		return p.New()
	}
	return nil
}

func (p *Pool) Put(v any) {
	if v != nil && len(p.free) < 64 {
		p.free = append(p.free, v)
	}
}

type WaitGroup struct {
	n int
	_ byte
}

func (g *WaitGroup) Add(d int) {
	g.n += d
	if g.n < 0 {
		panic("sync: negative WaitGroup counter")
	}
	if g.n == 0 {
		wake(unsafe.Pointer(g), true)
	}
}
func (g *WaitGroup) Done() { g.Add(-1) }
func (g *WaitGroup) Wait() {
	for g.n > 0 {
		park(unsafe.Pointer(g))
	}
}

func (g *WaitGroup) Go(f func()) {
	g.Add(1)
	go func() {
		defer g.Done()
		f()
	}()
}

type Cond struct {
	L Locker
	_ byte
}

func NewCond(l Locker) *Cond { return &Cond{L: l} }

func (c *Cond) Wait() {
	c.L.Unlock()
	park(unsafe.Pointer(c))
	c.L.Lock()
}
func (c *Cond) Signal()    { wake(unsafe.Pointer(c), false) }
func (c *Cond) Broadcast() { wake(unsafe.Pointer(c), true) }

type Map struct{ m map[any]any }

func (m *Map) Load(k any) (any, bool) { v, ok := m.m[k]; return v, ok }
func (m *Map) Store(k, v any) {
	if m.m == nil {
		m.m = map[any]any{}
	}
	m.m[k] = v
}
func (m *Map) LoadOrStore(k, v any) (any, bool) {
	if old, ok := m.m[k]; ok {
		return old, true
	}
	m.Store(k, v)
	return v, false
}
func (m *Map) LoadAndDelete(k any) (any, bool) { v, ok := m.m[k]; delete(m.m, k); return v, ok }
func (m *Map) Delete(k any)                    { delete(m.m, k) }
func (m *Map) Swap(k, v any) (any, bool)       { old, ok := m.m[k]; m.Store(k, v); return old, ok }
func (m *Map) CompareAndSwap(k, old, v any) bool {
	if have, ok := m.m[k]; !ok || have != old {
		return false
	}
	m.m[k] = v
	return true
}
func (m *Map) CompareAndDelete(k, old any) bool {
	if have, ok := m.m[k]; !ok || have != old {
		return false
	}
	delete(m.m, k)
	return true
}
func (m *Map) Range(f func(k, v any) bool) {
	for k, v := range m.m {
		if !f(k, v) {
			return
		}
	}
}
func (m *Map) Clear() { clear(m.m) }
