package services

import (
	"log"
	"sync"
)

// SentLog records details of an alert logged by LogNotifier.
type SentLog struct {
	Channel string
	To      string
	Subject string
	Body    string
}

// LogNotifier writes alerts to standard log without external network calls.
// Thread-safe and preserves sent history for inspections and unit tests.
type LogNotifier struct {
	channel string
	mu      sync.Mutex
	history []SentLog
}

// NewLogNotifier creates a new LogNotifier for the given channel.
func NewLogNotifier(channel string) *LogNotifier {
	return &LogNotifier{
		channel: channel,
		history: make([]SentLog, 0),
	}
}

// Channel returns the channel identifier (email or sms).
func (n *LogNotifier) Channel() string {
	return n.channel
}

// Send records the alert to log and internal history.
func (n *LogNotifier) Send(to, subject, body string) error {
	n.mu.Lock()
	n.history = append(n.history, SentLog{
		Channel: n.channel,
		To:      to,
		Subject: subject,
		Body:    body,
	})
	n.mu.Unlock()

	log.Printf("[LogNotifier:%s] -> %s | Subject: %s | Message: %s\n", n.channel, to, subject, body)
	return nil
}

// History returns a copy of all messages logged by this notifier.
func (n *LogNotifier) History() []SentLog {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]SentLog, len(n.history))
	copy(out, n.history)
	return out
}
