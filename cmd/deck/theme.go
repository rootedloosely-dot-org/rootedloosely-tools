package main

// Aether tokens, from car-piggy (templates/palette/aether.json and
// aether-paper.json, the same source `cmd/palette` generates from). Dark is
// the screen theme; the paper theme carries print:true, so it is what the deck
// and handout use on paper.
const aetherDark = `
--bg:#12100C;--surface:#1C1810;--raised:#2A2416;--border:#3A3220;
--text:#F7F0E6;--secondary:#b7b2aa;--label:#B5A585;--meta:#998c70;
--accent:#F5A623;--focus:#5BC8E8;--note:#ffda6e;--caution:#F2635F;
--font-display:'EB Garamond',Georgia,'Iowan Old Style',serif;
--font-body:'Karla',ui-sans-serif,-apple-system,'Segoe UI',sans-serif;
--font-mono:'JetBrains Mono',ui-monospace,Menlo,Consolas,monospace;
color-scheme:dark;`

const aetherLight = `
--bg:#FAF6EE;--surface:#F3ECDF;--raised:#EBE2D0;--border:#DCD0B8;
--text:#1C1810;--secondary:#3A3324;--label:#6A5F49;--meta:#585030;
--accent:#6c4202;--focus:#005f78;--note:#0C627F;--caution:#B3261E;
--font-display:'EB Garamond',Georgia,serif;
--font-body:'Karla',ui-sans-serif,-apple-system,sans-serif;
--font-mono:'JetBrains Mono',ui-monospace,Menlo,monospace;
color-scheme:light;`

const deckCSS = `
:root{` + aetherDark + `}
*{box-sizing:border-box}
html,body{margin:0;height:100%;background:var(--bg);color:var(--text);font-family:var(--font-body)}
#stage{position:fixed;inset:0;display:flex;align-items:center;justify-content:center;overflow:hidden}
.slide{width:1280px;height:720px;flex:none;background:var(--bg);color:var(--text);
display:none;flex-direction:column;justify-content:center;position:relative;overflow:hidden;
padding:64px 72px;border:1px solid var(--border)}
.slide.active{display:flex}
html:not(.js) .slide:first-of-type{display:flex}
.slide::before{content:"";position:absolute;inset:0 0 auto 0;height:6px;
background:linear-gradient(90deg,var(--accent),var(--note))}
.slide h1{font-family:var(--font-display);font-weight:400;font-size:78px;line-height:1.04;
margin:.1em 0 .22em;letter-spacing:-.01em;color:var(--text)}
.slide h2{font-family:var(--font-display);font-weight:400;font-size:52px;line-height:1.12;
margin:.1em 0 .3em;color:var(--text)}
.slide h3{font-family:var(--font-mono);font-size:18px;font-weight:400;letter-spacing:.18em;
text-transform:uppercase;color:var(--accent);margin:0 0 .5em}
.slide h4{font-family:var(--font-display);font-size:34px;margin:.1em 0 .4em;color:var(--secondary)}
.slide p,.slide li{font-size:29px;line-height:1.5;margin:.45em 0;max-width:58ch;color:var(--text)}
.slide ul,.slide ol{margin:.4em 0;padding-left:1.2em}
.slide li::marker{color:var(--accent)}
.slide strong{color:var(--accent);font-weight:700}
.slide em{color:var(--note);font-style:italic}
.slide code{font-family:var(--font-mono);font-size:.82em;background:var(--raised);
color:var(--note);padding:.08em .38em;border-radius:4px}
.slide blockquote{margin:.5em 0;padding:.15em 0 .15em 1.1em;border-left:6px solid var(--focus);
font-family:var(--font-display);font-size:40px;line-height:1.26;max-width:34ch;color:var(--text)}
.slide table{border-collapse:collapse;width:100%;font-size:25px;margin:.5em 0}
.slide th{font-family:var(--font-mono);font-size:16px;letter-spacing:.08em;text-transform:uppercase;
color:var(--label);text-align:left;padding:12px 16px;border-bottom:1px solid var(--border)}
.slide td{text-align:left;vertical-align:top;padding:12px 16px;border-bottom:1px solid var(--border)}
.slide-stats h1{font-size:150px;color:var(--focus)}
.slide-highlight::before{background:linear-gradient(90deg,var(--focus),var(--caution))}
.slide-highlight h1{color:var(--focus)}
#hud{position:fixed;right:18px;bottom:16px;font:600 13px var(--font-mono);color:var(--secondary);
background:var(--raised);border:1px solid var(--border);padding:5px 11px;border-radius:99px}
#hint{position:fixed;left:18px;bottom:16px;font:400 12px var(--font-body);color:var(--label)}
#stamp{position:fixed;left:50%;transform:translateX(-50%);bottom:16px;
font:400 12px var(--font-mono);letter-spacing:.08em;color:var(--label)}
@media print{
:root{` + aetherLight + `}
@page{size:33.867cm 19.05cm;margin:0}
html,body{background:var(--bg);height:auto;-webkit-print-color-adjust:exact;print-color-adjust:exact}
#stage{position:static;display:block;overflow:visible;height:auto}
.slide{display:flex!important;transform:none!important;margin:0;border:0;box-shadow:none;
break-inside:avoid;page-break-inside:avoid;break-after:page;page-break-after:always}
.slide:last-child{break-after:auto;page-break-after:auto}
#hud,#hint{display:none}
}
`

const handoutCSS = `
:root{` + aetherLight + `}
*{box-sizing:border-box}
body{margin:0;background:var(--raised);color:var(--text);font-family:var(--font-body)}
.page{width:8.5in;min-height:11in;margin:24px auto;background:var(--bg);padding:.9in .9in 1in}
.page h1{font-family:var(--font-display);font-size:30px;line-height:1.15;margin:0 0 4px;color:var(--text)}
.page h2{font-family:var(--font-mono);font-size:13px;letter-spacing:.12em;text-transform:uppercase;
color:var(--accent);margin:20px 0 6px;padding-top:8px;border-top:1px solid var(--border)}
.page h3{font-size:16px;margin:14px 0 4px}
.page p,.page li{font-size:14px;line-height:1.55;margin:.35em 0;max-width:78ch;color:var(--text)}
.page ul,.page ol{margin:.3em 0;padding-left:1.15em}
.page li::marker{color:var(--accent)}
.page strong{color:var(--text);font-weight:700}
.page em{color:var(--note)}
.page code{font-family:var(--font-mono);font-size:12px;background:var(--raised);padding:1px 4px;border-radius:3px}
.page blockquote{margin:.5em 0;padding:.1em 0 .1em .9em;border-left:4px solid var(--caution);
font-size:15px;color:var(--secondary)}
.page table{border-collapse:collapse;width:100%;font-size:13px;margin:.4em 0}
.page th,.page td{text-align:left;vertical-align:top;padding:6px 8px;border-bottom:1px solid var(--border)}
.page .stamp{font:400 11px var(--font-mono);letter-spacing:.06em;color:var(--label);
margin-top:22px;padding-top:8px;border-top:1px solid var(--border)}
@media print{
@page{size:letter portrait;margin:2cm}
html,body{background:#fff;-webkit-print-color-adjust:exact;print-color-adjust:exact}
.page{width:auto;min-height:0;margin:0;padding:0;background:#fff}
}
`
