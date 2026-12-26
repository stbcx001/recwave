package main

import (
	"math"
	"strings"
	"testing"
)

// 统一用 6400 Hz / 50 Hz / 1664 点（13 周波）的合成录波：
// 故障前 t=-100..-40ms（3 周波），故障段 t=-40..+80ms（6 周波），之后恢复正常。
// 触发时刻 t=0 对应 k=640；故障区间 k∈[384,1152)。
const (
	ftFS     = 6400.0
	ftF0     = 50.0
	ftN      = 1664
	ftFStart = 384
	ftFEnd   = 1152
)

func ftMakeRec(name string, names, units []string, gen func(k int, th float64) []float64) *Record {
	rec := &Record{
		Name: name, Path: name, LineFreq: ftF0, SampleRate: ftFS, SampleCount: ftN,
		TriggerOfsMs: 100, DurationMs: float64(ftN-1) / ftFS * 1000,
	}
	rec.TimesMs = make([]float64, ftN)
	for k := 0; k < ftN; k++ {
		rec.TimesMs[k] = float64(k) / ftFS * 1000
	}
	rec.AnalogData = make([][]float64, len(names))
	for j, nm := range names {
		u := ""
		if j < len(units) {
			u = units[j]
		}
		rec.Analog = append(rec.Analog, AnalogChannel{
			Index: j, Name: nm, Unit: u, A: 1, Min: -32768, Max: 32767, Primary: 1, Secondary: 1, PS: "P",
		})
		rec.AnalogData[j] = make([]float64, ftN)
	}
	for k := 0; k < ftN; k++ {
		th := 2 * math.Pi * ftF0 * float64(k) / ftFS
		v := gen(k, th)
		for j := range names {
			if j < len(v) {
				rec.AnalogData[j][k] = v[j]
			}
		}
	}
	return rec
}

func ftPhases(th float64) (ea, eb, ec float64) {
	const amp = 81.6
	ea = amp * math.Cos(th)
	eb = amp * math.Cos(th-2*math.Pi/3)
	ec = amp * math.Cos(th+2*math.Pi/3)
	return
}

// BC 两相短路故障电压：Ua=ea，Ub=Uc=−0.5ea（零序为零，U1 与 ea 同相）。
func ftFaultBCVolt(ea float64) (ua, ub, uc float64) { return ea, -0.5 * ea, -0.5 * ea }

func inFault(k int) bool { return k >= ftFStart && k < ftFEnd }

// TestLineVoltageOnlyRecord 验证仅采集线电压（UAB/UBC/UCA）的记录：自动派生三相相电压并完成诊断。
func TestLineVoltageOnlyRecord(t *testing.T) {
	// 电流通道单位写成 V（电子式互感器），故障电流 RMS 0.9 V（不足 1，验证不再依赖绝对电流门槛）
	gen := func(k int, th float64) []float64 {
		ea, eb, ec := ftPhases(th)
		ua, ub, uc := ea, eb, ec
		ia := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		ib := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		ic := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		if inFault(k) {
			ua, ub, uc = ftFaultBCVolt(ea)
			ia = 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
			d := 0.9 * math.Sqrt2 * math.Cos(th-155*math.Pi/180)
			ib, ic = d, -d
		}
		uab := ua - ub
		ubc := ub - uc
		uca := uc - ua
		return []float64{uab, ubc, uca, ia, ib, ic}
	}
	rec := ftMakeRec("line_voltage_only", []string{"UAB1", "UBC1", "UCA1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "V", "V", "V"}, gen)
	deriveLineVoltages(rec)
	if len(rec.Analog) != 9 {
		t.Fatalf("应追加 3 个派生相电压通道，得到 %d 个", len(rec.Analog))
	}
	for i := 6; i < 9; i++ {
		if !rec.Analog[i].Derived || !strings.Contains(rec.Analog[i].Name, "派生") {
			t.Errorf("通道 %s 应标记为派生", rec.Analog[i].Name)
		}
	}
	m := DetectMapping(rec)
	if m[RoleUA] != 6 || m[RoleUB] != 7 || m[RoleUC] != 8 {
		t.Errorf("相电压应映射到派生通道 6/7/8，得到 %d/%d/%d", m[RoleUA], m[RoleUB], m[RoleUC])
	}
	if m[RoleIA] != 3 || m[RoleIB] != 4 || m[RoleIC] != 5 {
		t.Errorf("单位 V 的电流通道应按名称识别为电流，得到 %d/%d/%d", m[RoleIA], m[RoleIB], m[RoleIC])
	}
	// 派生相电压应与原始相电压一致（误差 < 0.5% 幅值）
	for _, k := range []int{100, 200, 500, 600, 800} {
		th := 2 * math.Pi * ftF0 * float64(k) / ftFS
		ea, eb, ec := ftPhases(th)
		want := []float64{ea, eb, ec}
		if inFault(k) {
			want[0], want[1], want[2] = ftFaultBCVolt(ea)
		}
		for i := 0; i < 3; i++ {
			got := rec.AnalogData[6+i][k]
			if math.Abs(got-want[i]) > 0.25 {
				t.Errorf("k=%d 派生通道 %d 期望 %.3f 得到 %.3f", k, i, want[i], got)
			}
		}
	}
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("line-voltage: %s | %s | phases=%s dir=%s conf=%.2f notes=%v", a.Diagnosis.Short, a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Confidence, a.Diagnosis.Notes)
	if a.Diagnosis.Category != "short_2ph" || a.Diagnosis.FaultPhases != "B、C相" {
		t.Errorf("期望 两相相间短路/B、C相，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.FaultPhases)
	}
	if a.Diagnosis.Direction.Result != "区内" {
		t.Errorf("期望方向 区内，得到 %s", a.Diagnosis.Direction.Result)
	}
	joined := strings.Join(a.Diagnosis.Notes, "\n")
	if !strings.Contains(joined, "线电压") || !strings.Contains(joined, "派生") {
		t.Errorf("应包含线电压派生说明，notes=%v", a.Diagnosis.Notes)
	}
	if !strings.Contains(joined, "工程单位不是 A") {
		t.Errorf("单位 V 的电流通道应给出电子式互感器说明，notes=%v", a.Diagnosis.Notes)
	}
}

// TestLineVoltageOneChannelDead 线电压某一路恒零（PT 损坏/未接入）时，由其余两路推算并派生三相电压。
func TestLineVoltageOneChannelDead(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, eb, ec := ftPhases(th)
		ua, ub, uc := ea, eb, ec
		if inFault(k) {
			ua, ub, uc = ftFaultBCVolt(ea)
		}
		return []float64{ua - ub, ub - uc, 0, 0.02, 0.02, 0.02} // UCA 通道全零
	}
	rec := ftMakeRec("line_voltage_dead_uca", []string{"UAB1", "UBC1", "UCA1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "V", "V", "V"}, gen)
	deriveLineVoltages(rec)
	if len(rec.Analog) != 9 {
		t.Fatalf("两路有效线电压仍应派生三相电压，得到 %d 通道", len(rec.Analog))
	}
	joinedWarn := strings.Join(rec.Warnings, "\n")
	if !strings.Contains(joinedWarn, "UCA1") {
		t.Errorf("应提示恒零线电压通道 UCA1，warnings=%v", rec.Warnings)
	}
	// 派生 Ub 在故障段应约为 -0.5*ea
	k := 500
	th := 2 * math.Pi * ftF0 * float64(k) / ftFS
	ea, _, _ := ftPhases(th)
	if got := rec.AnalogData[7][k]; math.Abs(got-(-0.5*ea)) > 0.25 {
		t.Errorf("由 UAB/UBC 推算的派生 Ub 不正确: %.3f (期望 %.3f)", got, -0.5*ea)
	}
}

// TestLineVoltageInsufficient 仅一路有效线电压时不应派生，且分析不崩溃、给出提示。
func TestLineVoltageInsufficient(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, eb, _ := ftPhases(th)
		ua, ub := ea, eb
		if inFault(k) {
			ua, ub, _ = ftFaultBCVolt(ea)
		}
		d := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		if inFault(k) {
			d = 5 * math.Sqrt2 * math.Cos(th-155*math.Pi/180)
		}
		return []float64{ua - ub, 0, 0, 0.02 * math.Sqrt2, d, -d}
	}
	rec := ftMakeRec("line_voltage_insufficient", []string{"UAB1", "UBC1", "UCA1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "V", "V", "V"}, gen)
	deriveLineVoltages(rec)
	if len(rec.Analog) != 6 {
		t.Fatalf("仅一路有效线电压不应派生，得到 %d 通道", len(rec.Analog))
	}
	if len(rec.Warnings) == 0 || !strings.Contains(strings.Join(rec.Warnings, "\n"), "不足两路") {
		t.Errorf("应提示有效线电压不足两路，warnings=%v", rec.Warnings)
	}
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("insufficient: %s | %s | phases=%s conf=%.2f", a.Diagnosis.Short, a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Confidence)
	if a.Diagnosis.Category != "short_2ph" || a.Diagnosis.FaultPhases != "B、C相" {
		t.Errorf("无电压时应依据电流判为两相相间短路 B、C相，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.FaultPhases)
	}
}

// TestElectronicCTSmallCurrent 电子式互感器：电流通道以 V 输出、幅值 < 1，靠故障前 4 周波到故障后的突增识别相间短路。
func TestElectronicCTSmallCurrent(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, _, _ := ftPhases(th)
		ua, ub, uc := ea, -0.5*ea, -0.5*ea // 故障段电压；故障前另行覆盖
		if !inFault(k) {
			_, eb, ec := ftPhases(th)
			ua, ub, uc = ea, eb, ec
		}
		ia := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		ib := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		ic := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		if inFault(k) {
			d := 0.9 * math.Sqrt2 * math.Cos(th-155*math.Pi/180)
			ib, ic = d, -d
		}
		return []float64{ua, ub, uc, ia, ib, ic, (ia + ib + ic) / 3}
	}
	names := []string{"Ua1", "Ub1", "Uc1", "Ia1", "Ib1", "Ic1", "Iz1"}
	units := []string{"V", "V", "V", "V", "V", "V", "V"}
	rec := ftMakeRec("eCT_small_current", names, units, gen)
	m := DetectMapping(rec)
	if m[RoleUA] != 0 || m[RoleIA] != 3 || m[RoleIB] != 4 || m[RoleIC] != 5 || m[RoleI0] != 6 {
		t.Errorf("映射错误: %v", m)
	}
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("eCT: %s | %s | phases=%s dir=%s conf=%.2f win=[%.1f,%.1f]", a.Diagnosis.Short, a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Confidence, a.AnalysisWin.T1, a.AnalysisWin.T2)
	if a.Diagnosis.Category != "short_2ph" || a.Diagnosis.FaultPhases != "B、C相" {
		t.Errorf("期望 两相相间短路/B、C相，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.FaultPhases)
	}
	if a.Diagnosis.Confidence < 0.7 {
		t.Errorf("置信度过低: %.2f", a.Diagnosis.Confidence)
	}
	if !strings.Contains(strings.Join(a.Diagnosis.Notes, "\n"), "工程单位不是 A") {
		t.Errorf("缺少电子式电流单位说明: %v", a.Diagnosis.Notes)
	}
	if a.Diagnosis.Features["iRise"] < 10 {
		t.Errorf("应记录电流突增倍数，features=%v", a.Diagnosis.Features)
	}
}

// TestPTBrokenPhaseVoltage PT 断线（某相电压通道整份录波恒为零）不应被误判为接地/电压扰动，
// 也不应妨碍依据电流突增识别短路。
func TestPTBrokenPhaseVoltage(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, eb, ec := ftPhases(th)
		ua, ub, uc := ea, 0.0, 0.3*ec // Ub 通道整份录波为零（PT 损坏）
		_ = eb
		ia := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		ib := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		ic := 0.02 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		if inFault(k) {
			d := 0.9 * math.Sqrt2 * math.Cos(th-155*math.Pi/180)
			ib, ic = d, -d
		}
		return []float64{ua, ub, uc, ia, ib, ic}
	}
	rec := ftMakeRec("pt_broken_ub", []string{"Ua1", "Ub1", "Uc1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "V", "V", "V"}, gen)
	m := DetectMapping(rec)
	if m[RoleUB] != -1 {
		t.Errorf("恒零的 B 相电压通道应从映射中剔除，得到 ub=%d", m[RoleUB])
	}
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("PT broken: %s | %s | phases=%s dir=%s conf=%.2f broken=%v notes=%v", a.Diagnosis.Short, a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Confidence, a.VoltBroken, a.Diagnosis.Notes)
	if len(a.VoltBroken) != 1 || a.VoltBroken[0] != "B" {
		t.Errorf("应记录 B 相电压异常，得到 %v", a.VoltBroken)
	}
	if a.Diagnosis.Category != "short_2ph" || a.Diagnosis.FaultPhases != "B、C相" {
		t.Errorf("PT 缺相时仍应判为两相相间短路 B、C相，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.FaultPhases)
	}
	joined := strings.Join(a.Diagnosis.Notes, "\n")
	if !strings.Contains(joined, "B 相电压通道") || !strings.Contains(joined, "PT") {
		t.Errorf("应提示 B 相电压通道疑似 PT 异常，notes=%v", a.Diagnosis.Notes)
	}
	if strings.Contains(a.Diagnosis.Short, "接地") || strings.Contains(a.Diagnosis.Type, "接地") {
		t.Errorf("PT 缺相不应被误判为接地: %s", a.Diagnosis.Type)
	}
}

// TestPTBrokenNoEvent 无扰动但某相 PT 恒零：应判为正常并给出 PT 异常提示，而非电压扰动/接地。
func TestPTBrokenNoEvent(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, _, ec := ftPhases(th)
		ia := 0.5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		ib := 0.5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		ic := 0.5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		return []float64{ea, 0, ec, ia, ib, ic}
	}
	rec := ftMakeRec("pt_broken_normal", []string{"Ua1", "Ub1", "Uc1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "A", "A", "A"}, gen)
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("PT broken normal: %s | %s | broken=%v notes=%v", a.Diagnosis.Short, a.Diagnosis.Type, a.VoltBroken, a.Diagnosis.Notes)
	if a.Diagnosis.Category != "normal" {
		t.Errorf("无扰动应判为正常，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.Type)
	}
	if len(a.VoltBroken) != 1 || a.VoltBroken[0] != "B" {
		t.Errorf("应记录 B 相电压异常，得到 %v", a.VoltBroken)
	}
	joined := strings.Join(a.Diagnosis.Notes, "\n")
	if !strings.Contains(joined, "PT") || !strings.Contains(joined, "B 相电压通道") {
		t.Errorf("正常结论也应给出 PT 异常提示，notes=%v", a.Diagnosis.Notes)
	}
}

// TestVoltageSagWithoutCurrentJump 电压明显跌落但电流无突增：只判为电压扰动，不能判短路（电压仅作辅助）。
func TestVoltageSagWithoutCurrentJump(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, eb, ec := ftPhases(th)
		if inFault(k) {
			ea, eb, ec = 0.2*ea, 0.2*eb, 0.2*ec
		}
		ia := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		ib := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		ic := 5 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		return []float64{ea, eb, ec, ia, ib, ic}
	}
	rec := ftMakeRec("voltage_sag_only", []string{"Ua1", "Ub1", "Uc1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "A", "A", "A"}, gen)
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("sag only: ev=[%.1f,%.1f] win=[%.1f,%.1f] %s | %s", a.Event.T1, a.Event.T2, a.AnalysisWin.T1, a.AnalysisWin.T2, a.Diagnosis.Short, a.Diagnosis.Type)
	if strings.HasPrefix(a.Diagnosis.Category, "short") {
		t.Errorf("电压跌落而电流不变不应判为短路: %s / %s", a.Diagnosis.Category, a.Diagnosis.Type)
	}
	if a.Diagnosis.Category != "voltage_disturbance" {
		t.Errorf("期望电压扰动，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.Type)
	}
}

// TestCurrentJumpWithNormalVoltage 电流突增但三相电压完全正常（如二次加量/电压回路取自母线）：
// 仍应依据电流判为相间短路，只是置信度因电压无跌落而有所下调。
func TestCurrentJumpWithNormalVoltage(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, eb, ec := ftPhases(th) // 电压全程正常对称
		ia := 0.03 * math.Sqrt2 * math.Cos(th-20*math.Pi/180)
		ib := 0.03 * math.Sqrt2 * math.Cos(th-20*math.Pi/180-2*math.Pi/3)
		ic := 0.03 * math.Sqrt2 * math.Cos(th-20*math.Pi/180+2*math.Pi/3)
		if inFault(k) {
			d := 5 * math.Sqrt2 * math.Cos(th-155*math.Pi/180)
			ib, ic = d, -d
		}
		return []float64{ea, eb, ec, ia, ib, ic}
	}
	rec := ftMakeRec("current_jump_normal_volt", []string{"Ua1", "Ub1", "Uc1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "A", "A", "A"}, gen)
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("cur jump normal V: %s | %s | phases=%s dir=%s conf=%.2f notes=%v", a.Diagnosis.Short, a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Confidence, a.Diagnosis.Notes)
	if a.Diagnosis.Category != "short_2ph" || a.Diagnosis.FaultPhases != "B、C相" {
		t.Errorf("期望 两相相间短路 B、C相，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.FaultPhases)
	}
	joined := strings.Join(a.Diagnosis.Notes, "\n")
	if !strings.Contains(joined, "无跌落") {
		t.Errorf("应提示电压无明显跌落仅作辅助，notes=%v", a.Diagnosis.Notes)
	}
	if a.Diagnosis.Confidence >= 0.84 {
		t.Errorf("电压无跌落时置信度应略低于电压一致情形，得到 %.2f", a.Diagnosis.Confidence)
	}
}

// TestLineVoltageOnlyTwoChannels 录波只配置两路线电压通道（如 UAB、UBC，无 UCA 通道）时，
// 由 UAB+UBC+UCA=0 补齐第三路并派生三相相电压，诊断仍可正常给出故障相别。
func TestLineVoltageOnlyTwoChannels(t *testing.T) {
	gen := func(k int, th float64) []float64 {
		ea, eb, ec := ftPhases(th)
		ua, ub, uc := ea, eb, ec
		if inFault(k) {
			ua, ub, uc = ftFaultBCVolt(ea)
		}
		ia := 0.02 * math.Sqrt2 * math.Cos(th - 20*math.Pi/180)
		ib := 0.02 * math.Sqrt2 * math.Cos(th - 20*math.Pi/180 - 2*math.Pi/3)
		ic := 0.02 * math.Sqrt2 * math.Cos(th - 20*math.Pi/180 + 2*math.Pi/3)
		if inFault(k) {
			d := 0.9 * math.Sqrt2 * math.Cos(th - 155*math.Pi/180)
			ib, ic = d, -d
		}
		return []float64{ua - ub, ub - uc, ia, ib, ic}
	}
	rec := ftMakeRec("line_voltage_only_two", []string{"UAB1", "UBC1", "Ia1", "Ib1", "Ic1"},
		[]string{"V", "V", "V", "V", "V"}, gen)
	deriveLineVoltages(rec)
	if len(rec.Analog) != 8 {
		t.Fatalf("两路线电压应派生三相相电压（5+3=8 通道），得到 %d", len(rec.Analog))
	}
	// 故障前 k=100 时派生 Ua 应等于原始相电压 ea
	k := 100
	th := 2 * math.Pi * ftF0 * float64(k) / ftFS
	ea, _, _ := ftPhases(th)
	if got := rec.AnalogData[5][k]; math.Abs(got-ea) > 0.25 {
		t.Errorf("由 UAB/UBC 派生的 Ua 不正确: %.3f（期望 %.3f）", got, ea)
	}
	a := AnalyzeRecord(rec, nil, Correction{})
	t.Logf("two-line-voltage: %s | %s | phases=%s dir=%s conf=%.2f notes=%v", a.Diagnosis.Short, a.Diagnosis.Type, a.Diagnosis.FaultPhases, a.Diagnosis.Direction.Result, a.Diagnosis.Confidence, a.Diagnosis.Notes)
	if a.Diagnosis.Category != "short_2ph" || a.Diagnosis.FaultPhases != "B、C相" {
		t.Errorf("期望 两相相间短路 B、C相，得到 %s / %s", a.Diagnosis.Category, a.Diagnosis.FaultPhases)
	}
	joined := strings.Join(a.Diagnosis.Notes, "\n")
	if !strings.Contains(joined, "线电压") || !strings.Contains(joined, "派生") {
		t.Errorf("应注明线电压派生说明，notes=%v", a.Diagnosis.Notes)
	}
}
