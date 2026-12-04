//go:build darwin && !ios

package workspace

import (
	"context"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

const (
	localProbeType  = "_shell-lan-check._tcp"
	dnsPolicyDenied = -65570 // kDNSServiceErr_PolicyDenied
	dnsAdd          = 2      // kDNSServiceFlagsAdd
)

type localProbe struct {
	name   string
	result int32
}

var (
	localProbeID atomic.Uintptr
	localProbes  sync.Map // callback context ID -> *localProbe
)

// DNS-SD is used because macOS exposes no Local Network permission API. The
// browse locates only the instance advertised by this application for the
// duration of the probe. Callbacks run synchronously in DNSServiceProcessResult.
var loadLocalDNS = sync.OnceValue(func() bool {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return false
	}
	purego.RegisterLibFunc(&localDNS.register, lib, "DNSServiceRegister")
	purego.RegisterLibFunc(&localDNS.browse, lib, "DNSServiceBrowse")
	purego.RegisterLibFunc(&localDNS.socket, lib, "DNSServiceRefSockFD")
	purego.RegisterLibFunc(&localDNS.process, lib, "DNSServiceProcessResult")
	purego.RegisterLibFunc(&localDNS.release, lib, "DNSServiceRefDeallocate")
	localDNS.registered = purego.NewCallback(func(_ uintptr, _ uint32, err int32, _, _, _ *byte, id uintptr) {
		if value, ok := localProbes.Load(id); ok && err != 0 {
			value.(*localProbe).result = err
		}
	})
	localDNS.found = purego.NewCallback(func(_ uintptr, flags, _ uint32, err int32, name, _, _ *byte, id uintptr) {
		if value, ok := localProbes.Load(id); ok {
			p := value.(*localProbe)
			if err != 0 {
				p.result = err
			} else if flags&dnsAdd != 0 && localProbeNameMatches(name, p.name) {
				p.result = 1
			}
		}
	})
	return true
})

func localProbeNameMatches(native *byte, name string) bool {
	if native == nil {
		return false
	}
	for i := range len(name) {
		ch := *(*byte)(unsafe.Add(unsafe.Pointer(native), i))
		if ch != name[i] {
			return false
		}
	}
	return *(*byte)(unsafe.Add(unsafe.Pointer(native), len(name))) == 0
}

var localDNS struct {
	register          func(*uintptr, uint32, uint32, string, string, string, *byte, uint16, uint16, *byte, uintptr, uintptr) int32
	browse            func(*uintptr, uint32, uint32, string, string, uintptr, uintptr) int32
	socket            func(uintptr) int32
	process           func(uintptr) int32
	release           func(uintptr)
	registered, found uintptr
}

func probeLocalNetwork(ctx context.Context) localNetworkStatus {
	release, _ := unix.Sysctl("kern.osrelease")
	major, _ := strconv.Atoi(strings.SplitN(release, ".", 2)[0])
	// Local Network privacy arrived in macOS 15 (Darwin 24). A plain
	// terminal-launched development binary does not get an app prompt.
	executable, _ := os.Executable()
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(executable)))
	if major < 24 || filepath.Ext(bundle) != ".app" {
		return localNetworkAllowed
	}
	if !loadLocalDNS() {
		return localNetworkUnknown
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	status := runLocalNetworkProbe(ctx)
	// The platform may first report a refusal while presenting its prompt.
	if status == localNetworkDenied {
		select {
		case <-ctx.Done():
			return localNetworkUnknown
		case <-time.After(500 * time.Millisecond):
			return runLocalNetworkProbe(ctx)
		}
	}
	return status
}

func runLocalNetworkProbe(ctx context.Context) localNetworkStatus {
	p := &localProbe{name: fmt.Sprintf("shell-%d-%08x", os.Getpid(), rand.Uint32())}
	id := localProbeID.Add(1)
	localProbes.Store(id, p)
	defer localProbes.Delete(id)
	status := func(result int32) localNetworkStatus {
		if result == 1 {
			return localNetworkAllowed
		}
		if result == dnsPolicyDenied {
			return localNetworkDenied
		}
		return localNetworkUnknown
	}
	var register, browse uintptr
	// DNS-SD requires a nonzero advertised port, but no service listens on it.
	// Both supported macOS architectures are little endian.
	if err := localDNS.register(&register, 0, 0, p.name, localProbeType, "local.", nil, bits.ReverseBytes16(9), 0, nil, localDNS.registered, id); err != 0 {
		return status(err)
	}
	defer localDNS.release(register)
	if err := localDNS.browse(&browse, 0, 0, localProbeType, "local.", localDNS.found, id); err != 0 {
		return status(err)
	}
	defer localDNS.release(browse)
	refs := [2]uintptr{register, browse}
	fds := []unix.PollFd{{Fd: localDNS.socket(register), Events: unix.POLLIN}, {Fd: localDNS.socket(browse), Events: unix.POLLIN}}
	for ctx.Err() == nil {
		_, err := unix.Poll(fds, 100)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			break
		}
		for i, fd := range fds {
			if fd.Revents&unix.POLLIN != 0 {
				if err := localDNS.process(refs[i]); err != 0 {
					return status(err)
				}
				if p.result != 0 {
					return status(p.result)
				}
			} else if fd.Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
				return localNetworkUnknown
			}
		}
	}
	return localNetworkUnknown
}
