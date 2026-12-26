"""Exercise the actual CLI in a Linux pseudo-terminal without interactive input."""
import fcntl
import os
import pty
import select
import struct
import subprocess
import sys
import termios
import time


def exercise(binary, mode):
    master, slave = pty.openpty()

    def resize(rows, cols):
        size = struct.pack("HHHH", rows, cols, 0, 0)
        fcntl.ioctl(slave, termios.TIOCSWINSZ, size)

    resize(24, 80)
    original = termios.tcgetattr(slave)
    env = dict(os.environ, TERM="dumb" if mode == "dumb" else "xterm-256color",
               NO_COLOR="1" if mode == "no_color" else "", KVGATE_REDUCED_MOTION="1")
    proc = subprocess.Popen([binary, "tui", "--fullscreen"], stdin=slave,
                            stdout=slave, stderr=slave, env=env)

    def expect(marker):
        output = bytearray()
        deadline = time.monotonic() + 12
        while marker not in output:
            if time.monotonic() > deadline or len(output) > 1024 * 1024:
                raise RuntimeError((mode, marker, output[-200:]))
            if select.select([master], [], [], .2)[0]:
                output.extend(os.read(master, 65536))
        if mode != "fullscreen":
            assert b"\033" not in output

    try:
        expect(b"33.46")
        if mode == "fullscreen":
            resize(10, 32)
            expect(b"? Help  q Quit")
            os.write(master, b":" + b"a" * 44 + b"end")
            expect(b"end_")
            os.write(master, b"\033")
            expect(b"/ Find")
            resize(5, 19)
            expect(b"q:quit")
            resize(24, 80)
            expect(b"33.46")
            os.write(master, b"q")
            expect(b"\033[?1049l")
        else:
            os.write(master, b"q\n")
        assert proc.wait(timeout=5) == 0
        assert termios.tcgetattr(slave) == original
        print(mode, "passed, terminal settings restored")
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        os.close(slave)
        os.close(master)


if __name__ == "__main__":
    for terminal in ("fullscreen", "no_color", "dumb"):
        exercise(sys.argv[1], terminal)
