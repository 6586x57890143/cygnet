// meadow-still writes src/meadow-still.ts: the meadow drawn once, as text,
// for a page without script. Run it after tools/meadowbake.
//
//   node tools/meadow-still.mjs
import { readFileSync, writeFileSync } from "node:fs";
import { buffers, render, scene, text } from "../public/meadow.js";

const bin = readFileSync(new URL("../public/art/meadow.bin", import.meta.url));
const sc = scene(bin.buffer.slice(bin.byteOffset, bin.byteOffset + bin.byteLength), 2500);
const b = buffers(200, 68);
render(sc, b, 2.6);
writeFileSync(
  new URL("../src/meadow-still.ts", import.meta.url),
  `// Written by tools/meadow-still.mjs from public/art/meadow.bin: the meadow
// as text, for a page without script. Derived from Seiser Alm 06 by H. Zell,
// CC BY-SA 3.0 (public/art/MEADOW-LICENSE.txt).
export const meadowStill = ${JSON.stringify(text(b))};
`,
);
