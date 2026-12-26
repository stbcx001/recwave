package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

//go:embed web
var webFiles embed.FS

const appTitle = "配网录波分析 · RecWave"

func configDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = "."
	}
	d := filepath.Join(base, "RecWave")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func screenSize() (int, int) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	get := user32.NewProc("GetSystemMetrics")
	w, _, _ := get.Call(0)
	h, _, _ := get.Call(1)
	return int(w), int(h)
}

func main() {
	noGUI := flag.Bool("no-gui", false, "仅启动本地服务，不打开窗口（用于调试）")
	port := flag.Int("port", 0, "本地服务端口（0 表示自动）")
	debug := flag.Bool("debug", false, "开启 WebView2 调试（F12/右键菜单）")
	forceBrowser := flag.Bool("browser", false, "强制用 Chromium 浏览器 --app 模式打开（跳过 WebView2，用于调试）")
	flag.Parse()

	sub, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalln(err)
	}
	app := NewApp(sub, configDir())

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatalf("本地端口监听失败: %v", err)
	}
	srv := &http.Server{Handler: app.Handler()}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Println("HTTP 服务退出:", err)
		}
	}()

	base := "http://" + ln.Addr().String() + "/"
	target := base
	if flag.NArg() > 0 {
		initial := flag.Arg(0)
		target += "?open=" + url.QueryEscape(initial)
	}

	if *noGUI {
		fmt.Println("RecWave server:", target)
		select {}
	}

	sw, sh := screenSize()
	w, h := 1840, 1120
	if sw > 0 && sw-140 < w {
		w = sw - 140
	}
	if sh > 0 && sh-140 < h {
		h = sh - 140
	}
	if w < 1000 {
		w = 1000
	}
	if h < 640 {
		h = 640
	}
	dataPath := filepath.Join(configDir(), "WebView2")
	_ = os.MkdirAll(dataPath, 0o755)

	// 机器未安装 WebView2 Runtime（或被要求强制浏览器模式）时，改用本机 Chromium 内核浏览器的
	// --app 独立窗口承载界面；detect 在调用 webview2 库之前完成，避免其内部直接 Fatal 退出。
	if *forceBrowser || os.Getenv("RECWAVE_BROWSER") == "1" || !webview2RuntimeInstalled() {
		runBrowserFallback(app, target, w, h)
		return
	}

	wv := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     *debug,
		AutoFocus: true,
		DataPath:  dataPath,
		WindowOptions: webview2.WindowOptions{
			Title:  appTitle,
			Width:  uint(w),
			Height: uint(h),
			IconId: 1, // 资源编号 1：由 rsrc_windows_amd64.syso 嵌入的应用图标
			Center: true,
		},
	})
	if wv == nil {
		// WebView2 窗口创建失败：同样退回 Chromium 浏览器 --app 模式
		runBrowserFallback(app, target, w, h)
		return
	}
	wv.Navigate(target)
	wv.Run()
	wv.Destroy()
}
