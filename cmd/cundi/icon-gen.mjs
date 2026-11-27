// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com
//
// Regenerate the program icon and its showcase:
//   NODE_PATH=<dir with @resvg/resvg-js> node cmd/cundi/icon-gen.mjs
//   windres -i icon.rc -O coff -o icon_windows.syso   (in cmd/cundi)
//   powershell -ExecutionPolicy Bypass -File ./build.ps1
//
// Design: 镜即屏幕，莲心即播放。漆黑瓦片上是唐式准提镜——真言刻度环、
// 八瓣莲花——镜心化作一枚金盘，盘中镂出播放三角。按 IINA 式克制收敛：
// 漆底取播放器漆黑的三段色，辉光收至一息，亮轮缘改为一道金发丝，
// 金色落在播放器琥珀强调色一族。小尺寸逐级减细节：32px 去刻度环，
// 24px 去花瓣，16px 只留莲芒与播放盘。
// la 字轮不作 exe 图标，也不作任务栏/Alt-Tab 图标：它只落在窗口左上与空槽水印，
// 两处都由 mark.svg 直接绘制。gui/icon.png 是 48px 的镜徽，供 SetIcon 交给壳层。
// 2026-11-23 用户选定方案 A（漆面微光）为打包版本；方案 B（扁平平涂）落选留存，
// 产物与两版对照页 compare.html 一并留在 preview_icon 供日后参考。

import { readFileSync, writeFileSync, mkdirSync } from 'fs';
import { join, dirname } from 'path';
import { fileURLToPath } from 'url';
import { createRequire } from 'module';

const require = createRequire(import.meta.url);
let Resvg;
try {
  ({ Resvg } = require('@resvg/resvg-js'));
} catch {
  console.error('缺少 @resvg/resvg-js：先 npm i @resvg/resvg-js，再用 NODE_PATH 指向其 node_modules。');
  process.exit(1);
}

const here = dirname(fileURLToPath(import.meta.url));
const gui = join(here, '..', '..', 'internal', 'gui');
const outDir = join(here, 'build', 'preview_icon');
mkdirSync(outDir, { recursive: true });

const markSrc = readFileSync(join(gui, 'mark.svg'), 'utf8');
const VB = markSrc.match(/viewBox="([^"]+)"/)[1].split(' ').map(Number);
const PATHS = [...markSrc.matchAll(/<path[^>]*d="([^"]+)"[^>]*\/>/g)].map(m => m[1]);

const SIZES = [16, 24, 32, 48, 64, 128, 256];

// tier: 3 full (>=128) · 2 mid (48/64) · 1 compact (32) · 0 mini (16/24)
const tierOf = px => (px >= 128 ? 3 : px >= 48 ? 2 : px >= 32 ? 1 : 0);

const LONG_PETAL =
  'M 0 -34 C 15 -42 19 -58 15.5 -72 C 13 -81 7 -88 0 -92 ' +
  'C -7 -88 -13 -81 -15.5 -72 C -19 -58 -15 -42 0 -34 Z';
const SHORT_PETAL =
  'M 0 -34 C 13 -40 16 -52 13 -63 C 11 -70 6 -74 0 -77 ' +
  'C -6 -74 -11 -70 -13 -63 C -16 -52 -13 -40 0 -34 Z';

function iconSVG(px) {
  const t = tierOf(px);
  const tile = px <= 24 ? { x: 6, w: 244, r: 58 } : { x: 10, w: 236, r: 54 };
  const defs = `
  <linearGradient id="tile" x1="0" y1="0" x2="0" y2="1">
    <stop offset="0" stop-color="#221a10"/>
    <stop offset=".5" stop-color="#16110b"/>
    <stop offset="1" stop-color="#070503"/>
  </linearGradient>
  <linearGradient id="sheen" x1="0" y1="0" x2="0" y2="1">
    <stop offset="0" stop-color="#f6dc9a" stop-opacity=".06"/>
    <stop offset="1" stop-color="#f6dc9a" stop-opacity="0"/>
  </linearGradient>
  <radialGradient id="glow" cx=".5" cy=".5" r=".5">
    <stop offset="0" stop-color="#e8bd5f" stop-opacity=".10"/>
    <stop offset=".6" stop-color="#e8bd5f" stop-opacity=".04"/>
    <stop offset="1" stop-color="#e8bd5f" stop-opacity="0"/>
  </radialGradient>
  <linearGradient id="petal" gradientUnits="userSpaceOnUse" x1="0" y1="-34" x2="0" y2="-92">
    <stop offset="0" stop-color="#8a5f1e"/>
    <stop offset=".55" stop-color="#c89a4a"/>
    <stop offset="1" stop-color="#e8bd5f"/>
  </linearGradient>
  <linearGradient id="petalS" gradientUnits="userSpaceOnUse" x1="0" y1="-34" x2="0" y2="-77">
    <stop offset="0" stop-color="#7a5518"/>
    <stop offset=".6" stop-color="#b07e2c"/>
    <stop offset="1" stop-color="#d9ac55"/>
  </linearGradient>
  <radialGradient id="disc" cx=".38" cy=".3" r=".95">
    <stop offset="0" stop-color="#f6dc9a"/>
    <stop offset=".45" stop-color="#e8bd5f"/>
    <stop offset=".78" stop-color="#d6a343"/>
    <stop offset="1" stop-color="#a9762a"/>
  </radialGradient>
  <clipPath id="tileClip"><rect x="${tile.x}" y="${tile.x}" width="${tile.w}" height="${tile.w}" rx="${tile.r}"/></clipPath>`;

  let body = `
  <rect x="${tile.x}" y="${tile.x}" width="${tile.w}" height="${tile.w}" rx="${tile.r}" fill="url(#tile)"/>
  <g clip-path="url(#tileClip)">
    <circle cx="128" cy="128" r="122" fill="url(#glow)"/>`;
  if (t >= 1) {
    body += `\n    <rect x="${tile.x}" y="${tile.x}" width="${tile.w}" height="${tile.w * 0.52}" fill="url(#sheen)"/>`;
  }
  body += '\n  </g>';

  const g = (angle, inner) => `\n  <g transform="translate(128 128) rotate(${angle})">${inner}</g>`;

  if (t >= 2) {
    // 真言刻度环：36 齿（大）/ 24 齿（中），收浓为半透
    const n = t === 3 ? 36 : 24;
    const sw = t === 3 ? 2.6 : 4;
    for (let k = 0; k < n; k++) {
      body += g((360 / n) * k, `<line x1="0" y1="-104" x2="0" y2="-111" stroke="#c89a4a" stroke-opacity=".55" stroke-width="${sw}"/>`);
    }
    body += `\n  <circle cx="128" cy="128" r="99" fill="none" stroke="#c89a4a" stroke-width="${t === 3 ? 2 : 2.5}" opacity=".45"/>`;
  } else if (t === 1) {
    body += '\n  <circle cx="128" cy="128" r="102" fill="none" stroke="#c89a4a" stroke-width="4" opacity=".45"/>';
  }

  if (t >= 1) {
    // 八瓣莲花：四正瓣长、四隅瓣短；32px 加宽瓣形
    const widen = t === 1 ? ' scale(1.22 1)' : '';
    for (let k = 0; k < 8; k++) {
      const long = k % 2 === 0;
      const path = long ? LONG_PETAL : SHORT_PETAL;
      const fill = long ? 'url(#petal)' : 'url(#petalS)';
      const strokeW = t === 1 ? 2 : 1;
      let inner = `<path d="${path}" fill="${fill}" stroke="#7a5518" stroke-width="${strokeW}" stroke-opacity=".35"/>`;
      if (t === 3 && long) {
        inner += '<line x1="0" y1="-44" x2="0" y2="-79" stroke="#8a5f1e" stroke-width="1.6" opacity=".35"/>';
      }
      body += `\n  <g transform="translate(128 128) rotate(${k * 45})${widen}">${inner}</g>`;
    }
    if (t === 3) {
      for (let k = 0; k < 8; k++) {
        const a = ((22.5 + k * 45) * Math.PI) / 180;
        body += `\n  <circle cx="${(128 + 96 * Math.sin(a)).toFixed(2)}" cy="${(128 - 96 * Math.cos(a)).toFixed(2)}" r="2.1" fill="#e8bd5f" opacity=".45"/>`;
      }
    }
  }

  if (t === 0 && px === 16) {
    // 16px：四正莲芒 + 四隅短芒，环绕播放盘
    for (let k = 0; k < 8; k++) {
      const long = k % 2 === 0;
      body += g(k * 45, `<line x1="0" y1="${long ? -70 : -68}" x2="0" y2="${long ? -92 : -80}" stroke="${long ? '#d6a343' : '#a9762a'}" stroke-width="${long ? 11 : 9}" stroke-linecap="round"/>`);
    }
  }

  const disc = t === 3 ? 33 : t === 2 ? 34 : t === 1 ? 36 : px === 24 ? 44 : 58;
  const tri =
    t >= 2 ? { d: 'M -9 -15 L -9 15 L 18 0 Z', sw: 5, dx: 2 }
    : t === 1 ? { d: 'M -10 -16 L -10 16 L 19 0 Z', sw: 6, dx: 2 }
    : px === 24 ? { d: 'M -13 -19 L -13 19 L 24 0 Z', sw: 7, dx: 3 }
    : { d: 'M -19 -27 L -19 27 L 33 0 Z', sw: 10, dx: 4 };
  body += `
  <circle cx="128" cy="128" r="${disc}" fill="url(#disc)" stroke="#8a5f1e" stroke-width="${t >= 2 ? 1.5 : 2.5}" stroke-opacity=".7"/>
  <path d="${tri.d}" transform="translate(${128 + tri.dx} 128)" fill="#0d0b08" stroke="#0d0b08" stroke-width="${tri.sw}" stroke-linejoin="round"/>`;

  // 一道金发丝代替亮轮缘：与漆黑外观的内框同一笔
  body += `\n  <rect x="${tile.x + 1.25}" y="${tile.x + 1.25}" width="${tile.w - 2.5}" height="${tile.w - 2.5}" rx="${tile.r - 1.25}" fill="none" stroke="#e8bd5f" stroke-opacity=".16" stroke-width="2.5"/>`;

  return `<svg xmlns="http://www.w3.org/2000/svg" width="${px}" height="${px}" viewBox="0 0 256 256"><defs>${defs}\n</defs>${body}\n</svg>`;
}

// 方案 B · 扁平：与方案 A 同构同尺寸档，但去掉一切渐变/辉光/高光/发丝，
// 改为纯色平涂＋两档金（#e8bd5f 长瓣与盘 / #d6a343 短瓣），漆底单色 #16110b。
// 只改渲染修辞，不改轮廓与减细节节奏，便于与 A 逐档对照。
function flatSVG(px) {
  const t = tierOf(px);
  const tile = px <= 24 ? { x: 6, w: 244, r: 58 } : { x: 10, w: 236, r: 54 };
  let body = `\n  <rect x="${tile.x}" y="${tile.x}" width="${tile.w}" height="${tile.w}" rx="${tile.r}" fill="#16110b"/>`;
  const g = (angle, inner) => `\n  <g transform="translate(128 128) rotate(${angle})">${inner}</g>`;

  if (t >= 2) {
    const n = t === 3 ? 36 : 24;
    const sw = t === 3 ? 2.6 : 4;
    for (let k = 0; k < n; k++) {
      body += g((360 / n) * k, `<line x1="0" y1="-104" x2="0" y2="-111" stroke="#c89a4a" stroke-width="${sw}"/>`);
    }
    body += `\n  <circle cx="128" cy="128" r="99" fill="none" stroke="#8a5f1e" stroke-width="${t === 3 ? 2 : 2.5}"/>`;
  } else if (t === 1) {
    body += '\n  <circle cx="128" cy="128" r="102" fill="none" stroke="#8a5f1e" stroke-width="4"/>';
  }

  if (t >= 1) {
    const widen = t === 1 ? ' scale(1.22 1)' : '';
    for (let k = 0; k < 8; k++) {
      const long = k % 2 === 0;
      const path = long ? LONG_PETAL : SHORT_PETAL;
      const fill = long ? '#e8bd5f' : '#d6a343';
      let inner = `<path d="${path}" fill="${fill}"/>`;
      if (t === 3 && long) inner += '<line x1="0" y1="-44" x2="0" y2="-79" stroke="#d6a343" stroke-width="1.6"/>';
      body += `\n  <g transform="translate(128 128) rotate(${k * 45})${widen}">${inner}</g>`;
    }
    if (t === 3) {
      for (let k = 0; k < 8; k++) {
        const a = ((22.5 + k * 45) * Math.PI) / 180;
        body += `\n  <circle cx="${(128 + 96 * Math.sin(a)).toFixed(2)}" cy="${(128 - 96 * Math.cos(a)).toFixed(2)}" r="2.1" fill="#d6a343"/>`;
      }
    }
  }

  if (t === 0 && px === 16) {
    for (let k = 0; k < 8; k++) {
      const long = k % 2 === 0;
      body += g(k * 45, `<line x1="0" y1="${long ? -70 : -68}" x2="0" y2="${long ? -92 : -80}" stroke="${long ? '#e8bd5f' : '#d6a343'}" stroke-width="${long ? 11 : 9}" stroke-linecap="round"/>`);
    }
  }

  const disc = t === 3 ? 33 : t === 2 ? 34 : t === 1 ? 36 : px === 24 ? 44 : 58;
  const tri =
    t >= 2 ? { d: 'M -9 -15 L -9 15 L 18 0 Z', sw: 5, dx: 2 }
    : t === 1 ? { d: 'M -10 -16 L -10 16 L 19 0 Z', sw: 6, dx: 2 }
    : px === 24 ? { d: 'M -13 -19 L -13 19 L 24 0 Z', sw: 7, dx: 3 }
    : { d: 'M -19 -27 L -19 27 L 33 0 Z', sw: 10, dx: 4 };
  body += `
  <circle cx="128" cy="128" r="${disc}" fill="#e8bd5f"/>
  <path d="${tri.d}" transform="translate(${128 + tri.dx} 128)" fill="#16110b" stroke="#16110b" stroke-width="${tri.sw}" stroke-linejoin="round"/>`;
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${px}" height="${px}" viewBox="0 0 256 256">${body}\n</svg>`;
}

// 窗口左上的轻量落点：la 字轮，48px 方形画布上的透明金字。
function markSVG48() {
  const s = 48 / VB[3], w = VB[2] * s;
  const tx = (48 - w) / 2 - VB[0] * s, ty = -VB[1] * s;
  return `<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48" viewBox="0 0 48 48"><g fill="#D6A343" transform="translate(${tx.toFixed(3)},${ty.toFixed(3)}) scale(${s.toFixed(5)})">${PATHS.map(d => `<path fill-rule="evenodd" d="${d}"/>`).join('')}</g></svg>`;
}

// 空槽水印示意：字轮以外观自己的水印浓度落在漆面/纸面上。
function watermarkSVG(bed, ink, op) {
  const h = 150, s = h / VB[3], w = VB[2] * s;
  const tx = 128 - w / 2 - VB[0] * s, ty = 128 - h / 2 - VB[1] * s;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="128" height="128"><rect x="10" y="10" width="236" height="236" rx="54" fill="${bed}"/><g fill="${ink}" fill-opacity="${op}" transform="translate(${tx.toFixed(3)},${ty.toFixed(3)}) scale(${s.toFixed(5)})">${PATHS.map(d => `<path fill-rule="evenodd" d="${d}"/>`).join('')}</g></svg>`;
}

const renderPNG = (svg, px) => new Resvg(svg, { fitTo: { mode: 'width', value: px } }).render().asPng();

function buildICO(entries) {
  const head = Buffer.alloc(6);
  head.writeUInt16LE(0, 0); head.writeUInt16LE(1, 2); head.writeUInt16LE(entries.length, 4);
  const dir = Buffer.alloc(16 * entries.length);
  let off = 6 + dir.length;
  entries.forEach((e, i) => {
    const b = i * 16;
    dir.writeUInt8(e.px >= 256 ? 0 : e.px, b);
    dir.writeUInt8(e.px >= 256 ? 0 : e.px, b + 1);
    dir.writeUInt8(0, b + 2); dir.writeUInt8(0, b + 3);
    dir.writeUInt16LE(1, b + 4); dir.writeUInt16LE(32, b + 6);
    dir.writeUInt32LE(e.buf.length, b + 8);
    dir.writeUInt32LE(off, b + 12);
    off += e.buf.length;
  });
  return Buffer.concat([head, dir, ...entries.map(e => e.buf)]);
}

const pngs = {};
for (const px of SIZES) pngs[px] = renderPNG(iconSVG(px), px);
const hero512 = renderPNG(iconSVG(256), 512);
writeFileSync(join(here, 'cundi.ico'), buildICO(SIZES.map(px => ({ px, buf: pngs[px] }))));
for (const px of [16, 48, 256]) writeFileSync(join(outDir, `cur_${px}.png`), pngs[px]);
writeFileSync(join(outDir, 'hero_512.png'), hero512);
writeFileSync(join(outDir, 'cundi-icon.svg'), iconSVG(256));
writeFileSync(join(gui, 'icon.png'), renderPNG(iconSVG(48), 48));

const PNGS = Object.fromEntries([...SIZES, 512].map(px => [px, 'data:image/png;base64,' + (px === 512 ? hero512 : pngs[px]).toString('base64')]));
const markPNG = 'data:image/png;base64,' + renderPNG(markSVG48(), 48).toString('base64');
const heroSVG = iconSVG(256);
const wmDark = watermarkSVG('#070503', '#f2ead8', 0.08);
const wmPaper = watermarkSVG('#e6dcc6', '#2a1e10', 0.09);

const html = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>CundiPlayer · 程序图标</title>
<style>
:root{
  --bg:#0d0b08; --surface:#16110b; --hover:#221a10; --pressed:#2b2114;
  --text:#f2ead8; --muted:#a8977b; --accent:#e8bd5f; --accent-hi:#f6dc9a;
  --hair:rgba(232,189,95,.16); --stage:#070503;
}
*{box-sizing:border-box; margin:0; padding:0}
html{scroll-behavior:smooth}
body{
  background:var(--bg); color:var(--text);
  font:15px/1.7 "Segoe UI","Microsoft YaHei",system-ui,sans-serif;
}
::-webkit-scrollbar{width:10px; height:10px}
::-webkit-scrollbar-track{background:var(--stage)}
::-webkit-scrollbar-thumb{background:var(--hover); border-radius:6px; border:2px solid var(--stage)}
::-webkit-scrollbar-thumb:hover{background:var(--pressed)}
.wrap{max-width:1060px; margin:0 auto; padding:0 28px}
header{padding:64px 0 8px; display:flex; align-items:baseline; gap:14px; flex-wrap:wrap}
header .seal{width:22px; height:22px; align-self:center}
header h1{font-size:26px; font-weight:600; letter-spacing:.02em}
header p{color:var(--muted); font-size:13px}
.rule{height:1px; background:var(--hair); margin:22px 0 0}
section{padding:52px 0 8px}
h2{font-size:17px; font-weight:600; letter-spacing:.06em; color:var(--accent-hi); margin-bottom:6px}
.sub{color:var(--muted); font-size:13px; margin-bottom:26px; max-width:680px}
.hero{display:grid; grid-template-columns:minmax(280px,420px) 1fr; gap:40px; align-items:start}
@media (max-width:860px){.hero{grid-template-columns:1fr}}
.stagebox{
  border:1px solid var(--hair); border-radius:18px; padding:34px;
  display:flex; align-items:center; justify-content:center; min-height:380px;
  transition:background .35s ease;
}
.stagebox.room{background:linear-gradient(180deg,#16110b,#070503)}
.stagebox.paper{background:linear-gradient(180deg,#fbf5e8,#e6dcc6)}
.stagebox.cinema{background:linear-gradient(180deg,#161618,#000)}
.stagebox img{width:min(300px,70vw); height:auto; filter:drop-shadow(0 18px 40px rgba(0,0,0,.5))}
.stagebox.paper img{filter:drop-shadow(0 14px 30px rgba(42,30,16,.28))}
.panel{display:flex; flex-direction:column; gap:18px}
.lab{font-size:12px; letter-spacing:.14em; color:var(--muted); margin-bottom:8px}
.chips{display:flex; flex-wrap:wrap; gap:8px}
.chip{
  border:1px solid var(--hair); background:var(--surface); color:var(--text);
  border-radius:999px; padding:6px 14px; font-size:13px; cursor:pointer;
  transition:background .18s, border-color .18s, transform .18s;
}
.chip:hover{background:var(--hover); transform:translateY(-1px)}
.chip.on{border-color:var(--accent); background:var(--hover); color:var(--accent-hi)}
.row{display:flex; gap:10px; flex-wrap:wrap; align-items:center}
select{
  background:var(--surface); color:var(--text); border:1px solid var(--hair);
  border-radius:10px; padding:8px 12px; font-size:13px; cursor:pointer;
}
.btn{
  border:1px solid var(--hair); background:var(--surface); color:var(--text);
  border-radius:12px; padding:10px 18px; font-size:14px; cursor:pointer;
  transition:background .18s, transform .18s, border-color .18s;
}
.btn:hover{background:var(--hover); transform:translateY(-1px)}
.btn:active{background:var(--pressed); transform:translateY(0)}
.btn.gold{background:var(--accent); border-color:var(--accent); color:#201509; font-weight:600}
.btn.gold:hover{background:var(--accent-hi)}
.note{color:var(--muted); font-size:12.5px}
.cards{display:grid; grid-template-columns:repeat(3,1fr); gap:16px}
@media (max-width:860px){.cards{grid-template-columns:1fr}}
.card{border:1px solid var(--hair); background:var(--surface); border-radius:16px; padding:22px}
.card h3{font-size:15px; color:var(--accent-hi); margin-bottom:8px; font-weight:600}
.card p{font-size:13.5px; color:var(--muted)}
.card .big{font-size:30px; color:var(--accent); line-height:1; margin-bottom:12px; font-family:"KaiTi","STKaiti",serif}
.ladder{border:1px solid var(--hair); border-radius:16px; padding:26px 22px; display:flex; align-items:flex-end; gap:26px; flex-wrap:wrap; margin-bottom:14px}
.ladder.dark{background:linear-gradient(180deg,#161618,#0d0d0f)}
.ladder.light{background:linear-gradient(180deg,#fbf5e8,#f3ead8)}
.step{text-align:center}
.step img{display:block; margin:0 auto 8px}
.step span{font-size:11.5px; color:var(--muted)}
.ladder.light .step span{color:#6b5b43}
.shells{display:grid; grid-template-columns:1fr 1fr; gap:16px}
@media (max-width:860px){.shells{grid-template-columns:1fr}}
.shell{border:1px solid var(--hair); border-radius:14px; overflow:hidden}
.shell .bar{display:flex; align-items:center; gap:10px; padding:10px 14px; font-size:13px}
.shell .bar img{width:16px; height:16px}
.shell.exp-l .bar{background:#ffffff; color:#1c1c1e; border-bottom:1px solid rgba(0,0,0,.08)}
.shell.exp-d .bar{background:#161618; color:#f2f2f4; border-bottom:1px solid rgba(255,255,255,.08)}
.shell .body{padding:14px; font-size:12.5px}
.shell.exp-l .body{background:#f4f4f6; color:#6b6b70}
.shell.exp-d .body{background:#0d0d0f; color:#9a9aa3}
.shell.task .bar{background:#16110b; color:#f2ead8; gap:14px; padding:8px 14px}
.shell.task .bar img{width:24px; height:24px}
.shell.task .slot{width:24px; height:24px; border-radius:6px; background:rgba(232,189,95,.08)}
.shell.win .bar{background:#16110b; color:#f2ead8; border-bottom:1px solid rgba(232,189,95,.16)}
.shell.win .bar img{width:18px; height:18px}
.shell.win .body{background:#070503; color:#a8977b; padding:18px 14px}
.wmrow{display:flex; gap:16px; align-items:center; flex-wrap:wrap}
.wmrow .cell{border:1px solid var(--hair); border-radius:14px; overflow:hidden}
.wmrow svg{display:block}
.wmrow span{font-size:12.5px; color:var(--muted)}
pre{background:var(--stage); border:1px solid var(--hair); border-radius:12px; padding:16px 18px; overflow:auto; font-size:12.5px; line-height:1.9; color:var(--muted)}
pre code{color:var(--accent-hi); font-family:Consolas,monospace}
footer{padding:60px 0 46px; color:var(--muted); font-size:12.5px; text-align:center}
footer .mantra{font-family:"KaiTi","STKaiti",serif; font-size:14px; color:var(--accent); opacity:.8; margin-bottom:10px}
.reveal{opacity:0; transform:translateY(16px); transition:opacity .6s ease, transform .6s ease}
.reveal.in{opacity:1; transform:none}
#toast{
  position:fixed; left:50%; bottom:30px; transform:translate(-50%,20px);
  background:var(--hover); color:var(--accent-hi); border:1px solid var(--accent);
  border-radius:12px; padding:10px 20px; font-size:13.5px; opacity:0; pointer-events:none;
  transition:opacity .25s ease, transform .25s ease; z-index:9;
}
#toast.show{opacity:1; transform:translate(-50%,0)}
</style>
</head>
<body>
<div class="wrap">
<header>
  <img class="seal" src="${markPNG}" alt="">
  <h1>CundiPlayer · 程序图标</h1>
  <p>准提镜 · 播放之镜 —— 镜即屏幕，莲心即播放；漆面与发丝取播放器自己的克制</p>
</header>
<div class="rule"></div>

<section id="hero">
  <div class="hero">
    <div class="stagebox room" id="stagebox"><img src="${PNGS[512]}" alt="CundiPlayer 程序图标 512px"></div>
    <div class="panel">
      <div>
        <div class="lab">预览底色</div>
        <div class="chips" id="bgchips">
          <button class="chip on" data-bg="room">漆面房间</button>
          <button class="chip" data-bg="cinema">深色画布</button>
          <button class="chip" data-bg="paper">纸面</button>
        </div>
      </div>
      <div>
        <div class="lab">导出</div>
        <div class="row">
          <select id="pngsize" title="PNG 尺寸">
            ${[16, 24, 32, 48, 64, 128, 256, 512].map(p => `<option value="${p}"${p === 256 ? ' selected' : ''}>${p} px</option>`).join('')}
          </select>
          <button class="btn gold" id="dlIco">下载 ICO</button>
          <button class="btn" id="dlSvg">下载 SVG</button>
          <button class="btn" id="dlPng">下载 PNG</button>
          <button class="btn" id="cpSvg">复制 SVG</button>
        </div>
      </div>
      <p class="note">ICO 内含 16 / 24 / 32 / 48 / 64 / 128 / 256 七档，每档独立绘制：32px 去刻度环、24px 去花瓣、16px 只留莲芒与播放盘。SVG 为 256 档矢量源；PNG 按所选尺寸导出。</p>
      <p class="note">克制是这版的修辞：辉光收至一息、亮轮缘改为一道 16% 金发丝、漆底与金色落回播放器漆黑与琥珀强调色一族——久看不累，也不喧宾夺主。</p>
      <p class="note">2026-11-23 经与扁平候选逐档对照后选定本方案为打包版本；两版对照见 compare.html。</p>
    </div>
  </div>
</section>

<section class="reveal">
  <h2>设计语义</h2>
  <p class="sub">三处对应，让图标既属于准提，也属于播放器；一处收敛，让它属于这套界面。</p>
  <div class="cards">
    <div class="card"><div class="big">镜</div><h3>镜即屏幕</h3><p>准提镜本为观照之镜；圆镜化作画面之屏。漆底取漆黑外观的三段色 #221a10 → #16110b → #070503，深色任务栏上它是一块温黑的漆，浅色桌面上也不刺眼。</p></div>
    <div class="card"><div class="big">莲</div><h3>莲心即播放</h3><p>镜心是一枚金盘镂出播放三角——远看是镜，近看是播放器。金色沿用播放器琥珀强调色一族（#D6A343 / #E8BD5F），16px 下莲瓣退为八道莲芒，播放盘依旧一眼可辨。</p></div>
    <div class="card"><div class="big">咒</div><h3>刻度即真言</h3><p>外环三十六齿刻度承唐镜真言环之意，四正长瓣、四隅短瓣的八瓣莲花与旧图标同构。刻度与瓣脉收为半透，只在大尺寸里低声存在，小尺寸逐级退场。</p></div>
  </div>
</section>

<section class="reveal">
  <h2>尺寸梯 · 明暗双底</h2>
  <p class="sub">每一档都是独立绘制而非缩放。透明瓦片外缘在浅色桌面同样成立。</p>
  <div class="ladder dark" id="ladDark"></div>
  <div class="ladder light" id="ladLight"></div>
</section>

<section class="reveal">
  <h2>落在壳里</h2>
  <p class="sub">资源管理器读取 ICO 的 16/32/48 档，任务栏读取 24 档；以下为真实像素摆放。</p>
  <div class="shells">
    <div class="shell exp-l"><div class="bar"><img src="${PNGS[16]}" alt="">Cundi.exe</div><div class="body">应用程序 · 26.0 MB · 修改于今日</div></div>
    <div class="shell exp-d"><div class="bar"><img src="${PNGS[16]}" alt="">Cundi.exe</div><div class="body">应用程序 · 26.0 MB · 修改于今日</div></div>
    <div class="shell task"><div class="bar"><img src="${PNGS[24]}" alt=""><div class="slot"></div><div class="slot"></div><div class="slot"></div><span style="margin-left:auto; font-size:12px">14:23</span></div></div>
    <div class="shell win"><div class="bar"><img src="${markPNG}" alt="">CundiPlayer</div><div class="body">窗口左上是另一枚落点：la 字轮透明金字；任务栏与 Alt-Tab 用这面镜。</div></div>
  </div>
</section>

<section class="reveal">
  <h2>字轮的归处 · 窗口与水印</h2>
  <p class="sub">la 字轮只落在窗口左上徽记与空槽水印：水印以外观自己的浓度（漆面 8%、纸面 9%）落在槽底，是家具不是贴纸。exe 图标永远是上面那面镜。</p>
  <div class="wmrow">
    <div class="cell">${wmDark}</div><span>漆黑 · 空槽水印</span>
    <div class="cell">${wmPaper}</div><span>纸面 · 空槽水印</span>
    <div class="cell" style="background:#16110b; padding:14px; display:flex; align-items:center; gap:10px"><img src="${markPNG}" width="28" height="28" alt=""><span style="color:#f2ead8; font-size:13px">CundiPlayer</span></div><span>窗口左上徽记</span>
  </div>
</section>

<section class="reveal">
  <h2>重新生成</h2>
  <p class="sub">字形单一来源：internal/gui/mark.svg（窗口左上与水印）；本脚本一并产出 icon.png（48px 镜徽，交壳层作任务栏/Alt-Tab 图标）。</p>
  <pre><code>NODE_PATH=&lt;resvg 目录&gt; node cmd/cundi/icon-gen.mjs
windres -i icon.rc -O coff -o icon_windows.syso
powershell -ExecutionPolicy Bypass -File ./build.ps1</code></pre>
</section>

<footer>
  <div class="mantra">南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。</div>
  CundiPlayer · icon-gen.mjs 生成 · 准提镜承 eae35c3 原设计，按 IINA 式克制收敛
</footer>
</div>
<div id="toast"></div>

<script>
const PNGS = ${JSON.stringify(PNGS)};
const SVG_SRC = ${JSON.stringify(heroSVG)};
const $ = id => document.getElementById(id);
const toast = msg => {
  const t = $('toast'); t.textContent = msg; t.classList.add('show');
  clearTimeout(t._h); t._h = setTimeout(() => t.classList.remove('show'), 1800);
};
const save = (blob, name) => {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob); a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 4000);
};
document.querySelectorAll('#bgchips .chip').forEach(b => {
  b.onclick = () => {
    document.querySelectorAll('#bgchips .chip').forEach(c => c.classList.remove('on'));
    b.classList.add('on');
    $('stagebox').className = 'stagebox ' + b.dataset.bg;
  };
});
[16, 24, 32, 48, 64, 128, 256].forEach(px => {
  for (const id of ['ladDark', 'ladLight']) {
    const d = document.createElement('div');
    d.className = 'step';
    const show = Math.min(px, 96);
    d.innerHTML = '<img src="' + PNGS[px] + '" width="' + show + '" height="' + show + '" alt="' + px + 'px"><span>' + px + ' px</span>';
    $(id).appendChild(d);
  }
});
function b64bytes(u) { const b = atob(u.split(',')[1]); const a = new Uint8Array(b.length); for (let i = 0; i < b.length; i++) a[i] = b.charCodeAt(i); return a; }
function buildICO() {
  const sizes = [16, 24, 32, 48, 64, 128, 256];
  const imgs = sizes.map(s => b64bytes(PNGS[s]));
  const total = 6 + 16 * sizes.length + imgs.reduce((n, a) => n + a.length, 0);
  const buf = new Uint8Array(total); const dv = new DataView(buf.buffer);
  dv.setUint16(0, 0, true); dv.setUint16(2, 1, true); dv.setUint16(4, sizes.length, true);
  let off = 6 + 16 * sizes.length;
  sizes.forEach((s, i) => {
    const b = 6 + 16 * i;
    buf[b] = s >= 256 ? 0 : s; buf[b + 1] = s >= 256 ? 0 : s;
    dv.setUint16(b + 4, 1, true); dv.setUint16(b + 6, 32, true);
    dv.setUint32(b + 8, imgs[i].length, true); dv.setUint32(b + 12, off, true);
    buf.set(imgs[i], off); off += imgs[i].length;
  });
  return buf;
}
$('dlIco').onclick = () => { save(new Blob([buildICO()], { type: 'image/x-icon' }), 'cundi.ico'); toast('已导出 cundi.ico（七档尺寸）'); };
$('dlSvg').onclick = () => { save(new Blob([SVG_SRC], { type: 'image/svg+xml' }), 'cundi-icon.svg'); toast('已导出 256 档 SVG 矢量源'); };
$('cpSvg').onclick = async () => {
  try { await navigator.clipboard.writeText(SVG_SRC); toast('SVG 已复制到剪贴板'); }
  catch (e) { toast('剪贴板不可用：请用下载 SVG'); }
};
$('dlPng').onclick = () => {
  const px = +$('pngsize').value;
  save(new Blob([b64bytes(PNGS[px])], { type: 'image/png' }), 'cundi-icon-' + px + '.png');
  toast('已导出 ' + px + 'px PNG');
};
const io = new IntersectionObserver(es => es.forEach(e => {
  if (e.isIntersecting) { e.target.classList.add('in'); io.unobserve(e.target); }
}), { threshold: 0.12 });
document.querySelectorAll('.reveal').forEach(el => io.observe(el));
</script>
</body>
</html>
`;
writeFileSync(join(outDir, 'index.html'), html);

// ---- 方案 B（扁平）产出：不触碰已打包的 cundi.ico / gui/icon.png / index.html ----
const flatPngs = {};
for (const px of SIZES) flatPngs[px] = renderPNG(flatSVG(px), px);
const flatHero512 = renderPNG(flatSVG(256), 512);
writeFileSync(join(outDir, 'cundi-flat.ico'), buildICO(SIZES.map(px => ({ px, buf: flatPngs[px] }))));
for (const px of [16, 48, 256]) writeFileSync(join(outDir, `flat_${px}.png`), flatPngs[px]);
writeFileSync(join(outDir, 'flat_hero_512.png'), flatHero512);
writeFileSync(join(outDir, 'cundi-flat.svg'), flatSVG(256));
const BPNGS = Object.fromEntries([...SIZES, 512].map(px => [px, 'data:image/png;base64,' + (px === 512 ? flatHero512 : flatPngs[px]).toString('base64')]));
const BSVG = flatSVG(256);

const compareHtml = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>CundiPlayer · 程序图标两版对比</title>
<style>
:root{
  --bg:#0d0b08; --surface:#16110b; --hover:#221a10; --pressed:#2b2114;
  --text:#f2ead8; --muted:#a8977b; --accent:#e8bd5f; --accent-hi:#f6dc9a;
  --hair:rgba(232,189,95,.16); --stage:#070503; --ok:#7fb069; --warn:#d9a441;
  --head-h:56px;
}
*{box-sizing:border-box; margin:0; padding:0}
html{scroll-behavior:smooth}
body{background:var(--bg); color:var(--text); font:15px/1.7 "Segoe UI","Microsoft YaHei",system-ui,sans-serif}
::-webkit-scrollbar{width:10px; height:10px}
::-webkit-scrollbar-track{background:var(--stage)}
::-webkit-scrollbar-thumb{background:var(--hover); border-radius:6px; border:2px solid var(--stage)}
::-webkit-scrollbar-thumb:hover{background:var(--pressed)}
.wrap{max-width:1120px; margin:0 auto; padding:0 28px}
header.top{
  position:fixed; inset:0 0 auto 0; height:var(--head-h); z-index:20;
  background:rgba(13,11,8,.92); backdrop-filter:blur(8px);
  border-bottom:1px solid var(--hair);
}
header.top .in{max-width:1120px; margin:0 auto; padding:0 28px; height:100%; display:flex; align-items:center; gap:18px}
header.top img{width:22px; height:22px}
header.top .t{font-size:15px; font-weight:600; letter-spacing:.02em; white-space:nowrap}
header.top nav{display:flex; gap:4px; margin-left:auto; flex-wrap:wrap}
header.top nav a{
  color:var(--muted); text-decoration:none; font-size:13px; padding:6px 12px; border-radius:999px;
  transition:color .18s, background .18s;
}
header.top nav a:hover{color:var(--text); background:var(--hover)}
header.top nav a.on{color:var(--accent-hi); background:var(--hover)}
main{padding-top:var(--head-h)}
section{padding:56px 0 8px; scroll-margin-top:calc(var(--head-h) + 20px)}
.lede{padding:44px 0 0}
.lede h1{font-size:26px; font-weight:600; letter-spacing:.02em; margin-bottom:8px}
.lede p{color:var(--muted); font-size:13.5px; max-width:760px}
.lede .flag{
  display:inline-flex; align-items:center; gap:8px; margin-top:14px;
  border:1px solid var(--warn); color:var(--warn); border-radius:999px; padding:5px 14px; font-size:12.5px;
}
.lede .flag i{width:7px; height:7px; border-radius:50%; background:var(--warn); display:inline-block}
.lede .flag.ok{border-color:var(--ok); color:var(--ok)}
.lede .flag.ok i{background:var(--ok)}
h2{font-size:17px; font-weight:600; letter-spacing:.06em; color:var(--accent-hi); margin-bottom:6px}
.sub{color:var(--muted); font-size:13px; margin-bottom:24px; max-width:760px}
.ctrl{display:flex; gap:22px; flex-wrap:wrap; align-items:flex-end; margin-bottom:22px}
.ctrl .lab{font-size:12px; letter-spacing:.14em; color:var(--muted); margin-bottom:8px}
.chips{display:flex; flex-wrap:wrap; gap:8px}
.chip{
  border:1px solid var(--hair); background:var(--surface); color:var(--text);
  border-radius:999px; padding:6px 14px; font-size:13px; cursor:pointer;
  transition:background .18s, border-color .18s, transform .18s;
}
.chip:hover{background:var(--hover); transform:translateY(-1px)}
.chip.on{border-color:var(--accent); background:var(--hover); color:var(--accent-hi)}
.duo{display:grid; grid-template-columns:1fr 1fr; gap:20px}
@media (max-width:860px){.duo{grid-template-columns:1fr}}
body[data-view="a"] .vb{display:none}
body[data-view="b"] .va{display:none}
body[data-view="a"] .duo, body[data-view="b"] .duo{grid-template-columns:1fr}
.stagebox{
  border:1px solid var(--hair); border-radius:18px; padding:30px;
  display:flex; flex-direction:column; align-items:center; justify-content:center; gap:16px; min-height:360px;
  transition:background .35s ease;
}
.stagebox .tag{font-size:12.5px; letter-spacing:.1em; color:var(--muted)}
.stagebox .tag b{color:var(--accent-hi); font-weight:600}
.stagebox.room{background:linear-gradient(180deg,#16110b,#070503)}
.stagebox.paper{background:linear-gradient(180deg,#fbf5e8,#e6dcc6)}
.stagebox.paper .tag{color:#6b5b43}
.stagebox.paper .tag b{color:#8a5f1e}
.stagebox.cinema{background:linear-gradient(180deg,#161618,#000)}
.stagebox img{width:min(260px,60vw); height:auto; filter:drop-shadow(0 16px 36px rgba(0,0,0,.5))}
.stagebox.paper img{filter:drop-shadow(0 12px 26px rgba(42,30,16,.28))}
.ladder{border:1px solid var(--hair); border-radius:16px; padding:24px 20px; margin-bottom:14px; overflow-x:auto}
.ladder.dark{background:linear-gradient(180deg,#161618,#0d0d0f)}
.ladder.light{background:linear-gradient(180deg,#fbf5e8,#f3ead8)}
.ladder .grid{display:flex; gap:22px; align-items:flex-end; min-width:640px}
.col{text-align:center; flex:0 0 auto}
.col .pair{display:flex; flex-direction:column; align-items:center; gap:8px; margin-bottom:8px}
.col img{display:block}
.col span{font-size:11.5px; color:var(--muted)}
.ladder.light .col span{color:#6b5b43}
.col .ka{font-size:10px; color:var(--muted); letter-spacing:.08em}
.ladder.light .col .ka{color:#8a7a5f}
.shells{display:grid; grid-template-columns:1fr 1fr; gap:16px}
@media (max-width:860px){.shells{grid-template-columns:1fr}}
.shell{border:1px solid var(--hair); border-radius:14px; overflow:hidden}
.shell .cap{font-size:11.5px; letter-spacing:.1em; color:var(--muted); padding:8px 14px; background:var(--surface); border-bottom:1px solid var(--hair)}
.shell .bar{display:flex; align-items:center; gap:10px; padding:10px 14px; font-size:13px}
.shell .bar img{width:16px; height:16px}
.shell.exp-l .bar{background:#ffffff; color:#1c1c1e; border-bottom:1px solid rgba(0,0,0,.08)}
.shell.exp-d .bar{background:#161618; color:#f2f2f4; border-bottom:1px solid rgba(255,255,255,.08)}
.shell .body{padding:12px 14px; font-size:12.5px}
.shell.exp-l .body{background:#f4f4f6; color:#6b6b70}
.shell.exp-d .body{background:#0d0d0f; color:#9a9aa3}
.shell.task .bar{background:#16110b; color:#f2ead8; gap:14px; padding:8px 14px}
.shell.task .bar img{width:24px; height:24px}
.shell.task .slot{width:24px; height:24px; border-radius:6px; background:rgba(232,189,95,.08)}
.shell.task-l .bar{background:#f3f3f5; color:#1c1c1e; gap:14px; padding:8px 14px}
.shell.task-l .bar img{width:24px; height:24px}
.shell.task-l .slot{width:24px; height:24px; border-radius:6px; background:rgba(0,0,0,.06)}
.shell.alt .bar{background:#202024; color:#f2f2f4; gap:12px; padding:12px 14px}
.shell.alt .bar img{width:40px; height:40px; border-radius:8px}
.shell.alt .bar .nm{font-size:12px; color:#9a9aa3}
.cards{display:grid; grid-template-columns:repeat(3,1fr); gap:16px}
@media (max-width:860px){.cards{grid-template-columns:1fr}}
.card{border:1px solid var(--hair); background:var(--surface); border-radius:16px; padding:22px}
.card h3{font-size:15px; color:var(--accent-hi); margin-bottom:8px; font-weight:600}
.card p{font-size:13.5px; color:var(--muted)}
.card .ab{display:flex; gap:10px; align-items:center; margin-bottom:12px}
.card .ab img{width:44px; height:44px; border-radius:10px}
.card .ab .ar{color:var(--muted); font-size:16px}
.exports{display:grid; grid-template-columns:1fr 1fr; gap:16px}
@media (max-width:860px){.exports{grid-template-columns:1fr}}
.exp{border:1px solid var(--hair); background:var(--surface); border-radius:16px; padding:22px}
.exp h3{font-size:15px; color:var(--accent-hi); margin-bottom:4px; font-weight:600}
.exp .d{font-size:12.5px; color:var(--muted); margin-bottom:16px}
.row{display:flex; gap:10px; flex-wrap:wrap; align-items:center}
select{background:var(--stage); color:var(--text); border:1px solid var(--hair); border-radius:10px; padding:8px 12px; font-size:13px; cursor:pointer}
.btn{
  border:1px solid var(--hair); background:var(--stage); color:var(--text);
  border-radius:12px; padding:9px 16px; font-size:13.5px; cursor:pointer;
  transition:background .18s, transform .18s, border-color .18s;
}
.btn:hover{background:var(--hover); transform:translateY(-1px)}
.btn:active{background:var(--pressed); transform:translateY(0)}
.btn.gold{background:var(--accent); border-color:var(--accent); color:#201509; font-weight:600}
.btn.gold:hover{background:var(--accent-hi)}
.note{color:var(--muted); font-size:12.5px; margin-top:14px}
footer{padding:60px 0 46px; color:var(--muted); font-size:12.5px; text-align:center}
footer .mantra{font-family:"KaiTi","STKaiti",serif; font-size:14px; color:var(--accent); opacity:.8; margin-bottom:10px}
.reveal{opacity:0; transform:translateY(16px); transition:opacity .6s ease, transform .6s ease}
.reveal.in{opacity:1; transform:none}
#toast{
  position:fixed; left:50%; bottom:30px; transform:translate(-50%,20px);
  background:var(--hover); color:var(--accent-hi); border:1px solid var(--accent);
  border-radius:12px; padding:10px 20px; font-size:13.5px; opacity:0; pointer-events:none;
  transition:opacity .25s ease, transform .25s ease; z-index:30;
}
#toast.show{opacity:1; transform:translate(-50%,0)}
</style>
</head>
<body data-view="both">
<header class="top"><div class="in">
  <img src="${markPNG}" alt="">
  <span class="t">CundiPlayer · 图标两版对比</span>
  <nav id="nav">
    <a href="#cmp" class="on">并排</a><a href="#lad">尺寸梯</a><a href="#shell">壳层</a><a href="#diff">差异</a><a href="#exp">导出</a>
  </nav>
</div></header>
<main><div class="wrap">
<div class="lede">
  <h1>漆面微光 与 扁平平涂</h1>
  <p>同一面准提镜、同一套尺寸档与减细节节奏，两种渲染修辞：方案 A 保留漆底三段渐变、一息辉光与一道金发丝；方案 B 全部改为纯色平涂、两档金、无辉光无发丝。下面逐档、逐壳层对照留存备查。</p>
  <span class="flag ok"><i></i>已选定方案 A（漆面微光）为打包版本；方案 B 落选留存，未打包。</span>
</div>

<section id="cmp">
  <h2>并排预览</h2>
  <p class="sub">切换底色与视图，两版始终同底同尺寸，便于直接比较。</p>
  <div class="ctrl">
    <div><div class="lab">预览底色</div><div class="chips" id="bgchips">
      <button class="chip on" data-bg="room">漆面房间</button>
      <button class="chip" data-bg="cinema">深色画布</button>
      <button class="chip" data-bg="paper">纸面</button>
    </div></div>
    <div><div class="lab">视图</div><div class="chips" id="viewchips">
      <button class="chip on" data-view="both">并排</button>
      <button class="chip" data-view="a">只看 A</button>
      <button class="chip" data-view="b">只看 B</button>
    </div></div>
  </div>
  <div class="duo">
    <div class="stagebox room va" data-stage><img src="${PNGS[512]}" alt="方案 A 512px"><span class="tag"><b>方案 A</b> · 漆面微光（选定 · 现行）</span></div>
    <div class="stagebox room vb" data-stage><img src="${BPNGS[512]}" alt="方案 B 512px"><span class="tag"><b>方案 B</b> · 扁平平涂（落选留存）</span></div>
  </div>
</section>

<section id="lad" class="reveal">
  <h2>尺寸梯 · 明暗双底</h2>
  <p class="sub">每档独立绘制。上排方案 A、下排方案 B，同尺寸上下对齐；16 / 24 / 32 档两版共用同一减细节节奏。</p>
  <div class="ladder dark"><div class="grid" id="ladDark"></div></div>
  <div class="ladder light"><div class="grid" id="ladLight"></div></div>
</section>

<section id="shell" class="reveal">
  <h2>落在壳里</h2>
  <p class="sub">资源管理器读 16/32/48 档、任务栏读 24 档、Alt-Tab 读 48 档。每格左 A 右 B，真实像素摆放。</p>
  <div class="shells">
    <div class="shell exp-l"><div class="cap">资源管理器 · 浅色</div>
      <div class="bar"><img class="va" src="${PNGS[16]}" alt=""><img class="vb" src="${BPNGS[16]}" alt="">Cundi.exe</div>
      <div class="body">应用程序 · 26.0 MB · 修改于今日</div></div>
    <div class="shell exp-d"><div class="cap">资源管理器 · 深色</div>
      <div class="bar"><img class="va" src="${PNGS[16]}" alt=""><img class="vb" src="${BPNGS[16]}" alt="">Cundi.exe</div>
      <div class="body">应用程序 · 26.0 MB · 修改于今日</div></div>
    <div class="shell task"><div class="cap">任务栏 · 深色</div>
      <div class="bar"><img class="va" src="${PNGS[24]}" alt=""><img class="vb" src="${BPNGS[24]}" alt=""><div class="slot"></div><div class="slot"></div><span style="margin-left:auto; font-size:12px">15:56</span></div></div>
    <div class="shell task-l"><div class="cap">任务栏 · 浅色</div>
      <div class="bar"><img class="va" src="${PNGS[24]}" alt=""><img class="vb" src="${BPNGS[24]}" alt=""><div class="slot"></div><div class="slot"></div><span style="margin-left:auto; font-size:12px">15:56</span></div></div>
    <div class="shell alt" style="grid-column:1/-1"><div class="cap">Alt-Tab · 深色</div>
      <div class="bar"><img class="va" src="${PNGS[48]}" alt=""><img class="vb" src="${BPNGS[48]}" alt=""><span class="nm">CundiPlayer — 左 A 右 B</span></div></div>
  </div>
</section>

<section id="diff" class="reveal">
  <h2>差异在哪</h2>
  <p class="sub">轮廓、八瓣、刻度环与播放盘完全同构；变的只是渲染修辞。</p>
  <div class="cards">
    <div class="card"><div class="ab"><img class="va" src="${PNGS[128]}" alt=""><span class="ar">→</span><img class="vb" src="${BPNGS[128]}" alt=""></div><h3>漆底</h3><p>A 用 #221a10 → #16110b → #070503 三段渐变模拟漆面纵深；B 单色 #16110b 平涂，边缘更利落，浅色桌面上对比更硬。</p></div>
    <div class="card"><div class="ab"><img class="va" src="${PNGS[128]}" alt=""><span class="ar">→</span><img class="vb" src="${BPNGS[128]}" alt=""></div><h3>辉光与发丝</h3><p>A 保留一息中心辉光、顶部高光与 16% 金发丝内框；B 全部去除，只留图形本身，更接近主流扁平图标语言。</p></div>
    <div class="card"><div class="ab"><img class="va" src="${PNGS[128]}" alt=""><span class="ar">→</span><img class="vb" src="${BPNGS[128]}" alt=""></div><h3>瓣与盘</h3><p>A 花瓣与金盘用渐变做出金属体积；B 改两档纯色金（长瓣/盘 #e8bd5f、短瓣 #d6a343），播放三角镂成漆底同色，远看更整、近看更简。</p></div>
  </div>
</section>

<section id="exp" class="reveal">
  <h2>导出</h2>
  <p class="sub">两版各自独立导出，互不覆盖。ICO 均含 16 / 24 / 32 / 48 / 64 / 128 / 256 七档。</p>
  <div class="exports">
    <div class="exp va"><h3>方案 A · 漆面微光</h3><div class="d">选定 · 现行打包版本。</div>
      <div class="row">
        <select id="sizeA">${[16, 24, 32, 48, 64, 128, 256, 512].map(p => `<option value="${p}"${p === 256 ? ' selected' : ''}>${p} px</option>`).join('')}</select>
        <button class="btn gold" data-ico="a">下载 ICO</button>
        <button class="btn" data-svg="a">下载 SVG</button>
        <button class="btn" data-png="a">下载 PNG</button>
        <button class="btn" data-cp="a">复制 SVG</button>
      </div></div>
    <div class="exp vb"><h3>方案 B · 扁平平涂</h3><div class="d">落选候选 · 留存未打包。</div>
      <div class="row">
        <select id="sizeB">${[16, 24, 32, 48, 64, 128, 256, 512].map(p => `<option value="${p}"${p === 256 ? ' selected' : ''}>${p} px</option>`).join('')}</select>
        <button class="btn gold" data-ico="b">下载 ICO</button>
        <button class="btn" data-svg="b">下载 SVG</button>
        <button class="btn" data-png="b">下载 PNG</button>
        <button class="btn" data-cp="b">复制 SVG</button>
      </div></div>
  </div>
  <p class="note">2026-11-23 已选定方案 A：cundi.ico 与 gui/icon.png 即为 A，exe 无需替换或重编。方案 B 产物留存于 preview_icon（cundi-flat.ico / cundi-flat.svg / flat_*.png）供日后参考。</p>
</section>

<footer>
  <div class="mantra">南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。</div>
  CundiPlayer · icon-gen.mjs 生成 · 准提镜承 eae35c3 原设计
</footer>
</div></main>
<div id="toast"></div>
<script>
const APNGS = ${JSON.stringify(PNGS)};
const BPNGS = ${JSON.stringify(BPNGS)};
const ASVG = ${JSON.stringify(heroSVG)};
const BSVG = ${JSON.stringify(BSVG)};
const $ = id => document.getElementById(id);
const toast = m => { const t = $('toast'); t.textContent = m; t.classList.add('show'); clearTimeout(t._h); t._h = setTimeout(() => t.classList.remove('show'), 1800); };
const save = (blob, name) => { const a = document.createElement('a'); a.href = URL.createObjectURL(blob); a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 4000); };
function b64bytes(u) { const b = atob(u.split(',')[1]); const a = new Uint8Array(b.length); for (let i = 0; i < b.length; i++) a[i] = b.charCodeAt(i); return a; }
function buildICO(map) {
  const sizes = [16, 24, 32, 48, 64, 128, 256];
  const imgs = sizes.map(s => b64bytes(map[s]));
  const buf = new Uint8Array(6 + 16 * sizes.length + imgs.reduce((n, a) => n + a.length, 0));
  const dv = new DataView(buf.buffer);
  dv.setUint16(0, 0, true); dv.setUint16(2, 1, true); dv.setUint16(4, sizes.length, true);
  let off = 6 + 16 * sizes.length;
  sizes.forEach((s, i) => { const b = 6 + 16 * i;
    buf[b] = s >= 256 ? 0 : s; buf[b + 1] = s >= 256 ? 0 : s;
    dv.setUint16(b + 4, 1, true); dv.setUint16(b + 6, 32, true);
    dv.setUint32(b + 8, imgs[i].length, true); dv.setUint32(b + 12, off, true);
    buf.set(imgs[i], off); off += imgs[i].length; });
  return buf;
}
document.querySelectorAll('#bgchips .chip').forEach(b => b.onclick = () => {
  document.querySelectorAll('#bgchips .chip').forEach(c => c.classList.remove('on')); b.classList.add('on');
  document.querySelectorAll('[data-stage]').forEach(s => { s.classList.remove('room', 'cinema', 'paper'); s.classList.add(b.dataset.bg); });
});
document.querySelectorAll('#viewchips .chip').forEach(b => b.onclick = () => {
  document.querySelectorAll('#viewchips .chip').forEach(c => c.classList.remove('on')); b.classList.add('on');
  document.body.dataset.view = b.dataset.view;
});
[16, 24, 32, 48, 64, 128, 256].forEach(px => {
  for (const id of ['ladDark', 'ladLight']) {
    const show = Math.min(px, 88);
    const d = document.createElement('div'); d.className = 'col';
    d.innerHTML = '<div class="pair">' +
      '<img class="va" src="' + APNGS[px] + '" width="' + show + '" height="' + show + '" alt="A ' + px + '">' +
      '<img class="vb" src="' + BPNGS[px] + '" width="' + show + '" height="' + show + '" alt="B ' + px + '">' +
      '</div><span>' + px + ' px</span>';
    $(id).appendChild(d);
  }
});
const pick = v => v === 'a' ? { map: APNGS, svg: ASVG, name: 'cundi-a' } : { map: BPNGS, svg: BSVG, name: 'cundi-b' };
document.querySelectorAll('[data-ico]').forEach(b => b.onclick = () => { const p = pick(b.dataset.ico); save(new Blob([buildICO(p.map)], { type: 'image/x-icon' }), p.name + '.ico'); toast('已导出 ' + p.name + '.ico（七档）'); });
document.querySelectorAll('[data-svg]').forEach(b => b.onclick = () => { const p = pick(b.dataset.svg); save(new Blob([p.svg], { type: 'image/svg+xml' }), p.name + '.svg'); toast('已导出 ' + p.name + '.svg'); });
document.querySelectorAll('[data-png]').forEach(b => b.onclick = () => { const v = b.dataset.png; const px = +$(v === 'a' ? 'sizeA' : 'sizeB').value; const p = pick(v); save(new Blob([b64bytes(p.map[px])], { type: 'image/png' }), p.name + '-' + px + '.png'); toast('已导出 ' + px + 'px PNG'); });
document.querySelectorAll('[data-cp]').forEach(b => b.onclick = async () => { const p = pick(b.dataset.cp); try { await navigator.clipboard.writeText(p.svg); toast('SVG 已复制'); } catch (e) { toast('剪贴板不可用：请用下载 SVG'); } });
const io = new IntersectionObserver(es => es.forEach(e => { if (e.isIntersecting) { e.target.classList.add('in'); io.unobserve(e.target); } }), { threshold: 0.1 });
document.querySelectorAll('.reveal').forEach(el => io.observe(el));
const links = [...document.querySelectorAll('#nav a')];
const secIo = new IntersectionObserver(es => es.forEach(e => {
  if (e.isIntersecting) links.forEach(a => a.classList.toggle('on', a.getAttribute('href') === '#' + e.target.id));
}), { rootMargin: '-40% 0px -55% 0px' });
['cmp', 'lad', 'shell', 'diff', 'exp'].forEach(id => secIo.observe($(id)));
</script>
</body>
</html>
`;
writeFileSync(join(outDir, 'compare.html'), compareHtml);
console.log('cundi.ico + showcase + flat variant + compare written to', outDir);