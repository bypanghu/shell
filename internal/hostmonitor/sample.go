package hostmonitor

import "time"

// Unknown marks a float metric the host did not report, such as GPU
// temperature on a card without a sensor. Real values are never negative.
const Unknown = -1

// Sample is one snapshot of a Linux host, decoded from RemoteCommand output.
// Sections the host could not provide are left zero and listed in Warnings;
// the rest of the sample stays usable.
type Sample struct {
	Host     HostInfo
	CPU      CPU
	Memory   Memory
	Disks    []Disk
	GPUs     []GPU
	Load     Load
	Uptime   time.Duration // 0 when unknown
	Warnings []string
}

// HostInfo identifies the system.
type HostInfo struct {
	Name   string // kernel hostname
	Kernel string // kernel release, e.g. "6.8.0-45-generic"
	Arch   string // uname -m, e.g. "x86_64"
	OS     string // os-release PRETTY_NAME, e.g. "Ubuntu 22.04.4 LTS"; empty when unknown
}

// CPU holds the processor description and the aggregate /proc/stat counters.
type CPU struct {
	Model    string  // e.g. "Intel(R) Xeon(R) Gold 6248R CPU @ 3.00GHz"
	Logical  int     // logical CPUs
	Counters         // cumulative jiffies since boot
	IOWait   uint64  // part of Idle
	Percent  float64 // busy share since the previous sample; Unknown until Tracker.Apply has two samples
}

// Counters are cumulative CPU time in kernel jiffies. Total = Busy + Idle.
type Counters struct {
	Total uint64 // user+nice+system+irq+softirq+steal+idle+iowait
	Idle  uint64 // idle+iowait
	Busy  uint64 // user+nice+system+irq+softirq+steal
}

// Memory is RAM. Used follows modern Linux: Total-Available, where Available
// is MemAvailable. Kernels before 3.14 have no MemAvailable; there free plus
// caches stands in for it. A missing key is never read as zero: without
// MemTotal nothing is known, and when Available cannot be determined Used,
// Available and Percent are Unknown.
type Memory struct {
	Total                 uint64  // bytes; 0 when unknown
	Free, Buffers, Cached uint64  // bytes; 0 when the key is absent
	Available, Used       int64   // bytes; Unknown when they cannot be computed
	Percent               float64 // Used/Total*100, or Unknown
}

// Disk is one mounted filesystem. Pseudo filesystems (tmpfs, proc, ...) and
// /dev/loop* are not reported.
type Disk struct {
	Filesystem             string  // device or volume name, e.g. "/dev/sda2"
	Mount                  string  // mount point, may contain spaces
	Total, Used, Available uint64  // bytes
	Percent                float64 // Used/(Used+Available)*100
}

// GPU sources.
const (
	SourceNVIDIASMI = "nvidia-smi"
	SourceSysfs     = "sysfs"
)

// GPU is one graphics card. NVIDIA cards come from nvidia-smi; AMD, Intel and
// other cards come from /sys/class/drm, where only what the driver exposes is
// filled in.
type GPU struct {
	Vendor            string // "NVIDIA", "AMD", "Intel", or the PCI vendor id such as "0x1AF4"
	Model             string // nvidia-smi name; empty for sysfs GPUs
	Driver            string // kernel driver such as "amdgpu" or "i915"; empty for nvidia-smi
	Index             int
	Source            string  // SourceNVIDIASMI or SourceSysfs
	Util              float64 // percent of time busy; Unknown when not reported
	Temp              float64 // degrees Celsius; Unknown when not reported
	MemUsed, MemTotal int64   // bytes; Unknown when not reported
}

// Load is the 1, 5 and 15 minute load average.
type Load struct {
	Load1, Load5, Load15 float64
}
