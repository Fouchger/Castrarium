#!/usr/bin/env node
//
// npx wrapper for Castrarium's installer.
//
//   sudo npx @fouchger/castrarium-installer@latest
//
// This fetches the same install.sh the curl-based one-liner uses
// (see the repo root), so both install methods share one source of
// truth — this package exists purely as an alternate distribution
// channel for people who'd rather go through npm than pipe a URL into
// bash directly. Forwards any CASTRARIUM_* environment variables
// through untouched (e.g. CASTRARIUM_TAG=dev).

'use strict';

const https = require('https');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');

const SCRIPT_URL = 'https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh';

function fetch(url, redirectsLeft = 5) {
  return new Promise((resolve, reject) => {
    https
      .get(url, (res) => {
        if (
          res.statusCode >= 300 &&
          res.statusCode < 400 &&
          res.headers.location &&
          redirectsLeft > 0
        ) {
          res.resume();
          resolve(fetch(res.headers.location, redirectsLeft - 1));
          return;
        }
        if (res.statusCode !== 200) {
          reject(new Error(`request to ${url} failed: HTTP ${res.statusCode}`));
          res.resume();
          return;
        }
        let data = '';
        res.setEncoding('utf8');
        res.on('data', (chunk) => {
          data += chunk;
        });
        res.on('end', () => resolve(data));
      })
      .on('error', reject);
  });
}

async function main() {
  if (process.platform !== 'linux') {
    console.error('castrarium-installer only supports Linux.');
    process.exitCode = 1;
    return;
  }

  let script;
  try {
    script = await fetch(SCRIPT_URL);
  } catch (err) {
    console.error(`Failed to download the Castrarium installer script: ${err.message}`);
    process.exitCode = 1;
    return;
  }

  // A new private directory for the downloaded script.
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'castrarium-install-'));
  const tmpFile = path.join(tmpDir, 'install.sh');
  fs.writeFileSync(tmpFile, script, { mode: 0o700, flag: 'wx' });

  try {
    const result = spawnSync('bash', [tmpFile, ...process.argv.slice(2)], {
      stdio: 'inherit',
      env: process.env,
    });
    if (result.error) {
      console.error(`Failed to run the installer: ${result.error.message}`);
      process.exitCode = 1;
    } else {
      process.exitCode = result.status === null ? 1 : result.status;
    }
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

main();
