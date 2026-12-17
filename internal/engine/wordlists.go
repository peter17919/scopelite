package engine

import (
	"strconv"
	"strings"
)

var subdomainSmall = []string{
	"www", "mail", "api", "dev", "test", "staging", "admin", "blog", "shop", "cdn",
	"static", "img", "m", "app", "portal", "docs", "wiki", "status", "monitor", "git",
	"vpn", "ftp", "smtp", "ns1", "ns2", "oa", "crm", "erp", "login", "sso",
	"auth", "assets", "media", "beta", "demo", "help", "support", "download",
}

var subdomainCommon = []string{
	"www", "mail", "api", "dev", "test", "staging", "admin", "blog", "shop", "cdn",
	"static", "img", "image", "images", "m", "wap", "app", "apps", "portal", "docs",
	"wiki", "status", "monitor", "git", "gitlab", "jenkins", "vpn", "ftp", "smtp", "imap",
	"pop", "mx", "ns1", "ns2", "ns3", "dns", "ns", "oa", "crm", "erp", "hr", "finance",
	"login", "sso", "auth", "account", "accounts", "assets", "media", "video", "files",
	"file", "upload", "uploads", "download", "beta", "demo", "help", "support", "service",
	"services", "gateway", "proxy", "cloud", "network", "internal", "intranet", "office",
	"remote", "web", "webmail", "console", "manage", "manager", "dashboard", "kibana",
	"grafana", "prometheus", "alert", "redis", "mysql", "db", "database", "mongo", "mongodb",
	"kafka", "rabbitmq", "elastic", "elasticsearch", "logstash", "consul", "vault", "sentry",
	"sonar", "nexus", "jira", "confluence", "harbor", "registry", "k8s", "kubernetes",
	"stage", "pre", "preprod", "uat", "prod", "release", "sandbox", "devops", "ci", "build",
	"mirror", "storage", "backup", "logs", "log", "search", "apollo", "nacos", "test1",
	"test2", "dev1", "dev2", "api-dev", "api-test", "api-prod", "prod-api", "uat-api",
}

var dirSmall = []string{
	"admin", "login", "api", "robots.txt", "sitemap.xml", ".git/HEAD", ".env",
	"config.json", "backup", "swagger", "health", "metrics", "docs",
}

var dirCommon = []string{
	"admin", "administrator", "manage", "manager", "console", "dashboard", "login",
	"login.php", "admin.php", "api", "api/v1", "api/v2", "v1", "v2", "graphql", "swagger",
	"swagger-ui.html", "swagger/index.html", "openapi.json", "api-docs", "v2/api-docs",
	"v3/api-docs", "docs", "health", "healthz", "status", "metrics", "actuator",
	"actuator/health", "actuator/env", "server-status", "server-info", "robots.txt",
	"sitemap.xml", "sitemap.xml.gz", ".well-known/security.txt", ".git/HEAD", ".git/config",
	".gitignore", ".env", ".svn/entries", ".htaccess", ".DS_Store", "wp-admin", "wp-login.php",
	"wp-content", "phpinfo.php", "info.php", "phpmyadmin", "index.php", "index.html",
	"web.config", "config.json", "config.php", "composer.json", "package.json",
	"Dockerfile", "docker-compose.yml", "backup", "backup.zip", "backup.tar.gz", "db.sql",
	"dump.sql", "upload", "uploads", "files", "static", "assets", "public", "test", "debug",
	"trace", "error", "user", "users", "settings", "cgi-bin/", "console/login", "crossdomain.xml",
}

var webPorts = []int{80, 443, 8000, 8080, 8443, 8888, 3000, 5000, 9000, 9200}

var top100Ports = []int{
	21, 22, 23, 25, 53, 80, 81, 110, 111, 135, 139, 143, 161, 389, 443, 445, 465, 500, 512,
	513, 514, 548, 554, 587, 593, 623, 631, 636, 873, 902, 989, 990, 993, 995, 1080, 1099,
	112, 1723, 1433, 1521, 1720, 1883, 2049, 2181, 2375, 2376, 3000, 3306, 3389, 4443, 4444,
	4567, 4786, 5000, 5001, 5060, 5061, 5432, 5672, 5632, 5900, 5901, 5984, 5985, 5986, 6000,
	6379, 6443, 6666, 7001, 7002, 7070, 7071, 8000, 8001, 8008, 8009, 8010, 8080, 8081, 8082,
	8083, 8086, 8088, 8089, 8161, 8180, 8200, 8383, 8443, 8500, 8686, 8880, 8888, 8983, 9000,
	9001, 9042, 9090, 9092, 9200, 9300, 9418, 9500, 9999, 10000, 11211, 15672, 27017, 27018,
}

var portServices = map[int]string{
	21: "ftp", 22: "ssh", 23: "telnet", 25: "smtp", 53: "dns", 80: "http", 81: "http",
	110: "pop3", 111: "rpcbind", 135: "msrpc", 139: "netbios-ssn", 143: "imap", 161: "snmp",
	443: "https", 445: "microsoft-ds", 465: "smtps", 554: "rtsp", 587: "submission",
	631: "ipp", 636: "ldaps", 873: "rsync", 993: "imaps", 995: "pop3s", 1080: "socks",
	1433: "mssql", 1521: "oracle", 1883: "mqtt", 2049: "nfs", 2181: "zookeeper",
	2375: "docker", 2376: "docker-tls", 3000: "http", 3306: "mysql", 3389: "rdp",
	5000: "http", 5432: "postgresql", 5672: "amqp", 5900: "vnc", 5984: "couchdb",
	5985: "winrm", 6379: "redis", 6443: "kubernetes-api", 7001: "weblogic", 7002: "weblogic",
	8000: "http", 8001: "http", 8008: "http", 8009: "ajp", 8010: "http", 8080: "http",
	8081: "http", 8082: "http", 8083: "http", 8086: "influxdb", 8088: "http", 8089: "http",
	8161: "activemq", 8180: "http", 8200: "vault", 8383: "http", 8443: "https", 8500: "consul",
	8686: "http", 8880: "http", 8888: "http", 8983: "solr", 9000: "http", 9001: "supervisor",
	9042: "cassandra", 9090: "http", 9092: "kafka", 9200: "elasticsearch", 9300: "elasticsearch-tcp",
	9418: "git", 9500: "http", 9999: "http", 10000: "webmin", 11211: "memcached",
	15672: "rabbitmq-management", 27017: "mongodb", 27018: "mongodb",
}

func portService(port int) string {
	if s, ok := portServices[port]; ok {
		return s
	}
	return "unknown"
}

func schemeForPort(port int) string {
	if port == 443 || port == 8443 || port == 9443 || port == 6443 {
		return "https"
	}
	return "http"
}

// parsePorts understands presets ("web", "top100"), comma lists and ranges.
func parsePorts(spec string) []int {
	spec = strings.ToLower(strings.TrimSpace(spec))
	if spec == "" || spec == "web" {
		return append([]int{}, webPorts...)
	}
	if spec == "top100" {
		return append([]int{}, top100Ports...)
	}
	seen := map[int]bool{}
	var out []int
	add := func(p int) {
		if p > 0 && p < 65536 && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, part := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 == nil && err2 == nil && lo <= hi && hi-lo <= 65535 {
				for p := lo; p <= hi; p++ {
					add(p)
				}
			}
			continue
		}
		if p, err := strconv.Atoi(part); err == nil {
			add(p)
		}
	}
	return out
}

func subdomainWords(which string) []string {
	if which == "small" {
		return subdomainSmall
	}
	return subdomainCommon
}

func dirWords(which string) []string {
	if which == "small" {
		return dirSmall
	}
	return dirCommon
}

type techRule struct {
	name   string
	server []string
	power  []string
	body   []string
}

var techRules = []techRule{
	{name: "Nginx", server: []string{"nginx"}},
	{name: "Apache", server: []string{"apache"}},
	{name: "OpenResty", server: []string{"openresty"}},
	{name: "Caddy", server: []string{"caddy"}},
	{name: "IIS", server: []string{"microsoft-iis", "iis"}},
	{name: "Cloudflare", server: []string{"cloudflare"}},
	{name: "Tomcat", server: []string{"tomcat"}, body: []string{"apache tomcat"}},
	{name: "Jetty", server: []string{"jetty"}},
	{name: "Kestrel", server: []string{"kestrel"}},
	{name: "LiteSpeed", server: []string{"litespeed"}},
	{name: "PHP", power: []string{"php"}, body: []string{"x-powered-by: php"}},
	{name: "ASP.NET", power: []string{"asp.net"}, body: []string{"__viewstate"}},
	{name: "Express", power: []string{"express"}},
	{name: "Next.js", body: []string{"__next", "/_next/"}},
	{name: "Nuxt", body: []string{"__nuxt"}},
	{name: "Vue.js", body: []string{"data-v-", "__vue__"}},
	{name: "React", body: []string{"data-reactroot", "react-dom", "__react"}},
	{name: "Angular", body: []string{"ng-version", "ng-app"}},
	{name: "jQuery", body: []string{"jquery"}},
	{name: "Bootstrap", body: []string{"bootstrap.min", "bootstrap.css"}},
	{name: "WordPress", body: []string{"wp-content", "wp-includes"}},
	{name: "Discuz", body: []string{"discuz"}},
	{name: "Swagger UI", body: []string{"swagger-ui", "swaggerui"}},
	{name: "Grafana", body: []string{"grafana"}},
	{name: "Kibana", body: []string{"kibana"}},
	{name: "Jenkins", body: []string{"jenkins"}},
	{name: "Spring Boot", body: []string{"whitelabel error page"}},
	{name: "Django", body: []string{"csrfmiddlewaretoken"}},
}

// detectTech returns de-duplicated technology names found in a response.
func detectTech(server, poweredBy, body string) []string {
	server = strings.ToLower(server)
	poweredBy = strings.ToLower(poweredBy)
	body = strings.ToLower(body)
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, rule := range techRules {
		hit := false
		for _, s := range rule.server {
			if strings.Contains(server, s) {
				hit = true
				break
			}
		}
		if !hit {
			for _, s := range rule.power {
				if strings.Contains(poweredBy, s) {
					hit = true
					break
				}
			}
		}
		if !hit {
			for _, s := range rule.body {
				if strings.Contains(body, s) {
					hit = true
					break
				}
			}
		}
		if hit {
			add(rule.name)
		}
	}
	return out
}
