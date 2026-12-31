"""tap.py <text>: taps the first thing on screen with that text. tap.py '?' lists what's there."""
import re
import sys
import time

import uiautomator2

# Unlike `uiautomator dump`, this reads the screen while something is moving on it.
device = uiautomator2.connect("127.0.0.1:5555")


def nodes():
    found = re.findall(r"<node [^>]*>", device.dump_hierarchy())
    return [(n, [t for t in (field(n, "text"), field(n, "content-desc")) if t]) for n in found]


def field(node, name):
    return re.search(rf' {name}="([^"]*)"', node).group(1)


want = sys.argv[1]
if want == "?":
    print("\n".join(dict.fromkeys(text for _, texts in nodes() for text in texts)))
    sys.exit()
for _ in range(10):  # it may still be loading
    for node, texts in nodes():
        if any(want in text for text in texts):
            left, top, right, bottom = map(int, re.findall(r"\d+", field(node, "bounds")))
            device.click((left + right) // 2, (top + bottom) // 2)
            print("tapped", texts[0])
            sys.exit()
    time.sleep(0.5)
sys.exit(f"not on screen: {want}")
