// The main colours of a logo, found in the browser: nothing is sent anywhere.

const near = (a: number[], b: number[]) => Math.abs(a[0] - b[0]) + Math.abs(a[1] - b[1]) + Math.abs(a[2] - b[2]);
const hex = (c: number[]) => "#" + c.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("");

/** The colours most of a picture is painted in (RGBA bytes), without white, black and greys; the largest first. */
export function mainColours(px: ArrayLike<number>, most = 4): string[] {
  const by = new Map<number, { n: number; sum: number[] }>();
  for (let i = 0; i + 3 < px.length; i += 4) {
    const c = [px[i], px[i + 1], px[i + 2]], hi = Math.max(...c), lo = Math.min(...c);
    if (px[i + 3] < 160 || hi - lo < 36 || hi < 40 || lo > 225) continue; // see-through, grey, black, white
    const k = ((c[0] >> 4) << 8) | ((c[1] >> 4) << 4) | (c[2] >> 4), x = by.get(k) ?? { n: 0, sum: [0, 0, 0] };
    x.n++; c.forEach((v, j) => { x.sum[j] += v; });
    by.set(k, x);
  }
  // shades of one colour, as the edges of letters have, count as that colour
  const found: { n: number; c: number[] }[] = [];
  for (const x of [...by.values()].sort((a, b) => b.n - a.n)) {
    const c = x.sum.map((v) => v / x.n), same = found.find((f) => near(f.c, c) < 90);
    if (same) same.n += x.n; else found.push({ n: x.n, c });
  }
  const all = found.reduce((n, f) => n + f.n, 0);
  return found.sort((a, b) => b.n - a.n).filter((f) => f.n >= all * 0.04).slice(0, most).map((f) => hex(f.c));
}

/** The same for a picture as the page has it (a data: address). Nothing when it cannot be read. */
export function coloursOf(src: string): Promise<string[]> {
  return new Promise((done) => {
    const img = new Image();
    img.onerror = () => done([]);
    img.onload = () => {
      try {
        const k = Math.min(1, 96 / Math.max(img.naturalWidth || 96, img.naturalHeight || 96)), c = document.createElement("canvas");
        c.width = Math.max(1, Math.round((img.naturalWidth || 96) * k)); c.height = Math.max(1, Math.round((img.naturalHeight || 96) * k));
        const g = c.getContext("2d", { willReadFrequently: true })!;
        g.drawImage(img, 0, 0, c.width, c.height);
        done(mainColours(g.getImageData(0, 0, c.width, c.height).data));
      } catch { done([]); }
    };
    img.src = src;
  });
}
