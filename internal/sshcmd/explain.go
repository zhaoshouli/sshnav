package sshcmd

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var reHostKeyFor = regexp.MustCompile(`(?i)Host key for ([^\s]+) has changed`)

// DiagnoseAlias runs a non-interactive probe against a config Host alias
// and returns ssh stderr/stdout for ExplainFailure.
func DiagnoseAlias(alias string) string {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return ""
	}
	args := append(connectGuardOpts(false),
		"-o", "BatchMode=yes",
		"-o", "NumberOfPasswordPrompts=0",
		alias,
		"true",
	)
	return runProbe(exec.Command("ssh", args...))
}

// Diagnose runs a non-interactive probe for an ad-hoc connection.
func Diagnose(opt Options) string {
	probe := opt
	probe.SudoRoot = false
	sess := Connect(probe)
	if sess.Cleanup != nil {
		defer sess.Cleanup()
	}
	args := append([]string{}, sess.Cmd.Args[1:]...)
	args = append([]string{
		"-o", "BatchMode=yes",
		"-o", "NumberOfPasswordPrompts=0",
	}, args...)
	args = append(args, "true")
	cmd := exec.Command("ssh", args...)
	cmd.Env = sess.Cmd.Env
	return runProbe(cmd)
}

func runProbe(cmd *exec.Cmd) string {
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	done := make(chan error, 1)
	go func() {
		done <- cmd.Run()
	}()
	select {
	case <-done:
		return buf.String()
	case <-time.After(18 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-done
		if buf.Len() == 0 {
			return "probe timed out"
		}
		return buf.String()
	}
}

// ExplainFailure turns ssh output / exit errors into an actionable Chinese tip.
func ExplainFailure(detail string, err error) string {
	text := detail
	if err != nil {
		if text != "" {
			text = text + "\n" + err.Error()
		} else {
			text = err.Error()
		}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "连接失败，已返回列表"
	}
	low := strings.ToLower(text)

	switch {
	case strings.Contains(low, "remote host identification has changed") ||
		strings.Contains(low, "host key verification failed") ||
		(strings.Contains(low, "offending") && strings.Contains(low, "known_hosts")):
		host := extractChangedHost(text)
		if host != "" {
			return fmt.Sprintf("主机密钥已变更（%s）。确认是你方重装/换机后执行：ssh-keygen -R %s ，然后重新连接", host, host)
		}
		return "主机密钥已变更。确认安全后执行：ssh-keygen -R <主机IP或域名> ，然后重新连接"

	case strings.Contains(low, "connection timed out") || strings.Contains(low, "operation timed out") ||
		strings.Contains(low, "connecttimeout") || low == "probe timed out":
		return "连接超时（主机无响应或网络不通），已返回列表"

	case strings.Contains(low, "connection refused"):
		return "连接被拒绝（端口未开放或 SSH 未启动），已返回列表"

	case strings.Contains(low, "no route to host") || strings.Contains(low, "network is unreachable"):
		return "网络不可达，已返回列表"

	case strings.Contains(low, "name or service not known") || strings.Contains(low, "nodename nor servname") ||
		strings.Contains(low, "could not resolve hostname"):
		return "域名解析失败（主机名写错或 DNS 不通），已返回列表"

	case strings.Contains(low, "permission denied"):
		return "认证失败（密码或密钥不对），已返回列表"

	case strings.Contains(low, "too many authentication failures"):
		return "认证失败次数过多（ssh-agent 密钥过多），可指定 IdentityFile 后重试"

	case strings.Contains(low, "connection reset") || strings.Contains(low, "broken pipe"):
		return "连接被中断，已返回列表"

	case strings.Contains(low, "exit status 255") || strings.Contains(low, "exit status"):
		return "连接失败（请检查网络、端口、密码/密钥或主机密钥），已返回列表"

	default:
		one := strings.ReplaceAll(text, "\n", " ")
		one = strings.Join(strings.Fields(one), " ")
		runes := []rune(one)
		if len(runes) > 80 {
			one = string(runes[:80]) + "…"
		}
		return "连接失败: " + one
	}
}

func extractChangedHost(text string) string {
	if m := reHostKeyFor.FindStringSubmatch(text); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		lower := strings.ToLower(trim)
		if strings.HasPrefix(lower, "host key for ") && strings.Contains(lower, " has changed") {
			rest := trim[len("Host key for "):]
			if i := strings.Index(strings.ToLower(rest), " has changed"); i > 0 {
				return strings.TrimSpace(rest[:i])
			}
		}
	}
	return ""
}
