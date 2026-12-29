package main

import (
	"sync"
	"time"
)

const (
	maximumAttempts = 5
	attemptWindow   = 15 * time.Minute
)

// AttemptLimiter remt het raden van het wachtwoord af.
type AttemptLimiter struct {
	mutex    sync.Mutex
	attempts []time.Time
}

func newAttemptLimiter() *AttemptLimiter {
	return &AttemptLimiter{}
}

// allow telt een poging mee en meldt of die nog mag.
func (limiter *AttemptLimiter) allow() bool {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	limiter.forgetOldAttempts()
	if len(limiter.attempts) >= maximumAttempts {
		return false
	}
	limiter.attempts = append(limiter.attempts, time.Now())
	return true
}

func (limiter *AttemptLimiter) forgetOldAttempts() {
	oldest := time.Now().Add(-attemptWindow)
	for len(limiter.attempts) > 0 && limiter.attempts[0].Before(oldest) {
		limiter.attempts = limiter.attempts[1:]
	}
}
