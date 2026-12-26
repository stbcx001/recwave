package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ---------------------------------------------------------------------------
// 通道类型识别（兼容电子式互感器：电流通道以电压信号 V 输出）
// ---------------------------------------------------------------------------

// channelKind 判断模拟量通道测量的是电压还是电流。
// 优先依据通道名称（电力录波惯例：U/V 开头为电压、I 开头为电流，或含“电压/电流”），
// 名称无法判断时再回退到单位。这样即使电流通道单位写成 V（1V 对应若干安培），也能正确按电流分析。
func channelKind(ch AnalogChannel) (volt, curr bool) {
	raw := strings.TrimSpace(ch.Name)
	up := strings.ToUpper(raw)
	if strings.Contains(raw, "电流") || strings.HasPrefix(up, "3I") || strings.HasPrefix(up, "I") {
		return false, true
	}
	if strings.Contains(raw, "电压") || strings.HasPrefix(up, "3U") || strings.HasPrefix(up, "UL") ||
		strings.HasPrefix(up, "U") || strings.HasPrefix(up, "V") {
		return true, false
	}
	if isVoltageUnit(ch.Unit) {
		return true, false
	}
	if isCurrentUnit(ch.Unit) {
		return false, true
	}
	return false, false
}

// channelIsCurrent 依据角色映射判断某通道是否为电流类通道。
func channelIsCurrent(m Mapping, j int) bool {
	for _, r := range []ChannelRole{RoleIA, RoleIB, RoleIC, RoleI0} {
		if m[r] == j {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 线电压通道识别与相电压派生
// ---------------------------------------------------------------------------

// lineVoltagePair 识别线电压通道名（UAB / UBC / UCA 及其带编号、反接写法），
// 返回规范线电压代号（"AB" 表示 UAB=Ua−Ub，"BC"、"CA"）与符号（BA 写作 UBA=−UAB 时符号为 −1）。
func lineVoltagePair(name string) (code string, sign float64, ok bool) {
	s := strings.ToUpper(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, "线电压", "")
	s = strings.NewReplacer(" ", "", "_", "", "-", "", ".", "", "\t", "",
		"0", "", "1", "", "2", "", "3", "", "4", "", "5", "", "6", "", "7", "", "8", "", "9", "").Replace(s)
	prefixOK := func(p string) bool {
		switch p {
		case "", "U", "UL", "V", "VL":
			return true
		}
		return false
	}
	for _, pair := range []struct {
		p    string
		code string
		sign float64
	}{
		{"AB", "AB", 1}, {"BA", "AB", -1},
		{"BC", "BC", 1}, {"CB", "BC", -1},
		{"CA", "CA", 1}, {"AC", "CA", -1},
	} {
		idx := strings.Index(s, pair.p)
		if idx < 0 {
			continue
		}
		if !prefixOK(s[:idx]) || strings.ContainsAny(s[idx+2:], "ABC") {
			continue
		}
		return pair.code, pair.sign, true
	}
	return "", 0, false
}

// deriveLineVoltages 当录波只有线电压（UAB/UBC/UCA 等）而没有三相相电压时，
// 追加三个派生相电压通道 Ua(派生)/Ub(派生)/Uc(派生)，使后续事件检测、序分量、故障分类可直接使用。
// 需要至少两路“有效”（非恒零）线电压；若某路线电压全记录恒零（PT 损坏/未接入），自动用其余两路推算。
func deriveLineVoltages(rec *Record) {
	if rec == nil || len(rec.Analog) == 0 || rec.SampleCount == 0 {
		return
	}
	// 若已存在三相相电压通道，无需派生
	pre := DetectMapping(rec)
	if pre[RoleUA] >= 0 && pre[RoleUB] >= 0 && pre[RoleUC] >= 0 {
		return
	}
	type lvInfo struct {
		code string
		sign float64
		ch   int
		name string
	}
	picked := map[string]lvInfo{}
	for j, ch := range rec.Analog {
		volt, _ := channelKind(ch)
		if !volt {
			continue
		}
		code, sign, ok := lineVoltagePair(ch.Name)
		if !ok {
			continue
		}
		if _, exists := picked[code]; exists {
			continue
		}
		picked[code] = lvInfo{code, sign, j, ch.Name}
	}
	if len(picked) < 2 {
		return
	}
	good := map[string]lvInfo{}
	var deadNames []string
	for _, code := range []string{"AB", "BC", "CA"} {
		f, ok := picked[code]
		if !ok {
			continue
		}
		if f.ch >= len(rec.AnalogData) {
			continue
		}
		v := rec.AnalogData[f.ch]
		lo, hi := minMax(v)
		// 恒零或仅剩恒定直流（无交流变化）视为无效线电压通道
		if hi-lo < 1e-9 || math.Max(math.Abs(hi), math.Abs(lo)) < 1e-7 {
			deadNames = append(deadNames, f.name)
			continue
		}
		good[code] = f
	}
	if len(good) < 2 {
		if len(deadNames) > 0 {
			sort.Strings(deadNames)
			rec.Warnings = append(rec.Warnings, fmt.Sprintf("线电压通道 %s 全记录幅值接近零（疑似 PT 断线/未接入）；有效线电压不足两路，无法派生三相相电压，电压类判据将弱化", strings.Join(deadNames, "、")))
		}
		return
	}
	n := rec.SampleCount
	ab, bc, ca := make([]float64, n), make([]float64, n), make([]float64, n)
	for code, dst := range map[string][]float64{"AB": ab, "BC": bc, "CA": ca} {
		f, ok := good[code]
		if !ok {
			continue
		}
		src := rec.AnalogData[f.ch]
		for i := 0; i < n && i < len(src); i++ {
			dst[i] = src[i] * f.sign
		}
	}
	// 任一时刻 UAB+UBC+UCA≡0，因此缺失的一路可由其余两路推算
	has := func(code string) bool { _, ok := good[code]; return ok }
	switch {
	case !has("AB"):
		for i := 0; i < n; i++ {
			ab[i] = -(bc[i] + ca[i])
		}
	case !has("BC"):
		for i := 0; i < n; i++ {
			bc[i] = -(ab[i] + ca[i])
		}
	case !has("CA"):
		for i := 0; i < n; i++ {
			ca[i] = -(ab[i] + bc[i])
		}
	}
	ua, ub, uc := make([]float64, n), make([]float64, n), make([]float64, n)
	for i := 0; i < n; i++ {
		// UAB = Ua−Ub，UCA = Uc−Ua，UAB+UBC+UCA=0 ⇒ Ua=(UAB−UCA)/3，Ub=(UBC−UAB)/3，Uc=(UCA−UBC)/3
		ua[i] = (ab[i] - ca[i]) / 3
		ub[i] = (bc[i] - ab[i]) / 3
		uc[i] = (ca[i] - bc[i]) / 3
	}
	unit := "V"
	for _, code := range []string{"AB", "BC", "CA"} {
		if f, ok := good[code]; ok {
			if u := strings.TrimSpace(rec.Analog[f.ch].Unit); u != "" {
				unit = u
				break
			}
		}
	}
	names := [3]string{"Ua(派生)", "Ub(派生)", "Uc(派生)"}
	phases := [3]string{"A", "B", "C"}
	datas := [3][]float64{ua, ub, uc}
	for i := 0; i < 3; i++ {
		idx := len(rec.Analog)
		rec.Analog = append(rec.Analog, AnalogChannel{
			Index: idx, Name: names[i], Phase: phases[i], CCBM: "derived", Unit: unit,
			A: 1, B: 0, Min: -32768, Max: 32767, Primary: 1, Secondary: 1, PS: "P", Derived: true,
		})
		rec.AnalogData = append(rec.AnalogData, datas[i])
	}
	// 若多了若干派生通道，模拟区通道数变化；SampleCount 不变
	var used []string
	for _, code := range []string{"AB", "BC", "CA"} {
		if f, ok := good[code]; ok {
			used = append(used, f.name)
		}
	}
	rec.DerivedNote = fmt.Sprintf("由线电压通道 %s 派生三相相电压（Ua=(UAB−UCA)/3、Ub=(UBC−UAB)/3、Uc=(UCA−UBC)/3；派生量不含零序分量，零序电压仍以零序通道为准）", strings.Join(used, "、"))
	if len(deadNames) > 0 {
		sort.Strings(deadNames)
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("线电压通道 %s 全记录幅值接近零（疑似 PT 断线/未接入），已由其余线电压推算三相电压", strings.Join(deadNames, "、")))
	}
}

// ---------------------------------------------------------------------------
// 相电压通道健康检查（PT 断线 / 通道未接入）
// ---------------------------------------------------------------------------

// channelNormalLevel 计算通道“正常电压水平”：周波有效值序列的 98 分位。
// 用 98 分位而不是中位数，是为了区分“故障期间电压跌落”（故障前有正常电压 → 判为健康）
// 与“整份录波一直无电压”（PT 断线/未接入 → 判为异常）。
func channelNormalLevel(rec *Record, ch int) float64 {
	if ch < 0 || ch >= len(rec.AnalogData) || len(rec.AnalogData[ch]) == 0 {
		return 0
	}
	W := int(math.Round(rec.SampleRate / rec.LineFreq))
	if W < 8 {
		W = 8
	}
	v := rec.AnalogData[ch]
	if len(v) < W {
		return rms(v)
	}
	cr := cycleRMS(v, W, maxInt(1, W/4))
	if len(cr) == 0 {
		return rms(v)
	}
	return percentile(sortedCopy(cr), 0.98)
}

// phaseVoltageLevels 返回三相相电压通道是否存在，以及各自“正常电压水平”。
func phaseVoltageLevels(rec *Record, m Mapping) (present [3]bool, level [3]float64) {
	for i, r := range []ChannelRole{RoleUA, RoleUB, RoleUC} {
		ch := m[r]
		if ch < 0 || ch >= len(rec.AnalogData) || len(rec.AnalogData[ch]) == 0 {
			continue
		}
		present[i] = true
		level[i] = channelNormalLevel(rec, ch)
	}
	return
}

// singlePhaseVoltageIdx 若通道名是单相相电压（Ua/Ub/Uc 等），返回相下标 0/1/2；否则 -1。
func singlePhaseVoltageIdx(ch AnalogChannel) int {
	if ch.Derived {
		return -1
	}
	volt, _ := channelKind(ch)
	if !volt {
		return -1
	}
	if _, _, ok := lineVoltagePair(ch.Name); ok {
		return -1
	}
	name := strings.ToUpper(strings.TrimSpace(ch.Name))
	core := strings.NewReplacer(" ", "", "_", "", "-", "", "1", "", "2", "", "3", "", "4", "").Replace(name)
	if strings.ContainsAny(core, "Z0") || strings.Contains(ch.Name, "零") {
		return -1
	}
	hasA := strings.Contains(core, "A")
	hasB := strings.Contains(core, "B")
	hasC := strings.Contains(core, "C")
	cnt := 0
	idx := -1
	if hasA {
		cnt++
		idx = 0
	}
	if hasB {
		cnt++
		idx = 1
	}
	if hasC {
		cnt++
		idx = 2
	}
	if cnt == 1 {
		return idx
	}
	return -1
}

// deadPhaseVoltages 返回映射中“整份录波几乎无电压”的相下标（0=A,1=B,2=C），
// 典型为 PT 损坏、保险熔断、二次回路断线或通道未接入。
// 仅当至少有一相电压明显高于它时判定，避免把“仅零序加量/相电压通道均未接入”误判成单相断线。
func deadPhaseVoltages(rec *Record, m Mapping) []int {
	if rec == nil || rec.SampleCount == 0 {
		return nil
	}
	present, level := phaseVoltageLevels(rec, m)
	maxL := 0.0
	for i := 0; i < 3; i++ {
		if present[i] && level[i] > maxL {
			maxL = level[i]
		}
	}
	if maxL < 1e-4 {
		return nil
	}
	var dead []int
	for i := 0; i < 3; i++ {
		if !present[i] {
			continue
		}
		if level[i] < 0.08*maxL || level[i] < 1e-7 {
			dead = append(dead, i)
		}
	}
	return dead
}

// currentAbsFloor 不同电流标注单位下“可认定为真实故障电流”的最小数值门槛。
// 传统 A 单位取 0.05 A；kA 单位折算；电子式互感器以 V 输出电流（如 600A:1V）同样取 0.05 V（≈30 A），
// 远低于真实短路电流，只用于过滤噪声/泄露电流级别的“相对突增”。
func currentAbsFloor(unit string) float64 {
	switch strings.ToUpper(strings.TrimSpace(unit)) {
	case "KA":
		return 0.00005
	case "MA":
		return 50
	default:
		return 0.05
	}
}

// deadPhaseVoltagesEx 与 deadPhaseVoltages 类似，但还会检查“存在电压通道但未被映射（或已被映射剔除）”
// 的相电压通道，用于在诊断结论中给出 PT 断线提示。
func deadPhaseVoltagesEx(rec *Record, m Mapping) []int {
	if rec == nil || rec.SampleCount == 0 {
		return nil
	}
	present, level := phaseVoltageLevels(rec, m)
	// 对未映射的相别，尝试按通道名找到对应的相电压通道，判断它是否整份录波无电压
	for j, ch := range rec.Analog {
		if j >= len(rec.AnalogData) {
			break
		}
		idx := singlePhaseVoltageIdx(ch)
		if idx < 0 || present[idx] {
			continue
		}
		// 仅当该相别没有任何其它通道记录到正常电压时才认定为异常候选
		lv := channelNormalLevel(rec, j)
		present[idx] = true
		level[idx] = lv
	}
	maxL := 0.0
	for i := 0; i < 3; i++ {
		if present[i] && level[i] > maxL {
			maxL = level[i]
		}
	}
	if maxL < 1e-4 {
		return nil
	}
	var dead []int
	for i := 0; i < 3; i++ {
		if !present[i] {
			continue
		}
		if level[i] < 0.08*maxL || level[i] < 1e-7 {
			dead = append(dead, i)
		}
	}
	return dead
}
