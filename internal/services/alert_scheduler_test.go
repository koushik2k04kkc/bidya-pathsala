package services

import (
	"testing"
)

func TestAlertSchedulerIdempotency(t *testing.T) {
	// Calling with nil DB is safe and does not crash
	StartAlertScheduler(nil)
	StartAlertScheduler(nil)

	// StopAlertScheduler when not active is harmless
	StopAlertScheduler()
}
