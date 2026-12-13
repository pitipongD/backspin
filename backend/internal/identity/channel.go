package identity

import (
	"context"
	"sync"
)

// Channel delivers verification codes and notices. The real providers (SMS, email) are chosen under DR-18 and
// DR-15 and are not part of this slice.
type Channel interface {
	SendCode(ctx context.Context, kind, to, code string) error
	SendNotice(ctx context.Context, kind, to, notice string) error
}

// Message is one thing the local sink recorded.
type Message struct {
	Kind, To, Code, Notice string
}

// LocalSink is the development and test stand-in for a real channel: it keeps messages in memory for tests to
// read. It exists only in local development: NewLocalSink refuses any other environment, and startup code must
// call it with the configured APP_ENV so a staging or production process cannot be configured with it.
type LocalSink struct {
	mu   sync.Mutex
	msgs []Message
}

// NewLocalSink returns a sink when env is "local" (development) or "test" (automated tests), otherwise ErrNotLocal.
func NewLocalSink(env string) (*LocalSink, error) {
	if env != "local" && env != "test" {
		return nil, ErrNotLocal
	}
	return &LocalSink{}, nil
}

// SendCode records a code message.
func (s *LocalSink) SendCode(_ context.Context, kind, to, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, Message{Kind: kind, To: to, Code: code})
	return nil
}

// SendNotice records a notice message.
func (s *LocalSink) SendNotice(_ context.Context, kind, to, notice string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, Message{Kind: kind, To: to, Notice: notice})
	return nil
}

// LastCode returns the most recent code sent to the normalised identifier, or "".
func (s *LocalSink) LastCode(to string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.msgs) - 1; i >= 0; i-- {
		if s.msgs[i].To == to && s.msgs[i].Code != "" {
			return s.msgs[i].Code
		}
	}
	return ""
}

// Notices counts the notices sent to the normalised identifier.
func (s *LocalSink) Notices(to string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, m := range s.msgs {
		if m.To == to && m.Notice != "" {
			n++
		}
	}
	return n
}

// Total counts all messages; TotalCodes counts code messages.
func (s *LocalSink) Total() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.msgs) }

// TotalCodes counts code messages.
func (s *LocalSink) TotalCodes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, m := range s.msgs {
		if m.Code != "" {
			n++
		}
	}
	return n
}

// Reset forgets every recorded message.
func (s *LocalSink) Reset() { s.mu.Lock(); s.msgs = nil; s.mu.Unlock() }
