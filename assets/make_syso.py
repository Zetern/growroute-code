"""Writes ../rsrc_windows_amd64.syso: a COFF object with the icon, manifest and version info.
Usage: python3 make_syso.py [version]   (default 1.0.0)"""
import os, struct, sys

HERE = os.path.dirname(os.path.abspath(__file__))
VERSION = sys.argv[1] if len(sys.argv) > 1 else "1.0.0"
LANG = 1033
RT_ICON, RT_GROUP_ICON, RT_VERSION, RT_MANIFEST = 3, 14, 16, 24
pad4 = lambda b: b + b"\0" * (-len(b) % 4)

def icons():
    raw = open(os.path.join(HERE, "growroute.ico"), "rb").read()
    n = struct.unpack_from("<H", raw, 4)[0]
    group, out = struct.pack("<HHH", 0, 1, n), {}
    for i in range(n):
        w, h, c, r, planes, bits, size, off = struct.unpack_from("<BBBBHHII", raw, 6 + 16 * i)
        out[i + 1] = raw[off:off + size]
        group += struct.pack("<BBBBHHIH", w, h, c, r, planes, bits, size, i + 1)
    return out, group

def vnode(key, value=b"", vlen=0, text=0, children=()):
    body = pad4(b"\0" * 6 + (key + "\0").encode("utf-16le"))
    body += value
    for c in children:
        body = pad4(body) + c
    return struct.pack("<HHH", len(body), vlen, text) + body[6:]

def version_info():
    v = ([int(x) for x in VERSION.split(".")] + [0] * 4)[:4]
    ms, ls = v[0] << 16 | v[1], v[2] << 16 | v[3]
    fixed = struct.pack("<13I", 0xFEEF04BD, 0x10000, ms, ls, ms, ls, 0x3F, 0, 0x40004, 1, 0, 0, 0)
    s = lambda k, t: vnode(k, (t + "\0").encode("utf-16le"), len(t) + 1, 1)
    strings = [("CompanyName", "GrowRoute"), ("FileDescription", "GrowRoute"), ("FileVersion", VERSION),
               ("InternalName", "GrowRoute"), ("LegalCopyright", "Unofficial fan tool. Not affiliated with Ubisoft."),
               ("OriginalFilename", "GrowRoute.exe"), ("ProductName", "GrowRoute"), ("ProductVersion", VERSION)]
    table = vnode("040904b0", text=1, children=[s(k, t) for k, t in strings])
    return vnode("VS_VERSION_INFO", fixed, len(fixed), 0, [
        vnode("StringFileInfo", text=1, children=[table]),
        vnode("VarFileInfo", text=1, children=[vnode("Translation", struct.pack("<HH", LANG, 1200), 4, 0)])])

ic, group = icons()
res = {RT_ICON: ic, RT_GROUP_ICON: {1: group}, RT_VERSION: {1: version_info()},
       RT_MANIFEST: {1: open(os.path.join(HERE, "app.manifest"), "rb").read()}}

# Directory tree: type -> id -> language -> data entry. Then the data itself.
dir_size = lambda n: 16 + 8 * n
nitems = sum(len(v) for v in res.values())
types_off = dir_size(len(res))
langs_off = types_off + sum(dir_size(len(v)) for v in res.values())
entries_off = langs_off + nitems * dir_size(1)
data_off = entries_off + nitems * 16
header = lambda n: struct.pack("<IIHHHH", 0, 0, 0, 0, 0, n)
root, tdirs, ldirs, dents, blob, relocs = header(len(res)), b"", b"", b"", b"", []
i = 0
for t in sorted(res):
    root += struct.pack("<II", t, 0x80000000 | (types_off + len(tdirs)))
    tdirs += header(len(res[t]))
    for rid in sorted(res[t]):
        tdirs += struct.pack("<II", rid, 0x80000000 | (langs_off + i * dir_size(1)))
        ldirs += header(1) + struct.pack("<II", LANG, entries_off + i * 16)
        relocs.append(entries_off + i * 16)
        blob += b"\0" * (-(data_off + len(blob)) % 8)
        data = res[t][rid]
        dents += struct.pack("<IIII", data_off + len(blob), len(data), 0, 0)
        blob += data
        i += 1
section = pad4(root + tdirs + ldirs + dents + blob)

raw_off = 20 + 40
rel_off = raw_off + len(section)
sym_off = rel_off + 10 * len(relocs)
out = struct.pack("<HHIIIHH", 0x8664, 1, 0, sym_off, 1, 0, 0)
out += struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(section), raw_off, rel_off, 0, len(relocs), 0, 0x40000040)
out += section
out += b"".join(struct.pack("<IIH", r, 0, 3) for r in relocs)       # IMAGE_REL_AMD64_ADDR32NB
out += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0) + struct.pack("<I", 4)
with open(os.path.join(HERE, "..", "rsrc_windows_amd64.syso"), "wb") as f:
    f.write(out)
