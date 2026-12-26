package main

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func sampleDir(t *testing.T) string {
	d := os.Getenv("RECWAVE_SAMPLES")
	if d == "" {
		d = "samples" // 可选：把本地样例录波放到仓库外的 samples/ 目录，或用 RECWAVE_SAMPLES 指定
	}
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		t.Skipf("样例录波目录不存在: %s", d)
	}
	return d
}

func TestSamples(t *testing.T) {
	dir := sampleDir(t)
	files, _ := filepath.Glob(filepath.Join(dir, "*.cfg"))
	sort.Strings(files)
	for _, f := range files {
		rec, err := LoadRecord(f)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		a := AnalyzeRecord(rec, nil, Correction{})
		b := BriefOf(&a.Diagnosis, a.Event)
		t.Logf("%-42s ev[%.2f,%.2f] %-10s dir=%-4s conf=%.2f level=%s phases=%s | %s | map=%v",
			filepath.Base(f), a.Event.T1, a.Event.T2, b.Short, b.DirResult, b.Confidence, b.Level, b.FaultPhase, b.Type, a.RawMapping)
		for _, n := range a.Diagnosis.Notes {
			t.Logf("      note: %s", n)
		}
	}
}
