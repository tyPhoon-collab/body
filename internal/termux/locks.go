package termux

import "context"

// Mutex is a context-aware binary semaphore for serializing hardware access.
type Mutex struct {
	ch chan struct{}
}

// NewMutex returns an unlocked Mutex.
func NewMutex() *Mutex {
	return &Mutex{ch: make(chan struct{}, 1)}
}

// Lock acquires the mutex or returns ctx.Err() if canceled while waiting.
func (m *Mutex) Lock(ctx context.Context) error {
	select {
	case m.ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Unlock releases the mutex.
func (m *Mutex) Unlock() {
	select {
	case <-m.ch:
	default:
		panic("termux: unlock of unlocked mutex")
	}
}

// Locks groups per-resource locks to prevent concurrent hardware contention.
type Locks struct {
	Camera       *Mutex
	Microphone   *Mutex
	Sensor       *Mutex
	TTS          *Mutex
	Notification *Mutex
	Attention    *Mutex
	Location     *Mutex
}

// NewLocks initializes all per-resource locks.
func NewLocks() *Locks {
	return &Locks{
		Camera:       NewMutex(),
		Microphone:   NewMutex(),
		Sensor:       NewMutex(),
		TTS:          NewMutex(),
		Notification: NewMutex(),
		Attention:    NewMutex(),
		Location:     NewMutex(),
	}
}
