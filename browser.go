package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// ---------------------------------------------------------------------------
// WebView2 运行时检测
// ---------------------------------------------------------------------------

// WebView2 Runtime 在注册表中的客户端 GUID（Evergreen Runtime）。
const webview2ClientGUID = "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

// webview2RuntimeInstalled 通过注册表判断本机是否安装了 WebView2 Runtime。
// 覆盖 64 位 / 32 位运行时以及按用户安装三种登记位置。
func webview2RuntimeInstalled() bool {
	keys := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + webview2ClientGUID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webview2ClientGUID},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webview2ClientGUID},
	}
	for _, k := range keys {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pv, _, err := key.GetStringValue("pv")
		_ = key.Close()
		if err != nil {
			continue
		}
		pv = strings.TrimSpace(pv)
		if pv != "" && pv != "0.0.0.0" {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Chromium 内核浏览器探测与 --app 启动
// ---------------------------------------------------------------------------

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// appPathsExe 从注册表 App Paths 读取可执行文件路径。
func appPathsExe(exe string) string {
	subs := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + exe},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + exe},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\` + exe},
	}
	for _, s := range subs {
		k, err := registry.OpenKey(s.root, s.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("")
		_ = k.Close()
		if err != nil {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		if fileExists(v) {
			return v
		}
	}
	return ""
}

// browserExeNames 常见 Chromium 内核浏览器（均支持 --app 模式），按优先级排列。
var browserExeNames = []string{
	"msedge.exe",     // Microsoft Edge（Win10/11 自带）
	"chrome.exe",     // Google Chrome
	"brave.exe",      // Brave
	"chromium.exe",   // Chromium
	"vivaldi.exe",    // Vivaldi
	"360chrome.exe",  // 360 极速浏览器
	"360chromeX.exe", // 360 极速浏览器 X
	"QQBrowser.exe",  // QQ 浏览器
	"360se.exe",      // 360 安全浏览器
	"SogouExplorer.exe",
	"opera.exe",
}

// commonBrowserLocations 各浏览器的常见安装位置（App Paths 缺失时兜底）。
func commonBrowserLocations() []string {
	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	lad := os.Getenv("LOCALAPPDATA")
	var out []string
	add := func(base, rel string) {
		if base == "" {
			return
		}
		out = append(out, filepath.Join(base, filepath.FromSlash(rel)))
	}
	for _, b := range []string{pf86, pf, lad} {
		add(b, "Microsoft/Edge/Application/msedge.exe")
		add(b, "Google/Chrome/Application/chrome.exe")
	}
	for _, b := range []string{pf, pf86, lad} {
		add(b, "BraveSoftware/Brave-Browser/Application/brave.exe")
		add(b, "Chromium/Application/chrome.exe")
		add(b, "Vivaldi/Application/vivaldi.exe")
		add(b, "360Chrome/Chrome/Application/360chrome.exe")
		add(b, "360ChromeX/Chrome/Application/360chrome.exe")
		add(b, "Tencent/QQBrowser/QQBrowser.exe")
		add(b, "360se6/Application/360se.exe")
		add(b, "SogouExplorer/SogouExplorer.exe")
		add(b, "Opera/opera.exe")
	}
	return out
}

// findChromiumBrowser 查找可用的 Chromium 内核浏览器；找不到返回空串。
func findChromiumBrowser() string {
	for _, exe := range browserExeNames {
		if p := appPathsExe(exe); p != "" {
			return p
		}
	}
	for _, p := range commonBrowserLocations() {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// browserAppArgs 构造以“独立应用窗口”启动浏览器的参数：
// --app 去除地址栏/标签页，独立 user-data-dir 使窗口成为独立应用实例（不干扰用户日常浏览器配置），
// 同时让启动的进程在窗口关闭前保持存活。
func browserAppArgs(target string, w, h, x, y int, profileDir string) []string {
	args := []string{
		"--app=" + target,
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-mode",
		"--disable-features=Translate",
		fmt.Sprintf("--window-size=%d,%d", w, h),
	}
	if x >= 0 && y >= 0 {
		args = append(args, fmt.Sprintf("--window-position=%d,%d", x, y))
	}
	return args
}

// launchBrowserApp 用 Chromium 浏览器的 --app 模式打开本地界面；返回是否启动成功。
func launchBrowserApp(target string, w, h, x, y int, profileDir string) bool {
	exe := findChromiumBrowser()
	if exe == "" {
		return false
	}
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return false
	}
	cmd := exec.Command(exe, browserAppArgs(target, w, h, x, y, profileDir)...)
	cmd.Dir = profileDir
	if err := cmd.Start(); err != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}

// ---------------------------------------------------------------------------
// 会话保活：浏览器模式没有 WebView 窗口句柄，靠前端 /api/alive 长连接判断界面是否仍打开
// ---------------------------------------------------------------------------

// waitBrowserSession 等待界面（浏览器 --app 窗口或默认浏览器标签页）建立连接，
// 并在所有界面连接断开后退出本地服务。刷新页面造成的短暂断开有 3.5 秒宽限。
func waitBrowserSession(app *App) {
	const (
		startTimeout = 3 * time.Minute
		grace        = 3500 * time.Millisecond
	)
	started := time.Now()
	sawClient := false
	var zeroSince time.Time
	for {
		n := app.AliveClients()
		now := time.Now()
		if n > 0 {
			sawClient = true
			zeroSince = time.Time{}
		} else {
			if sawClient {
				if zeroSince.IsZero() {
					zeroSince = now
				} else if now.Sub(zeroSince) >= grace {
					return
				}
			} else if now.Sub(started) >= startTimeout {
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// runBrowserFallback 在无 WebView2 时以 Chromium 浏览器 --app 模式承载界面；
// 若没有任何 Chromium 浏览器，则退回系统默认浏览器打开。
func runBrowserFallback(app *App, target string, w, h int) {
	sw, sh := screenSize()
	x, y := -1, -1
	if sw > w && sh > h {
		x, y = (sw-w)/2, (sh-h)/2
	}
	profile := filepath.Join(configDir(), "BrowserProfile")
	if !launchBrowserApp(target, w, h, x, y, profile) {
		openWithShell(target)
	}
	waitBrowserSession(app)
}
