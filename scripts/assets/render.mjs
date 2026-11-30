import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import sharp from 'sharp';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const out = path.join(root, 'docs/assets');
fs.mkdirSync(out, { recursive: true });
const ink = '#292642', green = '#6965db', muted = '#625f76', paper = '#fafaff';
const svg = (w, h, content) => `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}">${content}</svg>`;
const text = (x, y, value, size, color = ink, weight = 400, extra = '') => `<text x="${x}" y="${y}" fill="${color}" font-family="Manrope, 'Avenir Next', sans-serif" font-size="${size}" font-weight="${weight}" ${extra}>${value}</text>`;
// The drawing vault: a slightly irregular vault ring around a sketch-tool diamond.
const glyph = `<g fill="none" stroke="#fff" stroke-width="6.5" stroke-linecap="round" stroke-linejoin="round"><path d="M50 20 C66 20 80 32 80 49 C81 66 67 80 50 80 C33 81 20 67 20 50 C19 33 33 20 50 20 Z"/><path d="M50 34 L66 50 L50 66 L34 50 Z"/></g>`;
const mark = (size = 100) => `<g transform="scale(${size / 100})"><rect width="100" height="100" rx="28" fill="${green}"/>${glyph}</g>`;
const lockup = (color) => svg(500, 110, `<g transform="translate(0 5)">${mark(100)}</g>${text(124, 76, 'drawchi<tspan fill="#6965db">.</tspan>', 66, color, 800, 'letter-spacing="-3"')}`);
fs.writeFileSync(path.join(out, 'mark.svg'), svg(100, 100, mark()));
fs.writeFileSync(path.join(out, 'favicon.svg'), svg(100, 100, mark()));
fs.writeFileSync(path.join(root, 'web/public/favicon.svg'), svg(100, 100, mark()));
fs.writeFileSync(path.join(out, 'logo-light.svg'), lockup(ink));
fs.writeFileSync(path.join(out, 'logo-dark.svg'), lockup('#fafaff'));
await sharp(Buffer.from(svg(512, 512, mark(512)))).png().toFile(path.join(out, 'mark.png'));
await sharp(Buffer.from(svg(32, 32, mark(32)))).png().toFile(path.join(out, 'favicon-32.png'));
await sharp(Buffer.from(svg(180, 180, mark(180)))).png().toFile(path.join(out, 'apple-touch-icon.png'));
await sharp(Buffer.from(svg(512, 512, `<rect width="512" height="512" fill="${green}"/><g transform="translate(64 64)">${mark(384)}</g>`))).png().toFile(path.join(out, 'maskable-512.png'));
// Inline PNG fallbacks keep the deployment self-contained without duplicate public assets.
const indexPath = path.join(root, 'web/index.html');
let index = fs.readFileSync(indexPath, 'utf8');
for (const [sizes, file] of [['32x32', 'favicon-32.png'], ['180x180', 'apple-touch-icon.png']]) {
  const data = `data:image/png;base64,${fs.readFileSync(path.join(out, file)).toString('base64')}`;
  index = index.replace(new RegExp(`(sizes="${sizes}" href=")[^"]*(")`), `$1${data}$2`);
}
fs.writeFileSync(indexPath, index);

const defs = `<defs><pattern id="dots" width="28" height="28" patternUnits="userSpaceOnUse"><circle cx="2" cy="2" r="1.3" fill="#c7c4f0" opacity=".48"/></pattern><filter id="shadow" x="-20%" y="-20%" width="150%" height="160%"><feDropShadow dx="0" dy="12" stdDeviation="18" flood-color="#514d99" flood-opacity=".13"/></filter><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse"><path d="M1 1 L9 5 L1 9" fill="none" stroke="#817dc3" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></marker></defs>`;
const sketch = `<g transform="translate(915 119) rotate(3 250 200)" filter="url(#shadow)"><rect width="555" height="390" rx="22" fill="#fff"/><rect x="1" y="1" width="553" height="388" rx="21" fill="url(#dots)" stroke="#e3e2f4"/><path d="M0 52H555" stroke="#e9e8f7"/><circle cx="27" cy="26" r="5" fill="#d8d6f4"/><circle cx="46" cy="26" r="5" fill="#d8d6f4"/><circle cx="65" cy="26" r="5" fill="#d8d6f4"/>${text(92, 31, 'a little space for big ideas', 12, '#8b87a9', 600)}<g fill="none" stroke="#6965a7" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M64 122 Q65 110 78 111 L199 114 Q209 115 209 127 L207 194 Q205 203 195 204 L76 201 Q62 201 63 190 Z"/><path d="M225 158 Q269 157 300 158" marker-end="url(#arrow)"/><path d="M316 121 Q317 111 330 112 L456 113 Q468 113 468 125 L467 193 Q467 203 455 204 L328 202 Q315 201 316 189 Z"/><path d="M391 215 C392 247 370 255 329 257" marker-end="url(#arrow)"/><path d="M159 253 Q163 243 175 244 L300 246 Q312 247 310 258 L309 312 Q308 323 296 323 L173 320 Q160 320 158 308 Z"/></g>${text(92, 158, 'Sketch', 20, ink, 700)}${text(92, 181, 'the idea', 14, muted)}${text(346, 158, 'Keep', 20, ink, 700)}${text(346, 181, 'your history', 14, muted)}${text(191, 281, 'Share it', 20, ink, 700)}${text(191, 303, 'when ready', 14, muted)}<path d="M483 281 l11 -16 m-5 23 18 -4 m-24 11 12 10" stroke="#aaa6eb" stroke-width="3" stroke-linecap="round"/></g>`;
function hero(w, h, social = false) {
  const scale = social ? .86 : 1;
  return svg(w, h, `${defs}<rect width="${w}" height="${h}" fill="${paper}"/><path d="M${w * .65} 0H${w}V${h}H${w * .52}Q${w * .7} ${h * .45} ${w * .65} 0Z" fill="#f1f0ff"/><g transform="scale(${scale})"><g transform="translate(90 72)">${mark(54)}</g>${text(161, 109, 'drawchi<tspan fill="#6965db">.</tspan>', 34, ink, 800, 'letter-spacing="-1.6"')}${text(92, 239, 'EVERY DIAGRAM, VERSIONED', 15, green, 800, 'letter-spacing="2.5"')}${text(88, 326, 'Every diagram,', 67, ink, 800, 'letter-spacing="-3.3"')}${text(88, 404, 'versioned.', 67, green, 800, 'letter-spacing="-3.3"')}${text(92, 471, 'A local-first Excalidraw workspace. Save to GitHub,', 21, '#625f76', 500)}${text(92, 503, 'Google Drive or your browser, with full history.', 21, '#625f76', 500)}<path d="M91 552h72" stroke="#b3aff2" stroke-width="4" stroke-linecap="round"/>${text(177, 558, 'DRAW  ·  SAVE  ·  SHARE', 13, green, 800, 'letter-spacing="2"')}${sketch}</g>`);
}
async function png(name, content) { await sharp(Buffer.from(content)).png({ palette: true, quality: 95, effort: 10 }).toFile(path.join(out, name)); }
await png('hero.png', hero(1600, 640));
await png('social-preview.png', hero(1280, 640, true));

const box = (x, y, w, h, title, subtitle, fill = '#fff') => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="18" fill="${fill}" stroke="#dedcf4" stroke-width="2"/>${text(x + 25, y + 46, title, 23, ink, 800)}${text(x + 25, y + 76, subtitle, 15, muted, 500)}`;
const arch = svg(1600, 720, `${defs}<defs><marker id="tiny" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="4" markerHeight="4" orient="auto-start-reverse"><path d="M1 1 L9 5 L1 9" fill="none" stroke="#817dc3" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></marker></defs><rect width="1600" height="720" fill="${paper}"/><rect width="1600" height="720" fill="url(#dots)" opacity=".45"/>${text(76, 79, 'HOW IT FITS TOGETHER', 14, green, 800, 'letter-spacing="2.4"')}${text(76, 137, 'A small bridge. A bigger canvas.', 44, ink, 800, 'letter-spacing="-1.5"')}${text(77, 176, 'The workspace runs in your browser; GitHub keeps your drawings shareable.', 18, muted, 500)}
${box(75, 302, 245, 118, 'React UI', 'Excalidraw workspace')}
${box(380, 302, 295, 118, 'Promise bridge', 'window.drawchi', '#f1f0ff')}
<rect x="735" y="251" width="370" height="222" rx="20" fill="#e9e8ff" stroke="#d4d2f6" stroke-width="2"/>${text(761, 291, 'Go Wasm engine', 24, green, 800)}<rect x="758" y="309" width="324" height="56" rx="11" fill="#fff"/>${text(777, 344, 'Sessions &amp; tags', 18, ink, 700)}<rect x="758" y="378" width="324" height="56" rx="11" fill="#fff"/>${text(777, 413, 'GitHub sync', 18, ink, 700)}
${box(1190, 242, 330, 102, 'Browser storage', 'localStorage / IndexedDB')}${box(1190, 382, 330, 102, 'GitHub API', 'api.github.com')}
<g fill="none" stroke="#817dc3" stroke-width="2.5" stroke-linecap="round" marker-start="url(#tiny)" marker-end="url(#tiny)"><path d="M337 361h26"/><path d="M692 361h26"/><path d="M1122 335 C1152 335 1154 293 1174 293"/><path d="M1122 399 C1152 399 1154 433 1174 433"/></g>${text(76, 649, 'LOCAL-FIRST WORKSPACE', 13, green, 800, 'letter-spacing="2"')}${text(1520, 649, 'drawchi.', 20, green, 800, 'text-anchor="end" letter-spacing="-1"')}`);
await png('architecture.png', arch);
console.log('Rendered brand, hero, social preview and architecture assets.');
