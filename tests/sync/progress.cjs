const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { webcrypto } = require('node:crypto');
const source = fs.readFileSync('web/host.js', 'utf8');
const rows = [];
let offline = false;
function response(body, status = 200) { return { ok: status < 400, status, statusText: '', json: async () => body }; }
async function fetchMock(url, opts = {}) {
  if (offline) throw Error('offline');
  const auth = opts.headers.Authorization;
  const user = auth === 'token-a' ? 'a' : 'b';
  if (url.includes('auth-refresh')) return response({token: auth, record: {id: user, email: user}});
  if (url.includes('auth-with-password')) return response({token: 'token-b', record: {id: 'b', email: 'b'}});
  if (url.includes('/hm_saves/records')) {
    if (!opts.method) return response({items: rows.filter(r => r.user === user).map(r => structuredClone(r)), totalPages: 1});
    const data = JSON.parse(opts.body);
    assert.equal(data.user, user);
    if (opts.method === 'POST') rows.push({...structuredClone(data), id: String(rows.length + 1)});
    else Object.assign(rows.find(r => r.id === url.split('/').pop() && r.user === user), structuredClone(data));
    return response({});
  }
  if (url.includes('/hm_profiles/records')) return response({items: [], totalPages: 1});
  if (url.includes('/hm_leaderboard/records')) return response({items: [{username: 'ann', score: 900, stars: 3, missions: 2}, {username: 'bo', score: 400, stars: 1, missions: 1}], totalPages: 1});
  return response({});
}
function browser(initial = {}) {
  const data = new Map(Object.entries(initial));
  const handlers = {};
  const elements = new Map();
  const element = id => {
    if (!elements.has(id)) elements.set(id, { value: '', hidden: false, textContent: '', classList: {remove(){}, add(){}}, addEventListener: (event, fn) => { handlers[id + ':' + event] = fn; }, showModal() {}, close() {}, focus() {}, select() {} });
    return elements.get(id);
  };
  const context = { window: { HM_CONFIG: {api: 'https://example.test'}, HMProgressSync: require('../../web/progress-sync.js') }, location: {origin: 'https://game.test'},
    localStorage: {getItem: k => data.has(k) ? data.get(k) : null, setItem: (k,v) => data.set(k, String(v)), removeItem: k => data.delete(k)},
    document: {getElementById: element}, crypto: webcrypto, fetch: fetchMock, console: { ...console, warn() {} }, addEventListener(event, fn) { (handlers['window:' + event] ||= []).push(fn); }, setInterval() {}, setTimeout() {}, navigator: {}, URL, URLSearchParams, Blob, FormData, File, Uint8Array };
  vm.runInNewContext(source, context);
  return { bridge: context.window.haphazard, data, handlers, element };
}
const auth = JSON.stringify({token:'token-a', record:{id:'a',email:'a'}});
const wait = async () => { for (let i=0; i<30; i++) await new Promise(r => setImmediate(r)); };
(async () => {
  const ipad = browser({'hm.auth': auth, 'hm.hm.progress': JSON.stringify({levels:{1:{stars:3,best:12,score:90}}, free_retries:2, unlocked_parts:['grip_motor'], daily_salvage:{'2026-12-11':'motor'},daily_rovers:{'2026-12-11':{name:'One'}},scrapbook:{'card-one':{name:'One'}},daily_credits:4, daily_credit_grants:{'2026-12-11':4},daily_completions:{'2026-12-11':{day:'2026-12-11',at:'2026-12-11T21:00:00Z'}}})});
  ipad.bridge.emit('scene', JSON.stringify({name:'map'}));
  assert.equal(ipad.element('acct').hidden, true, 'the map has its own in-game Account button');
  ipad.bridge.emit('scene', JSON.stringify({name:'menu'}));
  assert.equal(ipad.element('acct').hidden, false, 'account control is visible on the mission menu');
  ipad.bridge.emit('scene', JSON.stringify({name:'run'}));
  assert.equal(ipad.element('acct').hidden, true, 'account control stays off the in-game HUD');
  await wait();
  assert.match(ipad.element('acct').textContent, /synced/, 'successful synchronization is visible');
  assert.equal(rows.length, 1, 'legacy progress uploaded');
  const mac = browser({'hm.auth': auth});
  await wait();
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).levels['1'].stars, 3, 'other device restores progress');
  assert.deepEqual(JSON.parse(mac.bridge.load('hm.progress')).unlocked_parts, ['grip_motor'], 'part unlocks sync to another device');
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).daily_credits, 4, 'earned daily credits sync');
  offline = true;
  mac.bridge.save('hm.progress', JSON.stringify({levels:{1:{stars:2,best:15,score:70},2:{stars:1,best:30,score:20}},free_retries:1,unlocked_parts:['grip_motor','wheel'],daily_salvage:{'2026-12-12':'wheel'},daily_rovers:{'2026-12-12':{name:'Two'}},scrapbook:{'card-two':{name:'Two'}},daily_credits:4,daily_credit_grants:{'2026-12-11':2,'2026-12-12':0},daily_completions:{'2026-12-11':{day:'2026-12-12',at:'2026-12-12T08:00:00Z'},'2026-12-12':{day:'2026-12-12',at:'2026-12-12T09:00:00Z'}}}));
  await wait();
  assert.match(mac.element('acct').textContent, /sync pending/, 'offline synchronization is visible');
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).levels['2'].stars, 1, 'offline save kept');
  offline = false;
  for (const handler of mac.handlers['window:online']) handler();
  await wait();
  assert.match(mac.element('acct').textContent, /synced/, 'status recovers after reconnecting');
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).levels['1'].stars, 3, 'merge retains better result');
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).levels['2'].stars, 1, 'merge retains offline result');
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).free_retries, 2, 'legacy retry count remains preserved across an offline merge; unlimited retries never spend it');
  assert.deepEqual(JSON.parse(mac.bridge.load('hm.progress')).unlocked_parts, ['grip_motor', 'wheel'], 'part unlocks merge without duplicates');
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).daily_credits, 4, 'date-keyed grant merges without duplicating credits');
  const ledger=JSON.parse(mac.bridge.load('hm.progress'));
  assert.deepEqual(ledger.daily_completions,{'2026-12-11':{day:'2026-12-11',at:'2026-12-11T21:00:00Z'},'2026-12-12':{day:'2026-12-12',at:'2026-12-12T09:00:00Z'}}, 'first completion survives a cross-device later replay');
  assert.deepEqual(ledger.daily_salvage,{'2026-12-11':'motor','2026-12-12':'wheel'});
  assert.deepEqual(ledger.daily_rovers,{'2026-12-11':{name:'One'},'2026-12-12':{name:'Two'}});
  assert.deepEqual(ledger.scrapbook,{'card-one':{name:'One'},'card-two':{name:'Two'}});
  // what the Account page reads: signed in, synced, with the leaderboard fetched on open
  const account = () => JSON.parse(mac.bridge.load('account'));
  assert.equal(account().signed_in, true, 'account state says signed in');
  assert.equal(account().sync, 'synced', 'account state reports the sync');
  assert.ok(account().last_sync > 0, 'account state carries the last good sync time');
  mac.bridge.emit('account_open', '{}');
  await wait();
  const board = JSON.parse(mac.bridge.load('leaderboard'));
  assert.deepEqual(board.rows.map(r => r.username), ['ann', 'bo'], 'leaderboard is published for the game');
  assert.equal(board.failed, false);
  offline = true;
  mac.bridge.emit('account_open', '{}');
  await wait();
  assert.equal(JSON.parse(mac.bridge.load('leaderboard')).rows.length, 2, 'offline keeps the last leaderboard');
  assert.equal(JSON.parse(mac.bridge.load('leaderboard')).failed, true, 'offline marks the board stale');
  offline = false;
  mac.bridge.emit('account_toggle', '{}'); // Sign out on the Account page
  assert.equal(mac.element('acct').textContent, 'Sign in to sync');
  assert.equal(account().signed_in, false, 'account state says signed out');
  assert.equal(account().sync, 'guest', 'signed out reads as a guest');
  assert.equal(mac.bridge.load('hm.progress'), null, 'sign out hides account save');
  mac.element('email').value = 'b'; mac.element('pw').value = 'password';
  await mac.handlers['form:submit']({preventDefault(){}, submitter:{value:'signin'}});
  await wait();
  // Current hydration creates an empty normalized progress object for a new
  // account. Assert the data is isolated, not that the storage key is absent.
  const freshAccount = JSON.parse(mac.bridge.load('hm.progress') || '{}');
  for (const key of ['levels', 'labels', 'training_verified', 'training_trials', 'claimed_missions', 'daily_completions', 'daily_rovers', 'scrapbook', 'daily_salvage', 'daily_credit_grants']) {
    assert.deepEqual(freshAccount[key] || {}, {}, 'another account cannot see previous ' + key);
  }
  assert.equal(freshAccount.free_retries || 0, 0);
  assert.equal(freshAccount.daily_credits || 0, 0);
  assert.deepEqual(freshAccount.unlocked_parts || [], []);
  assert.equal(account().signed_in, true);
  // signed in as b: the page button opens the Account page instead of signing out
  const opened = [];
  mac.bridge.open = name => opened.push(name); // the wasm host provides this
  mac.handlers['acct:click']();
  assert.deepEqual(opened, ['account'], 'clicking the account button while signed in opens the Account page');
  assert.equal(account().signed_in, true, 'opening the Account page does not sign out');
  mac.bridge.emit('account_toggle', '{}'); // Sign out on the Account page
  mac.bridge.save('hm.progress', JSON.stringify({levels:{3:{stars:1,best:40,score:10}}}));
  await mac.handlers['form:submit']({preventDefault(){}, submitter:{value:'signin'}});
  await wait();
  assert.equal(JSON.parse(mac.bridge.load('hm.progress')).levels['3'].stars, 1, 'guest play is adopted at sign in');
  console.log('account progress sync scenarios passed');
})().catch(e => { console.error(e); process.exitCode = 1; });
