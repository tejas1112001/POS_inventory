// Draws the site's social preview image into public/assets with the
// Playwright Chromium the e2e tests already use. Run it by hand after a
// brand change, then bump the -vN in the file name (and in
// src/content/seo.js), because /assets/* is cached for a year:
//
//   node landing/scripts/brand-images.mjs
//
// og-mintobill-v3.png       1200x630  social preview (WhatsApp, LinkedIn, X)
//
// The logo, favicon, home-screen icon and search-engine logo
// (mintobill-logo-v3.png, favicon-v3.png, apple-touch-icon-v3.png,
// mintobill-logo-512-v3.png) are made from the owner's logo files, not here.

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright-core'); // the version whose browser is installed

const here = path.dirname(fileURLToPath(import.meta.url));
const out = path.resolve(here, '../public/assets');
const font = fs.readFileSync(require.resolve('@fontsource-variable/manrope/files/manrope-latin-wght-normal.woff2')).toString('base64');

// The MintoBill logo (icon + name, white "Minto"), as in the site header.
const logo = fs.readFileSync(path.join(out, 'mintobill-logo-v3.png')).toString('base64');

const base = `
<style>
  @font-face { font-family: Manrope; src: url(data:font/woff2;base64,${font}) format('woff2'); font-weight: 200 800; }
  * { margin: 0; box-sizing: border-box; }
  body { font-family: Manrope, sans-serif; }
</style>`;

const og = `${base}
<style>
  .card { width: 1200px; height: 630px; padding: 76px 84px; color: #dbe8e6; position: relative; overflow: hidden;
    background: radial-gradient(900px 520px at 88% 8%, rgba(32,182,164,.28), transparent 60%), #0b2a32; display: flex; flex-direction: column; }
  .brand { display: flex; align-items: center; }
  .brand img { height: 84px; width: auto; }
  h1 { margin-top: 64px; font-size: 76px; line-height: 1.04; font-weight: 800; letter-spacing: -0.035em; color: #fff; max-width: 900px; }
  h1 span { color: #3fd0bd; }
  .chips { margin-top: auto; display: flex; gap: 14px; }
  .chip { border: 2px solid rgba(140,165,165,.35); border-radius: 999px; padding: 12px 24px; font-size: 26px; font-weight: 600; }
  .url { position: absolute; right: 84px; top: 92px; font-size: 26px; font-weight: 700; color: #7fd6c8; }
</style>
<div class="card">
  <div class="brand"><img src="data:image/png;base64,${logo}" alt=""></div>
  <p class="url">mintobill.com</p>
  <h1>GST billing and stock<br><span>for Indian shops</span></h1>
  <div class="chips"><p class="chip">GST bills</p><p class="chip">Stock and purchases</p><p class="chip">Reports</p><p class="chip">Runs in the browser</p></div>
</div>`;

// Playwright's Chromium first. On WSL without its system libraries, fall
// back to the Windows Edge in headless mode (set EDGE to another browser).
const EDGE = process.env.EDGE || '/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe';
const winPath = (p) => execFileSync('wslpath', ['-w', p]).toString().trim();

let browser = null;
try {
  browser = await chromium.launch();
} catch (e) {
  if (!fs.existsSync(EDGE)) throw e;
  console.log('Playwright Chromium did not start; using', EDGE);
}

const shoot = async (html, w, h, file) => {
  const dest = path.join(out, file);
  if (browser) {
    const page = await browser.newPage({ viewport: { width: w, height: h } });
    await page.setContent(html);
    await page.evaluate(() => document.fonts.ready);
    await page.screenshot({ path: dest, type: 'png' });
    await page.close();
  } else {
    const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'brand-'));
    const src = path.join(tmp, 'page.html');
    fs.writeFileSync(src, `<!doctype html><meta charset="utf-8">${html}`);
    execFileSync(EDGE, ['--headless=new', '--disable-gpu', '--hide-scrollbars', '--force-device-scale-factor=1',
      `--window-size=${w},${h}`, `--screenshot=${winPath(dest)}`, 'file:' + winPath(src).replace(/\\/g, '/')], { stdio: 'ignore' });
    fs.rmSync(tmp, { recursive: true, force: true });
  }
  console.log('wrote', path.join('public/assets', file));
};
fs.mkdirSync(out, { recursive: true });
await shoot(og, 1200, 630, 'og-mintobill-v3.png');
await browser?.close();
