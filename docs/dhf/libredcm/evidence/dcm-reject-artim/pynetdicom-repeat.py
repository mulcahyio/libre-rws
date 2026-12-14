import logging, io, sys
from pynetdicom import AE, __version__
from pynetdicom.sop_class import Verification
buf=io.StringIO(); h=logging.StreamHandler(buf); h.setFormatter(logging.Formatter("%(relativeCreated)d %(threadName)s %(message)s"))
lg=logging.getLogger("pynetdicom"); lg.addHandler(h); lg.setLevel(logging.DEBUG)
fails=0; N=int(sys.argv[1])
for i in range(N):
    buf.truncate(0); buf.seek(0)
    ae=AE(ae_title="LIBREDVT"); ae.add_requested_context(Verification)
    for a in ("acse_timeout","dimse_timeout","network_timeout","connection_timeout"): setattr(ae,a,30)
    a=ae.associate("dcm",11112,ae_title="NOT-LIBREDCM")
    if not a.is_rejected:
        fails+=1
        if fails<=2:
            print(f"--- run {i}: established={a.is_established} rejected={a.is_rejected} aborted={a.is_aborted}")
            print("\n".join(l for l in buf.getvalue().splitlines() if "PDU" in l or "Reject" in l or "Abort" in l or "Evt" in l or "State" in l or "rror" in l)[-3000:])
print("pynetdicom", __version__, "not-rejected", fails, "of", N)
