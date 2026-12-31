// Draws the icons from the mark in design/logo.html: node desktop/icons/make.mjs
// Needs rsvg-convert, sips and iconutil. The results are committed.
import {readFileSync, writeFileSync, mkdtempSync, mkdirSync} from 'node:fs';
import {execFileSync as run} from 'node:child_process';
import {tmpdir} from 'node:os';
const here = new URL('.', import.meta.url).pathname, src = readFileSync(here + '../../design/logo.html', 'utf8');
const from = src.indexOf('<script>') + 8, code = src.slice(from, src.indexOf("document.getElementById('hero')"));
const mark = new Function(code + ';return mark;')();
const dir = mkdtempSync(tmpdir() + '/kandoo-'), png = (svg, size, out) => { writeFileSync(dir + '/x.svg', svg); run('rsvg-convert', ['-w', size, '-h', size, dir + '/x.svg', '-o', out]); };
const ns = s => s.replace('<svg ', '<svg xmlns="http://www.w3.org/2000/svg" ');
// macOS leaves a margin of a tenth around the rounded square.
const inner = ns(mark(620, 'cut', 5, .085)).replace('<svg ', '<svg x="202" y="202" ');
const app = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024"><rect x="100" y="100" width="824" height="824" rx="186" fill="#F6F1E7"/>${inner}</svg>`;
// A phone cuts the shape out itself, and leaves four fifths in sight.
const full = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024"><rect width="1024" height="1024" fill="#F6F1E7"/>${inner}</svg>`;
for(const s of [192, 336, 512]) png(full, s, `${here}../ui/phone/icon-${s}.png`);
// Android shows the largest icon by itself before the page is there, and takes the launcher icon from the smaller ones.
// So the largest is nothing but the ground the film starts on.
png('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8" fill="#36343A"/></svg>', 768, here + '../ui/phone/start-768.png');
mkdirSync(dir + '/a.iconset');
for(const s of [16, 32, 128, 256, 512]) for(const k of [1, 2]) png(app, s * k, `${dir}/a.iconset/icon_${s}x${s}${k > 1 ? '@2x' : ''}.png`);
run('iconutil', ['-c', 'icns', dir + '/a.iconset', '-o', here + 'app.icns']);
// The menu bar colours the icon itself: only the cells, the gaps stay clear.
png(ns(mark(18, 'cut', 2, .11)).replace(/<polygon[^>]*fill="#171310"\/>/g, '').replaceAll('#E09B2D', '#000'), 36, here + 'tray.png');
