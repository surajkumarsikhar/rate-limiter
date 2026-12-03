package ratelimiter

import "testing"

func TestRingBuffer(t *testing.T) {
	r := NewRingBuffer[int](3)

	if r.Len() != 0 || r.Cap() != 3 {
		t.Fatal("incorrect initial state")
	}

	if !r.Push(10) || !r.Push(20) || !r.Push(30) {
		t.Fatal("push failed")
	}

	if r.Push(40) {
		t.Fatal("push should fail when buffer is full")
	}

	if value, ok := r.Peek(); !ok || value != 10 {
		t.Fatalf("expected oldest element 10, got %d", value)
	}

	if value, ok := r.Pop(); !ok || value != 10 {
		t.Fatalf("expected to pop 10, got %d", value)
	}

	// Test wraparound
	if !r.Push(40) {
		t.Fatal("wraparound push failed")
	}

	// Verify FIFO order
	for _, expected := range []int{20, 30, 40} {
		value, ok := r.Pop()

		if !ok || value != expected {
			t.Fatalf("expected %d, got %d", expected, value)
		}
	}

	if r.Len() != 0 {
		t.Error("buffer should be empty")
	}

	if _, ok := r.Peek(); ok {
		t.Error("peek should fail on empty buffer")
	}

	if _, ok := r.Pop(); ok {
		t.Error("pop should fail on empty buffer")
	}
}
