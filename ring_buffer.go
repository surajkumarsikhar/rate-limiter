package ratelimiter

type RingBuffer[T any] struct {
	data []T
	head int
	size int
}

func NewRingBuffer[T any](capacity int) *RingBuffer[T] {
	var r RingBuffer[T]
	r.data = make([]T, capacity)
	r.head = 0
	r.size = 0
	return &r
}

func (r *RingBuffer[T]) Len() int {
	// Return number of active elements
	return r.size
}

func (r *RingBuffer[T]) Cap() int {
	// Return maximum capacity
	return cap(r.data)
}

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

func (r *RingBuffer[T]) Peek() (T, bool) {
	if r.size == 0 {
		var zero T
		return zero, false
	}

	return r.data[r.head], true
}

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
