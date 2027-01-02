// node designs/kit/build.mjs <page>.src.html   writes <page>.html, one file with its styles, icons and pictures inside.
// In a page: <!-- include frames/x.html --> pastes a file, <i class="sf" data-sf="house.fill" data-w="semibold"></i> is an
// SF Symbol, repo:<path> embeds a repo file, <div data-t="id"> clones <template id="id">. Needs a Mac with Xcode for the icons.
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { dirname, extname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const KIT = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(KIT, '../..');
const CACHE = join(ROOT, '.build/design-symbols');
const MIME = { '.png': 'image/png', '.jpg': 'image/jpeg', '.svg': 'image/svg+xml' };
const die = (msg) => { console.error(`design build: ${msg}`); process.exit(1); };
const kit = (name) => readFileSync(join(KIT, name), 'utf8');
const dataUri = (file) => `data:${MIME[extname(file)] ?? die(`unsupported file type: ${file}`)};base64,${readFileSync(file).toString('base64')}`;

const symbolCss = (html) => {
  const specs = [...new Set([...html.matchAll(/<i\b[^>]*\bdata-sf="[^"]*"[^>]*>/g)].map(([tag]) =>
    `${/data-sf="([^"]*)"/.exec(tag)[1]}:${/data-w="([^"]*)"/.exec(tag)?.[1] ?? 'regular'}`))].sort();
  mkdirSync(CACHE, { recursive: true });
  const index = join(CACHE, 'index.json');
  const sizes = existsSync(index) ? JSON.parse(readFileSync(index, 'utf8')) : {};
  const missing = specs.filter((s) => !sizes[s]);
  if (missing.length) {
    const src = join(KIT, 'symbols.swift'), bin = join(CACHE, 'symbols');
    if (!existsSync(bin) || statSync(bin).mtimeMs < statSync(src).mtimeMs) execFileSync('swiftc', ['-O', src, '-o', bin]);
    let out;
    try { out = execFileSync(bin, [CACHE, ...missing], { encoding: 'utf8' }); } catch { die('fix the SF Symbol names above'); }
    for (const line of out.trim().split('\n')) { const [spec, w, h] = line.split(' '); sizes[spec] = [+w, +h]; }
    writeFileSync(index, JSON.stringify(sizes));
  }
  return specs.map((spec) => {
    const [name, weight] = spec.split(':');
    const on = weight === 'regular' ? `.sf[data-sf="${name}"]:not([data-w]), .sf[data-sf="${name}"][data-w="regular"]` : `.sf[data-sf="${name}"][data-w="${weight}"]`;
    return `${on} { width: ${sizes[spec][0]}em; height: ${sizes[spec][1]}em; -webkit-mask-image: url("${dataUri(join(CACHE, `${name}-${weight}.png`))}"); }`;
  }).join('\n');
};

const src = process.argv[2]?.endsWith('.src.html') ? resolve(process.argv[2]) : die('pass a .src.html file');
const expanded = readFileSync(src, 'utf8').replace(/<!-- include (\S+) -->/g, (_, ref) => (ref === 'kit:chrome'
  ? kit('chrome.html')
  : readFileSync(resolve(dirname(src), ref), 'utf8').replace(/^\s*<figure\b/, (tag) => `${tag} data-src="${ref}"`)));
const missing = [];
const html = expanded
  .replace('<!-- kit:css -->', () => `<style>\n${kit('kit.css')}\n${kit('page.css')}\n${symbolCss(expanded)}\n</style>`)
  .replace('<!-- kit:js -->', () => `<script>\n${kit('page.js')}\n</script>`)
  .replace(/repo:([A-Za-z0-9_@./-]+\.[A-Za-z0-9]+)/g, (_, rel) => (existsSync(join(ROOT, rel)) ? dataUri(join(ROOT, rel)) : (missing.push(rel), rel)));
if (missing.length) die(`missing repo files:\n  ${missing.join('\n  ')}`);
const out = src.replace(/\.src\.html$/, '.html');
writeFileSync(out, html);
console.log(`built ${out} (${Math.round(Buffer.byteLength(html) / 1024)} KB)`);
