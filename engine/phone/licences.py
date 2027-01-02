#!/usr/bin/env python3
"""licences.py SOURCES LIBRARIES OUT: the licences of all that is in the engine for phones, as one text."""
import glob, os, re, subprocess, sys
src, libs, out = sys.argv[1:]
t = ["The engine of this app is go-librespot by devgianlu and contributors, with what engine/phone of this repository lays into it.\nSource: https://github.com/devgianlu/go-librespot/tree/v0.10.8 and https://github.com/tsryzenstech/spotify-for-astraos (GNU GPL, version 3)\n\n" + open(src + "/LICENSE").read()]
for f in sorted(glob.glob(libs + "/share/*/copyright")):
    n = f.split("/")[-2]
    if not n.startswith("vcpkg"): t.append("======== %s ========\n\n%s" % (n, open(f, errors="replace").read()))
env = dict(os.environ, GOOS="android", GOARCH="arm64", CGO_ENABLED="1")
mods = subprocess.run(["go", "list", "-deps", "-f", "{{with .Module}}{{.Path}} {{.Version}} {{.Dir}}{{end}}", "./cmd/daemon"], cwd=src, env=env, capture_output=True, text=True, check=True).stdout
for l in sorted(set(mods.splitlines())):
    p = l.split(" ")
    if len(p) < 3 or not p[1]: continue
    f = [x for x in os.listdir(p[2]) if re.fullmatch(r"(?i)(licen[cs]e|copying|notice)[\w.-]*", x)]
    t.append("======== %s %s ========\n\n%s" % (p[0], p[1], "\n\n".join(open(os.path.join(p[2], x), errors="replace").read() for x in f) or "Its licence is named at https://" + p[0]))
go = subprocess.run(["go", "env", "GOROOT"], capture_output=True, text=True, check=True).stdout.strip()
t.append("======== Go ========\n\n" + open(go + "/LICENSE").read())
open(out, "w").write("\n\n\n".join(t))
