"""Build the offline display index. Run from the repository root with Python 3."""
from pathlib import Path
import gzip
import re
import urllib.request

REV = "54035eaecf62268b691e9657556ecfa937187da4"
BASE = f"https://raw.githubusercontent.com/andshrew/PlayStation-Titles/{REV}/"
OUTPUT = Path("internal/central")
titles = {}
for platform in ("PS4", "PS5"):
    with urllib.request.urlopen(f"{BASE}{platform}_Titles.tsv", timeout=45) as response:
        for line in response.read().decode("utf-8-sig").splitlines():
            fields = line.split("\t")
            if len(fields) >= 3 and re.fullmatch(r"(CUSA|PPSA)\d{5}_00", fields[0]):
                name = fields[2].strip()
                if name:
                    titles[fields[0][:9]] = name
if len(titles) < 50000:
    raise ValueError("Incomplete title data")
with urllib.request.urlopen(BASE + "LICENSE", timeout=30) as response:
    (OUTPUT / "web/titles-license.txt").write_bytes(response.read())
content = "".join(f"{key}\t{titles[key]}\n" for key in sorted(titles))
(OUTPUT / "titles.tsv.gz").write_bytes(gzip.compress(content.encode("utf-8"), mtime=0))
