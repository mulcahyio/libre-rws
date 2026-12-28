const {chromium}=require('playwright');(async()=>{const b=await chromium.launch();const o=process.argv[2];
const x=await b.newContext({viewport:{width:1100,height:760},deviceScaleFactor:2});const p=await x.newPage();const u='http://127.0.0.1:18095';
const errs=[];p.on('console',m=>errs.push(m.text()));p.on('pageerror',e=>errs.push(String(e)));
const login=async()=>{await p.goto(u+'/login');await p.fill('#password','correct horse battery');await p.click('button[type=submit]')};
const vis=async()=>await p.locator('[role=alertdialog]').count();
await login();console.log('after login',await vis(),'focus:',await p.evaluate(()=>document.activeElement.textContent.trim()));
await p.screenshot({path:o+'/popup.png'});
const seen=[];for(let i=0;i<6;i++){await p.keyboard.press('Tab');seen.push(await p.evaluate(()=>document.activeElement.textContent.trim().slice(0,20)))}console.log('tab order',seen);
let blocked=false;try{await p.click('header nav a >> nth=1',{timeout:1500})}catch{blocked=true}console.log('page behind blocked',blocked);
const [d]=await Promise.all([x.waitForEvent('page'),p.click('text=Read Risk Document')]);await d.waitForLoadState();console.log('doc url',d.url(),'rows',await d.locator('td.nowrap').count(),'popup still open',await vis());
await d.screenshot({path:o+'/document.png',fullPage:true});await d.close();
await p.click('button:has-text("Close")');console.log('after close',await vis());await login();console.log('next login',await vis());
await p.click('button:has-text("Accept")');console.log('after accept',await vis());await login();console.log('login after accept',await vis());
await p.setViewportSize({width:360,height:640});await x.clearCookies();await login();await p.screenshot({path:o+'/phone.png'});console.log('console',errs);
await b.close()})()
