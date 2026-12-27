# SPDX-License-Identifier: Apache-2.0
"""Print the lists LibreDVT's Storage SCP takes from pynetdicom, as the
Markdown tables of the conformance statement. Run inside the LibreDVT image."""
import ssl
import pydicom, pynetdicom
from pydicom.uid import UID
from pynetdicom import ALL_TRANSFER_SYNTAXES, AllStoragePresentationContexts

print(f"pynetdicom {pynetdicom.__version__}, pydicom {pydicom.__version__}, {ssl.OPENSSL_VERSION}\n")
print("<!-- table transfer-syntaxes -->\n| Transfer Syntax | UID |\n|---|---|")
for t in ALL_TRANSFER_SYNTAXES:
    print(f"| {UID(t).name} | `{t}` |")
print("<!-- table storage-sop-classes -->\n| SOP Class | UID | SCU | SCP |\n|---|---|---|---|")
for c in AllStoragePresentationContexts:
    u = UID(c.abstract_syntax)
    print(f"| {u.name} | `{u}` | Y | Y |")
print("<!-- end -->\nTLS 1.2 and 1.3 cipher suites offered by the client:")
print(", ".join(x["name"] for x in ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT).get_ciphers()))
