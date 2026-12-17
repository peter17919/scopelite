package engine

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"scopelite/internal/store"
)

// ServiceRef is an open port remembered during one scan run.
type ServiceRef struct {
	Host   string
	IP     string
	Port   int
	Scheme string
}

// RunContext carries the live state of one task run between tools.
type RunContext struct {
	Ctx     context.Context
	Store   *store.Store
	TaskID  string
	Project string
	Params  map[string]any

	mu       sync.Mutex
	hosts    map[string]bool
	ips      map[string]bool
	services map[string]*ServiceRef
	urls     map[string]bool

	onProgress func(done, total int)
	onLog      func(string)
}

// NewRunContext seeds the shared state from parsed targets.
func NewRunContext(ctx context.Context, st *store.Store, taskID, project string, hosts, ips, urls []string) *RunContext {
	rc := &RunContext{
		Ctx: ctx, Store: st, TaskID: taskID, Project: project,
		hosts: map[string]bool{}, ips: map[string]bool{},
		services: map[string]*ServiceRef{}, urls: map[string]bool{},
	}
	for _, h := range hosts {
		rc.hosts[h] = true
	}
	for _, ip := range ips {
		rc.ips[ip] = true
	}
	for _, u := range urls {
		rc.urls[u] = true
	}
	return rc
}

// SetCallbacks wires progress and log sinks (set by the runner).
func (r *RunContext) SetCallbacks(onProgress func(done, total int), onLog func(string)) {
	r.onProgress, r.onLog = onProgress, onLog
}

// Progress reports step-level progress.
func (r *RunContext) Progress(done, total int) {
	if r.onProgress != nil {
		r.onProgress(done, total)
	}
}

// Logf appends one human-readable event to the task log.
func (r *RunContext) Logf(format string, args ...any) {
	if r.onLog != nil {
		r.onLog(fmt.Sprintf(format, args...))
	}
}

// AddHost records a hostname, reporting whether it was new in this run.
func (r *RunContext) AddHost(h string) bool {
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
	if h == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hosts[h] {
		return false
	}
	r.hosts[h] = true
	return true
}

// AddIP records an IP address, reporting whether it was new in this run.
func (r *RunContext) AddIP(ip string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ips[ip] {
		return false
	}
	r.ips[ip] = true
	return true
}

// AddService records an open port, reporting whether it was new in this run.
func (r *RunContext) AddService(key string, ref *ServiceRef) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.services[key]; ok {
		return false
	}
	r.services[key] = ref
	return true
}

// AddURL records a discovered URL, reporting whether it was new in this run.
func (r *RunContext) AddURL(u string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.urls[u] {
		return false
	}
	r.urls[u] = true
	return true
}

// SnapshotHosts returns sorted hostnames.
func (r *RunContext) SnapshotHosts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.hosts))
	for h := range r.hosts {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// SnapshotIPs returns sorted IP addresses.
func (r *RunContext) SnapshotIPs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.ips))
	for ip := range r.ips {
		out = append(out, ip)
	}
	sort.Strings(out)
	return out
}

// SnapshotServices returns the discovered services keyed by "host:port".
func (r *RunContext) SnapshotServices() map[string]ServiceRef {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]ServiceRef, len(r.services))
	for k, v := range r.services {
		out[k] = *v
	}
	return out
}

// SnapshotURLs returns sorted URLs.
func (r *RunContext) SnapshotURLs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.urls))
	for u := range r.urls {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

// CountServices / CountURLs expose the size of the discovered sets.
func (r *RunContext) CountServices() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.services)
}

func (r *RunContext) CountURLs() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.urls)
}

// upsert writes an asset, filling task/project provenance automatically.
func (r *RunContext) upsert(in store.AssetInput) {
	in.TaskID = r.TaskID
	in.Project = r.Project
	if err := r.Store.UpsertAsset(in); err != nil {
		r.Logf("写入资产失败 %s: %v", in.Value, err)
	}
}

func (r *RunContext) upsertIP(ip, source string) {
	r.upsert(store.AssetInput{Type: "ip", Value: ip, IP: ip, Source: source})
}

// parallelN runs fn(i) for i in [0,n) using up to workers goroutines. It stops
// dispatching new work when ctx is cancelled.
func parallelN(ctx context.Context, n, workers int, fn func(i int)) {
	if n <= 0 {
		return
	}
	if workers < 1 {
		workers = 1
	}
	if workers > n {
		workers = n
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				fn(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		select {
		case jobs <- i:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		}
	}
	close(jobs)
	wg.Wait()
}

// lookupHostsFn is a seam for deterministic tests; production uses lookupHosts.
var lookupHostsFn = lookupHosts

func lookupHostsOnce(ctx context.Context, host string, timeoutMs int) ([]string, error) {
	cctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	ips, err := net.DefaultResolver.LookupHost(cctx, host)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		if !seen[ip] {
			seen[ip] = true
			out = append(out, ip)
		}
	}
	sort.Strings(out)
	return out, nil
}

// lookupHosts resolves a host with a per-call timeout. Transient resolver
// failures (timeout / temporary DNS error) are retried once with a doubled
// timeout, so a busy resolver under high concurrency does not silently drop
// existing subdomains.
func lookupHosts(ctx context.Context, host string, timeoutMs int) []string {
	ips, err := lookupHostsOnce(ctx, host, timeoutMs)
	if err == nil {
		return ips
	}
	if ctx.Err() != nil {
		return nil
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && (dnsErr.IsTimeout || dnsErr.IsTemporary) {
		if retry, err2 := lookupHostsOnce(ctx, host, timeoutMs*2); err2 == nil {
			return retry
		}
	}
	return nil
}

func isIP(s string) bool { return net.ParseIP(s) != nil }

// --- dns-resolve ------------------------------------------------------------

func runDNSResolve(rc *RunContext, params map[string]any) error {
	timeout := pint(params, "timeout", 3000)
	threads := pint(params, "threads", 20)
	hosts := rc.SnapshotHosts()
	ips := rc.SnapshotIPs()
	total := len(hosts) + len(ips)
	if total == 0 {
		rc.Progress(1, 1)
		return nil
	}
	var done atomic.Int64
	step := func() { rc.Progress(int(done.Load()), total) }

	// Pre-existing IP targets are assets too.
	for _, ip := range ips {
		rc.upsertIP(ip, "dns-resolve")
	}

	parallelN(rc.Ctx, len(hosts), threads, func(i int) {
		host := hosts[i]
		resolved := lookupHosts(rc.Ctx, host, timeout)
		if len(resolved) > 0 {
			for _, ip := range resolved {
				rc.AddIP(ip)
				rc.upsertIP(ip, "dns-resolve")
			}
		}
		raw := map[string]any{"ips": resolved}
		first := ""
		if len(resolved) > 0 {
			first = resolved[0]
		}
		rc.upsert(store.AssetInput{Type: "domain", Value: host, Host: host, IP: first, Source: "dns-resolve", Raw: raw})
		done.Add(1)
		step()
	})
	rc.Logf("DNS 解析完成：%d 个域名目标，%d 个 IP 资产", len(hosts), len(rc.SnapshotIPs()))
	return rc.Ctx.Err()
}

// --- subdomain-brute --------------------------------------------------------

// wildcardProbeSeq makes every wildcard probe label unique.
var wildcardProbeSeq atomic.Int64

// detectWildcardIPs probes a few random (non-existent) labels under root. If
// they resolve, the root has a wildcard DNS record; the returned IP set is
// what any wildcard answer looks like.
func detectWildcardIPs(ctx context.Context, root string, timeoutMs int, probes int) map[string]bool {
	wild := map[string]bool{}
	for i := 0; i < probes; i++ {
		label := fmt.Sprintf("scwildcard-%d-%d", time.Now().UnixNano(), wildcardProbeSeq.Add(1))
		for _, ip := range lookupHostsFn(ctx, label+"."+root, timeoutMs) {
			wild[ip] = true
		}
	}
	return wild
}

// isWildcardResult reports whether every resolved IP is one of the wildcard
// probe answers. A candidate that resolves to any *additional* IP is kept.
func isWildcardResult(resolved []string, wildcardIPs map[string]bool) bool {
	if len(resolved) == 0 || len(wildcardIPs) == 0 {
		return false
	}
	for _, ip := range resolved {
		if !wildcardIPs[ip] {
			return false
		}
	}
	return true
}

func runSubdomainBrute(rc *RunContext, params map[string]any) error {
	wordlist := pstr(params, "wordlist", "common")
	threads := pint(params, "threads", 20)
	timeout := pint(params, "timeout", 2000)
	excludeWildcard := pbool(params, "exclude_wildcard", true)
	words, err := ResolveWords(rc.Store, "subdomain", wordlist)
	if err != nil {
		return err
	}
	hosts := rc.SnapshotHosts()
	// Only enumerate under real hostnames.
	roots := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if !isIP(h) {
			roots = append(roots, h)
		}
	}
	if len(roots) == 0 || len(words) == 0 {
		rc.Progress(1, 1)
		return nil
	}

	wildcardHint := "关闭"
	if excludeWildcard {
		wildcardHint = "开启"
	}
	rc.Logf("子域名爆破开始：%d 个父域名，字典 %s 共 %d 条，并发 %d，超时 %dms，泛域名解析排除：%s",
		len(roots), DictDisplayName(rc.Store, "subdomain", wordlist), len(words), threads, timeout, wildcardHint)

	// Wildcard detection: every root is probed with random labels before any
	// dictionary lookup, and candidates whose answers are exactly the wildcard
	// answers are dropped.
	wildcards := map[string]map[string]bool{}
	if excludeWildcard {
		probeTimeout := timeout
		if probeTimeout > 1500 {
			probeTimeout = 1500
		}
		for _, root := range roots {
			wild := detectWildcardIPs(rc.Ctx, root, probeTimeout, 2)
			if len(wild) > 0 {
				wildcards[root] = wild
				rc.Logf("检测到泛域名解析：*.%s → %s（解析结果相同的候选将被排除）", root, strings.Join(SortedKeys(wild), ", "))
			}
		}
	}

	total := len(roots) * len(words)
	var done atomic.Int64
	var wildcardSkipped atomic.Int64
	found := 0
	var foundMu sync.Mutex

	parallelN(rc.Ctx, total, threads, func(i int) {
		root := roots[i/len(words)]
		word := words[i%len(words)]
		candidate := word + "." + root
		resolved := lookupHostsFn(rc.Ctx, candidate, timeout)
		done.Add(1)
		rc.Progress(int(done.Load()), total)
		if len(resolved) == 0 {
			return
		}
		if wild, ok := wildcards[root]; ok && isWildcardResult(resolved, wild) {
			wildcardSkipped.Add(1)
			return
		}
		if !rc.AddHost(candidate) {
			return
		}
		first := resolved[0]
		for _, ip := range resolved {
			rc.AddIP(ip)
			rc.upsertIP(ip, "subdomain-brute")
		}
		rc.upsert(store.AssetInput{
			Type: "domain", Value: candidate, Host: candidate, IP: first,
			Source: "subdomain-brute", Raw: map[string]any{"ips": resolved, "root": root},
		})
		foundMu.Lock()
		found++
		foundMu.Unlock()
		rc.Logf("发现子域名 %s → %s", candidate, strings.Join(resolved, ", "))
	})
	if n := wildcardSkipped.Load(); n > 0 {
		rc.Logf("泛域名解析排除：跳过 %d 个解析结果与泛解析相同的候选", n)
	}
	rc.Logf("子域名爆破完成：%d 个父域名 × %d 个字典项，发现 %d 个新子域名", len(roots), len(words), found)
	return rc.Ctx.Err()
}

// resolveAllHosts is used by tools that need IPs even if dns-resolve wasn't in
// the template. It resolves snapshot hosts and records new IP assets.
func resolveAllHosts(rc *RunContext, timeoutMs int, threads int) {
	hosts := rc.SnapshotHosts()
	var newIPs []string
	var mu sync.Mutex
	parallelN(rc.Ctx, len(hosts), threads, func(i int) {
		host := hosts[i]
		if isIP(host) {
			return
		}
		for _, ip := range lookupHosts(rc.Ctx, host, timeoutMs) {
			if rc.AddIP(ip) {
				mu.Lock()
				newIPs = append(newIPs, ip)
				mu.Unlock()
			}
		}
	})
	for _, ip := range newIPs {
		rc.upsertIP(ip, "dns-resolve")
	}
}

// --- tcp-connect ------------------------------------------------------------

func runTCPConnect(rc *RunContext, params map[string]any) error {
	defTimeout := pint(params, "timeout", 800)
	threads := pint(params, "threads", 60)
	ports := parsePorts(pstr(params, "ports", "web"))
	if len(ports) == 0 {
		rc.Logf("端口范围为空，跳过端口扫描")
		rc.Progress(1, 1)
		return nil
	}
	resolveAllHosts(rc, defTimeout*3, minInt(threads, 30))
	ips := rc.SnapshotIPs()
	if len(ips) == 0 {
		rc.Logf("没有可扫描的 IP（DNS 未解析到结果）")
		rc.Progress(1, 1)
		return nil
	}
	total := len(ips) * len(ports)
	var done atomic.Int64
	opened := 0
	var openedMu sync.Mutex

	parallelN(rc.Ctx, total, threads, func(i int) {
		ip := ips[i/len(ports)]
		port := ports[i%len(ports)]
		addr := net.JoinHostPort(ip, strconv.Itoa(port))
		dialer := net.Dialer{Timeout: time.Duration(defTimeout) * time.Millisecond}
		conn, err := dialer.DialContext(rc.Ctx, "tcp", addr)
		done.Add(1)
		rc.Progress(int(done.Load()), total)
		if err != nil {
			return
		}
		_ = conn.Close()
		service := portService(port)
		scheme := schemeForPort(port)
		rc.upsert(store.AssetInput{
			Type: "service", Value: addr, Host: ip, IP: ip, Port: port,
			Scheme: scheme, Service: service, Source: "tcp-connect",
		})
		if rc.AddService(addr, &ServiceRef{Host: ip, IP: ip, Port: port, Scheme: scheme}) {
			openedMu.Lock()
			opened++
			openedMu.Unlock()
			rc.Logf("开放端口 %s (%s)", addr, service)
		}
	})
	rc.Logf("端口扫描完成：%d 个 IP × %d 个端口，发现 %d 个开放端口", len(ips), len(ports), opened)
	return rc.Ctx.Err()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// --- http-probe -------------------------------------------------------------

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

func extractTitle(body string) string {
	m := titleRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	t := strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
	r := []rune(t)
	if len(r) > 120 {
		t = string(r[:120]) + "…"
	}
	return t
}

// urlFor builds scheme://host:port while omitting default ports.
func urlFor(scheme, host string, port int) string {
	h := host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		h = "[" + host + "]"
	}
	if (scheme == "http" && port == 80) || (scheme == "https" && port == 443) || port == 0 {
		return scheme + "://" + h
	}
	return scheme + "://" + h + ":" + strconv.Itoa(port)
}

type probeCandidate struct {
	URL    string
	Host   string
	IP     string
	Port   int
	Scheme string
}

func runHTTPProbe(rc *RunContext, params map[string]any) error {
	timeout := pint(params, "timeout", 5000)
	threads := pint(params, "threads", 10)
	follow := pbool(params, "follow_redirects", true)

	seen := map[string]bool{}
	var candidates []probeCandidate
	addCandidate := func(c probeCandidate) {
		if c.URL == "" || seen[c.URL] {
			return
		}
		if _, err := url.ParseRequestURI(c.URL); err != nil {
			return
		}
		seen[c.URL] = true
		candidates = append(candidates, c)
	}

	for _, host := range rc.SnapshotHosts() {
		if isIP(host) {
			continue
		}
		addCandidate(probeCandidate{URL: urlFor("http", host, 80), Host: host, Port: 80, Scheme: "http"})
		addCandidate(probeCandidate{URL: urlFor("https", host, 443), Host: host, Port: 443, Scheme: "https"})
	}
	for key, svc := range rc.SnapshotServices() {
		scheme := svc.Scheme
		if scheme != "http" && scheme != "https" {
			scheme = schemeForPort(svc.Port)
		}
		host := svc.Host
		if host == "" {
			host = svc.IP
		}
		if host == "" {
			// key is "host:port"
			if h, _, err := net.SplitHostPort(key); err == nil {
				host = h
			}
		}
		addCandidate(probeCandidate{URL: urlFor(scheme, host, svc.Port), Host: host, IP: svc.IP, Port: svc.Port, Scheme: scheme})
	}
	for _, u := range rc.SnapshotURLs() {
		pu, err := url.Parse(u)
		if err != nil || pu.Scheme == "" || pu.Host == "" {
			continue
		}
		port := 0
		if p := pu.Port(); p != "" {
			port, _ = strconv.Atoi(p)
		}
		if port == 0 {
			if pu.Scheme == "https" {
				port = 443
			} else {
				port = 80
			}
		}
		addCandidate(probeCandidate{URL: u, Host: pu.Hostname(), Port: port, Scheme: pu.Scheme})
	}

	if len(candidates) == 0 {
		rc.Progress(1, 1)
		return nil
	}

	ipCache := sync.Map{} // hostname -> resolved ip (string)
	getIP := func(host string) string {
		if isIP(host) {
			return host
		}
		if v, ok := ipCache.Load(host); ok {
			return v.(string)
		}
		ip := ""
		if parts := lookupHosts(rc.Ctx, host, timeout); len(parts) > 0 {
			ip = parts[0]
		}
		ipCache.Store(host, ip)
		return ip
	}

	tlsTransport := &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, // scanning arbitrary hosts; never trust their certs
		DisableKeepAlives:   false,
		MaxIdleConnsPerHost: 4,
		ForceAttemptHTTP2:   true,
	}
	client := &http.Client{
		Transport: tlsTransport,
		Timeout:   time.Duration(timeout) * time.Millisecond,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if !follow || len(via) >= 5 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	defer tlsTransport.CloseIdleConnections()

	var done atomic.Int64
	hitCount := 0
	var hitMu sync.Mutex

	parallelN(rc.Ctx, len(candidates), threads, func(i int) {
		cand := candidates[i]
		defer func() {
			done.Add(1)
			rc.Progress(int(done.Load()), len(candidates))
		}()

		req, err := http.NewRequestWithContext(rc.Ctx, http.MethodGet, cand.URL, nil)
		if err != nil {
			return
		}
		req.Header.Set("User-Agent", "ScopeLite/1.0 (asset discovery)")
		req.Header.Set("Accept", "*/*")
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		_ = resp.Body.Close()
		body := string(bodyBytes)
		server := resp.Header.Get("Server")
		powered := resp.Header.Get("X-Powered-By")
		tech := detectTech(server, powered, body)
		title := extractTitle(body)
		ip := cand.IP
		if ip == "" {
			ip = getIP(cand.Host)
		}

		raw := map[string]any{
			"finalUrl": resp.Request.URL.String(),
			"length":   len(bodyBytes),
			"headers": map[string]string{
				"server":       server,
				"x-powered-by": powered,
				"content-type": resp.Header.Get("Content-Type"),
			},
		}
		rc.upsert(store.AssetInput{
			Type: "url", Value: cand.URL, Host: cand.Host, IP: ip, Port: cand.Port,
			Scheme: cand.Scheme, StatusCode: resp.StatusCode, Title: title, Server: server,
			Tech: tech, Source: "http-probe", Raw: raw,
		})
		rc.AddURL(cand.URL)

		// Make sure a responding web endpoint also exists as a service asset.
		svcHost := cand.Host
		if ip != "" {
			svcHost = ip
		}
		svcKey := net.JoinHostPort(svcHost, strconv.Itoa(cand.Port))
		svcName := "http"
		if cand.Scheme == "https" {
			svcName = "https"
		}
		if rc.AddService(svcKey, &ServiceRef{Host: cand.Host, IP: ip, Port: cand.Port, Scheme: cand.Scheme}) {
			rc.upsert(store.AssetInput{
				Type: "service", Value: svcKey, Host: cand.Host, IP: ip, Port: cand.Port,
				Scheme: cand.Scheme, Service: svcName, Source: "http-probe",
			})
		}
		hitMu.Lock()
		hitCount++
		hitMu.Unlock()
		if title != "" {
			rc.Logf("%d %s — %s", resp.StatusCode, cand.URL, title)
		} else {
			rc.Logf("%d %s", resp.StatusCode, cand.URL)
		}
	})
	rc.Logf("HTTP 探测完成：%d 个候选地址，%d 个响应", len(candidates), hitCount)
	return rc.Ctx.Err()
}

// --- dir-probe --------------------------------------------------------------

func runDirProbe(rc *RunContext, params map[string]any) error {
	wordlist := pstr(params, "wordlist", "common")
	threads := pint(params, "threads", 10)
	timeout := pint(params, "timeout", 4000)
	words, err := ResolveWords(rc.Store, "dir", wordlist)
	if err != nil {
		return err
	}

	urls := rc.SnapshotURLs()
	var bases []string
	for _, u := range urls {
		pu, err := url.Parse(u)
		if err != nil || pu.Host == "" {
			continue
		}
		if pu.Path == "" || pu.Path == "/" {
			bases = append(bases, strings.TrimRight(u, "/"))
		}
	}
	if len(bases) == 0 || len(words) == 0 {
		rc.Logf("目录探测：没有根 URL 可探测")
		rc.Progress(1, 1)
		return nil
	}
	total := len(bases) * len(words)
	var done atomic.Int64
	found := 0
	var foundMu sync.Mutex

	client := &http.Client{
		Timeout: time.Duration(timeout) * time.Millisecond,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()

	parallelN(rc.Ctx, total, threads, func(i int) {
		base := bases[i/len(words)]
		word := words[i%len(words)]
		full := base + "/" + strings.TrimLeft(word, "/")
		defer func() {
			done.Add(1)
			rc.Progress(int(done.Load()), total)
		}()
		req, err := http.NewRequestWithContext(rc.Ctx, http.MethodGet, full, nil)
		if err != nil {
			return
		}
		req.Header.Set("User-Agent", "ScopeLite/1.0 (dir discovery)")
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		status := resp.StatusCode
		if status == http.StatusNotFound || status == http.StatusMethodNotAllowed || status == http.StatusBadRequest || status == http.StatusBadGateway {
			return
		}
		if status >= 500 {
			return
		}
		pu, _ := url.Parse(full)
		bu, _ := url.Parse(base)
		body := string(bodyBytes)
		server := resp.Header.Get("Server")
		title := extractTitle(body)
		port := 80
		if p := pu.Port(); p != "" {
			port, _ = strconv.Atoi(p)
		} else if pu.Scheme == "https" {
			port = 443
		}
		ip := ""
		if isIP(pu.Hostname()) {
			ip = pu.Hostname()
		}
		rc.upsert(store.AssetInput{
			Type: "url", Value: full, Host: pu.Hostname(), IP: ip, Port: port,
			Scheme: pu.Scheme, StatusCode: status, Title: title, Server: server,
			Tech: detectTech(server, resp.Header.Get("X-Powered-By"), body), Source: "dir-probe",
			Raw: map[string]any{"base": bu.String(), "length": len(bodyBytes)},
		})
		rc.AddURL(full)
		foundMu.Lock()
		found++
		foundMu.Unlock()
		rc.Logf("%d %s", status, full)
	})
	rc.Logf("目录探测完成：%d 个站点 × %d 条路径，发现 %d 个有效路径", len(bases), len(words), found)
	return rc.Ctx.Err()
}
