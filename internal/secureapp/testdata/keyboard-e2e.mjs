import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { once } from 'node:events';
import { setTimeout as sleep } from 'node:timers/promises';

const [origin, size, profile] = process.argv.slice(2);
// Trust only this ephemeral test server key; never disable all TLS validation.
const tlsArgs = process.env.GFP_TEST_TLS_SPKI ? ['--ignore-certificate-errors-spki-list=' + process.env.GFP_TEST_TLS_SPKI] : [];
const browser = spawn(process.env.BROWSER_BIN, ['--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check', '--remote-debugging-port=0', '--window-size=' + size, '--user-data-dir=' + profile, ...tlsArgs, 'about:blank'], { stdio: 'ignore' });
const exited = once(browser, 'exit');
let socket;
async function wait(check, label) {
  for (let i = 0; i < 300; i++) {
    if (await check()) return;
    await sleep(50);
  }
  throw Error('timeout: ' + label);
}
try {
  let port;
  await wait(async () => {
    try { port = (await readFile(profile + '/DevToolsActivePort', 'utf8')).split('\n')[0]; return true; }
    catch (error) { if (error.code !== 'ENOENT') throw error; return false; }
  }, 'debug endpoint');
  const pages = await (await fetch('http://127.0.0.1:' + port + '/json/list')).json();
  socket = new WebSocket(pages.find(page => page.type === 'page').webSocketDebuggerUrl);
  await once(socket, 'open');
  let serial = 0;
  const pending = new Map();
  socket.addEventListener('message', event => {
    const message = JSON.parse(event.data);
    if (!pending.has(message.id)) return;
    const { resolve, reject } = pending.get(message.id);
    pending.delete(message.id);
    message.error ? reject(Error(message.error.message)) : resolve(message.result);
  });
  function call(method, params = {}) {
    return new Promise((resolve, reject) => {
      const id = ++serial;
      pending.set(id, { resolve, reject });
      socket.send(JSON.stringify({ id, method, params }));
    });
  }
  async function evaluate(expression) {
    const result = await call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (result.exceptionDetails) throw Error(result.exceptionDetails.text);
    return result.result.value;
  }
  async function key(key, code, windowsVirtualKeyCode, modifiers = 0) {
    const params = { key, code, windowsVirtualKeyCode, modifiers };
    await call('Input.dispatchKeyEvent', { ...params, type: 'keyDown', text: key === 'Enter' ? '\r' : key === ' ' ? ' ' : '' });
    await call('Input.dispatchKeyEvent', { ...params, type: 'keyUp' });
  }
  const tab = (back = false) => key('Tab', 'Tab', 9, back ? 8 : 0);
  const active = () => evaluate('document.activeElement.id');
  async function reach(id) {
    for (let i = 0; i < 200; i++) {
      if (await active() === id) return;
      await tab();
    }
    throw Error('not keyboard reachable: ' + id);
  }
  async function reachSelector(selector) {
    for (let i = 0; i < 200; i++) {
      if (await evaluate('document.activeElement === document.querySelector(' + JSON.stringify(selector) + ')')) return;
      await tab();
    }
    throw Error('not keyboard reachable: ' + selector);
  }
  async function type(id, value) {
    assert.equal(await active(), id, 'keyboard field order');
    assert.equal(await evaluate('document.activeElement.labels.length > 0'), true, 'field has a label');
    await call('Input.insertText', { text: value });
    await tab();
  }
  await call('Page.navigate', { url: origin });
  async function checkTransportWarning() {
    const visible = await evaluate(`(() => {
      const banner = document.querySelector('#insecure-transport-warning[role="alert"]');
      return !!banner && banner.getClientRects().length > 0 && getComputedStyle(banner).visibility === 'visible' && banner.innerText.includes('HTTP');
    })()`);
    assert.equal(visible, origin.startsWith('http:'), 'plaintext warning matches the browser transport');
  }
  await wait(() => evaluate('document.getElementById("setup-view")?.hidden === false'), 'setup');
  await checkTransportWarning();
  await reach('setup-username');
  await type('setup-username', 'keyboard-admin');
  await type('setup-password', 'correct horse battery staple');
  await type('setup-password-confirm', 'correct horse battery staple');
  await type('setup-token', process.env.GFP_SETUP_TOKEN);
  assert.equal(await active(), 'setup-button');
  await tab(true);
  assert.equal(await active(), 'setup-token', 'reverse tab order');
  await tab();
  await key('Enter', 'Enter', 13);
  await wait(() => evaluate('document.getElementById("login-view")?.hidden === false'), 'login');
  await checkTransportWarning();
  await reach('username');
  await type('username', 'keyboard-admin');
  await type('password', 'correct horse battery staple');
  assert.equal(await active(), 'login-button');
  await key(' ', 'Space', 32);
  await wait(() => evaluate('document.getElementById("app-view")?.hidden === false'), 'authenticated');
  await checkTransportWarning();
  if (origin.startsWith('https:')) {
    const { cookies } = await call('Network.getCookies', { urls: [origin] });
    const session = cookies.find(cookie => cookie.name === '__Host-gfs_session');
    assert.ok(session?.secure && session.httpOnly, 'HTTPS session uses Secure/HttpOnly cookie');
    assert.equal(cookies.some(cookie => cookie.name === 'gfs_insecure_http_session'), false);
    assert.equal(await evaluate('window.isSecureContext'), true);
  }
  const opener = '.library-current > button';
  const dialog = '.share-manager-dialog';
  await wait(() => evaluate('!!document.querySelector(".library-current > button:not(:disabled)")'), 'folder share opener');
  await reachSelector(opener);
  await key('Enter', 'Enter', 13);
  await wait(() => evaluate('document.querySelector(".share-manager-dialog")?.open && !document.querySelector(".share-manager-index-heading button").disabled'), 'share dialog');
  assert.equal(await evaluate('document.querySelector(".share-manager-dialog").contains(document.activeElement)'), true, 'opening moves focus into dialog');
  assert.equal(await evaluate('!!document.getElementById(document.querySelector(".share-manager-dialog").getAttribute("aria-labelledby"))?.textContent.trim()'), true, 'dialog accessible title');
  // Date inputs have multiple internal tab stops; allow a complete traversal
  // while rejecting focus on any background page element.
  for (const reverse of [false, true]) {
    let returned = false;
    await reachSelector(dialog + ' .language-switcher button');
    for (let i = 0; i < 40; i++) {
      await tab(reverse);
      assert.equal(await evaluate('document.activeElement === document.body || document.querySelector(".share-manager-dialog").contains(document.activeElement)'), true, 'modal focus escaped to background');
      if (await evaluate('document.activeElement === document.querySelector(".share-manager-dialog .language-switcher button")')) { returned = true; break; }
    }
    assert.equal(returned, true, 'modal tab cycle must return');
  }
  await key('Escape', 'Escape', 27);
  await wait(() => evaluate('!document.querySelector(".share-manager-dialog").open'), 'Escape closes dialog');
  assert.equal(await evaluate('document.activeElement === document.querySelector(".library-current > button")'), true, 'Escape restores opener focus');
  await key(' ', 'Space', 32);
  await wait(() => evaluate('document.querySelector(".share-manager-dialog").open'), 'Space reopens dialog');
  await reachSelector(dialog + ' .icon-button');
  await key('Enter', 'Enter', 13);
  await wait(() => evaluate('!document.querySelector(".share-manager-dialog").open'), 'close button');
  assert.equal(await evaluate('document.activeElement === document.querySelector(".library-current > button")'), true, 'close button restores opener focus');
  assert.equal(await evaluate('fetch("/assets/keyboard-history").then(r => r.status)'), 204);
  await key('Enter', 'Enter', 13);
  await wait(() => evaluate('document.querySelectorAll(".share-manager-list > li").length === 20 && !!document.querySelector(".share-manager-more:not(:disabled)")'), 'history page');
  await reachSelector('.share-manager-more');
  await key('Enter', 'Enter', 13);
  await wait(() => evaluate('document.querySelectorAll(".share-manager-list > li").length === 21 && !document.querySelector(".share-manager-more")'), 'older history page');
  await reachSelector('.share-manager-form button[type=submit]');
  await key('Enter', 'Enter', 13);
  await wait(() => evaluate('fetch("/assets/keyboard-gate").then(r => r.json()).then(n => n === 1)'), 'pending create reached server');
  await wait(() => evaluate('document.querySelector(".share-manager-dialog .icon-button").disabled'), 'busy state');
  await key('Escape', 'Escape', 27);
  assert.equal(await evaluate('document.querySelector(".share-manager-dialog").open'), true, 'busy Escape must not close');
  await reachSelector('.share-manager-dialog .language-switcher button');
  for (let i = 0; i < 8; i++) {
    await tab();
    assert.equal(await evaluate('document.activeElement === document.body || document.querySelector(".share-manager-dialog").contains(document.activeElement)'), true, 'busy focus remains modal');
  }
  assert.equal(await evaluate('fetch("/assets/keyboard-gate").then(r => r.json())'), 1, 'busy create not duplicated');
  await evaluate('fetch("/assets/keyboard-gate?release").then(r => r.json())');
  await wait(() => evaluate('!document.querySelector(".share-manager-dialog .icon-button").disabled'), 'create settles');
  assert.equal(await evaluate('document.querySelector(".share-manager-create .status-line")?.textContent.trim()'), '分享已创建。关闭此面板前请复制地址。', 'creation status');
  await wait(() => evaluate('!!document.querySelector(".share-manager-capability") && !document.querySelector(".share-manager-dialog .icon-button").disabled'), 'creation finished');
  assert.equal(await evaluate('document.activeElement === document.querySelector(".share-manager-capability")'), true, 'one-time capability receives focus');
  assert.equal(await evaluate('document.querySelectorAll(".share-manager-list > li").length'), 22);
  await reachSelector('.share-manager-capability .button-secondary');
  await evaluate(`(() => {
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined });
    document.addEventListener('copy', event => {
      const field = document.activeElement;
      const expected = document.querySelector('.share-manager-capability output').textContent;
      window.selectionMatched = field instanceof HTMLTextAreaElement && !!field.closest('dialog[open]') &&
        field.value.slice(field.selectionStart, field.selectionEnd) === expected;
      event.preventDefault();
    }, { once: true });
  })()`);
  await key('Enter', 'Enter', 13);
  assert.equal(await evaluate('window.selectionMatched'), true, 'native copy event selects the displayed URL');
  assert.equal(await evaluate('document.activeElement === document.querySelector(".share-manager-capability .button-secondary") && !document.querySelector(".share-manager-dialog textarea")'), true, 'copy restores focus and removes temporary selection');
  await evaluate('delete navigator.clipboard');
  await reachSelector('.share-manager-list > li .button-danger');
  await key('Escape', 'Escape', 27);
  await wait(() => evaluate('!document.querySelector(".share-manager-dialog").open'), 'history Escape');
  assert.equal(await evaluate('document.activeElement === document.querySelector(".library-current > button")'), true, 'history restores opener');
  await reach('logout-button');
  await key('Enter', 'Enter', 13);
  await wait(() => evaluate('document.getElementById("login-view")?.hidden === false'), 'logged out');
  assert.equal(await evaluate('fetch("/auth/session").then(r => r.status)'), 401);
  console.log('KEYBOARD_PASS ' + origin.split(':')[0] + ' ' + size + ' setup/login/logout; share dialog focus cycle, 21-row history paging, pending create Escape fence, one-time URL focus');
} finally {
  socket?.close();
  browser.kill('SIGTERM');
  await exited;
}
