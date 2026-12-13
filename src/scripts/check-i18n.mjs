import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..');
const load = (name) => JSON.parse(fs.readFileSync(path.join(root, 'locales', `${name}.json`), 'utf8'));

const en = load('en');
const zh = load('zh-CN');
const missing = Object.keys(en).filter((key) => !(key in zh));
const extra = Object.keys(zh).filter((key) => !(key in en));

const walk = (dir, out = []) => {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (!['node_modules', 'dist', 'target', 'locales'].includes(entry.name)) walk(full, out);
    } else if (/\.tsx?$/.test(entry.name)) {
      out.push(full);
    }
  }
  return out;
};

const enKeys = new Set(Object.keys(en));
const used = new Map();
const patterns = [
  /\bt\(\s*(['"])((?:\\.|(?!\1).)*?)\1/g,
  /\btranslate\(\s*[^,]+,\s*(['"])((?:\\.|(?!\1).)*?)\1/g
];
for (const file of walk(root)) {
  const text = fs.readFileSync(file, 'utf8');
  for (const pattern of patterns) {
    for (const match of text.matchAll(pattern)) {
      const key = match[2];
      if (!used.has(key)) used.set(key, path.relative(root, file));
    }
  }
}
const unknown = [...used.keys()].filter((key) => !enKeys.has(key));

if (missing.length) console.error(`missing zh-CN keys: ${missing.join(', ')}`);
if (extra.length) console.error(`extra zh-CN keys: ${extra.join(', ')}`);
for (const key of unknown) console.error(`unknown translation key ${JSON.stringify(key)} in ${used.get(key)}`);
if (missing.length || extra.length || unknown.length) process.exit(1);

console.log(`i18n ok: ${Object.keys(en).length} keys, ${used.size} used`);
