package gollmfaultserver

import (
	"net/http"
	"strings"
	"sync"
)

const maxRecorded = 1000

const maxRecordedBody = 2048

const maskedValue = "[masked]"

var maskedHeaders = map[string]bool{"Authorization": true, "Api-Key": true, "X-Api-Key": true}

// RecordedRequest is a request received by the server. The values of the
// Authorization, Api-Key and X-Api-Key headers are replaced by "[masked]".
type RecordedRequest struct {
	Seq      uint64            `json:"seq"`
	Method   string            `json:"method"`
	Path     string            `json:"path"`
	Headers  map[string]string `json:"headers"`
	Body     string            `json:"body"`
	Scenario string            `json:"scenario"`
}

type recorder struct {
	mu      sync.Mutex
	seq     uint64
	entries []RecordedRequest
}

func maskHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for name, values := range h {
		key := http.CanonicalHeaderKey(name)
		if maskedHeaders[key] {
			out[key] = maskedValue
			continue
		}
		out[key] = truncate(strings.Join(values, ", "))
	}
	return out
}

func (r *recorder) add(req RecordedRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	req.Seq = r.seq
	if len(req.Body) > maxRecordedBody {
		req.Body = req.Body[:maxRecordedBody]
	}
	r.entries = append(r.entries, req)
	if len(r.entries) > maxRecorded {
		r.entries = append([]RecordedRequest(nil), r.entries[len(r.entries)-maxRecorded:]...)
	}
}

func (r *recorder) snapshot() []RecordedRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RecordedRequest, len(r.entries))
	copy(out, r.entries)
	return out
}

func (r *recorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq = 0
	r.entries = nil
}
