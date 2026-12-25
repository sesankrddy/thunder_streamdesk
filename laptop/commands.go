package main

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var sites = map[string]string{
	"youtube": "https://www.youtube.com", "claude": "https://claude.ai/new", "gmail": "https://mail.google.com",
	"drive": "https://drive.google.com", "google drive": "https://drive.google.com", "google": "https://www.google.com",
	"instagram": "https://www.instagram.com", "whatsapp": "https://web.whatsapp.com", "netflix": "https://www.netflix.com",
	"spotify": "https://open.spotify.com", "youtube music": "https://music.youtube.com", "discord": "https://discord.com/app",
	"chatgpt": "https://chatgpt.com", "github": "https://github.com", "maps": "https://maps.google.com", "x": "https://x.com",
	"twitter": "https://x.com", "facebook": "https://www.facebook.com", "linkedin": "https://www.linkedin.com",
	"amazon": "https://www.amazon.in", "prime video": "https://www.primevideo.com", "hotstar": "https://www.hotstar.com",
	"twitch": "https://www.twitch.tv", "reddit": "https://www.reddit.com", "canva": "https://www.canva.com",
}
var alias = map[string]string{
	"chrome": "google chrome", "edge": "microsoft edge", "browser": "microsoft edge", "vs code": "visual studio code",
	"vscode": "visual studio code", "my files": "files", "file explorer": "files", "explorer": "files", "cmd": "command prompt",
}
var shortcuts = map[string][]string{
	"desktop": {"win", "d"}, "show desktop": {"win", "d"}, "show the desktop": {"win", "d"}, "show my desktop": {"win", "d"},
	"screenshot": {"win", "shift", "s"}, "take a screenshot": {"win", "shift", "s"}, "take screenshot": {"win", "shift", "s"},
	"new tab": {"ctrl", "t"}, "open a new tab": {"ctrl", "t"}, "open new tab": {"ctrl", "t"}, "close tab": {"ctrl", "w"}, "close the tab": {"ctrl", "w"}, "close this tab": {"ctrl", "w"},
	"next tab": {"ctrl", "tab"}, "reopen tab": {"ctrl", "shift", "t"}, "refresh": {"f5"}, "reload": {"f5"}, "refresh the page": {"f5"}, "go back": {"alt", "left"},
	"full screen": {"f11"}, "fullscreen": {"f11"}, "go full screen": {"f11"}, "switch app": {"alt", "tab"}, "switch window": {"alt", "tab"},
	"close window": {"alt", "f4"}, "close the window": {"alt", "f4"}, "close this window": {"alt", "f4"}, "minimise": {"win", "down"}, "minimize": {"win", "down"}, "maximise": {"win", "up"}, "maximize": {"win", "up"},
	"copy": {"ctrl", "c"}, "paste": {"ctrl", "v"}, "undo": {"ctrl", "z"}, "save": {"ctrl", "s"}, "select all": {"ctrl", "a"}, "press enter": {"enter"},
}

var (
	reLead  = regexp.MustCompile(`(?i)^(hey |ok |okay )?(thunder|jarvis)?[, ]*(can you |could you )?(please )?`)
	reTail  = regexp.MustCompile(`(?i)( please| for me| on my laptop)?[ .!?]*$`)
	reSplit = regexp.MustCompile(`(?i)[, ]+(?:and then|then|and) +(open|launch|start|play|pause|resume|mute|unmute|volume|set|search|type|press|take|show|lock|next|skip|close|turn|go) `)
	reVol   = regexp.MustCompile(`(?i)^(?:set |turn )?(?:the )?volume (?:to |at )?(\d{1,3}) ?(?:%|percent)?$`)
	reWait  = regexp.MustCompile(`(?i)^wait (\d{1,2})`)
	reOpen  = regexp.MustCompile(`(?i)^(?:open|launch|start|go to)(?: up)? (?:the |my )?(.+?)(?: app| website)?$`)
	rePlay  = regexp.MustCompile(`(?i)^play (.+?)(?: (?:on|in) (youtube|spotify))?$`)
	reFind  = regexp.MustCompile(`(?i)^(?:search|google|look up)(?: the web| google)?(?: for)? (.+?)(?: on (youtube))?$`)
	reType  = regexp.MustCompile(`(?i)^type (.+)$`)
	rePress = regexp.MustCompile(`(?i)^press ([a-z0-9+ ]+)$`)
	reHost  = regexp.MustCompile(`(?i)^[a-z0-9-]+(\.[a-z0-9-]+)+(:\d+)?(/\S*)?$`)
)

func runCommand(t string) (bool, string) {
	t = strings.TrimSpace(t)
	if m := reType.FindStringSubmatch(t); m != nil { // keep the words exactly as given
		typeText(m[1])
		return true, "Typed it"
	}
	t = strings.TrimSpace(reTail.ReplaceAllString(reLead.ReplaceAllString(t, ""), ""))
	if at := reSplit.FindStringSubmatchIndex(t); at != nil {
		ok, msg := runCommand(t[:at[0]])
		if !ok {
			return ok, msg
		}
		time.Sleep(900 * time.Millisecond)
		ok2, msg2 := runCommand(t[at[2]:])
		return ok2, msg + ". " + msg2
	}
	low := strings.ToLower(t)
	if m := reVol.FindStringSubmatch(t); m != nil {
		v, _ := strconv.Atoi(m[1])
		if !setVolume(min(v, 100)) {
			return false, "Couldn't change the volume"
		}
		return true, "Volume " + strconv.Itoa(min(v, 100)) + "%"
	}
	if m := reWait.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		time.Sleep(time.Duration(min(n, 15)) * time.Second)
		return true, "Waited"
	}
	if ks, ok := shortcuts[low]; ok {
		return pressKeys(ks), strings.ToUpper(low[:1]) + low[1:]
	}
	playing, known := isPlaying()
	switch low {
	case "":
		return false, "I didn't catch that"
	case "volume up", "louder", "turn it up", "turn up the volume", "turn the volume up", "volume down", "quieter", "turn it down", "turn down the volume", "turn the volume down":
		v, _, ok := getVolume()
		if !ok {
			return false, "Couldn't change the volume"
		}
		d := 10
		if strings.Contains(low, "down") || low == "quieter" {
			d = -10
		}
		v = max(0, min(100, v+d))
		setVolume(v)
		return true, "Volume " + strconv.Itoa(v) + "%"
	case "mute", "mute the laptop", "mute laptop", "mute it":
		return setMute(true), "Muted"
	case "unmute", "unmute the laptop", "sound on":
		return setMute(false), "Sound on"
	case "toggle mute":
		_, m, _ := getVolume()
		if m {
			return setMute(false), "Sound on"
		}
		return setMute(true), "Muted"
	case "play or pause", "play pause":
		return pressKeys([]string{"playpause"}), "Play or pause"
	case "pause", "stop", "pause music", "pause the music", "stop the music", "stop music", "pause the song", "pause the video":
		if known && !playing {
			return true, "Already paused"
		}
		return pressKeys([]string{"playpause"}), "Paused"
	case "play", "resume", "play music", "play the music", "play my music", "play the song", "resume the music", "continue":
		if playing {
			return true, "Already playing"
		}
		return pressKeys([]string{"playpause"}), "Playing"
	case "next", "skip", "next song", "skip this song", "play the next song", "play next song", "skip song":
		return pressKeys([]string{"next"}), "Next song"
	case "previous", "previous song", "last song", "play the previous song":
		return pressKeys([]string{"previous"}), "Previous song"
	case "lock", "lock laptop", "lock the laptop", "lock my laptop", "lock the computer":
		return lockLaptop(), "Laptop locked"
	case "what time is it", "what's the time", "time":
		return true, "It's " + time.Now().Format("3:04 PM")
	case "music", "open music", "open my music":
		return openThing("spotify")
	}
	if m := rePress.FindStringSubmatch(t); m != nil {
		ks := strings.FieldsFunc(strings.ToLower(m[1]), func(r rune) bool { return r == '+' || r == ' ' })
		if pressKeys(ks) {
			return true, "Pressed " + strings.Join(ks, " + ")
		}
		return false, "I don't know those keys"
	}
	if m := reFind.FindStringSubmatch(t); m != nil {
		if m[2] != "" {
			return openURL("https://www.youtube.com/results?search_query=" + url.QueryEscape(m[1])), "Searching YouTube for " + m[1]
		}
		return openURL("https://www.google.com/search?q=" + url.QueryEscape(m[1])), "Searching for " + m[1]
	}
	if m := rePlay.FindStringSubmatch(t); m != nil {
		if strings.EqualFold(m[2], "spotify") {
			return openURL("https://open.spotify.com/search/" + url.PathEscape(m[1])), "Here's " + m[1] + " on Spotify"
		}
		return openURL("https://www.youtube.com/results?search_query=" + url.QueryEscape(m[1])), "Here's " + m[1] + " on YouTube"
	}
	if m := reOpen.FindStringSubmatch(t); m != nil {
		return openThing(m[1])
	}
	return false, "I don't know how to do that yet"
}

func openThing(name string) (bool, string) {
	name = strings.TrimSpace(name)
	low := strings.ToLower(name)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		u, err := url.Parse(name)
		if err != nil || u.Host == "" {
			return false, "That link doesn't look right"
		}
		return openURL(u.String()), "Opening " + u.Host
	}
	if a, ok := alias[low]; ok {
		low = a
	}
	if low == "files" {
		return openFiles(), "Opening your files"
	}
	title := strings.ToUpper(name[:1]) + name[1:]
	if n, id := matchApp(low, true); id != "" {
		return openApp(id), "Opening " + n
	}
	if s, ok := sites[low]; ok {
		return openURL(s), "Opening " + title
	}
	if reHost.MatchString(name) {
		return openURL("https://" + name), "Opening " + name
	}
	if n, id := matchApp(low, false); id != "" {
		return openApp(id), "Opening " + n
	}
	return false, "Couldn't find " + name + " on your laptop"
}

// ---------------------------------------------------------------- installed apps
type app struct{ Name, AppID string }

var (
	apps   []app
	appsMu sync.Mutex
)

func setApps(list []app) {
	keep := list[:0]
	for _, a := range list {
		l := strings.ToLower(a.Name)
		if a.Name == "" || a.AppID == "" || strings.Contains(l, "uninstall") || strings.Contains(l, "readme") {
			continue
		}
		keep = append(keep, a)
	}
	sort.Slice(keep, func(i, j int) bool { return strings.ToLower(keep[i].Name) < strings.ToLower(keep[j].Name) })
	appsMu.Lock()
	apps = keep
	appsMu.Unlock()
}

func appNames() []string {
	appsMu.Lock()
	defer appsMu.Unlock()
	out := make([]string, 0, len(apps))
	for _, a := range apps {
		out = append(out, a.Name)
	}
	return out
}

// exact name first; otherwise the shortest name that has the words in it
func matchApp(low string, exact bool) (string, string) {
	appsMu.Lock()
	defer appsMu.Unlock()
	best := app{}
	for _, a := range apps {
		l := strings.ToLower(a.Name)
		if l == low {
			return a.Name, a.AppID
		}
		if !exact && len(low) > 2 && strings.Contains(" "+l, " "+low) && (best.Name == "" || len(a.Name) < len(best.Name)) {
			best = a
		}
	}
	return best.Name, best.AppID
}

func isPlaying() (bool, bool) {
	nowMu.Lock()
	defer nowMu.Unlock()
	return now.Playing, nowSet && now.Title != ""
}
