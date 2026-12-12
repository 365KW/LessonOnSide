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
if (missing.length) console.error(`missing zh-CN keys: ${missing.join(', ')}`);
if (extra.length) console.error(`extra zh-CN keys: ${extra.join(', ')}`);
if (missing.length || extra.length) process.exit(1);

console.log(`i18n ok: ${Object.keys(en).length} keys`);
