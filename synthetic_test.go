package main

import (
	"math"
	"testing"
)

// buildSynth 构造一段理想化的合成录波：故障于 t=-40ms 发生并在 t=+80ms 切除。
func buildSynth(name string, post func(th float64, k int) [8]float64) *Record {
	const fs = 6400.0
	const n = 1664
	const W = 2 * math.Pi * 50 / fs
	trig := 640.0 // 100ms
	fStart, fEnd := 384, 1152
	rec := &Record{Name: name, Path: name, LineFreq: 50, SampleRate: fs, SampleCount: n, TriggerOfsMs: 100, DurationMs: float64(n-1) / fs * 1000}
	names := []string{"UA", "UB", "UC", "UZ", "IA", "IB", "IC", "IZ"}
	units := []string{"V", "V", "V", "V", "A", "A", "A", "A"}
	for i := 0; i < 8; i++ {
		rec.Analog = append(rec.Analog, AnalogChannel{Index: i, Name: names[i], Unit: units[i], PS: "P"})
	}
	rec.AnalogData = make([][]float64, 8)
	for i := range rec.AnalogData {
		rec.AnalogData[i] = make([]float64, n)
	}
	rec.TimesMs = make([]float64, n)
	for k := 0; k < n; k++ {
		th := W * (float64(k) - trig) // 相对触发时刻的相位（触发时刻相位为0）
		rec.TimesMs[k] = float64(k) / fs * 1000
		var v [8]float64
		if k < fStart || k >= fEnd {
			// 正常：三相电压对称 57.7V，负荷电流 5A（滞后 20°）
			v[0] = 81.6 * math.Cos(th)
			v[1] = 81.6 * math.Cos(th-2*math.Pi/3)
			v[2] = 81.6 * math.Cos(th+2*math.Pi/3)
			v[3] = 0
			v[4] = 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
			v[5] = 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
			v[6] = 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
			v[7] = 0
		} else {
			v = post(th, k-fStart)
		}
		for c := 0; c < 8; c++ {
			rec.AnalogData[c][k] = v[c]
		}
	}
	return rec
}

func TestSyntheticGroundFaults(t *testing.T) {
	rms := func(v float64) float64 { return v / math.Sqrt2 }
	// (A) 不接地系统单相金属性接地：A 相电压为 0，U0=-Ea；故障线路零序电流滞后 U0 90°
	recA := buildSynth("ground_metal_inzone", func(th float64, k int) [8]float64 {
		ea := 81.6 * math.Cos(th)
		eb := 81.6 * math.Cos(th-2*math.Pi/3)
		ec := 81.6 * math.Cos(th+2*math.Pi/3)
		u0 := -ea
		i0 := rms(6) * math.Sqrt2 * math.Cos(th-180*math.Pi/180-90*math.Pi/180) // 滞后 U0 90°
		la := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		lb := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		lc := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		return [8]float64{ea + u0, eb + u0, ec + u0, 3 * u0, la + 3*i0, lb, lc, i0}
	})
	a := AnalyzeRecord(recA, nil, Correction{})
	t.Logf("A: %s %s dir=%s conf=%.2f ev=[%.1f,%.1f] win=[%.1f,%.1f] thdU0max=%.1f thdI0max=%.1f thdU0=%.1f thdI0=%.1f", a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Confidence, a.Event.T1, a.Event.T2, a.AnalysisWin.T1, a.AnalysisWin.T2, a.Arc.THDU0Max, a.Arc.THDI0Max, a.Arc.THDU0, a.Arc.THDI0)
	if a.Diagnosis.Category != "ground_metal" || a.Diagnosis.Direction.Result != "区内" || a.Diagnosis.FaultPhases != "A相" {
		t.Errorf("A 期望 金属性接地/A相/区内，得到 %s %s %s", a.Diagnosis.Category, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result)
	}

	// (B) 健全线路：零序电流超前 U0 90° → 区外
	recB := buildSynth("ground_healthy_outzone", func(th float64, k int) [8]float64 {
		ea := 81.6 * math.Cos(th)
		eb := 81.6 * math.Cos(th-2*math.Pi/3)
		ec := 81.6 * math.Cos(th+2*math.Pi/3)
		u0 := -ea
		i0 := rms(1.2) * math.Sqrt2 * math.Cos(th-180*math.Pi/180+90*math.Pi/180) // 超前 U0 90°
		la := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		lb := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		lc := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		return [8]float64{ea + u0, eb + u0, ec + u0, 3 * u0, la + 3*i0, lb, lc, i0}
	})
	b := AnalyzeRecord(recB, nil, Correction{})
	t.Logf("B: %s dir=%s conf=%.2f", b.Diagnosis.Type, b.Diagnosis.Direction.Result, b.Diagnosis.Confidence)
	if b.Diagnosis.Direction.Result != "区外" || GroupOf(b.Diagnosis.Category) != "ground" {
		t.Errorf("B 期望 接地/区外，得到 %s %s", b.Diagnosis.Category, b.Diagnosis.Direction.Result)
	}

	// (C) 弧光接地：U0、I0 含显著 3/5 次谐波且 I0 有过零“零休”畸变
	recC := buildSynth("ground_arc", func(th float64, k int) [8]float64 {
		ea := 81.6 * math.Cos(th)
		eb := 81.6 * math.Cos(th-2*math.Pi/3)
		ec := 81.6 * math.Cos(th+2*math.Pi/3)
		// U0 = -Ea 带 3、5 次谐波（12%、8%）
		u0 := -ea + 0.14*81.6*math.Cos(3*th+0.5) + 0.10*81.6*math.Cos(5*th+1.1)
		// I0：基波滞后 U0 90°，叠加 3/5 次谐波与过零平台（削顶→零休）
		base := math.Cos(th - math.Pi/2)
		dist := base + 0.28*math.Cos(3*th+0.2) + 0.22*math.Cos(5*th+0.9)
		// 造出零休：当 |dist|<0.12 时压到 0
		if math.Abs(dist) < 0.12 {
			dist = 0
		}
		i0 := 6 * math.Sqrt2 * dist
		la := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		lb := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		lc := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		return [8]float64{ea + u0, eb + u0, ec + u0, 3 * u0, la + 3*i0, lb, lc, i0}
	})
	c := AnalyzeRecord(recC, nil, Correction{})
	t.Logf("C: %s dir=%s conf=%.2f arcScore=%.2f thdU0=%.1f thdI0=%.1f zeroRest=%v(%.2fms)", c.Diagnosis.Type, c.Diagnosis.Direction.Result, c.Diagnosis.Confidence, c.Arc.Score, c.Arc.THDU0, c.Arc.THDI0, c.Arc.ZeroRest, c.Arc.ZeroRestMs)
	if c.Diagnosis.Category != "ground_arc" {
		t.Errorf("C 期望 弧光接地，得到 %s (score=%.2f)", c.Diagnosis.Category, c.Arc.Score)
	}
}

func TestSyntheticPhaseFaults(t *testing.T) {
	// (D) BC 两相相间短路（不接地系统）：Ub=Uc=-0.4Ea（U0≈0.2Un、I0=0），Ib=-Ic=300A（I1 滞后 U1 65°）
	rec := buildSynth("bc_short", func(th float64, k int) [8]float64 {
		ea := 81.6 * math.Cos(th)
		u0 := (ea - 0.4*ea - 0.4*ea) / 3
		// I1 相量 300A∠-65°，对应 Ib = (√3)相关：I1 = (a-a²)Ib/3 → |Ib| = |I1|*√3，Ib 相位 = I1相位 - 90°
		amp := 300 * math.Sqrt2
		ib := amp * math.Cos(th-65*math.Pi/180-90*math.Pi/180-120*math.Pi/180*0) // 占位，见下
		_ = ib
		// 直接按序分量构造：Ia=load，Ib=-Ic=d，其中 d = √3*300√2 cos(th-65°-90°) 对应 I1 滞后 U1 65°
		d := math.Sqrt(3) * amp * math.Cos(th-65*math.Pi/180-90*math.Pi/180)
		la := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		return [8]float64{ea, -0.4 * ea, -0.4 * ea, 3 * u0, la, d, -d, 0}
	})
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("D: %s phases=%s dir=%s conf=%.2f phi=%.1f", a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Confidence, a.Seq.PhiUI)
	if a.Diagnosis.Category != "short_2ph" || a.Diagnosis.FaultPhases != "B、C相" || a.Diagnosis.Direction.Result != "区内" {
		t.Errorf("D 期望 两相短路/B、C相/区内，得到 %s/%s/%s", a.Diagnosis.Category, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result)
	}

	// (E) 三相短路（非接地）：三相电压跌至 20%，三相电流 400A 对称、滞后电压 70°；反向接线时方向角翻转，但短路仍按区内认定
	mk := func(reverse bool) *Record {
		return buildSynth("3ph_short", func(th float64, k int) [8]float64 {
			u := 0.2 * 81.6
			s := 1.0
			if reverse {
				s = -1
			}
			phi := th - 70*math.Pi/180
			ua := u * math.Cos(th)
			ub := u * math.Cos(th-2*math.Pi/3)
			uc := u * math.Cos(th+2*math.Pi/3)
			ia := s * 400 * math.Sqrt2 * math.Cos(phi)
			ib := s * 400 * math.Sqrt2 * math.Cos(phi-2*math.Pi/3)
			ic := s * 400 * math.Sqrt2 * math.Cos(phi+2*math.Pi/3)
			return [8]float64{ua, ub, uc, 0, ia, ib, ic, 0}
		})
	}
	e := AnalyzeRecord(mk(false), nil, Correction{})
	t.Logf("E: %s phases=%s dir=%s conf=%.2f phi=%.1f", e.Diagnosis.Type, e.Diagnosis.FaultPhases, e.Diagnosis.Direction.Result, e.Diagnosis.Confidence, e.Seq.PhiUI)
	if e.Diagnosis.Category != "short_3ph" || e.Diagnosis.Direction.Result != "区内" {
		t.Errorf("E 期望 三相短路/区内，得到 %s/%s", e.Diagnosis.Category, e.Diagnosis.Direction.Result)
	}
	e2 := AnalyzeRecord(mk(true), nil, Correction{})
	t.Logf("E(电流反向): dir=%s method=%s phi=%.1f", e2.Diagnosis.Direction.Result, e2.Diagnosis.Direction.Method, e2.Seq.PhiUI)
	if e2.Diagnosis.Direction.Result != "区内" || e2.Diagnosis.Direction.Method != "短路区内认定" {
		t.Errorf("E(反向) 期望短路仍按区内认定，得到 %s / %s", e2.Diagnosis.Direction.Result, e2.Diagnosis.Direction.Method)
	}
	if math.Abs(e.Seq.PhiUI-e2.Seq.PhiUI) < 90 {
		t.Errorf("E(反向) 期望正序方向角翻转约 180°，得到 %.1f → %.1f", e.Seq.PhiUI, e2.Seq.PhiUI)
	}
}
