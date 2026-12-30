package main

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"sync"
)

func caught(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

func oncePanics() {
	calls := 0
	var once sync.Once
	attempt := func() { calls++; panic("failed") }
	direct := func() { once.Do(attempt) }
	f := sync.OnceFunc(attempt)
	g := sync.OnceValue(func() int { attempt(); return 0 })
	h := sync.OnceValues(func() (int, string) { attempt(); return 0, "" })
	for range 2 {
		fmt.Println(caught(direct), caught(f), caught(func() { g() }), caught(func() { h() }))
	}
	fmt.Println(calls)
}

func writers() {
	var m sync.RWMutex
	read := m.RLocker()
	read.Lock()
	fmt.Println(m.TryLock())
	read.Unlock()
	m.RLock()
	ready, done := make(chan bool), make(chan bool)
	go func() { close(ready); m.Lock(); m.Unlock(); close(done) }()
	<-ready
	// The first reader holds the lock until the queued writer excludes new readers.
	waiting := false
	for range 10000 {
		if !m.TryRLock() {
			waiting = true
			break
		}
		m.RUnlock()
		runtime.Gosched()
	}
	m.RUnlock()
	<-done
	fmt.Println(waiting, m.TryLock(), m.TryRLock())
	// Queue a batch of readers behind the exclusive lock. They must all be
	// able to enter together before any of them releases its lock.
	var start, entered, readers sync.WaitGroup
	start.Add(3)
	entered.Add(3)
	for range 3 {
		readers.Go(func() {
			start.Done()
			m.RLock()
			entered.Done()
			entered.Wait()
			m.RUnlock()
		})
	}
	start.Wait()
	runtime.Gosched()
	m.Unlock()
	readers.Wait()
	fmt.Println(m.TryLock())
	m.Unlock()
}

func workers() {
	var mu sync.Mutex
	c := sync.NewCond(&mu)
	var started, finished sync.WaitGroup
	var count int
	started.Add(3)
	for range 3 {
		finished.Go(func() {
			mu.Lock()
			started.Done()
			c.Wait()
			count++
			mu.Unlock()
		})
	}
	started.Wait()
	mu.Lock()
	c.Broadcast()
	mu.Unlock()
	finished.Wait()
	fmt.Println(count)
	pool := sync.Pool{New: func() any { return new(int) }}
	p := pool.Get().(*int)
	pool.Put(p)
	fmt.Println(*pool.Get().(*int))
}

func tables() {
	var m sync.Map
	m.Store("a", 1)
	fmt.Println(m.LoadOrStore("a", 2))
	fmt.Println(m.LoadOrStore("b", 3))
	fmt.Println(m.Swap("a", 4))
	fmt.Println(m.CompareAndSwap("a", 4, 5), m.CompareAndDelete("b", 2))
	seen := map[string]int{}
	m.Range(func(k, v any) bool { seen[k.(string)] = v.(int); return true })
	fmt.Println(m.LoadAndDelete("a"))
	m.Delete("b")
	fmt.Println(m.Load("b"))
	m.Store("key", nil)
	m.Clear()
	fmt.Println(m.Load("key"))
	clone := maps.Clone(seen)
	copyMap := maps.Collect(maps.All(seen))
	maps.Insert(copyMap, maps.All(map[string]int{"x": 4}))
	maps.Copy(clone, map[string]int{"x": 4})
	fmt.Println(maps.Equal(clone, copyMap), maps.EqualFunc(clone, copyMap, func(a, b int) bool { return a == b }))
	maps.DeleteFunc(copyMap, func(k string, v int) bool { return v%2 == 0 })
	fmt.Println(slices.Sorted(maps.Keys(copyMap)), slices.Sorted(maps.Values(copyMap)), len(seen))
}

func main() { oncePanics(); writers(); workers(); tables() }
