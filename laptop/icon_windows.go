package main

// The small icon near the clock: Thunder has no window, so this is where you see it, get the code and quit.

import (
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

//go:embed thunder.ico
var iconFile []byte

var (
	shell32     = syscall.NewLazyDLL("shell32.dll")
	pNotify     = shell32.NewProc("Shell_NotifyIconW")
	pDefProc    = user32.NewProc("DefWindowProcW")
	pPost       = user32.NewProc("PostMessageW")
	pFind       = user32.NewProc("FindWindowW")
	pMessageBox = user32.NewProc("MessageBoxW")
	pAppend     = user32.NewProc("AppendMenuW")
	hwnd        uintptr
	taskbarNew  uintptr
	boxOpen     atomic.Bool
	nid         notifyIcon
	texts       sync.Map
)

const (
	className = "ThunderStreamDesk"
	msgIcon   = 0x8001
	msgShow   = 0x8002
	msgTip    = 0x8003
	runKey    = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
)

type notifyIcon struct {
	size               uint32
	hwnd               uintptr
	id, flags, message uint32
	icon               uintptr
	tip                [128]uint16
	state, stateMask   uint32
	info               [256]uint16
	version            uint32
	title              [64]uint16
	infoFlags          uint32
	guid               guid
	balloonIcon        uintptr
}
type wndClass struct {
	size, style          uint32
	proc                 uintptr
	clsExtra, wndExtra   int32
	inst, icon, cursor   uintptr
	brush                uintptr
	menuName, className_ *uint16
	iconSm               uintptr
}
type winMsg struct {
	hwnd   uintptr
	msg    uint32
	w, l   uintptr
	time   uint32
	x, y   int32
	unused uint32
}

func init() { runtime.LockOSThread() } // Windows sends messages to the thread that made the window

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// ptr gives Windows a text and keeps it in memory for good, so it can't vanish during the call.
func ptr(s string) uintptr {
	p, ok := texts.Load(s)
	if !ok {
		p, _ = texts.LoadOrStore(s, u16(s))
	}
	return uintptr(unsafe.Pointer(p.(*uint16)))
}

func put(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	clear(dst)
	copy(dst[:len(dst)-1], u)
}

func box(text string, flags uintptr) uintptr {
	t, c := u16(text), u16("Thunder")
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags|0x10000|0x40000)
	runtime.KeepAlive(t)
	runtime.KeepAlive(c)
	return r
}

func showInfo() {
	if !boxOpen.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer boxOpen.Store(false)
		box("Thunder is running in the background.\n\n"+info()+
			"\n\nYou can close this box. Thunder keeps working.\nTo see it again or to quit, use the Thunder icon near the clock (look under the ^ arrow).", 0x40)
	}()
}

func alreadyRunning() {
	if h, _, _ := pFind.Call(ptr(className), 0); h != 0 {
		pPost.Call(h, msgShow, 0, 0)
		return
	}
	box("An older Thunder is still open. Close its black window, then start Thunder again.", 0x30)
}

func startsWithWindows() bool {
	return hidden("reg.exe", "query", runKey, "/v", "Thunder").Run() == nil
}
func toggleStart() {
	if startsWithWindows() {
		hidden("reg.exe", "delete", runKey, "/v", "Thunder", "/f").Run()
		return
	}
	exe, err := os.Executable()
	if err != nil || strings.Contains(strings.ToLower(exe), `\temp\`) {
		box("First extract Thunder from the zip into a normal folder, then try again.", 0x30)
		return
	}
	if hidden("reg.exe", "add", runKey, "/v", "Thunder", "/t", "REG_SZ", "/d", `"`+exe+`" quiet`, "/f").Run() != nil {
		box("Windows did not allow that change.", 0x30)
	}
}

func menu() {
	m, _, _ := user32.NewProc("CreatePopupMenu").Call()
	check := uintptr(0)
	if startsWithWindows() {
		check = 8
	}
	pAppend.Call(m, 0, 1, ptr("Show pairing code"))
	pAppend.Call(m, check, 2, ptr("Start with Windows"))
	pAppend.Call(m, 0, 3, ptr("Make a new pairing code"))
	pAppend.Call(m, 0x800, 0, 0)
	pAppend.Call(m, 0, 4, ptr("Quit Thunder"))
	var at struct{ x, y int32 }
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&at)))
	user32.NewProc("SetForegroundWindow").Call(hwnd)
	pick, _, _ := user32.NewProc("TrackPopupMenu").Call(m, 0x102, uintptr(at.x), uintptr(at.y), 0, hwnd, 0)
	pPost.Call(hwnd, 0, 0, 0)
	user32.NewProc("DestroyMenu").Call(m)
	switch pick {
	case 1:
		showInfo()
	case 2:
		go toggleStart()
	case 3:
		go func() {
			if box("Make a new pairing code? You will have to type it on the tab again.", 0x24) == 6 {
				changeCode()
				showInfo()
			}
		}()
	case 4:
		user32.NewProc("DestroyWindow").Call(hwnd)
	}
}

func setTip() {
	t := "Thunder: waiting for the tab"
	if anyone() {
		t = "Thunder: tab connected"
	}
	put(nid.tip[:], t)
}
func addIcon()     { setTip(); pNotify.Call(0, uintptr(unsafe.Pointer(&nid))) }
func refreshIcon() { pPost.Call(hwnd, msgTip, 0, 0) }

func onMessage(h, msg, w, l uintptr) uintptr {
	switch {
	case msg == msgIcon && l&0xFFFF == 0x202: // left click
		showInfo()
	case msg == msgIcon && l&0xFFFF == 0x205: // right click
		menu()
	case msg == msgShow:
		showInfo()
	case msg == msgTip:
		setTip()
		pNotify.Call(1, uintptr(unsafe.Pointer(&nid)))
	case msg == 2: // window destroyed: quit
		pNotify.Call(2, uintptr(unsafe.Pointer(&nid)))
		user32.NewProc("PostQuitMessage").Call(0)
	case taskbarNew != 0 && msg == taskbarNew: // Explorer restarted
		addIcon()
	default:
		r, _, _ := pDefProc.Call(h, msg, w, l)
		return r
	}
	return 0
}

func runIcon(show bool) {
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	name := u16(className)
	wc := wndClass{proc: syscall.NewCallback(onMessage), inst: inst, className_: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), ptr("Thunder"), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		say("No window, so no icon near the clock")
		box("Thunder could not add its icon near the clock, so it will close.", 0x10)
		return
	}
	taskbarNew, _, _ = user32.NewProc("RegisterWindowMessageW").Call(ptr("TaskbarCreated"))
	f := filepath.Join(dir, "thunder.ico")
	os.WriteFile(f, iconFile, 0o600)
	ico, _, _ := user32.NewProc("LoadImageW").Call(0, ptr(f), 1, 0, 0, 0x10|0x40)
	if ico == 0 {
		ico, _, _ = user32.NewProc("LoadIconW").Call(0, 32512)
	}
	nid = notifyIcon{hwnd: hwnd, id: 1, flags: 7, message: msgIcon, icon: ico}
	nid.size = uint32(unsafe.Sizeof(nid))
	addIcon()
	if show {
		showInfo()
	}
	var m winMsg
	get, tr, dis := user32.NewProc("GetMessageW"), user32.NewProc("TranslateMessage"), user32.NewProc("DispatchMessageW")
	for {
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			releaseButton()
			return
		}
		tr.Call(uintptr(unsafe.Pointer(&m)))
		dis.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// ---------------------------------------------------------------- helper scripts must never outlive Thunder
var job uintptr

func init() {
	job, _, _ = kernel32.NewProc("CreateJobObjectW").Call(0, 0)
	var lim struct { // JOBOBJECT_EXTENDED_LIMIT_INFORMATION, 144 bytes
		_     [2]int64
		flags uint32
		_     [124]byte
	}
	lim.flags = 0x2000 // kill on close
	kernel32.NewProc("SetInformationJobObject").Call(job, 9, uintptr(unsafe.Pointer(&lim)), unsafe.Sizeof(lim))
}

func dieWithMe(pid int) {
	if h, err := syscall.OpenProcess(0x0101, false, uint32(pid)); err == nil {
		kernel32.NewProc("AssignProcessToJobObject").Call(job, uintptr(h))
		syscall.CloseHandle(h)
	}
}

// The first version could leave its music helper running after its window was closed.
func stopOldHelpers() {
	hidden("powershell.exe", "-NoProfile", "-Command",
		`Get-CimInstance Win32_Process -Filter "Name='powershell.exe'" | Where-Object { $_.CommandLine -like '*\Thunder\media.ps1*' -or $_.CommandLine -like '*\Thunder\sensors.ps1*' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }`).Run()
}
