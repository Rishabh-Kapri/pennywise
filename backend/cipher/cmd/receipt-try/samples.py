#!/usr/bin/env python3
"""Makes rough, made-up bills to test receipt reading, and marks the answers.

    python3 samples.py OUT                 # write the bills and answers.json
    python3 samples.py OUT --check         # also read them with receipt-try
    python3 samples.py OUT --check faded crumpled --seed 7

They look like till receipts photographed by hand: curled, creased, faded, cut
off. Shops, numbers and people are invented; never put a real bill here. A bill
that can't be read properly should stop with no split, so the check fails only
when a wrong answer is given as if it were right. Needs numpy, scipy, Pillow.
"""
import argparse, collections, json, re, subprocess, sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont
from scipy import ndimage

W = 900  # paper width while drawing


def font(name, size):
    path = subprocess.run(["fc-match", "-f", "%{file}", name], capture_output=True, text=True, check=True).stdout
    return ImageFont.truetype(path, size)


def m(v):
    return f"{v:.2f}"


# ---------- what is printed ----------

class Paper:
    def __init__(self, face="Liberation Mono", size=30, ink=25):
        self.im = Image.new("L", (W, 6000), 255)
        self.d, self.y, self.face, self.size, self.ink = ImageDraw.Draw(self.im), 70, face, size, ink

    def put(self, *cells, bold=False, size=None, gap=1.28):
        """cells: (x, text); a negative x aligns the text's right edge to W+x."""
        size = size or self.size
        f = font(self.face + (":bold" if bold else ""), size)
        for x, text in cells:
            if x is None:
                x = (W - self.d.textlength(text, font=f)) / 2
            elif x < 0:
                x = W + x - self.d.textlength(text, font=f)
            self.d.text((x, self.y), text, font=f, fill=self.ink)
        self.y += int(size * gap)

    def rule(self):
        for x in range(50, W - 50, 16):
            self.d.line((x, self.y + 8, x + 9, self.y + 8), fill=self.ink, width=2)
        self.y += 24

    def done(self):
        return np.asarray(self.im.crop((0, 0, W, self.y + 90)), dtype=float) / 255


def inline_quantities():
    """Quantity under each item, one item's discount already taken off."""
    items = [("MANGO DRINK 320ML", 85), ("STRWBRY MINT 150G", 60), ("BUTTER POPCRN 50G", 55),
             ("SOUR CANDY COLA", 35), ("FLOOR WIPER STEEL", 240)]
    p = Paper()
    for t in ("Marigold Stores Pvt Ltd", "Lake Road, Pune 411000", "Phone : +9120 - 00000000", "GST No : 27AAAAA0000A1Z5"):
        p.put((None, t))
    p.put((50, ""), size=14)
    p.put((50, "Tax Inv No: 1200457 Operator: RAVI"))
    p.put((50, "Date : 17/12/2026 20:14:09"))
    p.rule(); p.put((180, "Description"), (-50, "Amount(Rs)")); p.rule()
    for i, (name, amount) in enumerate(items):
        if i in (0, 4):
            rate = "2.50" if i == 0 else "9.00"
            p.put((50, f"{1 + i // 4} SGST:  {rate}% CGST:  {rate}%"))
        p.put((50, name), (-50, m(amount)))
        p.put((50, f"{170400 + i * 37} Qty: 1.000 @ {m(amount)} = {m(amount)}"))
        if i == 2:
            p.put((50, "Disc: 5.00"))
    p.rule(); p.put((50, "Items: 5   Qty: 5.000   Amt:"), (-50, m(475))); p.rule()
    p.put((330, "Gross Item Amt :"), (-50, m(480))); p.put((330, "Offer Discount :"), (-50, "-5.00")); p.rule()
    p.put((330, "Final Bill Amt :"), (-50, m(475)))
    p.put((50, "GST Breakup Details")); p.rule()
    p.put((50, "1    223.81    5.60    5.60   0.00")); p.put((50, "2    203.39   18.31   18.31   0.00")); p.rule()
    p.put((50, "Invoice inclusive of all taxes")); p.put((None, "*** You saved Rs.5.00 ***"))
    p.put((50, "Acc Code: CC BANK   Txn Amt Rs.: 475.00"))
    return p.done(), dict(date="2026-12-17", total=475, amounts=[a for _, a in items])


def rate_table():
    """MRP, rate and amount columns, a percent discount and rounding."""
    items = [("NAMKEEN SEV", 1, 260, 260, "1 KG"), ("ALUM BLOCK", 1, 50, 45, "1 N"), ("CHANA ROASTED", 1, 90, 90, "200 GM"),
             ("PEANUT MASALA", 1, 70, 70, "200 GM"), ("POTATO CRISPS X", 2, 20, 20, "75 GM"), ("TOMATO RINGS", 1, 65, 65, "1 N"),
             ("SALT BISCUIT 75", 3, 10, 10, "75 GM"), ("SOYA STICKS 15", 1, 48, 48, "1 N"), ("TONED MILK 500", 2, 33, 33, "500 ML")]
    p = Paper("Liberation Sans", 27)
    p.put((None, "SILVERLINE SUPER STORE"), bold=True, size=36)
    p.put((None, "Shop no. 3, Garden Heights, Station road, Pune - 45")); p.put((None, "GSTIN : 27BBBBB0000B1Z5"), bold=True)
    p.put((None, "TAX INVOICE"), bold=True, size=34)
    p.put((50, "Invoice No   D4-11872   Time: 09:41 AM   Date: 20-12-2026")); p.put((50, "Customer Name  :   Cash")); p.rule()
    p.put((50, "Sl   Product"), (-290, "MRP"), (-180, "S.Rate"), (-50, "Amt")); p.put((90, "Qty.   Pkg.   HSN Code")); p.rule()
    amounts = []
    for i, (name, qty, mrp, rate, pack) in enumerate(items, 1):
        amounts.append(qty * rate)
        p.put((55, str(i)), (90, name), (-290, m(mrp)), (-180, m(rate)), (-50, m(qty * rate)), bold=True)
        p.put((90, m(qty)), (190, pack), (320, str(21060000 + i * 911)), gap=1.6)
    off = round(sum(amounts) * .01, 2)
    p.rule()
    p.put((50, "Less  :  Discount      @    1.00 %"), (-50, m(off))); p.put((50, "Add   :  Packing charge"), (-50, "0.00"))
    total = round(sum(amounts) - off)
    p.put((50, "Less  :  Rounded Off (-"), (-50, m(abs(sum(amounts) - off - total)))); p.rule()
    p.put((90, "12.00"), (-50, m(total)), bold=True); p.put((50, f"Net Payable  :   {m(total)}")); p.rule()
    p.put((50, "Your Net Saving :"), (-120, "12.24"), bold=True, size=34); p.put((None, "THANK YOU. VISIT US AGAIN."), bold=True)
    return p.done(), dict(date="2026-12-20", total=total, amounts=amounts)


def restaurant():
    items = [("Veg Manchow Soup", 2, 180), ("Paneer Lababdar", 1, 385), ("Garlic Naan", 4, 75), ("Jeera Rice", 1, 210), ("Sweet Lassi", 2, 110)]
    p = Paper(size=32)
    p.put((None, "THE COPPER LADLE"), bold=True); p.put((None, "MG Road, Pune")); p.put((50, "Table 12   Cover 3   15-12-2026 21:47")); p.rule()
    amounts = [q * r for _, q, r in items]
    for (name, q, _), a in zip(items, amounts):
        p.put((50, name), (520, str(q)), (-50, m(a)))
    p.rule()
    sub = sum(amounts); service, tax = round(sub * .05, 2), round(sub * 1.05 * .025, 2)
    total = round(sub + service + 2 * tax)
    for t, v in (("Sub Total", sub), ("Service Charge 5%", service), ("CGST 2.5%", tax), ("SGST 2.5%", tax), ("Round Off", total - sub - service - 2 * tax)):
        p.put((50, t), (-50, m(v)))
    p.rule(); p.put((50, "GRAND TOTAL"), (-50, m(total)), bold=True); p.put((None, "GSTIN 27CCCCC0000C1Z5"))
    return p.done(), dict(date="2026-12-15", total=total, amounts=amounts)


def long_bill():
    names = """BASMATI RICE 5KG:612|TOOR DAL 1KG:178|MOONG DAL 1KG:149|SUNFLWR OIL 1L:156|ATTA CHAKKI 5KG:285|SUGAR 1KG:46|IODISED SALT:28|
TURMERIC 200G:62|RED CHILLI 200G:94|TEA LEAF 500G:265|INST COFFEE 100G:310|TONED MILK 1L:68|CURD 400G:45|PANEER 200G:92|BUTTER 100G:60|
EGGS 12PC:96|ONION LOOSE:57.6|TOMATO LOOSE:41.25|POTATO LOOSE:38.4|DISHWASH GEL:199|FLOOR CLNR 1L:189|TOILET CLNR:98|HAND WASH 750:149|
SHAMPOO 340ML:345|TOOTHPASTE 2PK:210|DETERGENT 2KG:420|GARBAGE BAG M:99|FOIL WRAP 9M:85""".replace("\n", "").split("|")
    items = [(n, float(a)) for n, a in (x.split(":") for x in names)]
    p = Paper(size=26)
    p.put((None, "GREENLEAF HYPERMARKET"), bold=True); p.put((None, "Bill 88120   18/12/2026   19:22   Till 7")); p.rule()
    for i, (name, a) in enumerate(items, 1):
        p.put((50, f"{i:02d} {name}"), (560, "1"), (-50, m(a)))
    sub = sum(a for _, a in items); total = round(sub)
    p.rule(); p.put((50, f"ITEMS {len(items)}"), (-50, m(sub))); p.put((50, "ROUND OFF"), (-50, m(total - sub)))
    p.put((50, "NET PAYABLE"), (-50, m(total)), bold=True, size=32); p.put((None, "PAID BY UPI"))
    return p.done(), dict(date="2026-12-18", total=total, amounts=[a for _, a in items])


def handwritten(rng):
    """A kirana shop's slip in ballpoint."""
    items = [("Atta 5 kg", 270), ("Besan 1 kg", 95), ("Jaggery", 60), ("Phenyl", 85), ("Matchbox 10", 20)]
    im = Image.new("L", (W, 1050), 255); d = ImageDraw.Draw(im); y = 60

    def write(x, text, size=58):
        for ch in text:
            f = font("Z003", int(size * rng.uniform(.93, 1.07)))
            d.text((x, y + rng.uniform(-5, 5)), ch, font=f, fill=int(rng.uniform(40, 95)))
            x += d.textlength(ch, font=f) + rng.uniform(-1, 5)
    write(180, "Sai Kirana Store", 66); y += 95; write(560, "16/12/26", 50); y += 95
    for name, a in items:
        write(70, name); write(640, str(a)); y += 98
    d.line((600, y, 830, y + 6), fill=60, width=4); y += 16
    write(330, "Total"); write(630, "530")
    return np.asarray(im, dtype=float) / 255, dict(date="2026-12-16", total=530, amounts=[a for _, a in items])


# ---------- what happens to the paper ----------

def fade(a, rng, strength):
    """Thermal ink going, worst in bands down the roll."""
    h, w = a.shape
    band = ndimage.gaussian_filter1d(rng.random(h), 90, mode="reflect"); band = (band - band.min()) / np.ptp(band)
    side = np.linspace(.4, 1, w)[None, :]
    keep = 1 - strength * np.clip(band[:, None] * .7 + side * .5, 0, 1)
    return 1 - (1 - a) * keep * np.where(rng.random(a.shape) < .12 * strength, .35, 1)


def stain(a, x, y, r, dark):
    yy, xx = np.mgrid[:a.shape[0], :a.shape[1]]
    q = np.hypot(xx - x, (yy - y) * 1.15) / r
    return a * (1 - dark * (.45 * (q < 1) + .55 * np.exp(-((q - 1) / .05) ** 2)))


def smudge(a, x, y, w, h):
    """Wet ink dragged sideways until it can't be read."""
    b = a.copy(); part = b[y:y + h, x:x + w]
    b[y:y + h, x:x + w] = np.clip(ndimage.gaussian_filter(part, (9, 26)) * .9, 0, 1)
    return b


def photograph(a, rng, curl=0., skew=0., crumple=0., tilt=0., shadow=0., finger=False, back=.16):
    """Bends the paper and lays it on a table."""
    ph, pw = a.shape; mx, my = 130, 90
    H, Wd = ph + 2 * my, pw + 2 * mx
    yy, xx = np.mgrid[:H, :Wd].astype(float)
    u, v = (xx - mx) / pw, (yy - my) / ph
    t = np.deg2rad(tilt)
    cx, cy = Wd / 2, H / 2
    x = (xx - cx) * np.cos(t) + (yy - cy) * np.sin(t) + cx - mx
    y = -(xx - cx) * np.sin(t) + (yy - cy) * np.cos(t) + cy - my
    # The far edge droops, more towards the bottom; the sides narrow away from the camera.
    y = y - curl * 95 * (np.clip(u, 0, 1) ** 2) * (.25 + np.clip(v, 0, 1)) - skew * 60 * u
    x = pw / 2 + (x - pw / 2) * (1 + .10 * skew * v) + curl * 22 * np.sin(v * 5)
    shade = np.ones_like(xx)
    if crumple:
        bump = sum(ndimage.zoom(rng.normal(size=(int(H / s) + 3, int(Wd / s) + 3)), s, order=3)[:H, :Wd] * s for s in (260, 130, 70)) / 260
        gy, gx = np.gradient(ndimage.gaussian_filter(bump, 7))
        x += gx * 900 * crumple; y += gy * 900 * crumple
        shade += np.clip((gx + gy) * 26 * crumple, -.45, .2)
    paper = ndimage.map_coordinates(a, [y, x], order=1, cval=-1)
    on = (x > 0) & (x < pw - 1) & (y > 0) & (y < ph - 1)
    rgb = np.where(on[..., None], (paper * .93 * shade)[..., None] * [1, .985, .95],
                   (back + .02 * rng.normal(size=xx.shape))[..., None] * [1.1, 1, .9])
    if shadow:
        edge = 1 / (1 + np.exp(-((xx * .8 + yy * .35) - Wd * .75) / 45))
        rgb *= (1 - shadow * edge)[..., None]
    if finger:
        for fy, r in ((H * .22, 75), (H * .97, 95)):
            q = np.hypot((xx - mx * .75) / 1.35, yy - fy) / r
            rgb = np.where((q < 1)[..., None], (1.05 - .35 * q ** 2)[..., None] * [.78, .57, .47], rgb)
    return rgb


def camera(rgb, rng, width=1100, blur=.8, motion=0, noise=.02, scan=False, light=1.):
    if motion:
        rgb = ndimage.uniform_filter1d(rgb, motion, axis=1)
    im = Image.fromarray((np.clip(rgb * light, 0, 1) * 255).astype("uint8")).filter(ImageFilter.GaussianBlur(blur))
    im = im.resize((width, int(im.height * width / im.width)), Image.LANCZOS)
    b = np.asarray(im, dtype=float) / 255
    b += rng.normal(scale=noise, size=b.shape[:2])[..., None]
    if scan:  # a scanner app pushing the paper to white, thinning the ink with it
        b = np.clip((b - .28) / .5, 0, 1) ** .85
    return Image.fromarray((np.clip(b, 0, 1) * 255).astype("uint8"))


def make(name, rng):
    """One bill: its picture, its answer, and whether a phone scanner made it a PDF."""
    if name == "curled":
        a, t = inline_quantities()
        return camera(photograph(fade(a, rng, .25), rng, curl=1, skew=.6, finger=True), rng, scan=True), t, True
    if name == "table":
        a, t = rate_table()
        return camera(photograph(fade(a, rng, .2), rng, curl=1.3, skew=.5, tilt=-1.5, finger=True, back=.45), rng, blur=1, scan=True), t, True
    if name == "faded":
        a, t = rate_table()
        return camera(photograph(fade(a, rng, .78), rng, curl=.5, crumple=.3), rng, blur=1.2, noise=.035, light=.9), t, False
    if name == "crumpled":
        a, t = inline_quantities()
        return camera(photograph(fade(a, rng, .35), rng, curl=.6, crumple=1, tilt=4, shadow=.6), rng, blur=1.3, motion=4, noise=.04), t, False
    if name == "stained":
        a, t = restaurant()
        a = stain(fade(a, rng, .45), 610, 560, 230, .5)
        return camera(photograph(a, rng, curl=.8, skew=1, tilt=-7, shadow=.45), rng, blur=1.4, noise=.05, light=.6), t, False
    if name == "long":
        a, t = long_bill()
        return camera(photograph(fade(a, rng, .35), rng, curl=.7, crumple=.4, tilt=2), rng, width=760, blur=1.2, noise=.03), t, False
    if name == "handwritten":
        a, t = handwritten(rng)
        return camera(photograph(a, rng, crumple=.6, tilt=-4, shadow=.4), rng, blur=1.1, noise=.03), t, False
    if name == "smudged":
        a, t = rate_table()
        return camera(photograph(smudge(a, 520, 760, 360, 130), rng, curl=.7, crumple=.3), rng, blur=1), t, False
    if name == "cut-off":
        a, t = long_bill()
        return camera(photograph(a[: int(a.shape[0] * .62)], rng, curl=.5, crumple=.3), rng, width=900, blur=1), {**t, "total": 0}, False
    raise SystemExit(f"no bill called {name}; there are: {', '.join(NAMES)}")


NAMES = ["curled", "table", "faded", "crumpled", "stained", "long", "handwritten", "smudged", "cut-off"]


# ---------- marking ----------

def mark(text, truth):
    head = re.search(r"^  (.*?) ?(\d{4}-\d\d-\d\d)?, total ([\d.]+)$", text, re.M)
    if not head:
        return "stopped", text.strip().splitlines()[-2].strip() if text.strip() else "no answer"
    total = float(head[3])
    stopped = re.search(r"no split: (.*)", text)
    wrong = [] if total == truth["total"] else [f"total {total:g}, not {truth['total']:g}"]
    if head[2] and head[2] != truth["date"]:
        wrong.append(f"date {head[2]}, not {truth['date']}")
    if stopped:  # the app would still use the total and date it read
        return ("WRONG" if total and wrong else "stopped"), "; ".join(wrong + [stopped[1]])
    got = collections.Counter(float(x) for x in re.findall(r"^      .{44} +([\d.]+)", text, re.M))
    want = collections.Counter(float(x) for x in truth["amounts"])
    if got != want:
        wrong.append(f"items {sorted((got - want).elements())} instead of {sorted((want - got).elements())}")
    if not wrong and not head[2]:
        return "stopped", "no date, so the app asks for it"
    return ("WRONG" if wrong else "right"), "; ".join(wrong)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("out", type=Path); ap.add_argument("names", nargs="*")
    ap.add_argument("--seed", type=int, default=1); ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)
    files, truths = [], {}
    for name in args.names or NAMES:
        picture, truths[name], pdf = make(name, np.random.default_rng([args.seed, NAMES.index(name) if name in NAMES else 0]))
        path = args.out / f"{name}.{'pdf' if pdf else 'jpg'}"
        picture.save(args.out / f"{name}.jpg", quality=72)
        if pdf:
            page = Image.new("RGB", (int(picture.height / 1.414), picture.height), "white")
            page.paste(picture, ((page.width - picture.width) // 2, 0)) if page.width > picture.width else None
            (page if page.width > picture.width else picture).save(path, resolution=200, quality=72)
        files.append(path)
    (args.out / "answers.json").write_text(json.dumps(truths, indent=1))
    if not args.check:
        return
    bad = 0
    for name, path in zip(truths, files):
        run = subprocess.run(["go", "run", "./cmd/receipt-try", str(path.resolve())], cwd=Path(__file__).parents[2], capture_output=True, text=True)
        (args.out / f"{name}.txt").write_text(run.stdout + run.stderr)
        verdict, why = mark(run.stdout, truths[name])
        took = re.search(r"took (\d+s)", run.stdout)
        bad += verdict == "WRONG"
        print(f"{name:12} {verdict:8} {took[1] if took else '':>4}  {why}", flush=True)
    sys.exit(bad > 0)


if __name__ == "__main__":
    main()
