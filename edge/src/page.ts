// The pages a launch has, drawn on the server so each works without
// script. app.js adds what moves: the ASCII field behind, the swan growing
// in front, the server's picture coming in, numbers counting up, the copy
// button, the wait page checking quietly, and the button an emailed link's
// page presses for the person, so a mail scanner that only fetches the
// link confirms nothing.
//
// The voice is a person texting: lowercase, no punctuation, one thought a
// line. A line break does what a full stop would.

import type { Launch } from "./signup.ts";
import type { Bird } from "./store.ts";
import { frame, model, text } from "../public/swan.js";
import { meadowStill } from "./meadow-still.ts";

export interface Invite {
  hash: string;
  made: number;
  expires: number;
  spent_at: number | null;
  revoked: number | null;
}

export type View =
  | { kind: "open"; seal?: boolean }
  | { kind: "closed" }
  | { kind: "opened" }
  | { kind: "in"; rank: number | null; held: string | null; released: number; left: number; invites: Invite[]; now: number; sealed?: boolean; seal?: boolean; admitted?: boolean; here?: boolean }
  | { kind: "invited"; code: string; expires: number; now: number }
  | { kind: "server"; code: string; from: string; expires: number; now: number }
  | { kind: "sent"; to: string; expires: number; now: number; what: string }
  | { kind: "confirm"; token: string }
  | { kind: "confirmed" }
  | { kind: "minted"; link: string; expires: number; now: number }
  | { kind: "error"; why: string }
  | { kind: "list"; rows: Row[] }
  | { kind: "home" }
  | { kind: "privacy"; controller: string; contact: string; forget?: boolean }
  | { kind: "forgotten" };

// esc escapes text for HTML; lines also turns each line into its own.
// Row is one member as the list shows them to the launch's owner.
export interface Row {
  user: string;
  sponsor: string | null;
  place: number;
  released: number;
  held: string | null;
}

export function esc(s: string): string {
  return s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}
const lines = (s: string) => esc(s).replaceAll("\n", "<br>");

// span is a duration in its two largest units, as UX.md has them: 45s,
// 12m 0s, 3h 12m, 2d 4h.
export function span(ms: number): string {
  const units = [[86400, "d"], [3600, "h"], [60, "m"], [1, "s"]] as const;
  const s = Math.max(0, Math.round(ms / 1000));
  const i = units.findIndex(([size]) => s >= size);
  if (i < 0 || i === units.length - 1) return `${s}s`;
  const [big, u] = units[i];
  const [small, v] = units[i + 1];
  return `${Math.floor(s / big)}${u} ${Math.floor((s % big) / small)}${v}`;
}

// grown is how grown the swan is for a view: a cygnet on arrival, half
// grown on the way in, a swan once someone's in or has invites to give.
export function grown(view: View): number {
  return [0, 0.55, 1][stage(view)];
}

function stage(view: View): number {
  switch (view.kind) {
    case "in":
      return view.rank === null || view.released > 0 ? 2 : 1;
    case "minted":
    case "home":
      return 2;
    case "sent":
    case "confirm":
    case "confirmed":
      return 1;
    default:
      return 0;
  }
}

// still is the swan at t as text, the frame a page without script shows
// and app.js draws over. One for each stage, so it's drawn once.
const stills = new Map<number, string>();
export function still(t: number): string {
  let s = stills.get(t);
  if (!s) {
    s = text(frame(model(t), 96, 40, -0.55, 0.14), 96, 40);
    stills.set(t, s);
  }
  return s;
}

// scenes is the launches whose page isn't the swan's, by the launch's name,
// and the servers', by guild, for the pages their members' links lead to.
// The art is the Worker's, so which gets which lives here.
const scenes: Record<string, "meadow"> = { weisscord: "meadow", "1577365685829500983": "meadow" };

const widget = (sitekey: string) =>
  `<div class="cf-turnstile" data-sitekey="${esc(sitekey)}" data-theme="auto" data-size="flexible" data-appearance="interaction-only"></div>`;

// when is how someone on the list gets in at their turn: cygnet adds them
// with the sign in they sealed to her, or their way in waits on this page.
// Gate is the one Turnstile check a page carries: the first action on it
// holds the widget in its form, and every other action's buttons submit
// through that form to their own address, so a person is asked once.
class Gate {
  private placed = false;
  private sitekey: string;
  constructor(sitekey: string) {
    this.sitekey = sitekey;
  }
  // form is an action at action with buttons, a form of its own the first
  // time and buttons into the first one's after.
  form(action: string, buttons: string): string {
    if (!this.placed) {
      this.placed = true;
      return `<form id="act" method="post" action="${action}">${widget(this.sitekey)}${buttons}</form>`;
    }
    return `<div class="also">${buttons.replaceAll("<button ", `<button form="act" formaction="${action}" `)}</div>`;
  }
}

function when(l: Launch, v: Extract<View, { kind: "in" }>, gate: Gate): string {
  if (v.admitted && v.here) {
    const open = l.guild ? `<br><a href="https://discord.com/channels/${esc(l.guild)}">open ${esc(l.title ?? l.name)} in discord</a>` : "";
    return `<p class="note ok">youre in${open}</p>`;
  }
  if (v.admitted && v.sealed) return `<p class="note ok">its your turn<br>cygnet is adding you now so look for the server in discord</p>`;
  if (v.admitted) {
    return `<p class="note ok">its your turn<br>your way in is ready</p>
      ${gate.form(`/${esc(l.name)}/in`, `<button type="submit" name="how" value="add">take me in</button><button class="quiet" type="submit" name="how" value="invite">send me an invite instead</button>`)}
      <p class="fine">you sign in with discord and cygnet adds you to the server<br>or she makes an invite only you can use for 5 minutes</p>`;
  }
  if (v.sealed) {
    return `<div class="row"><span class="k">when it opens</span><span>cygnet adds you<br><span class="dim">with the sign in you locked for her</span></span></div>
      <form method="post" action="/${esc(l.name)}/unseal"><button class="quiet" type="submit">never mind and drop it</button></form>`;
  }
  if (!v.seal) return "";
  return `<div class="row"><span class="k">when it opens</span><span>your way in shows up here<br><span class="dim">or cygnet can add you herself</span></span></div>
      ${gate.form(`/${esc(l.name)}/seal`, `<button class="quiet" type="submit">add me when it opens</button>`)}`;
}

function invites(l: Launch, v: Extract<View, { kind: "in" }>, gate: Gate): string {
  if (!v.released) return `<div class="row"><span class="k">invites</span><span>not yet<br><span class="dim">they go to the front of the line first</span></span></div>`;
  const rows = v.invites
    .map((i) => {
      const ago = `<span class="dim">${span(v.now - i.made)} ago</span>`;
      if (i.spent_at) return `<li><span class="ok">used</span>${ago}</li>`;
      if (i.revoked) return `<li><span class="dim">taken back</span>${ago}</li>`;
      if (i.expires <= v.now) return `<li><span class="dim">ran out and came back to you</span>${ago}</li>`;
      return `<li><span>open for ${span(i.expires - v.now)}</span><form method="post" action="/${esc(l.name)}/revoke"><input type="hidden" name="invite" value="${esc(i.hash)}"><button class="quiet" type="submit">take it back</button></form></li>`;
    })
    .join("");
  const make = v.left
    ? `${gate.form(`/${esc(l.name)}/issue`, `<button type="submit">make an invite</button>`)}
      <p class="fine">each invite is a link for one person and lasts 2 days<br>we email you a link first to make sure its really you<br>whoever you bring in is tied to you</p>`
    : "";
  const pips = Array.from({ length: v.released }, (_, i) => `<i class="${i < v.left ? "on" : ""}"></i>`).join("");
  return `<div class="row"><span class="k">invites</span><span class="pips" aria-label="${v.left} of ${v.released} left">${pips}</span><span class="dim">${v.left} of ${v.released} left</span></div>
    ${rows ? `<ul class="invites">${rows}</ul>` : ""}
    ${make}`;
}

export function page(l: Launch, total: number, view: View, sitekey: string, icon = "", birds: Bird[] = []): string {
  let body = "";
  let turnstile = false;
  let refresh = "";
  let wait = "";
  switch (view.kind) {
    case "open":
      turnstile = true;
      body = `
      <form method="post" action="/${esc(l.name)}/join">${widget(sitekey)}<button type="submit">count me in</button>${view.seal ? `<button class="quiet" type="submit" name="how" value="seal">count me in and add me when it opens</button>` : ""}</form>
      <p class="fine">you sign in with discord<br>we only see your account id and your email${view.seal ? "<br>add me when it opens locks your sign in to cygnet<br>she uses it once at your turn and drops it" : ""}</p>`;
      break;
    case "in": {
      const gate = new Gate(sitekey);
      turnstile = (view.left > 0 && !view.held) || (!!view.seal && !view.sealed) || (!!view.admitted && !view.sealed && !view.here);
      body = `
      <div class="place">
        <span class="k">${view.rank === null ? "youre in through a friend" : "your spot"}</span>
        <span class="rank" data-count="${view.rank ?? ""}">${view.rank === null ? "in" : `#${view.rank}`}</span>
      </div>
      ${view.admitted ? when(l, view, gate) : ""}
      ${view.held ? "" : invites(l, view, gate)}
      ${view.admitted ? "" : when(l, view, gate)}
      ${
        view.admitted
          ? ""
          : view.held
          ? `<p class="note warn">your invites are on hold while we take a quick look<br>${esc(view.held)}<br>your spot in line stays the same</p>`
          : view.rank === null
            ? `<p class="note ok">you get in with the friend who invited you</p>`
            : `<p class="note ok">youre on the list<br>invites go out from the front of the line</p>`
      }
      <div class="leave"><a class="quiet" href="/${esc(l.name)}/mine">download my data</a><form method="post" action="/${esc(l.name)}/leave"><button type="submit" class="quiet">leave the list and delete my data</button></form></div>`;
      break;
    }
    case "closed":
      body = `
      <p class="note">the list is closed for now<br>if someone on it invites you that still works</p>`;
      break;
    case "opened":
      body = `
      <p class="note ok">${esc(l.title ?? l.name)} is open<br>the way in now is an invite from someone already there</p>`;
      break;
    case "invited":
      turnstile = true;
      body = `
      <p class="note ok">someone invited you<br>this link is for one person and works for another ${span(view.expires - view.now)}</p>
      <form method="post" action="/i/${esc(view.code)}">${widget(sitekey)}<button type="submit">take the invite</button></form>
      <p class="fine">you sign in with discord<br>then we email you a link to make sure its you</p>`;
      break;
    case "server":
      turnstile = true;
      body = `
      <p class="note ok">${esc(view.from)} invited you<br>this link is for one person${view.expires > view.now ? ` and works for another ${span(view.expires - view.now)}` : ""}</p>
      <form method="post" action="/i/${esc(view.code)}">${widget(sitekey)}<button type="submit" name="how" value="add">take me in</button><button class="quiet" type="submit" name="how" value="invite">send me an invite instead</button></form>
      <p class="fine">you sign in with discord and we add you to the server<br>or we make an invite only you can use for 5 minutes<br>the server keeps who brought you in</p>`;
      break;
    case "sent":
      refresh = `<noscript><meta http-equiv="refresh" content="5"></noscript>`;
      wait = ` data-wait="/${esc(l.name)}/wait?check"`;
      body = `
      <p class="note">check your email<br>we sent a link to <b>${esc(view.to)}</b> to ${esc(view.what)}</p>
      <div class="row"><span class="k">link works</span><span>${span(view.expires - view.now)}</span></div>
      <div class="row"><span class="k">open it on</span><span>any device</span></div>
      <p class="fine"><span class="pulse"></span>this page carries on by itself once you click it<br>nothing there yet so check your spam folder too</p>`;
      break;
    case "confirm":
      body = `
      <form method="post" action="/v/${esc(view.token)}" class="auto"><button type="submit">thats me</button></form>
      <p class="fine">one sec</p>`;
      break;
    case "confirmed":
      body = `
      <p class="note ok">all set<br>go back to the tab where you started and it carries on from there</p>`;
      break;
    case "minted":
      body = `
      <p class="note ok">heres your invite<br>its for one person and works for ${span(view.expires - view.now)}</p>
      <div class="link"><code>${esc(view.link)}</code><button type="button" class="copy" data-copy="${esc(view.link)}" hidden>copy</button></div>
      <p class="note warn">this is the only time youll see it<br>copy it now and send it to the one person its for</p>
      <a class="again" href="/${esc(l.name)}">back to your spot</a>`;
      break;
    case "privacy":
      turnstile = !!view.forget;
      body =
        notice(view.controller, view.contact) +
        (view.forget
          ? `
      <form method="post" action="/privacy/forget">${widget(sitekey)}<button class="quiet" type="submit">forget me everywhere</button></form>
      <p class="fine">you sign in with discord so cygnet knows its you<br>she takes you off every list and wherever your id stood it becomes a keyed hash<br>who you brought in stays under that hash</p>`
          : "");
      break;
    case "forgotten":
      body = `
      <p class="note ok">done<br>cygnet has forgotten you everywhere<br>who you brought in stays under a name that isnt yours</p>`;
      break;
    case "list":
      body = list(l, view.rows);
      break;
    case "home":
      body = `
      <p class="soon"><span class="pulse"></span>nothing is open tonight</p>
      <p class="fine">the water is still and the swan keeps watch</p>`;
      break;
    case "error":
      body = `
      <p class="note err">${lines(view.why)}</p>
      <a class="again" href="/${esc(l.name)}">go back</a>`;
      break;
  }
  const scene = scenes[l.name] ?? (l.guild ? scenes[l.guild] : undefined);
  // The meadow's card carries no copy of its own: the name, the way in and
  // the fine print, and the picture says the rest.
  const kicker =
    scene === "meadow"
      ? ""
      : view.kind === "privacy" || view.kind === "forgotten" ? "cygnet lol" : view.kind === "list" ? "the list" : view.kind === "home" ? "by invitation" : l.server ? "an invite" : l.stage === "open" ? "open now" : "coming soon";
  const scripts = `<script type="module" src="/app.js"></script>${turnstile ? `<script src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer></script>` : ""}`;
  const mark = icon
    ? `<img class="icon" src="${esc(icon)}" alt="" width="56" height="56" decoding="async">`
    : `<span class="icon none" aria-hidden="true">${esc((l.server ? (l.title ?? l.name) : l.name).slice(0, 1))}</span>`;
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="robots" content="noindex, nofollow, noarchive, noai, noimageai">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="dark light">
<meta name="theme-color" content="#0c0f13" media="(prefers-color-scheme: dark)">
<meta name="theme-color" content="#f2efe8" media="(prefers-color-scheme: light)">
${refresh}
<title>${esc(l.title ?? l.name)}</title>
${
  // The meadow's unfurl is the picture and its mark alone: no line under it.
  scene === "meadow"
    ? `<meta property="og:title" content="wßc">`
    : `<meta name="description" content="${esc(l.line.replaceAll("\n", " "))}">
<meta property="og:title" content="${esc(l.title ?? l.name)}">
<meta property="og:description" content="${esc(l.line.replaceAll("\n", " "))}">`
}
<meta property="og:type" content="website">
<meta property="og:site_name" content="cygnet.lol">
<meta property="og:image" content="https://cygnet.lol/art/${scene === "meadow" ? "meadow-og.gif?v=1" : "og.gif?v=3"}">
<meta property="og:image:type" content="image/gif">
<meta property="og:image:width" content="800">
<meta property="og:image:height" content="420">
<meta property="og:image:alt" content="${scene === "meadow" ? "an alpine meadow in the wind under snowy peaks, drawn in characters, beside the name" : "an ASCII swan on the water at night, beside the name cygnet"}">
<meta name="twitter:card" content="summary_large_image">
<link rel="icon" href="/art/cygnet.png">
<link rel="preload" href="/fonts/cascadia-mono.woff2" as="font" type="font/woff2" crossorigin>${scene === "meadow" ? `
<link rel="preload" href="/fonts/unifraktur-maguntia.woff2" as="font" type="font/woff2" crossorigin>` : ""}
<link rel="stylesheet" href="/app.css">
<script src="/theme.js"></script>
</head>
<body${wait}${scene ? ` data-scene="${scene}"` : ""}${view.kind === "privacy" || view.kind === "list" ? ' class="doc"' : view.kind === "home" ? ' class="home"' : ""}>
${scene === "meadow" ? "" : `<canvas class="field" aria-hidden="true"></canvas>`}
<button type="button" class="theme" hidden aria-label="switch theme"></button>
<main>
  ${
    scene === "meadow"
      ? `<figure class="hero meadow" role="img" aria-label="an alpine meadow in the wind, mountains behind">
    <pre class="ascii" aria-hidden="true">${esc(meadowStill)}</pre>
    <canvas class="meadow" aria-hidden="true"></canvas>
  </figure>`
      : `<figure class="hero" role="img" aria-label="a swan on the water">
    <pre class="ascii" aria-hidden="true">${still(grown(view))}</pre>
    <canvas class="swan" aria-hidden="true" data-t="${grown(view)}"></canvas>
  </figure>`
  }
  <section class="card">
    <header>
      <span class="ring">${mark}</span>
      <span>${kicker ? `<span class="kicker">${kicker}</span>` : ""}<h1>${esc(l.title ?? l.name)}</h1></span>
    </header>
    ${
      view.kind === "privacy" || view.kind === "forgotten" || view.kind === "list" || l.server || scene === "meadow"
        ? ""
        : view.kind === "home"
          ? `<p class="line">${lines(l.line)}</p>`
        : `<p class="line">${lines(l.line)}</p>
    <p class="count"><b data-count="${total}">${total}</b> ${total === 1 ? "person" : "people"} on the list</p>`
    }
    ${body}
  </section>
  <footer class="privacy">
    <p class="by">${byline(birds)}<a class="plink" href="/privacy">privacy</a></p>${
      scene === "meadow"
        ? `
    <p class="credit">meadow after <a href="https://commons.wikimedia.org/wiki/File:Seiser_Alm_06.jpg" rel="noreferrer" target="_blank">a photo by h. zell</a>, <a href="https://creativecommons.org/licenses/by-sa/3.0/" rel="noreferrer" target="_blank">cc by-sa 3.0</a></p>`
        : ""
    }
  </footer>
</main>
${scripts}
</body>
</html>`;
}

// byline is the flock that keeps the site, each bird's picture and then
// who they are: cygnet, with whichever birds linked to her in the last
// day. Until she has sent her own picture, she wears the one shipped here.
export function byline(birds: Bird[]): string {
  if (!birds.some((b) => b.name === "cygnet")) birds = [{ name: "cygnet", v: "" }, ...birds];
  const img = (b: Bird) => `<img src="${b.v ? `/bird/${esc(b.name)}.png?v=${esc(b.v)}` : "/art/cygnet.png"}" alt="" width="14" height="14">`;
  const others = birds.filter((b) => b.name !== "cygnet").map((b) => esc(b.name));
  const with_ = others.length === 0 ? "" : others.length === 1 ? ` with ${others[0]}` : ` with ${others.slice(0, -1).join(" ")} and ${others.at(-1)}`;
  return `${birds.map(img).join("")}kept by cygnet${with_}`;
}

// notice is the full privacy notice: what the GDPR asks a notice to say
// (who, what, why and on what basis, with whom, for how long, your rights),
// in the page's voice.
function notice(controller: string, contact: string): string {
  const row = (k: string, v: string) => `<div class="term"><span class="k">${k}</span><p>${v}</p></div>`;
  return `<div class="notice">
    ${row("who", `<b>${esc(controller)}</b> decide what happens with this data<br>reach us at <b>${esc(contact)}</b>`)}
    ${row("what we keep", "your discord id and your place in line<br>who invited you and who you invited<br>the invites you made and when<br>a keyed hash of your email and of your ip and rough location<br>a tamper proof record of each step keyed to a hash of your id")}
    ${row("why", "to run the list and its invites because you asked to join<br>the hashes and the record to stop people signing up twice and to keep invites fair<br>that is our legitimate interest and we keep it as small as we can")}
    ${row("what we never keep", "your ip or email in plain form<br>your discord token which we drop right after reading your id and email<br>anything from the email we send you")}
    ${row("hashes", "a keyed hash cant be read back without our key but it is still personal data and we treat it like that")}
    ${row("shared with", "cloudflare hosts the site and the data and checks you are not a bot<br>discord signs you in under its own privacy policy<br>scaleway in france sends the link emails<br>cloudflare may process data in the us under the eu us data privacy framework and standard contractual clauses<br>nothing is sold or shared for ads")}
    ${row("how long", "ip and location hashes 30 days<br>email hashes until 30 days after launch<br>everything else until 12 months after launch<br>or until you leave the list whichever comes first")}
    ${row("when you leave", "your entry is deleted at once<br>where you invited someone your id is replaced by a keyed hash so the invite tree still adds up<br>the step record keeps that hash until the launch data is deleted")}
    ${row("cookies", "only ones that keep you signed in and in the middle of a step<br>your browser also remembers your theme and how grown the swan is<br>no analytics no tracking so there is nothing to consent to")}
    ${row("add me when it opens", "if you ask to be added when the server opens your discord sign in is kept locked to cygnets own key<br>this site cant open it again<br>cygnet opens it once at your turn to add you and then drops it<br>never mind on your page drops it right away")}
    ${row("links into a server", "a link someone made with cygnet in discord lets one person into their server<br>you sign in with discord so cygnet knows who you are and nothing else<br>if you let cygnet add you your discord token is used once to add you and then dropped<br>otherwise she makes a discord invite only you can use for 5 minutes<br>cygnet keeps your discord id with the link you came in by and when you joined and left so the server can see who brought whom<br>for as long as cygnet keeps that server or until you ask her to forget you below")}
    ${row("backing the birds", "if you back the birds at cygnet lol slash support you sign in with discord and we see your account id and nothing else<br>cygnet keeps your id what you picked the amount she asked for and the payment that paid it<br>a payment is public on its blockchain anyway and we never learn who holds the wallet it came from<br>these are payment records so we keep them for as long as the law asks and forget me everywhere doesnt remove them<br>the wallet it goes to belongs to the person who runs the birds")}
    ${row("who sees the list", "the server owner and cygnets admin can see the list after signing in with discord<br>they see discord ids your place who invited you and any hold<br>never your email or ip")}
    ${row("decisions", "nothing is decided about you by profiling<br>a second sign up from the same connection only holds invites until a person looks")}
    ${row("your rights", "see and download your data from your page<br>delete it by leaving the list or with forget me everywhere below<br>object to or ask to limit anything here or correct it by writing to us<br>complain to the data protection authority where you live")}
  </div>`;
}

// list is everyone on a launch's list as a tree: who came in line, and under
// each, whoever they brought in. Each is their Discord ID, linked to their
// profile so the owner can see who it is without names being kept here,
// with their invites, and a hold the owner can lift.
function list(l: Launch, rows: Row[]): string {
  const under = new Map<string | null, Row[]>();
  for (const r of rows) {
    const k = r.sponsor && rows.some((x) => x.user === r.sponsor) ? r.sponsor : r.sponsor ? "gone" : null;
    under.set(k, [...(under.get(k) ?? []), r]);
  }
  const line = (r: Row, depth: number): string => {
    const who = `<a href="https://discord.com/users/${esc(r.user)}" rel="noreferrer" target="_blank"><b>${esc(r.user)}</b></a>`;
    const what = r.held
      ? `<span class="warn">on hold</span><form method="post" action="/${esc(l.name)}/lift"><input type="hidden" name="user" value="${esc(r.user)}"><button class="quiet" type="submit">lift</button></form>`
      : `<span class="dim">${r.released ? `${r.released} invites` : "no invites yet"}</span>`;
    const kids = (under.get(r.user) ?? []).map((k) => line(k, depth + 1)).join("");
    return `<li style="--d:${depth}"><span class="mark">${depth ? "\u2514" : `#${r.place}`}</span>${who}${what}</li>${kids}`;
  };
  const top = (under.get(null) ?? []).map((r) => line(r, 0)).join("");
  const orphans = (under.get("gone") ?? []).map((r) => line(r, 1)).join("");
  return `<p class="note">${rows.length} on the list<br>only you and cygnets breakglass admin can see this</p>
    <ul class="tree">${top}${orphans ? `<li class="dim">invited by someone who left</li>${orphans}` : ""}</ul>`;
}
