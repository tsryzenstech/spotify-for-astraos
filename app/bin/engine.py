#!/usr/bin/env python3
"""The engine of Spotify (for astraOS): go-librespot, started, kept and asked, in lines of JSON over a pipe.

{"id": 1, "do": "get", "p": "/library/playlists", "q": {…}} comes in, {"id": 1, "is": …} or
{"id": 1, "wrong": "…"} goes out, and {"on": "…", "is": …} whenever something happens by itself.
go-librespot listens only on this computer, at a port that is another one every time. What it needs to sign in
again is in a folder that only the person can read. No password comes by here.
"""
import base64, html, json, os, platform, re, secrets, signal, socket, struct, subprocess, sys, threading, time
import urllib.error, urllib.parse, urllib.request
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
PROG = sys.argv[1]
RATE = int(sys.argv[2]) if len(sys.argv) > 2 and sys.argv[2] in ("96", "160", "320") else 320
HOME = os.path.join(os.environ.get("XDG_DATA_HOME") or os.path.expanduser("~/.local/share"), "spotify-for-astraos")
CACHE = os.path.join(os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache"), "spotify-for-astraos")
out_, lock = sys.stdout, threading.Lock()
web = urllib.request.build_opener(urllib.request.ProxyHandler({}))   # to this computer: never by way of a proxy


def say(**m):
    with lock:
        try: out_.write(json.dumps(m, ensure_ascii=False, separators=(",", ":")) + "\n"); out_.flush()
        except (BrokenPipeError, ValueError): os._exit(0)


class Wrong(Exception): pass


class Player:
    """go-librespot: a process, its port, and what it tells by itself."""
    def __init__(self):
        self.p, self.port, self.ready, self.leaving, self.falls, self.rate = None, 0, False, False, [], RATE
        self.last, self.told = "", None

    def begin(self):
        os.makedirs(HOME, 0o700, exist_ok=True); os.chmod(HOME, 0o700); os.makedirs(CACHE, 0o700, exist_ok=True)
        with socket.socket() as s: s.bind(("127.0.0.1", 0)); self.port = s.getsockname()[1]
        c = {"credentials": {"type": "device_auth"}, "zeroconf_enabled": False,
             "device_name": "astraOS (%s)" % (socket.gethostname().split(".")[0] or "computer"), "device_type": "computer",
             "audio_backend": "pulseaudio", "bitrate": self.rate, "volume_steps": 100, "initial_volume": 70, "log_disable_timestamp": True,
             "server": {"enabled": True, "address": "127.0.0.1", "port": self.port, "allow_origin": "", "image_size": "large"},
             "search": {"enabled": True}, "metadata": {"enabled": True, "context_sweep": False, "max_tracks": 2000},
             "cache": {"enabled": True, "dir": CACHE, "size_limit": "1GB"}}
        f = os.path.join(HOME, "config.yml")
        with open(os.open(f, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as h: json.dump(c, h)   # (JSON is YAML too)
        self.ready, self.last, self.told = False, "", None
        self.p = subprocess.Popen([PROG, "--config_dir", HOME], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True, errors="replace")
        threading.Thread(target=self.hear, args=(self.p,), daemon=True).start()
        threading.Thread(target=self.wait, args=(self.p,), daemon=True).start()

    def hear(self, p):
        for l in p.stderr:
            if "level=fatal" in l or "level=error" in l or "panic" in l:
                m = re.search(r'msg="?([^"]*)"?(?: error="?(.*?)"?$)?', l.strip()); self.last = (": ".join(x for x in m.groups() if x) if m else l.strip())[:300]
        p.wait()
        if self.p is not p or self.leaving: return
        self.p = None; self.ready = False; t = time.time(); self.falls = [x for x in self.falls if t - x < 90] + [t]
        if len(self.falls) > 5: say(on="broken", **{"is": self.last or "go-librespot stops again and again"}); return
        say(on="state", **{"is": {"at": "wait", "why": self.last}}); time.sleep(min(8, len(self.falls) * 1.5))
        if self.p is None and not self.leaving: self.begin()

    def wait(self, p):
        """Until somebody is signed in: the code to show, when there is one."""
        while self.p is p and p.poll() is None and not self.ready:
            try:
                if (self.ask("GET", "/") or {}).get("playback_ready"):
                    s = self.ask("GET", "/status")
                    if s and s.get("username"): self.ready = True; self.falls = []; say(on="state", **{"is": {"at": "in", "who": s["username"], "status": s}}); break
                c = self.ask("GET", "/auth/code")
                if c and c != self.told: self.told = c; say(on="state", **{"is": {"at": "pair", "url": c["url"], "code": c["code"]}})
                s = self.ask("GET", "/status")
                if s and s.get("username"): self.ready = True; say(on="state", **{"is": {"at": "in", "who": s["username"], "status": s}}); break
            except (OSError, Wrong): pass
            time.sleep(0.8)
        while self.p is p and p.poll() is None:
            try: self.events(p)
            except (OSError, ValueError, struct.error): time.sleep(0.6)

    def events(self, p):
        """The events come over a WebSocket: this is as much of one as is needed to listen."""
        s = socket.create_connection(("127.0.0.1", self.port), 5); s.settimeout(None)
        k = base64.b64encode(secrets.token_bytes(16)).decode()
        s.sendall(("GET /events HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n" % (self.port, k)).encode())
        f = s.makefile("rb"); first = f.readline()
        if b" 101 " not in first: raise ValueError("no events")
        while f.readline() not in (b"\r\n", b""): pass
        say(on="again", **{"is": True}); had = b""
        while self.p is p:
            h = f.read(2)
            if len(h) < 2: break
            n = h[1] & 127
            if n == 126: n = struct.unpack(">H", f.read(2))[0]
            elif n == 127: n = struct.unpack(">Q", f.read(8))[0]
            b = f.read(n); o = h[0] & 15
            if o == 8: break
            if o == 9: m = secrets.token_bytes(4); s.sendall(bytes([0x8a, 0x80 | len(b)]) + m + bytes(x ^ m[i % 4] for i, x in enumerate(b))); continue
            if o not in (0, 1): continue
            had += b
            if h[0] & 128:
                e = json.loads(had); had = b""; say(on=e.get("type", ""), **{"is": e.get("data")})
        s.close()

    def ask(self, how, path, q=None, body=None, long=25):
        if not self.port or self.p is None: raise Wrong("The player is not running")
        u = "http://127.0.0.1:%d%s" % (self.port, path) + ("?" + urllib.parse.urlencode(q) if q else "")
        r = urllib.request.Request(u, method=how, data=json.dumps(body or {}).encode() if how == "POST" else None, headers={"Content-Type": "application/json"})
        try:
            with web.open(r, timeout=long) as a: t = a.read()
        except urllib.error.HTTPError as e:
            raise Wrong("%d %s" % (e.code, e.read(300).decode("utf-8", "replace").strip()))
        try: return json.loads(t) if t.strip() else None
        except ValueError: return None

    def end(self):
        p, self.p = self.p, None
        if p and p.poll() is None:
            p.terminate()
            try: p.wait(4)
            except subprocess.TimeoutExpired: p.kill(); p.wait()


player = Player()


def tint(url):
    """The colour of a cover: the strongest one in it, neither too light nor too dark to write on."""
    if not re.match(r"https?://", url): return None
    r = subprocess.run(["ffmpeg", "-v", "error", "-nostdin", "-i", url, "-frames:v", "1", "-vf", "scale=12:12:flags=area", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"], capture_output=True, timeout=15)
    b = r.stdout
    if len(b) < 432: return None
    import colorsys
    sums = {}
    for i in range(0, 432, 3):
        h, l, s = colorsys.rgb_to_hls(b[i] / 255, b[i + 1] / 255, b[i + 2] / 255); w = s * (1 - abs(l - 0.45) * 1.4) + 0.02
        if w > 0: k = int(h * 12) if s > 0.12 else 12; o = sums.setdefault(k, [0, 0, 0, 0]); o[0] += w; o[1] += w * b[i]; o[2] += w * b[i + 1]; o[3] += w * b[i + 2]
    w, r_, g, b_ = max(sums.values(), key=lambda o: o[0]); h, l, s = colorsys.rgb_to_hls(r_ / w / 255, g / w / 255, b_ / w / 255)
    r_, g, b_ = colorsys.hls_to_rgb(h, min(0.42, max(0.24, l)), min(0.75, s * 1.15)); return "%02x%02x%02x" % (round(r_ * 255), round(g * 255), round(b_ * 255))


def about(uri):
    """The name and the picture of something of which only the address is known: Spotify tells everybody."""
    k, i = uri.split(":")[1:3]
    if k not in ("track", "album", "artist", "playlist", "show", "episode") or not re.fullmatch(r"[A-Za-z0-9]{22}", i): raise Wrong("This is not an address of Spotify")
    r = urllib.request.Request("https://open.spotify.com/oembed?" + urllib.parse.urlencode({"url": "https://open.spotify.com/%s/%s" % (k, i)}), headers={"User-Agent": "astraOS/27"})
    with urllib.request.urlopen(r, timeout=15) as a: j = json.load(a)
    return {"uri": uri, "name": j.get("title") or "", "pic": j.get("thumbnail_url") or ""}


def person(name):
    """What a person is called and looks like: the page of the profile, which Spotify shows to everybody, says it."""
    r = urllib.request.Request("https://open.spotify.com/user/" + urllib.parse.quote(name, safe=""), headers={"User-Agent": "astraOS/27"})
    try:
        with urllib.request.urlopen(r, timeout=15) as a: t = a.read(400000).decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        if e.code == 404: return {"name": "", "pic": ""}
        raise
    g = dict(re.findall(r'<meta property="og:(title|image|type)" content="([^"]*)"', t))
    if g.get("type") != "profile": return {"name": "", "pic": ""}
    i = html.unescape(g.get("image", "")); return {"name": html.unescape(g.get("title", "")), "pic": i if i.startswith("https://i.scdn.co/image/") else ""}


def faces(uri):
    """The cover of a playlist that has none of its own: the one Spotify makes for it, or, for a playlist that only
    its owner sees, the covers of its first albums."""
    try:
        p = about(uri)["pic"]
        if p: return [p]
    except (Wrong, OSError, ValueError): pass
    l = []
    for i in range(10):
        r = player.ask("GET", "/context/tracks", {"uri": uri}) or {}; l = []
        for x in (r.get("tracks") or [])[:40]:
            c = (x.get("track") or {}).get("album_cover_url")
            if c and c not in l: l.append(c)
        if r.get("ready") and (len(l) >= 4 or r.get("cached", 0) >= min(40, r.get("length", 0))): break
        time.sleep(0.5 + i * 0.2)
    return l[:4] if len(l) >= 4 else l[:1]


class Theirs:
    """Spotify's own web player, in the Firefox of astraOS: seen while one signs in there, unseen afterwards. It is one
    more device of the account, and it alone deals with the protection of the music."""
    def __init__(self): self.p, self.seen = None, False

    def begin(self, seen, folder, name, lang):
        if self.p and self.p.poll() is None and self.seen == seen: return True
        self.end(); e = dict(os.environ, DRESS_UNSEEN="" if seen else "1")
        if not seen: e["MOZ_HEADLESS"] = "1"
        self.seen = seen; p = self.p = subprocess.Popen(["sh", os.path.join(HERE, "web"), folder, "spotify-for-astraos", name, lang, os.environ.get("DRESS_TRY") or "https://open.spotify.com/"], env=e, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        threading.Thread(target=self.wait, args=(p,), daemon=True).start(); return True

    def wait(self, p):
        c = p.wait()
        if self.p is p: self.p = None; say(on="theirs", **{"is": {"at": "gone", "code": c, "seen": self.seen}})

    def end(self):
        p, self.p = self.p, None
        if p and p.poll() is None:
            p.terminate()
            try: p.wait(8)
            except subprocess.TimeoutExpired: p.kill(); p.wait()


theirs = Theirs()


def do(m):
    w = m.get("do")
    if w == "person": return person(m["u"])
    if w == "faces": return faces(m["u"])
    if w == "theirs": return theirs.begin(bool(m.get("seen")), m["folder"], m["name"], m["lang"]) if m.get("on") else theirs.end()
    if w == "can": return {"theirs": bool(os.environ.get("DRESS_TRY")) or platform.machine() in ("x86_64", "amd64") and os.path.exists("/usr/lib/firefox-esr/firefox-esr"), "arm": platform.machine() in ("aarch64", "arm64")}
    if w == "get": return player.ask("GET", m["p"], m.get("q"))
    if w == "post": return player.ask("POST", m["p"], None, m.get("b"))
    if w == "tint": return tint(m["u"])
    if w == "about": return about(m["u"])
    if w == "rate": player.rate = int(m["n"]); player.end(); player.begin(); return True
    if w == "out":
        player.end()
        for n in ("state.json", "lockfile"):
            try: os.remove(os.path.join(HOME, n))
            except FileNotFoundError: pass
        player.falls = []; player.begin(); return True
    raise Wrong("?")


def one(m):
    try: say(id=m.get("id"), **{"is": do(m)})
    except Wrong as e: say(id=m.get("id"), wrong=str(e))
    except Exception as e: say(id=m.get("id"), wrong=("%s: %s" % (type(e).__name__, e))[:300])


def leave(*_):
    player.leaving = True; theirs.end(); player.end(); os._exit(0)


signal.signal(signal.SIGTERM, leave); signal.signal(signal.SIGINT, leave)
player.begin()
with ThreadPoolExecutor(6) as many:
    for l in sys.stdin:
        try: m = json.loads(l)
        except ValueError: continue
        many.submit(one, m)
    leave()
