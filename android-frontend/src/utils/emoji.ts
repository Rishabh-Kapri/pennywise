function isEmojiStart(cp: number): boolean {
  return (
    cp >= 0x1f000 || // pictographs, emoticons, flags, transport…
    (cp >= 0x2600 && cp <= 0x27bf) || // misc symbols, dingbats
    (cp >= 0x2300 && cp <= 0x23ff) || // ⌚ ⏰
    (cp >= 0x2b00 && cp <= 0x2bff) || // ⭐ ⬆
    (cp >= 0x2190 && cp <= 0x21ff) || // arrows
    cp === 0x00a9 ||
    cp === 0x00ae ||
    cp === 0x203c ||
    cp === 0x2049 ||
    cp === 0x2122 ||
    cp === 0x2139 ||
    cp === 0x3030 ||
    cp === 0x303d
  );
}

const isRegionalIndicator = (cp: number) => cp >= 0x1f1e6 && cp <= 0x1f1ff;

/**
 * The emoji a name starts with ("🍔 Food" → "🍔"), whole: with its variation
 * selector, skin tone, joined parts (👨‍👩‍👧) or flag pair. Null when the name
 * starts with anything else. Walks code points by hand: `charAt(0)` would cut
 * a surrogate pair in half and draw "?".
 */
export function leadingEmoji(name: string): string | null {
  const chars = Array.from(name.trim());
  const first = chars[0];
  if (!first || !isEmojiStart(first.codePointAt(0) ?? 0)) return null;
  let out = first;
  for (let i = 1; i < chars.length; i++) {
    const char = chars[i];
    const cp = char.codePointAt(0) ?? 0;
    if (char === '\uFE0F' || char === '\u20E3' || (cp >= 0x1f3fb && cp <= 0x1f3ff)) {
      out += char;
    } else if (char === '\u200D' && chars[i + 1]) {
      out += char + chars[i + 1];
      i++;
    } else if (isRegionalIndicator(cp) && Array.from(out).length === 1 && isRegionalIndicator(first.codePointAt(0) ?? 0)) {
      out += char;
    } else {
      break;
    }
  }
  return out;
}

/** The first letter of a name, by code point, upper-cased; "?" for an empty one. */
export function initialOf(name: string): string {
  return (Array.from(name.trim())[0] ?? '?').toUpperCase();
}
