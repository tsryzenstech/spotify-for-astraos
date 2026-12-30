#!/usr/bin/env python3
"""Fetches go-librespot, the player that does the talking with Spotify, as its makers have published it, and the
licences of all that is in it: build/engine-x86_64 and build/engine-aarch64. The sums are checked."""
import hashlib, io, os, re, tarfile, urllib.request, zipfile

V = "0.10.8"
SUMS = {"x86_64": ("x86_64", "e6998d8b8f37d759f649677f67559988e6a1bef858b7ed16a1efb9cb2e6c817e"),
        "aarch64": ("arm64", "eb479598e2fc42654c10541621bb4762d20f3af751d9fe528836b63faa0a6444")}
# the libraries in C that are built into it
C = {"libogg": "https://raw.githubusercontent.com/xiph/ogg/main/COPYING", "libvorbis": "https://raw.githubusercontent.com/xiph/vorbis/main/COPYING",
     "libFLAC": "https://raw.githubusercontent.com/xiph/flac/master/COPYING.Xiph", "mpg123 (LGPL 2.1), https://www.mpg123.de": "https://www.gnu.org/licenses/old-licenses/lgpl-2.1.txt",
     "Go": "https://raw.githubusercontent.com/golang/go/master/LICENSE"}


def get(u):
    with urllib.request.urlopen(urllib.request.Request(u, headers={"User-Agent": "curl/8"}), timeout=60) as a: return a.read()


os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")); mods = {}
for a, (n, want) in SUMS.items():
    b = get("https://github.com/devgianlu/go-librespot/releases/download/v%s/go-librespot_linux_%s.tar.gz" % (V, n)); is_ = hashlib.sha256(b).hexdigest()
    if is_ != want: raise SystemExit("go-librespot for %s is not what it should be: %s" % (a, is_))
    p = tarfile.open(fileobj=io.BytesIO(b)).extractfile("go-librespot").read(); os.makedirs("build/engine-" + a, exist_ok=True)
    with open("build/engine-%s/go-librespot" % a, "wb") as f: f.write(p)
    os.chmod("build/engine-%s/go-librespot" % a, 0o755)
    for m in re.finditer(rb"\ndep\t([\w./~-]+)\t(v[\w.+-]+)", p): mods[m[1].decode()] = m[2].decode()
t = ["go-librespot %s by devgianlu and contributors is in this app as they have published it, unchanged.\nIts source: https://github.com/devgianlu/go-librespot/tree/v%s (GNU GPL, version 3)\n\n%s" % (V, V, get("https://raw.githubusercontent.com/devgianlu/go-librespot/v%s/LICENSE" % V).decode())]
for n, u in C.items(): t.append("======== %s ========\n\n%s" % (n, get(u).decode("utf-8", "replace")))
for m, v in sorted(mods.items()):
    q = re.sub(r"[A-Z]", lambda x: "!" + x[0].lower(), m); z = zipfile.ZipFile(io.BytesIO(get("https://proxy.golang.org/%s/@v/%s.zip" % (q, v)))); top = "%s@%s/" % (m, v)
    l = [n for n in z.namelist() if re.fullmatch(re.escape(top) + r"(?i:(licen[cs]e|copying|notice)[\w.-]*)", n)]
    t.append("======== %s %s ========\n\n%s" % (m, v, "\n\n".join(z.read(n).decode("utf-8", "replace") for n in l) or "Its licence is named at https://" + m))
with open("build/LICENCES.txt", "w") as f: f.write("\n\n\n".join(t))
print(len(mods), "modules,", os.path.getsize("build/LICENCES.txt"), "bytes of licences")
