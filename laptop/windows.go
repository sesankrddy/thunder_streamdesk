//go:build windows

package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

//go:embed media.ps1
var mediaScript []byte

//go:embed sensors.ps1
var sensorScript []byte

var (
	user32     = syscall.NewLazyDLL("user32.dll")
	kernel32   = syscall.NewLazyDLL("kernel32.dll")
	ole32      = syscall.NewLazyDLL("ole32.dll")
	pSendInput = user32.NewProc("SendInput")
	pLock      = user32.NewProc("LockWorkStation")
)

func setupConsole() {
	kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	t, _ := syscall.UTF16PtrFromString("Thunder")
	kernel32.NewProc("SetConsoleTitleW").Call(uintptr(unsafe.Pointer(t)))
	// a click in the window must not freeze the program (turns off console "quick edit")
	h, _ := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE)
	var mode uint32
	if syscall.GetConsoleMode(h, &mode) == nil {
		kernel32.NewProc("SetConsoleMode").Call(uintptr(h), uintptr(mode&^0x40|0x80))
	}
}

// ---------------------------------------------------------------- mouse and keyboard (INPUT is 40 bytes on 64-bit Windows)
type mouseInput struct {
	kind            uint32
	_               uint32
	dx, dy          int32
	data, flags, at uint32
	_               uint32
	extra           uintptr
}
type keyInput struct {
	kind      uint32
	_         uint32
	vk, scan  uint16
	flags, at uint32
	_         uint32
	extra     uintptr
	_         [8]byte
}

func mouse(dx, dy, data int32, flags uint32) {
	in := mouseInput{dx: dx, dy: dy, data: uint32(data), flags: flags}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}
func moveMouse(x, y int) { mouse(int32(x), int32(y), 0, 1) }
func scrollMouse(y int)  { mouse(0, 0, int32(y), 0x800) }
func clickMouse(right bool, n int) {
	d, u := uint32(2), uint32(4)
	if right {
		d, u = 8, 16
	}
	for i := 0; i < max(1, min(n, 2)); i++ {
		mouse(0, 0, 0, d)
		mouse(0, 0, 0, u)
	}
}

var (
	held   bool
	heldMu sync.Mutex
)

func pressButton() {
	heldMu.Lock()
	defer heldMu.Unlock()
	if !held {
		held = true
		mouse(0, 0, 0, 2)
	}
}
func releaseButton() {
	heldMu.Lock()
	defer heldMu.Unlock()
	if held {
		held = false
		mouse(0, 0, 0, 4)
	}
}

func sendKeys(in []keyInput) bool {
	if len(in) == 0 {
		return true
	}
	n, _, _ := pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	return int(n) == len(in)
}

func typeText(s string) {
	for _, r := range s {
		if r == '\n' {
			pressKeys([]string{"enter"})
			continue
		}
		var in []keyInput
		for _, u := range utf16.Encode([]rune{r}) {
			in = append(in, keyInput{kind: 1, scan: u, flags: 4}, keyInput{kind: 1, scan: u, flags: 6})
		}
		sendKeys(in)
		time.Sleep(2 * time.Millisecond)
	}
}

var vks = map[string]uint16{"back": 8, "backspace": 8, "tab": 9, "enter": 13, "shift": 16, "ctrl": 17, "alt": 18, "caps": 20, "esc": 27, "escape": 27, "space": 32,
	"pageup": 33, "pagedown": 34, "end": 35, "home": 36, "left": 37, "up": 38, "right": 39, "down": 40, "printscreen": 44, "insert": 45, "delete": 46, "del": 46, "win": 91,
	"next": 0xB0, "previous": 0xB1, "playpause": 0xB3, "-": 0xBD, "=": 0xBB, ",": 0xBC, ".": 0xBE, "/": 0xBF, ";": 0xBA}

func vkOf(k string) (uint16, bool) {
	if v, ok := vks[k]; ok {
		return v, true
	}
	if len(k) == 1 && (k[0] >= 'a' && k[0] <= 'z') {
		return uint16(k[0] - 32), true
	}
	if len(k) == 1 && (k[0] >= '0' && k[0] <= '9') {
		return uint16(k[0]), true
	}
	var n int
	if c, _ := fmt.Sscanf(k, "f%d", &n); c == 1 && n >= 1 && n <= 24 && k == fmt.Sprintf("f%d", n) {
		return uint16(111 + n), true
	}
	return 0, false
}

func pressKeys(ks []string) bool {
	var down, up []keyInput
	for _, k := range ks {
		v, ok := vkOf(k)
		if !ok {
			return false
		}
		f := uint32(0)
		if v >= 33 && v <= 46 || v == 91 || v >= 0xA0 && v < 0xBA {
			f = 1
		}
		down = append(down, keyInput{kind: 1, vk: v, flags: f})
		up = append([]keyInput{{kind: 1, vk: v, flags: f | 2}}, up...)
	}
	return sendKeys(append(down, up...))
}

func lockLaptop() bool { r, _, _ := pLock.Call(); return r != 0 }

// ---------------------------------------------------------------- opening things
func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}
func launch(name string, args ...string) bool {
	c := exec.Command(name, args...)
	if c.Start() != nil {
		return false
	}
	go c.Wait()
	return true
}
func openURL(u string) bool  { return launch("rundll32.exe", "url.dll,FileProtocolHandler", u) }
func openFiles() bool        { return launch("explorer.exe") }
func openApp(id string) bool { return launch("explorer.exe", `shell:AppsFolder\`+id) }

func indexApps() {
	for {
		out, err := hidden("powershell.exe", "-NoProfile", "-Command",
			"[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false; ConvertTo-Json -Compress @(Get-StartApps | Select-Object Name, AppID)").Output()
		var list []app
		if err == nil && json.Unmarshal(out, &list) == nil {
			setApps(list)
			fmt.Println("  Found", len(list), "apps on this laptop.")
		} else {
			fmt.Println("  Could not list the installed apps; websites still open.")
		}
		time.Sleep(30 * time.Minute)
	}
}

// ---------------------------------------------------------------- volume (Windows Core Audio)
type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	clsEnum  = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidEnum  = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidVol   = guid{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
	volJobs  = make(chan func())
	volStart sync.Once
)

type comObj struct{ vt *[32]uintptr }

func (o *comObj) call(i int, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vt[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...)
	return r
}

func withVolume(f func(v *comObj)) bool {
	volStart.Do(func() {
		go func() {
			runtime.LockOSThread()
			ole32.NewProc("CoInitializeEx").Call(0, 0)
			for j := range volJobs {
				j()
			}
		}()
	})
	done := make(chan bool)
	volJobs <- func() {
		ok := false
		defer func() { done <- ok }()
		var en, dev, vol *comObj
		if r, _, _ := ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsEnum)), 0, 23, uintptr(unsafe.Pointer(&iidEnum)), uintptr(unsafe.Pointer(&en))); r != 0 || en == nil {
			return
		}
		defer en.call(2)
		if en.call(4, 0, 1, uintptr(unsafe.Pointer(&dev))) != 0 || dev == nil {
			return
		}
		defer dev.call(2)
		if dev.call(3, uintptr(unsafe.Pointer(&iidVol)), 23, 0, uintptr(unsafe.Pointer(&vol))) != 0 || vol == nil {
			return
		}
		defer vol.call(2)
		f(vol)
		ok = true
	}
	return <-done
}

func getVolume() (int, bool, bool) {
	var l float32
	var m int32
	ok := withVolume(func(v *comObj) {
		v.call(9, uintptr(unsafe.Pointer(&l)))
		v.call(15, uintptr(unsafe.Pointer(&m)))
	})
	return int(math.Round(float64(l) * 100)), m != 0, ok
}
func setVolume(p int) bool {
	return withVolume(func(v *comObj) {
		v.call(7, uintptr(math.Float32bits(float32(max(0, min(100, p)))/100)), 0)
		v.call(14, 0, 0)
	})
}
func setMute(m bool) bool {
	x := uintptr(0)
	if m {
		x = 1
	}
	return withVolume(func(v *comObj) { v.call(14, x, 0) })
}

// ---------------------------------------------------------------- laptop stats
var (
	lastIdle, lastAll uint64
	statMu            sync.Mutex
	extra             = map[string]any{}
	wanted            time.Time
	sensing           bool
)

func getStats(more bool) map[string]any {
	statMu.Lock()
	defer statMu.Unlock()
	o := map[string]any{}
	var idle, kern, usr uint64
	kernel32.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&usr)))
	all := kern + usr // kernel time already includes idle time
	if lastAll > 0 && all > lastAll {
		o["cpu"] = int(math.Round(100 * (1 - float64(idle-lastIdle)/float64(all-lastAll))))
	}
	lastIdle, lastAll = idle, all
	var mem struct {
		size, load uint32
		_          [7]uint64
	}
	mem.size = uint32(unsafe.Sizeof(mem))
	kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&mem)))
	o["mem"] = int(mem.load)
	var bat struct {
		ac, flag, pct, saver byte
		_                    [2]uint32
	}
	kernel32.NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&bat)))
	if bat.pct <= 100 {
		o["bat"] = int(bat.pct)
	}
	var free, total, x uint64
	root, _ := syscall.UTF16PtrFromString(os.Getenv("SystemDrive") + `\`)
	kernel32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&x)))
	if total > 0 {
		o["disk"] = int(math.Round(100 * float64(total-free) / float64(total)))
	}
	if more { // graphics, heat and network need a slower helper, so it only runs while the tab shows them
		wanted = time.Now()
		if !sensing {
			sensing = true
			go sense()
		}
		for k, v := range extra {
			o[k] = v
		}
	}
	return o
}

func script(name string, body []byte) *exec.Cmd {
	f := filepath.Join(dir, name)
	os.WriteFile(f, append([]byte("\xef\xbb\xbf"), body...), 0o600)
	return hidden("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", f)
}

func sense() {
	c := script("sensors.ps1", sensorScript)
	defer func() { statMu.Lock(); sensing = false; statMu.Unlock() }()
	out, err := c.StdoutPipe()
	if err != nil || c.Start() != nil {
		time.Sleep(10 * time.Second)
		return
	}
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		m := map[string]any{}
		json.Unmarshal(sc.Bytes(), &m)
		statMu.Lock()
		extra = m
		old := time.Since(wanted) > 10*time.Second
		statMu.Unlock()
		if old {
			c.Process.Kill()
			break
		}
	}
	c.Wait()
}

func watchMedia() {
	for {
		c := script("media.ps1", mediaScript)
		out, err := c.StdoutPipe()
		if err == nil && c.Start() == nil {
			sc := bufio.NewScanner(out)
			sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
			for sc.Scan() {
				gotNow(sc.Bytes())
			}
			c.Process.Kill()
			c.Wait()
		}
		time.Sleep(10 * time.Second)
	}
}
