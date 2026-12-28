# A name server for the test: it loses the first question it gets, and answers every A question with
# the address it is given.
#
#   names.py <address to listen at> <address to answer>
import socket
import struct
import sys

server = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
server.bind((sys.argv[1], 53))
lost = False
while True:
    query, sender = server.recvfrom(512)
    if not lost:
        lost = True
        continue
    end = 12
    while query[end]:
        end += query[end] + 1
    wants_a = struct.unpack(">H", query[end + 1 : end + 3])[0] == 1
    reply = query[:2] + struct.pack(">HHHHH", 0x8180, 1, int(wants_a), 0, 0) + query[12 : end + 5]
    if wants_a:
        reply += b"\xc0\x0c" + struct.pack(">HHIH", 1, 1, 0, 4) + socket.inet_aton(sys.argv[2])
    server.sendto(reply, sender)
