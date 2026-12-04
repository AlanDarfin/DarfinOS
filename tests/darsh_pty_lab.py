"""Real PTY exercise for the opt-in native launcher on disposable Arch."""
import errno
import os
import pathlib
import pty
import select
import subprocess
import sys
import time

app = sys.argv[1]
home = pathlib.Path(os.environ["HOME"])
state = pathlib.Path(os.environ["XDG_STATE_HOME"])
cwd = home / "workspace"
cwd.mkdir()
for name in (".bashrc", ".bash_history", ".profile"):
    (home / name).write_text("DARSH TEST ORIGINAL\n")
original = {name: (home / name).read_bytes() for name in (".bashrc", ".bash_history", ".profile")}
def run_session(*args):
    master, slave = pty.openpty()
    p = subprocess.Popen([app, "darsh", "start", *args], cwd=cwd, stdin=slave, stdout=slave, stderr=slave, env={**os.environ, "TERM": "xterm-256color"})
    os.close(slave)
    data = bytearray()
    try:
        end = time.monotonic() + 15
        sent = False
        while time.monotonic() < end:
            ready, _, _ = select.select([master], [], [], .2)
            if ready:
                try:
                    chunk = os.read(master, 4096)
                except OSError as e:
                    if e.errno == errno.EIO:
                        break
                    raise
                if not chunk:
                    break
                data.extend(chunk)
            if not sent and b"Darsh" in data:
                os.write(master, b'printf "CWD=%s PROFILE=%s\\n" "$PWD" "$DARSH_PROFILE"; dhelp; exit 0\n')
                sent = True
            if p.poll() is not None:
                break
        assert p.wait(timeout=5) == 0, data
    finally:
        if p.poll() is None:
            p.terminate()
            p.wait(timeout=5)
        os.close(master)
    return bytes(data)

output = run_session("--plain")
assert ("CWD=" + str(cwd) + " PROFILE=plain").encode() in output, output
assert b"mkcd/take" in output, output
history = state / "darfinos-darsh/history"
assert history.is_file() and history.stat().st_mode & 0o777 == 0o600
before = history.read_bytes()
output = run_session("--minimal", "--no-history")
assert ("CWD=" + str(cwd) + " PROFILE=minimal").encode() in output, output
assert history.read_bytes() == before
for name, body in original.items():
    assert (home / name).read_bytes() == body, name
subprocess.run([app, "darsh", "install", "--confirm"], check=True)
launcher = home / ".local/bin/darsh"
assert launcher.is_file()
subprocess.run([app, "darsh", "uninstall", "--confirm"], check=True)
assert not launcher.exists()
assert history.read_bytes() == before
print("Darsh PTY: cwd, profiles, history, launcher and existing dotfiles verified")
