// shoot.js takes screenshots of the tenant and the admin panel with sample
// data, in German and English, at desktop and phone width, light and dark.
//
//   node tools/panelshots/shoot.js docs        the screenshots of docs/
//   node tools/panelshots/shoot.js all <dir>   every page, for a review
//
// It needs Go and Playwright with Chromium (npm i -g playwright; npx
// playwright install chromium). The sample server is the test
// TestPanelDemoServer of server/app.
'use strict';
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

const root = path.resolve(__dirname, '..', '..');
const mode = process.argv[2] || 'docs';
const out = mode === 'all' ? path.resolve(process.argv[3] || 'panelshots') : path.join(root, 'docs');
const password = 'correct horse battery';

const tenantPages = ['', 'upload', 'jobs', 'retention', 'stats', 'api', 'users', 'keys', 'secret', 'oidc', 'settings', 'audit'];
const adminPages = ['', 'tenants', 'tenants/acme', 'stats', 'stats?period=week&by=tenant', 'measurement', 'workers', 'usage', 'domains', 'audit'];
const viewports = { desktop: { width: 1280, height: 900 }, phone: { width: 390, height: 844 } };

// The screenshots of docs/: [file, panel, page, language, viewport, scheme].
const docs = [
  ['admin-stats-en.png', 'admin', 'stats?period=week', 'en', 'desktop', 'light'],
  ['admin-stats-de.png', 'admin', 'stats?period=week', 'de', 'desktop', 'light'],
  ['admin-stats-dark-en.png', 'admin', 'stats?period=week', 'en', 'desktop', 'dark'],
  ['admin-stats-phone-de.png', 'admin', 'stats', 'de', 'phone', 'light'],
  ['panel-dashboard-de.png', 'tenant', '', 'de', 'desktop', 'light'],
  ['panel-jobs-phone-en.png', 'tenant', 'jobs', 'en', 'phone', 'dark'],
];

function startServer() {
  const file = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'panelshots-')), 'url');
  const proc = spawn('go', ['test', '-count=1', '-run', '^TestPanelDemoServer$', './app'], {
    cwd: path.join(root, 'server'), env: { ...process.env, INVOCHECK_PANEL_DEMO: file }, stdio: ['ignore', 'inherit', 'inherit'],
  });
  return new Promise((resolve, reject) => {
    const t0 = Date.now();
    const poll = setInterval(() => {
      if (fs.existsSync(file) && fs.readFileSync(file, 'utf8')) {
        clearInterval(poll);
        resolve({ url: fs.readFileSync(file, 'utf8'), stop: () => { fs.rmSync(file, { force: true }); return new Promise(r => proc.on('exit', r)); } });
      } else if (Date.now() - t0 > 300000 || proc.exitCode !== null) {
        clearInterval(poll);
        reject(new Error('the sample server did not start'));
      }
    }, 250);
  });
}

async function session(browser, url, panel, lang, viewport, scheme) {
  const ctx = await browser.newContext({
    viewport: viewports[viewport], locale: lang, colorScheme: scheme, deviceScaleFactor: viewport === 'phone' ? 2 : 1,
    extraHTTPHeaders: { 'Accept-Language': lang },
  });
  const page = await ctx.newPage();
  const base = panel === 'admin' ? `${url}/admin` : `${url}/acme/panel`;
  await page.goto(`${base}/login`);
  await page.fill('input[name=email]', panel === 'admin' ? 'admin@platform.test' : 'owner@acme.test');
  await page.fill('input[name=password]', password);
  await Promise.all([page.waitForNavigation(), page.click('form:not(.logout) button[type=submit]')]);
  return { ctx, page, base };
}

(async () => {
  fs.mkdirSync(out, { recursive: true });
  const server = await startServer();
  const browser = await chromium.launch();
  try {
    if (mode === 'all') {
      for (const lang of ['de', 'en']) for (const viewport of Object.keys(viewports)) for (const scheme of ['light', 'dark']) {
        for (const [panel, pages] of [['tenant', tenantPages], ['admin', adminPages]]) {
          const { ctx, page, base } = await session(browser, server.url, panel, lang, viewport, scheme);
          for (const p of pages) {
            await page.goto(`${base}/${p}`);
            const name = `${panel}-${(p || 'home').replace(/[^a-z0-9]+/gi, '_')}-${lang}-${viewport}-${scheme}.png`;
            await page.screenshot({ path: path.join(out, name), fullPage: true });
          }
          // The first Tab: the skip link and its focus ring.
          await page.goto(`${base}/`);
          await page.keyboard.press('Tab');
          await page.screenshot({ path: path.join(out, `${panel}-focus-${lang}-${viewport}-${scheme}.png`) });
          await ctx.close();
        }
      }
    } else {
      for (const [file, panel, p, lang, viewport, scheme] of docs) {
        const { ctx, page, base } = await session(browser, server.url, panel, lang, viewport, scheme);
        await page.goto(`${base}/${p}`);
        await page.screenshot({ path: path.join(out, file), fullPage: viewport === 'phone' ? false : true });
        await ctx.close();
      }
    }
  } finally {
    await browser.close();
    await server.stop();
  }
})().catch(e => { console.error(e); process.exit(1); });
