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
	for _, name := range []string{"BAY01_0235_20230228_145747_433", "BAY01_0376_20230824_153302_001", "BAY01_1762_20230816_111601_645"} {
		f := filepath.Join(sampleDir(t), name+".cfg")
		rec, err := LoadRecord(f)
		if err != nil {
			t.Fatal(err)
		}
		a := AnalyzeRecord(rec, nil, Correction{})
		t.Logf("=== %s ev=[%.2f,%.2f] dur=%.1f coarse=%.1f win=[%.2f,%.2f] %s dir=%s", name, a.Event.T1, a.Event.T2, a.Event.DurationMs, a.Event.CoarseMs, a.AnalysisWin.T1, a.AnalysisWin.T2, a.Diagnosis.Short, a.Diagnosis.Direction.Result)
	}
}
