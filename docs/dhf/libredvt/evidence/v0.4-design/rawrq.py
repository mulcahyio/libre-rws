"""Prints the presentation context IDs of one incoming A-ASSOCIATE-RQ (PS3.8 9.3.2.2: odd, 1-255)."""
import socket
import struct

s = socket.socket()
s.bind(("0.0.0.0", 11112))
s.listen(1)
c, _ = s.accept()
n = struct.unpack(">I", c.recv(6, socket.MSG_WAITALL)[2:])[0]
b = c.recv(n, socket.MSG_WAITALL)
o = 68
while o < len(b):
    size = struct.unpack(">H", b[o + 2:o + 4])[0]
    if b[o] == 0x20:
        k = struct.unpack(">H", b[o + 10:o + 12])[0]
        print("context id", b[o + 4], "abstract syntax", b[o + 12:o + 12 + k].decode())
    o += 4 + size
