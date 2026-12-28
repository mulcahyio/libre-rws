"""A server that rejects at once, processor overloaded: `echo` and `reject`
must both report the rejection every time. Runs in the image under test."""
import collections
import concurrent.futures as futures
import json
import multiprocessing as mp
import os
import socket
import subprocess
import sys
import threading

WORKER = "/opt/libredvt/worker/libredvt_worker.py"


def burn():
    while True:
        pass


def one(cmd):
    ln = socket.socket()
    ln.bind(("127.0.0.1", 0))
    ln.listen()

    def serve():
        c, _ = ln.accept()
        head = b""
        while len(head) < 6:
            head += c.recv(6 - len(head))
        left = int.from_bytes(head[2:6], "big")
        while left:
            left -= len(c.recv(left))
        c.sendall(bytes([3, 0, 0, 0, 0, 4, 0, 1, 1, 1]))
        c.close()

    threading.Thread(target=serve, daemon=True).start()
    p = subprocess.run([sys.executable, WORKER, cmd, "--host", "127.0.0.1", "--port", str(ln.getsockname()[1]),
                        "--called-aet", "PROBE", "--calling-aet", "LIBREDVT", "--timeout", "10"], capture_output=True, text=True)
    try:
        d = json.loads(p.stdout)
        return "rejected" if d.get("rejected") else "WRONG: " + str(d.get("error"))
    except ValueError:
        return "WRONG: " + p.stderr[-200:]


if __name__ == "__main__":
    for _ in range(3 * (os.cpu_count() or 4)):
        mp.Process(target=burn, daemon=True).start()
    bad = 0
    for cmd, n in (("echo", 150), ("reject", 30)):
        with futures.ThreadPoolExecutor(8) as ex:
            c = collections.Counter(ex.map(one, [cmd] * n))
        print(cmd, dict(c), flush=True)
        bad += n - c["rejected"]
    print("wrong:", bad)
    sys.exit(bad != 0)
