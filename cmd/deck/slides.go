package main

import (
	"fmt"
	"html"
	"strings"
)

// deckJS: scale the fixed 1280x720 stage to fit any window, navigate by
// keyboard, click or URL hash, and never leave the page blank if JS is off
// (CSS shows the first slide when html lacks .js). The hash write is wrapped:
// history.replaceState throws on file:// in Safari, which would freeze
// navigation.
const deckJS = `(function(){
var slides=[].slice.call(document.querySelectorAll('.slide'));
var hud=document.getElementById('hud'),W=1280,H=720;
function fit(){var s=Math.min(window.innerWidth/W,window.innerHeight/H);
for(var k=0;k<slides.length;k++)slides[k].style.transform='scale('+s+')';}
function setHash(n){try{history.replaceState(null,'','#'+(n+1));}catch(e){}}
function show(n){n=Math.max(0,Math.min(slides.length-1,n));
slides.forEach(function(s,k){s.classList.toggle('active',k===n);});
if(hud)hud.textContent=(n+1)+' / '+slides.length;setHash(n);}
var i=Math.max(0,Math.min(slides.length-1,(parseInt((location.hash||'#1').slice(1),10)||1)-1));
document.addEventListener('keydown',function(e){var k=e.key;
if(k==='ArrowRight'||k==='PageDown'||k===' '||k==='Enter'){e.preventDefault();i=Math.min(i+1,slides.length-1);show(i);}
else if(k==='ArrowLeft'||k==='PageUp'){e.preventDefault();i=Math.max(i-1,0);show(i);}
else if(k==='Home'){i=0;show(i);}else if(k==='End'){i=slides.length-1;show(i);}
else if(k==='f'||k==='F'){if(document.fullscreenElement){document.exitFullscreen();}
else if(document.documentElement.requestFullscreen){document.documentElement.requestFullscreen();}}});
document.addEventListener('click',function(e){if(e.target.closest('a'))return;if(i<slides.length-1){i++;show(i);}});
window.addEventListener('resize',fit);
window.addEventListener('hashchange',function(){var n=(parseInt((location.hash||'#1').slice(1),10)||1)-1;if(n!==i){i=n;show(n);}});
fit();show(i);})();`

// deckStamp renders the optional version and date from the frontmatter, so a
// copy of the deck says which copy it is. Empty when neither is set.
func deckStamp(d *Doc) string {
	var parts []string
	if v := strings.TrimSpace(d.Meta["version"]); v != "" {
		parts = append(parts, v)
	}
	if dt := strings.TrimSpace(d.Meta["date"]); dt != "" {
		parts = append(parts, dt)
	}
	return strings.Join(parts, " \u00b7 ")
}

func renderBlocks(s Slide) string {
	var b strings.Builder
	for _, blk := range s.Blocks {
		switch blk.Kind {
		case "h1", "h2", "h3", "h4":
			fmt.Fprintf(&b, "<%s>%s</%s>", blk.Kind, inline(blk.Text), blk.Kind)
		case "p":
			fmt.Fprintf(&b, "<p>%s</p>", inline(blk.Text))
		case "quote":
			fmt.Fprintf(&b, "<blockquote>%s</blockquote>", inline(blk.Text))
		case "ul", "ol":
			tag := blk.Kind
			b.WriteString("<" + tag + ">")
			for _, it := range blk.Items {
				fmt.Fprintf(&b, "<li>%s</li>", inline(it))
			}
			b.WriteString("</" + tag + ">")
		case "table":
			b.WriteString("<table><thead><tr>")
			for _, h := range blk.Head {
				fmt.Fprintf(&b, "<th>%s</th>", inline(h))
			}
			b.WriteString("</tr></thead><tbody>")
			for _, r := range blk.Rows {
				b.WriteString("<tr>")
				for _, c := range r {
					fmt.Fprintf(&b, "<td>%s</td>", inline(c))
				}
				b.WriteString("</tr>")
			}
			b.WriteString("</tbody></table>")
		}
	}
	return b.String()
}

// deckHTML renders every slide as a section inside one fixed stage: one visible
// at a time on screen, one per printed page. Self-contained; fonts are inlined.
func deckHTML(d *Doc, title, fontCSS string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	b.WriteString("<script>document.documentElement.classList.add('js')</script>")
	fmt.Fprintf(&b, "<title>%s</title><style>%s%s</style></head><body>", html.EscapeString(title), fontCSS, deckCSS)
	b.WriteString("<div id=\"stage\">")
	for i, s := range d.Slides {
		cls := "slide"
		if s.Class != "" {
			cls += " slide-" + s.Class
		}
		fmt.Fprintf(&b, "<section class=\"%s\" id=\"s%d\">%s</section>", cls, i+1, renderBlocks(s))
	}
	b.WriteString("</div><div id=\"hud\"></div>")
	if stamp := deckStamp(d); stamp != "" {
		fmt.Fprintf(&b, "<div id=\"stamp\">%s</div>", html.EscapeString(stamp))
	}
	b.WriteString("<div id=\"hint\">&#8594; / click to advance &middot; f fullscreen &middot; Cmd-P prints one slide per page</div>")
	b.WriteString("<script>" + deckJS + "</script></body></html>\n")
	return b.String()
}
