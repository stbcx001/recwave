package main

import (
	"math"
	"path/filepath"
	"testing"
)

func TestCorrectionFlipsPhasesAndAngle(t *testing.T) {
	f := filepath.Join(sampleDir(t), "BAY01_0347_20230707_104123_164.cfg")
	rec, err := LoadRecord(f)
	if err != nil {
		t.Fatal(err)
	}
	a := AnalyzeRecord(rec, nil, Correction{})
	b := AnalyzeRecord(rec, nil, Correction{SwapAC: true, InvertI: true})
	t.Logf("raw : %s phases=%s dir=%s method=%s phi=%.1f", a.Diagnosis.Short, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Direction.Method, a.Seq.PhiUI)
	t.Logf("corr: %s phases=%s dir=%s method=%s phi=%.1f map=%v", b.Diagnosis.Short, b.Diagnosis.FaultPhases, b.Diagnosis.Direction.Result, b.Diagnosis.Direction.Method, b.Seq.PhiUI, b.Mapping)
	// 短路故障一律按区内认定；校正只翻转相别与方向角，不改变区内结论
	if a.Diagnosis.Direction.Result != "区内" || b.Diagnosis.Direction.Result != "区内" {
		t.Errorf("short circuit should always be in-zone, got %s / %s", a.Diagnosis.Direction.Result, b.Diagnosis.Direction.Result)
	}
	if math.Abs(a.Seq.PhiUI-b.Seq.PhiUI) < 90 {
		t.Errorf("expected positive-sequence angle to flip ~180° after correction")
	}
	if a.Diagnosis.FaultPhases != "B、C相" {
		t.Errorf("expected phases B、C before swap, got %s", a.Diagnosis.FaultPhases)
	}
	if b.Diagnosis.FaultPhases != "A、B相" {
		t.Errorf("expected phases A、B after swap, got %s", b.Diagnosis.FaultPhases)
	}
	// 区域测量：基本一致性
	r, err := AnalyzeRegion(rec, nil, Correction{}, 128, 384)
	if err != nil {
		t.Fatal(err)
	}
	if r.Samples != 256 || !r.Valid {
		t.Fatalf("bad region: %+v", r)
	}
	t.Logf("region: rms(IA)=%.3f rms(IB)=%.3f rms(IC)=%.3f IBfund=%.2f ang=%.1f", r.Channels[0].RMS, r.Channels[1].RMS, r.Channels[2].RMS, r.Channels[1].FundRMS, r.Channels[1].AngleDeg)
}
