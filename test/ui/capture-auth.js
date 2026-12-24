#!/usr/bin/env node
// One-time interactive login capture. The first admin account on any
// Castrarium instance can only be created via Plex OAuth — a human has to
// click through that once (see the Authentication wiki page) — so this
// opens a real, visible browser, lets you sign in by hand, and then saves
// the resulting session as a Playwright storageState.json that every spec
// in specs/ reuses. Re-run this whenever the session expires.
//
// Usage:
//   CASTRARIUM_BASE_URL=http://192.168.30.102:5056 node capture-auth.js

const { chromium } = require('@playwright/test');

const BASE_URL = process.env.CASTRARIUM_BASE_URL;
if (!BASE_URL) {
  console.error('Set CASTRARIUM_BASE_URL, e.g. http://192.168.30.102:5056');
  process.exit(1);
}

(async () => {
  const browser = await chromium.launch({ headless: false });
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(BASE_URL);

  console.log('A browser window has opened.');
  console.log('Sign in (Plex or local) in that window, then come back here.');
  console.log('Waiting for you to land on a page other than /login ...');

  await page.waitForURL((url) => !url.pathname.startsWith('/login'), { timeout: 0 });

  await context.storageState({ path: 'storageState.json' });
  console.log('Saved storageState.json — the specs in specs/ will reuse this session.');

  await browser.close();
})();
