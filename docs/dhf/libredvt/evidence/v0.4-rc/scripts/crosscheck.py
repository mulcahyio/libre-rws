#!/usr/bin/env python3
"""Copy of ../../v0.3-rc/scripts/crosscheck.py for 0.4.0-rc.1. Only change: the
registry names of the curves that the `tls12` offer names since DVT-SRS-189 was
widened. Original text:

LibreDVT 0.3.0-rc.1 cross-check (issue #91, card L4g): does every TLS probe
LibreDVT reports match what was on the wire?

Independent of LibreDVT: the TLS handshakes are read from a packet capture
taken next to the server (tcpdump in the server's network namespace) and
decoded by Wireshark's tshark, a different TLS parser from the OpenSSL that
LibreDVT's worker uses. Group code points are mapped to names here from the
IANA "TLS Supported Groups" registry, not from LibreDVT's tables.

usage: crosscheck.py HANDSHAKES.tsv SERVER_PORT RUN.json [RUN.json ...]
  HANDSHAKES.tsv: tshark -T fields output (columns in FIELDS below)
Exit 0 only if every probe in every run (each tls_pq step's probes and the
Endpoint identity probe) has at least one captured handshake with the same
client offer, and every such handshake ended as the report says (same
protocol version and group, or refused).
"""
import json
import re
import sys

FIELDS = ["frame", "stream", "srcport", "dstport", "hs_type", "groups", "versions",
          "key_share", "hrr_group", "named_curve", "hs_version", "p_len", "alert"]

# IANA TLS Supported Groups (https://www.iana.org/assignments/tls-parameters/)
IANA = {6: "sect233k1", 7: "sect233r1", 8: "sect239k1", 9: "sect283k1", 10: "sect283r1", 11: "sect409k1",
        12: "sect409r1", 13: "sect571k1", 14: "sect571r1", 20: "secp224k1", 21: "secp224r1", 22: "secp256k1",
        26: "brainpoolP256r1", 27: "brainpoolP384r1", 28: "brainpoolP512r1",
        23: "secp256r1", 24: "secp384r1", 25: "secp521r1", 29: "x25519", 30: "x448",
        256: "ffdhe2048", 257: "ffdhe3072", 258: "ffdhe4096", 259: "ffdhe6144", 260: "ffdhe8192",
        512: "MLKEM512", 513: "MLKEM768", 514: "MLKEM1024",
        4587: "SecP256r1MLKEM768", 4588: "X25519MLKEM768", 4589: "SecP384r1MLKEM1024"}
VERS = {0x0304: "TLSv1.3", 0x0303: "TLSv1.2", 0x0302: "TLSv1.1", 0x0301: "TLSv1"}


def ints(s):
    out = []
    for x in s.split(","):
        x = x.strip()
        if x:
            out.append(int(x, 0))
    return out


def grease(v):
    return (v & 0x0F0F) == 0x0A0A


def handshakes(path, port):
    streams = {}
    for line in open(path):
        cols = line.rstrip("\n").split("\t")
        cols += [""] * (len(FIELDS) - len(cols))
        r = dict(zip(FIELDS, cols))
        st = streams.setdefault(r["stream"], {"offers": [], "server": []})
        from_server = r["srcport"] == str(port)
        types = ints(r["hs_type"])
        if not from_server and 1 in types:  # ClientHello (a second one after HelloRetryRequest)
            st["offers"].append({"groups": [IANA.get(g, str(g)) for g in ints(r["groups"]) if not grease(g)],
                                 "versions": [v for v in ints(r["versions"]) if not grease(v)]
                                 or ints(r["hs_version"])[:1]})
        elif from_server:
            st["server"].append(r)
    result = []
    for sid, st in streams.items():
        if not st["offers"]:
            continue
        first = st["offers"][0]
        out = {"stream": sid, "offer": first["groups"],
               "max_version": VERS.get(max(first["versions"] or [0]), "?")}
        version = group = None
        alert = None
        for r in st["server"]:
            types = ints(r["hs_type"])
            if 2 in types:  # ServerHello (the last one wins after a HelloRetryRequest)
                sv = [v for v in ints(r["versions"]) if not grease(v)]
                hv = ints(r["hs_version"])
                version = VERS.get(sv[-1] if sv else (hv[0] if hv else 0), "?")
                ks = ints(r["key_share"]) or ints(r["hrr_group"])
                if ks and version == "TLSv1.3":
                    group = IANA.get(ks[-1], str(ks[-1]))
            if 12 in types and version == "TLSv1.2":  # ServerKeyExchange
                nc = ints(r["named_curve"])
                pl = ints(r["p_len"])
                group = IANA.get(nc[0], str(nc[0])) if nc else (f"DH-{pl[0] * 8}" if pl else None)
            if r["alert"] and version is None:
                alert = ints(r["alert"])[0]
        out.update(version=version, group=group, alert=alert,
                   hrr=len(st["offers"]) > 1)
        result.append(out)
    return result


PROBE = re.compile(r"^probe (\S+) \(offered (.+?)\) at \S+: (.*)$")


def offered_groups(s):
    s = re.sub(r" (with|on) .*$", "", s)
    return [g.lstrip("*") for g in re.split(r"[/:]", s) if g]


def probes(run):
    d = json.load(open(run))
    out = []
    for step in d.get("steps", []):
        if step.get("type") != "tls_pq":
            continue
        for m in step.get("messages", []):
            pm = PROBE.match(m)
            if pm:
                out.append((step["id"], pm.group(1), pm.group(2), pm.group(3)))
    ip = (d.get("identity_probe") or {}).get("probe")
    if ip and ip.get("outcome") == "completed":
        out.append(("identity", ip["offer"], ip["groups"],
                    f"{ip['version']}, group {ip['group']} ({ip['group_class']}), cipher {ip['cipher']}"))
    return d, out


def main():
    tsv, port, runs = sys.argv[1], int(sys.argv[2]), sys.argv[3:]
    hs = handshakes(tsv, port)
    print(f"capture: {len(hs)} TLS handshakes to port {port}")
    for h in hs:
        print(f"  stream {h['stream']}: offer {':'.join(h['offer'])} (max {h['max_version']}) -> "
              + (f"{h['version']}, group {h['group']}" if h["version"] else f"refused (alert {h['alert']})")
              + (" [HelloRetryRequest]" if h["hrr"] else ""))
    bad = checked = 0
    for run in runs:
        d, ps = probes(run)
        print(f"{run}: verdict {d.get('verdict')}; {len(ps)} probes reported")
        for step, offer, offered, result in ps:
            groups = offered_groups(offered)
            max_v = "TLSv1.2" if offer == "tls12" else "TLSv1.3"
            seen = [h for h in hs if h["offer"] == groups and h["max_version"] == max_v]
            rm = re.match(r"(TLSv1\.[23]), group (\S+) ", result)
            ra = re.match(r"refused by the target \(TLS alert (\d+)\)", result)
            ok = bool(seen)
            for h in seen:
                if rm:
                    ok &= h["version"] == rm.group(1) and h["group"] == rm.group(2)
                elif ra:
                    ok &= h["version"] is None
                else:
                    ok = False
            checked += 1
            bad += 0 if ok else 1
            wire = sorted({(h["version"] or f"refused alert {h['alert']}") + (f" {h['group']}" if h["group"] else "") for h in seen})
            print(f"  {'OK ' if ok else 'MISMATCH'} {step}/{offer}: report '{result}' | wire ({len(seen)} handshake(s)): {', '.join(wire) or 'none'}")
    print(f"probes checked: {checked}; mismatches: {bad}")
    sys.exit(1 if bad or not checked else 0)


if __name__ == "__main__":
    main()
