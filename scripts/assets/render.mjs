import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import sharp from 'sharp';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const out = path.join(root, 'docs/assets');
fs.mkdirSync(out, { recursive: true });
const ink = '#252b29', green = '#285d49', muted = '#75847a', pale = '#e6f0e6', paper = '#f8f9f6';
const svg = (w, h, content) => `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}">${content}</svg>`;
const text = (x, y, value, size, color = ink, weight = 400, extra = '') => `<text x="${x}" y="${y}" fill="${color}" font-family="Manrope, 'Avenir Next', sans-serif" font-size="${size}" font-weight="${weight}" ${extra}>${value}</text>`;
// A simple, scalable interpretation of the star in the workspace sidebar.
const spark = (x, y, size, color = '#e3f1df') => `<g transform="translate(${x} ${y}) scale(${size / 100})" fill="${color}"><path d="M50 3 56 36 78 13 65 42 97 38 69 51 94 68 64 62 72 94 51 69 37 97 38 65 9 79 31 56 3 49 35 44 17 18 43 35Z"/></g>`;
const mark = (size = 100) => `<rect width="${size}" height="${size}" rx="${size * .28}" fill="${green}"/>${spark(size * .16, size * .16, size * .68)}`;
const lockup = (color) => svg(500, 110, `<g transform="translate(0 5)">${mark(100)}</g>${text(124, 76, 'drawvault', 66, color, 800, 'letter-spacing="-3"')}${text(411, 76, '.', 66, '#69a77c', 800)}`);
fs.writeFileSync(path.join(out, 'mark.svg'), svg(100, 100, mark()));
fs.writeFileSync(path.join(root, 'web/public/favicon.svg'), svg(100, 100, mark()));
fs.writeFileSync(path.join(out, 'logo-light.svg'), lockup(ink));
fs.writeFileSync(path.join(out, 'logo-dark.svg'), lockup('#f4f8f2'));
await sharp(Buffer.from(svg(512, 512, mark(512)))).png().toFile(path.join(out, 'mark.png'));

const defs = `<defs><pattern id="dots" width="28" height="28" patternUnits="userSpaceOnUse"><circle cx="2" cy="2" r="1.3" fill="#b9cbb9" opacity=".48"/></pattern><filter id="shadow" x="-20%" y="-20%" width="150%" height="160%"><feDropShadow dx="0" dy="12" stdDeviation="18" flood-color="#355a40" flood-opacity=".13"/></filter><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse"><path d="M1 1 L9 5 L1 9" fill="none" stroke="#718c7a" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></marker></defs>`;
const sketch = `<g transform="translate(915 119) rotate(3 250 200)" filter="url(#shadow)"><rect width="555" height="390" rx="22" fill="#fff"/><rect x="1" y="1" width="553" height="388" rx="21" fill="url(#dots)" stroke="#e1e9e0"/><path d="M0 52H555" stroke="#e8eee8"/><circle cx="27" cy="26" r="5" fill="#d0ded1"/><circle cx="46" cy="26" r="5" fill="#d0ded1"/><circle cx="65" cy="26" r="5" fill="#d0ded1"/>${text(92, 31, 'a little space for big ideas', 12, '#9aa99d', 600)}<g fill="none" stroke="#587965" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M64 122 Q65 110 78 111 L199 114 Q209 115 209 127 L207 194 Q205 203 195 204 L76 201 Q62 201 63 190 Z"/><path d="M225 158 Q269 157 300 158" marker-end="url(#arrow)"/><path d="M316 121 Q317 111 330 112 L456 113 Q468 113 468 125 L467 193 Q467 203 455 204 L328 202 Q315 201 316 189 Z"/><path d="M391 215 C392 247 370 255 329 257" marker-end="url(#arrow)"/><path d="M159 253 Q163 243 175 244 L300 246 Q312 247 310 258 L309 312 Q308 323 296 323 L173 320 Q160 320 158 308 Z"/></g>${text(92, 158, 'Sketch', 20, ink, 700)}${text(92, 181, 'the idea', 14, muted)}${text(346, 158, 'Keep', 20, ink, 700)}${text(346, 181, 'your history', 14, muted)}${text(191, 281, 'Share it', 20, ink, 700)}${text(191, 303, 'when ready', 14, muted)}<path d="M483 281 l11 -16 m-5 23 18 -4 m-24 11 12 10" stroke="#99b99c" stroke-width="3" stroke-linecap="round"/></g>`;
function hero(w, h, social = false) {
  const scale = social ? .86 : 1;
  return svg(w, h, `${defs}<rect width="${w}" height="${h}" fill="${paper}"/><path d="M${w * .65} 0H${w}V${h}H${w * .52}Q${w * .7} ${h * .45} ${w * .65} 0Z" fill="#edf4eb"/><g transform="scale(${scale})"><g transform="translate(90 72)">${mark(54)}</g>${text(161, 109, 'drawvault', 34, ink, 800, 'letter-spacing="-1.6"')}${text(310, 109, '.', 34, '#69a77c', 800)}${text(92, 239, 'EVERY DIAGRAM, VERSIONED', 15, green, 800, 'letter-spacing="2.5"')}${text(88, 326, 'Every diagram,', 67, ink, 800, 'letter-spacing="-3.3"')}${text(88, 404, 'versioned.', 67, green, 800, 'letter-spacing="-3.3"')}${text(92, 471, 'A canvas for your ideas, powered by Go Wasm', 21, '#6c7d72', 500)}${text(92, 503, 'and backed by GitHub.', 21, '#6c7d72', 500)}<path d="M91 552h72" stroke="#9cc4a2" stroke-width="4" stroke-linecap="round"/>${text(177, 558, 'DRAW  ·  SAVE  ·  SHARE', 13, green, 800, 'letter-spacing="2"')}${sketch}</g>`);
}
async function png(name, content) { await sharp(Buffer.from(content)).png({ palette: true, quality: 95, effort: 10 }).toFile(path.join(out, name)); }
await png('hero.png', hero(1600, 640));
await png('social-preview.png', hero(1280, 640, true));

const box = (x, y, w, h, title, subtitle, fill = '#fff') => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="18" fill="${fill}" stroke="#d3e1d3" stroke-width="2"/>${text(x + 25, y + 46, title, 23, ink, 800)}${text(x + 25, y + 76, subtitle, 15, muted, 500)}`;
const arch = svg(1600, 720, `${defs}<defs><marker id="tiny" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="4" markerHeight="4" orient="auto-start-reverse"><path d="M1 1 L9 5 L1 9" fill="none" stroke="#718c7a" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></marker></defs><rect width="1600" height="720" fill="${paper}"/><rect width="1600" height="720" fill="url(#dots)" opacity=".45"/>${text(76, 79, 'HOW IT FITS TOGETHER', 14, green, 800, 'letter-spacing="2.4"')}${text(76, 137, 'A small bridge. A bigger canvas.', 44, ink, 800, 'letter-spacing="-1.5"')}${text(77, 176, 'The workspace runs in your browser; GitHub keeps your drawings shareable.', 18, muted, 500)}
${box(75, 302, 245, 118, 'React UI', 'Excalidraw workspace')}
${box(380, 302, 295, 118, 'Promise bridge', 'window.drawvault', '#eff6ed')}
<rect x="735" y="251" width="370" height="222" rx="20" fill="#e4efe3" stroke="#c7ddc9" stroke-width="2"/>${text(761, 291, 'Go Wasm engine', 24, green, 800)}<rect x="758" y="309" width="324" height="56" rx="11" fill="#fff"/>${text(777, 344, 'Session manager', 18, ink, 700)}<rect x="758" y="378" width="324" height="56" rx="11" fill="#fff"/>${text(777, 413, 'GitHub sync', 18, ink, 700)}
${box(1190, 242, 330, 102, 'Browser storage', 'localStorage / IndexedDB')}${box(1190, 382, 330, 102, 'GitHub API', 'api.github.com')}
<g fill="none" stroke="#718c7a" stroke-width="2.5" stroke-linecap="round" marker-start="url(#tiny)" marker-end="url(#tiny)"><path d="M337 361h26"/><path d="M692 361h26"/><path d="M1122 335 C1152 335 1154 293 1174 293"/><path d="M1122 399 C1152 399 1154 433 1174 433"/></g>${text(76, 649, 'LOCAL-FIRST WORKSPACE', 13, green, 800, 'letter-spacing="2"')}${text(1520, 649, 'drawvault.', 20, green, 800, 'text-anchor="end" letter-spacing="-1"')}`);
await png('architecture.png', arch);
console.log('Rendered brand, hero, social preview and architecture assets.');
