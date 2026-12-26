package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

var debugDetect = os.Getenv("RECWAVE_DEBUG") != ""

// ---------------------------------------------------------------------------
// 数据结构
// ---------------------------------------------------------------------------

// Correction 现场接线校正设置。
//   - SwapAC：A、C 相电流通道互换（进/出线侧安装相反或相序接反）
//   - InvertI：三相电流及零序电流反 180°（CT 极性接反）
//
// 典型“开关进线侧、出线侧安装与实际方向相反”即 SwapAC+InvertI 同时启用。
type Correction struct {
	SwapAC  bool `json:"swapAC"`
	InvertI bool `json:"invertI"`
}

func (c Correction) Empty() bool { return !c.SwapAC && !c.InvertI }

func (c Correction) Describe() string {
	if c.Empty() {
		return "正常接线（未校正）"
	}
	var p []string
	if c.SwapAC {
		p = append(p, "IA↔IC 互换")
	}
	if c.InvertI {
		p = append(p, "电流反 180°")
	}
	return "已校正：" + strings.Join(p, " + ")
}

// ChanMetrics 单个模拟量通道在某个时间窗内的统计指标。
type ChanMetrics struct {
	Index    int       `json:"index"`
	Name     string    `json:"name"`
	Unit     string    `json:"unit"`
	RMS      float64   `json:"rms"`      // 真有效值
	FundRMS  float64   `json:"fundRms"`  // 基波有效值
	FundPeak float64   `json:"fundPeak"` // 基波幅值（峰值）
	AngleDeg float64   `json:"angleDeg"` // 基波初相角（度）
	Peak     float64   `json:"peak"`     // 最大幅值 max|x|
	Max      float64   `json:"max"`
	Min      float64   `json:"min"`
	P2P      float64   `json:"p2p"`  // 峰峰值
	DC       float64   `json:"dc"`   // 直流分量（均值）
	THD      float64   `json:"thd"`  // 2~9 次谐波总畸变率
	Harm     []float64 `json:"harm"` // 2~7 次谐波含有率（%）
	Samples  int       `json:"samples"`
	Valid    bool      `json:"valid"` // 窗口不足约一周波时为 false（基波/相位仅供参考）
}

// SeqMetrics 对称分量（基波，有效值/度）。
type SeqMetrics struct {
	Valid  bool    `json:"valid"`
	U1     float64 `json:"u1"`
	U2     float64 `json:"u2"`
	U0     float64 `json:"u0"`
	U1Ang  float64 `json:"u1Ang"`
	U2Ang  float64 `json:"u2Ang"`
	U0Ang  float64 `json:"u0Ang"`
	I1     float64 `json:"i1"`
	I2     float64 `json:"i2"`
	I0     float64 `json:"i0"`
	I1Ang  float64 `json:"i1Ang"`
	I2Ang  float64 `json:"i2Ang"`
	I0Ang  float64 `json:"i0Ang"`
	PhiUI  float64 `json:"phiUI"` // ∠U1 - ∠I1（度）
	UValid bool    `json:"uValid"`
	IValid bool    `json:"iValid"`
}

// ZeroPair 零序电压/电流基波相量对，用于零序功率方向判别。
type ZeroPair struct {
	Source     string  `json:"source"` // measured | derived
	U0         float64 `json:"u0"`     // 有效值
	I0         float64 `json:"i0"`
	U0Ang      float64 `json:"u0Ang"`
	I0Ang      float64 `json:"i0Ang"`
	Phi        float64 `json:"phi"` // ∠U0 - ∠I0（度）
	P          float64 `json:"p"`   // 有功 U0·I0·cosφ
	Q          float64 `json:"q"`   // 无功 U0·I0·sinφ
	S          float64 `json:"s"`
	CosPhi     float64 `json:"cosPhi"`
	U0Source   string  `json:"u0Source"`
	I0Source   string  `json:"i0Source"`
	HasDerived bool    `json:"hasDerived"`
	DU0        float64 `json:"dU0"`
	DI0        float64 `json:"dI0"`
	DPhi       float64 `json:"dPhi"`
	DP         float64 `json:"dP"`
	DQ         float64 `json:"dQ"`
}

// Direction 方向（区内/区外）判别结果。
type Direction struct {
	Applicable bool    `json:"applicable"`
	Result     string  `json:"result"` // 区内 / 区外 / 不确定 / 不适用
	Label      string  `json:"label"`  // 区内故障 / 区外故障 / 不确定 / —
	Method     string  `json:"method"`
	Phi        float64 `json:"phi"`
	Cos        float64 `json:"cos"`
	P          float64 `json:"p"`
	Q          float64 `json:"q"`
	S          float64 `json:"s"`
	Strength   float64 `json:"strength"`
	Basis      string  `json:"basis"`
}

// Criterion 诊断依据条目。
type Criterion struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Judge string `json:"judge"`
	Level string `json:"level"` // ok | warn | info
}

// ArcMetrics 弧光/间歇性接地特征量。
type ArcMetrics struct {
	Available    bool    `json:"available"`
	THDU0        float64 `json:"thdU0"`
	THDI0        float64 `json:"thdI0"`
	THDU0Max     float64 `json:"thdU0Max"`
	THDI0Max     float64 `json:"thdI0Max"`
	H357U0       float64 `json:"h357U0"`
	ZeroRestMs   float64 `json:"zeroRestMs"`
	ZeroRest     bool    `json:"zeroRest"`
	Intermittent bool    `json:"intermittent"`
	Bursts       int     `json:"bursts"`
	U0Fluct      float64 `json:"u0Fluct"`
	Score        float64 `json:"score"`
}

// EventInfo 自动检测到的扰动事件。
type EventInfo struct {
	Found       bool    `json:"found"`
	StartSample int     `json:"startSample"`
	EndSample   int     `json:"endSample"`
	T1          float64 `json:"t1"` // 相对触发时刻（ms）
	T2          float64 `json:"t2"`
	DurationMs  float64 `json:"durationMs"`
	CoarseMs    float64 `json:"coarseMs"` // 阈值区段对应的粗跨度
	Strength    float64 `json:"strength"`
}

// WinRange 采样区间。
type WinRange struct {
	I1 int     `json:"i1"`
	I2 int     `json:"i2"`
	T1 float64 `json:"t1"`
	T2 float64 `json:"t2"`
	Ms float64 `json:"ms"`
}

// Nominal 额定值与通道可用性估计。
type Nominal struct {
	UNom      float64 `json:"uNom"`
	UNomValid bool    `json:"uNomValid"`
	U0PeakRef float64 `json:"u0PeakRef"`
	I0PeakRef float64 `json:"i0PeakRef"`
	PhaseZero bool    `json:"phaseZero"`
	HasVolt   bool    `json:"hasVolt"`
	HasCurr   bool    `json:"hasCurr"`
	HasU0     bool    `json:"hasU0"`
	HasI0     bool    `json:"hasI0"`
}

// Diagnosis 综合诊断结论。
type Diagnosis struct {
	Category    string             `json:"category"`
	Type        string             `json:"type"`
	Short       string             `json:"short"`
	Confidence  float64            `json:"confidence"`
	Level       string             `json:"level"`
	FaultPhases string             `json:"faultPhases"`
	GroundType  string             `json:"groundType,omitempty"`
	Direction   Direction          `json:"direction"`
	Summary     string             `json:"summary"`
	Criteria    []Criterion        `json:"criteria"`
	Notes       []string           `json:"notes"`
	Features    map[string]float64 `json:"features"`
}

// FullAnalysis 整份录波的自动分析结果。
type FullAnalysis struct {
	File        string        `json:"file"`
	Correction  Correction    `json:"correction"`
	CorrectionT string        `json:"correctionText"`
	Mapping     Mapping       `json:"mapping"`
	RawMapping  Mapping       `json:"rawMapping"`
	Event       EventInfo     `json:"event"`
	AnalysisWin WinRange      `json:"analysisWin"`
	PreWin      *WinRange     `json:"preWin"`
	PostWin     *WinRange     `json:"postWin"`
	Nominal     Nominal       `json:"nominal"`
	Diagnosis   Diagnosis     `json:"diagnosis"`
	Seq         *SeqMetrics   `json:"seq"`
	Zero        *ZeroPair     `json:"zero"`
	Arc         ArcMetrics    `json:"arc"`
	Channels    []ChanMetrics `json:"channels"`
	Warnings    []string      `json:"warnings"`
	// VoltBroken 记录整份录波几乎无电压的相电压通道（如 "B"），通常为 PT 损坏/保险熔断/未接入。
	VoltBroken []string `json:"voltBroken,omitempty"`
	// DerivedNote 相电压由线电压派生的说明（非空表示相电压通道为派生得到）。
	DerivedNote string `json:"derivedNote,omitempty"`
}

// RegionResult 鼠标选区测量结果。
type RegionResult struct {
	File       string        `json:"file"`
	I1         int           `json:"i1"`
	I2         int           `json:"i2"`
	T1         float64       `json:"t1"`
	T2         float64       `json:"t2"`
	DurationMs float64       `json:"durationMs"`
	Samples    int           `json:"samples"`
	Cycles     float64       `json:"cycles"`
	Valid      bool          `json:"valid"`
	Channels   []ChanMetrics `json:"channels"`
	Seq        *SeqMetrics   `json:"seq"`
	Zero       *ZeroPair     `json:"zero"`
	Warnings   []string      `json:"warnings"`
}

// Brief 目录工作区中单份录波的初判摘要。
type Brief struct {
	Category   string  `json:"category"`
	Type       string  `json:"type"`
	Short      string  `json:"short"`
	Group      string  `json:"group"` // ground | short | open | normal | other
	Confidence float64 `json:"confidence"`
	Level      string  `json:"level"`
	FaultPhase string  `json:"faultPhases"`
	DirResult  string  `json:"dirResult"`
	DirLabel   string  `json:"dirLabel"`
	T1         float64 `json:"t1"`
	Summary    string  `json:"summary"`
}

// BriefOf 从完整诊断提取摘要。
func BriefOf(d *Diagnosis, ev EventInfo) *Brief {
	return &Brief{
		Category: d.Category, Type: d.Type, Short: d.Short, Group: GroupOf(d.Category),
		Confidence: d.Confidence, Level: d.Level, FaultPhase: d.FaultPhases,
		DirResult: d.Direction.Result, DirLabel: d.Direction.Label, T1: ev.T1, Summary: d.Summary,
	}
}

// GroupOf 把故障类别归入筛选分组。
func GroupOf(cat string) string {
	switch {
	case strings.HasPrefix(cat, "ground"):
		return "ground"
	case strings.HasPrefix(cat, "short"):
		return "short"
	case cat == "open_line":
		return "open"
	case cat == "normal":
		return "normal"
	default:
		return "other"
	}
}

// ---------------------------------------------------------------------------
// 接线校正
// ---------------------------------------------------------------------------

// ApplyCorrection 返回应用接线校正后的记录副本与映射（不修改原始录波数据）。
// 校正直接作用在数据上：IA 通道的数据变为（取反后的）原 IC 通道数据，IC 同理，
// 使“通道名对应的就是校正后的相别”，便于选区表格、相位差工具与波形核对一致。
func ApplyCorrection(rec *Record, m Mapping, c Correction) (*Record, Mapping) {
	if c.Empty() {
		return rec, m
	}
	out := *rec
	out.AnalogData = make([][]float64, len(rec.AnalogData))
	copy(out.AnalogData, rec.AnalogData)
	nm := DefaultMapping()
	for _, r := range RoleNames {
		nm[r] = m[r]
	}
	ca, cc := m[RoleIA], m[RoleIC]
	swapped := false
	if c.SwapAC && ca >= 0 && cc >= 0 && ca != cc {
		swapped = true
		a := append([]float64(nil), rec.AnalogData[cc]...)
		ccv := append([]float64(nil), rec.AnalogData[ca]...)
		out.AnalogData[ca] = a
		out.AnalogData[cc] = ccv
	} else if c.SwapAC {
		// 缺相时退回映射互换
		nm[RoleIA], nm[RoleIC] = m[RoleIC], m[RoleIA]
	}
	if c.InvertI {
		neg := map[int]bool{}
		for _, r := range []ChannelRole{RoleIA, RoleIB, RoleIC, RoleI0} {
			if nm[r] >= 0 {
				neg[nm[r]] = true
			}
		}
		for ch := range neg {
			src := out.AnalogData[ch]
			v := make([]float64, len(src))
			for i, x := range src {
				v[i] = -x
			}
			out.AnalogData[ch] = v
		}
	}
	_ = swapped
	return &out, nm
}

// ---------------------------------------------------------------------------
// 窗口统计
// ---------------------------------------------------------------------------

func channelSlice(rec *Record, ch, i1, i2 int) []float64 {
	if ch < 0 || ch >= len(rec.AnalogData) {
		return nil
	}
	i1 = clampInt(i1, 0, rec.SampleCount)
	i2 = clampInt(i2, 0, rec.SampleCount)
	if i2 <= i1 {
		return nil
	}
	return rec.AnalogData[ch][i1:i2]
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// chanMetric 计算单个通道的窗口指标。
func chanMetric(rec *Record, ch, i1, i2 int) ChanMetrics {
	v := channelSlice(rec, ch, i1, i2)
	c := ChanMetrics{Index: ch, Name: rec.Analog[ch].Name, Unit: rec.Analog[ch].Unit, Samples: len(v)}
	if len(v) == 0 {
		return c
	}
	fs, f0 := rec.SampleRate, rec.LineFreq
	c.RMS = rms(v)
	mn, mx := minMax(v)
	c.Min, c.Max = mn, mx
	c.P2P = mx - mn
	c.DC = meanVal(v)
	c.Peak = math.Max(math.Abs(mn), math.Abs(mx))
	c.Valid = float64(len(v)) >= fs/f0*0.85
	hp := harmonicPhasors(v, fs, f0, 9)
	c.FundPeak = cabs(hp[1])
	c.FundRMS = c.FundPeak / math.Sqrt2
	c.AngleDeg = cang(hp[1])
	c.Harm = make([]float64, 6)
	var hs float64
	for h := 2; h <= 9; h++ {
		m := cabs(hp[h])
		hs += m * m
		if h <= 7 {
			c.Harm[h-2] = m / (c.FundPeak + 1e-12) * 100
		}
	}
	c.THD = math.Sqrt(hs) / (c.FundPeak + 1e-12)
	return c
}

func windowChannelMetrics(rec *Record, i1, i2 int) []ChanMetrics {
	out := make([]ChanMetrics, len(rec.Analog))
	for j := range rec.Analog {
		out[j] = chanMetric(rec, j, i1, i2)
	}
	return out
}

// computeSeqAndZero 计算序分量与零序功率方向所需的相量对。
func computeSeqAndZero(rec *Record, m Mapping, i1, i2 int) (*SeqMetrics, *ZeroPair) {
	seq := &SeqMetrics{}
	a := complex(math.Cos(120*radPerDeg), math.Sin(120*radPerDeg))
	a2 := complex(math.Cos(-120*radPerDeg), math.Sin(-120*radPerDeg))

	ph := func(role ChannelRole) (complex128, bool) {
		ch := m[role]
		if ch < 0 || ch >= len(rec.Analog) {
			return 0, false
		}
		v := channelSlice(rec, ch, i1, i2)
		if len(v) < 8 {
			return 0, false
		}
		return phasor(v, rec.SampleRate, rec.LineFreq), true
	}
	ua, okUA := ph(RoleUA)
	ub, okUB := ph(RoleUB)
	uc, okUC := ph(RoleUC)
	ia, okIA := ph(RoleIA)
	ib, okIB := ph(RoleIB)
	ic, okIC := ph(RoleIC)
	if okUA && okUB && okUC {
		seq.UValid = true
		u1 := (ua + a*ub + a2*uc) / 3
		u2 := (ua + a2*ub + a*uc) / 3
		u0 := (ua + ub + uc) / 3
		seq.U1, seq.U2, seq.U0 = cabs(u1)/math.Sqrt2, cabs(u2)/math.Sqrt2, cabs(u0)/math.Sqrt2
		seq.U1Ang, seq.U2Ang, seq.U0Ang = cang(u1), cang(u2), cang(u0)
	}
	if okIA && okIB && okIC {
		seq.IValid = true
		i1p := (ia + a*ib + a2*ic) / 3
		i2p := (ia + a2*ib + a*ic) / 3
		i0p := (ia + ib + ic) / 3
		seq.I1, seq.I2, seq.I0 = cabs(i1p)/math.Sqrt2, cabs(i2p)/math.Sqrt2, cabs(i0p)/math.Sqrt2
		seq.I1Ang, seq.I2Ang, seq.I0Ang = cang(i1p), cang(i2p), cang(i0p)
	}
	seq.Valid = seq.UValid && seq.IValid
	if seq.Valid {
		seq.PhiUI = wrapDeg(seq.U1Ang - seq.I1Ang)
	}

	mkPair := func(u, i complex128, src, us, is string) *ZeroPair {
		ur, ir := cabs(u)/math.Sqrt2, cabs(i)/math.Sqrt2
		phi := wrapDeg(cang(u) - cang(i))
		s := ur * ir
		return &ZeroPair{
			Source: src, U0: ur, I0: ir, U0Ang: cang(u), I0Ang: cang(i), Phi: phi,
			P: s * math.Cos(phi*radPerDeg), Q: s * math.Sin(phi*radPerDeg), S: s,
			CosPhi: math.Cos(phi * radPerDeg), U0Source: us, I0Source: is,
		}
	}

	var zero *ZeroPair
	mu0, okMU0 := ph(RoleU0)
	mi0, okMI0 := ph(RoleI0)
	if okMU0 && okMI0 {
		zero = mkPair(mu0, mi0, "measured", "measured", "measured")
	}
	if okUA && okUB && okUC && okIA && okIB && okIC {
		du := (ua + ub + uc) / 3
		di := (ia + ib + ic) / 3
		d := mkPair(du, di, "derived", "derived", "derived")
		if zero == nil {
			zero = d
		} else {
			zero.HasDerived = true
			zero.DU0, zero.DI0, zero.DPhi, zero.DP, zero.DQ = d.U0, d.I0, d.Phi, d.P, d.Q
		}
	}
	return seq, zero
}

// ---------------------------------------------------------------------------
// 扰动事件检测
// ---------------------------------------------------------------------------

// estimateUNom 用可用相电压通道周波有效值的 95 分位估计额定相电压。
// 允许只存在 2 路健康相电压通道（某相 PT 损坏被剔除时仍能给出额定值）。
func estimateUNom(rec *Record, m Mapping) (float64, bool) {
	W := int(math.Round(rec.SampleRate / rec.LineFreq))
	if W < 8 {
		W = 8
	}
	hop := maxInt(1, W/4)
	p95s := make([]float64, 0, 3)
	for _, r := range []ChannelRole{RoleUA, RoleUB, RoleUC} {
		ch := m[r]
		if ch < 0 || ch >= len(rec.AnalogData) {
			continue
		}
		cr := cycleRMS(rec.AnalogData[ch], W, hop)
		if len(cr) == 0 {
			continue
		}
		p95s = append(p95s, percentile(sortedCopy(cr), 0.95))
	}
	if len(p95s) == 0 {
		return 0, false
	}
	sort.Float64s(p95s)
	var u float64
	switch len(p95s) {
	case 1:
		u = p95s[0]
	case 2:
		u = (p95s[0] + p95s[1]) / 2
	default:
		u = p95s[len(p95s)/2]
	}
	if u <= 1e-9 {
		return 0, false
	}
	return u, true
}

// detectEvent 检测录波中的扰动事件并定位起止采样点。
//
// 录波多数是“故障前约 4 周波 + 故障后约 8 周波”，即扰动段占整个记录的大多数，
// 因此不能假设“静默基线占多数”。这里按通道物理角色分别定义基线：
//   - 相电流 / 零序电流：基线取低位（10 分位，近似故障前负荷/噪底），只对“抬升”计偏离；
//   - 相电压：基线取高位（90 分位，近似正常电压），对跌落计偏离（对升高按 0.35 权重计）；
//   - 零序电压：基线取低位，对抬升计偏离。
//
// 加权合成扰动能量 P(k) 后，把记录分为高/低两种状态；用电流/电压特征判定哪一侧是扰动事件
// （兼容“电压突升恢复”等反向情形），最后在样本级偏离曲线上以整周波窗跳变最大准则精化起止点。
func detectEvent(rec *Record, m Mapping) EventInfo {
	ev := EventInfo{}
	n := rec.SampleCount
	na := len(rec.Analog)
	if na == 0 {
		return ev
	}
	fs := rec.SampleRate
	W := int(math.Round(fs / rec.LineFreq))
	if W < 8 || n < W*2 {
		return ev
	}
	hop := maxInt(1, W/8)

	const (
		kindSkip = iota
		kindVoltPhase
		kindCurrPhase
		kindVoltZero
		kindCurrZero
	)
	kind := make([]int, na)
	assign := func(role ChannelRole, k int) {
		if ch := m[role]; ch >= 0 && ch < na && kind[ch] == kindSkip {
			kind[ch] = k
		}
	}
	for _, r := range []ChannelRole{RoleUA, RoleUB, RoleUC} {
		assign(r, kindVoltPhase)
	}
	for _, r := range []ChannelRole{RoleIA, RoleIB, RoleIC} {
		assign(r, kindCurrPhase)
	}
	assign(RoleU0, kindVoltZero)
	assign(RoleI0, kindCurrZero)
	// 角色缺失时按通道类型兜底（例如无映射的手动调用场景）
	for j := 0; j < na; j++ {
		if kind[j] != kindSkip {
			continue
		}
	}

	preSq := make([][]float64, na)
	crAll := make([][]float64, na)
	base := make([]float64, na)
	weight := make([]float64, na)
	p95Arr := make([]float64, na)
	for j := 0; j < na; j++ {
		base[j] = 1
		if kind[j] == kindSkip {
			continue
		}
		preSq[j] = prefixSq(rec.AnalogData[j])
		cr := cycleRMS(rec.AnalogData[j], W, hop)
		crAll[j] = cr
		if len(cr) == 0 {
			continue
		}
		sc := sortedCopy(cr)
		p10 := math.Max(percentile(sc, 0.10), 1e-12)
		p95 := math.Max(percentile(sc, 0.95), 1e-12)
		p90 := math.Max(percentile(sc, 0.90), 1e-12)
		p95Arr[j] = p95
		// 权重在“低/高差 4 倍”时达到满权重 1（相比 log10 原值对小幅变化更敏感）
		rng := clamp(math.Log10(math.Max(p95/p10, 1))/math.Log10(4), 0, 1)
		_ = p90
		switch kind[j] {
		case kindVoltPhase:
			// 相电压取低位（10 分位）作基线：只对“偏离低位基线”的电压（如正常电压/电压升高）敏感，
			// 故障后的低电压/零压状态被视为低位常态。这样“故障后跳闸失压”（先有电流/电压、后全零）
			// 这类记录也能被正确切分为两段，而不会前后两段都判为“异常”。
			base[j] = math.Max(p10, 1e-12)
			weight[j] = rng
			if weight[j] < 0.08 {
				weight[j] = 0
			}
		case kindCurrPhase:
			base[j] = math.Max(p10, 0.03*p95)
			weight[j] = rng
			if weight[j] < 0.08 {
				weight[j] = 0
			}
		default: // 零序电压 / 零序电流：抬升型
			base[j] = math.Max(p10, 0.05*p95)
			weight[j] = rng
			if weight[j] < 0.10 {
				weight[j] = 0
			}
		}
	}
	// 幅度过小的通道视为噪声/未接入：相通道按同类型最强通道的 5% 设门限；
	// 零序通道按同类型最强通道的 1% 设门限（零序量正常时远小于相量）。
	maxV, maxI := 0.0, 0.0
	for j := 0; j < na; j++ {
		switch kind[j] {
		case kindVoltPhase, kindVoltZero:
			if p95Arr[j] > maxV {
				maxV = p95Arr[j]
			}
		case kindCurrPhase, kindCurrZero:
			if p95Arr[j] > maxI {
				maxI = p95Arr[j]
			}
		}
	}
	for j := 0; j < na; j++ {
		switch kind[j] {
		case kindVoltPhase:
			if maxV <= 0 || p95Arr[j] < 0.05*maxV {
				weight[j] = 0
			}
		case kindCurrPhase:
			if maxI <= 0 || p95Arr[j] < 0.05*maxI {
				weight[j] = 0
			}
		case kindVoltZero:
			if maxV <= 0 || p95Arr[j] < 0.01*maxV {
				weight[j] = 0
			}
		case kindCurrZero:
			if maxI <= 0 || p95Arr[j] < 0.01*maxI {
				weight[j] = 0
			}
		}
	}

	if debugDetect {
		for j := 0; j < na; j++ {
			fmt.Printf("  [ch] %-8s kind=%d base=%.5g w=%.3f\n", rec.Analog[j].Name, kind[j], base[j], weight[j])
		}
	}

	K := (n-W)/hop + 1
	P := make([]float64, K)
	chPeak := make([]float64, na)
	for k := 0; k < K; k++ {
		a := k * hop
		b := a + W
		var s float64
		for j := 0; j < na; j++ {
			if weight[j] <= 0 {
				continue
			}
			r := math.Max(rangeRMS(preSq[j], a, b), 1e-12)
			var d float64
			if kind[j] == kindVoltPhase {
				if r >= base[j] {
					d = clamp(0.35*math.Log(r/base[j]), 0, 2)
				} else {
					d = clamp(math.Log(base[j]/r), 0, 3)
				}
			} else {
				d = clamp(math.Log(r/base[j]), 0, 3)
			}
			c := weight[j] * d * d
			s += c
			if c > chPeak[j] {
				chPeak[j] = c
			}
		}
		P[k] = s
	}

	quiet := percentileOf(P, 0.10)
	p90 := percentileOf(P, 0.90)
	maxP := quiet
	for _, v := range P {
		if v > maxP {
			maxP = v
		}
	}
	if debugDetect {
		fmt.Printf("  [detect] K=%d W=%d hop=%d quiet=%.3f p90=%.3f maxP=%.3f\n  [P] ", K, W, hop, quiet, p90, maxP)
		for k := 0; k < K; k += maxInt(1, K/30) {
			fmt.Printf("%.1f ", P[k])
		}
		fmt.Println()
	}
	// 显著事件需满足：至少有一个权重足够的通道出现明显偏离，且整体状态分离度足够
	strong := false
	for j := 0; j < na; j++ {
		if weight[j] >= 0.35 && chPeak[j] >= 0.25 {
			strong = true
			break
		}
	}
	if maxP-quiet < 0.30 || !strong {
		return ev
	}
	// 高状态阈值：静默基线之上的相对余量（适应 P 的量级差异）
	mid := quiet + math.Max(0.25, 0.12*(maxP-quiet))

	// 高 / 低 P 状态的物理严重度（电流更大、电压更低/更不平衡的一侧更有可能是扰动事件）
	curHi, curLo, volHi, volLo := 0.0, 0.0, 0.0, 0.0
	curPHi, curPLo, volPHi, volPLo := 0.0, 0.0, 0.0, 0.0
	cntPHi, cntPLo := 0, 0
	cntHi, cntLo := 0, 0
	uHi, uLo := [3]float64{}, [3]float64{}
	pv := [3]int{m[RoleUA], m[RoleUB], m[RoleUC]}
	for k := 0; k < K; k++ {
		hi := P[k] >= mid
		if hi {
			cntHi++
		} else {
			cntLo++
		}
		for j := 0; j < na; j++ {
			if len(crAll[j]) <= k {
				continue
			}
			switch kind[j] {
			case kindCurrPhase:
				if hi {
					curHi += crAll[j][k]
					curPHi += crAll[j][k]
				} else {
					curLo += crAll[j][k]
					curPLo += crAll[j][k]
				}
			case kindCurrZero:
				if hi {
					curHi += crAll[j][k]
				} else {
					curLo += crAll[j][k]
				}
			case kindVoltPhase:
				if hi {
					volHi += crAll[j][k]
					volPHi += crAll[j][k]
				} else {
					volLo += crAll[j][k]
					volPLo += crAll[j][k]
				}
			case kindVoltZero:
				if hi {
					volHi += crAll[j][k]
				} else {
					volLo += crAll[j][k]
				}
			}
			for pi := 0; pi < 3; pi++ {
				if pv[pi] == j {
					if hi {
						uHi[pi] += crAll[j][k]
					} else {
						uLo[pi] += crAll[j][k]
					}
				}
			}
		}
	}
	if cntHi == 0 || cntLo == 0 {
		return ev
	}
	curHi /= float64(cntHi)
	curLo /= float64(cntLo)
	volHi /= float64(cntHi)
	volLo /= float64(cntLo)
	// 相电压/相电流单通道平均（不含零序，避免零序量主导方向判断）
	nVP, nCP := 0, 0
	for j := 0; j < na; j++ {
		if kind[j] == kindVoltPhase {
			nVP++
		} else if kind[j] == kindCurrPhase {
			nCP++
		}
	}
	if nVP > 0 {
		volPHi /= float64(cntHi * nVP)
		volPLo /= float64(cntLo * nVP)
	}
	if nCP > 0 {
		curPHi /= float64(cntHi * nCP)
		curPLo /= float64(cntLo * nCP)
	}
	unbalance := func(u [3]float64, cnt int) float64 {
		for i := range u {
			u[i] /= float64(cnt)
		}
		mx, mn := math.Max(u[0], math.Max(u[1], u[2])), math.Min(u[0], math.Min(u[1], u[2]))
		if mx < 1e-12 {
			return 0
		}
		return (mx - mn) / mx
	}
	unbHi, unbLo := unbalance(uHi, cntHi), unbalance(uLo, cntLo)
	// 新能量曲线的“高 P 状态”默认就是偏离正常运行水平的状态（即扰动事件）。
	// 两种需要翻转的情形：
	//   1) 低 P 状态电流明显更大：基线取到了故障态而高 P 侧反而是正常态（如电压突升恢复类录波）；
	//   2) 低 P 状态相电压明显更低（跌落）而相电流基本相当：电压暂降类扰动，事件在低 P 侧。
	//      （若低 P 状态电流同时大幅减小，则是 0347 这类“先故障/加量、后又失压”的录波，仍取高 P 侧为事件）
	eventHigh := true
	switch {
	case curLo > 1.3*curHi && curLo-curHi > 0.3:
		eventHigh = false
	case volPHi > 0 && volPLo > 0 && volPLo < 0.6*volPHi && curPHi > 0 && curPLo >= 0.8*curPHi:
		eventHigh = false
	}
	_ = unbHi
	_ = unbLo
	_ = volHi
	_ = volLo
	_ = cntPHi
	_ = cntPLo
	if debugDetect {
		fmt.Printf("  [state] curHi=%.4g curLo=%.4g volHi=%.3g volLo=%.3g unb=(%.2f,%.2f) cnt=(%d,%d) eventHigh=%v mid=%.2f\n", curHi, curLo, volHi, volLo, unbHi, unbLo, cntHi, cntLo, eventHigh, mid)
	}

	above := make([]bool, K)
	for k := 0; k < K; k++ {
		if eventHigh {
			above[k] = P[k] >= mid
		} else {
			above[k] = P[k] < mid
		}
	}
	// 填补单窗口空洞
	for k := 1; k < K-1; k++ {
		if !above[k] && above[k-1] && above[k+1] {
			above[k] = true
		}
	}
	type run struct {
		s, e   int
		excess float64
	}
	var runs []run
	for k := 0; k < K; {
		if !above[k] {
			k++
			continue
		}
		s := k
		for k < K && above[k] {
			k++
		}
		ex := 0.0
		for i := s; i < k; i++ {
			ex += math.Abs(P[i] - mid)
		}
		runs = append(runs, run{s, k, ex})
	}
	if len(runs) == 0 {
		return ev
	}
	// 选 excess 最大的段；能量占比 ≥25% 且与当前区间相邻（间隔 ≤4 窗口）的段并入（如间歇性燃弧）
	best := 0
	for i := range runs {
		if runs[i].excess > runs[best].excess {
			best = i
		}
	}
	evRun := runs[best]
	for {
		grew := false
		for i, r := range runs {
			if i == best || r.excess < 0.25*runs[best].excess {
				continue
			}
			gap := 1 << 30
			if r.e <= evRun.s {
				gap = evRun.s - r.e
			} else if r.s >= evRun.e {
				gap = r.s - evRun.e
			}
			if gap <= 4 && (r.s < evRun.s || r.e > evRun.e) {
				if r.s < evRun.s {
					evRun.s = r.s
				}
				if r.e > evRun.e {
					evRun.e = r.e
				}
				grew = true
			}
		}
		if !grew {
			break
		}
	}
	if debugDetect {
		fmt.Printf("  [runs] best=%d..%d excess=%.1f nRuns=%d mergedTo=%d..%d\n", runs[best].s, runs[best].e, runs[best].excess, len(runs), evRun.s, evRun.e)
	}
	if evRun.e-evRun.s >= K {
		return ev
	}

	// 样本级偏离曲线：电流按瞬时幅值超过故障前峰值的比例，电压按瞬时平方相对正常水平的下降/上升
	ps := make([]float64, n)
	for j := 0; j < na; j++ {
		if weight[j] <= 0 {
			continue
		}
		w := weight[j]
		ref := math.Sqrt2 * base[j]
		if ref <= 1e-12 {
			continue
		}
		v := rec.AnalogData[j]
		if kind[j] == kindVoltPhase {
			for i := 0; i < n; i++ {
				r := math.Abs(v[i]) / ref
				if r <= 1 {
					continue // 不高于低位基线：视为低位常态（失压/故障态），不计偏离
				}
				d := clamp(0.35*math.Log(r), 0, 2)
				ps[i] += w * d * d
			}
		} else {
			for i := 0; i < n; i++ {
				d := math.Abs(v[i])/ref - 1
				if d > 0 {
					if d > 4 {
						d = 4
					}
					ps[i] += w * d * d
				}
			}
		}
	}
	psPre := make([]float64, n+1)
	for i := 0; i < n; i++ {
		psPre[i+1] = psPre[i] + ps[i]
	}
	meanRange := func(a, b int) float64 {
		a = clampInt(a, 0, n)
		b = clampInt(b, 0, n)
		if b <= a {
			return 0
		}
		return (psPre[b] - psPre[a]) / float64(b-a)
	}
	spanCoarse := (evRun.e-evRun.s)*hop + W
	start, end := 0, n
	if spanCoarse <= 2*W+2*hop {
		// 短促扰动（如瞬时脉冲）：在粗区间内平滑后定位脉冲主体
		wsm := maxInt(4, W/16)
		a0 := clampInt(evRun.s*hop-hop, 0, n)
		b0 := clampInt((evRun.e-1)*hop+W+hop, 0, n)
		m := b0 - a0
		sm := make([]float64, m)
		pre := make([]float64, m+1)
		for i := 0; i < m; i++ {
			pre[i+1] = pre[i] + ps[a0+i]
		}
		peak, peakAt := 0.0, a0
		for i := 0; i < m; i++ {
			lo := clampInt(i-wsm/2, 0, m)
			hi := clampInt(i+wsm/2+1, 0, m)
			sm[i] = (pre[hi] - pre[lo]) / float64(hi-lo)
			if sm[i] > peak {
				peak, peakAt = sm[i], a0+i
			}
		}
		if peak > 0 {
			thr := 0.12 * peak
			si := peakAt - a0
			l, r := si, si
			for l > 0 && sm[l-1] > thr {
				l--
			}
			for r < m-1 && sm[r+1] > thr {
				r++
			}
			start = a0 + l - wsm/2
			end = a0 + r + wsm/2 + 1
		}
	} else {
		// 常规事件：在短时平滑的偏离曲线上做“阈值穿越”定位。
		// 故障电流可能因直流分量/电弧呈斜坡上升（不是单样本阶跃），此时相邻整周波窗差值最大点
		// 会落在斜坡中后段而不是故障起始点；阈值穿越法能定位到偏离刚开始的时刻，
		// 保证事件前参考窗（PreWin）落在真正的故障前正常段内。
		ws := maxInt(4, W/8)
		sm := make([]float64, n)
		half := ws / 2
		for i := 0; i < n; i++ {
			lo := clampInt(i-half, 0, n)
			hi := clampInt(i+half+1, 0, n)
			sm[i] = (psPre[hi] - psPre[lo]) / float64(hi-lo)
		}
		cS := clampInt(evRun.s*hop, 0, n)
		cE := clampInt((evRun.e-1)*hop+W, 0, n)
		// 事件段与事件外段的偏离水平（中位数，抗单点异常）
		inside := append([]float64(nil), sm[clampInt(cS+W/2, 0, n):clampInt(cE-W/2, 0, n)]...)
		var outside []float64
		if cS > 0 {
			a := clampInt(cS-W, 0, n)
			outside = append(outside, sm[a:cS]...)
		}
		if cE < n {
			b := clampInt(cE+W, 0, n)
			outside = append(outside, sm[cE:b]...)
		}
		okLevels := len(inside) >= ws && len(outside) >= 2
		if okLevels {
			sort.Float64s(inside)
			sort.Float64s(outside)
			inLvl := inside[len(inside)/2]
			outLvl := outside[len(outside)/2]
			sep := math.Abs(inLvl - outLvl)
			if sep < math.Max(0.08, 0.25*math.Max(math.Abs(inLvl), math.Abs(outLvl))) {
				okLevels = false
			} else {
				lowL, highL := outLvl, inLvl
				if lowL > highL {
					lowL, highL = highL, lowL
				}
				thr := lowL + 0.08*(highL-lowL)
				insideAbove := inLvl > outLvl
				inState := func(v float64) bool {
					if insideAbove {
						return v >= thr
					}
					return v <= thr
				}
				// 粗边界受“周波窗刚触到故障”影响最多提前/滞后约 W，搜索范围放到 ±W
				lo, hi := clampInt(cS-W, 0, n-1), clampInt(cS+W, 0, n-1)
				found := false
				for x := lo; x <= hi; x++ {
					run := 0
					for t := x; t <= hi && t-x < ws/2; t++ {
						if inState(sm[t]) {
							run++
						}
					}
					if run >= 2 {
						start, found = x, true
						break
					}
				}
				if !found {
					start = cS
				} else if start-half > 0 {
					start -= half // 补偿平滑窗中心滞后
				}
				// 终点：向后扫描找最后一个仍处于事件态的样本
				if evRun.e >= K || cE >= n {
					end = n
				} else {
					elo, ehi := clampInt(cE-2*W, 0, n-1), clampInt(cE+W/2, 0, n-1)
					end = cE
					for x := ehi; x >= elo; x-- {
						if inState(sm[x]) {
							end = clampInt(x+half+1, 0, n)
							break
						}
					}
				}
			}
		}
		if !okLevels {
			// 兜底：整周波窗跳变最大准则
			if evRun.s > 0 {
				c := evRun.s*hop + W/2
				lo := clampInt(c-W, W, n-W)
				hi := clampInt(c+W, W, n-W)
				bestJ := math.Inf(-1)
				start = clampInt(c, 0, n)
				for x := lo; x <= hi; x++ {
					if j := math.Abs(meanRange(x, x+W) - meanRange(x-W, x)); j > bestJ {
						bestJ, start = j, x
					}
				}
			}
			if evRun.e < K {
				c := (evRun.e-1)*hop + W/2
				lo := clampInt(c-W, 0, n-W)
				hi := clampInt(c+W, 0, n-W)
				bestJ := math.Inf(-1)
				end = clampInt(c, 0, n)
				for x := lo; x <= hi; x++ {
					if j := math.Abs(meanRange(x-W, x) - meanRange(x, x+W)); j > bestJ {
						bestJ, end = j, x
					}
				}
			}
		}
	}
	start = clampInt(start, 0, n)
	end = clampInt(end, 0, n)
	if debugDetect {
		fmt.Printf("  [refine] start=%d (t=%.2fms) end=%d (t=%.2fms)\n", start, rec.TimesMs[start]-rec.TriggerOfsMs, end, rec.TimesMs[maxInt(0, end-1)]-rec.TriggerOfsMs)
	}
	if end-start < 4 {
		return ev
	}
	ev.Found = true
	ev.StartSample, ev.EndSample = start, end
	ev.T1 = rec.TimesMs[start] - rec.TriggerOfsMs
	ev.T2 = rec.TimesMs[end-1] - rec.TriggerOfsMs
	ev.DurationMs = ev.T2 - ev.T1
	ev.CoarseMs = float64((evRun.e-evRun.s)*hop+W) / fs * 1000
	ev.Strength = math.Sqrt(math.Max(0, maxP-quiet))
	return ev
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---------------------------------------------------------------------------
// 弧光接地特征
// ---------------------------------------------------------------------------

// buildZeroSeries 构造零序电压/电流序列（优先实测通道，否则由三相通道派生）。
func buildZeroSeries(rec *Record, m Mapping) (u0 []float64, i0 []float64) {
	n := rec.SampleCount
	if m[RoleU0] >= 0 && m[RoleU0] < len(rec.AnalogData) {
		u0 = rec.AnalogData[m[RoleU0]]
	} else if m[RoleUA] >= 0 && m[RoleUB] >= 0 && m[RoleUC] >= 0 {
		u0 = make([]float64, n)
		a, b, c := rec.AnalogData[m[RoleUA]], rec.AnalogData[m[RoleUB]], rec.AnalogData[m[RoleUC]]
		for i := 0; i < n; i++ {
			u0[i] = (a[i] + b[i] + c[i]) / 3
		}
	}
	if m[RoleI0] >= 0 && m[RoleI0] < len(rec.AnalogData) {
		i0 = rec.AnalogData[m[RoleI0]]
	} else if m[RoleIA] >= 0 && m[RoleIB] >= 0 && m[RoleIC] >= 0 {
		i0 = make([]float64, n)
		a, b, c := rec.AnalogData[m[RoleIA]], rec.AnalogData[m[RoleIB]], rec.AnalogData[m[RoleIC]]
		for i := 0; i < n; i++ {
			i0[i] = (a[i] + b[i] + c[i]) / 3
		}
	}
	return
}

func computeArc(rec *Record, m Mapping, ev EventInfo, winIdx [2]int) ArcMetrics {
	var a ArcMetrics
	if !ev.Found {
		return a
	}
	u0, i0 := buildZeroSeries(rec, m)
	if u0 == nil && i0 == nil {
		return a
	}
	fs, f0 := rec.SampleRate, rec.LineFreq
	W := int(math.Round(fs / f0))
	if W < 8 {
		return a
	}
	a.Available = true

	thdOf := func(v []float64) (thd, h357, peak float64) {
		hp := harmonicPhasors(v, fs, f0, 9)
		f1 := cabs(hp[1])
		var hs float64
		for h := 2; h <= 9; h++ {
			m := cabs(hp[h])
			hs += m * m
		}
		return math.Sqrt(hs) / (f1 + 1e-12), (cabs(hp[3]) + cabs(hp[5]) + cabs(hp[7])) / (f1 + 1e-12), f1
	}
	if u0 != nil && winIdx[1]-winIdx[0] >= W {
		t, h357, _ := thdOf(u0[winIdx[0]:winIdx[1]])
		a.THDU0 = t * 100
		a.H357U0 = h357 * 100
	}
	if i0 != nil && winIdx[1]-winIdx[0] >= W {
		t, _, _ := thdOf(i0[winIdx[0]:winIdx[1]])
		a.THDI0 = t * 100
	}

	step := maxInt(1, W/2)
	var u0Thds, i0Thds, u0Amps []float64
	// 跳过事件起始的第一个周波（故障投入暂态本身会造成一次宽带畸变，不能当作弧光特征）
	arcStart := ev.StartSample + W
	if arcStart+W > ev.EndSample {
		arcStart = ev.StartSample
	}
	for s := arcStart; s+W <= ev.EndSample; s += step {
		if u0 != nil {
			t, _, pk := thdOf(u0[s : s+W])
			u0Thds = append(u0Thds, t*100)
			u0Amps = append(u0Amps, pk/math.Sqrt2)
		}
		if i0 != nil {
			t, _, _ := thdOf(i0[s : s+W])
			i0Thds = append(i0Thds, t*100)
		}
	}
	if len(u0Thds) > 0 {
		a.THDU0Max = percentileOf(u0Thds, 0.90)
	}
	if len(i0Thds) > 0 {
		a.THDI0Max = percentileOf(i0Thds, 0.90)
	}
	if len(u0Amps) >= 3 {
		med := percentileOf(u0Amps, 0.5)
		p90 := percentileOf(u0Amps, 0.90)
		p10 := percentileOf(u0Amps, 0.10)
		if p90 > 1e-12 {
			a.U0Fluct = (p90 - p10) / p90
		}
		inBurst := false
		for _, v := range u0Amps {
			hi := v > 1.6*med && v > 0.02*p90
			if hi && !inBurst {
				a.Bursts++
			}
			inBurst = hi
		}
		a.Intermittent = a.Bursts >= 2 || a.U0Fluct >= 0.55
	}

	// 零序电流“零休”畸变：在基波过零点附近测量电流停留在零区的时间
	if i0 != nil && winIdx[1]-winIdx[0] >= W {
		seg := i0[winIdx[0]:winIdx[1]]
		hp := harmonicPhasors(seg, fs, f0, 1)
		// 仅当基波占主导时才测量“零休”，避免直流衰减/噪声造成误判
		if cabs(hp[1]) > 0 && cabs(hp[1])/math.Sqrt2 > 0.25*rms(seg) {
			peak := peakAbs(seg)
			thr := 0.08 * peak
			phi := math.Atan2(imag(hp[1]), real(hp[1]))
			w := 2 * math.Pi * f0 / fs
			bestMs := 0.0
			for k := -2; k <= 4; k++ {
				n0 := (math.Pi/2 + float64(k)*math.Pi - phi) / w
				c := int(math.Round(n0))
				if c <= 0 || c >= len(seg)-1 {
					continue
				}
				l, r := c, c
				for l > 0 && math.Abs(seg[l]) < thr {
					l--
				}
				for r < len(seg)-1 && math.Abs(seg[r]) < thr {
					r++
				}
				d := float64(r-l) / fs * 1000
				if d > bestMs {
					bestMs = d
				}
			}
			a.ZeroRestMs = bestMs
			a.ZeroRest = bestMs >= 0.80 // 纯正弦 ±8% 峰值过零区约 0.41ms（50Hz）
		}
	}

	thdUScore := clamp(math.Max(a.THDU0, 0.65*a.THDU0Max)/12.0, 0, 1)
	thdIScore := clamp(math.Max(a.THDI0, 0.65*a.THDI0Max)/25.0, 0, 1)
	zr, it := 0.0, 0.0
	if a.ZeroRest {
		zr = 1
	}
	if a.Intermittent {
		it = 1
	}
	a.Score = 0.40*thdUScore + 0.40*thdIScore + 0.10*zr + 0.10*it
	return a
}

// ---------------------------------------------------------------------------
// 方向判别
// ---------------------------------------------------------------------------

func dirLabel(r string) string {
	switch r {
	case "区内":
		return "区内故障"
	case "区外":
		return "区外故障"
	default:
		return r
	}
}

func judgeZeroDirection(z *ZeroPair) Direction {
	if z == nil || z.S <= 1e-12 || z.U0 <= 1e-9 || z.I0 <= 1e-9 {
		return Direction{Applicable: false, Result: "不适用", Label: "—"}
	}
	d := Direction{Applicable: true, Method: "零序功率方向法", Phi: z.Phi, Cos: z.CosPhi, P: z.P, Q: z.Q, S: z.S}
	switch {
	case z.CosPhi >= 0.15:
		d.Result = "区内"
		d.Basis = fmt.Sprintf("cosφ0 = cos(%s°) = %.2f ≥ 0.15，零序有功分量 P0 = +%s 明显为正：零序电流含与零序电压同相的有功分量，接地电流由母线流向本线路（故障线路特征，常见于消弧线圈接地或小电阻接地系统）", fmtNum(z.Phi), z.CosPhi, fmtNum(z.P))
		d.Strength = clamp(math.Abs(z.CosPhi), 0, 1)
	case z.CosPhi <= -0.15:
		d.Result = "区外"
		d.Basis = fmt.Sprintf("cosφ0 = cos(%s°) = %.2f ≤ -0.15，零序有功分量 P0 = %s 明显为负：零序有功功率由线路流向母线，符合健全线路特征，故障点位于本线路 FTU 上游或相邻线路（区外）", fmtNum(z.Phi), z.CosPhi, fmtNum(z.P))
		d.Strength = clamp(math.Abs(z.CosPhi), 0, 1)
	case z.Q > 0:
		d.Result = "区内"
		d.Basis = fmt.Sprintf("φ0 = ∠U0 − ∠I0 = %.1f°，|cosφ0| < 0.15 而 Q0 = %s > 0：I0 滞后 U0 约 90°，符合中性点不接地系统故障线路的零序电流方向特征，故障点在本线路（区内）", z.Phi, fmtNum(z.Q))
		d.Strength = clamp(math.Abs(math.Sin(z.Phi*radPerDeg)), 0, 1)
	case z.Q < 0:
		d.Result = "区外"
		d.Basis = fmt.Sprintf("φ0 = ∠U0 − ∠I0 = %.1f°，|cosφ0| < 0.15 而 Q0 = %s < 0：I0 超前 U0 约 90°，符合健全线路自身对地电容电流方向特征，故障在区外", z.Phi, fmtNum(z.Q))
		d.Strength = clamp(math.Abs(math.Sin(z.Phi*radPerDeg)), 0, 1)
	default:
		d.Result = "不确定"
		d.Basis = fmt.Sprintf("φ0 = %.1f°，零序有功/无功分量均接近 0，方向特征不明显", z.Phi)
	}
	d.Label = dirLabel(d.Result)
	return d
}

func judgePhaseDirection(seq *SeqMetrics) Direction {
	if seq == nil || !seq.Valid || seq.U1 <= 1e-9 || seq.I1 <= 1e-9 {
		return Direction{Applicable: false, Result: "不适用", Label: "—"}
	}
	cos := math.Cos(seq.PhiUI * radPerDeg)
	d := Direction{Applicable: true, Method: "正序功率方向法", Phi: seq.PhiUI, Cos: cos, Strength: math.Abs(cos)}
	switch {
	case cos >= 0.17:
		d.Result = "区内"
		d.Basis = fmt.Sprintf("φ = ∠U1 − ∠I1 = %.1f°（正序电流滞后正序电压，cosφ = %.2f）：故障电流由母线流向本线路，判为区内故障", seq.PhiUI, cos)
	case cos <= -0.17:
		d.Result = "区外"
		d.Basis = fmt.Sprintf("φ = ∠U1 − ∠I1 = %.1f°（cosφ = %.2f）：正序电流反向，故障电流由线路流向母线，判为区外故障", seq.PhiUI, cos)
	default:
		d.Result = "不确定"
		d.Basis = fmt.Sprintf("φ = ∠U1 − ∠I1 = %.1f°，接近 90° 边界，方向不确定", seq.PhiUI)
	}
	d.Label = dirLabel(d.Result)
	return d
}

// ---------------------------------------------------------------------------
// 综合诊断
// ---------------------------------------------------------------------------

func fmtNum(v float64) string {
	a := math.Abs(v)
	switch {
	case a == 0:
		return "0"
	case a >= 1000:
		return fmt.Sprintf("%.0f", a*sign(v))
	case a >= 100:
		return fmt.Sprintf("%.1f", v)
	case a >= 1:
		return fmt.Sprintf("%.2f", v)
	case a >= 0.001:
		return fmt.Sprintf("%.3f", v)
	default:
		return fmt.Sprintf("%.2e", v)
	}
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func levelOf(conf float64) string {
	switch {
	case conf >= 0.75:
		return "高"
	case conf >= 0.5:
		return "中"
	default:
		return "低"
	}
}

func pickLevel(dir string) string {
	switch dir {
	case "区内", "区外":
		return "ok"
	case "不确定":
		return "warn"
	default:
		return "info"
	}
}

func ratioOrZero(a, b float64) float64 {
	if b <= 1e-9 {
		return 0
	}
	return a / b
}

// dataQualityNotes 生成数据条件说明：派生相电压、PT 断线缺失相、电子式电流通道单位、接线校正。
func dataQualityNotes(rec *Record, m Mapping, broken []string, corr Correction) []string {
	var notes []string
	if rec.DerivedNote != "" {
		notes = append(notes, rec.DerivedNote)
	}
	if len(broken) > 0 {
		notes = append(notes, fmt.Sprintf("检测到 %s 相电压通道整份录波几乎无电压（疑似 PT 损坏 / 保险熔断 / 通道未接入），已将该相剔除出电压判据与派生零序；故障判断主要依据电流突增，电压跌落仅作辅助参考", strings.Join(broken, "、")))
	}
	var nonAmp []string
	for _, r := range []ChannelRole{RoleIA, RoleIB, RoleIC, RoleI0} {
		if ch := m[r]; ch >= 0 && ch < len(rec.Analog) {
			u := strings.TrimSpace(rec.Analog[ch].Unit)
			if u != "" && !isCurrentUnit(u) {
				nonAmp = append(nonAmp, rec.Analog[ch].Name+"("+u+")")
			}
		}
	}
	if len(nonAmp) > 0 {
		notes = append(notes, fmt.Sprintf("电流通道 %s 的工程单位不是 A（常见于电子式互感器/二次回路以电压信号输出电流，如 600A:1V）；程序按“电流相对故障前的变化率”判别故障，界面电流数值仍为通道原始标度值，未换算为一次电流", strings.Join(nonAmp, "、")))
	}
	if !corr.Empty() {
		notes = append(notes, "分析已启用接线校正（"+corr.Describe()+"）；波形显示仍为原始采样通道，判据数值均为校正后的等效值")
	}
	return notes
}

// AnalyzeRecord 对整份录波做自动事件检测与故障诊断（含接线校正）。
func AnalyzeRecord(rec *Record, rawMapping Mapping, corr Correction) *FullAnalysis {
	if rawMapping == nil {
		rawMapping = DetectMapping(rec)
	}
	rawMapping = sanitizeMapping(rawMapping, len(rec.Analog))
	arec, m := ApplyCorrection(rec, rawMapping, corr)
	// 识别 PT 损坏/未接入导致整份录波几乎无电压的相电压通道：从分析映射剔除，
	// 避免被误当成接地故障、电压扰动或用于派生零序；后续结论主要依据电流特征。
	var voltBroken []string
	if dead := deadPhaseVoltagesEx(arec, m); len(dead) > 0 {
		roles := []ChannelRole{RoleUA, RoleUB, RoleUC}
		names := []string{"A", "B", "C"}
		for _, i := range dead {
			if m[roles[i]] >= 0 {
				m[roles[i]] = -1
			}
			voltBroken = append(voltBroken, names[i])
		}
	}

	fs, f0 := arec.SampleRate, arec.LineFreq
	n := arec.SampleCount
	W := int(math.Round(fs / f0))
	if W < 8 {
		W = 8
	}

	res := &FullAnalysis{
		File: rec.Path, Correction: corr, CorrectionT: corr.Describe(),
		Mapping: m, RawMapping: rawMapping, VoltBroken: voltBroken,
		DerivedNote: rec.DerivedNote,
		Seq:         &SeqMetrics{}, Channels: []ChanMetrics{},
	}
	res.Warnings = append(res.Warnings, rec.Warnings...)
	res.Diagnosis = Diagnosis{Criteria: []Criterion{}, Notes: []string{}, Features: map[string]float64{}}
	res.Nominal = Nominal{
		HasVolt: m[RoleUA] >= 0 && m[RoleUB] >= 0 && m[RoleUC] >= 0,
		HasCurr: m[RoleIA] >= 0 && m[RoleIB] >= 0 && m[RoleIC] >= 0,
		HasU0:   m[RoleU0] >= 0, HasI0: m[RoleI0] >= 0,
	}

	unom, unomOK := estimateUNom(arec, m)
	res.Nominal.UNom, res.Nominal.UNomValid = unom, unomOK

	u0s, i0s := buildZeroSeries(arec, m)
	if u0s != nil {
		cr := cycleRMS(u0s, W, maxInt(1, W/4))
		if len(cr) > 0 {
			res.Nominal.U0PeakRef = percentileOf(cr, 0.98)
		}
	}
	if i0s != nil {
		cr := cycleRMS(i0s, W, maxInt(1, W/4))
		if len(cr) > 0 {
			res.Nominal.I0PeakRef = percentileOf(cr, 0.98)
		}
	}
	if res.Nominal.HasVolt && unomOK && res.Nominal.U0PeakRef > 0 && unom < 0.08*res.Nominal.U0PeakRef {
		res.Nominal.PhaseZero = true
	}

	ev := detectEvent(arec, m)
	res.Event = ev

	if !ev.Found {
		res.AnalysisWin = WinRange{I1: 0, I2: n, T1: arec.TimesMs[0] - arec.TriggerOfsMs, T2: arec.TimesMs[n-1] - arec.TriggerOfsMs, Ms: arec.DurationMs}
		res.Channels = windowChannelMetrics(arec, 0, n)
		res.Seq, res.Zero = computeSeqAndZero(arec, m, 0, n)
		notes := dataQualityNotes(arec, m, voltBroken, corr)
		diag := Diagnosis{
			Category: "normal", Type: "正常 / 无明显扰动", Short: "正常", Confidence: 0.88, Level: "高", FaultPhases: "—",
			Direction: Direction{Result: "不适用", Label: "—"},
			Summary:   "全记录内各模拟量通道未检测到明显的幅值突变或波形畸变，未发现足以启动故障判据的扰动事件。",
			Criteria:  []Criterion{{Name: "事件检测", Value: "归一化能量曲线无显著变点", Judge: "未见明显突变", Level: "ok"}},
			Notes:     notes, Features: map[string]float64{},
		}
		res.Diagnosis = diag
		return res
	}

	// 分析窗：跳过起始约一周波的暂态，取其后 2 个周波的稳态段
	evDur := ev.EndSample - ev.StartSample
	var a, b int
	if evDur >= 2*W {
		a = ev.StartSample + W
		b = minInt(ev.EndSample, a+2*W)
	} else if evDur >= W+W/2 {
		a = ev.StartSample + W/4
		b = ev.EndSample - W/4
	} else {
		a = ev.StartSample
		b = minInt(ev.EndSample, a+W)
	}
	if b-a < 8 {
		a, b = ev.StartSample, ev.EndSample
	}
	a = clampInt(a, 0, n)
	b = clampInt(b, a+1, n)
	res.AnalysisWin = WinRange{I1: a, I2: b, T1: arec.TimesMs[a] - arec.TriggerOfsMs, T2: arec.TimesMs[b-1] - arec.TriggerOfsMs, Ms: arec.TimesMs[b-1] - arec.TimesMs[a]}

	if ev.StartSample >= W+W/2 {
		p1 := ev.StartSample - W
		res.PreWin = &WinRange{I1: p1, I2: ev.StartSample, T1: arec.TimesMs[p1] - arec.TriggerOfsMs, T2: arec.TimesMs[ev.StartSample-1] - arec.TriggerOfsMs, Ms: arec.TimesMs[ev.StartSample-1] - arec.TimesMs[p1]}
	}
	if n-ev.EndSample >= W+W/2 {
		q2 := minInt(n, ev.EndSample+W)
		res.PostWin = &WinRange{I1: ev.EndSample, I2: q2, T1: arec.TimesMs[ev.EndSample] - arec.TriggerOfsMs, T2: arec.TimesMs[q2-1] - arec.TriggerOfsMs, Ms: arec.TimesMs[q2-1] - arec.TimesMs[ev.EndSample]}
	}

	mc := windowChannelMetrics(arec, a, b)
	res.Channels = mc
	seq, zero := computeSeqAndZero(arec, m, a, b)
	res.Seq, res.Zero = seq, zero
	res.Arc = computeArc(arec, m, ev, [2]int{a, b})

	// 事件前参考窗指标（按角色取通道）
	pre := map[ChannelRole]ChanMetrics{}
	if res.PreWin != nil {
		pm := windowChannelMetrics(arec, res.PreWin.I1, res.PreWin.I2)
		for r, ch := range m {
			if ch >= 0 && ch < len(pm) {
				pre[r] = pm[ch]
			}
		}
	}
	post := map[ChannelRole]ChanMetrics{}
	if res.PostWin != nil {
		pm := windowChannelMetrics(arec, res.PostWin.I1, res.PostWin.I2)
		for r, ch := range m {
			if ch >= 0 && ch < len(pm) {
				post[r] = pm[ch]
			}
		}
	}
	res.Diagnosis = classify(arec, m, res, mc, seq, zero, pre, post, ev, corr)
	return res
}

// classify 基于特征给出故障类型、方向、置信度与解释性判据。
func classify(rec *Record, m Mapping, res *FullAnalysis, mc []ChanMetrics,
	seq *SeqMetrics, zero *ZeroPair, pre, post map[ChannelRole]ChanMetrics,
	ev EventInfo, corr Correction) Diagnosis {

	d := Diagnosis{Criteria: []Criterion{}, Notes: []string{}, Features: map[string]float64{}, Direction: Direction{Result: "不适用", Label: "—"}}
	unom := res.Nominal.UNom
	unomOK := res.Nominal.UNomValid
	hasVolt := res.Nominal.HasVolt
	hasCurr := res.Nominal.HasCurr
	phaseZero := res.Nominal.PhaseZero
	voltRel := hasVolt && unomOK && !phaseZero
	unomUsable := unomOK && !phaseZero

	cm := func(role ChannelRole) ChanMetrics {
		if ch := m[role]; ch >= 0 && ch < len(mc) {
			return mc[ch]
		}
		return ChanMetrics{Index: -1}
	}
	phaseName := []string{"A", "B", "C"}
	uRoles := []ChannelRole{RoleUA, RoleUB, RoleUC}
	iRoles := []ChannelRole{RoleIA, RoleIB, RoleIC}

	uEff := make([]float64, 3)
	for i, r := range uRoles {
		uEff[i] = cm(r).FundRMS
	}
	iEff := make([]float64, 3)
	iFund := make([]float64, 3)
	for i, r := range iRoles {
		c := cm(r)
		iEff[i] = c.RMS
		iFund[i] = c.FundRMS
	}

	// 零序电压/电流（实测优先）
	u0Meas, i0Meas := 0.0, 0.0
	if zero != nil {
		if zero.U0Source == "measured" || zero.I0Source == "measured" {
			u0Meas, i0Meas = zero.U0, zero.I0
		}
	}
	// 零序量优先采用实测零序通道；仅在无实测零序通道（或实测通道被零序互感器/极性异常影响需对照时）
	// 才用三相派生值兜底。实测与派生差异很大时界面会给出核查提示，但不让派生值覆盖实测值去触发接地判据。
	u0Eff := u0Meas
	if zero != nil && zero.HasDerived && zero.DU0 > 0 {
		// 实测零序显著时优先实测；实测通道接近零而派生值明显（可能零序通道未接入/损坏）才改用派生值
		if m[RoleU0] < 0 || zero.DU0 > 50*u0Meas {
			u0Eff = zero.DU0
		}
	}
	i0Eff := i0Meas
	if zero != nil && zero.HasDerived && zero.DI0 > 0 {
		if m[RoleI0] < 0 || zero.DI0 > 50*i0Meas {
			i0Eff = zero.DI0
		}
	}
	u0Ratio := 0.0
	if unomUsable {
		u0Ratio = u0Eff / unom
	}

	// 事件前参考（零序电压/电流水平）
	preU0, preI0 := 0.0, 0.0
	if res.PreWin != nil {
		if ps, pz := computeSeqAndZero(rec, m, res.PreWin.I1, res.PreWin.I2); pz != nil {
			preU0 = pz.U0
			if pz.I0 > 0 {
				preI0 = pz.I0
			} else {
				preI0 = pz.DI0
			}
		} else if ps != nil && ps.IValid {
			preI0 = ps.I0
		}
	}

	crit := []Criterion{{
		Name: "扰动事件", Level: "info",
		Value: fmt.Sprintf("t = %s ~ %s ms（时长 %s ms，能量显著度 %.2f）", fmtNum(ev.T1), fmtNum(ev.T2), fmtNum(ev.DurationMs), ev.Strength),
		Judge: "能量曲线显著变化",
	}}
	notes := dataQualityNotes(rec, m, res.VoltBroken, corr)
	if zero != nil && zero.HasDerived && zero.Source == "measured" && zero.I0 > 0 && zero.DI0 > 0 &&
		math.Abs(zero.I0-zero.DI0) > 0.5*math.Max(zero.I0, zero.DI0) {
		notes = append(notes, fmt.Sprintf("零序电流实测通道（%s）与三相派生零序电流（%s）差异较大，请核查零序通道接线、极性及变比；方向判别优先采用实测零序通道", fmtNum(zero.I0), fmtNum(zero.DI0)))
	}
	if !res.Nominal.UNomValid && hasVolt {
		notes = append(notes, "三相电压通道幅值接近零，无法估计额定电压：接地判据改用零序电压/电流的相对突变量，弧光判别仍可用")
	}
	if phaseZero && u0Meas > 1e-9 {
		notes = append(notes, fmt.Sprintf("相电压通道几乎为零而零序电压通道为 %s（基波有效值），两者量纲/变比不匹配，可能为零序电压单独加量试验、相电压通道未接入或通道变比设置不同", fmtNum(u0Meas)))
	}
	if voltRel && u0Eff > 1.5*unom && u0Meas > 0 {
		notes = append(notes, fmt.Sprintf("零序电压 %s 明显大于额定相电压 %s（金属性接地时二者应大致相当），疑似二次加量试验或通道变比不一致，结论可信度下降", fmtNum(u0Eff), fmtNum(unom)))
	}
	if res.PreWin == nil {
		notes = append(notes, "扰动自录波起点即存在（无故障前正常参考段），已使用事件后数据或全记录统计作参考")
	}
	crit = append(crit, Criterion{
		Name: "分析窗", Level: "info", Value: fmt.Sprintf("t = %s ~ %s ms", fmtNum(res.AnalysisWin.T1), fmtNum(res.AnalysisWin.T2)),
		Judge: "跳过起始暂态，取稳态段作基波/谐波测量",
	})

	// ---- 电流特征量（相对故障前突增为主，兼容二次小电流 / 电子式电压输出型电流） ----
	Ipk, Imin := 0.0, math.Inf(1)
	for _, v := range iFund {
		if v > Ipk {
			Ipk = v
		}
		if v < Imin {
			Imin = v
		}
	}
	// 故障前电流基线：优先事件前参考窗（PreWin），无则用事件后稳态窗
	Ibase := 0.0
	for _, r := range iRoles {
		if c, ok := pre[r]; ok && c.RMS > Ibase {
			Ibase = c.RMS
		}
	}
	if Ibase <= 1e-9 {
		for _, r := range iRoles {
			if c, ok := post[r]; ok && c.RMS > Ibase {
				Ibase = c.RMS
			}
		}
	}
	hasPreI := res.PreWin != nil && Ibase > 1e-9
	iRise := 0.0
	if hasPreI && Ipk > 1e-12 {
		iRise = Ipk / Ibase
	}
	// 电流突变：峰值相电流达到故障前的 2 倍以上（与电流绝对量纲无关；电子式 600A:1V 时同样成立）。
	// 同时要求达到一个很小的物理下限，避免把微安级噪声/泄露电流的倍数放大误判为短路（例如电压扰动时的伴生小电流）。
	absFloor := 0.05
	for _, r := range iRoles {
		if ch := m[r]; ch >= 0 && ch < len(rec.Analog) {
			if f := currentAbsFloor(rec.Analog[ch].Unit); f < absFloor {
				absFloor = f
			}
		}
	}
	curJump := hasPreI && Ipk >= 2.0*Ibase && Ipk >= absFloor
	// 故障相：按相对最大相的占比确定，不再要求绝对幅值 ≥ 0.6
	active := make([]bool, 3)
	nActive := 0
	for i := range iFund {
		if Ipk > 1e-9 && iFund[i] >= 0.45*Ipk {
			active[i] = true
			nActive++
		}
	}
	preLoaded := hasPreI && Ibase > 0.35*Ipk
	// 无故障前参考窗的传统录波：保留绝对电流门槛（兼容“起点即故障”的录波）
	legacyOverPattern := !hasPreI && Ipk >= 1.0 && nActive >= 1 && nActive < 3 && !preLoaded
	legacyOverBalanced := !hasPreI && Ipk >= 1.0 && nActive == 3 && Ibase > 0.2 && Ipk >= 2.0*Ibase
	overPattern := (curJump && nActive >= 1 && nActive < 3) || legacyOverPattern
	overBalanced := (curJump && nActive == 3) || legacyOverBalanced
	over := overPattern || overBalanced

	// ---- 电压特征（仅作辅助评分，不单独触发短路判据） ----
	maxVoltFund := 0.0
	for _, v := range uEff {
		if v > maxVoltFund {
			maxVoltFund = v
		}
	}
	iAllMax, voltAllMax := Ipk, maxVoltFund
	if i0Eff > iAllMax {
		iAllMax = i0Eff
	}
	if u0Eff > voltAllMax {
		voltAllMax = u0Eff
	}
	maxDip, maxSwell, dipPhase := 0.0, 0.0, ""
	dipMask := [3]bool{}
	if voltRel {
		for i := range uEff {
			ratio := uEff[i] / unom
			if 1-ratio > maxDip {
				maxDip, dipPhase = 1-ratio, phaseName[i]
			}
			if ratio-1 > maxSwell {
				maxSwell = ratio - 1
			}
			if uEff[i] < 0.82*unom {
				dipMask[i] = true
			}
		}
	}

	// ---- 零序（接地）判据 ----
	groundVolt := false
	if unomUsable {
		// 相电压（含两相健康、由线电压派生等情况）：以 U0 占额定相电压比例判断
		groundVolt = u0Ratio >= 0.15
		if !groundVolt && res.Nominal.HasU0 && preU0 > 1e-6 && u0Eff >= 4*preU0 && u0Eff >= 0.08*unom {
			groundVolt = true
		}
	} else if res.Nominal.HasU0 {
		// 无可用相电压（仅零序通道）：以零序电压相对全记录/事件前水平的突增判断
		switch {
		case preU0 > 1e-6 && u0Meas >= 0.1*res.Nominal.U0PeakRef && u0Meas >= 3*preU0:
			groundVolt = true
		case preU0 <= 1e-6 && u0Meas >= 0.5*res.Nominal.U0PeakRef && u0Meas > 1e-6:
			groundVolt = true
		}
	}

	zdir := judgeZeroDirection(zero)
	pdir := judgePhaseDirection(seq)
	zeroUsable := false
	if zero != nil && zdir.Applicable {
		scale := math.Max(unom, math.Max(zero.U0, zero.I0))
		if scale <= 0 {
			scale = math.Max(math.Max(u0Eff, i0Eff), 1)
		}
		zeroUsable = zero.U0 >= 0.03*scale && zero.I0 > 1e-6
	}

	evDurMs := ev.DurationMs

	// 分支 0：弱信号（电压、电流幅值都极小，且电流无突增，如自检/通道噪声/小信号试验）
	if !over && !curJump && iAllMax < 0.6 && ((!hasVolt && !res.Nominal.HasU0) || voltAllMax < 5.0) {
		d.Category = "weak"
		if evDurMs > 60 {
			d.Type = "弱信号扰动（电流、电压幅值极小，无典型故障特征）"
		} else {
			d.Type = "弱信号瞬态扰动"
		}
		d.Short = "弱扰动"
		d.FaultPhases = "—"
		d.Direction = Direction{Result: "不适用", Label: "—"}
		if hasCurr {
			crit = append(crit, Criterion{Name: "三相电流", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值）", fmtNum(iFund[0]), fmtNum(iFund[1]), fmtNum(iFund[2])), Judge: fmt.Sprintf("最大相电流 %s < 0.6，未达故障电流水平", fmtNum(Ipk)), Level: "info"})
		}
		if hasVolt {
			crit = append(crit, Criterion{Name: "三相电压", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值）", fmtNum(uEff[0]), fmtNum(uEff[1]), fmtNum(uEff[2])), Judge: "电压幅值极小，不构成电压类故障判据", Level: "info"})
		}
		d.Summary = fmt.Sprintf("检测到持续约 %s ms 的幅值变化，但三相电流最大仅 %s、电压最大 %s，均处于弱信号水平，可能为装置自检、通道噪声、小信号试验或负荷微小波动，未识别为故障。", fmtNum(evDurMs), fmtNum(Ipk), fmtNum(maxVoltFund))
		d.Criteria, d.Notes = crit, notes
		d.Confidence = 0.6
		d.Level = levelOf(d.Confidence)
		d.Features = map[string]float64{"iPk": Ipk, "maxVolt": maxVoltFund}
		return d
	}

	// 分支 1：瞬时脉冲
	if evDurMs <= 25.0 && ev.CoarseMs <= 42.0 && !over {
		d.Category = "impulse"
		d.Type = "瞬时脉冲扰动"
		d.Short = "瞬时脉冲"
		d.FaultPhases = "—"
		d.Direction = Direction{Result: "不适用", Label: "—"}
		d.Summary = fmt.Sprintf("扰动仅持续约 %s ms 即恢复，能量集中在极短时间内，符合操作过电压、雷击浪涌或采样毛刺等暂态脉冲特征，不构成持续性故障。", fmtNum(evDurMs))
		for i := range uEff {
			if uEff[i] > 0 {
				crit = append(crit, Criterion{Name: phaseName[i] + "相电压", Value: fmt.Sprintf("基波有效值 %s（窗口峰值 %s）", fmtNum(uEff[i]), fmtNum(cm(uRoles[i]).Peak)), Judge: "短时脉冲，持续时间极短", Level: "info"})
			}
		}
		crit = append(crit, Criterion{Name: "持续时间", Value: fmtNum(evDurMs) + " ms", Judge: "≤25 ms 且无过流，判为瞬时脉冲", Level: "warn"})
		d.Criteria, d.Notes = crit, notes
		d.Confidence = 0.62
		d.Level = levelOf(d.Confidence)
		return d
	}

	// 分支 2：失压（各通道信号消失）
	sigDrop := false
	if res.PreWin != nil {
		var preSum, evSum float64
		cnt := 0
		seen := map[int]bool{}
		for _, r := range append(append([]ChannelRole{}, uRoles...), iRoles...) {
			ch := m[r]
			if ch < 0 || ch >= len(mc) || seen[ch] {
				continue
			}
			seen[ch] = true
			for _, c := range pre {
				if c.Index == ch && c.RMS > 1e-9 {
					preSum += c.RMS * c.RMS
					evSum += mc[ch].RMS * mc[ch].RMS
					cnt++
				}
			}
		}
		if cnt >= 2 && preSum > 0 && math.Sqrt(evSum/preSum) < 0.12 {
			sigDrop = true
		}
	}
	afterDrop := false
	if res.PreWin == nil && res.PostWin != nil {
		var sumE, sumP float64
		cnt := 0
		seen := map[int]bool{}
		for _, r := range append(append([]ChannelRole{}, uRoles...), iRoles...) {
			ch := m[r]
			if ch < 0 || ch >= len(mc) || seen[ch] {
				continue
			}
			seen[ch] = true
			if mc[ch].RMS > 1e-9 {
				sumE += mc[ch].RMS * mc[ch].RMS
				pv := rms(channelSlice(rec, ch, res.PostWin.I1, res.PostWin.I2))
				sumP += pv * pv
				cnt++
			}
		}
		if cnt >= 2 && sumE > 0 && math.Sqrt(sumP/sumE) < 0.12 {
			afterDrop = true
		}
	}
	if (sigDrop || afterDrop) && !over {
		d.Category = "signal_loss"
		d.Type = "失压 / 信号消失"
		d.Short = "失压"
		d.FaultPhases = "—"
		d.Direction = Direction{Result: "不适用", Label: "—"}
		tDrop := ev.T1
		if afterDrop && !sigDrop {
			tDrop = ev.T2
		}
		d.Summary = fmt.Sprintf("自 t≈%s ms 起，各电压、电流通道幅值同时降至突变前的 12%% 以下并保持低电平，符合开关跳闸后线路失压、停电或试验电源退出的特征。", fmtNum(tDrop))
		crit = append(crit, Criterion{Name: "幅值变化", Value: "各通道有效值均降至突变前的 12% 以下", Judge: "电压、电流同时消失", Level: "warn"})
		d.Criteria, d.Notes = crit, notes
		d.Confidence = 0.72
		d.Level = levelOf(d.Confidence)
		return d
	}

	// 分支 3：小电流接地（零序电压显著、无两相及以上故障电流）
	singlePhaseHV := over && nActive == 1 && Ipk >= 30
	groundCurOK := iAllMax >= 0.6 || curJump || (res.PreWin != nil && i0Eff > 1e-6 && i0Eff >= 3*preI0+1e-12)
	if groundVolt && !singlePhaseHV && !(over && nActive >= 2) && groundCurOK {
		arcScore := res.Arc.Score
		groundType, typeName, shortName := "resistance", "单相接地（过渡电阻较大）", "单相接地"
		switch {
		case arcScore >= 0.5:
			groundType, typeName, shortName = "arc", "弧光接地（间歇性电弧接地）", "弧光接地"
		case u0Ratio >= 0.55:
			groundType, typeName, shortName = "metal", "单相金属性接地", "金属性接地"
		case phaseZero:
			typeName, shortName = "单相接地（零序电压特征）", "单相接地"
		}
		// 故障相别：有效相电压最低且明显低于其它相
		if voltRel {
			lo, hi := 0, 0
			for i := 1; i < 3; i++ {
				if uEff[i] < uEff[lo] {
					lo = i
				}
				if uEff[i] > uEff[hi] {
					hi = i
				}
			}
			if uEff[lo] < 0.75*uEff[hi] && uEff[hi] > 0 {
				d.FaultPhases = phaseName[lo] + "相"
			}
		}

		if voltRel {
			crit = append(crit, Criterion{Name: "零序电压", Value: fmt.Sprintf("U0 = %s（基波有效值），U0/Un = %.0f%%", fmtNum(u0Eff), u0Ratio*100), Judge: "零序电压明显升高，判为接地故障", Level: "ok"})
			if d.FaultPhases != "" {
				crit = append(crit, Criterion{Name: "故障相别", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值）", fmtNum(uEff[0]), fmtNum(uEff[1]), fmtNum(uEff[2])), Judge: d.FaultPhases + "电压最低", Level: "info"})
			}
		} else if u0Meas > 0 {
			crit = append(crit, Criterion{Name: "零序电压", Value: fmt.Sprintf("实测零序通道 %s（基波有效值，事件前 %s）", fmtNum(u0Meas), fmtNum(preU0)), Judge: "零序电压显著升高，判为接地故障", Level: "ok"})
		}
		if hasCurr {
			crit = append(crit, Criterion{Name: "三相电流", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值）", fmtNum(iFund[0]), fmtNum(iFund[1]), fmtNum(iFund[2])), Judge: fmt.Sprintf("无两相及以上故障电流（最大 %s），符合小电流接地特征", fmtNum(Ipk)), Level: "ok"})
		}
		if i0Eff > 1e-9 {
			crit = append(crit, Criterion{Name: "零序电流", Value: fmtNum(i0Eff) + "（基波有效值）", Judge: "存在零序电流通路", Level: "info"})
		}

		// 弧光/金属性特征说明
		if res.Arc.Available {
			if groundType == "arc" {
				crit = append(crit, Criterion{Name: "零序电流畸变", Value: fmt.Sprintf("分析窗 THD %s%%，事件中最大周波 THD %s%%", fmtNum(res.Arc.THDI0), fmtNum(res.Arc.THDI0Max)), Judge: "谐波含量高，电弧非线性明显", Level: "ok"})
				crit = append(crit, Criterion{Name: "零序电压畸变", Value: fmt.Sprintf("分析窗 THD %s%%，事件中最大周波 THD %s%%，3/5/7 次含 %s%%", fmtNum(res.Arc.THDU0), fmtNum(res.Arc.THDU0Max), fmtNum(res.Arc.H357U0)), Judge: "过零附近波形畸变，非正弦", Level: "ok"})
				if res.Arc.ZeroRest {
					crit = append(crit, Criterion{Name: "零序电流零休", Value: fmt.Sprintf("过零区停滞 %s ms（纯正弦约 0.41 ms）", fmtNum(res.Arc.ZeroRestMs)), Judge: "存在“零休”现象，电弧重燃特征", Level: "ok"})
				}
				if res.Arc.Intermittent {
					crit = append(crit, Criterion{Name: "燃弧间歇性", Value: fmt.Sprintf("零序电压幅值波动系数 %s%%，突发区段 %d 次", fmtNum(res.Arc.U0Fluct*100), res.Arc.Bursts), Judge: "燃弧—熄弧反复，判为间歇性电弧接地", Level: "ok"})
				}
			} else if groundType == "metal" {
				crit = append(crit, Criterion{Name: "波形畸变", Value: fmt.Sprintf("U0 THD %s%%，I0 THD %s%%（事件中最大周波 %s%%）", fmtNum(res.Arc.THDU0), fmtNum(res.Arc.THDI0), fmtNum(res.Arc.THDI0Max)), Judge: "谐波含量较低，波形接近正弦，未达弧光判据", Level: "info"})
			} else {
				crit = append(crit, Criterion{Name: "接地程度", Value: fmt.Sprintf("U0/Un = %s，弧光评分 %s", fmtNum(u0Ratio), fmtNum(arcScore)), Judge: "零序电压未达金属性接地水平，过渡电阻较大", Level: "info"})
			}
			crit = append(crit, Criterion{Name: "弧光综合评分", Value: fmt.Sprintf("%.2f（≥0.50 判弧光；THD_U0 %s%% / THD_I0 %s%% / 零休 %s / 间歇 %s）", arcScore, fmtNum(math.Max(res.Arc.THDU0, 0.65*res.Arc.THDU0Max)), fmtNum(math.Max(res.Arc.THDI0, 0.65*res.Arc.THDI0Max)), yesNo(res.Arc.ZeroRest), yesNo(res.Arc.Intermittent)), Judge: map[bool]string{true: "达到弧光接地判据", false: "未达到弧光判据"}[groundType == "arc"], Level: "info"})
		}

		// 方向
		if zeroUsable {
			d.Direction = zdir
			crit = append(crit, Criterion{Name: "零序功率方向", Value: fmt.Sprintf("φ0 = ∠U0 − ∠I0 = %s°，P0 = %s，Q0 = %s", fmtNum(zero.Phi), fmtNum(zero.P), fmtNum(zero.Q)), Judge: zdir.Basis, Level: pickLevel(zdir.Result)})
		} else if pdir.Applicable {
			d.Direction = pdir
			crit = append(crit, Criterion{Name: "正序功率方向", Value: fmt.Sprintf("φ = ∠U1 − ∠I1 = %s°，cosφ = %s", fmtNum(pdir.Phi), fmtNum(pdir.Cos)), Judge: pdir.Basis, Level: pickLevel(pdir.Result)})
		} else {
			notes = append(notes, "零序电压/电流通道不完整或幅值过小，无法进行零序功率方向判别")
		}

		conf := 0.78
		switch groundType {
		case "arc":
			conf = 0.52 + 0.42*arcScore
		case "metal":
			conf = 0.80
		default:
			conf = 0.62
		}
		if phaseZero {
			conf = math.Min(conf, 0.55)
		}
		if voltRel && u0Eff > 1.5*unom {
			conf -= 0.18
		}

		// 概要
		pos := "故障方向不确定"
		if d.Direction.Result == "区内" || d.Direction.Result == "区外" {
			pos = fmt.Sprintf("%s（%s）", d.Direction.Method, d.Direction.Label)
		}
		d.Category = "ground_" + groundType
		d.GroundType = groundType
		d.Type, d.Short = typeName, shortName
		u0Txt := fmt.Sprintf("零序电压 %s（U0/Un≈%s）", fmtNum(u0Eff), fmtRatio(u0Ratio))
		if !voltRel {
			u0Txt = fmt.Sprintf("零序电压通道 %s（事件前 %s）", fmtNum(u0Meas), fmtNum(preU0))
		}
		d.Summary = fmt.Sprintf("检测到接地特征：%s，三相电流无两相及以上故障电流（最大基波 %s），判为%s；%s。%s", u0Txt, fmtNum(Ipk), typeName, pos, arcReason(res.Arc, groundType))
		d.Criteria, d.Notes = crit, notes
		d.Confidence = clamp(conf, 0.25, 0.95)
		d.Level = levelOf(d.Confidence)
		d.Features = map[string]float64{"u0Ratio": u0Ratio, "u0Eff": u0Eff, "i0Eff": i0Eff, "arcScore": arcScore, "iPk": Ipk}
		return d
	}

	// =====================================================================
	// 分支 4：短路类（以电流突增为主判据；电压跌落/零序仅作辅助评分与接地性质校核）
	// =====================================================================
	if over {
		faultPhases := []int{}
		for i := range iFund {
			if active[i] {
				faultPhases = append(faultPhases, i)
			}
		}
		// 极端情况：电流占比无法区分相别时，才退回用电压跌落辅助定位
		if len(faultPhases) == 0 && voltRel {
			for i := range uEff {
				if dipMask[i] {
					faultPhases = append(faultPhases, i)
				}
			}
		}
		names := []string{}
		for _, i := range faultPhases {
			names = append(names, phaseName[i])
		}
		phStr := "未知"
		if len(names) > 0 {
			phStr = strings.Join(names, "、") + "相"
		}
		d.FaultPhases = phStr

		// 接地短路需同时具备零序电压与零序电流（小电流接地系统两相短路也可能出现 U0，但无 I0 通路）
		groundInvolved := (groundVolt || (unomUsable && u0Ratio >= 0.12)) && i0Eff >= 0.08*Ipk
		if !hasVolt && !res.Nominal.HasU0 {
			// 完全无电压通道（PT 全损坏/未接入）时，用三相派生零序电流辅助区分接地与相间
			di0 := 0.0
			if zero != nil && zero.DI0 > 0 {
				di0 = zero.DI0
			} else if seq != nil && seq.IValid {
				di0 = seq.I0
			} else {
				di0 = i0Eff
			}
			groundInvolved = di0 >= 0.15*Ipk
		}
		cat, typ, shortName := "short_other", "短路（相别不确定）", "短路"
		switch len(faultPhases) {
		case 1:
			if groundInvolved {
				cat, typ, shortName = "short_1ph", "单相接地短路（大电流接地系统）", "单相短路"
			} else {
				cat, typ, shortName = "short_1ph", "单相短路（电流特征异常）", "单相短路"
			}
		case 2:
			if groundInvolved {
				cat, typ, shortName = "short_2ph_g", "两相接地短路", "两相接地"
			} else {
				cat, typ, shortName = "short_2ph", "两相相间短路", "两相短路"
			}
		case 3:
			if groundInvolved {
				cat, typ, shortName = "short_3ph_g", "三相短路（接地）", "三相短路"
			} else {
				cat, typ, shortName = "short_3ph", "三相短路", "三相短路"
			}
		}

		// ---- 置信度：以电流突增证据为主，电压跌落仅作辅助加减分 ----
		conf := 0.80
		if curJump {
			switch {
			case iRise >= 5:
				conf = 0.84
			case iRise >= 3:
				conf = 0.80
			default:
				conf = 0.72
			}
		} else {
			// 无故障前参考窗（录波起点即故障）：仅按绝对电流与相别特征
			conf = 0.74
		}
		noVoltDip := voltRel && maxDip < 0.08
		if noVoltDip {
			notes = append(notes, "电流特征已判为短路，但三相电压基本无跌落：电压只作辅助评分、不改变电流判据；可能是二次加量/保护传动试验、电压取自不受该故障影响的母线或 PT 回路异常，建议结合现场信息复核")
			conf -= 0.16
		} else if voltRel && maxDip >= 0.15 {
			// 电压跌落作为辅助加分：跌落相与电流故障相基本一致时加分更多
			consistent := false
			for _, i := range faultPhases {
				if dipMask[i] {
					consistent = true
				}
			}
			if consistent {
				conf += 0.05
			} else {
				conf += 0.01
			}
		}
		if !voltRel {
			if len(res.VoltBroken) > 0 {
				conf -= 0.05
				notes = append(notes, "存在电压通道缺失（见上），电压跌落/零序电压校核仅部分可用；故障类型与相别依据电流突增判定")
			} else {
				notes = append(notes, "无完整三相电压信息，电压跌落仅作辅助参考，无法用电压校核故障相别与接地性质；结论依据电流突增与相别占比判定")
				conf -= 0.06
			}
		}

		if hasCurr {
			overTxt := "存在过流"
			if curJump && Ibase > 1e-9 {
				overTxt = fmt.Sprintf("较事件前增大 %.1f 倍（事件前 %s → 分析窗 %s），属电流突增", iRise, fmtNum(Ibase), fmtNum(Ipk))
			} else if res.PreWin != nil && Ibase > 1e-9 {
				overTxt = fmt.Sprintf("为事件前负荷电流 %s 的 %.1f 倍", fmtNum(Ibase), Ipk/Ibase)
			} else if Ibase > 1e-9 {
				overTxt = fmt.Sprintf("远大于事件后稳态电流 %s", fmtNum(Ibase))
			}
			crit = append(crit, Criterion{Name: "故障相电流", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值，最大 %s）", fmtNum(iFund[0]), fmtNum(iFund[1]), fmtNum(iFund[2]), fmtNum(Ipk)), Judge: fmt.Sprintf("%s电流显著，%s", phStr, overTxt), Level: "ok"})
		}
		if voltRel {
			lvl, j := "ok", fmt.Sprintf("最大跌落 %s%%（辅助评分：与电流突增判据一致）", fmtNum(maxDip*100))
			if maxDip < 0.08 {
				lvl, j = "warn", "电压基本无跌落（仅作辅助参考，不否定电流突增判据）"
			}
			crit = append(crit, Criterion{Name: "三相电压（辅助）", Value: fmt.Sprintf("A %s / B %s / C %s（Un = %s，最大跌落 %s %s）", fmtNum(uEff[0]), fmtNum(uEff[1]), fmtNum(uEff[2]), fmtNum(unom), fmtNum(maxDip*100)+"%", phaseName[maxInt(0, indexOf(dipPhase))]), Judge: j, Level: lvl})
		}
		zeroJudge := "零序电压很小，无接地通路特征 → 相间故障"
		if groundInvolved {
			zeroJudge = "零序电压/电流明显，存在接地通路 → 接地短路"
		}
		zeroTxt := fmt.Sprintf("U0 = %s，I0 = %s（基波有效值）", fmtNum(u0Eff), fmtNum(i0Eff))
		if zero != nil && zero.HasDerived && zero.Source == "measured" {
			zeroTxt = fmt.Sprintf("U0 = %s（实测）/ %s（三相派生），I0 = %s（实测）/ %s（三相派生）", fmtNum(zero.U0), fmtNum(zero.DU0), fmtNum(zero.I0), fmtNum(zero.DI0))
		}
		crit = append(crit, Criterion{Name: "零序分量", Value: zeroTxt, Judge: zeroJudge, Level: "ok"})
		// 短路故障一律按区内认定：现场出现“区外”多由开关进/出线侧安装方向或 CT 极性导致，
		// 正序/零序功率方向仅作参考，不参与短路的区内/区外结论。
		if pdir.Applicable {
			crit = append(crit, Criterion{Name: "正序功率方向（参考）", Value: fmt.Sprintf("φ = ∠U1 − ∠I1 = %s°，cosφ = %s", fmtNum(pdir.Phi), fmtNum(pdir.Cos)), Judge: "短路故障按区内认定；方向角仅作参考，反向多由断路器安装方向 / CT 极性导致，可用「进出线接反」校正核对", Level: "info"})
		}
		if zeroUsable && groundInvolved {
			crit = append(crit, Criterion{Name: "零序功率方向（参考）", Value: fmt.Sprintf("φ0 = %s°，P0 = %s，Q0 = %s", fmtNum(zero.Phi), fmtNum(zero.P), fmtNum(zero.Q)), Judge: "短路故障按区内认定；零序方向仅作参考，不否定区内结论", Level: "info"})
		}
		dirRef := ""
		if pdir.Applicable {
			dirRef = fmt.Sprintf("正序方向参考 φ = %s°（cosφ = %s）", fmtNum(pdir.Phi), fmtNum(pdir.Cos))
		}
		d.Direction = Direction{
			Applicable: true,
			Result:     "区内",
			Label:      "区内故障",
			Method:     "短路区内认定",
			Phi:        pdir.Phi,
			Cos:        pdir.Cos,
			Strength:   pdir.Strength,
			Basis:      "短路故障按区内认定，不以功率方向判为区外；" + dirRef + "。若方向呈反向，多为开关进/出线侧安装方向或 CT 极性所致，可用「进出线接反」校正核对相别与接线。",
		}
		dirTxt := "区内故障"

		volTxt := "电压通道不可用"
		if voltRel {
			volTxt = fmt.Sprintf("故障相电压最大跌落 %s%%", fmtNum(maxDip*100))
		}
		caveat := ""
		if noVoltDip {
			caveat = "；但三相电压无明显跌落，电压仅作辅助评分，需注意该录波可能来自二次加量/保护传动试验、PT 回路异常或电压取自母线，建议结合现场信息复核"
		}
		if !voltRel {
			caveat = "；电压信息不完整（缺失/异常），电压仅作辅助参考，结论以电流突增为主"
		}
		riseTxt := ""
		if curJump && iRise >= 1.2 {
			riseTxt = fmt.Sprintf("（较事件前增大 %.1f 倍）", iRise)
		}
		d.Category, d.Type, d.Short = cat, typ, shortName
		d.Summary = fmt.Sprintf("t≈%s ms 起 %s 电流突增%s至基波 %s / %s / %s（最大 %s），%s，%s，判为%s，%s（短路按区内认定）%s。", fmtNum(ev.T1), phStr, riseTxt, fmtNum(iFund[0]), fmtNum(iFund[1]), fmtNum(iFund[2]), fmtNum(Ipk), volTxt, zeroJudgeLabel(groundInvolved), typ, dirTxt, caveat)
		d.Criteria, d.Notes = crit, notes
		d.Confidence = clamp(conf, 0.25, 0.95)
		d.Level = levelOf(d.Confidence)
		d.Features = map[string]float64{"iPk": Ipk, "iBase": Ibase, "iRise": iRise, "maxDip": maxDip, "u0Ratio": u0Ratio, "iA": iFund[0], "iB": iFund[1], "iC": iFund[2]}
		if curJump {
			d.Features["curJump"] = 1
		}
		return d
	}

	// =====================================================================
	// 分支 5：断线（一相电流消失、其余两相仍带负荷，且零序电压出现）
	// =====================================================================
	if hasCurr && nActive == 2 && Ibase > 0 && (groundVolt || u0Ratio >= 0.08) {
		idxZero := -1
		for i := range iFund {
			if !active[i] {
				idxZero = i
			}
		}
		if idxZero >= 0 {
			a1, a2 := (idxZero+1)%3, (idxZero+2)%3
			if iFund[a1] > 0.35*Ipk && iFund[a2] > 0.35*Ipk && Ipk > 1e-9 {
				d.Category = "open_line"
				d.Type = "单相断线（非全相运行）"
				d.Short = "断线"
				d.FaultPhases = phaseName[idxZero] + "相"
				crit = append(crit, Criterion{Name: "三相电流", Value: fmt.Sprintf("A %s / B %s / C %s", fmtNum(iFund[0]), fmtNum(iFund[1]), fmtNum(iFund[2])), Judge: phaseName[idxZero] + "相电流基本为零，其余两相仍带负荷", Level: "ok"})
				crit = append(crit, Criterion{Name: "零序电压", Value: fmtNum(u0Eff), Judge: "断线后出现零序电压", Level: "ok"})
				d.Direction = Direction{Result: "不适用", Label: "—"}
				d.Summary = fmt.Sprintf("%s相电流基本消失，其余两相仍有负荷电流，并伴随零序电压 %s，符合单相断线后非全相运行的特征。", phaseName[idxZero], fmtNum(u0Eff))
				d.Criteria, d.Notes = crit, notes
				d.Confidence = 0.58
				d.Level = levelOf(d.Confidence)
				return d
			}
		}
	}

	// =====================================================================
	// 分支 6：电压扰动 / 弱信号
	// =====================================================================
	if !over {
		d.FaultPhases = "—"
		if voltRel && maxVoltFund >= 5.0 && (maxSwell >= 0.15 || maxDip >= 0.15) {
			d.Category = "voltage_disturbance"
			switch {
			case maxDip >= 0.15 && maxSwell >= 0.15:
				d.Type, d.Short = "电压不平衡扰动（一相跌落/其余升高）", "电压扰动"
			case maxDip >= 0.15:
				d.Type, d.Short = "电压暂降（电流无明显变化）", "电压暂降"
			default:
				d.Type, d.Short = "电压暂升（电流无明显变化）", "电压暂升"
			}
			crit = append(crit, Criterion{Name: "三相电压", Value: fmt.Sprintf("A %s / B %s / C %s（Un = %s）", fmtNum(uEff[0]), fmtNum(uEff[1]), fmtNum(uEff[2]), fmtNum(unom)), Judge: fmt.Sprintf("最大跌落 %s%%（%s相）、最大升高 %s%%", fmtNum(maxDip*100), dipPhase, fmtNum(maxSwell*100)), Level: "warn"})
			crit = append(crit, Criterion{Name: "三相电流", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值）", fmtNum(iFund[0]), fmtNum(iFund[1]), fmtNum(iFund[2])), Judge: "无明显故障电流突增，不符合相间短路", Level: "ok"})
			d.Direction = Direction{Result: "不适用", Label: "—"}
			d.Summary = fmt.Sprintf("三相电压最大跌落 %s%%（%s相）、最大升高 %s%%，但三相电流无明显故障电流（最大基波 %s），不符合短路故障特征；可能为 PT 二次回路异常、系统电压扰动或非故障相电压升高。", fmtNum(maxDip*100), dipPhase, fmtNum(maxSwell*100), fmtNum(Ipk))
			d.Criteria, d.Notes = crit, notes
			d.Confidence = 0.58
			d.Level = levelOf(d.Confidence)
			return d
		}
		if iAllMax < 0.6 && maxVoltFund >= 5.0 {
			// 有电压变化但几乎无电流：按电压异常扰动处理
			d.Category = "voltage_disturbance"
			d.Type = "电压异常扰动（电流近零）"
			d.Short = "电压异常"
			crit = append(crit, Criterion{Name: "三相电压", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值）", fmtNum(uEff[0]), fmtNum(uEff[1]), fmtNum(uEff[2])), Judge: fmt.Sprintf("电压出现明显变化（最大 %s）", fmtNum(maxVoltFund)), Level: "warn"})
			crit = append(crit, Criterion{Name: "电流", Value: fmt.Sprintf("最大电流（含零序）%s", fmtNum(iAllMax)), Judge: "几乎无电流通路，不满足接地/短路故障判据", Level: "info"})
			d.Direction = Direction{Result: "不适用", Label: "—"}
			d.Summary = fmt.Sprintf("检测到电压通道出现明显变化（最大基波 %s，持续约 %s ms），但各相及零序电流均几乎为零（最大 %s），不满足接地故障的电流通路条件；可能为电压互感器二次回路异常、断线/谐振（轻载）、电压加量试验或线路投切扰动。", fmtNum(maxVoltFund), fmtNum(evDurMs), fmtNum(iAllMax))
			d.Criteria, d.Notes = crit, notes
			d.Confidence = 0.5
			d.Level = levelOf(d.Confidence)
			return d
		}
		d.Category = "weak"
		if evDurMs > 60 {
			d.Type = "弱电流扰动（电流幅值很小，无典型故障特征）"
		} else {
			d.Type = "弱信号瞬态扰动"
		}
		d.Short = "弱扰动"
		if res.Nominal.HasU0 && res.Nominal.U0PeakRef > 0 {
			crit = append(crit, Criterion{Name: "零序电压", Value: fmt.Sprintf("%s（全记录最大周波有效值 %s）", fmtNum(u0Meas), fmtNum(res.Nominal.U0PeakRef)), Judge: "幅值很小，未达接地判据", Level: "info"})
		}
		if hasCurr {
			crit = append(crit, Criterion{Name: "三相电流", Value: fmt.Sprintf("A %s / B %s / C %s（基波有效值）", fmtNum(iFund[0]), fmtNum(iFund[1]), fmtNum(iFund[2])), Judge: "电流幅值小且无突然增大，未达故障电流突增判据", Level: "info"})
		}
		d.Direction = Direction{Result: "不适用", Label: "—"}
		d.Summary = fmt.Sprintf("检测到幅值变化（持续约 %s ms），但三相电流最大仅 %s、零序量未达接地判据，可能为装置自检、小信号试验或负荷小幅波动，未识别为故障。", fmtNum(evDurMs), fmtNum(Ipk))
		d.Criteria, d.Notes = crit, notes
		d.Confidence = 0.45
		d.Level = levelOf(d.Confidence)
		return d
	}

	// 兜底
	d.Category, d.Type, d.Short, d.FaultPhases = "other", "扰动（未匹配典型故障类型）", "扰动", "—"
	d.Summary = "检测到明显扰动，但特征量组合与典型故障判据不完全匹配，建议结合选区有效值、相位差人工复核。"
	crit = append(crit, Criterion{Name: "最大相电流", Value: fmtNum(Ipk), Judge: "未达到稳定故障判据", Level: "info"})
	d.Criteria, d.Notes = crit, notes
	d.Confidence = 0.4
	d.Level = levelOf(d.Confidence)
	return d
}

func yesNo(b bool) string {
	if b {
		return "是"
	}
	return "否"
}

func fmtRatio(r float64) string {
	if r <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", r*100)
}

func indexOfPhase(p string) int {
	switch p {
	case "A":
		return 0
	case "B":
		return 1
	case "C":
		return 2
	}
	return 0
}

func indexOf(p string) int { return indexOfPhase(p) }

func zeroJudgeLabel(ground bool) string {
	if ground {
		return "存在接地特征"
	}
	return "无接地通路特征"
}

func arcReason(a ArcMetrics, groundType string) string {
	if groundType != "arc" {
		if groundType == "metal" {
			return "零序电压达到金属性接地水平且谐波畸变较低。"
		}
		return "零序电压偏离额定相电压较多，过渡电阻较大或零序特征不完整。"
	}
	parts := []string{}
	if math.Max(a.THDU0, 0.65*a.THDU0Max) >= 6 {
		parts = append(parts, fmt.Sprintf("零序电压 THD 最高 %s%%", fmtNum(a.THDU0Max)))
	}
	if math.Max(a.THDI0, 0.65*a.THDI0Max) >= 12 {
		parts = append(parts, fmt.Sprintf("零序电流 THD 最高 %s%%", fmtNum(a.THDI0Max)))
	}
	if a.ZeroRest {
		parts = append(parts, fmt.Sprintf("零序电流过零“零休”%s ms", fmtNum(a.ZeroRestMs)))
	}
	if a.Intermittent {
		parts = append(parts, fmt.Sprintf("燃弧突发 %d 次", a.Bursts))
	}
	if len(parts) == 0 {
		return "波形非线性畸变与间歇性特征达到弧光判据。"
	}
	return "依据：" + strings.Join(parts, "、") + "。"
}

// AnalyzeRegion 对鼠标选区做测量分析。
func AnalyzeRegion(rec *Record, rawMapping Mapping, corr Correction, i1, i2 int) (*RegionResult, error) {
	if rawMapping == nil {
		rawMapping = DetectMapping(rec)
	}
	rawMapping = sanitizeMapping(rawMapping, len(rec.Analog))
	n := rec.SampleCount
	i1 = clampInt(i1, 0, n)
	i2 = clampInt(i2, 0, n)
	if i2-i1 < 4 {
		return nil, fmt.Errorf("选区太短（至少 4 个采样点）")
	}
	arec, m := ApplyCorrection(rec, rawMapping, corr)
	// 与整份分析一致：剔除整份录波几乎无电压的相电压通道（PT 断线/未接入）
	var brokenNames []string
	if dead := deadPhaseVoltages(arec, m); len(dead) > 0 {
		roles := []ChannelRole{RoleUA, RoleUB, RoleUC}
		pnames := []string{"A", "B", "C"}
		for _, i := range dead {
			if m[roles[i]] >= 0 {
				m[roles[i]] = -1
				brokenNames = append(brokenNames, pnames[i])
			}
		}
	}
	mc := windowChannelMetrics(arec, i1, i2)
	seq, zero := computeSeqAndZero(arec, m, i1, i2)
	W := rec.SampleRate / rec.LineFreq
	samples := i2 - i1
	out := &RegionResult{
		File: rec.Path, I1: i1, I2: i2,
		T1: arec.TimesMs[i1] - arec.TriggerOfsMs, T2: arec.TimesMs[i2-1] - arec.TriggerOfsMs,
		DurationMs: arec.TimesMs[i2-1] - arec.TimesMs[i1], Samples: samples,
		Cycles: float64(samples) / W, Valid: float64(samples) >= W*0.85,
		Channels: mc, Seq: seq, Zero: zero, Warnings: []string{},
	}
	if !out.Valid {
		out.Warnings = append(out.Warnings, fmt.Sprintf("选区仅 %.2f 个周波（不足 1 个周波），基波有效值、相位与谐波结果可能失真，有效值/峰值仍可信", out.Cycles))
	}
	if len(brokenNames) > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%s 相电压通道整份录波几乎无电压（疑似 PT 损坏/未接入），选区序分量与零序派生已忽略该相", strings.Join(brokenNames, "、")))
	}
	// 零序量显著性门限：零序电压/电流须至少达到同类型最大通道的 3%，否则视为噪声不给出零序功率方向
	if zero != nil {
		maxU, maxI := 0.0, 0.0
		for r, ch := range m {
			if ch < 0 || ch >= len(mc) {
				continue
			}
			switch r {
			case RoleUA, RoleUB, RoleUC, RoleU0:
				if mc[ch].FundRMS > maxU {
					maxU = mc[ch].FundRMS
				}
			case RoleIA, RoleIB, RoleIC, RoleI0:
				if mc[ch].FundRMS > maxI {
					maxI = mc[ch].FundRMS
				}
			}
		}
		if zero.U0 < 0.03*maxU || zero.I0 < 0.03*maxI || zero.S <= 1e-12 {
			zero = nil
			out.Zero = nil
		}
	}
	if zero != nil && zero.HasDerived && zero.Source == "measured" && zero.DU0 > 0 {
		if math.Abs(zero.DU0-zero.U0)/(zero.DU0+1e-9) > 0.25 && zero.U0 > 0.02*zero.DU0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("实测零序通道（U0=%s, I0=%s）与三相派生零序（U0=%s, I0=%s）差异较大：可能相电压/电流通道未接入、零序为单独加量或通道变比不同，零序功率方向以实测通道为准", fmtNum(zero.U0), fmtNum(zero.I0), fmtNum(zero.DU0), fmtNum(zero.DI0)))
		}
	}
	return out, nil
}

// sanitizeMapping 把不存在/越界的通道下标归一为 -1。
func sanitizeMapping(m Mapping, n int) Mapping {
	out := DefaultMapping()
	for _, r := range RoleNames {
		if v, ok := m[r]; ok && v >= 0 && v < n {
			out[r] = v
		}
	}
	return out
}
