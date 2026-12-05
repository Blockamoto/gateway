'use strict';
// Run against a local preview. Browser preferences stay in a disposable context.
const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function main() {
  const base = new URL(process.argv[2]);
  assert.equal(base.hostname, '127.0.0.1');
  const browser = await chromium.launch({channel: process.env.GATEWAY_TEST_BROWSER || 'msedge'});
  try {
    const page = await browser.newPage({viewport:{width:1440,height:850}});
    page.setDefaultTimeout(6000);
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    const close = page.getByRole('button',{name:'Close Explorer',exact:true});
    const open = page.getByRole('button',{name:'Open Explorer',exact:true});
    const viewport = page.locator('#workspace-viewport');
    const divider = page.locator('#workspace-viewport-divider');
    const table = page.getByRole('table',{name:'Blocks',exact:true});
    const visibleSheet = page.locator('.sheet-scroll').filter({has:table});
    const width = async locator => Math.round((await locator.boundingBox()).width);
    await page.goto(new URL('/indexes?embedded=1#table',base).href);
    await table.waitFor();
    const collapse=page.getByRole('button',{name:'Collapse index tracks',exact:true});
    if(await collapse.isVisible())await collapse.click();
    await page.setViewportSize({width:1230,height:850});
    await page.locator('.sheet-page-status').filter({hasText:'of'}).first().waitFor();
    const bar=page.locator('.sheet-listing > .sheet-footer').first();
    const dimensions=await bar.evaluate(node=>[node.clientWidth,...[...node.querySelectorAll('strong,.sheet-page-status,button:not([hidden])')].map(b=>b.getBoundingClientRect().y+b.getBoundingClientRect().height/2)]);
    const [toolbarWidth,...centers]=dimensions;
    console.log('Controls at',toolbarWidth,'px',centers);
    if(toolbarWidth>=720)assert(Math.max(...centers)-Math.min(...centers)<4);
    await page.setViewportSize({width:1440,height:850});
    await divider.press('ArrowLeft');
    const split = await width(viewport), before = await width(visibleSheet);
    await close.click();
    await open.waitFor();
    assert.equal(await viewport.isVisible(),false);
    assert.equal(await divider.isVisible(),false);
    async function checkEdge(){
      const upper=await page.locator('.timeline-upper-workspace').boundingBox(),tab=await open.boundingBox();
      assert.ok(tab.width>=28&&tab.width<=36);
      assert.ok(Math.abs(upper.x+upper.width-tab.x-tab.width)<1);
      assert.ok(Math.abs(upper.y-tab.y)<1&&Math.abs(upper.height-tab.height)<1);
      assert.equal(await page.locator('.timeline-pane-heading #workspace-explorer-open').count(),0);
    }
    await checkEdge();
    assert.ok(await width(visibleSheet) + await width(open) > before + split - 5);
    assert.ok(await page.locator('#timeline-editor').isVisible());
    console.log('Table width',before,'to',await width(visibleSheet));
    await page.reload();
    await open.waitFor();
    await page.getByRole('tab',{name:'Recipes',exact:true}).click();
    assert.equal(await open.isVisible(),false);
    await page.getByRole('tab',{name:'Table',exact:true}).click();
    await open.press('Enter');
    await close.waitFor();
    assert.ok(Math.abs(await width(viewport)-split)<=1);
    await page.reload();
    await close.waitFor();
    await page.setViewportSize({width:430,height:750});
    await close.click();
    await checkEdge();
    await open.click();
    await close.waitFor();
    assert.deepEqual(errors,[]);
    console.log('Explorer persistence, tab switching, split restoration and narrow layout passed');
  } finally { await browser.close(); }
}
main().catch(error=>{console.error(error);process.exitCode=1;});
