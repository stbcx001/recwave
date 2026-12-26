package main

import (
	"strings"
	"testing"
)

func TestBrowserAppArgs(t *testing.T) {
	args := browserAppArgs("http://127.0.0.1:8080/?open=x", 1840, 1120, 40, 20, `C:\tmp\BrowserProfile`)
	joined := strings.Join(args, "\n")
	for _, want := range []string{
		"--app=http://127.0.0.1:8080/?open=x",
		`--user-data-dir=C:\tmp\BrowserProfile`,
		"--window-size=1840,1120",
		"--window-position=40,20",
		"--no-first-run",
		"--no-default-browser-check",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %v", want, args)
		}
	}
	// 无居中位置时不应出现 --window-position
	args2 := browserAppArgs("http://127.0.0.1:8080/", 1200, 800, -1, -1, `C:\p`)
	if strings.Contains(strings.Join(args2, " "), "--window-position") {
		t.Errorf("unexpected window position: %v", args2)
	}
}

func TestChromiumBrowserDetection(t *testing.T) {
	t.Logf("webview2 runtime installed=%v", webview2RuntimeInstalled())
	p := findChromiumBrowser()
	t.Logf("chromium browser=%q", p)
	if !webview2RuntimeInstalled() && p == "" {
		t.Errorf("既无 WebView2 也无 Chromium 浏览器：回退将退回默认浏览器")
	}
	if p != "" && !fileExists(p) {
		t.Errorf("findChromiumBrowser 返回不存在的路径: %s", p)
	}
}

func TestWebView2RegistryPaths(t *testing.T) {
	// 确保探测用到的注册表路径不因盘符/视图差异报错（手工打开键，仅校验函数不 panic）
	_ = webview2RuntimeInstalled()
}
