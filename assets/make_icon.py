"""Draws the GrowRoute icon (original artwork) and writes growroute.ico and growroute.png."""
import io, math, os, struct
from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
SS = 8  # supersampling

def bez(p0, p1, p2, p3, n=24):
    out = []
    for i in range(n + 1):
        t = i / n; u = 1 - t
        out.append(tuple(u**3*a + 3*u*u*t*b + 3*u*t*t*c + t**3*d for a, b, c, d in zip(p0, p1, p2, p3)))
    return out

def draw(size):
    small = size <= 24
    S = size * SS
    k = S / 100.0
    im = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    P = lambda pts: [(x * k, y * k) for x, y in pts]

    def stroke(pts, w, col):
        r = w / 2
        for (x0, y0), (x1, y1) in zip(pts, pts[1:]):
            for i in range(41):
                x, y = x0 + (x1 - x0) * i / 40, y0 + (y1 - y0) * i / 40
                d.ellipse([(x - r) * k, (y - r) * k, (x + r) * k, (y + r) * k], fill=col)

    def leaf(base, tip, bulge, col, shade):
        (bx, by), (tx, ty) = base, tip
        dx, dy = tx - bx, ty - by
        L = math.hypot(dx, dy); nx, ny = -dy / L * bulge, dx / L * bulge
        def side(s):
            return bez(base, (bx + dx*.2 + nx*s, by + dy*.2 + ny*s), (bx + dx*.75 + nx*s, by + dy*.75 + ny*s), tip)
        d.polygon(P(side(1) + side(-1)[::-1]), fill=col)
        d.polygon(P(side(1) + [base]), fill=shade)

    # tile
    d.rounded_rectangle([1*k, 1*k, 99*k, 99*k], radius=22*k, fill=(24, 33, 45, 255))
    stem, green, dark = (120, 214, 128, 255), (132, 226, 124, 255), (84, 186, 104, 255)
    gold = (255, 200, 87, 255)
    if small:
        # fewer, chunkier shapes so 16 px stays readable
        stroke([(50, 70), (50, 42)], 10, stem)
        leaf((50, 50), (13, 20), 21, green, green)
        leaf((50, 50), (87, 20), 21, gold, gold)
        d.rounded_rectangle([26*k, 62*k, 74*k, 92*k], radius=5*k, fill=(196, 132, 82, 255))
        d.rectangle([26*k, 62*k, 74*k, 70*k], fill=(120, 214, 128, 255))
    else:
        # trunk, then two routes: one ends in a leaf, one in a gold waypoint
        stroke([(50, 66), (50, 48)], 6, stem)
        stroke(bez((50, 50), (50, 40), (42, 38), (36, 34)), 6, stem)
        stroke(bez((50, 54), (50, 42), (68, 48), (71, 33)), 6, stem)
        leaf((40, 38), (13, 15), 17, green, dark)
        leaf((54, 47), (47, 13), 11, green, dark)
        d.ellipse([60*k, 16*k, 82*k, 38*k], fill=gold)
        d.ellipse([66.5*k, 22.5*k, 75.5*k, 31.5*k], fill=(24, 33, 45, 255))
        # block with a grass lip and a bevel
        d.rounded_rectangle([29*k, 62*k, 71*k, 91*k], radius=5*k, fill=(150, 96, 58, 255))
        d.rounded_rectangle([29*k, 62*k, 71*k, 86*k], radius=5*k, fill=(196, 132, 82, 255))
        d.rounded_rectangle([29*k, 62*k, 71*k, 71*k], radius=4*k, fill=stem)
        d.rectangle([37*k, 76*k, 43*k, 81*k], fill=(170, 110, 67, 255))
        d.rectangle([55*k, 74*k, 63*k, 79*k], fill=(170, 110, 67, 255))
    return im.resize((size, size), Image.LANCZOS)

def dib(im):
    w, h = im.size
    px = im.tobytes("raw", "BGRA")
    rows = b"".join(px[y*w*4:(y+1)*w*4] for y in range(h - 1, -1, -1))
    stride = (w + 31) // 32 * 4
    alpha = im.getchannel("A").tobytes()
    mask = bytearray(stride * h)
    for y in range(h):
        for x in range(w):
            if alpha[(h - 1 - y) * w + x] == 0:
                mask[y * stride + x // 8] |= 0x80 >> (x % 8)
    return struct.pack("<IiiHHIIiiII", 40, w, h * 2, 1, 32, 0, len(rows) + len(mask), 0, 0, 0, 0) + rows + bytes(mask)

entries = []
for s in (16, 20, 24, 32, 40, 48, 64, 128, 256):
    im = draw(s)
    if s >= 128:
        b = io.BytesIO(); im.save(b, "PNG", optimize=True); data = b.getvalue()
    else:
        data = dib(im)
    entries.append((s, data))
    if s == 256:
        im.save(os.path.join(HERE, "growroute.png"), optimize=True)
off = 6 + 16 * len(entries)
head = struct.pack("<HHH", 0, 1, len(entries))
for s, data in entries:
    head += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(data), off); off += len(data)
with open(os.path.join(HERE, "growroute.ico"), "wb") as f:
    f.write(head + b"".join(d for _, d in entries))
