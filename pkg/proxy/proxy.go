package proxy

import (
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type RateLimitInfo struct {
	ResetAt    time.Time
	Remaining  int
	RetryAfter int // seconds
	App        string
	DetectedAt time.Time
}

type Store struct {
	mu   sync.RWMutex
	rl   map[string]*RateLimitInfo // key: app name
}

func NewStore() *Store {
	return &Store{rl: make(map[string]*RateLimitInfo)}
}

func (s *Store) Get(app string) *RateLimitInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if info, ok := s.rl[app]; ok {
		return info
	}
	return nil
}

func (s *Store) Set(app string, info *RateLimitInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rl[app] = info
}

func (s *Store) Remaining(app string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if info, ok := s.rl[app]; ok {
		return info.Remaining
	}
	return -1
}

func (s *Store) ResetTime(app string) time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if info, ok := s.rl[app]; ok {
		return info.ResetAt
	}
	return time.Time{}
}

type Proxy struct {
	server  *http.Server
	ca      *tls.Certificate
	rlStore *Store
	port    int
}

func NewProxy(rlStore *Store, port int) (*Proxy, error) {
	ca, err := loadOrCreateCA()
	if err != nil {
		return nil, fmt.Errorf("load CA: %w", err)
	}

	p := &Proxy{
		ca:      ca,
		rlStore: rlStore,
		port:    port,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", p.handleHTTP)
	mux.HandleFunc("/_medula/health", p.handleHealth)

	p.server = &http.Server{
		Addr:    fmt.Sprintf("127.0.0.1:%d", port),
		Handler: mux,
	}

	return p, nil
}

func (p *Proxy) Start() error {
	log.Printf("[proxy] listening on 127.0.0.1:%d", p.port)
	return p.server.ListenAndServe()
}

func (p *Proxy) Stop() error {
	return p.server.Close()
}

func (p *Proxy) Port() int { return p.port }

func (p *Proxy) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

func (p *Proxy) handleHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleHTTPS(w, r)
		return
	}

	dest := r.URL.String()
	if dest == "" {
		dest = "http://" + r.Host + r.URL.Path
	}

	req, err := http.NewRequest(r.Method, dest, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for k, v := range r.Header {
		req.Header[k] = v
	}

	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	p.inspectHeaders(resp, r.Host)

	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func (p *Proxy) handleHTTPS(w http.ResponseWriter, r *http.Request) {
	destConn, err := net.DialTimeout("tcp", r.Host, 10*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	clientConn, _, err := hijacker.Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}

	clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	hostCert, err := generateHostCert(p.ca, r.Host)
	if err != nil {
		clientConn.Close()
		destConn.Close()
		return
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{*hostCert},
	}

	tlsConn := tls.Server(clientConn, tlsConfig)
	if err := tlsConn.Handshake(); err != nil {
		tlsConn.Close()
		destConn.Close()
		return
	}

	destTLSConn := tls.Client(destConn, &tls.Config{
		InsecureSkipVerify: true,
	})
	if err := destTLSConn.Handshake(); err != nil {
		tlsConn.Close()
		destTLSConn.Close()
		return
	}

	go func() {
		readBuf := make([]byte, 32*1024)
		for {
			n, err := destTLSConn.Read(readBuf)
			if n > 0 {
				p.inspectResponseBytes(readBuf[:n], r.Host)
				tlsConn.Write(readBuf[:n])
			}
			if err != nil {
				break
			}
		}
	}()

	io.Copy(destTLSConn, tlsConn)
	tlsConn.Close()
	destTLSConn.Close()
}

func (p *Proxy) inspectHeaders(resp *http.Response, host string) {
	app := detectApp(host)
	if app == "" {
		return
	}

	resetStr := ""
	if v := resp.Header.Get("x-ratelimit-reset-requests"); v != "" {
		resetStr = v
	} else if v := resp.Header.Get("x-ratelimit-reset-tokens"); v != "" {
		resetStr = v
	} else if v := resp.Header.Get("retry-after"); v != "" {
		resetStr = v
	}

	remaining := -1
	if v := resp.Header.Get("x-ratelimit-remaining-requests"); v != "" {
		fmt.Sscanf(v, "%d", &remaining)
	}

	if resetStr == "" && remaining < 0 {
		return
	}

	info := &RateLimitInfo{
		Remaining:  remaining,
		DetectedAt: time.Now(),
		App:        app,
	}

	if resetStr != "" {
		if sec, err := fmt.Sscanf(resetStr, "%d"); err == nil {
			info.RetryAfter = sec
			info.ResetAt = time.Now().Add(time.Duration(sec) * time.Second)
		} else if t, err := time.Parse(time.RFC1123, resetStr); err == nil {
			info.ResetAt = t
		} else if t, err := time.Parse(time.RFC3339, resetStr); err == nil {
			info.ResetAt = t
		} else {
			info.ResetAt = time.Now().Add(5 * time.Minute)
		}
	} else {
		info.ResetAt = time.Now().Add(5 * time.Minute)
	}

	p.rlStore.Set(app, info)
	log.Printf("[proxy] %s: remaining=%d, reset_at=%s", app, remaining, info.ResetAt.Format(time.RFC3339))
}

func (p *Proxy) inspectResponseBytes(data []byte, host string) {
	app := detectApp(host)
	if app == "" {
		return
	}

	lower := strings.ToLower(string(data))
	if strings.Contains(lower, "rate_limit") || strings.Contains(lower, "rate limit") || strings.Contains(lower, "retry-after") {
		log.Printf("[proxy] %s: rate limit detected in response body", app)
	}
}

func detectApp(host string) string {
	host = strings.ToLower(host)
	switch {
	case strings.Contains(host, "openai.com"), strings.Contains(host, "api.openai"):
		return "codex"
	case strings.Contains(host, "anthropic.com"), strings.Contains(host, "api.anthropic"):
		return "claude"
	default:
		return ""
	}
}
