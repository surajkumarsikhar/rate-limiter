package ratelimiter

// RingBuffer is a bounded FIFO. It is not concurrency-safe. The zero value is
// an empty, zero-capacity buffer. Retained publicly for source compatibility.
type RingBuffer[T any] struct {
	data []T
	head int
	size int
}

// NewRingBuffer allocates capacity slots. A negative capacity panics, as make does.
func NewRingBuffer[T any](capacity int) *RingBuffer[T] {
	var r RingBuffer[T]
	r.data = make([]T, capacity)
	r.head = 0
	r.size = 0
	return &r
}

// Len returns the number of stored elements.
func (r *RingBuffer[T]) Len() int {
	// Return number of active elements
	return r.size
}

// Cap returns the maximum number of stored elements.
func (r *RingBuffer[T]) Cap() int {
	// Return maximum capacity
	return cap(r.data)
}

// Push appends value, returning false without mutation when full.
func (r *RingBuffer[T]) Push(value T) bool {
	// Reject if buffer is full
	if r.Len() == r.Cap() {
		return false
	}
	// Calculate insertion index
	index := (r.head + r.size) % len(r.data)
	// Store value and increment size
	r.data[index] = value
	r.size++
	return true
}

// Peek returns the oldest element, or the zero value and false when empty.
func (r *RingBuffer[T]) Peek() (T, bool) {
	if r.size == 0 {
		var zero T
		return zero, false
	}

	return r.data[r.head], true
}

// Pop removes the oldest element and clears its slot to release references.
func (r *RingBuffer[T]) Pop() (T, bool) {
	old, ok := r.Peek()

	if !ok {
		return old, false
	}

	var zero T
	r.data[r.head] = zero

	r.head = (r.head + 1) % len(r.data)
	r.size--

	return old, true
}

// grow is used only by the log, under its mutex, with a larger capacity.
func (r *RingBuffer[T]) grow(capacity int) {
	data := make([]T, capacity)
	for i := 0; i < r.size; i++ {
		data[i] = r.data[(r.head+i)%len(r.data)]
	}
	r.data, r.head = data, 0
}
