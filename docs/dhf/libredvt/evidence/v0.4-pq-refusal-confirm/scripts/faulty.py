"""Made-up faulty server for the false pass of DVT-HAZ-011: OpenSSL behind it
accepts X25519MLKEM768 and P-256. The front answers a ClientHello that has no
key share for one of them with a TLS alert (argument), where a correct server
sends a HelloRetryRequest. Usage: faulty.py ALERT CERT KEY"""
import socket, struct, subprocess, sys, threading

alert = int(sys.argv[1])
subprocess.Popen(["openssl", "s_server", "-accept", "4434", "-cert", sys.argv[2], "-key", sys.argv[3], "-groups", "X25519MLKEM768:P-256", "-quiet"],
                 stdin=subprocess.PIPE, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def shares(h):
    p = 5 + 4 + 2 + 32
    p += 1 + h[p]
    p += 2 + struct.unpack(">H", h[p:p + 2])[0]
    p += 1 + h[p]
    end = p + 2 + struct.unpack(">H", h[p:p + 2])[0]
    p += 2
    out = set()
    while p < end:
        t, n = struct.unpack(">HH", h[p:p + 4])
        if t == 51:
            q = p + 6
            while q < p + 4 + n:
                g, k = struct.unpack(">HH", h[q:q + 4])
                out.add(g)
                q += 4 + k
        p += 4 + n
    return out


def read(c, n):
    b = b""
    while len(b) < n:
        x = c.recv(n - len(b))
        if not x:
            break
        b += x
    return b


def pipe(a, b):
    try:
        while x := a.recv(65536):
            b.sendall(x)
    except OSError:
        pass
    try:
        b.shutdown(socket.SHUT_WR)
    except OSError:
        pass


def serve(c):
    h = read(c, 5)
    if len(h) < 5 or h[0] != 22:
        return c.close()
    h += read(c, struct.unpack(">H", h[3:5])[0])
    if not {0x11EC, 0x17} & shares(h):
        c.sendall(bytes([21, 3, 3, 0, 2, 2, alert]))
        return c.close()
    u = socket.create_connection(("127.0.0.1", 4434))
    u.sendall(h)
    threading.Thread(target=pipe, args=(u, c), daemon=True).start()
    pipe(c, u)


s = socket.create_server(("0.0.0.0", 11112))
while True:
    threading.Thread(target=serve, args=(s.accept()[0],), daemon=True).start()
