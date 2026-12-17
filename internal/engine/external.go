package engine

import (
	"bufio"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"scopelite/internal/store"
)

// External tools print one discovered item per line. The importer understands
// URLs, IP:port, host:port, bare IPs and hostnames; anything else is ignored.
var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// buildExternalArgs expands {placeholder} tokens inside the argument template.
// Supported tokens: any step parameter, plus {targets}, {targets_file} and
// {dict}/{wordlist} which resolve to the dictionary path.
func buildExternalArgs(step store.TaskStep, rc *RunContext, targetsFile, dictPath string) []string {
	targets := strings.Join(append(append(rc.SnapshotHosts(), rc.SnapshotIPs()...), rc.SnapshotURLs()...), "\n")
	repl := func(value string) string {
		for key, raw := range step.Params {
			if raw == nil {
				continue
			}
			token := "{" + key + "}"
			if !strings.Contains(value, token) {
				continue
			}
			value = strings.ReplaceAll(value, token, fmt.Sprint(raw))
		}
		value = strings.ReplaceAll(value, "{targets_file}", targetsFile)
		value = strings.ReplaceAll(value, "{targets}", targets)
		if dictPath != "" {
			value = strings.ReplaceAll(value, "{dict}", dictPath)
			value = strings.ReplaceAll(value, "{wordlist}", dictPath)
		}
		return value
	}

	template := strings.TrimSpace(step.Args)
	if template == "" {
		return nil
	}
	// Split on whitespace but keep quoted segments intact.
	var args []string
	var current strings.Builder
	var quote rune
	flush := func() {
		if current.Len() > 0 {
			args = append(args, repl(current.String()))
			current.Reset()
		}
	}
	for _, r := range template {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t' || r == '\n':
			flush()
		default:
			current.WriteRune(r)
		}
	}
	flush()
	return args
}

// DictKindForTool returns the dictionary family a tool's wordlist belongs to.
func DictKindForTool(toolKey string) string { return dictParamKind(toolKey) }

func dictParamKind(toolKey string) string {
	if toolKey == "dir-probe" {
		return "dir"
	}
	return "subdomain"
}

func resolveStepDict(step store.TaskStep, rc *RunContext) (string, error) {
	raw, ok := step.Params["wordlist"]
	if !ok {
		return "", nil
	}
	return ResolveDictPath(rc.Store, dictParamKind(step.Tool), fmt.Sprint(raw))
}

// runExternalTool executes a user-configured binary and imports its output.
func runExternalTool(rc *RunContext, step *store.TaskStep) error {
	path := strings.TrimSpace(step.Path)
	if path == "" {
		return fmt.Errorf("未配置外部程序路径")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("外部程序路径必须是绝对路径")
	}
	if stat, err := os.Stat(path); err != nil || stat.IsDir() {
		return fmt.Errorf("外部程序不存在: %s", path)
	}

	dictPath, err := resolveStepDict(*step, rc)
	if err != nil {
		return err
	}

	// Targets file lets external scanners consume the whole task target list.
	dir, err := os.MkdirTemp("", "scopelite-ext-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	targets := append(append(rc.SnapshotHosts(), rc.SnapshotIPs()...), rc.SnapshotURLs()...)
	targetsFile := filepath.Join(dir, "targets.txt")
	if err := os.WriteFile(targetsFile, []byte(strings.Join(targets, "\n")+"\n"), 0o644); err != nil {
		return err
	}

	args := buildExternalArgs(*step, rc, targetsFile, dictPath)
	rc.Logf("执行外部工具：%s %s", path, strings.Join(args, " "))

	cmd := exec.CommandContext(rc.Ctx, path, args...)
	cmd.Dir = dir
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动外部程序失败: %w", err)
	}
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := strings.TrimSpace(ansiRe.ReplaceAllString(sc.Text(), ""))
			if line != "" {
				rc.Logf("[stderr] %s", line)
			}
		}
	}()

	found := 0
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(ansiRe.ReplaceAllString(sc.Text(), ""))
		if line == "" {
			continue
		}
		if ingestExternalLine(rc, line, step.Tool) {
			found++
			if found <= 20 {
				rc.Logf("发现：%s", line)
			}
		}
	}
	scanErr := sc.Err()
	waitErr := cmd.Wait()
	if scanErr != nil {
		return fmt.Errorf("读取外部程序输出失败: %w", scanErr)
	}
	if waitErr != nil {
		return fmt.Errorf("外部程序退出异常: %w", waitErr)
	}
	rc.Logf("外部工具执行完成：导入 %d 条结果", found)
	return nil
}

// ingestExternalLine classifies one output line and stores it as an asset.
func ingestExternalLine(rc *RunContext, line, source string) bool {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\\r"))
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
		return false
	}
	// Strip common prefixes such as "200 http://..." or "[+] http://..."
	if fields := strings.Fields(line); len(fields) > 1 {
		for _, f := range fields {
			if strings.HasPrefix(f, "http://") || strings.HasPrefix(f, "https://") {
				line = f
				break
			}
		}
	}

	lower := strings.ToLower(line)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(line)
		if err != nil || u.Hostname() == "" {
			return false
		}
		host := u.Hostname()
		port := 0
		if p := u.Port(); p != "" {
			port, _ = strconv.Atoi(p)
		} else if u.Scheme == "https" {
			port = 443
		} else {
			port = 80
		}
		ip := ""
		if net.ParseIP(host) != nil {
			ip = host
		}
		rc.AddURL(line)
		rc.upsert(store.AssetInput{
			Type: "url", Value: line, Host: host, IP: ip, Port: port, Scheme: u.Scheme,
			Source: source, Raw: map[string]any{"imported": true},
		})
		return true
	}

	if ip, port, err := net.SplitHostPort(line); err == nil {
		if net.ParseIP(ip) != nil {
			portNum, _ := strconv.Atoi(port)
			key := net.JoinHostPort(ip, port)
			rc.AddIP(ip)
			rc.upsert(store.AssetInput{
				Type: "service", Value: key, Host: ip, IP: ip, Port: portNum,
				Service: portService(portNum), Scheme: schemeForPort(portNum), Source: source,
			})
			if rc.AddService(key, &ServiceRef{Host: ip, IP: ip, Port: portNum, Scheme: schemeForPort(portNum)}) {
				return true
			}
			return true
		}
	}

	if net.ParseIP(line) != nil {
		if !rc.AddIP(line) {
			return false
		}
		rc.upsert(store.AssetInput{Type: "ip", Value: line, IP: line, Source: source})
		return true
	}

	host := strings.TrimSuffix(strings.ToLower(line), ".")
	if !hostRe.MatchString(host) {
		return false
	}
	if !rc.AddHost(host) {
		return false
	}
	rc.upsert(store.AssetInput{Type: "domain", Value: host, Host: host, Source: source})
	return true
}
