package entrypoint

import (
	"context"
	"encoding/json"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-gost/core/recorder"
	xrecorder "github.com/go-gost/x/recorder"
)

const defaultRequestRingCapacity = 500

// RequestPathHop describes one dial hop in a Request's path. The final target
// hop has no chain or node.
type RequestPathHop struct {
	Chain     string `json:"chain"`
	Hop       int    `json:"hop"`
	Node      string `json:"node"`
	Addr      string `json:"addr"`
	ConnectMS uint64 `json:"connect_ms"`
	Err       string `json:"err"`
}

// Request is one recent flow handled by a tungo entrypoint. Tunneled is true
// when Path contains a chain or node hop; a direct path contains only the
// target hop. A record with no path at all — the UDP handler dials without the
// router's buffer, and an HTTP flow's per-request record is written from a copy
// of the caller's object taken before its dial — is classified instead: a
// dialled address that is not an IP literal is the chain peer, and an IP one is
// asked of the entrypoint's live chain which node it selects.
type Request struct {
	Time time.Time `json:"time"`
	// Updated is when the record was written — the flow's end, or the end of
	// its last request on a keep-alive connection. Time stays the flow's
	// start so a row keeps its identity (and an expanded row stays open);
	// Updated is what the list orders and displays by, the same reading the
	// inspector gives a record it has just received.
	Updated     time.Time        `json:"updated"`
	Host        string           `json:"host"`
	Dst         string           `json:"dst"`
	Network     string           `json:"network"`
	Proto       string           `json:"proto"`
	Path        []RequestPathHop `json:"path,omitempty"`
	Tunneled    bool             `json:"tunneled"`
	InputBytes  uint64           `json:"input_bytes"`
	OutputBytes uint64           `json:"output_bytes"`
	DurationMS  int64            `json:"duration_ms"`
	Err         string           `json:"err"`
	sid         string
}

// requestRing is a fixed-size, concurrency-safe history. next is the oldest
// slot once the ring is full; reads walk backward from it so the newest record
// is always first. Records with the same non-empty SID merge in place. A
// tunneled flow's dialed address is the chain node — the p2p stream names it
// after the peer's base64 key — so its record is stored under the sniffed
// host; chain artifacts with no host, and port 53 DNS records, are excluded
// before storage.
type requestRing struct {
	mu       sync.RWMutex
	records  []Request
	next     int
	count    int
	classify func(context.Context, string, string, string) bool
}

func newRequestRing(capacity int) *requestRing {
	if capacity <= 0 {
		capacity = defaultRequestRingCapacity
	}
	return &requestRing{records: make([]Request, capacity)}
}

// endpointHostPort splits an endpoint into its host and port. An endpoint with
// no port is its own host.
func endpointHostPort(endpoint string) (host, port string) {
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		return strings.Trim(endpoint, "[]"), ""
	}
	return strings.Trim(host, "[]"), port
}

// isIPEndpoint reports whether the endpoint names an IP literal.
func isIPEndpoint(endpoint string) bool {
	host, _ := endpointHostPort(endpoint)
	return net.ParseIP(host) != nil
}

// recordDestination returns the destination a request record is stored under.
// A tunneled TCP flow records the upstream conn's address as its destination,
// and that conn is the relay node's p2p stream, whose address is the hub's
// base64 peer key. A non-IP dialed address is therefore replaced with the
// sniffed host, which the handler seeds with the tun destination and the
// sniffer narrows to the request's name. It returns false when neither
// identity is usable: chain artifacts with no host, and port 53 DNS records,
// stay out of the request ring.
func recordDestination(host, dst string) (string, bool) {
	endpoint := dst
	if !isIPEndpoint(endpoint) {
		endpoint = host
	}
	if endpoint == "" {
		return "", false
	}
	if _, port := endpointHostPort(endpoint); port == "53" {
		return "", false
	}
	return endpoint, true
}

func requestPath(path []xrecorder.PathHop) []RequestPathHop {
	if len(path) == 0 {
		return nil
	}
	out := make([]RequestPathHop, len(path))
	for i, hop := range path {
		out[i] = RequestPathHop{
			Chain:     hop.Chain,
			Hop:       hop.Hop,
			Node:      hop.Node,
			Addr:      hop.Addr,
			ConnectMS: hop.ConnectMs,
			Err:       hop.Err,
		}
	}
	return out
}

// mergeRequests folds an incoming record for the same session into the stored
// row without changing its position in the ring.
func mergeRequests(existing, incoming Request) Request {
	out := existing
	if out.Host == "" {
		out.Host = incoming.Host
	}
	// A sniffed request row names the chain peer as its dialed address and is
	// stored under the sniffed host; the handler's connection row carries the
	// tun destination. Prefer the IP so the merged row shows the target.
	if out.Dst == "" || (!isIPEndpoint(out.Dst) && isIPEndpoint(incoming.Dst)) {
		out.Dst = incoming.Dst
	}
	if out.Network == "" {
		out.Network = incoming.Network
	}
	if out.Proto == "" {
		out.Proto = incoming.Proto
	}
	out.Tunneled = out.Tunneled || incoming.Tunneled
	if incoming.Updated.After(out.Updated) {
		out.Updated = incoming.Updated
	}
	out.InputBytes = max(out.InputBytes, incoming.InputBytes)
	out.OutputBytes = max(out.OutputBytes, incoming.OutputBytes)
	out.DurationMS = max(out.DurationMS, incoming.DurationMS)
	if len(incoming.Path) > len(out.Path) {
		out.Path = incoming.Path
	}
	if incoming.Err != "" {
		out.Err = incoming.Err
	}
	if incoming.Time.Before(out.Time) {
		out.Time = incoming.Time
	}
	return out
}

func (r *requestRing) append(req Request) {
	if r == nil {
		return
	}
	if req.Updated.IsZero() {
		req.Updated = req.Time
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.records) == 0 {
		r.records = make([]Request, defaultRequestRingCapacity)
	}
	if req.sid != "" {
		for i := 0; i < r.count; i++ {
			index := (r.next - 1 - i + len(r.records)) % len(r.records)
			if r.records[index].sid == req.sid {
				r.records[index] = mergeRequests(r.records[index], req)
				return
			}
		}
	}
	r.records[r.next] = req
	r.next = (r.next + 1) % len(r.records)
	if r.count < len(r.records) {
		r.count++
	}
}

func (r *requestRing) setTunneledClassifier(classify func(context.Context, string, string, string) bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.classify = classify
}

func (r *requestRing) list(limit int) []Request {
	if r == nil {
		return []Request{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Request, 0, r.count)
	for i := 0; i < r.count; i++ {
		index := (r.next - 1 - i + len(r.records)) % len(r.records)
		out = append(out, r.records[index])
	}
	// Newest record first, by the time the record was written: a long flow
	// surfaces when it ends instead of staying where it started. Ties keep
	// the ring's own order, which is newest appended first.
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Updated.Equal(out[j].Updated) {
			return out[i].Updated.After(out[j].Updated)
		}
		return out[i].Time.After(out[j].Time)
	})
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out
}

// Record implements recorder.Recorder for handler-level tungo flow records.
// Tunneled is derived from Path; a record with no path at all (a UDP flow, or
// an HTTP flow whose per-request record was copied before its dial) is
// classified from the dialled address and, for an IP one, the live chain. A
// flow dialed through the chain peer is stored under its sniffed host;
// malformed payloads, chain artifacts with no host, and port 53 DNS records are
// deliberately ignored: request history must never take down the data path
// that produced it.
func (r *requestRing) Record(ctx context.Context, data []byte, opts ...recorder.RecordOption) error {
	if r == nil {
		return nil
	}
	var ro xrecorder.HandlerRecorderObject
	if err := json.Unmarshal(data, &ro); err != nil || ro.Time.IsZero() || ro.Network == "" || ro.DstAddr == "" {
		return nil
	}
	dst, ok := recordDestination(ro.Host, ro.DstAddr)
	if !ok {
		return nil
	}
	tunneled := false
	for _, hop := range ro.Path {
		if hop.Chain != "" || hop.Node != "" {
			tunneled = true
			break
		}
	}
	if len(ro.Path) == 0 {
		// A record with no hops is one the recorder could not attribute: the
		// UDP handler dials without the router's buffer, and an HTTP flow's
		// per-request record is written from a copy of the caller's object
		// taken before its dial — the chain writes the hops onto the caller's
		// object, not the copy. A dialled address that is not an IP literal is
		// the chain peer's address in either case, so the flow went through
		// the tunnel; an IP one is asked of the live chain, which is what an
		// empty UDP path has always done.
		if !isIPEndpoint(ro.DstAddr) {
			tunneled = true
		} else {
			r.mu.RLock()
			classify := r.classify
			r.mu.RUnlock()
			if classify != nil {
				tunneled = classify(ctx, ro.Network, ro.Host, ro.DstAddr)
			}
		}
	}
	r.append(Request{
		Time:        ro.Time,
		Updated:     time.Now(),
		Host:        ro.Host,
		Dst:         dst,
		Network:     ro.Network,
		Proto:       ro.Proto,
		Path:        requestPath(ro.Path),
		Tunneled:    tunneled,
		InputBytes:  ro.InputBytes,
		OutputBytes: ro.OutputBytes,
		DurationMS:  ro.Duration.Milliseconds(),
		Err:         ro.Err,
		sid:         ro.SID,
	})
	return nil
}

// Requests returns the entrypoint's recent requests, newest first. A nil
// entrypoint or one without a ring has an empty history.
func (s *tungoEntryPoint) Requests(limit int) []Request {
	return s.requestHistoryRing().list(limit)
}

func (s *tungoEntryPoint) requestHistoryRing() *requestRing {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.requests
}

func (s *tungoEntryPoint) setRequestHistoryRing(ring *requestRing) {
	if s == nil || ring == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = ring
}

// PreserveRequestHistory carries a tungo entrypoint's in-process request ring
// to a same-ID replacement. The ring belongs to the entrypoint identity rather
// than to one run, so a restart does not silently erase what the detail page
// has just shown.
func PreserveRequestHistory(dst, src EntryPoint) {
	srcRing, ok := src.(interface {
		requestHistoryRing() *requestRing
	})
	if !ok {
		return
	}
	dstRing, ok := dst.(interface {
		setRequestHistoryRing(*requestRing)
	})
	if !ok {
		return
	}
	dstRing.setRequestHistoryRing(srcRing.requestHistoryRing())
}
