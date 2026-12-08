package hostmonitor

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// runProbe executes Script under the local sh against a fixture tree that
// stands in for /proc, /sys and /etc. The prelude replaces commands with shell
// functions and bin holds fake executables, so the test does not depend on the
// machine running it.
func runProbe(t *testing.T, root, bin, prelude string) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	cmd := exec.Command(sh, "-c", prelude+"\n"+Script)
	cmd.Env = append(os.Environ(), "HOSTMON_ROOT="+root, "LC_ALL=C", "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("probe failed: %v\nstdout:\n%s\nstderr:\n%s", err, out, stderr.String())
	}
	return string(out)
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeFixture builds an x86 server with two NVIDIA cards that sysfs also
// lists, an AMD and an Intel card only sysfs knows about, and a stale
// connector directory that must not count as a GPU.
func writeFixture(t *testing.T) (root, bin string) {
	t.Helper()
	root, bin = t.TempDir(), t.TempDir()
	writeFile(t, root, "proc/stat", "cpu  100 0 100 700 50 0 0 0 0 0\ncpu0 50 0 50 350 25 0 0 0 0 0\nintr 12345\nbtime 1700000000\nprocs_running 2\n")
	writeFile(t, root, "proc/meminfo", "MemTotal:        16384000 kB\nMemFree:          8123456 kB\nMemAvailable:    12000000 kB\nBuffers:           200000 kB\nCached:           3000000 kB\nSwapTotal:       2097152 kB\nSReclaimable:      400000 kB\n")
	writeFile(t, root, "proc/cpuinfo", `processor	: 0
vendor_id	: GenuineIntel
model name	: Intel(R) Core(TM) i7-8550U CPU @ 1.80GHz
physical id	: 0
core id		: 0
cpu cores	: 4

processor	: 1
model name	: Intel(R) Core(TM) i7-8550U CPU @ 1.80GHz
physical id	: 0
core id		: 1
`)
	writeFile(t, root, "proc/loadavg", "0.52 0.58 0.59 1/234 12345\n")
	writeFile(t, root, "proc/uptime", "123456.78 999999.99\n")
	writeFile(t, root, "proc/sys/kernel/hostname", "web-1\n")
	writeFile(t, root, "proc/sys/kernel/osrelease", "6.8.0-45-generic\n")
	writeFile(t, root, "etc/os-release", `NAME="Ubuntu"
VERSION="22.04.4 LTS (Jammy Jellyfish)"
PRETTY_NAME="Ubuntu 22.04.4 LTS"
`)
	dev := "sys/class/drm/card0/device/"
	writeFile(t, root, dev+"vendor", "0x1002\n")
	writeFile(t, root, dev+"uevent", "DRIVER=amdgpu\nPCI_ID=1002:73BF\n")
	writeFile(t, root, dev+"gpu_busy_percent", "42\n")
	writeFile(t, root, dev+"mem_info_vram_used", "2147483648\n")
	writeFile(t, root, dev+"mem_info_vram_total", "8589934592\n")
	writeFile(t, root, dev+"hwmon/hwmon2/name", "amdgpu\n")
	writeFile(t, root, dev+"hwmon/hwmon2/temp1_input", "65000\n")
	writeFile(t, root, "sys/class/drm/card1/device/vendor", "0x8086\n")
	writeFile(t, root, "sys/class/drm/card1/device/uevent", "DRIVER=i915\nPCI_ID=8086:3E9B\n")
	writeFile(t, root, "sys/class/drm/card1/gt/gt_busy_percent", "7\n")
	writeFile(t, root, "sys/class/drm/card0-DP-1/device/vendor", "0x1002\n")
	// A shell function cannot carry a hyphen, so nvidia-smi is a fake executable.
	writeFile(t, bin, "nvidia-smi", `#!/bin/sh
printf '%s\n' "0, NVIDIA GeForce RTX 3090, 95, 20000, 24576, 65" "1, NVIDIA Tesla T4, [N/A], [N/A], 15109, [N/A]"
`)
	if err := os.Chmod(filepath.Join(bin, "nvidia-smi"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, bin
}

// fixtureCommands stands in for uname, df and timeout. The latter ignores the
// requested bound so the fake df runs like a real one would.
const fixtureCommands = `uname() { case "$1" in -s) echo Linux ;; -r) echo 6.8.0-45-generic ;; -m) echo x86_64 ;; esac; }
timeout() { shift; "$@"; }
df() {
  printf '%s\n' "Filesystem 1024-blocks Used Available Capacity Mounted on" \
    "/dev/sda2 41153840 20480000 20653840 50% /" \
    "tmpfs 16384000 1234 16382766 1% /run" \
    "/dev/mapper/vg0-data 103809024 52428800 51380224 51% /mnt/data" \
    "//server/share 1000 500 500 50% /mnt/My Drive" \
    "/dev/loop0 100 100 0 100% /snap/core20/1974"
}`

func TestScriptSyntax(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	cmd := exec.Command(sh, "-n")
	cmd.Stdin = strings.NewReader(Script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Script is not valid POSIX sh: %v\n%s", err, out)
	}
}

// RemoteCommand is the wrapped form the transport sends. Off Linux it must
// print a sentinel and exit 0, because transports need not preserve exit codes.
func TestRemoteCommandOffLinux(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	out, err := exec.Command(sh, "-c", RemoteCommand).Output()
	if err != nil {
		t.Fatalf("RemoteCommand failed: %v\n%s", err, out)
	}
	s, perr := ParseString(string(out))
	if runtime.GOOS == "linux" {
		if perr != nil {
			t.Fatalf("local Linux probe: %v\n%s", perr, out)
		}
		if s.CPU.Logical == 0 || s.Memory.Total == 0 || s.Memory.Used == Unknown {
			t.Fatalf("incomplete local probe: %+v\n%s", s, out)
		}
		return
	}
	uname, _ := exec.Command("uname", "-s").Output()
	want := "HOSTMON-ERR not-linux " + strings.TrimSpace(string(uname)) + "\n"
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if !errors.Is(perr, ErrNotLinux) {
		t.Fatalf("got %v, want ErrNotLinux", perr)
	}
}

func TestScriptEndToEnd(t *testing.T) {
	root, bin := writeFixture(t)
	s, err := ParseString(runProbe(t, root, bin, fixtureCommands))
	if err != nil {
		t.Fatal(err)
	}
	const (
		kb = 1024
		mb = 1024 * 1024
	)
	memTotal := uint64(16384000 * kb)
	memAvailable := int64(12000000 * kb)
	memUsed := int64(memTotal) - memAvailable
	disk := func(fs, mount string, blocks, used, avail uint64) Disk {
		return Disk{Filesystem: fs, Mount: mount, Total: blocks * kb, Used: used * kb, Available: avail * kb,
			Percent: float64(used) / float64(used+avail) * 100}
	}
	want := Sample{
		Host: HostInfo{Name: "web-1", Kernel: "6.8.0-45-generic", Arch: "x86_64", OS: "Ubuntu 22.04.4 LTS"},
		CPU: CPU{
			Model:    "Intel(R) Core(TM) i7-8550U CPU @ 1.80GHz",
			Logical:  2,
			Counters: Counters{Total: 950, Idle: 750, Busy: 200},
			IOWait:   50,
			Percent:  Unknown,
		},
		Memory: Memory{Total: memTotal, Available: memAvailable, Used: memUsed, Free: 8123456 * kb, Buffers: 200000 * kb, Cached: 3000000 * kb,
			Percent: float64(memUsed) / float64(memTotal) * 100},
		Disks: []Disk{
			disk("/dev/sda2", "/", 41153840, 20480000, 20653840),
			disk("/dev/mapper/vg0-data", "/mnt/data", 103809024, 52428800, 51380224),
			disk("//server/share", "/mnt/My Drive", 1000, 500, 500),
		},
		GPUs: []GPU{
			{Vendor: "NVIDIA", Model: "NVIDIA GeForce RTX 3090", Index: 0, Source: SourceNVIDIASMI, Util: 95, Temp: 65, MemUsed: 20000 * mb, MemTotal: 24576 * mb},
			{Vendor: "NVIDIA", Model: "NVIDIA Tesla T4", Index: 1, Source: SourceNVIDIASMI, Util: Unknown, Temp: Unknown, MemUsed: Unknown, MemTotal: 15109 * mb},
			{Vendor: "AMD", Driver: "amdgpu", Index: 0, Source: SourceSysfs, Util: 42, Temp: 65, MemUsed: 2147483648, MemTotal: 8589934592},
			{Vendor: "Intel", Driver: "i915", Index: 1, Source: SourceSysfs, Util: 7, Temp: Unknown, MemUsed: Unknown, MemTotal: Unknown},
		},
		Load:   Load{0.52, 0.58, 0.59},
		Uptime: 123457 * time.Second,
	}
	if !reflect.DeepEqual(want, s) {
		t.Fatalf("mismatch\ngot:  %+v\nwant: %+v", s, want)
	}
}

func TestScriptWarnings(t *testing.T) {
	for _, tc := range []struct {
		name, prelude, want string
	}{
		// timeout reports the expiry exit code without running df, so the
		// plain df -k fallback runs and reports the same failure.
		{"df timed out", "timeout() { return 124; }", "磁盘用量查询超时"},
		{"df failed", `df() { return 1; }`, "磁盘用量查询失败"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, bin := writeFixture(t)
			s, err := ParseString(runProbe(t, root, bin, fixtureCommands+"\n"+tc.prelude))
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Warnings) != 1 || s.Warnings[0] != tc.want {
				t.Fatalf("got warnings %q, want [%q]", s.Warnings, tc.want)
			}
		})
	}
}

// Without /proc/stat the sample is still returned, with a warning instead.
func TestScriptMissingProcStat(t *testing.T) {
	root, bin := writeFixture(t)
	if err := os.Remove(filepath.Join(root, "proc", "stat")); err != nil {
		t.Fatal(err)
	}
	s, err := ParseString(runProbe(t, root, bin, fixtureCommands))
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(s.Warnings, "|")
	if s.CPU.Total != 0 || s.CPU.Percent != Unknown || s.Memory.Total == 0 || !strings.Contains(joined, "无法读取 /proc/stat") {
		t.Fatalf("got cpu=%+v mem=%+v warnings=%q", s.CPU, s.Memory, s.Warnings)
	}
}
