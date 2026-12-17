package store

import (
	"database/sql"
	"errors"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Enterprise-related sentinel errors.
var (
	ErrEnterpriseNameTaken = errors.New("enterprise name already exists")
	ErrRootTaken           = errors.New("root domain already assigned")
)

// ---------------------------------------------------------------------------
// Enterprise CRUD
// ---------------------------------------------------------------------------

func scanEnterpriseBase(r rowScanner) (Enterprise, error) {
	var e Enterprise
	err := r.Scan(&e.ID, &e.Name, &e.Description, &e.CreatedAt, &e.UpdatedAt)
	e.Roots = []EnterpriseRoot{}
	return e, err
}

func (s *Store) loadEnterpriseBase(id string) (*Enterprise, error) {
	row := s.db.QueryRow("SELECT id, name, description, created_at, updated_at FROM enterprises WHERE id = ?", id)
	e, err := scanEnterpriseBase(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// EnterpriseNameExists checks case-insensitive name uniqueness.
func (s *Store) EnterpriseNameExists(name, excludeID string) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM enterprises WHERE lower(name) = lower(?) AND id <> ?", name, excludeID).Scan(&n)
	return n > 0, err
}

// CreateEnterprise inserts a new enterprise.
func (s *Store) CreateEnterprise(name, description string) (*Enterprise, error) {
	now := Now()
	e := &Enterprise{ID: NewID(), Name: name, Description: description, CreatedAt: now, UpdatedAt: now, Roots: []EnterpriseRoot{}}
	_, err := s.db.Exec("INSERT INTO enterprises (id, name, description, created_at, updated_at) VALUES (?,?,?,?,?)",
		e.ID, e.Name, e.Description, e.CreatedAt, e.UpdatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrEnterpriseNameTaken
		}
		return nil, err
	}
	return e, nil
}

// UpdateEnterprise renames/updates an enterprise.
func (s *Store) UpdateEnterprise(id, name, description string) error {
	res, err := s.db.Exec("UPDATE enterprises SET name = ?, description = ?, updated_at = ? WHERE id = ?", name, description, Now(), id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrEnterpriseNameTaken
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteEnterprise removes an enterprise and releases its roots. Assets are
// untouched: attribution is computed dynamically from the root registrations.
func (s *Store) DeleteEnterprise(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("DELETE FROM enterprise_roots WHERE enterprise_id = ?", id); err != nil {
		return err
	}
	res, err := tx.Exec("DELETE FROM enterprises WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (s *Store) loadEnterpriseRoots(enterpriseID string) ([]EnterpriseRoot, error) {
	query := "SELECT id, enterprise_id, root_domain, created_at FROM enterprise_roots"
	var args []any
	if enterpriseID != "" {
		query += " WHERE enterprise_id = ?"
		args = append(args, enterpriseID)
	}
	query += " ORDER BY root_domain ASC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EnterpriseRoot{}
	for rows.Next() {
		var r EnterpriseRoot
		if err := rows.Scan(&r.ID, &r.EnterpriseID, &r.RootDomain, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// FindRootByDomain finds a registered root domain anywhere.
func (s *Store) FindRootByDomain(domain string) (*EnterpriseRoot, error) {
	var r EnterpriseRoot
	err := s.db.QueryRow("SELECT id, enterprise_id, root_domain, created_at FROM enterprise_roots WHERE root_domain = ?", domain).
		Scan(&r.ID, &r.EnterpriseID, &r.RootDomain, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// AddEnterpriseRoot registers a normalized root domain under an enterprise.
func (s *Store) AddEnterpriseRoot(enterpriseID, domain string) (*EnterpriseRoot, error) {
	r := &EnterpriseRoot{ID: NewID(), EnterpriseID: enterpriseID, RootDomain: domain, CreatedAt: Now()}
	_, err := s.db.Exec("INSERT INTO enterprise_roots (id, enterprise_id, root_domain, created_at) VALUES (?,?,?,?)",
		r.ID, r.EnterpriseID, r.RootDomain, r.CreatedAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrRootTaken
		}
		return nil, err
	}
	return r, nil
}

// DeleteEnterpriseRoot removes one root registration scoped to its enterprise.
func (s *Store) DeleteEnterpriseRoot(enterpriseID, rootID string) error {
	res, err := s.db.Exec("DELETE FROM enterprise_roots WHERE id = ? AND enterprise_id = ?", rootID, enterpriseID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListEnterprises returns enterprises with roots, hierarchy counts, and
// dynamically computed attribution.
func (s *Store) ListEnterprises() ([]Enterprise, error) {
	rows, err := s.db.Query("SELECT id, name, description, created_at, updated_at FROM enterprises ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	ents := []Enterprise{}
	for rows.Next() {
		e, err := scanEnterpriseBase(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		ents = append(ents, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ents) == 0 {
		return ents, nil
	}
	assets, err := s.loadHierarchyAssets()
	if err != nil {
		return nil, err
	}
	for i := range ents {
		roots, err := s.loadEnterpriseRoots(ents[i].ID)
		if err != nil {
			return nil, err
		}
		ents[i].Roots = roots
		s.enrichEnterprise(&ents[i], assets)
	}
	return ents, nil
}

// GetEnterprise returns one enterprise with roots and counts (no trees).
func (s *Store) GetEnterprise(id string) (*Enterprise, error) {
	e, err := s.loadEnterpriseBase(id)
	if err != nil {
		return nil, err
	}
	roots, err := s.loadEnterpriseRoots(id)
	if err != nil {
		return nil, err
	}
	e.Roots = roots
	assets, err := s.loadHierarchyAssets()
	if err != nil {
		return nil, err
	}
	s.enrichEnterprise(e, assets)
	return e, nil
}

// GetEnterpriseRoots loads an enterprise together with its root registrations
// only (no hierarchy computation). Used when creating an enterprise scan task.
func (s *Store) GetEnterpriseRoots(id string) (*Enterprise, error) {
	e, err := s.loadEnterpriseBase(id)
	if err != nil {
		return nil, err
	}
	roots, err := s.loadEnterpriseRoots(id)
	if err != nil {
		return nil, err
	}
	e.Roots = roots
	return e, nil
}

// GetEnterpriseTree returns the enterprise plus the full hierarchy for each of
// its root domains.
func (s *Store) GetEnterpriseTree(id string) (*Enterprise, []HierarchyRoot, error) {
	e, err := s.loadEnterpriseBase(id)
	if err != nil {
		return nil, nil, err
	}
	roots, err := s.loadEnterpriseRoots(id)
	if err != nil {
		return nil, nil, err
	}
	e.Roots = roots
	assets, err := s.loadHierarchyAssets()
	if err != nil {
		return nil, nil, err
	}
	trees := s.enrichEnterprise(e, assets)
	return e, trees, nil
}

// GetRootHierarchy builds the hierarchy for any root domain, registered or not.
func (s *Store) GetRootHierarchy(domain string) (*HierarchyRoot, error) {
	domain = NormalizeHost(domain)
	reg, err := s.FindRootByDomain(domain)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	assets, err := s.loadHierarchyAssets()
	if err != nil {
		return nil, err
	}
	enterpriseID, enterpriseName := "", ""
	if reg != nil {
		enterpriseID = reg.EnterpriseID
		if e, err := s.loadEnterpriseBase(reg.EnterpriseID); err == nil {
			enterpriseName = e.Name
		}
	}
	tree := buildRootHierarchy(domain, reg, assets, enterpriseID, enterpriseName)
	return &tree, nil
}

func (s *Store) enrichEnterprise(e *Enterprise, assets []Asset) []HierarchyRoot {
	trees := make([]HierarchyRoot, 0, len(e.Roots))
	for i := range e.Roots {
		root := e.Roots[i]
		tree := buildRootHierarchy(root.RootDomain, &root, assets, e.ID, e.Name)
		e.Roots[i].Counts = tree.Counts
		trees = append(trees, tree)
	}
	e.Counts = aggregateCounts(trees)
	return trees
}

func (s *Store) loadHierarchyAssets() ([]Asset, error) {
	rows, err := s.db.Query(`SELECT ` + assetColumns + ` FROM assets a LEFT JOIN tasks t ON t.id = a.task_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Asset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Hierarchy builder (enterprise → root → subdomain → IP → port → service → URL)
// ---------------------------------------------------------------------------

type subBuild struct {
	Host     string
	Apex     bool
	AssetID  string
	Source   string
	LastSeen string
	ipKeys   []string
	ips      map[string]*ipBuild
}

type ipBuild struct {
	IP       string
	AssetID  string
	Private  bool
	LastSeen string
	portKeys []int
	ports    map[int]*portBuild
}

type portBuild struct {
	Port     int
	svcKeys  []string
	services map[string]*ServiceNode
}

func (sb *subBuild) ensureIP(ip, assetID, lastSeen string) *ipBuild {
	ip = normalizeIP(ip)
	if ip == "" {
		return nil
	}
	if ib, ok := sb.ips[ip]; ok {
		if ib.AssetID == "" {
			ib.AssetID = assetID
		}
		if lastSeen > ib.LastSeen {
			ib.LastSeen = lastSeen
		}
		return ib
	}
	ib := &ipBuild{IP: ip, AssetID: assetID, Private: isPrivateIPString(ip), LastSeen: lastSeen, ports: map[int]*portBuild{}}
	sb.ips[ip] = ib
	sb.ipKeys = append(sb.ipKeys, ip)
	return ib
}

func (ib *ipBuild) ensurePort(port int) *portBuild {
	if pb, ok := ib.ports[port]; ok {
		return pb
	}
	pb := &portBuild{Port: port, services: map[string]*ServiceNode{}}
	ib.ports[port] = pb
	ib.portKeys = append(ib.portKeys, port)
	return pb
}

func (pb *portBuild) ensureService(name, scheme, assetID string) *ServiceNode {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "unknown"
	}
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	key := name + "|" + scheme
	if sv, ok := pb.services[key]; ok {
		if sv.AssetID == "" {
			sv.AssetID = assetID
		}
		if sv.Scheme == "" {
			sv.Scheme = scheme
		}
		return sv
	}
	sv := &ServiceNode{Name: name, Scheme: scheme, AssetID: assetID, URLs: []URLNode{}}
	pb.services[key] = sv
	pb.svcKeys = append(pb.svcKeys, key)
	return sv
}

// NormalizeHost lowercases and trims a hostname.
func NormalizeHost(h string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
}

func normalizeIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	if parsed := net.ParseIP(ip); parsed != nil {
		return parsed.String()
	}
	return strings.ToLower(ip)
}

func hostInRoot(host, root string) bool {
	host, root = NormalizeHost(host), NormalizeHost(root)
	if host == "" || root == "" {
		return false
	}
	return host == root || strings.HasSuffix(host, "."+root)
}

func isPrivateIPString(value string) bool {
	ip := net.ParseIP(value)
	if ip == nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func maxTime(a, b string) string {
	if a > b {
		return a
	}
	return b
}

func assetIPs(a Asset) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(v string) {
		v = normalizeIP(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	switch v := a.Raw["ips"].(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, s := range v {
			add(s)
		}
	}
	if a.IP != "" {
		add(a.IP)
	}
	return out
}

func guessServiceName(port int, scheme string) string {
	scheme = strings.ToLower(scheme)
	if scheme == "https" {
		return "https"
	}
	if scheme == "http" {
		return "http"
	}
	switch port {
	case 21:
		return "ftp"
	case 22:
		return "ssh"
	case 23:
		return "telnet"
	case 25:
		return "smtp"
	case 53:
		return "dns"
	case 80:
		return "http"
	case 110:
		return "pop3"
	case 143:
		return "imap"
	case 443:
		return "https"
	case 445:
		return "smb"
	case 1433:
		return "mssql"
	case 3306:
		return "mysql"
	case 3389:
		return "rdp"
	case 5432:
		return "postgresql"
	case 6379:
		return "redis"
	case 8080, 8000, 8888, 8008, 8081:
		return "http"
	case 8443:
		return "https"
	case 9200:
		return "elasticsearch"
	case 27017:
		return "mongodb"
	}
	return "unknown"
}

func portFromAddress(addr string) int {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		if n, err := strconv.Atoi(p); err == nil {
			return n
		}
	}
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		if n, err := strconv.Atoi(addr[i+1:]); err == nil {
			return n
		}
	}
	return 0
}

func sortIPKeys(keys []string) {
	sort.Slice(keys, func(i, j int) bool {
		a, b := net.ParseIP(keys[i]), net.ParseIP(keys[j])
		a4 := a != nil && a.To4() != nil
		b4 := b != nil && b.To4() != nil
		if a4 != b4 {
			return a4
		}
		return keys[i] < keys[j]
	})
}

func buildRootHierarchy(rootDomain string, reg *EnterpriseRoot, assets []Asset, enterpriseID, enterpriseName string) HierarchyRoot {
	rootDomain = NormalizeHost(rootDomain)
	out := HierarchyRoot{
		RootDomain: rootDomain, EnterpriseID: enterpriseID, EnterpriseName: enterpriseName,
		Registered: reg != nil, Subdomains: []SubdomainNode{},
	}
	if reg != nil {
		out.RootID = reg.ID
		out.CreatedAt = reg.CreatedAt
	}

	ipAssets := map[string]Asset{}
	for _, a := range assets {
		if a.Type == "ip" {
			key := normalizeIP(a.Value)
			if key != "" {
				ipAssets[key] = a
			}
		}
	}

	subs := map[string]*subBuild{}
	ensureSub := func(host string, apex bool) *subBuild {
		host = NormalizeHost(host)
		if sb, ok := subs[host]; ok {
			if apex {
				sb.Apex = true
			}
			return sb
		}
		sb := &subBuild{Host: host, Apex: apex, ips: map[string]*ipBuild{}}
		subs[host] = sb
		return sb
	}
	attachIP := func(sb *subBuild, ip, lastSeen string) *ipBuild {
		ip = normalizeIP(ip)
		if ip == "" || sb == nil {
			return nil
		}
		ib := sb.ensureIP(ip, "", "")
		if a, ok := ipAssets[ip]; ok {
			if ib.AssetID == "" {
				ib.AssetID = a.ID
			}
			ib.LastSeen = maxTime(ib.LastSeen, a.UpdatedAt)
			if sb.Source == "" {
				sb.Source = a.Source
			}
		}
		ib.LastSeen = maxTime(ib.LastSeen, lastSeen)
		sb.LastSeen = maxTime(sb.LastSeen, maxTime(lastSeen, ib.LastSeen))
		return ib
	}

	// The root (apex) node always exists, even before it is scanned.
	ensureSub(rootDomain, true)

	// 1) Domain assets → subdomain nodes + resolved IPs.
	for _, a := range assets {
		if a.Type != "domain" {
			continue
		}
		host := NormalizeHost(a.Value)
		if host == "" {
			host = NormalizeHost(a.Host)
		}
		if !hostInRoot(host, rootDomain) {
			continue
		}
		sb := ensureSub(host, host == rootDomain)
		if sb.AssetID == "" {
			sb.AssetID = a.ID
		}
		if sb.Source == "" {
			sb.Source = a.Source
		}
		sb.LastSeen = maxTime(sb.LastSeen, a.UpdatedAt)
		for _, ip := range assetIPs(a) {
			attachIP(sb, ip, a.UpdatedAt)
		}
	}

	// 2) URL assets → under the matching subdomain's IP / port / service.
	for _, a := range assets {
		if a.Type != "url" {
			continue
		}
		host := NormalizeHost(a.Host)
		scheme := strings.ToLower(a.Scheme)
		port := a.Port
		if pu, err := url.Parse(a.Value); err == nil {
			if host == "" {
				host = NormalizeHost(pu.Hostname())
			}
			if scheme == "" {
				scheme = strings.ToLower(pu.Scheme)
			}
			if port == 0 {
				if ps := pu.Port(); ps != "" {
					port, _ = strconv.Atoi(ps)
				} else if scheme == "https" {
					port = 443
				} else {
					port = 80
				}
			}
		}
		if scheme == "" {
			scheme = "http"
		}
		if port == 0 {
			continue
		}
		svcName := scheme
		urlNode := URLNode{
			ID: a.ID, Value: a.Value, StatusCode: a.StatusCode, Title: a.Title,
			Server: a.Server, Tech: a.Tech, Source: a.Source, UpdatedAt: a.UpdatedAt,
		}
		appendURL := func(sb *subBuild, ip string) {
			if sb == nil {
				return
			}
			if ip == "" {
				if len(sb.ipKeys) == 0 {
					return
				}
				ip = sb.ipKeys[0]
			}
			ib := attachIP(sb, ip, a.UpdatedAt)
			if ib == nil {
				return
			}
			pb := ib.ensurePort(port)
			sv := pb.ensureService(svcName, scheme, "")
			for _, u := range sv.URLs {
				if u.ID == urlNode.ID {
					return
				}
			}
			sv.URLs = append(sv.URLs, urlNode)
			ib.LastSeen = maxTime(ib.LastSeen, a.UpdatedAt)
			sb.LastSeen = maxTime(sb.LastSeen, a.UpdatedAt)
		}

		if host != "" && hostInRoot(host, rootDomain) {
			sb := ensureSub(host, host == rootDomain)
			appendURL(sb, normalizeIP(a.IP))
		} else if ip := net.ParseIP(host); ip != nil {
			want := normalizeIP(ip.String())
			for _, sb := range subs {
				if _, ok := sb.ips[want]; ok {
					appendURL(sb, want)
				}
			}
		}
	}

	// 3) Service assets → under every subdomain that resolves to that IP.
	for _, a := range assets {
		if a.Type != "service" {
			continue
		}
		port := a.Port
		if port == 0 {
			port = portFromAddress(a.Value)
		}
		ip := normalizeIP(a.IP)
		if ip == "" {
			ip = normalizeIP(a.Host)
		}
		scheme := strings.ToLower(a.Scheme)
		svcName := strings.ToLower(a.Service)
		if svcName == "" || svcName == "unknown" {
			svcName = guessServiceName(port, scheme)
		}
		if scheme == "" {
			if svcName == "https" {
				scheme = "https"
			} else if svcName == "http" {
				scheme = "http"
			} else {
				scheme = guessServiceName(port, "")
			}
		}
		attachService := func(sb *subBuild, useIP string) {
			ib := attachIP(sb, useIP, a.UpdatedAt)
			if ib == nil {
				return
			}
			pb := ib.ensurePort(port)
			sv := pb.ensureService(svcName, scheme, a.ID)
			if sv.AssetID == "" {
				sv.AssetID = a.ID
			}
			if sv.Scheme == "" {
				sv.Scheme = scheme
			}
		}
		host := NormalizeHost(a.Host)
		if ip != "" {
			matched := false
			for _, sb := range subs {
				if _, ok := sb.ips[ip]; ok {
					attachService(sb, ip)
					matched = true
				}
			}
			if !matched && host != "" && hostInRoot(host, rootDomain) {
				attachService(ensureSub(host, host == rootDomain), ip)
			}
		} else if host != "" && hostInRoot(host, rootDomain) {
			sb := ensureSub(host, host == rootDomain)
			if len(sb.ipKeys) > 0 {
				attachService(sb, sb.ipKeys[0])
			}
		}
	}

	// 4) Flatten builders into stable, sorted output.
	hostKeys := make([]string, 0, len(subs))
	for h := range subs {
		hostKeys = append(hostKeys, h)
	}
	sort.Slice(hostKeys, func(i, j int) bool {
		a, b := hostKeys[i], hostKeys[j]
		if subs[a].Apex != subs[b].Apex {
			return subs[a].Apex
		}
		return a < b
	})

	for _, host := range hostKeys {
		sb := subs[host]
		node := SubdomainNode{
			Host: sb.Host, Apex: sb.Apex, AssetID: sb.AssetID,
			Source: sb.Source, LastSeen: sb.LastSeen, IPs: []IPNode{},
		}
		sortIPKeys(sb.ipKeys)
		for _, ipKey := range sb.ipKeys {
			ib := sb.ips[ipKey]
			ipn := IPNode{IP: ib.IP, AssetID: ib.AssetID, Private: ib.Private, LastSeen: ib.LastSeen, Ports: []PortNode{}}
			portKeys := append([]int{}, ib.portKeys...)
			sort.Ints(portKeys)
			for _, port := range portKeys {
				pb := ib.ports[port]
				keys := append([]string{}, pb.svcKeys...)
				keep := keys[:0]
				for _, k := range keys {
					if len(keys) > 1 && pb.services[k].Name == "unknown" {
						continue
					}
					keep = append(keep, k)
				}
				sort.Slice(keep, func(i, j int) bool {
					a, b := pb.services[keep[i]], pb.services[keep[j]]
					if a.Name != b.Name {
						return a.Name < b.Name
					}
					return a.Scheme < b.Scheme
				})
				pn := PortNode{Port: port, Protocol: "tcp", Services: []ServiceNode{}}
				for _, k := range keep {
					sv := pb.services[k]
					sort.Slice(sv.URLs, func(i, j int) bool { return sv.URLs[i].Value < sv.URLs[j].Value })
					pn.Services = append(pn.Services, *sv)
				}
				ipn.Ports = append(ipn.Ports, pn)
			}
			node.IPs = append(node.IPs, ipn)
		}
		out.Subdomains = append(out.Subdomains, node)
	}

	for _, s := range out.Subdomains {
		if s.Apex {
			out.RootAssetID = s.AssetID
			break
		}
	}
	out.Counts = aggregateCounts([]HierarchyRoot{out})
	return out
}

func aggregateCounts(trees []HierarchyRoot) HierarchyCounts {
	subdomains := map[string]bool{}
	ips := map[string]bool{}
	ports := map[string]bool{}
	services := map[string]bool{}
	urls := map[string]bool{}
	for _, tree := range trees {
		for _, s := range tree.Subdomains {
			if !s.Apex {
				subdomains[s.Host] = true
			}
			for _, ip := range s.IPs {
				ips[ip.IP] = true
				for _, p := range ip.Ports {
					key := ip.IP + ":" + strconv.Itoa(p.Port)
					ports[key] = true
					for _, sv := range p.Services {
						services[key+":"+sv.Name] = true
						for _, u := range sv.URLs {
							urls[u.ID] = true
						}
					}
				}
			}
		}
	}
	return HierarchyCounts{
		Subdomains: len(subdomains), IPs: len(ips), Ports: len(ports),
		Services: len(services), URLs: len(urls),
	}
}
