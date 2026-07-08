package ipc

import (
	"sync"
	"testing"
	"time"
)

func TestKeyedCoalescerPerKeyLastWins(t *testing.T) {
	var mu sync.Mutex
	got := map[string][]int{}
	c := NewKeyedCoalescer(10*time.Millisecond, func(v [2]int) {
		mu.Lock()
		got[key(v[0])] = append(got[key(v[0])], v[1])
		mu.Unlock()
	})
	defer c.Close()

	c.Set("a", [2]int{0, 1})
	c.Set("a", [2]int{0, 2})
	c.Set("b", [2]int{1, 7})

	time.Sleep(60 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if len(got["a"]) != 1 || got["a"][0] != 2 {
		t.Errorf("key a: want single emit of last value 2, got %v", got["a"])
	}
	if len(got["b"]) != 1 || got["b"][0] != 7 {
		t.Errorf("key b: want single emit of 7, got %v", got["b"])
	}
}

func key(i int) string {
	if i == 0 {
		return "a"
	}
	return "b"
}

func TestKeyedCoalescerDrop(t *testing.T) {
	var mu sync.Mutex
	var emits int
	c := NewKeyedCoalescer(10*time.Millisecond, func(int) {
		mu.Lock()
		emits++
		mu.Unlock()
	})
	defer c.Close()

	c.Set("a", 1)
	c.Drop("a")
	time.Sleep(40 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if emits != 0 {
		t.Errorf("dropped key must not emit, got %d emits", emits)
	}
}

func TestKeyedCoalescerCloseFlushes(t *testing.T) {
	var mu sync.Mutex
	var got []int
	c := NewKeyedCoalescer(time.Hour, func(v int) {
		mu.Lock()
		got = append(got, v)
		mu.Unlock()
	})

	c.Set("a", 42)
	c.Close()

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0] != 42 {
		t.Errorf("Close must flush pending values, got %v", got)
	}
}
