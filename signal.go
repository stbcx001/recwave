package main

import (
	"math"
	"sort"
)

const (
	degPerRad = 180.0 / math.Pi
	radPerDeg = math.Pi / 180.0
)

// phasor 用 Full-cycle DFT 计算基波相量（幅值为峰值，相位为弧度）：
// X = (2/N) * Σ x[n] * e^{-jωn}，对 x[n]=A*cos(ωn+φ) 有 X = A*e^{jφ}。
func phasor(v []float64, fs, f float64) complex128 {
	n := len(v)
	if n == 0 {
		return 0
	}
	w := 2 * math.Pi * f / fs
	var re, im float64
	for i, x := range v {
		ang := w * float64(i)
		re += x * math.Cos(ang)
		im -= x * math.Sin(ang)
	}
	k := 2.0 / float64(n)
	return complex(re*k, im*k)
}

// harmonicPhasors 返回 1..maxH 次谐波相量（峰值）。
func harmonicPhasors(v []float64, fs, f0 float64, maxH int) []complex128 {
	out := make([]complex128, maxH+1)
	if len(v) == 0 {
		return out
	}
	for h := 1; h <= maxH; h++ {
		w := 2 * math.Pi * f0 * float64(h) / fs
		var re, im float64
		for i, x := range v {
			ang := w * float64(i)
			re += x * math.Cos(ang)
			im -= x * math.Sin(ang)
		}
		k := 2.0 / float64(len(v))
		out[h] = complex(re*k, im*k)
	}
	return out
}

func rms(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x * x
	}
	return math.Sqrt(s / float64(len(v)))
}

func meanVal(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func peakAbs(v []float64) float64 {
	m := 0.0
	for _, x := range v {
		if a := math.Abs(x); a > m {
			m = a
		}
	}
	return m
}

func minMax(v []float64) (float64, float64) {
	if len(v) == 0 {
		return 0, 0
	}
	lo, hi := v[0], v[0]
	for _, x := range v[1:] {
		if x < lo {
			lo = x
		}
		if x > hi {
			hi = x
		}
	}
	return lo, hi
}

// cabs 相量幅值（峰值）。
func cabs(z complex128) float64 { return math.Hypot(real(z), imag(z)) }

// cang 相量相角（度，(-180,180]）。
func cang(z complex128) float64 {
	if z == 0 {
		return 0
	}
	return math.Atan2(imag(z), real(z)) * degPerRad
}

// wrapDeg 将角度归一到 (-180, 180]。
func wrapDeg(d float64) float64 {
	d = math.Mod(d, 360)
	if d > 180 {
		d -= 360
	}
	if d <= -180 {
		d += 360
	}
	return d
}

// sortedCopy 返回排序后的副本。
func sortedCopy(v []float64) []float64 {
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c
}

// percentile 在已排序切片上取分位数 p∈[0,1]。
func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if p <= 0 {
		return sorted[0]
	}
	if p >= 1 {
		return sorted[n-1]
	}
	x := p * float64(n-1)
	i := int(math.Floor(x))
	j := i + 1
	if j >= n {
		return sorted[n-1]
	}
	t := x - float64(i)
	return sorted[i]*(1-t) + sorted[j]*t
}

func percentileOf(v []float64, p float64) float64 {
	return percentile(sortedCopy(v), p)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func roundTo(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

// cycleRMS 返回每个整周波窗口的有效值（窗口长 win、步长 hop）。
func cycleRMS(v []float64, win, hop int) []float64 {
	n := len(v)
	if win <= 0 || hop <= 0 || n < win {
		return nil
	}
	cnt := (n-win)/hop + 1
	out := make([]float64, cnt)
	// 滑动平方和
	var sum float64
	for i := 0; i < win; i++ {
		sum += v[i] * v[i]
	}
	out[0] = math.Sqrt(sum / float64(win))
	for k := 1; k < cnt; k++ {
		in := (k-1)*hop + win
		outIdx := (k - 1) * hop
		for j := 0; j < hop; j++ {
			sum += v[in+j]*v[in+j] - v[outIdx+j]*v[outIdx+j]
		}
		if sum < 0 {
			sum = 0
		}
		out[k] = math.Sqrt(sum / float64(win))
	}
	return out
}

// prefixSq 返回平方前缀和，pre[i]=Σ_{k<i} v[k]^2。
func prefixSq(v []float64) []float64 {
	pre := make([]float64, len(v)+1)
	for i, x := range v {
		pre[i+1] = pre[i] + x*x
	}
	return pre
}

// rangeRMS 用平方前缀和计算 [a,b) 的均方根。
func rangeRMS(pre []float64, a, b int) float64 {
	if a < 0 {
		a = 0
	}
	if b > len(pre)-1 {
		b = len(pre) - 1
	}
	if b <= a {
		return 0
	}
	v := (pre[b] - pre[a]) / float64(b-a)
	if v < 0 {
		v = 0
	}
	return math.Sqrt(v)
}
