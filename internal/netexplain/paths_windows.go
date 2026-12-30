package netexplain

import (
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type ipHelper struct {
	create *syscall.LazyProc
	close  *syscall.LazyProc
	echo   *syscall.LazyProc
	route  *syscall.LazyProc
}

// kernel32.dll is a Windows KnownDLL. Resolve the real system directory through
// Windows itself, never through an environment variable or the working directory.
var loadIPHelper = sync.OnceValues(func() (ipHelper, error) {
	dir := make([]uint16, 32768)
	getDir := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	if err := getDir.Find(); err != nil {
		return ipHelper{}, err
	}
	// The Win32 call writes at most len(dir) UTF-16 code units.
	n, _, _ := getDir.Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir))) // #nosec G103 -- bounded Win32 output buffer
	if n == 0 || n >= uintptr(len(dir)) {
		return ipHelper{}, errors.New("system directory unavailable")
	}
	dll := syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(dir[:n]), "iphlpapi.dll"))
	h := ipHelper{dll.NewProc("IcmpCreateFile"), dll.NewProc("IcmpCloseHandle"), dll.NewProc("IcmpSendEcho"), dll.NewProc("GetBestRoute")}
	for _, proc := range []*syscall.LazyProc{h.create, h.close, h.echo, h.route} {
		if err := proc.Find(); err != nil {
			return ipHelper{}, err
		}
	}
	return h, nil
})

func nativeAddress(ip netip.Addr) uint32 {
	a := ip.As4()
	return binary.LittleEndian.Uint32(a[:])
}

func bestHop(ip netip.Addr) routeHop {
	h, err := loadIPHelper()
	if err != nil {
		return routeHop{}
	}
	// MIB_IPFORWARDROW is 14 consecutive DWORDs. Next hop is index 3,
	// interface index 4, route type index 5 (4 means indirect).
	var row [14]uint32
	code, _, _ := h.route.Call(uintptr(nativeAddress(ip)), 0, uintptr(unsafe.Pointer(&row[0]))) // #nosec G103 -- exact Win32 structure size
	if code != 0 || row[5] != 4 {
		return routeHop{}
	}
	var addr [4]byte
	binary.LittleEndian.PutUint32(addr[:], row[3])
	return routeHop{netip.AddrFrom4(addr), row[4]}
}

func echoStatus(code uint32) echoResult {
	switch code {
	case 11010:
		return echoResult{Status: "NO_REPLY"}
	case 11002, 11003, 11004, 11005, 11013, 11014:
		return echoResult{Status: "UNREACHABLE"}
	default:
		return echoResult{Status: "UNAVAILABLE"}
	}
}

// ICMP_ECHO_REPLY begins with address, status and RTT as three DWORDs.
// No pointers from a reply are dereferenced.
func decodeEcho(reply []byte, requested netip.Addr) echoResult {
	if len(reply) < 12 {
		return echoResult{Status: "UNAVAILABLE"}
	}
	if status := binary.LittleEndian.Uint32(reply[4:8]); status != 0 {
		return echoStatus(status)
	}
	if binary.LittleEndian.Uint32(reply[:4]) != nativeAddress(requested) {
		return echoResult{Status: "UNAVAILABLE"}
	}
	rtt := float64(binary.LittleEndian.Uint32(reply[8:12]))
	return echoResult{Status: "REPLY", RTT: &rtt}
}

func nativePing(ctx context.Context, ip netip.Addr) (result echoResult) {
	if ctx.Err() != nil {
		return echoResult{Status: "CANCELED"}
	}
	if !ip.Is4() || !allowed(ip, true) {
		return echoResult{Status: "UNAVAILABLE"}
	}
	h, err := loadIPHelper()
	if err != nil {
		return echoResult{Status: "UNAVAILABLE"}
	}
	handle, _, _ := h.create.Call()
	if handle == ^uintptr(0) || handle == 0 {
		return echoResult{Status: "UNAVAILABLE"}
	}
	defer func() {
		if ok, _, _ := h.close.Call(handle); ok == 0 {
			result = echoResult{Status: "UNAVAILABLE"}
		}
	}()
	timeout := time.Second
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline))
		if timeout <= 0 {
			return echoResult{Status: "CANCELED"}
		}
	}
	// Synchronous bounded call. The aligned 256-byte reply buffer is larger
	// than ICMP_ECHO_REPLY + payload + the required 8 extra bytes.
	var reply [32]uint64
	payload := [16]byte{78, 101, 116, 69, 120, 112, 108, 97, 105, 110}
	count, _, callErr := h.echo.Call(handle, uintptr(nativeAddress(ip)), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply[0])), 256, uintptr(max(1, timeout.Milliseconds()))) // #nosec G103 -- synchronous API, fixed-size aligned buffers
	if ctx.Err() != nil {
		return echoResult{Status: "CANCELED"}
	}
	if count == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && uint64(errno) <= 0xffffffff {
			return echoStatus(uint32(errno))
		}
		return echoResult{Status: "UNAVAILABLE"}
	}
	var head [16]byte
	binary.LittleEndian.PutUint64(head[:8], reply[0])
	binary.LittleEndian.PutUint64(head[8:], reply[1])
	return decodeEcho(head[:], ip)
}
