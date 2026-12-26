package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDebugOne(t *testing.T) {
	if os.Getenv("RECWAVE_DEBUG") == "" {
		t.Skip()
	}
	for _, name := range []string{"BAY01_0347_20230707_104123_164", "BAY01_0109_20230515_145823_393"} {
		f := filepath.Join(sampleDir(t), name+".cfg")
		rec, err := LoadRecord(f)
		if err != nil {
			t.Fatal(err)
		}
		a := AnalyzeRecord(rec, nil, Correction{})
		t.Logf("=== %s ev=[%.2f,%.2f] dur=%.1f coarse=%.1f win=[%.2f,%.2f] %s dir=%s", name, a.Event.T1, a.Event.T2, a.Event.DurationMs, a.Event.CoarseMs, a.AnalysisWin.T1, a.AnalysisWin.T2, a.Diagnosis.Short, a.Diagnosis.Direction.Result)
	}
}
