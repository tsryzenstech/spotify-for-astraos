// The engine of Spotify (for astraOS) on a phone: go-librespot, started, kept and asked, in lines of JSON.
//
// {"id": 1, "do": "get", "p": "/library/playlists", "q": {…}} comes in, {"id": 1, "is": …} or {"id": 1, "wrong": "…"}
// goes out, and {"on": "…", "is": …} whenever something happens by itself: the same as bin/engine.py on a computer.
// The same program is the helper and, with "daemon" as its first word, go-librespot itself (GNU GPL 3).
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

const agent = "astraOS/27"

var (
	home, store, name string
	rate              = 320
	out               sync.Mutex
	outside           = &http.Client{Timeout: 20 * time.Second}
)

type obj = map[string]any

func say(m obj) {
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	out.Lock()
	defer out.Unlock()
	if _, err := os.Stdout.Write(append(b, '\n')); err != nil {
		os.Exit(0)
	}
}

// player is go-librespot: a process, its socket, and what it tells by itself.
type player struct {
	sync.Mutex
	cmd     *exec.Cmd
	leaving bool
	ready   bool
	falls   []time.Time
	last    string
	client  *http.Client
}

var p = &player{}

func (p *player) socket() string { return filepath.Join(home, "s") }

func (p *player) begin() {
	p.Lock()
	defer p.Unlock()
	_ = os.MkdirAll(home, 0o700)
	_ = os.MkdirAll(store, 0o700)
	sock := p.socket()
	c := obj{"credentials": obj{"type": "device_auth"}, "zeroconf_enabled": false, "device_name": name, "device_type": "smartphone",
		"audio_backend": "aaudio", "bitrate": rate, "volume_steps": 100, "initial_volume": 100, "log_disable_timestamp": true,
		"server":   obj{"enabled": true, "address": "unix:" + sock, "port": 0, "allow_origin": "", "image_size": "large"},
		"search":   obj{"enabled": true},
		"metadata": obj{"enabled": true, "context_sweep": false, "max_tracks": 2000},
		"cache":    obj{"enabled": true, "dir": store, "size_limit": "1GB"}}
	b, _ := json.Marshal(c) // (JSON is YAML too)
	if err := os.WriteFile(filepath.Join(home, "config.yml"), b, 0o600); err != nil {
		say(obj{"on": "broken", "is": err.Error()})
		return
	}
	p.ready, p.last = false, ""
	p.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", sock)
	}}}
	self, err := os.Executable()
	if err != nil {
		self = os.Args[0]
	}
	cmd := exec.Command(self, "daemon", "--config_dir", home)
	cmd.Env = append(os.Environ(), "HOME="+home)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	said, err := cmd.StderrPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		say(obj{"on": "broken", "is": err.Error()})
		return
	}
	p.cmd = cmd
	go p.hear(cmd, said)
	go p.wait(cmd)
}

var fault = regexp.MustCompile(`msg="?([^"]*)"?(?: error="?(.*?)"?$)?`)

func (p *player) hear(cmd *exec.Cmd, r io.Reader) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64<<10), 1<<20)
	for s.Scan() {
		l := s.Text()
		if !strings.Contains(l, "level=fatal") && !strings.Contains(l, "level=error") && !strings.Contains(l, "panic") {
			continue
		}
		if m := fault.FindStringSubmatch(l); m != nil {
			l = strings.Trim(m[1]+": "+m[2], ": ")
		}
		p.Lock()
		p.last = l[:min(300, len(l))]
		p.Unlock()
	}
	_, _ = io.Copy(io.Discard, r)
	_ = cmd.Wait()
	p.Lock()
	if p.cmd != cmd || p.leaving {
		p.Unlock()
		return
	}
	p.cmd, p.ready = nil, false
	var l []time.Time
	for _, t := range p.falls {
		if time.Since(t) < 90*time.Second {
			l = append(l, t)
		}
	}
	p.falls = append(l, time.Now())
	n, last := len(p.falls), p.last
	p.Unlock()
	if n > 5 {
		if last == "" {
			last = "go-librespot stops again and again"
		}
		say(obj{"on": "broken", "is": last})
		return
	}
	say(obj{"on": "state", "is": obj{"at": "wait", "why": last}})
	time.Sleep(min(8*time.Second, time.Duration(n)*1500*time.Millisecond))
	p.Lock()
	again := p.cmd == nil && !p.leaving
	p.Unlock()
	if again {
		p.begin()
	}
}

func (p *player) is(cmd *exec.Cmd) bool { p.Lock(); defer p.Unlock(); return p.cmd == cmd }

func text(m any, k string) string { o, _ := m.(obj); s, _ := o[k].(string); return s }

// wait says until somebody is signed in which code there is, and then tells what happens.
func (p *player) wait(cmd *exec.Cmd) {
	told := ""
	for p.is(cmd) {
		if s, err := p.ask("GET", "/status", nil, nil); err == nil && text(s, "username") != "" {
			p.Lock()
			p.ready, p.falls = true, nil
			p.Unlock()
			say(obj{"on": "state", "is": obj{"at": "in", "who": text(s, "username"), "status": s}})
			break
		}
		if c, err := p.ask("GET", "/auth/code", nil, nil); err == nil && text(c, "code") != "" && text(c, "code") != told {
			told = text(c, "code")
			say(obj{"on": "state", "is": obj{"at": "pair", "url": text(c, "url"), "code": told}})
		}
		time.Sleep(800 * time.Millisecond)
	}
	for p.is(cmd) {
		p.events(cmd)
		time.Sleep(600 * time.Millisecond)
	}
}

func (p *player) events(cmd *exec.Cmd) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	c, _, err := websocket.Dial(ctx, "http://spotify/events", &websocket.DialOptions{HTTPClient: p.client})
	if err != nil {
		return
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(8 << 20)
	say(obj{"on": "again", "is": true})
	for p.is(cmd) {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var e struct {
			Type string `json:"type"`
			Data any    `json:"data"`
		}
		if json.Unmarshal(b, &e) == nil {
			say(obj{"on": e.Type, "is": e.Data})
		}
	}
}

func (p *player) ask(how, path string, q url.Values, body any) (any, error) {
	p.Lock()
	c, on := p.client, p.cmd != nil
	p.Unlock()
	if !on {
		return nil, errors.New("The player is not running")
	}
	u := "http://spotify" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var b io.Reader
	if how == "POST" {
		if body == nil {
			body = obj{}
		}
		j, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		b = bytes.NewReader(j)
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	r, err := http.NewRequestWithContext(ctx, how, u, b)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	a, err := c.Do(r)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("timed out")
		}
		return nil, err
	}
	defer func() { _ = a.Body.Close() }()
	t, err := io.ReadAll(io.LimitReader(a.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if a.StatusCode >= 300 {
		return nil, fmt.Errorf("%d %s", a.StatusCode, strings.TrimSpace(string(t[:min(300, len(t))])))
	}
	if len(bytes.TrimSpace(t)) == 0 {
		return nil, nil
	}
	var v any
	if json.Unmarshal(t, &v) != nil {
		return nil, nil
	}
	return v, nil
}

func (p *player) end() {
	p.Lock()
	cmd := p.cmd
	p.cmd = nil
	p.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	for i := 0; i < 40; i++ { // (hear() waits for its end)
		if cmd.Process.Signal(syscall.Signal(0)) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
}

func fetch(u string, most int64) ([]byte, int, error) {
	r, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, 0, err
	}
	r.Header.Set("User-Agent", agent)
	a, err := outside.Do(r)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = a.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(a.Body, most))
	return b, a.StatusCode, err
}

// tint is the colour of a cover: the strongest one in it, neither too light nor too dark to write on.
func tint(u string) (any, error) {
	if !strings.HasPrefix(u, "https://") {
		return nil, nil
	}
	b, _, err := fetch(u, 4<<20)
	if err != nil {
		return nil, err
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, nil
	}
	box := im.Bounds()
	var sums [13][4]float64
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			var c [3]float64
			n := 0.0
			for j := 0; j < 4; j++ {
				for i := 0; i < 4; i++ {
					r, g, b, _ := im.At(box.Min.X+(x*4+i)*box.Dx()/48, box.Min.Y+(y*4+j)*box.Dy()/48).RGBA()
					c[0], c[1], c[2], n = c[0]+float64(r)/65535, c[1]+float64(g)/65535, c[2]+float64(b)/65535, n+1
				}
			}
			r, g, b := c[0]/n, c[1]/n, c[2]/n
			h, l, s := toHls(r, g, b)
			if w := s*(1-math.Abs(l-0.45)*1.4) + 0.02; w > 0 {
				k := 12
				if s > 0.12 {
					k = int(h*12) % 12
				}
				sums[k][0] += w
				sums[k][1] += w * r
				sums[k][2] += w * g
				sums[k][3] += w * b
			}
		}
	}
	best := sums[0]
	for _, o := range sums {
		if o[0] > best[0] {
			best = o
		}
	}
	if best[0] == 0 {
		return nil, nil
	}
	h, l, s := toHls(best[1]/best[0], best[2]/best[0], best[3]/best[0])
	r, g, bl := fromHls(h, min(0.42, max(0.24, l)), min(0.75, s*1.15))
	return fmt.Sprintf("%02x%02x%02x", int(math.Round(r*255)), int(math.Round(g*255)), int(math.Round(bl*255))), nil
}

func toHls(r, g, b float64) (h, l, s float64) {
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	if hi == lo {
		return 0, l, 0
	}
	d := hi - lo
	if l <= 0.5 {
		s = d / (hi + lo)
	} else {
		s = d / (2 - hi - lo)
	}
	switch hi {
	case r:
		h = (g - b) / d
	case g:
		h = 2 + (b-r)/d
	default:
		h = 4 + (r-g)/d
	}
	h = math.Mod(h/6+1, 1)
	return h, l, s
}

func fromHls(h, l, s float64) (float64, float64, float64) {
	f := func(n float64) float64 {
		k := math.Mod(n+h*12, 12)
		return l - s*min(l, 1-l)*max(-1, min(k-3, 9-k, 1))
	}
	return f(0), f(8), f(4)
}

var isId = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)

// about is the name and the picture of something of which only the address is known: Spotify tells everybody.
func about(uri string) (obj, error) {
	k := strings.Split(uri, ":")
	if len(k) < 3 || !isId.MatchString(k[2]) || !strings.Contains(" track album artist playlist show episode ", " "+k[1]+" ") {
		return nil, errors.New("This is not an address of Spotify")
	}
	b, code, err := fetch("https://open.spotify.com/oembed?"+url.Values{"url": {"https://open.spotify.com/" + k[1] + "/" + k[2]}}.Encode(), 1<<20)
	if err != nil {
		return nil, err
	}
	if code != 200 {
		return nil, fmt.Errorf("%d", code)
	}
	var j struct {
		Title string `json:"title"`
		Pic   string `json:"thumbnail_url"`
	}
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, err
	}
	return obj{"uri": uri, "name": j.Title, "pic": j.Pic}, nil
}

var og = regexp.MustCompile(`<meta property="og:(title|image|type)" content="([^"]*)"`)

// person is what somebody is called and looks like: the page of the profile, which Spotify shows to everybody, says it.
func person(who string) (any, error) {
	b, _, err := fetch("https://open.spotify.com/user/"+url.PathEscape(who), 400000)
	if err != nil {
		return nil, err
	}
	g := map[string]string{}
	for _, m := range og.FindAllStringSubmatch(string(b), -1) {
		g[m[1]] = html.UnescapeString(m[2])
	}
	if g["type"] != "profile" {
		return obj{"name": "", "pic": ""}, nil
	}
	if !strings.HasPrefix(g["image"], "https://i.scdn.co/image/") {
		g["image"] = ""
	}
	return obj{"name": g["title"], "pic": g["image"]}, nil
}

// faces is the cover of a playlist that has none of its own: the one Spotify makes for it, or the covers of its first albums.
func faces(uri string) (any, error) {
	if a, err := about(uri); err == nil && a["pic"] != "" {
		return []any{a["pic"]}, nil
	}
	var l []any
	for i := 0; i < 10; i++ {
		r, _ := p.ask("GET", "/context/tracks", url.Values{"uri": {uri}}, nil)
		o, _ := r.(obj)
		l = nil
		had := map[string]bool{}
		songs, _ := o["tracks"].([]any)
		for _, x := range songs[:min(40, len(songs))] {
			e, _ := x.(obj)
			if c := text(e["track"], "album_cover_url"); c != "" && !had[c] {
				had[c] = true
				l = append(l, c)
			}
		}
		length, _ := o["length"].(float64)
		cached, _ := o["cached"].(float64)
		if o["ready"] == true && (len(l) >= 4 || cached >= min(40, length)) {
			break
		}
		time.Sleep(time.Duration(500+i*200) * time.Millisecond)
	}
	if len(l) >= 4 {
		return l[:4], nil
	}
	return l[:min(1, len(l))], nil
}

func values(m any) url.Values {
	v := url.Values{}
	o, _ := m.(obj)
	for k, x := range o {
		if f, ok := x.(float64); ok {
			v.Set(k, fmt.Sprintf("%.0f", f))
		} else {
			v.Set(k, fmt.Sprint(x))
		}
	}
	return v
}

func do(m obj) (any, error) {
	u := text(m, "u")
	switch text(m, "do") {
	case "get":
		return p.ask("GET", text(m, "p"), values(m["q"]), nil)
	case "post":
		return p.ask("POST", text(m, "p"), nil, m["b"])
	case "tint":
		return tint(u)
	case "about":
		return about(u)
	case "person":
		return person(u)
	case "faces":
		return faces(u)
	case "first":
		return first(text(m, "zone"), text(m, "facet"))
	case "artist":
		return artist(u)
	case "album":
		return album(u)
	case "playlist":
		return playlist(u)
	case "news":
		return news()
	case "words":
		return words(u)
	case "keep":
		return p.ask("POST", "/astra/keep", nil, obj{"uris": m["uris"], "on": m["on"] == true})
	case "kept":
		return p.ask("POST", "/astra/keep", nil, obj{"uris": m["uris"], "ask": true})
	case "can":
		return obj{"theirs": true}, nil
	case "rate":
		if n, ok := m["n"].(float64); ok && (n == 96 || n == 160 || n == 320) {
			rate = int(n)
			p.end()
			p.begin()
		}
		return true, nil
	case "out":
		p.end()
		for _, n := range []string{"state.json", "credentials.json", "lockfile"} {
			_ = os.Remove(filepath.Join(home, n))
		}
		p.Lock()
		p.falls = nil
		p.Unlock()
		p.begin()
		return true, nil
	}
	return nil, errors.New("?")
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "daemon" {
		os.Args = append(os.Args[:1], os.Args[2:]...)
		daemonMain()
		return
	}
	if len(os.Args) < 5 {
		fmt.Fprintln(os.Stderr, "FOLDER CACHE NAME RATE")
		os.Exit(2)
	}
	home, store, name = os.Args[1], os.Args[2], os.Args[3]
	_, _ = fmt.Sscan(os.Args[4], &rate)
	if rate != 96 && rate != 160 {
		rate = 320
	}
	leave := func() {
		p.Lock()
		p.leaving = true
		p.Unlock()
		p.end()
		os.Exit(0)
	}
	end := make(chan os.Signal, 1)
	signal.Notify(end, syscall.SIGTERM, syscall.SIGINT)
	go func() { <-end; leave() }()
	p.begin()
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 64<<10), 4<<20)
	many := make(chan struct{}, 8)
	for in.Scan() {
		var m obj
		if json.Unmarshal(in.Bytes(), &m) != nil {
			continue
		}
		many <- struct{}{}
		go func() {
			defer func() { <-many }()
			if v, err := do(m); err != nil {
				s := err.Error()
				say(obj{"id": m["id"], "wrong": s[:min(300, len(s))]})
			} else {
				say(obj{"id": m["id"], "is": v})
			}
		}()
	}
	leave()
}
