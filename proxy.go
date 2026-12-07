package main

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/netproxy"
)

// resolveCustomProxyURL validates and optionally attaches proxy credentials from settings.
func resolveCustomProxyURL(settings AppSettings) (*url.URL, error) {
	rawURL := strings.TrimSpace(settings.ProxyURL)
	if rawURL == "" {
		return nil, errors.New("自定义代理地址不能为空")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, errors.New("代理地址格式无效，例如 http://127.0.0.1:7890 或 socks5://127.0.0.1:1080")
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, errors.New("仅支持 http、https、socks5 或 socks5h 代理")
	}
	if u.User == nil && (settings.ProxyUsername != "" || settings.ProxyPassword != "") {
		u.User = url.UserPassword(settings.ProxyUsername, settings.ProxyPassword)
	}
	return u, nil
}

// buildHTTPClient returns an http.Client honoring the configured proxy mode.
func buildHTTPClient(settings AppSettings, timeout time.Duration) (*http.Client, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	switch settings.ProxyMode {
	case "off":
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = nil
		return &http.Client{Transport: tr, Timeout: timeout}, nil
	case "custom":
		proxyURL, err := resolveCustomProxyURL(settings)
		if err != nil {
			return nil, err
		}
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = http.ProxyURL(proxyURL)
		return &http.Client{Transport: tr, Timeout: timeout}, nil
	default: // "system"
		tr := netproxy.Transport().Clone()
		return &http.Client{Transport: tr, Timeout: timeout}, nil
	}
}

// buildScriptEnv constructs child process environment variables with event metadata and proxy vars.
func buildScriptEnv(baseEnv []string, eventID, runID string, settings AppSettings) []string {
	if baseEnv == nil {
		baseEnv = os.Environ()
	}
	stripKeys := map[string]bool{
		"HTTP_PROXY":  true,
		"HTTPS_PROXY": true,
		"ALL_PROXY":   true,
		"http_proxy":  true,
		"https_proxy": true,
		"all_proxy":   true,
	}
	env := make([]string, 0, len(baseEnv)+8)
	for _, kv := range baseEnv {
		if k, _, ok := strings.Cut(kv, "="); ok && stripKeys[k] {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"EVENT_MONITOR_EVENT_ID="+eventID,
		"EVENT_MONITOR_RUN_ID="+runID,
	)

	switch settings.ProxyMode {
	case "off":
	case "custom":
		if u, err := resolveCustomProxyURL(settings); err == nil {
			s := u.String()
			env = append(env,
				"HTTP_PROXY="+s,
				"HTTPS_PROXY="+s,
				"ALL_PROXY="+s,
				"http_proxy="+s,
				"https_proxy="+s,
				"all_proxy="+s,
			)
		}
	default: // "system"
		httpProxy := resolveSystemProxyString("http://example.com/")
		httpsProxy := resolveSystemProxyString("https://example.com/")
		if httpProxy != "" {
			env = append(env, "HTTP_PROXY="+httpProxy, "http_proxy="+httpProxy)
		}
		if httpsProxy != "" {
			env = append(env, "HTTPS_PROXY="+httpsProxy, "https_proxy="+httpsProxy)
		}
		allProxy := httpsProxy
		if allProxy == "" {
			allProxy = httpProxy
		}
		if allProxy != "" {
			env = append(env, "ALL_PROXY="+allProxy, "all_proxy="+allProxy)
		}
	}
	return env
}

func resolveSystemProxyString(target string) string {
	u, err := url.Parse(target)
	if err != nil {
		return ""
	}
	proxyURL, err := netproxy.Proxy(&http.Request{URL: u})
	if err != nil || proxyURL == nil {
		return ""
	}
	return proxyURL.String()
}
