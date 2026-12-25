//go:build !windows

package main

// Test build: writes down what it would do.
import (
	"fmt"
	"os"
	"strings"
	"time"
)

var tv, tm = 40, false

func note(a ...any) bool {
	f, _ := os.OpenFile("/tmp/thunder-actions.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintln(f, a...)
	f.Close()
	return true
}
func moveMouse(x, y int)           { note("move", x, y) }
func scrollMouse(y int)            { note("scroll", y) }
func clickMouse(r bool, n int)     { note("click", r, n) }
func pressButton()                 { note("down") }
func releaseButton()               { note("up") }
func typeText(s string)            { note("text", s) }
func pressKeys(k []string) bool    { note("keys", strings.Join(k, "+")); return true }
func lockLaptop() bool             { return note("lock") }
func openURL(u string) bool        { return note("url", u) }
func openFiles() bool              { return note("files") }
func openApp(id string) bool       { return note("app", id) }
func getVolume() (int, bool, bool) { return tv, tm, true }
func setVolume(v int) bool         { tv = v; return note("vol", v) }
func setMute(m bool) bool          { tm = m; return note("mute", m) }
func getStats(w bool) map[string]any {
	return map[string]any{"cpu": 37, "mem": 61, "disk": 48, "bat": 77, "gpu": 22, "net": 12}
}
func indexApps() {
	setApps([]app{{"Google Chrome", "Chrome"}, {"WhatsApp", "wa"}, {"Steam", "steam"}, {"Notepad", "np"}, {"Uninstall X", "u"}})
}
func watchMedia() {
	for {
		if b, e := os.ReadFile("/tmp/thunder-now.json"); e == nil {
			gotNow(b)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func refreshIcon()    {}
func alreadyRunning() { fmt.Println("already running") }
func runIcon(bool)    { fmt.Println(info()); select {} }
