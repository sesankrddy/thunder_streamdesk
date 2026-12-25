package main

import (
	"os"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	indexApps()
	for in, want := range map[string]string{
		"open chrome": "app Chrome", "Hey Thunder, open YouTube please.": "url https://www.youtube.com", "open claude": "url https://claude.ai/new",
		"open whatsapp": "app wa", "volume 85": "vol 85", "set the volume to 20 percent": "vol 20", "open notes.example.com/a": "url https://notes.example.com/a",
		"play lofi beats": "url https://www.youtube.com/results?search_query=lofi+beats", "play the next song": "keys next", "take a screenshot": "keys win+shift+s",
		"press ctrl+shift+t": "keys ctrl+shift+t", "type Hello, World.": "text Hello, World.", "open steam and play lofi": "app steam\nurl https://www.youtube.com/results?search_query=lofi",
		"search for cats on youtube": "url https://www.youtube.com/results?search_query=cats", "open files": "files", "lock the laptop": "lock", "open file:///c:/x.exe": "", "make tea": ""} {
		os.Remove("/tmp/thunder-actions.log")
		ok, msg := runCommand(in)
		b, _ := os.ReadFile("/tmp/thunder-actions.log")
		got := strings.TrimSpace(string(b))
		if got != want || ok != (want != "") {
			t.Errorf("%q -> %q (%v %s), want %q", in, got, ok, msg, want)
		}
	}
}
