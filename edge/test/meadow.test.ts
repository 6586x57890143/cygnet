import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { buffers, render, scene, text } from "../public/meadow.js";
import { page } from "../src/page.ts";

const bin = readFileSync(new URL("../public/art/meadow.bin", import.meta.url));
const sc = scene(bin.buffer.slice(bin.byteOffset, bin.byteOffset + bin.byteLength), 800);

test("the meadow reads its points and grows its blades on them", () => {
  assert.equal(8 + sc.palette.length * 3 + sc.w * sc.h * 2, bin.length);
  assert.equal(sc.n, 800);
  assert.ok([...sc.kind].includes(4), "some meadow");
  assert.throws(() => scene(new ArrayBuffer(8)), /not a meadow/);
});

test("a frame is the same at the same time, and the wind moves the next", () => {
  const a = buffers(120, 40), b = buffers(120, 40);
  render(sc, a, 1.5);
  render(sc, b, 1.5);
  assert.equal(text(a), text(b));
  render(sc, b, 3.1);
  assert.notEqual(text(a), text(b));
  assert.ok(text(a).replace(/\s/g, "").length > 120 * 40 * 0.4, "the page is mostly drawn");
});

test("weißcord's page is the meadow, with no copy in its card and its photo credited", () => {
  const html = page({ name: "weisscord", title: "weißcord", line: "a quiet salon", minAgeDays: 30 }, 12, { kind: "open" }, "key");
  assert.match(html, /data-scene="meadow"/);
  assert.match(html, /canvas class="meadow"/);
  assert.doesNotMatch(html, /class="kicker"|class="line"|on the list/);
  assert.match(html, /cc by-sa 3\.0/);
  const swan = page({ name: "silcord", line: "x", minAgeDays: 30 }, 12, { kind: "open" }, "key");
  assert.doesNotMatch(swan, /data-scene/);
  assert.match(swan, /canvas class="swan"/);
});

test("a blade is a spring: a gust bows it late, it overshoots, and it settles", async () => {
  const { step, sway } = await import("../public/meadow.js");
  const sim = sway(sc, 0);
  const j = 0;
  const trace: number[] = [];
  for (let t = 0; t <= 20; t += 1 / 30) {
    step(sc, sim, t);
    trace.push(sim.bend[j]);
  }
  assert.ok(trace.every(Number.isFinite), "stays finite");
  const swing = Math.max(...trace) - Math.min(...trace);
  assert.ok(swing > 0.2, `it moves (${swing})`);
  // Speed changes sign often: it rocks, not just leans and returns.
  let turns = 0;
  for (let i = 2; i < trace.length; i++) if ((trace[i] - trace[i - 1]) * (trace[i - 1] - trace[i - 2]) < 0) turns++;
  assert.ok(turns > 10, `it sways back and forth (${turns} turns)`);
});

test("weißcord unfurls as the meadow, its server's own links too", () => {
  const launch = page({ name: "weisscord", title: "weißcord", line: "", minAgeDays: 30 }, 1, { kind: "open" }, "key");
  assert.match(launch, /og:image" content="https:\/\/cygnet\.lol\/art\/meadow-og\.gif/);
  const link = page({ name: "i/abc", title: "weißcord", guild: "1577365685829500983", line: "", minAgeDays: 30, server: true }, 0, { kind: "server", code: "abc", from: "steve", expires: 0, now: 0 }, "key");
  assert.match(link, /data-scene="meadow"/);
  assert.match(link, /meadow-og\.gif/);
  const other = page({ name: "i/abc", title: "elsewhere", guild: "175928847299117063", line: "", minAgeDays: 30, server: true }, 0, { kind: "server", code: "abc", from: "steve", expires: 0, now: 0 }, "key");
  assert.match(other, /art\/og\.gif/);
});

test("weißcord's unfurl is titled wßc, with no line under it", () => {
  const html = page({ name: "weisscord", title: "weißcord", line: "something is gathering", minAgeDays: 30 }, 1, { kind: "open" }, "key");
  assert.match(html, /<meta property="og:title" content="wßc">/);
  assert.doesNotMatch(html, /og:description|name="description"|something is gathering/);
  assert.match(html, /<title>weißcord<\/title>/);
});
