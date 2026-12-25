// Thunder laptop program: the tab connects here over Wi-Fi and this does the clicks, typing and app opening.
package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	port     = 47654
	findPort = 47655
	letters  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

type config struct{ Code string }

var (
	dir  string
	key  []byte
	code string
)

// say writes a line to the log file (there is no window to print to).
func say(a ...any) {
	line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintln(a...)
	f := filepath.Join(dir, "log.txt")
	if st, err := os.Stat(f); err == nil && st.Size() > 200_000 {
		os.Remove(f)
	}
	if o, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		o.WriteString(line)
		o.Close()
	}
}

// useCode makes c the pairing code from now on.
func useCode(c string) error {
	k, err := pbkdf2.Key(sha256.New, c, []byte("thunder-v1"), 3000, 32)
	if err != nil {
		return err
	}
	clientsMu.Lock()
	code, key = c, k
	clientsMu.Unlock()
	return nil
}

// changeCode makes a new code and disconnects every tab that used the old one.
func changeCode() {
	useCode(loadConfig(true).Code)
	clientsMu.Lock()
	list := make([]*client, 0, len(clients))
	for c := range clients {
		list = append(list, c)
	}
	clientsMu.Unlock()
	for _, c := range list {
		c.ws.Close()
	}
}

// info is what the pairing window shows.
func info() string {
	clientsMu.Lock()
	c, n := code, len(clients)
	clientsMu.Unlock()
	away, state := "not set up (install Tailscale on the laptop and the tab)", "No tab connected yet"
	for _, a := range myAddresses() {
		if isAway(net.ParseIP(a)) {
			away = "ready (Tailscale is on)"
		}
	}
	if n > 0 {
		state = "Tab connected"
	}
	return "Pairing code:  " + c[:5] + " " + c[5:] + "\nLaptop address:  " + strings.Join(myAddresses(), "  or  ") +
		"\nAway from home:  " + away + "\n\n" + state
}

func newCode() string {
	b := make([]byte, 10)
	rand.Read(b)
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b)
}

func loadConfig(reset bool) config {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	dir = filepath.Join(base, "Thunder")
	os.MkdirAll(dir, 0o700)
	f := filepath.Join(dir, "config.json")
	var c config
	if raw, err := os.ReadFile(f); err == nil {
		json.Unmarshal(raw, &c)
	}
	if len(c.Code) != 10 || reset {
		c.Code = newCode()
		raw, _ := json.Marshal(c)
		if err := os.WriteFile(f, raw, 0o600); err != nil {
			say("Could not save the pairing code:", err)
		}
	}
	return c
}

func mac(k []byte, s string) []byte {
	h := hmac.New(sha256.New, k)
	h.Write([]byte(s))
	return h.Sum(nil)
}
func hexMac(k []byte, s string) string { return hex.EncodeToString(mac(k, s)) }

// ---------------------------------------------------------------- one connected tab
type client struct {
	ws   *websocket.Conn
	mu   sync.Mutex
	sess []byte
	out  int
	in   int
}

func crypt(sess []byte, way string, n int, data []byte) []byte {
	res := make([]byte, len(data))
	for i := 0; i < len(data); i += 32 {
		block := mac(sess, "e"+way+"|"+strconv.Itoa(n)+"|"+strconv.Itoa(i/32))
		for j := 0; j < 32 && i+j < len(data); j++ {
			res[i+j] = data[i+j] ^ block[j]
		}
	}
	return res
}

func (c *client) send(v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.out++
	ct := base64.StdEncoding.EncodeToString(crypt(c.sess, "s", c.out, raw))
	tag := hexMac(c.sess, "ms|"+strconv.Itoa(c.out)+"|"+ct)
	c.ws.SetWriteDeadline(time.Now().Add(8 * time.Second))
	if c.ws.WriteJSON([]any{c.out, ct, tag}) != nil {
		c.ws.Close()
	}
}

func (c *client) open(raw []byte) ([]byte, bool) {
	var parts []json.RawMessage
	var n int
	var ct, tag string
	if json.Unmarshal(raw, &parts) != nil || len(parts) != 3 || json.Unmarshal(parts[0], &n) != nil ||
		json.Unmarshal(parts[1], &ct) != nil || json.Unmarshal(parts[2], &tag) != nil {
		return nil, false
	}
	if n <= c.in || !hmac.Equal([]byte(tag), []byte(hexMac(c.sess, "mc|"+strconv.Itoa(n)+"|"+ct))) {
		return nil, false
	}
	c.in = n
	data, err := base64.StdEncoding.DecodeString(ct)
	if err != nil {
		return nil, false
	}
	return crypt(c.sess, "c", n, data), true
}

var (
	clients   = map[*client]bool{}
	clientsMu sync.Mutex
	fails     = map[string]int{}
	blocked   = map[string]time.Time{}
)

func broadcast(v any) {
	clientsMu.Lock()
	list := make([]*client, 0, len(clients))
	for c := range clients {
		list = append(list, c)
	}
	clientsMu.Unlock()
	for _, c := range list {
		c.send(v)
	}
}
func anyone() bool { clientsMu.Lock(); defer clientsMu.Unlock(); return len(clients) > 0 }

type message struct {
	Op   string   `json:"op"`
	ID   int      `json:"id"`
	T    string   `json:"t"`
	X    float64  `json:"x"`
	Y    float64  `json:"y"`
	Mods []string `json:"mods"`
	Want bool     `json:"want"`
}
type obj = map[string]any

var upgrader = websocket.Upgrader{ReadBufferSize: 4096, WriteBufferSize: 8192, CheckOrigin: func(*http.Request) bool { return true }}

func serve(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	clientsMu.Lock()
	wait, key := time.Now().Before(blocked[ip]), key
	clientsMu.Unlock()
	if wait {
		http.Error(w, "too many wrong codes, wait a minute", http.StatusTooManyRequests)
		return
	}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(64 * 1024)
	nb := make([]byte, 16)
	rand.Read(nb)
	sn := hex.EncodeToString(nb)
	name, _ := os.Hostname()
	if ws.WriteJSON(obj{"hello": sn, "name": name}) != nil {
		return
	}
	var hi struct{ Hello, M string }
	ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	if ws.ReadJSON(&hi) != nil {
		return
	}
	if len(hi.Hello) < 16 || len(hi.Hello) > 64 || !hmac.Equal([]byte(hi.M), []byte(hexMac(key, "c|"+sn+"|"+hi.Hello))) {
		clientsMu.Lock()
		fails[ip]++
		if fails[ip] >= 5 {
			fails[ip] = 0
			blocked[ip] = time.Now().Add(time.Minute)
		}
		clientsMu.Unlock()
		ws.WriteJSON(obj{"bad": true})
		say("A device tried a wrong code:", ip)
		return
	}
	if ws.WriteJSON(obj{"ok": hexMac(key, "s|"+sn+"|"+hi.Hello)}) != nil {
		return
	}
	c := &client{ws: ws, sess: mac(key, "k|"+sn+"|"+hi.Hello)}
	clientsMu.Lock()
	fails[ip] = 0
	clients[c] = true
	clientsMu.Unlock()
	say("Tab connected:", ip)
	refreshIcon()
	defer func() {
		clientsMu.Lock()
		delete(clients, c)
		clientsMu.Unlock()
		releaseButton()
		say("Tab disconnected:", ip)
		refreshIcon()
	}()
	c.send(obj{"ev": "hi", "name": name, "addrs": myAddresses()})
	if v, m, ok := getVolume(); ok {
		c.send(obj{"ev": "vol", "v": v, "mute": m})
	}
	if n := lastNow(true); n != nil {
		c.send(n)
	}
	jobs := make(chan message, 16) // commands run in order, beside the mouse
	defer close(jobs)
	go func() {
		for d := range jobs {
			ok, msg := runCommand(d.T)
			c.send(obj{"re": d.ID, "ok": ok, "msg": msg})
		}
	}()
	for {
		ws.SetReadDeadline(time.Now().Add(40 * time.Second)) // the tab pings every 10 s
		_, raw, err := ws.ReadMessage()
		if err != nil {
			return
		}
		plain, good := c.open(raw)
		if !good {
			return
		}
		var d message
		if json.Unmarshal(plain, &d) != nil {
			continue
		}
		switch d.Op {
		case "ping":
			c.send(obj{"ev": "pong"})
		case "cmd":
			if len(d.T) > 600 {
				d.T = d.T[:600]
			}
			select {
			case jobs <- d:
			default:
				c.send(obj{"re": d.ID, "ok": false, "msg": "Still busy with the last ones"})
			}
		case "move":
			moveMouse(int(clamp(d.X, 2000)), int(clamp(d.Y, 2000)))
		case "scroll":
			scrollMouse(int(clamp(d.Y, 3000)))
		case "click":
			clickMouse(d.T == "right", int(d.X))
		case "down":
			pressButton()
		case "up":
			releaseButton()
		case "text":
			if len(d.T) <= 600 {
				typeText(d.T)
			}
		case "key":
			pressKeys(append(append([]string{}, d.Mods...), d.T))
		case "vol":
			setVolume(int(d.X))
		case "stats":
			c.send(obj{"ev": "stats", "s": getStats(d.Want)})
		case "apps":
			c.send(obj{"ev": "apps", "a": appNames()})
		}
	}
}

func clamp(v, m float64) float64 { return max(-m, min(m, v)) }

// ---------------------------------------------------------------- what is playing
type nowT struct {
	Title   string  `json:"title"`
	Artist  string  `json:"artist"`
	Playing bool    `json:"playing"`
	Pos     float64 `json:"pos"`
	Dur     float64 `json:"dur"`
	Art     string  `json:"art"`
}

var (
	now    nowT
	nowAt  time.Time
	nowSet bool
	nowMu  sync.Mutex
)

func lastNow(art bool) obj {
	nowMu.Lock()
	defer nowMu.Unlock()
	if !nowSet {
		return nil
	}
	pos := now.Pos
	if now.Playing {
		pos += time.Since(nowAt).Seconds()
	}
	o := obj{"ev": "now", "title": now.Title, "artist": now.Artist, "playing": now.Playing, "pos": pos, "dur": now.Dur}
	if art {
		o["art"] = now.Art
	}
	return o
}

func gotNow(line []byte) {
	var n nowT
	if json.Unmarshal(line, &n) != nil {
		return
	}
	nowMu.Lock()
	same := nowSet && n.Title == now.Title && n.Artist == now.Artist
	if same && n.Art == "" {
		n.Art = now.Art
	}
	drift := n.Pos - now.Pos
	if now.Playing {
		drift -= time.Since(nowAt).Seconds()
	}
	newArt := !same || n.Art != now.Art
	send := newArt || n.Playing != now.Playing || drift > 3 || drift < -3
	now, nowAt, nowSet = n, time.Now(), true
	nowMu.Unlock()
	if send {
		broadcast(lastNow(newArt))
	}
}

// ---------------------------------------------------------------- finding the laptop on the Wi-Fi
func answerFinder() {
	pc, err := net.ListenPacket("udp4", ":"+strconv.Itoa(findPort))
	if err != nil {
		return
	}
	buf := make([]byte, 64)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if string(buf[:n]) == "THUNDER?" {
			pc.WriteTo([]byte("THUNDER!"+strconv.Itoa(port)), from)
		}
	}
}

// Tailscale gives each device an address from 100.64.0.0/10; it works from any network.
func isAway(ip net.IP) bool { v := ip.To4(); return v != nil && v[0] == 100 && v[1]&0xC0 == 64 }

func myAddresses() []string {
	var out []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && (n.IP.IsPrivate() || isAway(n.IP)) {
				out = append(out, n.IP.String())
			}
		}
	}
	return out
}

func main() {
	quiet := len(os.Args) > 1 && os.Args[1] == "quiet" // started by Windows at sign-in
	if err := useCode(loadConfig(false).Code); err != nil {
		say(err)
		return
	}
	ln, err := net.Listen("tcp4", ":"+strconv.Itoa(port))
	if err != nil {
		alreadyRunning()
		return
	}
	say("Thunder started")
	go answerFinder()
	go indexApps()
	go watchMedia()
	go func() { // tell the tab when the volume is changed on the laptop
		lv, lm := -1, false
		for {
			time.Sleep(1500 * time.Millisecond)
			if !anyone() {
				continue
			}
			if v, m, ok := getVolume(); ok && (v != lv || m != lm) {
				lv, lm = v, m
				broadcast(obj{"ev": "vol", "v": v, "mute": m})
			}
		}
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", serve)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { say(srv.Serve(ln)) }()
	runIcon(!quiet) // stays here until Quit
}
