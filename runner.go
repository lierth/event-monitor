package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxCaptureBytes = 256 * 1024
	maxExcerptRunes = 800
)

type scriptInput struct {
	EventID       string          `json:"event_id"`
	RunID         string          `json:"run_id"`
	Now           string          `json:"now"`
	PreviousState json.RawMessage `json:"previous_state"`
	Config        json.RawMessage `json:"config"`
}

type scriptResult struct {
	Status      string          `json:"status"`
	Summary     string          `json:"summary"`
	State       json.RawMessage `json:"state"`
	Data        json.RawMessage `json:"data"`
	Fingerprint string          `json:"fingerprint"`
}

type scriptExecution struct {
	Result        scriptResult
	ExitCode      int
	Stdout        string
	Stderr        string
	StdoutExcerpt string
	StderrExcerpt string
	LogPath       string
	Err           error
	DurationMs    int64
}

// boundedBuffer captures up to limit bytes and notes truncation.
type boundedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len() < b.limit {
		remain := b.limit - b.buf.Len()
		if len(p) <= remain {
			b.buf.Write(p)
		} else {
			b.buf.Write(p[:remain])
			b.truncated = true
		}
	} else {
		b.truncated = true
	}
	return len(p), nil
}

func (b *boundedBuffer) String() string {
	if b.truncated {
		return b.buf.String() + "\n...[truncated]"
	}
	return b.buf.String()
}

func runEventScript(
	event Event,
	runID string,
	now time.Time,
	settings AppSettings,
	logsDir string,
) scriptExecution {
	started := time.Now()
	timeoutSec := event.TimeoutSecond
	if timeoutSec <= 0 {
		timeoutSec = settings.DefaultTimeoutSec
	}
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	timeout := time.Duration(timeoutSec) * time.Second

	prevState := json.RawMessage(compactJSON(json.RawMessage(event.LastStateJSON)))
	cfgJSON := json.RawMessage(compactJSON(json.RawMessage(event.ConfigJSON)))
	input := scriptInput{
		EventID:       event.ID,
		RunID:         runID,
		Now:           now.UTC().Format(time.RFC3339),
		PreviousState: prevState,
		Config:        cfgJSON,
	}
	body, _ := json.Marshal(input)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var cmd *exec.Cmd
	if event.Runtime == "executable" {
		cmd = exec.Command(event.ScriptPath)
	} else {
		cmd = exec.Command("/bin/sh", event.ScriptPath)
	}
	configureProcessGroup(cmd)
	cmd.Stdin = bytes.NewReader(body)
	cmd.Dir = filepath.Dir(event.ScriptPath)
	cmd.Env = buildScriptEnv(os.Environ(), event.ID, runID, settings)

	stdoutBuf := &boundedBuffer{limit: maxCaptureBytes}
	stderrBuf := &boundedBuffer{limit: maxCaptureBytes}
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	execOut := scriptExecution{}
	if err := cmd.Start(); err != nil {
		execOut.ExitCode = -1
		execOut.DurationMs = time.Since(started).Milliseconds()
		execOut.Err = fmt.Errorf("无法启动脚本: %s", redactSecrets(settings, err.Error()))
		return execOut
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var waitErr error
	timedOut := false
	select {
	case waitErr = <-waitCh:
	case <-ctx.Done():
		timedOut = true
		killProcessGroup(cmd)
		waitErr = <-waitCh
	}

	execOut.DurationMs = time.Since(started).Milliseconds()
	execOut.Stdout = redactSecrets(settings, stdoutBuf.String())
	execOut.Stderr = redactSecrets(settings, stderrBuf.String())
	execOut.StdoutExcerpt = excerpt(execOut.Stdout, maxExcerptRunes)
	execOut.StderrExcerpt = excerpt(execOut.Stderr, maxExcerptRunes)

	if logsDir != "" {
		execOut.LogPath = writeRunLog(logsDir, event.ID, runID, execOut.Stdout, execOut.Stderr)
	}

	if timedOut {
		execOut.ExitCode = -1
		execOut.Err = fmt.Errorf("脚本执行超时（超过 %d 秒）", timeoutSec)
		return execOut
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			execOut.ExitCode = exitErr.ExitCode()
		} else {
			execOut.ExitCode = -1
		}
		errMsg := fmt.Sprintf("脚本退出码 %d", execOut.ExitCode)
		if s := strings.TrimSpace(execOut.StderrExcerpt); s != "" {
			errMsg += ": " + firstLine(s)
		}
		execOut.Err = errors.New(redactSecrets(settings, errMsg))
		return execOut
	}

	rawOut := strings.TrimSpace(stdoutBuf.String())
	var result scriptResult
	if err := json.Unmarshal([]byte(rawOut), &result); err != nil {
		msg := "脚本输出不是有效 JSON"
		if s := strings.TrimSpace(execOut.StderrExcerpt); s != "" {
			msg += "（stderr: " + firstLine(s) + "）"
		}
		execOut.Err = errors.New(redactSecrets(settings, msg))
		return execOut
	}
	if result.Status != "matched" && result.Status != "not_matched" && result.Status != "error" {
		execOut.Err = errors.New("脚本 status 必须是 matched、not_matched 或 error")
		return execOut
	}
	result.Summary = redactSecrets(settings, result.Summary)
	if len(result.State) == 0 {
		result.State = json.RawMessage(`{}`)
	}
	if len(result.Data) == 0 {
		result.Data = json.RawMessage(`{}`)
	}
	execOut.Result = result
	if result.Status == "error" {
		msg := strings.TrimSpace(result.Summary)
		if msg == "" {
			msg = "脚本返回业务错误"
		}
		execOut.Err = errors.New(msg)
	}
	return execOut
}

func writeRunLog(logsDir, eventID, runID, stdout, stderr string) string {
	dir := filepath.Join(logsDir, eventID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	path := filepath.Join(dir, runID+".log")
	var b strings.Builder
	b.WriteString("=== STDOUT ===\n")
	b.WriteString(stdout)
	b.WriteString("\n=== STDERR ===\n")
	b.WriteString(stderr)
	b.WriteString("\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return ""
	}
	return path
}

func redactSecrets(settings AppSettings, text string) string {
	if text == "" {
		return ""
	}
	out := text
	for _, secret := range []string{
		strings.TrimSpace(settings.TelegramBotToken),
		strings.TrimSpace(settings.BarkKey),
		strings.TrimSpace(settings.ProxyPassword),
	} {
		if len(secret) >= 3 {
			out = strings.ReplaceAll(out, secret, "[REDACTED]")
		}
	}
	return out
}

func excerpt(text string, maxRunes int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	return string(runes[:maxRunes]) + "…"
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return excerpt(line, 200)
}
