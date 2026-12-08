"""Φτιάχνει rsrc_windows_amd64.syso (COFF) με εικονίδιο εφαρμογής για Go."""
import io, struct, sys
from PIL import Image

src, out = sys.argv[1], sys.argv[2]
im = Image.open(src).convert("RGBA")
sizes = [256, 64, 48, 32, 16]
imgs = []
for s in sizes:
    b = io.BytesIO(); im.resize((s, s), Image.LANCZOS).save(b, "PNG"); imgs.append(b.getvalue())

# Group icon
grp = struct.pack("<HHH", 0, 1, len(imgs))
for i, (s, d) in enumerate(zip(sizes, imgs)):
    grp += struct.pack("<BBBBHHIH", s % 256, s % 256, 0, 0, 1, 32, len(d), i + 1)

# Resource tree: type -> name -> lang -> data
types = [(3, [(i + 1, d) for i, d in enumerate(imgs)]), (14, [(1, grp)])]
LANG = 0x0409

def dirhdr(n):
    return struct.pack("<IIHHHH", 0, 0, 0, 0, 0, n)

# Layout: root dir, type dirs, name dirs (lang level), data entries, data
root = dirhdr(len(types)); off = 16 + 8 * len(types)
type_dirs = []; tdir_off = []
cur = off
for t, items in types:
    tdir_off.append(cur); cur += 16 + 8 * len(items)
name_off = []
for t, items in types:
    lst = []
    for _ in items:
        lst.append(cur); cur += 16 + 8
    name_off.append(lst)
entry_off = []
for t, items in types:
    lst = []
    for _ in items:
        lst.append(cur); cur += 16
    entry_off.append(lst)
data_off = []
for t, items in types:
    lst = []
    for _, d in items:
        cur = (cur + 7) & ~7; lst.append(cur); cur += len(d)
    data_off.append(lst)
total = cur

buf = bytearray(total)
def put(o, b): buf[o:o + len(b)] = b
put(0, root)
for k, (t, items) in enumerate(types):
    put(16 + 8 * k, struct.pack("<II", t, tdir_off[k] | 0x80000000))
    put(tdir_off[k], dirhdr(len(items)))
    for j, (nid, d) in enumerate(items):
        put(tdir_off[k] + 16 + 8 * j, struct.pack("<II", nid, name_off[k][j] | 0x80000000))
        put(name_off[k][j], dirhdr(1))
        put(name_off[k][j] + 16, struct.pack("<II", LANG, entry_off[k][j]))
        put(entry_off[k][j], struct.pack("<IIII", data_off[k][j], len(d), 0, 0))
        put(data_off[k][j], d)
relocs = [entry_off[k][j] for k in range(len(types)) for j in range(len(types[k][1]))]

# COFF
nsec = 1; hdr = 20; sh = 40
raw_ptr = hdr + sh * nsec
rel_ptr = raw_ptr + total
sym_ptr = rel_ptr + 10 * len(relocs)
coff = struct.pack("<HHIIIHH", 0x8664, nsec, 0, sym_ptr, 1, 0, 0)
sec = struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, total, raw_ptr, rel_ptr, 0, len(relocs), 0, 0x40000040)
rel = b"".join(struct.pack("<IIH", r, 0, 3) for r in relocs)  # IMAGE_REL_AMD64_ADDR32NB
sym = struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)  # static section symbol
strtab = struct.pack("<I", 4)
open(out, "wb").write(coff + sec + bytes(buf) + rel + sym + strtab)
print("ok", total)
