import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { buffers, render, scene, text } from "../public/meadow.js";
import { page } from "../src/page.ts";

const bin = readFileSync(new URL("../public/art/meadow.bin", import.meta.url));
const sc = scene(bin.buffer.slice(bin.byteOffset, bin.byteOffset + bin.byteLength), 800);

test("the meadow reads its points and grows its blades on them", () => {
  assert.equal(sc.w * sc.h, bin.length - 8);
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
