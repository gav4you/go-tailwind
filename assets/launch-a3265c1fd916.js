class D{constructor(a,o,n,c){this.a=a;this.o=o;this.n=n;this.c=c}toJSON(){return this===B?null:this.a.slice(this.o,this.o+this.n)}}const H=(s,v,z,dup,set)=>{const n=s.n+v.length;if(!v.length)return s;if(n<=s.c){for(let i=0,k=s.o+s.n;i<v.length;i++,k++)set&&s.a[k]?set(s.a[k],v[i]):s.a[k]=v[i];return new D(s.a,s.o,n,s.c)}const a=s.a.slice(s.o,s.o+s.n);if(dup)for(let i=0;i<a.length;i++)a[i]=dup(a[i]);for(const x of v)a.push(x);return new D(a,0,n,N(n,s.c,z))};const I=(k,a,b,u)=>{if(k>2&&!b)M("integer divide by zero");a=BigInt(a);b=BigInt(b);return O(k?k==1?a-b:k==2?a*b:k==3?a/b:a%b:a+b,u)};const J=(a,b,u)=>{if(typeof a=="number"&&typeof b=="number"){const n=a-b;if(Number.isSafeInteger(n)&&!(u&&n<0))return n}return I(1,a,b,u)};const K=(s,dup)=>{const v=s.a.slice(s.o,s.o+s.n);return dup?v.map(x=>dup(x)):v};const L=a=>new D(a,0,a.length,a.length);const M=m=>{throw Error(m)};const N=(n,c,z)=>{let r=n>2*c?n:2*c;if(n<=2*c&&c>255)for(r=c;(r+=r+768>>2)<n;);const w=Math.abs(z),b=r*w,h=z<0&&b>512?8:0;return b?Math.floor((b>32760?Math.ceil(b/8192)*8192:$j.find(x=>x>=b+h)-h)/w):n};const O=(n,u)=>{n=u?BigInt.asUintN(64,n):BigInt.asIntN(64,n);const x=Number(n);return Number.isSafeInteger(x)?x:n};function P(){return{Classes:B,Sheets:B}}function Q(){return{Data:"",Setup:P(),Sheet:0,Choice:0,Front:0,Waiting:false,Copied:""}}function R(){return{effects:B}}function S(o){return{...o,Op:o.Op}}function C(){return{Op:"",ID:"",Name:"",Text:"",Num:0,On:false,List:B}}function T(){return{Name:"",ID:"",Value:"",Num:0,OK:false,Status:0,Body:""}}function A(a,b){a.effects=H(a.effects,[S(b)],-104);}function U(a){let b=a.effects;a.effects=B;return b;}function F(a,b,c){A(a,{...C(),Op:"text",ID:b,Text:c});}function E(a,b,c,d){A(a,{Op:"attr",ID:b,Name:c,Text:d,Num:0,On:true,List:B});}function V(a,b,c){A(a,{...C(),Op:"enable",ID:b,On:c});}function W(a,b){A(a,{...C(),Op:"cancel",ID:b});}function X(a,b,c){A(a,{...C(),Op:"after",ID:b,Num:c});}function Y(a,b,c){A(a,{...C(),Op:"clipboard.copy",ID:b,Name:c});}function Z(a,b,c,d){A(a,{Op:"scroll.to",ID:b,Name:c,Text:"",Num:d,On:false,List:B});}function $a(a,b){let c="";let d="";c="stage-0";if(a===1){c="stage-1";}if(b){return[c,"absolute inset-0 size-full"];}return[c,"absolute inset-0 size-full invisible"];}function $b(a,b,c){a.Data=c.Data;let d=0;let e=15;a.Sheet=d;a.Choice=e;for(let g=0,f=$i;g<f.n;g++){let h=f.a[f.o+g];V(b,h,true);}Z(b,"css","css-start",120);}function $c(a,b,c){if(c.Failed){F(b,"same","This part of the page did not load: "+c.Reason+". Press again to try once more.");}}function $d(a,b,c){let d=J(1,a.Front);let [e,f]=$a(d,true);if(!a.Waiting||c.ID!==e){return;}E(b,e,"class",f);[e,f]=$a(a.Front,false);E(b,e,"class",f);let g=d;let h=false;a.Front=g;a.Waiting=h;}function $e(a,b,c){E(b,"menu","popover","manual");E(b,"menu","popover","auto");}function $f(a,b,c){if(c.Value!==""){Y(b,"copied",c.Value);}}function $g(a,b,c){if(a.Copied!==""&&a.Copied!==c.ID){G(b,a.Copied,"Copy","Copy the command");}a.Copied=c.ID;if(c.OK){G(b,c.ID,"Copied","Copied");}else{G(b,c.ID,"Selected","Selected");}W(b,"again");X(b,"again",1800);}function $h(a,b,c){G(b,a.Copied,"Copy","Copy the command");a.Copied="";}function G(a,b,c,d){F(a,b+"-copy",c);E(a,b+"-copy","aria-label",d);}const B=new D([],0,0,0);let $i=L(["version-0","version-1","class-0","class-1","class-2","class-3","class-4","class-5","class-6","class-7","command-0-copy","command-1-copy","command-2-copy"]);const $j=(()=>{let n=0;const f=(k,s)=>[...s].map(c=>n+=k*parseInt(c,36));return[...f(8,"111122222222222222444444448888"),...f(128,"11111122233125646321aa245ba6gg5bamlbw")]})();((state,browser)=>((p) => {
const config = JSON.parse(document.getElementById("goweb").textContent);
const actions = new Map(p.actions.map((a) => [a[0], a]));
const features = {};
const pending = new Map();
const queue = [];
let running = false;
let stopped = false;
const text = (s) => (s.toWellFormed ? s.toWellFormed() : new TextDecoder().decode(new TextEncoder().encode(s)));
const find = (id) => {
const e = document.getElementById(id);
if (!e) throw Error("the page has no element " + id);
return e;
};
const run = (job) => {
queue.push(job);
if (running) return;
running = true;
while (queue.length && !stopped) {
try {
queue.shift()();
} catch (e) {
stopped = true;
console.error(e);
for (const name of pending.keys()) drop(name);
document.getElementById("goweb-stopped")?.removeAttribute("hidden");
}
}
running = false;
};
const step = (f, name, x) => {
f(p.state, p.browser, x);
const list = p.take();
if (config.trace) dispatchEvent(new CustomEvent("goweb", { detail: [name, x, list, p.state] }));
for (const e of list) {
if (!effects[e.Op]) throw Error("no adapter for " + e.Op);
e.Num = Number(e.Num); // more than 2^53 is a BigInt in translated code
effects[e.Op](e);
}
};
const fire = (name, x) =>
run(() => {
const a = actions.get(name);
if (!a) return;
const event = Object.assign(p.event(), { Name: name, OK: true }, x);
if (typeof a[1] != "string") return step(a[1], name, event);
const f = (features[a[1]] ||= { name: a[1], waiting: [], tries: 0 });
if (f.actions) return step(f.actions[name], name, event);
f.waiting.push(event);
if (p.loading) step(p.loading, "loading", { Feature: f.name, Failed: false, Reason: "" });
if (!f.busy) load(f);
});
const load = async (f) => {
const address = config.modules[f.name];
const url = new URL(address + (f.tries ? "?retry=" + f.tries : ""), document.baseURI).href;
const integrity = JSON.parse(document.querySelector("script[type=importmap]").textContent).integrity[address];
f.busy = true;
let timer;
try {
const late = new Promise((_, no) => (timer = setTimeout(no, 20000, Error("no reply in time"))));
if (f.tries++) await Promise.race([fetch(url, { integrity }), late]);
const link = document.createElement("link");
const checked =
link.relList.supports("modulepreload") &&
new Promise((yes, no) => {
link.rel = "modulepreload";
link.integrity = integrity;
link.href = url;
link.onload = yes;
link.onerror = () => no(Error("the download failed"));
document.head.append(link);
});
await Promise.race([checked, late]);
const module = (await Promise.race([import(url), late])).default(p.shared);
add(module.adapters);
f.actions = module.actions;
run(() => {
for (const x of f.waiting.splice(0)) fire(x.Name, x);
});
} catch (e) {
run(() => {
if (f.waiting.splice(0).length && p.loading) step(p.loading, "loading", { Feature: f.name, Failed: true, Reason: e.message });
});
}
clearTimeout(timer);
f.busy = false;
};
const later = (f, ms) => {
let timer;
const wait = () => {
const now = Math.min(ms, 2 ** 31 - 1);
ms -= now;
timer = setTimeout(ms ? wait : f, now);
};
wait();
return () => clearTimeout(timer);
};
const hold = (name, stop) => {
const set = pending.get(name) || pending.set(name, new Set()).get(name);
set.add(stop);
return () => set.delete(stop);
};
const drop = (name) => {
const set = pending.get(name) || [];
pending.delete(name);
for (const stop of set) {
set.delete(stop);
stop();
}
for (const f of Object.values(features)) f.waiting = f.waiting.filter((x) => x.Name != name);
};
const request = (e, init) => {
const abort = new AbortController();
const wanted = hold(e.ID, () => abort.abort());
let slow = false;
const stop = later(() => {
slow = true;
abort.abort();
}, e.Num);
const reply = (x) => {
stop();
if (wanted()) fire(e.ID, x);
};
fetch(e.Name, { ...init, signal: abort.signal })
.then(async (r) => reply({ OK: r.ok, Status: r.status, Body: text(await r.text()) }))
.catch((x) => reply({ OK: false, Body: slow ? "no reply in time" : x.message }));
};
const effects = {
text: (e) => {
const x = find(e.ID);
if (x.textContent != e.Text) x.textContent = e.Text;
},
value: (e) => (find(e.ID).value = e.Text),
attr: (e) => (e.On ? find(e.ID).setAttribute(e.Name, e.Text) : find(e.ID).removeAttribute(e.Name)),
show: (e) => (find(e.ID).hidden = !e.On),
enable: (e) => (find(e.ID).disabled = !e.On),
focus: (e) => find(e.ID).focus(),
add: (e) => (find(e.ID).appendChild(document.createElement(e.Name)).id = e.Text),
empty: (e) => find(e.ID).replaceChildren(),
save: (e) => {
try {
localStorage.setItem(config.key, e.Text);
} catch (x) {
fire("saved", { OK: false, Body: x.message });
}
},
forget: () => {
try {
localStorage.removeItem(config.key);
} catch {}
},
fetch: (e) => request(e, e.On ? { cache: "reload" } : {}),
put: (e) => request(e, { method: "PUT", keepalive: true, body: e.Text, headers: { "Content-Type": "application/json" } }),
cancel: (e) => drop(e.ID),
fire: (e) => fire(e.ID, {}),
after: (e) => {
const wanted = hold(e.ID, later(() => wanted() && fire(e.ID, {}), e.Num));
},
};
const leaving = [];
addEventListener("pagehide", () => leaving.forEach((f) => f()));
const add = (list) => {
for (const make of list) Object.assign(effects, make({ find, fire, text, leaving }));
};
add(p.adapters);
for (const [name, , on, id, keys] of p.actions) {
if (!on) continue;
(id ? find(id) : window).addEventListener(on, (e) => {
const x = { ID: id || "" };
const t = e.target;
if (on == "storage") {
if (e.key != config.key) return;
x.Value = text(e.newValue || "");
} else if (e.key) {
x.Value = e.key == " " ? "Space" : text(e.key);
if (keys) {
if (e.ctrlKey || e.metaKey || e.altKey || !keys.split(" ").includes(x.Value)) return;
e.preventDefault();
}
} else if (on == "click") {
const b = t.closest("[value]");
if (b) Object.assign(x, { ID: b.id, Value: String(b.value) }); // that of an <li> is a number
} else if (on == "submit") {
e.preventDefault();
} else if (on == "visibilitychange") {
x.Value = document.visibilityState;
} else if (t.currentTime >= 0) {
x.Num = Math.round(t.currentTime * 1000);
} else if (typeof t.value == "string") {
x.Value = text(t.value);
if (t.type == "checkbox") x.OK = t.checked;
}
fire(name, x);
});
}
let Saved = "";
let Blocked = false;
try {
localStorage.setItem("goweb?", "");
localStorage.removeItem("goweb?");
Saved = text(localStorage.getItem(config.key) || "");
} catch {
Blocked = true;
}
const Visit = [...crypto.getRandomValues(new Uint8Array(9))].map((n) => (n % 36).toString(36)).join("");
run(() => step(p.open, "open", { Data: document.getElementById("goweb-data").textContent, Saved, Blocked, Visit }));
})({state,browser,event:()=>(T()),take:()=>K(U(browser)),open:$b,loading:$c,actions:[["class","wind","click","classes"],["version","wind","click","versions"],["loaded",$d,"load","stage-0"],["loaded too",$d,"load","stage-1"],["copy",$f,"click","commands"],["copied",$g],["again",$h],["chosen",$e,"click","menu-list"],["left",$e,"focusin","page"],["back",$e,"focusin","bar"]],adapters:[({ find }) => ({
"scroll.to": (e) => {
const box = find(e.ID);
box.scrollTop += find(e.Name).getBoundingClientRect().top - box.getBoundingClientRect().top - e.Num;
},
}),({ find, fire }) => ({
"clipboard.copy": (e) => {
const x = find(e.Name);
const refused = (Body) => {
getSelection().selectAllChildren(x);
fire(e.ID, { ID: x.id, OK: false, Body });
};
if (!navigator.clipboard) return refused("there is no clipboard for this page");
navigator.clipboard.writeText(x.textContent).then(
() => fire(e.ID, { ID: x.id }),
(why) => refused(why.message),
);
},
})],shared:{$Slice:D,$append:H,$big:I,$dif:J,$items:K,$list:L,$panic:M,$room:N,$wrap:O,web$Effect$zero:C,web$Browser$Do:A,web$Browser$SetText:F,web$Browser$SetAttr:E,scroll$To:Z,launch$Frame:$a,$nil:B}}))(Q(),R());
