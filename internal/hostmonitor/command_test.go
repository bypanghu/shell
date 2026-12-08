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
// stands in for /proc and /etc. The prelude replaces commands with shell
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
	// Real layout of /proc/net/dev: names shorter than six characters are
	// padded, loopback must be dropped, and a name may use all 15 characters.
	writeFile(t, root, "proc/net/dev", `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo:  123456789 1234567    0    0    0     0          0         0 123456789 1234567    0    0    0     0          0         0
  eth0: 9876543210 9876543    0    0    0     0          0         0 1234567890 1234567    0    0    0     0          0         0
docker0:1234567   12345    0    0    0     0          0         0    7654321   76543    0    0    0     0          0         0
veth1a2b3c4d5e6:       0       0    0    0    0     0          0         0        0       0    0    0    0     0          0         0
`)
	writeFile(t, root, "proc/sys/kernel/hostname", "web-1\n")
	writeFile(t, root, "proc/sys/kernel/osrelease", "6.8.0-45-generic\n")
	writeFile(t, root, "etc/os-release", `NAME="Ubuntu"
VERSION="22.04.4 LTS (Jammy Jellyfish)"
PRETTY_NAME="Ubuntu 22.04.4 LTS"
`)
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
		},
		// Loopback is left out; the rates need a second sample and are Unknown.
		Networks: []Network{
			{Name: "eth0", RXBytes: 9876543210, TXBytes: 1234567890, RX: Unknown, TX: Unknown},
			{Name: "docker0", RXBytes: 1234567, TXBytes: 7654321, RX: Unknown, TX: Unknown},
			{Name: "veth1a2b3c4d5e6", RX: Unknown, TX: Unknown},
		},
		Load:   Load{0.52, 0.58, 0.59},
		Uptime: 123457 * time.Second,
	}
	if !reflect.DeepEqual(want, s) {
		t.Fatalf("mismatch\ngot:  %+v\nwant: %+v", s, want)
	}
	// A failed nvidia-smi must not fall back to a DRM device or keep partial output.
	writeFile(t, root, "sys/class/drm/card0/device/vendor", "0x10de\n")
	writeFile(t, bin, "nvidia-smi", "#!/bin/sh\necho '0, NVIDIA T4, 95, 100, 200, 65'\nexit 1\n")
	s, err = ParseString(runProbe(t, root, bin, fixtureCommands))
	if err != nil || len(s.GPUs) != 0 || s.Memory.Total == 0 {
		t.Fatalf("failed nvidia-smi: GPUs=%v memory=%d err=%v", s.GPUs, s.Memory.Total, err)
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

// Without a /proc file the sample is still returned, with a warning instead;
// only that section is lost. cpu and networks are what the sample keeps.
func TestScriptMissingProcFile(t *testing.T) {
	for _, tc := range []struct {
		name, file, warning string
		cpu                 Counters
		networks            int
	}{
		{"stat", "proc/stat", "无法读取 /proc/stat", Counters{}, 3},
		{"netdev", "proc/net/dev", "无法读取 /proc/net/dev", Counters{Total: 950, Idle: 750, Busy: 200}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, bin := writeFixture(t)
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(tc.file))); err != nil {
				t.Fatal(err)
			}
			s, err := ParseString(runProbe(t, root, bin, fixtureCommands))
			if err != nil {
				t.Fatal(err)
			}
			joined := strings.Join(s.Warnings, "|")
			if s.CPU.Counters != tc.cpu || s.CPU.Percent != Unknown || len(s.Networks) != tc.networks || s.Memory.Total == 0 || !strings.Contains(joined, tc.warning) {
				t.Fatalf("got cpu=%+v networks=%d mem=%+v warnings=%q", s.CPU, len(s.Networks), s.Memory, s.Warnings)
			}
		})
	}
}
