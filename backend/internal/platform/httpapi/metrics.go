package httpapi

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Metrics is a small in-process registry written with the standard library (no dependency is added; the choice of a
// monitoring stack is open, REQ-024 OD-6). Labels are bounded: method, route pattern and status class only.
type Metrics struct {
	mu       sync.Mutex
	requests map[reqKey]uint64
	hist     map[string]*histogram

	panics  atomic.Uint64
	dropped atomic.Uint64
}

type reqKey struct{ method, route, class string }

type histogram struct {
	counts [len(durationBuckets)]uint64 // cumulative is computed on output
	sum    float64
	n      uint64
}

var durationBuckets = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// NewMetrics returns an empty registry.
func NewMetrics() *Metrics {
	return &Metrics{requests: map[reqKey]uint64{}, hist: map[string]*histogram{}}
}

func statusClass(status int) string {
	switch {
	case status >= 500:
		return "5xx"
	case status >= 400:
		return "4xx"
	case status >= 300:
		return "3xx"
	default:
		return "2xx"
	}
}

func (m *Metrics) observe(method, route string, status int, seconds float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[reqKey{method, route, statusClass(status)}]++
	h := m.hist[route]
	if h == nil {
		h = &histogram{}
		m.hist[route] = h
	}
	h.n++
	h.sum += seconds
	for i, le := range durationBuckets {
		if seconds <= le {
			h.counts[i]++
			break
		}
	}
}

func escapeLabel(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

// write renders the Prometheus text exposition format.
func (m *Metrics) write(w io.Writer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fmt.Fprintln(w, "# TYPE backspin_http_requests_total counter")
	keys := make([]reqKey, 0, len(m.requests))
	for k := range m.requests {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		return a.route+a.method+a.class < b.route+b.method+b.class
	})
	for _, k := range keys {
		fmt.Fprintf(w, "backspin_http_requests_total{method=%q,route=\"%s\",class=%q} %d\n", k.method, escapeLabel(k.route), k.class, m.requests[k])
	}
	fmt.Fprintln(w, "# TYPE backspin_http_request_duration_seconds histogram")
	routes := make([]string, 0, len(m.hist))
	for r := range m.hist {
		routes = append(routes, r)
	}
	sort.Strings(routes)
	for _, r := range routes {
		h := m.hist[r]
		var cum uint64
		for i, le := range durationBuckets {
			cum += h.counts[i]
			fmt.Fprintf(w, "backspin_http_request_duration_seconds_bucket{route=\"%s\",le=\"%g\"} %d\n", escapeLabel(r), le, cum)
		}
		fmt.Fprintf(w, "backspin_http_request_duration_seconds_bucket{route=\"%s\",le=\"+Inf\"} %d\n", escapeLabel(r), h.n)
		fmt.Fprintf(w, "backspin_http_request_duration_seconds_sum{route=\"%s\"} %g\n", escapeLabel(r), roundMicro(h.sum))
		fmt.Fprintf(w, "backspin_http_request_duration_seconds_count{route=\"%s\"} %d\n", escapeLabel(r), h.n)
	}
	fmt.Fprintln(w, "# TYPE backspin_panics_total counter")
	fmt.Fprintf(w, "backspin_panics_total %d\n", m.panics.Load())
	fmt.Fprintln(w, "# TYPE backspin_telemetry_dropped_total counter")
	fmt.Fprintf(w, "backspin_telemetry_dropped_total %d\n", m.dropped.Load())
}

func roundMicro(f float64) float64 { return math.Round(f*1e6) / 1e6 }
