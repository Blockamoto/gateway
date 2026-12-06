'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const root = path.resolve(__dirname, '..');
const read = p => fs.readFileSync(path.join(root,p),'utf8');
const html = read('ui/shell/index.html');
const app = read('ui/shell/app.js');
const workspace = read('ui/shell/workspace.js');
const resources = read('ui/shell/workspace-resources.js');
const indexes = read('ui/shell/indexes.html');

const topbar = html.match(/<header class="topbar">([\s\S]*?)<\/header>/)?.[1] || '';
assert.doesNotMatch(html, /<aside class="sidebar"/);
const routes = [...topbar.matchAll(/<[^>]*class="[^"]*\bnav-item\b[^>]*data-route="([^"]+)"/g)].map(m=>m[1]);
assert.deepEqual(routes, ['.gateway']);
assert.match(topbar, /class="brand nav-item"[^>]*data-route="\.gateway"/, 'Gateway mark owns Home navigation');
assert.match(html, /id="address-form"/, 'one persistent address bar remains in the shell');
assert.equal((html.match(/id="address-form"/g)||[]).length, 1, 'shell must have exactly one address bar');
assert.match(topbar, /id="updates-status"[^>]+data-route="settings\.gateway"/, 'update action opens Settings');
assert.match(html, /data-route="peers\.gateway">Manage connections/, 'connection management remains reachable from status');
for (const address of ['.gateway','home.gateway','gateway.gateway','bitcoin.gateway','indexes.gateway','storage.gateway','activity.gateway','sync.gateway','settings.gateway','peers.gateway']) {
  assert.ok(indexes.includes("'"+address+"'"), address+' remains resolvable from the workspace');
}
assert.match(app,/gateway:workspace-visibility/);
assert.match(resources,/addToolPane\('indexes','Overview'/);
assert.match(resources,/\['peers','Peers'\]/);
assert.match(resources,/\['settings','Settings'\]/);
assert.match(indexes,/GatewayIndexTransport\.visibleSnapshot\(result\)/);
assert.doesNotMatch(workspace,/\/api\/v1\/index\/status|id="home-state"/,'embedded services must not start another Home status loop');
console.log('PASS shell navigation, contextual service links, aliases and a single workspace status owner');
