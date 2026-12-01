// The meadow: weißcord's scene, a photograph of the Seiser Alm turned into
// points and drawn the way swan.js draws the swan, as characters, one
// colour, blue on white.
//
// tools/meadowbake reads the photo into art/meadow.bin: a grid of points,
// each with how much ink it takes and what it is (sky, snow and cloud,
// rock, forest, meadow). Here each kind gets a depth: the meadow lies on a
// ground plane, the forest stands at its far edge, the mountains and clouds
// are far behind and the sky is at infinity. Over the meadow, blades of
// grass and flowers grow from the photo's own ground, at its depth.
//
// Each frame the points are turned into character cells through that
// depth, the nearest kept for each cell. The wind runs through as gusts that
// travel across the meadow: the grass in the photo shivers and the blades
// bow, more the nearer they are. The pointer moves the eye a little, so the
// near meadow slides against the mountains.
//
// render() is a pure function of the scene, the grid and the time, so the
// still frame a page without script shows is drawn by this same file.

const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
const hash = (a, b) => {
  const s = Math.sin(a * 12.9898 + b * 78.233) * 43758.5453;
  return s - Math.floor(s);
};

export const SKY = 0, WHITE = 1, ROCK = 2, FOREST = 3, MEADOW = 4;
// The marks a cell can be, light to dark. A flower is drawn at full ink.
export const ramp = " .,:;-=+*#%@";
export const LEVELS = ramp.length;
const FLOWER = LEVELS; // a level of its own, so it can take its own colour
const heads = [42, 64, 111, 37]; // * @ o %

// scene reads meadow.bin and grows the blades: n of them, rooted on
// meadow points chosen at random.
export function scene(bin, n = 4000) {
  const v = new DataView(bin);
  const magic = String.fromCharCode(v.getUint8(0), v.getUint8(1), v.getUint8(2), v.getUint8(3));
  if (magic !== "MDW1") throw new Error("not a meadow");
  const w = v.getUint16(4, true), h = v.getUint16(6, true);
  const raw = new Uint8Array(bin, 8, w * h);
  const ink = new Uint8Array(w * h), kind = new Uint8Array(w * h), z = new Float32Array(w * h);
  // Each point's grain (how far its mark strays from its shade) and how
  // tall its grass stands, fixed once.
  const grain = new Float32Array(w * h), tall = new Float32Array(w * h);
  const meadows = [];
  for (let i = 0; i < w * h; i++) {
    ink[i] = raw[i] >> 3;
    kind[i] = raw[i] & 7;
    z[i] = depth(kind[i], Math.floor(i / w) / h);
    grain[i] = (hash((i % w) * 3, Math.floor(i / w)) - 0.5) * 1.1;
    tall[i] = hash(i % w, Math.floor(i / w)) ** 2;
    if (kind[i] === MEADOW) meadows.push(i);
  }
  // A blade: its root (u, v on the photo), its depth, height, stiffness,
  // phase, a lean of its own and its flower (0 for none).
  const blades = new Float32Array(n * 8);
  let seed = 7;
  const r = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  for (let k = 0; k < n; k++) {
    const i = meadows[Math.floor(r() * meadows.length)];
    const o = k * 8;
    blades[o] = ((i % w) + r()) / w;
    blades[o + 1] = (Math.floor(i / w) + r()) / h;
    blades[o + 2] = z[i];
    const f = r() < 0.07 ? 1 + Math.floor(r() * 4) : 0;
    blades[o + 3] = f ? 0.8 + 0.5 * r() : 0.4 + 0.8 * r() ** 1.4;
    blades[o + 4] = 0.6 + 0.8 * r();
    blades[o + 5] = r() * Math.PI * 2;
    blades[o + 6] = (r() - 0.4) * 0.6;
    blades[o + 7] = f;
  }
  return { w, h, ink, kind, z, grain, tall, n, blades, gusts: new Float32Array(w) };
}

// depth is how far a point of kind at row y (0 top, 1 foot) is. The meadow
// is a ground plane rising to the photo's treeline; everything behind it
// is far, the clouds farther, the sky never moves.
function depth(kind, y) {
  switch (kind) {
    case MEADOW:
      return 1.6 / Math.max(0.06, y - 0.52);
    case FOREST:
      return y > 0.62 ? 1.6 / Math.max(0.06, y - 0.52) : 16;
    case ROCK:
      return 70;
    case WHITE:
      return y < 0.4 ? 260 : 70;
    default:
      return 1e6;
  }
}

// gust is how hard a gust blows at u (across the photo) and depth z at t,
// 0 to about 1: two fronts sweep across from the left, sharp where they
// arrive, slow to let go.
export function gust(u, z, t) {
  let g = 0;
  for (let k = 0; k < 2; k++) {
    const q = (((t + k * 4.3) % 8.6) / 8.6) * 1.8 - 0.4;
    const d = u - q + 0.03 * Math.sin(z * 1.7 + k * 2) + 0.012 * z;
    const s = d > 0 ? 0.045 : 0.14;
    g += Math.exp(-(d * d) / (2 * s * s)) * (0.8 + 0.2 * Math.sin(k * 5 + t * 0.3));
  }
  return Math.min(1.2, g);
}

// buffers is a grid's worth of cells, reused frame to frame: a glyph, a
// level (0 bare to LEVELS-1 darkest, FLOWER for a flower) and a depth.
export function buffers(cols, rows) {
  const n = cols * rows;
  return { cols, rows, glyph: new Uint16Array(n), level: new Uint8Array(n), z: new Float32Array(n) };
}

// render draws sc into b at t. aspect is a cell's width over its height;
// light is true for ink on paper (dark marks where the photo is dark) and
// false for light on a dark page; lean, -1 to 1 each way, moves the eye;
// hand, a cell, parts the grass under the pointer.
export function render(sc, b, t, { aspect = 0.6, light = true, lean = [0, 0], hand = null } = {}) {
  const { cols, rows, glyph, level, z: zb } = b;
  glyph.fill(32);
  level.fill(0);
  zb.fill(Infinity);
  // The photo covers the grid like a cover-fit background: k cells of
  // height to the photo's height, held a little above the middle so a tall
  // screen keeps the peaks and the meadow.
  const ratio = sc.w / sc.h;
  const k = Math.max(rows, (cols * aspect) / ratio) * 1.04;
  const px = (ratio * k) / aspect; // the photo's width in cells
  const ox = cols / 2 - px / 2;
  const oy = rows * 0.56 - k * 0.58;
  const put = (c, r, z, g, lv) => {
    c = Math.round(c);
    r = Math.round(r);
    if (c < 0 || c >= cols || r < 0 || r >= rows) return;
    const i = r * cols + c;
    if (z >= zb[i]) return;
    zb[i] = z;
    glyph[i] = g;
    level[i] = lv;
  };
  const shift = (z) => (z > 1e5 ? 0 : (lean[0] * 0.12 * px) / z);
  const lift = (z) => (z > 1e5 ? 0 : (lean[1] * 0.06 * k) / z);

  // The photo's points.
  const { w, h, ink, kind, z, grain, tall, gusts } = sc;
  const cw = px / w;
  // A point finer than the grid would only be overdrawn: step over them.
  const sx = Math.max(1, Math.floor(1 / cw)), sy = Math.max(1, Math.floor(h / k));
  for (let y = 0; y < h; y += sy) {
    const v = y / h;
    // The gust along this row, read every fourth point and held between.
    const zr = z[y * w + Math.floor(w / 2)];
    if (zr < 16) for (let x = 0; x < w; x += 4) gusts[x] = gust(x / w, zr, t);
    for (let x = 0; x < w; x += sx) {
      const i = y * w + x;
      const zz = z[i];
      const u = x / w;
      let dx = 0;
      if (kind[i] === MEADOW || (kind[i] === FOREST && zz < 16)) {
        // The grass the photo holds shivers as the gust goes over it.
        const g = gusts[x & ~3];
        dx = (g * 0.9 + 0.12 * Math.sin(t * 2.3 + x * 0.7)) * tall[i] * (3 / zz) * cw * 1.6;
      }
      let d = ink[i] / 31;
      if (!light) d = 1 - d;
      // Weiß und blau: on paper the sky is the blue, deepest overhead, and
      // the snow and clouds are the white left standing in it.
      else if (kind[i] === SKY) d = 0.6 + 0.22 * (1 - v / 0.6) + (d - 0.3) * 0.25;
      else if (kind[i] === WHITE) d *= 0.4;
      else if (kind[i] === ROCK) d = Math.min(1, 0.12 + d * 1.35);
      // A little grain, so a flat field breaks into marks.
      const lv = clamp(Math.floor(d * (LEVELS - 0.01) + grain[i]), 0, LEVELS - 1);
      if (lv === 0) continue;
      put(ox + u * px + dx + shift(zz), oy + v * k + lift(zz), zz, ramp.charCodeAt(lv), lv);
    }
  }

  // The blades, bowing along +x with the wind, each a curve of marks whose
  // character follows its stroke; a flower at the tip of some.
  const bl = sc.blades;
  const reach = rows * 0.16;
  for (let j = 0; j < sc.n; j++) {
    const o = j * 8;
    const u = bl[o], v = bl[o + 1], zz = bl[o + 2], hgt = bl[o + 3], flex = bl[o + 4], ph = bl[o + 5], own = bl[o + 6], f = bl[o + 7];
    const rootC = ox + u * px + shift(zz);
    const rootR = oy + v * k + lift(zz);
    const len = (k * 0.32 * hgt) / zz;
    if (rootR - len > rows || rootC < -len || rootC > cols + len) continue;
    const g = gust(u, zz, t);
    let bend = own + (0.38 + 0.16 * Math.sin(u * 30 - t * 1.4) + 0.06 * Math.sin(t * 5.1 + ph) + g) * flex;
    if (hand) {
      const dc = rootC - hand[0], dr = rootR - hand[1];
      const d = Math.hypot(dc * aspect, dr);
      if (d < reach) bend += Math.sign(dc || 1) * (1 - d / reach) ** 2 * 2.4;
    }
    bend = clamp(bend, -1.5, 1.5);
    const steps = clamp(Math.ceil(len * 1.4), 1, 40);
    const dark = light ? 0.55 + 0.4 * Math.min(1, 3 / zz) : 0.45 + 0.5 * Math.min(1, 3 / zz);
    for (let s1 = 1; s1 <= steps; s1++) {
      const s = s1 / steps;
      const across = (bend * len * s ** 1.6 * 0.8) / aspect;
      const up = len * s * (1 - 0.25 * bend * bend * s);
      const m = (1.6 * bend * s ** 0.6 * 0.8) / Math.max(0.08, 1 - 0.5 * bend * bend * s);
      let g2 = m > 1.8 ? 95 : m > 0.26 ? 47 : m < -1.8 ? 95 : m < -0.26 ? 92 : 124; // _ / \ |
      let lv = clamp(Math.round(dark * (LEVELS - 1) * (0.7 + 0.3 * s)), 1, LEVELS - 1);
      if (s1 === steps && f) {
        g2 = heads[f - 1];
        lv = FLOWER;
      } else if (steps < 3) g2 = s1 === steps ? 39 : 44; // ' ,
      put(rootC + across, rootR - up, zz - 0.001 * s1, g2, lv);
    }
  }
}

// text is b as lines of characters, the frame a page without script shows.
export function text(b) {
  const out = [];
  for (let r = 0; r < b.rows; r++) out.push(String.fromCharCode(...b.glyph.subarray(r * b.cols, (r + 1) * b.cols)).trimEnd());
  return out.join("\n");
}
