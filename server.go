package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Config 持久化配置。
type Config struct {
	LastDir    string     `json:"lastDir"`
	Correction Correction `json:"correction"`
	Recursive  bool       `json:"recursive"`
}

// App 聚合配置、缓存与 HTTP 服务。
type App struct {
	mu      sync.Mutex
	cfg     Config
	cfgPath string
	cfgDir  string

	recMu    sync.Mutex
	recCache map[string]*cachedRec

	briefMu    sync.Mutex
	briefCache map[string]*ListEntry

	aliveMu sync.Mutex
	aliveN  int

	assets fs.FS
}

type cachedRec struct {
	key string
	rec *Record
	at  time.Time
}

func NewApp(assets fs.FS, cfgDir string) *App {
	a := &App{
		assets: assets, cfgDir: cfgDir,
		cfgPath:    filepath.Join(cfgDir, "config.json"),
		recCache:   map[string]*cachedRec{},
		briefCache: map[string]*ListEntry{},
	}
	a.cfg = Config{}
	if b, err := os.ReadFile(a.cfgPath); err == nil {
		_ = json.Unmarshal(b, &a.cfg)
	}
	return a
}

func (a *App) saveConfigLocked() {
	_ = os.MkdirAll(filepath.Dir(a.cfgPath), 0o755)
	if b, err := json.MarshalIndent(a.cfg, "", "  "); err == nil {
		_ = os.WriteFile(a.cfgPath, b, 0o644)
	}
}

func (a *App) GetConfig() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *App) SetConfig(c Config) {
	a.mu.Lock()
	a.cfg = c
	a.saveConfigLocked()
	a.mu.Unlock()
}

func fileKey(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return path + "|missing"
	}
	return fmt.Sprintf("%s|%d|%d", path, st.ModTime().UnixMilli(), st.Size())
}

// loadRecordCached 带缓存的录波解析。
func (a *App) loadRecordCached(path string) (*Record, error) {
	key := fileKey(path)
	a.recMu.Lock()
	if c, ok := a.recCache[key]; ok {
		c.at = time.Now()
		rec := c.rec
		a.recMu.Unlock()
		return rec, nil
	}
	a.recMu.Unlock()
	rec, err := LoadRecord(path)
	if err != nil {
		return nil, err
	}
	a.recMu.Lock()
	if len(a.recCache) >= 10 {
		// 淘汰最久未使用
		var oldestKey string
		var oldest time.Time
		for k, v := range a.recCache {
			if oldestKey == "" || v.at.Before(oldest) {
				oldestKey, oldest = k, v.at
			}
		}
		delete(a.recCache, oldestKey)
	}
	a.recCache[key] = &cachedRec{key: key, rec: rec, at: time.Now()}
	a.recMu.Unlock()
	return rec, nil
}

// ---------------------------------------------------------------------------
// 目录工作区
// ---------------------------------------------------------------------------

// ListEntry 工作区中的单个录波文件。
type ListEntry struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Rel        string  `json:"rel"`
	Path       string  `json:"path"`
	Size       int64   `json:"size"`
	ModTime    int64   `json:"modTime"`
	OK         bool    `json:"ok"`
	Error      string  `json:"error,omitempty"`
	Device     string  `json:"device,omitempty"`
	Station    string  `json:"station,omitempty"`
	StartTime  string  `json:"startTime,omitempty"`
	Trigger    string  `json:"triggerTime,omitempty"`
	SampleRate float64 `json:"sampleRate,omitempty"`
	SampleCnt  int     `json:"sampleCount,omitempty"`
	AnalogCnt  int     `json:"analogCount,omitempty"`
	DigitalCnt int     `json:"digitalCount,omitempty"`
	DurationMs float64 `json:"durationMs,omitempty"`
	Brief      *Brief  `json:"brief,omitempty"`
}

// ListResult 目录工作区响应。
type ListResult struct {
	Dir        string         `json:"dir"`
	Recursive  bool           `json:"recursive"`
	Correction Correction     `json:"correction"`
	Count      int            `json:"count"`
	Analyzed   int            `json:"analyzed"`
	Summary    map[string]int `json:"summary"`
	TookMs     int64          `json:"tookMs"`
	Entries    []ListEntry    `json:"entries"`
	Notices    []string       `json:"notices"`
}

func collectCfgFiles(dir string, recursive bool) ([]ListEntry, error) {
	st, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("无法访问目录: %v", err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("不是文件夹: %s", dir)
	}
	var out []ListEntry
	add := func(p string, info fs.FileInfo) {
		rel, _ := filepath.Rel(dir, p)
		out = append(out, ListEntry{Name: info.Name(), Rel: filepath.ToSlash(rel), Path: p, Size: info.Size(), ModTime: info.ModTime().UnixMilli()})
	}
	if recursive {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if strings.HasPrefix(name, ".") || strings.EqualFold(name, "System Volume Information") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(p), ".cfg") {
				if info, e := d.Info(); e == nil {
					add(p, info)
				}
			}
			return nil
		})
	} else {
		des, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, d := range des {
			if d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".cfg") {
				continue
			}
			if info, e := d.Info(); e == nil {
				add(filepath.Join(dir, d.Name()), info)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ModTime != out[j].ModTime {
			return out[i].ModTime > out[j].ModTime
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (a *App) analyzeEntry(e ListEntry, corr Correction) ListEntry {
	key := fmt.Sprintf("%s|%d|%s", e.Path, e.ModTime, corrKey(corr))
	a.briefMu.Lock()
	if c, ok := a.briefCache[key]; ok && c != nil {
		cp := *c
		cp.ID = e.ID
		a.briefMu.Unlock()
		return cp
	}
	a.briefMu.Unlock()

	e.ID = e.Path
	rec, err := LoadRecord(e.Path)
	if err != nil {
		e.Error = err.Error()
		return e
	}
	e.OK = true
	e.Device, e.Station = rec.Device, rec.Station
	e.StartTime, e.Trigger = rec.StartTime, rec.TriggerTime
	e.SampleRate, e.SampleCnt = rec.SampleRate, rec.SampleCount
	e.AnalogCnt, e.DigitalCnt = len(rec.Analog), len(rec.Digital)
	e.DurationMs = rec.DurationMs
	res := AnalyzeRecord(rec, nil, corr)
	e.Brief = BriefOf(&res.Diagnosis, res.Event)

	a.briefMu.Lock()
	if len(a.briefCache) > 4000 {
		a.briefCache = map[string]*ListEntry{}
	}
	cp := e
	a.briefCache[key] = &cp
	a.briefMu.Unlock()
	return e
}

func corrKey(c Correction) string {
	s := "-"
	if c.SwapAC {
		s += "S"
	}
	if c.InvertI {
		s += "I"
	}
	return s
}

// ListDir 扫描目录并对每个录波文件做初步故障分析。
func (a *App) ListDir(dir string, recursive bool, corr Correction) (*ListResult, error) {
	t0 := time.Now()
	dir = filepath.Clean(dir)
	entries, err := collectCfgFiles(dir, recursive)
	if err != nil {
		return nil, err
	}
	res := &ListResult{Dir: dir, Recursive: recursive, Correction: corr, Count: len(entries), Summary: map[string]int{}, Notices: []string{}}
	if len(entries) == 0 {
		res.Notices = append(res.Notices, "该文件夹下没有找到 .cfg 录波文件")
		res.Entries = []ListEntry{}
		return res, nil
	}
	const maxAnalyze = 400
	n := len(entries)
	toAnalyze := n
	if toAnalyze > maxAnalyze {
		toAnalyze = maxAnalyze
		res.Notices = append(res.Notices, fmt.Sprintf("文件较多，仅对前 %d 份做初步分析，其余文件仍可点击后单独分析", maxAnalyze))
	}
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	if workers > toAnalyze {
		workers = toAnalyze
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				entries[i] = a.analyzeEntry(entries[i], corr)
			}
		}()
	}
	for i := 0; i < toAnalyze; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	for i := range entries {
		if entries[i].Brief == nil {
			continue
		}
		res.Analyzed++
		res.Summary[entries[i].Brief.Group]++
		if entries[i].Brief.DirResult == "区内" {
			res.Summary["inZone"]++
		} else if entries[i].Brief.DirResult == "区外" {
			res.Summary["outZone"]++
		}
	}
	res.Entries = entries
	res.TookMs = time.Since(t0).Milliseconds()
	return res, nil
}

// ---------------------------------------------------------------------------
// HTTP 服务
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"error": msg})
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/config", a.handleConfig)
	mux.HandleFunc("/api/list", a.handleList)
	mux.HandleFunc("/api/record", a.handleRecord)
	mux.HandleFunc("/api/diagnose", a.handleDiagnose)
	mux.HandleFunc("/api/region", a.handleRegion)
	mux.HandleFunc("/api/pick-file", a.handlePickFile)
	mux.HandleFunc("/api/save-report", a.handleSaveReport)
	mux.HandleFunc("/api/export-summary", a.handleExportSummary)
	mux.HandleFunc("/api/open", a.handleOpen)
	mux.HandleFunc("/api/alive", a.handleAlive)
	fileSrv := http.FileServer(http.FS(a.assets))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fileSrv.ServeHTTP(w, r)
	})
	return mux
}

// AliveClients 当前保持 /api/alive 长连接的界面数量（浏览器 --app 模式下据此判断窗口是否已关闭）。
func (a *App) AliveClients() int {
	a.aliveMu.Lock()
	defer a.aliveMu.Unlock()
	return a.aliveN
}

func (a *App) aliveAdd(d int) {
	a.aliveMu.Lock()
	a.aliveN += d
	if a.aliveN < 0 {
		a.aliveN = 0
	}
	a.aliveMu.Unlock()
}

// handleAlive 以 SSE 长连接保持页面存活标记：页面打开时建立、关闭或崩溃时断开。
func (a *App) handleAlive(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, "retry: 1000\n\n"); err != nil {
		return
	}
	fl.Flush()
	a.aliveAdd(1)
	defer a.aliveAdd(-1)
	tk := time.NewTicker(3 * time.Second)
	defer tk.Stop()
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func (a *App) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var c Config
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
			writeErr(w, 400, "配置格式错误: "+err.Error())
			return
		}
		a.SetConfig(c)
		writeJSON(w, a.GetConfig())
		return
	}
	writeJSON(w, a.GetConfig())
}

func (a *App) handleList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dir := strings.TrimSpace(q.Get("dir"))
	if dir == "" {
		dir = a.GetConfig().LastDir
	}
	if dir == "" {
		writeErr(w, 400, "未指定文件夹")
		return
	}
	rec := q.Get("recursive") == "1"
	corr := Correction{SwapAC: q.Get("swapAC") == "1", InvertI: q.Get("invertI") == "1"}
	res, err := a.ListDir(dir, rec, corr)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, res)
}

func (a *App) handleRecord(w http.ResponseWriter, r *http.Request) {
	file := strings.TrimSpace(r.URL.Query().Get("file"))
	if file == "" {
		writeErr(w, 400, "缺少 file 参数")
		return
	}
	rec, err := a.loadRecordCached(file)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{
		"file":        file,
		"record":      rec,
		"autoMapping": DetectMapping(rec),
	})
}

type mappingReq struct {
	File       string     `json:"file"`
	Mapping    Mapping    `json:"mapping"`
	UseAuto    bool       `json:"useAuto"`
	Correction Correction `json:"correction"`
	I1         int        `json:"i1"`
	I2         int        `json:"i2"`
}

func (a *App) parseMappingReq(r *http.Request) (*mappingReq, *Record, error) {
	var req mappingReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, nil, errors.New("请求格式错误: " + err.Error())
	}
	if strings.TrimSpace(req.File) == "" {
		return nil, nil, errors.New("缺少 file 参数")
	}
	rec, err := a.loadRecordCached(req.File)
	if err != nil {
		return nil, nil, err
	}
	return &req, rec, nil
}

func (a *App) handleDiagnose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "仅支持 POST")
		return
	}
	req, rec, err := a.parseMappingReq(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	var m Mapping
	if !req.UseAuto && req.Mapping != nil {
		m = req.Mapping
	}
	writeJSON(w, AnalyzeRecord(rec, m, req.Correction))
}

func (a *App) handleRegion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "仅支持 POST")
		return
	}
	req, rec, err := a.parseMappingReq(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	var m Mapping
	if !req.UseAuto && req.Mapping != nil {
		m = req.Mapping
	}
	out, err := AnalyzeRegion(rec, m, req.Correction, req.I1, req.I2)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, out)
}

func (a *App) handlePickFile(w http.ResponseWriter, r *http.Request) {
	start := r.URL.Query().Get("dir")
	p, err := pickCfgFile(start)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{"path": p, "cancelled": p == ""})
}

type saveReq struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
	Filter   string `json:"filter"` // html | csv
	Title    string `json:"title"`
	Open     *bool  `json:"open"`
}

func (a *App) handleSaveReport(w http.ResponseWriter, r *http.Request) {
	a.handleSave(w, r)
}

func (a *App) handleExportSummary(w http.ResponseWriter, r *http.Request) {
	a.handleSave(w, r)
}

func (a *App) handleSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "仅支持 POST")
		return
	}
	var req saveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "请求格式错误: "+err.Error())
		return
	}
	if req.Filename == "" {
		req.Filename = "report.html"
	}
	startDir := a.GetConfig().LastDir
	var filter string
	switch req.Filter {
	case "csv":
		filter = "CSV 表格 (*.csv)\x00*.csv\x00所有文件 (*.*)\x00*.*\x00\x00"
		if filepath.Ext(req.Filename) == "" {
			req.Filename += ".csv"
		}
	default:
		filter = "HTML 报告 (*.html)\x00*.html\x00所有文件 (*.*)\x00*.*\x00\x00"
		if filepath.Ext(req.Filename) == "" {
			req.Filename += ".html"
		}
	}
	path, err := saveFileDialog(req.Title, startDir, req.Filename, filter)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, map[string]interface{}{"cancelled": true})
		return
	}
	if perr := os.WriteFile(path, []byte(req.Content), 0o644); perr != nil {
		writeErr(w, 500, "写入文件失败: "+perr.Error())
		return
	}
	shouldOpen := req.Open == nil || *req.Open
	if shouldOpen {
		openWithShell(path)
	}
	writeJSON(w, map[string]interface{}{"path": path, "cancelled": false})
}

func (a *App) handleOpen(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	if p == "" {
		writeErr(w, 400, "缺少 path")
		return
	}
	openWithShell(p)
	writeJSON(w, map[string]interface{}{"ok": true})
}
