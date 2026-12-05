'use strict';
// Run against a local preview. Sidebar preferences stay in a disposable context.
const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function main() {
  const base = new URL(process.argv[2]);
  assert.equal(base.hostname, '127.0.0.1');
  const browser = await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER || 'msedge'});
  try {
    const page = await browser.newPage({viewport:{width:1440,height:960}, reducedMotion:'reduce'});
    page.setDefaultTimeout(18000);
    const later=page.locator('#gateway-setup[open] #setup-close');
    await page.addLocatorHandler(later,()=>later.click());
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const names = ['Overview','Table','Details','Recipes','Alchemy','Track inspector','Peers','Settings'];
    const workspace = page.frameLocator('#indexes-module');
    const sidebar = workspace.locator('#timeline-inspector .timeline-pane-tabs[role=tablist][aria-orientation=vertical]');
    const tabs = sidebar.getByRole('tab');
    const toggle = workspace.locator('#workspace-sidebar-toggle');
    const table = workspace.getByRole('table',{name:'Blocks',exact:true});
    const logo = page.locator('.topbar .brand');
    const width = async () => (await sidebar.boundingBox()).width;

    async function checkShell() {
      assert.equal(await page.locator('.topbar:visible').count(),1);
      assert.equal(await workspace.locator('.topbar:visible, .index-top:visible, .brand:visible').count(),0);
      assert.equal(await page.locator('.sidebar:visible, .nav-item:not(.brand):visible').count(),0);
      assert.ok(await logo.isVisible());
      const bar = await page.locator('.topbar').boundingBox();
      assert.ok(bar.height<=48,'Compact shared topbar');
      const controls = page.locator('.topbar .brand:visible, .topbar input:visible, .topbar button:visible');
      for (const control of await controls.all()) {
        const box = await control.boundingBox();
        assert.ok(Math.abs(box.y+box.height/2-bar.y-bar.height/2)<5,'Topbar controls share one row');
      }
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth<=innerWidth),'No shell overflow');
    }

    async function checkTabs() {
      assert.equal(await tabs.count(),names.length);
      for (const [i,name] of names.entries()) {
        const tab = tabs.nth(i);
        assert.ok(await tab.and(sidebar.getByRole('tab',{name,exact:true})).isVisible(),name);
        assert.ok(await tab.locator('svg').first().isVisible(),name+' icon');
        assert.ok((await tab.getAttribute('title'))?.includes(name),name+' tooltip');
      }
    }
    async function checkActive(name) {
      const selected = sidebar.getByRole('tab',{name,exact:true,selected:true});
      await selected.waitFor();
      assert.equal(await sidebar.getByRole('tab',{selected:true}).count(),1);
      const panel = workspace.locator('#'+await selected.getAttribute('aria-controls'));
      await panel.waitFor();
      const rail = await sidebar.boundingBox(), content = await panel.boundingBox();
      assert.ok(content.x >= rail.x+rail.width-1 && content.x < page.viewportSize().width,name+' panel beside sidebar');
    }

    await page.goto(new URL('/indexes#table',base).href);
    await page.waitForURL(new URL('/#table',base).href);
    await table.waitFor();
    await checkShell();
    await checkActive('Table');
    await checkTabs();
    assert.equal(await toggle.getAttribute('aria-expanded'),'false','Fresh wide screen starts with icons');
    const initialWidth = await width();
    await toggle.click();
    assert.equal(await toggle.getAttribute('aria-expanded'),'true');
    await page.reload();
    await table.waitFor();
    assert.equal(await toggle.getAttribute('aria-expanded'),'true','Explicit expansion survives reload');
    const rail = await sidebar.evaluate(node => node.getBoundingClientRect().toJSON());
    assert.ok(rail.width > initialWidth);
    const boxes = await tabs.evaluateAll(nodes => nodes.map(node => node.getBoundingClientRect().toJSON()));
    for (let i=1;i<boxes.length;i++) assert.ok(boxes[i].top >= boxes[i-1].bottom-1,names[i]+' follows '+names[i-1]);
    assert.ok(boxes.at(-2).top-boxes.at(-3).bottom > boxes.at(-1).top-boxes.at(-2).bottom,'Peers and Settings form a separate group');
    assert.ok(rail.y+rail.height-boxes.at(-1).bottom < boxes.at(-1).height,'Settings sits at the bottom');

    assert.equal(await toggle.getAttribute('aria-expanded'),'true');
    await toggle.click();
    assert.equal(await toggle.getAttribute('aria-expanded'),'false');
    await tabs.first().click({trial:true}); // Wait for the resized tab to be stable.
    const compact = await width();
    assert.ok(compact < rail.width,'Collapsing reduces sidebar width');
    await page.reload();
    await table.waitFor();
    assert.equal(await toggle.getAttribute('aria-expanded'),'false');
    assert.ok(Math.abs(await width()-compact)<1,'Compact width survives reload');
    await checkTabs();

    for (const [key,name] of [['ArrowDown','Details'],['ArrowUp','Table'],['End','Settings'],['Home','Overview'],['ArrowDown','Table']]) {
      await sidebar.getByRole('tab',{selected:true}).press(key);
      await checkActive(name);
      assert.ok(await sidebar.getByRole('tab',{selected:true}).evaluate(node => node===document.activeElement),key+' moves focus');
    }
    await logo.click();
    await checkActive('Overview');
    await sidebar.getByRole('tab',{name:'Table',exact:true}).click();
    await page.setViewportSize({width:390,height:844});
    await checkShell();
    await checkTabs();
    await checkActive('Table');
    await table.waitFor();
    await sidebar.getByRole('tab',{name:'Recipes',exact:true}).click();
    await checkActive('Recipes');
    await workspace.locator('#recipe-editor').waitFor();
    await sidebar.getByRole('tab',{name:'Recipes',exact:true}).press('ArrowDown');
    await checkActive('Alchemy');
    await workspace.locator('#workspace-alchemy-panel').getByRole('heading',{name:'Alchemy',exact:true}).waitFor();
    assert.equal(await workspace.locator('#workspace-viewport').isVisible(),false);
    await page.waitForURL(new URL('/?resolve=alchemy.gateway',base).href);
    await page.reload();
    await checkActive('Alchemy');
    await sidebar.getByRole('tab',{name:'Alchemy',exact:true}).press('ArrowUp');
    await checkActive('Recipes');
    assert.ok(await sidebar.evaluate(node => node.ownerDocument.documentElement.scrollWidth<=innerWidth),'No horizontal workspace overflow');
    await page.goto(new URL('/indexes?height=12#table',base).href);
    await table.locator('tr[data-position="12"]').first().waitFor();
    assert.equal(await page.locator('#address').inputValue(),'12.bitcoin');
    await logo.click();
    await checkActive('Overview');
    await page.goBack();
    await checkActive('Table');
    await table.locator('tr[data-position="12"]').first().waitFor();
    assert.equal(await page.locator('#address').inputValue(),'12.bitcoin');
    assert.deepEqual(errors,[]);
    console.log('Sidebar order, icons, grouping, persistence, keyboard navigation and narrow layout passed');
  } finally { await browser.close(); }
}
main().catch(error=>{console.error(error);process.exitCode=1;});
