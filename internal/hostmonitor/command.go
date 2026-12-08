package hostmonitor

import "strings"

// Script is the POSIX sh program that collects one sample on a Linux host.
// It only reads /proc, /sys and /etc and runs df plus, when installed,
// nvidia-smi. Nothing needs privileges, every section is size limited, and the
// slow commands (df on a stale NFS mount, nvidia-smi) get a timeout when
// timeout(1) exists.
//
// Output is line oriented: "HOSTMON 1" first, then "key value..." records, and
// "END" last. Everything after the key belongs to the value, so names may
// contain spaces. A non-Linux host prints "HOSTMON-ERR not-linux <uname>" and
// exits 0 so the sentinel survives transports that drop exit codes. Parse
// decodes the result.
//
// The script avoids "!" on purpose: a C shell login shell would apply history
// expansion to it even inside the single quotes of RemoteCommand.
//
// HOSTMON_ROOT prefixes the proc/sys/etc paths; it exists so tests can run the
// script against fixture files and is unset on real hosts.
const Script = `# Cyros Shell host monitor probe: POSIX sh, Linux, unprivileged, bounded output.
LC_ALL=C; export LC_ALL
R=${HOSTMON_ROOT-}
case "$(uname -s)" in
  Linux) ;;
  *) printf 'HOSTMON-ERR not-linux %s\n' "$(uname -s 2>/dev/null)"; exit 0 ;;
esac
printf 'HOSTMON 1\n'
have() { command -v "$1" >/dev/null 2>&1; }
# limited SECS CMD...: best-effort wall-clock bound when timeout(1) exists.
limited() { limit_secs=$1; shift; if have timeout; then timeout "$limit_secs" "$@"; else "$@"; fi; }
# first FILE: first line of FILE, or "-" when unreadable.
first() { v=$(head -n 1 "$1" 2>/dev/null); printf '%s\n' "${v:--}"; }

host=$(head -n 1 "$R/proc/sys/kernel/hostname" 2>/dev/null)
[ -n "$host" ] || host=$(hostname 2>/dev/null)
printf 'host %s\n' "${host:--}"
kernel=$(head -n 1 "$R/proc/sys/kernel/osrelease" 2>/dev/null)
[ -n "$kernel" ] || kernel=$(uname -r 2>/dev/null)
printf 'kernel %s\n' "${kernel:--}"
arch=$(uname -m 2>/dev/null)
printf 'arch %s\n' "${arch:--}"
os=
for f in "$R/etc/os-release" "$R/usr/lib/os-release"; do
  [ -r "$f" ] || continue
  os=$(sed -n 's/^PRETTY_NAME=//p' "$f" 2>/dev/null | head -n 1 | tr -d '"')
  [ -n "$os" ] && break
done
printf 'os %s\n' "${os:--}"

# Logical CPU count and one model name, in that order.
cpu=$(awk '
  /^processor[[:space:]]*:/ { lg++ }
  /^model name[[:space:]]*:/ && model == "" { model = $0; sub(/^[^:]*:[[:space:]]*/, "", model) }
  /^cpu model[[:space:]]*:/ && model == "" { model = $0; sub(/^[^:]*:[[:space:]]*/, "", model) }
  /^Processor[[:space:]]*:/ && model == "" { model = $0; sub(/^[^:]*:[[:space:]]*/, "", model) }
  /^Hardware[[:space:]]*:/ && model == "" { model = $0; sub(/^[^:]*:[[:space:]]*/, "", model) }
  END { printf "%d %s\n", lg + 0, (model == "" ? "-" : model) }
' "$R/proc/cpuinfo" 2>/dev/null)
[ -n "$cpu" ] || cpu='0 -'
set -f
set -- $cpu
cpu_logical=$1; shift
cpu_model=$*
set +f
if [ "$cpu_model" = - ] && [ -r "$R/proc/device-tree/model" ]; then
  cpu_model=$(tr -d '\0' < "$R/proc/device-tree/model" 2>/dev/null | head -n 1)
fi
cpu_model=$(printf '%s\n' "$cpu_model" | cut -c1-96)
printf 'cpu %s %s\n' "$cpu_logical" "$cpu_model"

printf 'load %s\n' "$(awk '{ print $1, $2, $3 }' "$R/proc/loadavg" 2>/dev/null)"
printf 'uptime %s\n' "$(awk '{ print $1 }' "$R/proc/uptime" 2>/dev/null)"

# Aggregate cumulative jiffies; user nice system idle iowait irq softirq steal.
if [ -r "$R/proc/stat" ]; then
  awk '/^cpu / { printf "stat cpu"; for (i = 2; i <= NF && i <= 9; i++) printf " %s", $i; printf "\n"; exit }' "$R/proc/stat"
else
  printf 'warn stat unavailable\n'
fi

# Only the keys below are emitted, and only when the kernel provides them.
if [ -r "$R/proc/meminfo" ]; then
  awk '/^(MemTotal|MemFree|MemAvailable|Buffers|Cached):/ { sub(/:$/, "", $1); printf "mem %s %s\n", $1, $2 }' "$R/proc/meminfo"
else
  printf 'warn meminfo unavailable\n'
fi

# Mounted filesystems in 1K blocks; pseudo filesystems are dropped here, and
# the name and mount point travel on separate lines because both may contain spaces.
if have df; then
  dfout=$(limited 5 df -P -k 2>/dev/null); rc=$?
  if [ "$rc" -ne 0 ] && [ -z "$dfout" ]; then dfout=$(limited 5 df -k 2>/dev/null); rc=$?; fi
  printf '%s\n' "$dfout" | awk -v max=128 '
    NR == 1 { next }
    NF < 6 { next }
    $2 == 0 { next }
    $1 ~ /^(tmpfs|devtmpfs|udev|shm|devfs|none|cgroup|cgroup2|sysfs|proc|procfs|mqueue|debugfs|tracefs|securityfs|pstore|bpf|configfs|fusectl|hugetlbfs|rpc_pipefs|binfmt_misc|autofs|nsfs|ramfs|selinuxfs|efivarfs|devpts|gvfsd-fuse|portal|apparmorfs|cpuset|cpu|cpuacct|cpuctl|io|memory|pids|rdma|misc|zaurus|config|gamemode)$/ { next }
    (++n > max) { exit }
    {
      mount = $6
      for (i = 7; i <= NF; i++) mount = mount " " $i
      printf "df %s\n", $1
      printf "dfv %s %s %s %s\n", $2, $3, $4, mount
    }'
  if [ "$rc" -eq 124 ]; then printf 'warn df timed out\n'
  elif [ "$rc" -ne 0 ] && [ -z "$dfout" ]; then printf 'warn df failed\n'
  fi
else
  printf 'warn df unavailable\n'
fi

# NVIDIA GPUs: one CSV record per card, numbers first so the name may have spaces.
if have nvidia-smi; then
  nv=$(limited 5 nvidia-smi --query-gpu=index,name,utilization.gpu,memory.used,memory.total,temperature.gpu --format=csv,noheader,nounits 2>/dev/null)
  [ -n "$nv" ] && printf '%s\n' "$nv" | awk -F', *' -v max=32 '
    NF < 6 { next }
    (++n > max) { exit }
    {
      for (i = 1; i <= NF; i++) {
        if (i == 2) continue
        if ($i ~ /^-?[0-9]+(\.[0-9]+)?$/) continue
        $i = "-"
      }
      printf "nv %s %s %s %s %s %s\n", $1, $3, $4, $5, $6, $2
    }'
fi

# Any other GPU through /sys/class/drm: amdgpu, i915, Xe and similar expose
# gpu_busy_percent, VRAM counters and a hwmon with the temperature.
n=0
for d in "$R"/sys/class/drm/card[0-9]*; do
  [ -d "$d" ] || continue
  card=${d##*/}
  case "$card" in card[0-9]|card[0-9][0-9]|card[0-9][0-9][0-9]) ;; *) continue ;; esac
  n=$((n + 1)); [ "$n" -le 16 ] || break
  dev=$d/device
  vendor=$(head -n 1 "$dev/vendor" 2>/dev/null)
  driver=$(sed -n 's/^DRIVER=//p' "$dev/uevent" 2>/dev/null | head -n 1)
  busy=-
  for f in "$dev/gpu_busy_percent" "$d/gt/gt_busy_percent" "$d/engine/rcs/gt_busy_percent"; do
    [ -r "$f" ] || continue
    busy=$(first "$f"); break
  done
  vramu=-; vramt=-
  for f in "$dev/mem_info_vram_used" "$dev/mem_info_gt_used" "$d/gt/mem_info_gt_used"; do
    [ -r "$f" ] || continue
    vramu=$(first "$f"); break
  done
  for f in "$dev/mem_info_vram_total" "$dev/mem_info_gt_total" "$d/gt/mem_info_gt_total"; do
    [ -r "$f" ] || continue
    vramt=$(first "$f"); break
  done
  temp=-
  for f in "$dev"/hwmon/hwmon*/temp1_input; do
    [ -r "$f" ] || continue
    temp=$(first "$f"); break
  done
  printf 'drm %s %s %s %s %s %s %s\n' "$card" "${vendor:--}" "${driver:--}" "$busy" "$vramu" "$vramt" "$temp"
done
printf 'END\n'
`

// RemoteCommand is the command string the transport executes on the host, as a
// single argument and without a PTY. It is fixed: no host input is
// interpolated. Script is wrapped in sh -c so it also works when the login
// shell is zsh, fish or a C shell; those are not POSIX and would otherwise
// misparse the script. The wrapper is what OpenSSH and the Go SSH library hand
// to the login shell.
var RemoteCommand = "sh -c '" + strings.ReplaceAll(Script, "'", `'"'"'`) + "'"
