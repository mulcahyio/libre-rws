#!/usr/bin/env python3
"""Print a LibreDVT HTML report to PDF with Chromium headless and add a
"Page X of Y" footer to every page (Patrick Mulcahy's rule for every
document he receives). The HTML is not changed.

  uv run --with pypdf==5.4.0 --with reportlab==4.4.1 stamp-pages.py REPORT.html OUT.pdf
"""
import io
import subprocess
import sys
import tempfile

from pypdf import PdfReader, PdfWriter
from reportlab.pdfgen import canvas

html, out = sys.argv[1], sys.argv[2]
with tempfile.TemporaryDirectory() as d:
    raw = d + "/raw.pdf"
    subprocess.run(["chromium", "--headless", "--disable-gpu", "--no-sandbox", "--no-pdf-header-footer",
                    f"--print-to-pdf={raw}", "file://" + html], check=True, capture_output=True)
    src = PdfReader(raw)
    w = PdfWriter()
    n = len(src.pages)
    for i, page in enumerate(src.pages, 1):
        box = page.mediabox
        buf = io.BytesIO()
        c = canvas.Canvas(buf, pagesize=(float(box.width), float(box.height)))
        c.setFont("Helvetica", 8)
        c.drawRightString(float(box.width) - 36, 18, f"Page {i} of {n}")
        c.save()
        buf.seek(0)
        page.merge_page(PdfReader(buf).pages[0])
        w.add_page(page)
    with open(out, "wb") as f:
        w.write(f)
print(f"{out}: {n} pages")
