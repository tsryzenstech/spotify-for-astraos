#!/usr/bin/env python3
"""prepare.py FOLDER: the sources of go-librespot, at the version the computer's edition uses too, with what the phone
needs laid in: a way out for the sound (AAudio), a socket instead of a port, and the helper."""
import hashlib, io, os, shutil, sys, tarfile, urllib.request

V, SUM = "0.10.8", "aca6152722d8ee218466f41b9d4436f62fb25b42a86a4170cce41ccb5071ed96"
here, to = os.path.dirname(os.path.abspath(__file__)), sys.argv[1]
b = urllib.request.urlopen("https://github.com/devgianlu/go-librespot/archive/refs/tags/v%s.tar.gz" % V, timeout=60).read()
if hashlib.sha256(b).hexdigest() != SUM: raise SystemExit("go-librespot is not what it should be: " + hashlib.sha256(b).hexdigest())
tarfile.open(fileobj=io.BytesIO(b)).extractall(to + ".new", filter="data"); os.rename("%s.new/go-librespot-%s" % (to, V), to); os.rmdir(to + ".new")


def put(f, old, new):
    p = os.path.join(to, f); s = open(p).read()
    if s.count(old) != 1: raise SystemExit("%s: %d times %r" % (f, s.count(old), old))
    open(p, "w").write(s.replace(old, new))


put("daemon/api_server.go", 'net.Listen("tcp", fmt.Sprintf("%s:%d", address, port))', 'astraListen(address, fmt.Sprintf("%s:%d", address, port))')
put("daemon/api_server.go", "handler := HandlerFromMux(s, m)", "astraRoutes(m)\n\thandler := HandlerFromMux(s, m)")
put("daemon/app.go", "	appPlayer.loader = newLoaderLane(app.log)\n", "	appPlayer.loader = newLoaderLane(app.log)\n	astraPlayer.Store(appPlayer)\n")
put("output/output.go", '	case "pipe":\n', '	case "aaudio":\n		out, err := newAAudioOutput(options)\n		if err != nil {\n			return nil, err\n		}\n		return out, nil\n	case "pipe":\n')
put("cmd/daemon/main.go", "func main() {", "func daemonMain() {")
for a, z in [("aaudio.go", "output/driver-aaudio.go"), ("aaudio_stub.go", "output/driver-aaudio-stub.go"), ("daemon_astra.go", "daemon/astra.go"), ("main.go", "cmd/daemon/astra.go"), ("pages.go", "cmd/daemon/astra_pages.go"), ("pages_test.go", "cmd/daemon/astra_pages_test.go")]:
    shutil.copy(os.path.join(here, a), os.path.join(to, z))
