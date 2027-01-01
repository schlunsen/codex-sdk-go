package appserver

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
)

var errMessageTooLong = errors.New("appserver: message from server is too long")

// lineWriter splits the server's stdout into lines.
type lineWriter struct {
	handle  func(line []byte) error
	fail    func(error)
	partial []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			break
		}
		line := p[:i]
		if len(w.partial) > 0 {
			line = append(w.partial, line...)
			w.partial = nil
		}
		p = p[i+1:]
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if err := w.handle(line); err != nil {
			w.fail(err)
			return 0, err
		}
	}
	if len(w.partial)+len(p) > maxMessageSize {
		w.fail(errMessageTooLong)
		return 0, errMessageTooLong
	}
	w.partial = append(w.partial, p...)
	return n, nil
}

const (
	stderrCapture = 16 * 1024 // kept while starting
	stderrReport  = 4 * 1024  // included in an ExitError
)

// startupStderr keeps the end of stderr until the handshake has succeeded, to
// explain startup failures.
type startupStderr struct {
	forward io.Writer
	secrets []string

	mu      sync.Mutex
	buf     []byte
	stopped bool
}

func (s *startupStderr) Write(p []byte) (int, error) {
	if s.forward != nil {
		// A broken log writer must not stop the server.
		_, _ = s.forward.Write(p)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stopped {
		s.buf = append(s.buf, p...)
		if extra := len(s.buf) - stderrCapture; extra > 0 {
			s.buf = append([]byte(nil), s.buf[extra:]...)
		}
	}
	return len(p), nil
}

func (s *startupStderr) stopCapture() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped, s.buf = true, nil
}

func (s *startupStderr) tail() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Redact before shortening, so that a cut cannot hide part of a secret
	// from the patterns.
	text := strings.TrimSpace(redact(string(s.buf), s.secrets))
	if len(text) > stderrReport {
		text = strings.ToValidUTF8(text[len(text)-stderrReport:], "")
	}
	return text
}

const redacted = "[redacted]"

var (
	secretName  = regexp.MustCompile(`(?i)(key|token|secret|passw(or)?d|credential|auth)`)
	secretValue = regexp.MustCompile(`\b(sk|sess|ghp|gho|github_pat)[-_][A-Za-z0-9_-]{8,}|\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	bearerValue = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
)

// envSecrets returns the values of environment variables that look like
// credentials. Short values are skipped: replacing them would garble messages.
func envSecrets(env []string) []string {
	var out []string
	for _, kv := range env {
		name, value, ok := strings.Cut(kv, "=")
		if ok && len(value) >= 8 && secretName.MatchString(name) {
			out = append(out, value)
		}
	}
	return out
}

// redact removes credentials on a best-effort basis.
func redact(text string, secrets []string) string {
	for _, s := range secrets {
		text = strings.ReplaceAll(text, s, redacted)
	}
	text = bearerValue.ReplaceAllString(text, "$1 "+redacted)
	return secretValue.ReplaceAllString(text, redacted)
}
