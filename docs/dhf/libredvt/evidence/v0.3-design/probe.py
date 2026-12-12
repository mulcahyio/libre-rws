import ssl, sys
print("python", sys.version.split()[0], "|", ssl.OPENSSL_VERSION)
s = ssl.SSLSocket
print("group api:", [a for a in ("group","get_groups") if hasattr(s, a)], "ctx.set_groups:", hasattr(ssl.SSLContext,"set_groups"), "get_groups:", hasattr(ssl.SSLContext,"get_groups"))
for v in ("TLSv1","TLSv1_1"):
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    try:
        ctx.set_ciphers("DEFAULT:@SECLEVEL=0")
        ctx.minimum_version = getattr(ssl.TLSVersion, v); ctx.maximum_version = getattr(ssl.TLSVersion, v)
        print(v, "context ok: min", ctx.minimum_version, "max", ctx.maximum_version)
    except Exception as e:
        print(v, "context FAIL", type(e).__name__, e)
