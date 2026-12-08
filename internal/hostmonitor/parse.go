package hostmonitor

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Errors returned by Parse. Callers match them with errors.Is.
var (
	ErrNotLinux   = errors.New("远程主机不是 Linux")
	ErrNotProbe   = errors.New("输出不是主机监控探针的结果")
	ErrIncomplete = errors.New("主机监控输出不完整")
	ErrTooLarge   = errors.New("主机监控输出超过大小上限")
)

const (
	header    = "HOSTMON 1"
	errHeader = "HOSTMON-ERR"
	footer    = "END"
	maxOutput = 256 << 10
	mb        = 1024 * 1024

	// Caps applied by the parser on its own, so a hostile or broken host
	// cannot turn 256 KiB of output into thousands of UI rows.
	maxDisks    = 128
	maxGPUs     = 48
	maxWarnings = 20
	maxText     = 256
)

// memKeys are the /proc/meminfo keys computeMemory understands.
var memKeys = map[string]bool{"MemTotal": true, "MemFree": true, "MemAvailable": true, "Buffers": true, "Cached": true}

// remoteWarnings turns the probe's own warn tokens into text for the user.
var remoteWarnings = map[string]string{
	"stat unavailable":    "无法读取 /proc/stat",
	"meminfo unavailable": "无法读取 /proc/meminfo",
	"df unavailable":      "主机缺少 df 命令",
	"df failed":           "磁盘用量查询失败",
	"df timed out":        "磁盘用量查询超时",
}

var gpuVendors = map[string]string{"0x10de": "NVIDIA", "0x1002": "AMD", "0x8086": "Intel"}

// Parse decodes one run of RemoteCommand. It reads at most 256 KiB and ignores
// anything printed before the probe's header, such as a login banner.
func Parse(r io.Reader) (Sample, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxOutput+1))
	if err != nil {
		return Sample{}, err
	}
	if len(data) > maxOutput {
		return Sample{}, ErrTooLarge
	}
	return ParseString(string(data))
}

// ParseString decodes RemoteCommand output held in memory. The output comes
// over SSH and is treated as untrusted: free text is clipped and the number
// of disks, GPUs and warnings is capped regardless of what the script sent.
func ParseString(out string) (Sample, error) {
	var (
		s              Sample
		mem            = map[string]uint64{}
		gpus           []GPU
		filesystem     string
		haveFilesystem bool
		started, ended bool
		firstLine      string
		capped         [2]bool // whether the disk and GPU cap warnings were emitted
	)
	// A fresh sample never claims 0% CPU; only Tracker.Apply knows the delta.
	s.CPU.Percent = Unknown
	bad := func(key string) { s.warnf("无法解析探针的 %s 记录", key) }
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		if !started {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, errHeader) {
				return Sample{}, probeError(strings.TrimSpace(strings.TrimPrefix(line, errHeader)))
			}
			if line != header {
				if firstLine == "" && line != "" {
					firstLine = clip(line, 80)
				}
				continue
			}
			started = true
			continue
		}
		if line == footer {
			ended = true
			break
		}
		key, rest, _ := strings.Cut(line, " ")
		switch key {
		case "host":
			s.Host.Name = clip(rest, maxText)
		case "kernel":
			s.Host.Kernel = clip(rest, maxText)
		case "arch":
			s.Host.Arch = clip(rest, maxText)
		case "os":
			s.Host.OS = clip(rest, maxText)
		case "cpu":
			parseCPUDesc(&s, rest, bad)
		case "load":
			if v, ok := parseFloats(rest, 3); !ok {
				bad(key)
			} else {
				s.Load = Load{v[0], v[1], v[2]}
			}
		case "uptime":
			if v, ok := parseFloats(rest, 1); !ok || v[0] < 0 {
				bad(key)
			} else {
				s.Uptime = time.Duration(v[0] * float64(time.Second)).Round(time.Second)
			}
		case "stat":
			parseStat(&s, rest, bad)
		case "mem":
			name, value, _ := strings.Cut(rest, " ")
			kb, ok := parseUint(value)
			if !ok || !memKeys[name] {
				bad(key)
			} else {
				mem[name] = kb << 10
			}
		case "df":
			filesystem, haveFilesystem = clip(rest, maxText), true
		case "dfv":
			d, ok := parseDisk(rest, filesystem, haveFilesystem)
			haveFilesystem = false
			// Snap image loop devices and empty filesystems are not shown.
			keep := ok && d.Total > 0 && !strings.HasPrefix(d.Filesystem, "/dev/loop")
			switch {
			case !ok:
				bad(key)
			case !keep:
			case len(s.Disks) < maxDisks:
				s.Disks = append(s.Disks, d)
			case !capped[0]:
				capped[0] = true
				s.warnf("磁盘条目超过 %d 个，已截断", maxDisks)
			}
		case "nv", "drm":
			g, ok := GPU{}, false
			if key == "nv" {
				g, ok = parseNVIDIA(rest)
			} else {
				g, ok = parseSysfsGPU(rest)
			}
			switch {
			case !ok:
				bad(key)
			case len(gpus) < maxGPUs:
				g.Model, g.Driver, g.Vendor = clip(g.Model, maxText), clip(g.Driver, maxText), clip(g.Vendor, maxText)
				gpus = append(gpus, g)
			case !capped[1]:
				capped[1] = true
				s.warnf("GPU 条目超过 %d 个，已截断", maxGPUs)
			}
		case "warn":
			text, known := remoteWarnings[rest]
			if !known {
				text = "探针报告：" + clip(rest, 120)
			}
			s.addWarning(text)
		}
	}
	if !started {
		if firstLine == "" {
			return Sample{}, ErrNotProbe
		}
		return Sample{}, fmt.Errorf("%w：%q", ErrNotProbe, firstLine)
	}
	if !ended {
		if s.CPU.Total == 0 && mem["MemTotal"] == 0 {
			return Sample{}, ErrIncomplete
		}
		s.warnf("输出在结束标记前中断")
	}
	if s.CPU.Total == 0 {
		s.warnf("未获取到 CPU 计数")
	}
	if mem["MemTotal"] == 0 {
		s.warnf("未获取到内存信息")
	}
	s.Memory = computeMemory(mem)
	s.GPUs = dedupeGPUs(gpus)
	return s, nil
}

func probeError(reason string) error {
	if os, ok := strings.CutPrefix(reason, "not-linux"); ok {
		if os = strings.TrimSpace(os); os != "" {
			return fmt.Errorf("%w（%s）", ErrNotLinux, os)
		}
		return ErrNotLinux
	}
	return fmt.Errorf("%w：探针报告 %s", ErrNotProbe, clip(reason, 120))
}

func (s *Sample) warnf(format string, args ...any) {
	s.addWarning(fmt.Sprintf(format, args...))
}

func (s *Sample) addWarning(text string) {
	if len(s.Warnings) < maxWarnings {
		s.Warnings = append(s.Warnings, text)
	}
}

// clip shortens free text to n bytes without leaving a partial UTF-8 rune.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[:n]
	i := len(cut) - 1
	for i >= 0 && !utf8.RuneStart(cut[i]) {
		i--
	}
	if i < 0 {
		return ""
	}
	var size int
	switch {
	case cut[i] < 0x80:
		size = 1
	case cut[i] < 0xE0:
		size = 2
	case cut[i] < 0xF0:
		size = 3
	default:
		size = 4
	}
	if i+size > len(cut) {
		cut = cut[:i]
	}
	return cut
}

// parseCPUDesc reads "logical model..."; the model is "-" when unknown.
func parseCPUDesc(s *Sample, rest string, bad func(string)) {
	logical, model, _ := strings.Cut(rest, " ")
	n, ok := parseUint(logical)
	if !ok {
		bad("cpu")
		return
	}
	s.CPU.Logical = int(n)
	if model != "-" {
		s.CPU.Model = clip(model, maxText)
	}
}

// parseStat reads "cpu user nice system idle [iowait [irq [softirq [steal]]]]".
// guest and guest_nice are left out because the kernel already counts them in
// user and nice.
func parseStat(s *Sample, rest string, bad func(string)) {
	name, numbers, _ := strings.Cut(rest, " ")
	f := strings.Fields(numbers)
	if name != "cpu" || len(f) < 4 {
		bad("stat")
		return
	}
	var v [8]uint64
	for i, x := range f[:min(len(f), len(v))] {
		n, ok := parseUint(x)
		if !ok {
			bad("stat")
			return
		}
		v[i] = n
	}
	busy := v[0] + v[1] + v[2] + v[5] + v[6] + v[7]
	idle := v[3] + v[4]
	s.CPU.Counters = Counters{Total: busy + idle, Busy: busy, Idle: idle}
	s.CPU.IOWait = v[4]
}

// computeMemory prefers Total-MemAvailable. Kernels before 3.14 have no
// MemAvailable; there free plus caches stands in for it. A key the file does
// not contain is never read as zero: without MemTotal nothing is known, and
// without a way to estimate Available neither Used nor Percent are known.
func computeMemory(m map[string]uint64) Memory {
	mem := Memory{Total: m["MemTotal"], Free: m["MemFree"], Buffers: m["Buffers"], Cached: m["Cached"], Available: Unknown, Used: Unknown, Percent: Unknown}
	if mem.Total == 0 {
		return mem
	}
	if v, ok := m["MemAvailable"]; ok {
		mem.Available = int64(v)
	} else if v, ok := m["MemFree"]; ok {
		mem.Available = int64(v + mem.Buffers + mem.Cached)
	} else {
		return mem
	}
	if mem.Used = int64(mem.Total) - mem.Available; mem.Used < 0 {
		mem.Used = 0
	}
	mem.Percent = float64(mem.Used) / float64(mem.Total) * 100
	return mem
}

// parseDisk reads "blocks used available mount..." in 1K blocks.
func parseDisk(rest, filesystem string, haveFilesystem bool) (Disk, bool) {
	if !haveFilesystem {
		return Disk{}, false
	}
	f := strings.SplitN(rest, " ", 4)
	if len(f) != 4 || f[3] == "" {
		return Disk{}, false
	}
	var n [3]uint64
	for i := range n {
		v, ok := parseUint(f[i])
		if !ok {
			return Disk{}, false
		}
		n[i] = v
	}
	d := Disk{Filesystem: filesystem, Mount: clip(f[3], maxText), Total: n[0] << 10, Used: n[1] << 10, Available: n[2] << 10}
	if used := n[1] + n[2]; used > 0 {
		d.Percent = float64(n[1]) / float64(used) * 100
	}
	return d, true
}

// parseNVIDIA reads "index util memUsedMiB memTotalMiB temp name...". A "-" is
// a value the card does not report.
func parseNVIDIA(rest string) (GPU, bool) {
	f := strings.SplitN(rest, " ", 6)
	if len(f) != 6 {
		return GPU{}, false
	}
	index, okIndex := parseUint(f[0])
	util, okUtil := optFloat(f[1])
	used, okUsed := optInt(f[2])
	total, okTotal := optInt(f[3])
	temp, okTemp := optFloat(f[4])
	if !okIndex || !okUtil || !okUsed || !okTotal || !okTemp {
		return GPU{}, false
	}
	// nvidia-smi reports MiB; Unknown stays Unknown rather than becoming a size.
	if used != Unknown {
		used *= mb
	}
	if total != Unknown {
		total *= mb
	}
	return GPU{Vendor: "NVIDIA", Model: f[5], Index: int(index), Source: SourceNVIDIASMI,
		Util: util, MemUsed: used, MemTotal: total, Temp: temp}, true
}

// parseSysfsGPU reads "card vendor driver busy vramUsed vramTotal temp".
// VRAM is in bytes and the temperature in millidegrees Celsius.
func parseSysfsGPU(rest string) (GPU, bool) {
	f := strings.SplitN(rest, " ", 7)
	if len(f) != 7 || f[0] == "card" {
		return GPU{}, false
	}
	index, okIndex := parseUint(strings.TrimPrefix(f[0], "card"))
	busy, okBusy := optFloat(f[3])
	used, okUsed := optInt(f[4])
	total, okTotal := optInt(f[5])
	temp, okTemp := optFloat(f[6])
	if !okIndex || !okBusy || !okUsed || !okTotal || !okTemp {
		return GPU{}, false
	}
	g := GPU{Vendor: f[1], Index: int(index), Source: SourceSysfs, Util: busy, Temp: Unknown, MemUsed: used, MemTotal: total}
	if name, ok := gpuVendors[strings.ToLower(f[1])]; ok {
		g.Vendor = name
	}
	if f[2] != "-" {
		g.Driver = f[2]
	}
	if temp != Unknown {
		g.Temp = temp / 1000
	}
	return g, true
}

// dedupeGPUs drops NVIDIA cards found through sysfs when nvidia-smi answered,
// because those are the same cards with less detail.
func dedupeGPUs(gpus []GPU) []GPU {
	seen := false
	for _, g := range gpus {
		if g.Source == SourceNVIDIASMI {
			seen = true
			break
		}
	}
	if !seen {
		return gpus
	}
	kept := gpus[:0]
	for _, g := range gpus {
		if g.Source != SourceSysfs || g.Vendor != "NVIDIA" {
			kept = append(kept, g)
		}
	}
	return kept
}

func parseUint(s string) (uint64, bool) {
	v, err := strconv.ParseUint(s, 10, 64)
	return v, err == nil
}

// optInt and optFloat accept "-" for a value the host did not report.
func optInt(s string) (int64, bool) {
	if s == "-" {
		return Unknown, true
	}
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil
}

func optFloat(s string) (float64, bool) {
	if s == "-" {
		return Unknown, true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// parseFloats parses exactly n space-separated numbers.
func parseFloats(s string, n int) ([]float64, bool) {
	f := strings.Fields(s)
	if len(f) != n {
		return nil, false
	}
	v := make([]float64, n)
	for i, x := range f {
		p, err := strconv.ParseFloat(x, 64)
		if err != nil || math.IsNaN(p) || math.IsInf(p, 0) {
			return nil, false
		}
		v[i] = p
	}
	return v, true
}
