package hostmonitor

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

const kb = 1024

// probe wraps section bodies in the probe header and footer.
func probe(sections ...string) string {
	return header + "\n" + strings.Join(sections, "\n") + "\n" + footer + "\n"
}

func TestParseString(t *testing.T) {
	for _, tc := range []struct {
		name, out string
		want      Sample
		wantErr   error
	}{
		{
			name: "noise before header and CRLF",
			out:  "Welcome to web-1\r\nHOSTMON 1\r\nhost web-1\r\nstat cpu 10 0 10 80 0 0 0 0\r\nmem MemTotal 1000\r\nmem MemAvailable 400\r\nEND\r\ntrailing junk\r\n",
			want: Sample{
				Host:   HostInfo{Name: "web-1"},
				CPU:    CPU{Counters: Counters{Total: 100, Busy: 20, Idle: 80}, Percent: Unknown},
				Memory: Memory{Total: 1000 * kb, Available: 400 * kb, Used: 600 * kb, Percent: 60},
			},
		},
		{
			name:    "not linux sentinel",
			out:     "HOSTMON-ERR not-linux Darwin\n",
			wantErr: ErrNotLinux,
		},
		{
			name:    "other probe error",
			out:     "HOSTMON-ERR something broke\n",
			wantErr: ErrNotProbe,
		},
		{
			name:    "no header",
			out:     "sh: 1: Syntax error: \"then\" unexpected\n",
			wantErr: ErrNotProbe,
		},
		{
			name:    "empty output",
			out:     "",
			wantErr: ErrNotProbe,
		},
		{
			name:    "header only",
			out:     "HOSTMON 1\n",
			wantErr: ErrIncomplete,
		},
		{
			name: "legacy memory without MemAvailable",
			out:  probe("stat cpu 1 2 3 4 5 6 7\nmem MemTotal 1000\nmem MemFree 100\nmem Buffers 50\nmem Cached 250"),
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 28, Busy: 19, Idle: 9}, IOWait: 5, Percent: Unknown},
				Memory: Memory{Total: 1000 * kb, Free: 100 * kb, Buffers: 50 * kb, Cached: 250 * kb, Available: 400 * kb, Used: 600 * kb, Percent: 60},
			},
		},
		{
			name: "MemAvailable zero is a value",
			out:  probe("stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1000\nmem MemAvailable 0"),
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: 1000 * kb, Used: 1000 * kb, Percent: 100},
			},
		},
		{
			name: "memory without MemTotal is unknown",
			out:  probe("stat cpu 1 0 0 0 0 0 0\nmem MemFree 100"),
			want: Sample{
				CPU:      CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory:   Memory{Free: 100 * kb, Available: Unknown, Used: Unknown, Percent: Unknown},
				Warnings: []string{"未获取到内存信息"},
			},
		},
		{
			name: "memory without a way to compute Available is unknown",
			out:  probe("stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1000\nmem Cached 250"),
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: 1000 * kb, Cached: 250 * kb, Available: Unknown, Used: Unknown, Percent: Unknown},
			},
		},
		{
			name: "truncated after usable data",
			out:  "HOSTMON 1\nstat cpu 1 0 0 0 0 0 0\nmem MemTotal 1000\nmem MemAvailable 1000\n",
			want: Sample{
				CPU:      CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory:   Memory{Total: 1000 * kb, Available: 1000 * kb, Percent: 0},
				Warnings: []string{"输出在结束标记前中断"},
			},
		},
		{
			name: "missing cpu counters keep memory",
			out:  probe("mem MemTotal 1000\nmem MemAvailable 500\nwarn df timed out"),
			want: Sample{
				CPU:      CPU{Percent: Unknown},
				Memory:   Memory{Total: 1000 * kb, Available: 500 * kb, Used: 500 * kb, Percent: 50},
				Warnings: []string{"磁盘用量查询超时", "未获取到 CPU 计数"},
			},
		},
		{
			name: "disks with spaces and loop devices",
			out: probe(
				"stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\nmem MemAvailable 1",
				"df /dev/sda2\ndfv 100 40 60 /",
				"df //server/share\ndfv 1000 500 500 /mnt/My Drive",
				"df /dev/loop0\ndfv 100 100 0 /snap/core",
				"dfv 1 1 0 /orphan",
			),
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: kb, Available: kb, Percent: 0},
				Disks: []Disk{
					{Filesystem: "/dev/sda2", Mount: "/", Total: 100 * kb, Used: 40 * kb, Available: 60 * kb, Percent: 40},
					{Filesystem: "//server/share", Mount: "/mnt/My Drive", Total: 1000 * kb, Used: 500 * kb, Available: 500 * kb, Percent: 50},
				},
				Warnings: []string{"无法解析探针的 dfv 记录"},
			},
		},
		{
			name: "only nvidia-smi records are accepted",
			out: probe(
				"stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\nmem MemAvailable 1",
				"nv 0 95 20000 24576 65 NVIDIA GeForce RTX 3090",
				"nv 1 - - - - NVIDIA Tesla T4",
				"drm card0 0x10de nvidia - - - -",
				"drm card1 0x1002 amdgpu 42 2147483648 8589934592 65000",
				"drm card2 0x1af4 virtio-pci - - - -",
			),
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: kb, Available: kb, Percent: 0},
				GPUs: []GPU{
					{Vendor: "NVIDIA", Model: "NVIDIA GeForce RTX 3090", Source: SourceNVIDIASMI, Util: 95, MemUsed: 20000 * mb, MemTotal: 24576 * mb, Temp: 65},
					{Vendor: "NVIDIA", Model: "NVIDIA Tesla T4", Index: 1, Source: SourceNVIDIASMI, Util: Unknown, MemUsed: Unknown, MemTotal: Unknown, Temp: Unknown},
				},
			},
		},
		{
			name: "ignore sysfs even for NVIDIA",
			out: probe(
				"stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\nmem MemAvailable 1",
				"drm card0 0x10de nvidia 3 - - -",
			),
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: kb, Available: kb, Percent: 0},
			},
		},
		{
			name: "network interfaces",
			out: probe(
				"stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\nmem MemAvailable 1",
				"net eth0 9876543210 1234567890\nnet ens18 0 0\nnet tun0 5 -",
				"net docker0 x 1\nnet \nnet wlan0 1 2 3\nnet wlan0 -1 1",
			),
			// Zero counters are a value; the rates need a second sample.
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: kb, Available: kb, Percent: 0},
				Networks: []Network{
					{Name: "eth0", RXBytes: 9876543210, TXBytes: 1234567890, RX: Unknown, TX: Unknown},
					{Name: "ens18", RX: Unknown, TX: Unknown},
				},
				Warnings: []string{
					"无法解析探针的 net 记录", "无法解析探针的 net 记录",
					"无法解析探针的 net 记录", "无法解析探针的 net 记录",
					"无法解析探针的 net 记录",
				},
			},
		},
		{
			name: "netdev unavailable keeps the rest",
			out:  probe("stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1000\nmem MemAvailable 500\nwarn netdev unavailable"),
			want: Sample{
				CPU:      CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory:   Memory{Total: 1000 * kb, Available: 500 * kb, Used: 500 * kb, Percent: 50},
				Warnings: []string{"无法读取 /proc/net/dev"},
			},
		},
		{
			name: "identity, load and uptime",
			out: probe(
				"host web-1\nkernel 6.8.0-45-generic\narch x86_64\nos Ubuntu 22.04.4 LTS",
				"cpu 8 Intel(R) Xeon(R) Gold 6248R CPU @ 3.00GHz",
				"load 0.52 0.58 0.59\nuptime 123456.78",
				"stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\nmem MemAvailable 1",
			),
			want: Sample{
				Host:   HostInfo{Name: "web-1", Kernel: "6.8.0-45-generic", Arch: "x86_64", OS: "Ubuntu 22.04.4 LTS"},
				CPU:    CPU{Model: "Intel(R) Xeon(R) Gold 6248R CPU @ 3.00GHz", Logical: 8, Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: kb, Available: kb, Percent: 0},
				Load:   Load{0.52, 0.58, 0.59},
				Uptime: 123457 * time.Second,
			},
		},
		{
			name: "malformed records become warnings",
			out: probe(
				"cpu x model\nload 1 2\nuptime abc\nstat cpu 1 2\nstat cpu0 1 2 3 4\nmem MemTotal x\nmem Bogus 1\nstat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\nmem MemAvailable 1\nnv 0 1 2\nxyz",
			),
			want: Sample{
				CPU:    CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory: Memory{Total: kb, Available: kb, Percent: 0},
				Warnings: []string{
					"无法解析探针的 cpu 记录", "无法解析探针的 load 记录", "无法解析探针的 uptime 记录",
					"无法解析探针的 stat 记录", "无法解析探针的 stat 记录", "无法解析探针的 mem 记录",
					"无法解析探针的 mem 记录", "无法解析探针的 nv 记录",
				},
			},
		},
		{
			name: "unknown warnings pass through",
			out:  probe("stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\nmem MemAvailable 1\nwarn custom token"),
			want: Sample{
				CPU:      CPU{Counters: Counters{Total: 1, Busy: 1}, Percent: Unknown},
				Memory:   Memory{Total: kb, Available: kb, Percent: 0},
				Warnings: []string{"探针报告：custom token"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseString(tc.out)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got error %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("mismatch\ngot:  %+v\nwant: %+v", got, tc.want)
			}
		})
	}
}

// The output arrives over SSH, so the parser caps it independently of Script.
func TestParseCapsUntrustedOutput(t *testing.T) {
	var b strings.Builder
	b.WriteString("HOSTMON 1\nstat cpu 1 0 0 0 0 0 0\nmem MemTotal 1\n")
	for i := 0; i < maxDisks+5; i++ {
		b.WriteString("df /dev/sd" + strconv.Itoa(i) + "\ndfv 100 1 99 /mnt\n")
	}
	for i := 0; i < maxGPUs+5; i++ {
		b.WriteString("nv " + strconv.Itoa(i) + " 1 - - - NVIDIA T4\n")
	}
	for i := 0; i < maxNetworks+5; i++ {
		b.WriteString("net veth" + strconv.Itoa(i) + " 1 2\n")
	}
	for i := 0; i < maxWarnings+5; i++ {
		b.WriteString("warn custom " + strconv.Itoa(i) + "\n")
	}
	b.WriteString("host " + strings.Repeat("x", maxText*2) + "\nos a" + strings.Repeat("é", maxText) + "\nEND\n")
	s, err := ParseString(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Disks) != maxDisks || len(s.GPUs) != maxGPUs || len(s.Networks) != maxNetworks || len(s.Warnings) != maxWarnings {
		t.Fatalf("caps not applied: %d disks, %d gpus, %d networks, %d warnings", len(s.Disks), len(s.GPUs), len(s.Networks), len(s.Warnings))
	}
	// The three cap warnings come first; the remaining slots take custom records.
	if s.Warnings[0] != "磁盘条目超过 128 个，已截断" || s.Warnings[1] != "GPU 条目超过 48 个，已截断" || s.Warnings[2] != "网络接口超过 32 个，已截断" || s.Warnings[maxWarnings-1] != "探针报告：custom "+strconv.Itoa(maxWarnings-4) {
		t.Fatalf("unexpected warnings %q", s.Warnings)
	}
	if len(s.Host.Name) != maxText {
		t.Fatalf("host name clipped to %d bytes, want %d", len(s.Host.Name), maxText)
	}
	// Clipping must not leave half of the two-byte UTF-8 sequence of "é".
	if n := len(s.Host.OS); n != maxText-1 || !strings.HasSuffix(s.Host.OS, "é") {
		t.Fatalf("os name clipped to %d bytes ending in %q", n, s.Host.OS[len(s.Host.OS)-2:])
	}
}

func TestParseTooLarge(t *testing.T) {
	if _, err := Parse(strings.NewReader(strings.Repeat("x", maxOutput+1))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
	s, err := Parse(strings.NewReader(probe("stat cpu 1 0 0 0 0 0 0\nmem MemTotal 1")))
	if err != nil || s.CPU.Total != 1 {
		t.Fatalf("got %+v, %v", s, err)
	}
}
