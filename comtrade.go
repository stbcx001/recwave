package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// AnalogChannel 模拟量通道定义（COMTRADE cfg 中的一行）。
type AnalogChannel struct {
	Index     int     `json:"index"`
	Name      string  `json:"name"`
	Phase     string  `json:"phase"`
	CCBM      string  `json:"ccbm"`
	Unit      string  `json:"unit"`
	A         float64 `json:"a"`
	B         float64 `json:"b"`
	Skew      float64 `json:"skew"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	Primary   float64 `json:"primary"`
	Secondary float64 `json:"secondary"`
	PS        string  `json:"ps"` // P/p=一次值, S/s=二次值
}

// DigitalChannel 开关量通道定义。
type DigitalChannel struct {
	Index       int    `json:"index"`
	Name        string `json:"name"`
	Phase       string `json:"phase"`
	CCBM        string `json:"ccbm"`
	NormalState int    `json:"normalState"`
}

// Record 是一份已解析完成的录波记录。
type Record struct {
	ID          string           `json:"id"`
	Path        string           `json:"path"`
	Name        string           `json:"name"` // 不含扩展名的文件名
	Station     string           `json:"station"`
	Device      string           `json:"device"`
	RevYear     int              `json:"revYear"`
	Analog      []AnalogChannel  `json:"analog"`
	Digital     []DigitalChannel `json:"digital"`
	LineFreq    float64          `json:"lineFreq"`
	SampleRate  float64          `json:"sampleRate"`
	SampleCount int              `json:"sampleCount"`
	TimeMult    float64          `json:"timeMult"`
	FileType    string           `json:"fileType"`
	StartRaw    string           `json:"startRaw"`
	TriggerRaw  string           `json:"triggerRaw"`
	StartTime   string           `json:"startTime"`   // ISO 文本
	TriggerTime string           `json:"triggerTime"` // ISO 文本
	StartMs     float64          `json:"startMs"`     // Unix 毫秒（用于显示绝对时刻）
	TriggerMs   float64          `json:"triggerMs"`
	// TimesMs 为各采样点相对“录波起点”的时间（ms）。
	TimesMs []float64 `json:"timesMs"`
	// TriggerOfsMs 为触发时刻相对录波起点的时间（ms），即横轴 t=0 的位置。
	TriggerOfsMs float64 `json:"triggerOfsMs"`
	DurationMs   float64 `json:"durationMs"`
	// AnalogData[ch][i] 为物理量值（a*raw+b）。
	AnalogData [][]float64 `json:"analogData"`
	// DigitalData[ch][i] 为 0/1。
	DigitalData [][]int `json:"digitalData"`
	// DigitalEvents 记录开关量变位事件。
	DigitalEvents []DigitalEvent `json:"digitalEvents"`
	Warnings      []string       `json:"warnings"`
}

// DigitalEvent 开关量变位。
type DigitalEvent struct {
	Channel int     `json:"channel"`
	Name    string  `json:"name"`
	Sample  int     `json:"sample"`
	TimeMs  float64 `json:"timeMs"` // 相对触发时刻
	State   int     `json:"state"`
}

func decodeText(raw []byte) string {
	raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
	if utf8.Valid(raw) {
		return string(raw)
	}
	if s, err := simplifiedchinese.GB18030.NewDecoder().Bytes(raw); err == nil {
		return string(s)
	}
	return string(raw)
}

func splitCSV(line string) []string {
	parts := strings.Split(line, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func parseFloatDefault(s string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return def
	}
	return v
}

// parseCfgTime 解析 "dd/mm/yyyy,hh:mm:ss.ssssss" 格式的时间。
func parseCfgTime(datePart, timePart string) (time.Time, error) {
	datePart = strings.TrimSpace(datePart)
	timePart = strings.TrimSpace(timePart)
	layouts := []string{
		"2/1/2006,15:04:05.999999999",
		"02/01/2006,15:04:05.999999999",
		"2/1/2006,15:04:05",
	}
	s := datePart + "," + timePart
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法识别时间: %s %s", datePart, timePart)
}

// LoadRecord 读取并解析 COMTRADE 录波（.cfg + .dat/.bin）。
func LoadRecord(cfgPath string) (*Record, error) {
	cfgPath = filepath.Clean(cfgPath)
	base := strings.TrimSuffix(cfgPath, filepath.Ext(cfgPath))
	cfgRaw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}
	txt := decodeText(cfgRaw)
	lines := strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n")

	rec := &Record{Path: cfgPath, Name: filepath.Base(base), TimeMult: 1}
	idx := 0
	next := func() (string, bool) {
		for idx < len(lines) {
			l := strings.TrimSpace(lines[idx])
			idx++
			if l != "" {
				return l, true
			}
		}
		return "", false
	}
	line, ok := next()
	if !ok {
		return nil, fmt.Errorf("配置文件为空")
	}
	// 第一行：站名,装置标识,版本号
	head := splitCSV(line)
	if len(head) > 0 {
		rec.Station = head[0]
	}
	if len(head) > 1 {
		rec.Device = head[1]
	}
	if len(head) > 2 {
		rec.RevYear, _ = strconv.Atoi(head[2])
	}
	if rec.RevYear == 0 {
		rec.RevYear = 1999
	}

	// 第二行：通道总数,模拟量数A,开关量数D
	line, ok = next()
	if !ok {
		return nil, fmt.Errorf("缺少通道数量行")
	}
	tot := splitCSV(line)
	if len(tot) < 3 {
		return nil, fmt.Errorf("通道数量行格式错误: %q", line)
	}
	nAnalog, err := strconv.Atoi(strings.TrimRight(strings.TrimSpace(tot[1]), "Aa"))
	if err != nil {
		return nil, fmt.Errorf("模拟量通道数无法解析: %q", tot[1])
	}
	nDigital, err := strconv.Atoi(strings.TrimRight(strings.TrimSpace(tot[2]), "Dd"))
	if err != nil {
		return nil, fmt.Errorf("开关量通道数无法解析: %q", tot[2])
	}
	if nAnalog <= 0 || nAnalog > 512 || nDigital < 0 || nDigital > 1024 {
		return nil, fmt.Errorf("通道数量不合理: 模拟量=%d 开关量=%d", nAnalog, nDigital)
	}

	rec.Analog = make([]AnalogChannel, 0, nAnalog)
	for i := 0; i < nAnalog; i++ {
		l, ok := next()
		if !ok {
			return nil, fmt.Errorf("模拟量通道定义不完整（需要 %d 行）", nAnalog)
		}
		f := splitCSV(l)
		ch := AnalogChannel{
			Index: i, Name: fmt.Sprintf("CH%d", i+1), Unit: "",
			A: 1, B: 0, Min: -32768, Max: 32767, Primary: 1, Secondary: 1, PS: "P",
		}
		get := func(k int) string {
			if k < len(f) {
				return f[k]
			}
			return ""
		}
		ch.Name = get(1)
		if ch.Name == "" {
			ch.Name = fmt.Sprintf("CH%d", i+1)
		}
		ch.Phase = get(2)
		ch.CCBM = get(3)
		ch.Unit = get(4)
		ch.A = parseFloatDefault(get(5), 1)
		ch.B = parseFloatDefault(get(6), 0)
		ch.Skew = parseFloatDefault(get(7), 0)
		ch.Min = parseFloatDefault(get(8), -32768)
		ch.Max = parseFloatDefault(get(9), 32767)
		ch.Primary = parseFloatDefault(get(10), 1)
		ch.Secondary = parseFloatDefault(get(11), 1)
		ch.PS = strings.ToUpper(get(12))
		if ch.PS == "" {
			ch.PS = "P"
		}
		rec.Analog = append(rec.Analog, ch)
	}

	rec.Digital = make([]DigitalChannel, 0, nDigital)
	for i := 0; i < nDigital; i++ {
		l, ok := next()
		if !ok {
			return nil, fmt.Errorf("开关量通道定义不完整（需要 %d 行）", nDigital)
		}
		f := splitCSV(l)
		get := func(k int) string {
			if k < len(f) {
				return f[k]
			}
			return ""
		}
		d := DigitalChannel{Index: i, Name: get(1), Phase: get(2), CCBM: get(3)}
		if d.Name == "" {
			d.Name = fmt.Sprintf("D%d", i+1)
		}
		d.NormalState, _ = strconv.Atoi(get(4))
		rec.Digital = append(rec.Digital, d)
	}

	// 额定频率
	line, ok = next()
	if !ok {
		return nil, fmt.Errorf("缺少额定频率行")
	}
	rec.LineFreq = parseFloatDefault(splitCSV(line)[0], 50)
	if rec.LineFreq <= 0 {
		rec.LineFreq = 50
	}

	// 采样率数量
	line, ok = next()
	if !ok {
		return nil, fmt.Errorf("缺少采样率段数行")
	}
	nRates, err := strconv.Atoi(splitCSV(line)[0])
	if err != nil || nRates <= 0 {
		return nil, fmt.Errorf("采样率段数无法解析: %q", line)
	}
	var endSamples []int
	rec.SampleRate = 0
	for i := 0; i < nRates; i++ {
		l, ok := next()
		if !ok {
			return nil, fmt.Errorf("采样率定义不完整")
		}
		f := splitCSV(l)
		rate := parseFloatDefault(f[0], 0)
		end := 0
		if len(f) > 1 {
			end, _ = strconv.Atoi(f[1])
		}
		if i == 0 {
			rec.SampleRate = rate
		}
		endSamples = append(endSamples, end)
	}
	rec.SampleCount = 0
	if len(endSamples) > 0 {
		rec.SampleCount = endSamples[len(endSamples)-1]
	}
	if rec.SampleRate <= 0 {
		return nil, fmt.Errorf("采样率为 0，无法解析")
	}

	// 起始与触发时间
	line, ok = next()
	if !ok {
		return nil, fmt.Errorf("缺少起始时间行")
	}
	startFields := splitCSV(line)
	line, ok = next()
	if !ok {
		return nil, fmt.Errorf("缺少触发时间行")
	}
	trigFields := splitCSV(line)
	rec.StartRaw = strings.Join(startFields, ",")
	rec.TriggerRaw = strings.Join(trigFields, ",")
	var tStart, tTrig time.Time
	if len(startFields) >= 2 {
		tStart, _ = parseCfgTime(startFields[0], startFields[1])
	}
	if len(trigFields) >= 2 {
		tTrig, _ = parseCfgTime(trigFields[0], trigFields[1])
	}
	rec.StartTime = tStart.Format("2006-01-02 15:04:05.000")
	rec.TriggerTime = tTrig.Format("2006-01-02 15:04:05.000")
	rec.StartMs = float64(tStart.UnixMilli())
	rec.TriggerMs = float64(tTrig.UnixMilli())
	rec.TriggerOfsMs = float64(tTrig.Sub(tStart).Microseconds()) / 1000.0

	// 文件类型
	line, ok = next()
	if ok {
		rec.FileType = strings.ToLower(strings.TrimSpace(line))
	} else {
		rec.FileType = "binary"
	}
	if line2, ok := next(); ok {
		rec.TimeMult = parseFloatDefault(line2, 1)
		if rec.TimeMult <= 0 {
			rec.TimeMult = 1
		}
	}
	binaryMode := strings.HasPrefix(rec.FileType, "bin")

	// 找数据文件
	datPath := ""
	exts := []string{".dat", ".DAT", ".bin", ".BIN"}
	if binaryMode {
		exts = []string{".dat", ".DAT", ".bin", ".BIN"}
	} else {
		exts = []string{".dat", ".DAT", ".bin", ".BIN"}
	}
	for _, e := range exts {
		p := base + e
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			datPath = p
			break
		}
	}
	if datPath == "" {
		return nil, fmt.Errorf("找不到数据文件 %s.dat / %s.bin", filepath.Base(base), filepath.Base(base))
	}
	datRaw, err := os.ReadFile(datPath)
	if err != nil {
		return nil, fmt.Errorf("读取数据文件失败: %w", err)
	}

	if binaryMode {
		if err := parseBinary(rec, datRaw); err != nil {
			return nil, err
		}
	} else {
		if err := parseASCII(rec, string(datRaw)); err != nil {
			return nil, err
		}
	}

	// 时间为空或越界时做容错处理
	dur := rec.DurationMs
	if rec.TriggerOfsMs < 0 || rec.TriggerOfsMs > dur+1 {
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("触发时刻(%.3fms)超出录波范围(0~%.3fms)，横轴按录波起点对齐", rec.TriggerOfsMs, dur))
		rec.TriggerOfsMs = 0
	}
	buildDigitalEvents(rec)
	return rec, nil
}

func parseBinary(rec *Record, raw []byte) error {
	na, nd := len(rec.Analog), len(rec.Digital)
	dBytes := 2 * ((nd + 15) / 16) // 每 16 路开关量占 2 字节
	rs := 8 + 2*na + dBytes
	n := 0
	recSize := rs
	crlf := false
	if rs > 0 && len(raw)%rs == 0 {
		n = len(raw) / rs
	} else if len(raw)%(rs+2) == 0 {
		// 容错：部分装置在每条记录末尾附加 CRLF
		n = len(raw) / (rs + 2)
		recSize = rs + 2
		crlf = true
	} else {
		n = len(raw) / rs
	}
	if n <= 0 {
		return fmt.Errorf("数据文件长度(%d)与记录长度(%d)不匹配", len(raw), rs)
	}
	if rec.SampleCount > 0 && n != rec.SampleCount {
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("cfg 声明采样点数 %d，数据文件实际 %d 点，以数据文件为准", rec.SampleCount, n))
		rec.SampleCount = n
	}
	rec.SampleCount = n
	rec.AnalogData = make([][]float64, na)
	for j := range rec.AnalogData {
		rec.AnalogData[j] = make([]float64, n)
	}
	rec.TimesMs = make([]float64, n)
	if nd > 0 {
		rec.DigitalData = make([][]int, nd)
		for j := range rec.DigitalData {
			rec.DigitalData[j] = make([]int, n)
		}
	}

	order := binary.ByteOrder(binary.LittleEndian)
	validTS := true
	for k := 0; k < n; k++ {
		off := k * recSize
		if off+rs > len(raw) {
			break
		}
		ts := order.Uint32(raw[off+4 : off+8])
		rec.TimesMs[k] = float64(ts) / 1000.0
		if k > 0 && rec.TimesMs[k] < rec.TimesMs[k-1] {
			validTS = false
		}
		for j := 0; j < na; j++ {
			rv := int16(order.Uint16(raw[off+8+2*j : off+10+2*j]))
			rec.AnalogData[j][k] = float64(rv)*rec.Analog[j].A + rec.Analog[j].B
		}
		for j := 0; j < nd; j++ {
			byteIdx := j / 8
			bit := uint(j % 8)
			b := raw[off+8+2*na+byteIdx]
			if b&(1<<bit) != 0 {
				rec.DigitalData[j][k] = 1
			}
		}
	}
	_ = crlf
	// 若数据中时间戳全为 0 或非单调，则按采样率生成时标
	if !validTS || rec.TimesMs[n-1] <= 0 {
		for k := 0; k < n; k++ {
			rec.TimesMs[k] = float64(k) / rec.SampleRate * 1000.0
		}
	}
	rec.DurationMs = rec.TimesMs[n-1]
	return nil
}

func parseASCII(rec *Record, raw string) error {
	na, nd := len(rec.Analog), len(rec.Digital)
	var rows [][]string
	for _, l := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		rows = append(rows, splitCSV(l))
	}
	n := len(rows)
	if n == 0 {
		return fmt.Errorf("ASCII 数据文件为空")
	}
	rec.SampleCount = n
	rec.AnalogData = make([][]float64, na)
	for j := range rec.AnalogData {
		rec.AnalogData[j] = make([]float64, n)
	}
	rec.TimesMs = make([]float64, n)
	if nd > 0 {
		rec.DigitalData = make([][]int, nd)
		for j := range rec.DigitalData {
			rec.DigitalData[j] = make([]int, n)
		}
	}
	for k, f := range rows {
		if len(f) > 1 {
			rec.TimesMs[k] = parseFloatDefault(f[1], 0) / 1000.0
		}
		for j := 0; j < na; j++ {
			rv := parseFloatDefaultAt(f, 2+j, 0)
			rec.AnalogData[j][k] = rv*rec.Analog[j].A + rec.Analog[j].B
		}
		for j := 0; j < nd; j++ {
			v := parseFloatDefaultAt(f, 2+na+j, 0)
			if v != 0 {
				rec.DigitalData[j][k] = 1
			}
		}
	}
	if rec.TimesMs[n-1] <= 0 {
		for k := 0; k < n; k++ {
			rec.TimesMs[k] = float64(k) / rec.SampleRate * 1000.0
		}
	}
	rec.DurationMs = rec.TimesMs[n-1]
	return nil
}

func parseFloatDefaultAt(f []string, i int, def float64) float64 {
	if i < 0 || i >= len(f) {
		return def
	}
	return parseFloatDefault(f[i], def)
}

func buildDigitalEvents(rec *Record) {
	rec.DigitalEvents = []DigitalEvent{}
	if rec.DigitalData == nil {
		return
	}
	n := rec.SampleCount
	for ch := range rec.DigitalData {
		prev := 0
		for k := 0; k < n; k++ {
			v := rec.DigitalData[ch][k]
			if k == 0 {
				prev = v
				if v == 1 && len(rec.DigitalEvents) < 4000 {
					rec.DigitalEvents = append(rec.DigitalEvents, DigitalEvent{Channel: ch, Name: rec.Digital[ch].Name, Sample: 0, TimeMs: rec.TimesMs[0] - rec.TriggerOfsMs, State: 1})
				}
				continue
			}
			if v != prev {
				if len(rec.DigitalEvents) >= 4000 {
					rec.Warnings = append(rec.Warnings, "开关量变位次数过多，事件列表已截断")
					return
				}
				rec.DigitalEvents = append(rec.DigitalEvents, DigitalEvent{Channel: ch, Name: rec.Digital[ch].Name, Sample: k, TimeMs: rec.TimesMs[k] - rec.TriggerOfsMs, State: int(v)})
				prev = v
			}
		}
	}
}

// ChannelRole 通道在分析中的角色。
type ChannelRole string

const (
	RoleUA ChannelRole = "ua"
	RoleUB ChannelRole = "ub"
	RoleUC ChannelRole = "uc"
	RoleIA ChannelRole = "ia"
	RoleIB ChannelRole = "ib"
	RoleIC ChannelRole = "ic"
	RoleU0 ChannelRole = "u0"
	RoleI0 ChannelRole = "i0"
)

// RoleNames 全部角色，按固定顺序。
var RoleNames = []ChannelRole{RoleUA, RoleUB, RoleUC, RoleIA, RoleIB, RoleIC, RoleU0, RoleI0}

// RoleLabels 角色中文名。
var RoleLabels = map[ChannelRole]string{
	RoleUA: "A相电压", RoleUB: "B相电压", RoleUC: "C相电压",
	RoleIA: "A相电流", RoleIB: "B相电流", RoleIC: "C相电流",
	RoleU0: "零序电压", RoleI0: "零序电流",
}

// Mapping 角色到模拟通道下标的映射，-1 表示未指定。
type Mapping map[ChannelRole]int

// DefaultMapping 返回全部未指定的映射。
func DefaultMapping() Mapping {
	m := Mapping{}
	for _, r := range RoleNames {
		m[r] = -1
	}
	return m
}

func isVoltageUnit(u string) bool {
	u = strings.ToUpper(strings.TrimSpace(u))
	return strings.HasPrefix(u, "V") || strings.HasPrefix(u, "KV") || u == "千伏" || strings.HasPrefix(u, "MV")
}

func isCurrentUnit(u string) bool {
	u = strings.ToUpper(strings.TrimSpace(u))
	return u == "A" || u == "KA" || strings.HasPrefix(u, "AMP") || u == "安"
}

// DetectMapping 依据通道名与单位自动识别三相电压/电流及零序通道。
func DetectMapping(rec *Record) Mapping {
	m := DefaultMapping()
	// 先按名称精确识别
	for j, ch := range rec.Analog {
		name := strings.ToUpper(strings.TrimSpace(ch.Name))
		unitV := isVoltageUnit(ch.Unit)
		unitI := isCurrentUnit(ch.Unit)
		if !unitV && !unitI {
			// 根据名称首字母推断
			if strings.HasPrefix(name, "U") || strings.HasPrefix(name, "V") {
				unitV = true
			} else if strings.HasPrefix(name, "I") {
				unitI = true
			}
		}
		if !unitV && !unitI {
			continue
		}
		// 去掉空格、下划线、数字
		core := strings.NewReplacer(" ", "", "_", "", "-", "", "1", "", "2", "", "3", "", "4", "").Replace(name)
		isZero := strings.ContainsAny(core, "Z0") || strings.Contains(ch.Name, "零") ||
			strings.HasPrefix(core, "3U") || strings.HasPrefix(core, "3I") || core == "UN" || core == "IN"
		if isZero && !strings.Contains(core, "A") && !strings.Contains(core, "B") && !strings.Contains(core, "C") {
			if unitV {
				setRoleIfFree(m, RoleU0, j)
			} else if unitI {
				setRoleIfFree(m, RoleI0, j)
			}
			continue
		}
		// 相别：取核心字符串中出现的相字母；若同时出现两个不同相字母（如 UAB）则跳过
		phases := map[rune]bool{}
		for _, r := range core {
			if r == 'A' || r == 'B' || r == 'C' {
				phases[r] = true
			}
		}
		// 名称就是单字母 A/B/C 的情况（少见）
		if len(phases) != 1 {
			if len(core) == 1 && (core == "A" || core == "B" || core == "C") {
				phases[rune(core[0])] = true
			} else {
				continue
			}
		}
		var role ChannelRole
		for r := range phases {
			switch r {
			case 'A':
				if unitV {
					role = RoleUA
				} else {
					role = RoleIA
				}
			case 'B':
				if unitV {
					role = RoleUB
				} else {
					role = RoleIB
				}
			case 'C':
				if unitV {
					role = RoleUC
				} else {
					role = RoleIC
				}
			}
		}
		if role != "" {
			setRoleIfFree(m, role, j)
		}
	}

	// 没有识别到三相电压组时，按单位/顺序回退推断（仅当恰好存在相关通道）
	countRole := func(roles ...ChannelRole) int {
		c := 0
		for _, r := range roles {
			if m[r] >= 0 {
				c++
			}
		}
		return c
	}
	if countRole(RoleUA, RoleUB, RoleUC) == 0 && countRole(RoleU0) == 0 {
		// 回退：没有任何电压通道被识别，暂不猜测
	}
	return m
}

func setRoleIfFree(m Mapping, role ChannelRole, ch int) {
	if m[role] < 0 {
		m[role] = ch
	}
}
