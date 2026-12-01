// The meadow: weißcord's scene, a photograph of the Seiser Alm turned into
// points and drawn the way swan.js draws the swan, as characters, each in
// the photo's own colour: the blue sky, the white snow, the green below.
//
// tools/meadowbake reads the photo into art/meadow.bin: a palette cut from
// it and a grid of points, each with how much ink it takes, its colour and
// what it is (sky, snow and cloud, rock, forest, meadow). Here each kind gets a depth: the meadow lies on a
// ground plane, the forest stands at its far edge, the mountains and clouds
// are far behind and the sky is at infinity. Over the meadow, blades of
// grass and flowers grow from the photo's own ground, at its depth.
//
// Each frame the points are turned into character cells through that
// depth, the nearest kept for each cell. The grass moves as grass does: every
// blade is a damped spring with its own stiffness, pushed by the drag of a
// turbulent wind that gusts across from the left. So a gust bows the blades
// a beat after it arrives, they overshoot and spring back as it passes, the
// tall ones slower than the short, and the tip trails the stem. The grass in
// the photo itself rides a coarse field of the same springs. The pointer moves the eye a little, so the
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
// The marks a cell can be, light to dark.
export const ramp = " .,:;-=+*#%@";
export const LEVELS = ramp.length;
// A cell's colour is a key: the palette's own first, then the blades'
// greens, faint to bright (BLADE + 0 to 3), then the flowers': edelweiss,
// gentian, alpine rose, arnica (FLOWER + 0 to 3).
export const BLADES = 4, FLOWERS = 4;
const S = 10; // floats a blade
// The photo's own grass sways on a field of GW by GH springs over the
// meadow's rows, from TOP down.
const GW = 96, GH = 24, TOP = 0.55;
const heads = [42, 64, 111, 37]; // * @ o %

// scene reads meadow.bin and grows the blades: n of them, rooted on
// meadow points chosen at random.
export function scene(bin, n = 4000) {
  const v = new DataView(bin);
  const magic = String.fromCharCode(v.getUint8(0), v.getUint8(1), v.getUint8(2), v.getUint8(3));
  if (magic !== "MDW2") throw new Error("not a meadow");
  const w = v.getUint16(4, true), h = v.getUint16(6, true);
  const P = 48;
  const palette = [];
  for (let j = 0; j < P; j++) palette.push([v.getUint8(8 + j * 3), v.getUint8(9 + j * 3), v.getUint8(10 + j * 3)]);
  const raw = new Uint8Array(bin, 8 + P * 3, w * h * 2);
  const ink = new Uint8Array(w * h), kind = new Uint8Array(w * h), hue = new Uint8Array(w * h), z = new Float32Array(w * h);
  // Each point's grain (how far its mark strays from its shade) and how
  // tall its grass stands, fixed once.
  const grain = new Float32Array(w * h), tall = new Float32Array(w * h);
  const meadows = [];
  for (let i = 0; i < w * h; i++) {
    ink[i] = raw[i * 2] >> 3;
    kind[i] = raw[i * 2] & 7;
    hue[i] = raw[i * 2 + 1];
    z[i] = depth(kind[i], Math.floor(i / w) / h);
    grain[i] = (hash((i % w) * 3, Math.floor(i / w)) - 0.5) * 1.1;
    tall[i] = hash(i % w, Math.floor(i / w)) ** 2;
    if (kind[i] === MEADOW) meadows.push(i);
  }
  // A blade: its root (u, v on the photo), its depth, height, how much the
  // wind catches it, phase, a lean of its own, its flower (0 for none), and
  // as a spring its natural frequency (rad/s, lower for a taller blade) and
  // damping ratio.
  const blades = new Float32Array(n * S);
  let seed = 7;
  const r = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  for (let k = 0; k < n; k++) {
    const i = meadows[Math.floor(r() * meadows.length)];
    const o = k * S;
    blades[o] = ((i % w) + r()) / w;
    blades[o + 1] = (Math.floor(i / w) + r()) / h;
    blades[o + 2] = z[i];
    const f = r() < 0.07 ? 1 + Math.floor(r() * 4) : 0;
    blades[o + 3] = f ? 0.8 + 0.5 * r() : 0.4 + 0.8 * r() ** 1.4;
    blades[o + 4] = 0.6 + 0.8 * r();
    blades[o + 5] = r() * Math.PI * 2;
    blades[o + 6] = (r() - 0.4) * 0.6;
    blades[o + 7] = f;
    blades[o + 8] = (2 * Math.PI * (0.9 + 0.9 * r())) / Math.sqrt(blades[o + 3]);
    blades[o + 9] = 0.12 + 0.22 * r();
  }
  return { w, h, palette, blade: P, flower: P + BLADES, keys: P + BLADES + FLOWERS, ink, kind, hue, z, grain, tall, n, blades };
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

// wind is the wind's speed at u (across the photo) and depth z at t, about
// 0.3 in a lull to 1.6 in a gust: a breeze, turbulence in three sizes
// travelling downwind, and two gust fronts that sweep across from the left,
// sharp where they arrive and slow to let go. A blade feels its drag, the
// square of it.
export function wind(u, z, t) {
  let v = 0.45 + 0.1 * Math.sin(t * 0.21);
  v += 0.16 * Math.sin(u * 19 - t * 1.7 + z * 0.6) + 0.09 * Math.sin(u * 53 - t * 3.3 + z * 1.4) + 0.05 * Math.sin(u * 131 - t * 6.4 + z * 2.3);
  for (let k = 0; k < 2; k++) {
    const q = (((t + k * 5.3) % 10.6) / 10.6) * 1.9 - 0.45;
    const d = u - q + 0.03 * Math.sin(z * 1.7 + k * 2) + 0.012 * z;
    const s = d > 0 ? 0.05 : 0.16;
    v += 0.85 * Math.exp(-(d * d) / (2 * s * s)) * (0.75 + 0.25 * Math.sin(k * 5 + t * 0.3));
  }
  return Math.max(0, v);
}

const drag = (u, z, t) => {
  const v = wind(u, z, t);
  return v * v;
};

// rest is where a blade settles in a steady wind: the shape a still frame
// draws, and where the springs start.
const rest = (own, flex, u, z, t) => own + flex * (0.15 + 0.45 * drag(u, z, t));

// field is the depth of the field's row gy.
const field = (gy) => 1.6 / Math.max(0.06, TOP + ((gy + 0.5) / GH) * (1 - TOP) - 0.52);

// sway is the grass's moving state: each blade's bend and its speed, the
// field's for the photo's grass, and the pointer's push on each blade from
// the last frame drawn.
export function sway(sc, t = 0) {
  const s = { t, bend: new Float32Array(sc.n), vel: new Float32Array(sc.n), push: new Float32Array(sc.n), fb: new Float32Array(GW * GH), fv: new Float32Array(GW * GH) };
  const bl = sc.blades;
  for (let j = 0; j < sc.n; j++) s.bend[j] = rest(bl[j * S + 6], bl[j * S + 4], bl[j * S], bl[j * S + 2], t);
  for (let i = 0; i < GW * GH; i++) s.fb[i] = 0.15 + 0.45 * drag((i % GW) / GW, field(Math.floor(i / GW)), t);
  return s;
}

// step moves s on to t: each spring is pulled toward where the wind would
// hold it, slowed by its damping and carried by its speed, in steps short
// enough to stay steady at any frame rate.
export function step(sc, s, t) {
  const dt = clamp(t - s.t, 0, 0.1);
  s.t = t;
  const n = Math.ceil(dt / 0.012);
  if (!n) return;
  const h = dt / n;
  const bl = sc.blades;
  for (let j = 0; j < sc.n; j++) {
    const o = j * S;
    const w0 = bl[o + 8], ze = bl[o + 9];
    // The wind is read once a frame; it changes slowly against the step.
    const target = rest(bl[o + 6], bl[o + 4], bl[o], bl[o + 2], t) + s.push[j];
    let b = s.bend[j], v = s.vel[j];
    for (let k = 0; k < n; k++) {
      v += (w0 * w0 * (target - b) - 2 * ze * w0 * v) * h;
      b += v * h;
    }
    s.bend[j] = clamp(b, -1.6, 1.6);
    s.vel[j] = v;
  }
  const w0 = 2 * Math.PI * 1.1, ze = 0.22;
  for (let i = 0; i < GW * GH; i++) {
    const target = 0.15 + 0.45 * drag((i % GW) / GW, field(Math.floor(i / GW)), t);
    let b = s.fb[i], v = s.fv[i];
    for (let k = 0; k < n; k++) {
      v += (w0 * w0 * (target - b) - 2 * ze * w0 * v) * h;
      b += v * h;
    }
    s.fb[i] = b;
    s.fv[i] = v;
  }
}

// buffers is a grid's worth of cells, reused frame to frame: a glyph, a
// colour key and a depth.
export function buffers(cols, rows) {
  const n = cols * rows;
  return { cols, rows, glyph: new Uint16Array(n), key: new Uint8Array(n), z: new Float32Array(n) };
}

// render draws sc into b at t. aspect is a cell's width over its height;
// light is true for ink on paper (dark marks where the photo is dark) and
// false for light on a dark page; lean, -1 to 1 each way, moves the eye;
// hand, a cell, pushes the grass under the pointer aside; sim is the
// grass's state from sway() and step(), or none for the grass at rest.
export function render(sc, b, t, { aspect = 0.6, light = true, lean = [0, 0], hand = null, sim = null } = {}) {
  const sw = sim ?? sway(sc, t);
  const { cols, rows, glyph, key, z: zb } = b;
  glyph.fill(32);
  key.fill(0);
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
    key[i] = lv;
  };
  const shift = (z) => (z > 1e5 ? 0 : (lean[0] * 0.12 * px) / z);
  const lift = (z) => (z > 1e5 ? 0 : (lean[1] * 0.06 * k) / z);

  // The photo's points.
  const { w, h, ink, kind, hue, z, grain, tall } = sc;
  const cw = px / w;
  // A point finer than the grid would only be overdrawn: step over them.
  const sx = Math.max(1, Math.floor(1 / cw)), sy = Math.max(1, Math.floor(h / k));
  for (let y = 0; y < h; y += sy) {
    const v = y / h;
    const gy = Math.floor(((v - TOP) / (1 - TOP)) * GH);
    for (let x = 0; x < w; x += sx) {
      const i = y * w + x;
      const zz = z[i];
      const u = x / w;
      let dx = 0;
      if (kind[i] === MEADOW || (kind[i] === FOREST && zz < 16)) {
        // The grass the photo holds sways on the field's springs.
        const g = gy >= 0 && gy < GH ? sw.fb[gy * GW + Math.floor(u * GW)] : 0.5;
        dx = g * tall[i] * Math.min(1, 3 / zz) * cw * 1.8;
      }
      let d = ink[i] / 31;
      if (!light) d = 1 - d;
      // On paper the sky is a field of marks in its blue, and the snow and
      // clouds are lighter marks in their white, so both show.
      else if (kind[i] === SKY) d = 0.68 + 0.22 * (1 - v / 0.6) + (d - 0.3) * 0.2;
      else if (kind[i] === WHITE) d = 0.3 + d * 0.5;
      else if (kind[i] === ROCK) d = Math.min(1, 0.2 + d * 1.3);
      else d = 0.25 + d * 0.75;
      // A little grain, so a flat field breaks into marks.
      const lv = clamp(Math.floor(d * (LEVELS - 0.01) + grain[i]), 0, LEVELS - 1);
      if (lv === 0) continue;
      put(ox + u * px + dx + shift(zz), oy + v * k + lift(zz), zz, ramp.charCodeAt(lv), hue[i]);
    }
  }

  // The blades, bowing along +x with the wind, each a curve of marks whose
  // character follows its stroke; a flower at the tip of some.
  const bl = sc.blades;
  const reach = rows * 0.16;
  for (let j = 0; j < sc.n; j++) {
    const o = j * S;
    const u = bl[o], v = bl[o + 1], zz = bl[o + 2], hgt = bl[o + 3], f = bl[o + 7];
    const rootC = ox + u * px + shift(zz);
    const rootR = oy + v * k + lift(zz);
    const len = (k * 0.32 * hgt) / zz;
    if (rootR - len > rows || rootC < -len || rootC > cols + len) continue;
    // The pointer pushes the blades under it aside; the springs carry the
    // push, so they swing back after the hand has gone.
    let push = 0;
    if (hand) {
      const dc = rootC - hand[0], dr = rootR - hand[1];
      const d = Math.hypot(dc * aspect, dr);
      if (d < reach) push = Math.sign(dc || 1) * (1 - d / reach) ** 2 * 2.2;
    }
    if (sim) sim.push[j] = push;
    const bend = sw.bend[j];
    // The tip trails the stem: it bends on by how fast the blade is moving.
    const whip = sim ? clamp(sim.vel[j] * 0.05, -0.4, 0.4) : 0;
    const steps = clamp(Math.ceil(len * 1.4), 1, 40);
    // Nearer blades are brighter, and a blade bowed far over shows the
    // pale of its underside, so a gust runs across the meadow as a sheen.
    const shade = clamp(Math.floor(Math.min(1, 3 / zz) * 2 + Math.max(0, bend - 0.7) * 2.2), 0, BLADES - 1);
    for (let s1 = 1; s1 <= steps; s1++) {
      const s = s1 / steps;
      const bs = bend + whip * s * s;
      const across = (bs * len * s ** 1.6 * 0.8) / aspect;
      const up = len * s * (1 - 0.25 * bs * bs * s);
      const m = (1.6 * bs * s ** 0.6 * 0.8) / Math.max(0.08, 1 - 0.5 * bs * bs * s);
      let g2 = m > 1.8 ? 95 : m > 0.26 ? 47 : m < -1.8 ? 95 : m < -0.26 ? 92 : 124; // _ / \ |
      let lv = sc.blade + shade;
      if (s1 === steps && f) {
        g2 = heads[f - 1];
        lv = sc.flower + f - 1;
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
