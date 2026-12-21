// Two browsers sign up on a Sharkord server, join the same voice channel
// with Chromium's fake microphone, and pass when each one's inbound audio
// keeps growing.
//
//   node voice.mjs https://chat-a.example.com [--insecure]
import { chromium } from 'playwright';

const url = process.argv[2];
const insecure = process.argv.includes('--insecure');
if (!url) {
  console.error('usage: node voice.mjs <server url> [--insecure]');
  process.exit(2);
}

const browser = await chromium.launch({
  args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream']
});

// Keep every RTCPeerConnection the page makes, to read its stats.
const trackConnections = () => {
  const Original = window.RTCPeerConnection;
  window.__pcs = [];
  window.RTCPeerConnection = function (...args) {
    const pc = new Original(...args);
    window.__pcs.push(pc);
    return pc;
  };
  window.RTCPeerConnection.prototype = Original.prototype;
  Object.setPrototypeOf(window.RTCPeerConnection, Original);
};

const expectShiver = process.argv.includes('--expect-shiver');
const shiverBundles = new Map();
const pages = [];

const join = async (name) => {
  // A real browser's language. The runner's POSIX locale makes Chromium report `en-US@posix`,
  // which Sharkord 0.0.33 throws on at start, leaving a blank page.
  const context = await browser.newContext({ ignoreHTTPSErrors: insecure, permissions: ['microphone'], locale: 'en-US' });
  const page = await context.newPage();
  pages.push([name, page]);
  page.on('response', (r) => {
    if (r.url().includes('/plugin-bundle/shiver/client/index.js')) shiverBundles.set(name, r.status());
    if (r.status() >= 400) console.log(`[${name}] ${r.status()} ${r.url()}`);
  });
  page.on('pageerror', (e) => console.log(`[${name}] page error: ${e.message}`));
  page.on('requestfailed', (r) => console.log(`[${name}] failed ${r.url()}: ${r.failure()?.errorText}`));
  page.on('console', (m) => { if (m.type() === 'error') console.log(`[${name}] console: ${m.text()}`); });
  await page.addInitScript(trackConnections);
  await page.goto(url);
  await page.getByTestId('connect-identity-input').fill(name);
  await page.getByTestId('connect-password-input').fill('Voice-test-passw0rd');
  await page.getByTestId('connect-button').click();
  // Sharkord 0.0.35 shows a new account its recovery code once, before the server.
  const saved = page.getByRole('button', { name: "I've saved it", exact: true });
  await saved.or(page.getByTestId('server-view')).first().waitFor({ timeout: 60_000 });
  if (await saved.isVisible()) await saved.click();
  await page.getByTestId('server-view').waitFor({ timeout: 60_000 });
  // New members get a "Welcome" profile dialog first.
  const skip = page.getByRole('button', { name: 'Skip', exact: true });
  try {
    await skip.waitFor({ timeout: 10_000 });
    await skip.click();
    await skip.waitFor({ state: 'hidden', timeout: 10_000 });
  } catch {
    // no dialog
  }
  await page
    .getByTestId('channel-item')
    .filter({ has: page.getByText('General Voice', { exact: true }) })
    .first()
    // aria-disabled there means "can't be dragged" (members can't reorder
    // channels), not "can't be joined", so Playwright's check is skipped.
    .click({ force: true });
  console.log(`${name} joined General Voice`);
  return page;
};

const inboundAudioBytes = (page) =>
  page.evaluate(async () => {
    let total = 0;
    for (const pc of window.__pcs) {
      const stats = await pc.getStats();
      stats.forEach((r) => {
        if (r.type === 'inbound-rtp' && r.kind === 'audio') total += r.bytesReceived || 0;
      });
    }
    return { total, connections: window.__pcs.length };
  });

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let failed = false;
try {
  const a = await join('voice-a');
  const b = await join('voice-b');
  await sleep(8_000);
  for (const [name, page] of [['voice-a', a], ['voice-b', b]]) {
    const first = await inboundAudioBytes(page);
    await sleep(5_000);
    const second = await inboundAudioBytes(page);
    console.log(`${name}: ${first.connections} connections, inbound audio ${first.total} -> ${second.total} bytes`);
    if (!(second.total > first.total && second.total > 0)) {
      failed = true;
      console.error(`${name}: no audio arriving`);
      await page.screenshot({ path: `voice-${name}.png` });
    }
    if (expectShiver) {
      const status = shiverBundles.get(name);
      console.log(`${name}: Shiver's client bundle answered ${status}`);
      if (status !== 200) {
        failed = true;
        console.error(`${name}: Shiver's client didn't load in the browser`);
      }
    }
  }
} catch (e) {
  failed = true;
  console.error(e);
  // What each page was showing, since a missing element alone doesn't say why.
  for (const [name, page] of pages) {
    const text = await page.locator('body').innerText().catch((err) => `(unreadable: ${err.message})`);
    console.error(`[${name}] page at ${page.url()} shows:
${text.slice(0, 2000)}`);
  }
} finally {
  await browser.close();
}
console.log(failed ? 'VOICE TEST FAILED' : 'VOICE TEST PASSED');
process.exit(failed ? 1 : 0);
