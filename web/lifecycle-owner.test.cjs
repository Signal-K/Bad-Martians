const assert = require('node:assert/strict');
const vm = require('node:vm');
const fs = require('node:fs');
const { webcrypto } = require('node:crypto');
const source = fs.readFileSync(__dirname + '/host.js', 'utf8');
const values = new Map();
const localStorage = {
  getItem: k => values.get(k) ?? null,
  setItem: (k,v) => values.set(k,String(v)),
  removeItem: k => values.delete(k)
};
const key = 'hm.lifecycle.v1', quiz = 'hm.training.knowledge.v1';
function boot(id) {
  if (id) localStorage.setItem('hm.auth', JSON.stringify({token:'test-no-network', record:{id,email:'local@example.invalid'}}));
  const el = {addEventListener(){},classList:{remove(){},add(){}},style:{},querySelector(){return this}};
  const ctx = {localStorage, crypto:webcrypto, HM_CONFIG:{api:''}, location:{origin:'http://local.invalid'}, document:{getElementById(){return el}}, addEventListener(){}, setInterval(){},setTimeout(){},console};
  ctx.window = ctx;
  vm.runInNewContext(source, ctx);
  return ctx.haphazard;
}
let guest = boot(null);
guest.save(key, '{"started":true,"route":"training-lesson","lesson":1}');
guest.save(quiz, '{"motor-count":true}');
let a = boot('owner-A');
assert.equal(a.load('lifecycle_owner'),'owner-A');
assert.equal(JSON.parse(a.load(key)).lesson,1);
assert.equal(JSON.parse(a.load(quiz))['motor-count'],true);
a.save(key,'{"started":true,"route":"training-drill","trial":826}');
a.save(quiz,'{"motor-count":true,"grip-upgrade":true}');
a.emit('account_toggle','{}'); // actual host sign-out
assert.equal(a.load('lifecycle_owner'),'guest');
assert.equal(a.load(key),null);
assert.equal(a.load(quiz),null);
let b = boot('owner-B');
assert.equal(b.load(key),null);
assert.equal(b.load(quiz),null);
b.save(key,'{"started":true,"route":"map"}');
b.save(quiz,'{"chassis-layout":true}');
b.emit('account_toggle','{}');
a=boot('owner-A');
assert.equal(JSON.parse(a.load(key)).trial,826);
assert.equal(JSON.parse(a.load(quiz))['grip-upgrade'],true);
assert.equal(JSON.parse(a.load(quiz))['chassis-layout'],undefined);
console.log('actual host script: guest claim, sign-out clear, two-owner checkpoint/quiz isolation and account A restore passed (synthetic identities, no server)');
