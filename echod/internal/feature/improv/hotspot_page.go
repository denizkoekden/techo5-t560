//go:build linux && !panel

package improv

import (
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"strings"

	proto "github.com/HuskerMinion/techo5/echod/internal/lib/improv"
)

// The setup hotspot's page. It is in the phone's language, as the device has no screen whose language
// could be set, and is not set up yet. No scripts and nothing loaded from elsewhere: it is drawn in the
// small browser a phone opens for a sign-in, with no internet.

// pageWords is the page in one language.
type pageWords struct {
	Lang, Title, Pick, Other, Name, Key, KeyHint, Join, Failed, Bad, NoKey, None string
	Press, PressSay, Joining, JoiningSay, JoiningBack                            string
}

var pageEnglish = pageWords{
	Lang: "en", Title: "Set up Wi-Fi", Pick: "Pick your network", Other: "Another network", Name: "Network name",
	Key: "Password", KeyHint: "Leave it empty for an open network.", Join: "Connect",
	Failed: "Could not connect to %s. Check the password and try again.",
	Bad:    "A password has 8 to 63 characters, and the network needs a name.",
	NoKey:  "%s needs its password.",
	None:   "No networks were found. Type the name of yours.",
	Press:  "Press the action button", PressSay: "Press the button with the dot on top of the device. That confirms it's you.",
	Joining: "Connecting…", JoiningSay: "The device now leaves this hotspot and connects to %s. You can close this page.",
	JoiningBack: "If that doesn't work, the hotspot is back in about a minute and a half.",
}

var pageGerman = pageWords{
	Lang: "de", Title: "WLAN einrichten", Pick: "Wähle dein Netz", Other: "Anderes Netz", Name: "Name des Netzes",
	Key: "Passwort", KeyHint: "Bei einem offenen Netz leer lassen.", Join: "Verbinden",
	Failed: "Keine Verbindung mit %s. Prüf das Passwort und versuch es noch einmal.",
	Bad:    "Ein Passwort hat 8 bis 63 Zeichen, und das Netz braucht einen Namen.",
	NoKey:  "%s braucht ein Passwort.",
	None:   "Kein Netz gefunden. Gib den Namen deines Netzes ein.",
	Press:  "Drück die Aktionstaste", PressSay: "Drück oben auf dem Gerät die Taste mit dem Punkt. Damit bestätigst du, dass du es bist.",
	Joining: "Verbinde …", JoiningSay: "Das Gerät verlässt jetzt diesen Hotspot und verbindet sich mit %s. Du kannst die Seite schließen.",
	JoiningBack: "Klappt das nicht, ist der Hotspot nach etwa anderthalb Minuten wieder da.",
}

// wordsFor is the page's language for a browser's Accept-Language: German where that comes first.
func wordsFor(accept string) pageWords {
	first, _, _ := strings.Cut(accept, ",")
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(first)), "de") {
		return pageGerman
	}
	return pageEnglish
}

type pageData struct {
	W       pageWords
	At      step
	Nets    []pageNet
	Message string
	SSID    string
}

type pageNet struct {
	SSID    string
	Bars    int
	Secured bool
}

var pageTemplate = template.Must(template.New("setup").Funcs(template.FuncMap{
	"say": func(s, arg string) string { return strings.Replace(s, "%s", arg, 1) },
}).Parse(`<!DOCTYPE html>
<html lang="{{.W.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
{{if eq .At 1}}<meta http-equiv="refresh" content="2;url=/">{{end}}<title>{{.W.Title}}</title>
<style>
:root{color-scheme:light dark;--bg:#f4f6f6;--card:#fff;--ink:#15201f;--soft:#5b6b69;--line:#d9e0df;--teal:#007c70;--on:#fff;--bad:#a3261b}
@media(prefers-color-scheme:dark){:root{--bg:#101615;--card:#19211f;--ink:#eaf0ef;--soft:#9db0ad;--line:#2c3836;--teal:#2fc4b2;--on:#06201d;--bad:#ff9c90}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:17px/1.45 system-ui,-apple-system,sans-serif}
main{max-width:28rem;margin:0 auto;padding:1.5rem 1rem 3rem}h1{font-size:1.6rem;line-height:1.2;margin:.5rem 0 1rem}
fieldset,.card{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:0;margin:0 0 1rem;overflow:hidden}
legend{float:left;width:100%;padding:.8rem 1rem .3rem;color:var(--soft);font-size:.95rem}legend+*{clear:both}
.net{display:flex;align-items:center;gap:.75rem;min-height:48px;padding:.55rem 1rem;border-top:1px solid var(--line)}
.net span{flex:1;overflow-wrap:anywhere}.net small{color:var(--soft);white-space:nowrap}
input[type=radio]{width:1.25rem;height:1.25rem;margin:0;accent-color:var(--teal)}
.card{padding:.9rem 1rem 1rem}label.f{display:block;font-size:.95rem;color:var(--soft);margin:0 0 .3rem}
input[type=text],input[type=password]{width:100%;min-height:48px;padding:.5rem .8rem;font:inherit;color:inherit;background:var(--bg);border:1px solid var(--line);border-radius:10px}
.f+input+.f{margin-top:.9rem}.hint{margin:.45rem 0 0;font-size:.9rem;color:var(--soft)}
button{width:100%;min-height:52px;border:0;border-radius:12px;background:var(--teal);color:var(--on);font:600 1.05rem system-ui,-apple-system,sans-serif}
:focus-visible{outline:3px solid var(--teal);outline-offset:2px}.bad{color:var(--bad);margin:0 0 1rem}
</style></head><body><main>
{{if eq .At 0}}<h1>{{.W.Title}}</h1>
{{with .Message}}<p class="bad" role="alert">{{.}}</p>{{end}}
<form method="post" action="/join" autocomplete="off">
<fieldset><legend>{{if .Nets}}{{.W.Pick}}{{else}}{{.W.None}}{{end}}</legend>
{{range $i, $n := .Nets}}<label class="net"><input type="radio" name="net" value="{{$n.SSID}}"{{if or (eq $n.SSID $.SSID) (and (eq $.SSID "") (eq $i 0))}} checked{{end}}><span>{{$n.SSID}}</span><small>{{$n.Bars}}/4{{if $n.Secured}} 🔒{{end}}</small></label>
{{end}}<label class="net"><input type="radio" name="net" value=""{{if not .Nets}} checked{{end}}><span>{{.W.Other}}</span></label></fieldset>
<div class="card"><label class="f" for="name">{{.W.Other}}: {{.W.Name}}</label><input type="text" id="name" name="name" maxlength="32" autocapitalize="none" autocorrect="off" spellcheck="false">
<label class="f" for="key">{{.W.Key}}</label><input type="password" id="key" name="key" maxlength="63" autocapitalize="none" autocorrect="off" spellcheck="false">
<p class="hint">{{.W.KeyHint}}</p></div>
<button>{{.W.Join}}</button></form>
{{else if eq .At 1}}<h1>{{.W.Press}}</h1><div class="card" role="status">{{.W.PressSay}}</div>
{{else}}<h1>{{.W.Joining}}</h1><div class="card" role="status">{{say .W.JoiningSay .SSID}}<p class="hint">{{.W.JoiningBack}}</p></div>{{end}}
</main></body></html>`))

// page is the hotspot's web server: the page at the device's own address, and a way there from any other,
// which is what a phone looking for the internet asks for first.
func (h *hotspot) page() http.Handler {
	var sentSSID string // under h.mu
	draw := func(w http.ResponseWriter, r *http.Request, message string) {
		words := wordsFor(r.Header.Get("Accept-Language"))
		h.mu.Lock()
		d := pageData{W: words, At: h.at, Message: message, SSID: sentSSID}
		for _, n := range h.nets {
			if !n.Enterprise && n.SSID != h.name { // a login is more than this page asks for
				d.Nets = append(d.Nets, pageNet{n.SSID, bars(n.Signal), n.Secured})
			}
		}
		if h.failed != "" && message == "" {
			d.Message, d.SSID = strings.Replace(words.Failed, "%s", h.failed, 1), h.failed
		}
		h.mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")
		if err := pageTemplate.Execute(w, d); err != nil {
			slog.Debug("improv: the setup page was not sent", "err", err)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		}
		if host != hotspotIP {
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, "http://"+hotspotIP+"/", http.StatusFound)
			return
		}
		h.touch()
		if r.URL.Path != "/join" || r.Method != http.MethodPost {
			draw(w, r, "")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		ssid := r.PostFormValue("net")
		if ssid == "" {
			ssid = r.PostFormValue("name")
		}
		key := r.PostFormValue("key")
		if strings.TrimSpace(ssid) == "" || len(ssid) > 32 || key != "" && (len(key) < 8 || len(key) > 63) {
			draw(w, r, wordsFor(r.Header.Get("Accept-Language")).Bad)
			return
		}
		// Without its password a secured network would be tried as an open one: seen, and never joined.
		if key == "" && h.secured(ssid) {
			draw(w, r, strings.Replace(wordsFor(r.Header.Get("Accept-Language")).NoKey, "%s", ssid, 1))
			return
		}
		h.mu.Lock()
		if h.at == stepPick {
			select {
			case h.sent <- proto.WiFi{SSID: ssid, Passphrase: key}:
				sentSSID, h.at, h.failed = ssid, stepPress, ""
			default:
			}
		}
		h.mu.Unlock()
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
}

// secured is whether a network heard before the hotspot opened wants a password.
func (h *hotspot) secured(ssid string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, n := range h.nets {
		if n.SSID == ssid {
			return n.Secured
		}
	}
	return false
}

// bars is a signal in dBm as one to four bars.
func bars(dbm int) int {
	switch {
	case dbm >= -55:
		return 4
	case dbm >= -67:
		return 3
	case dbm >= -78:
		return 2
	}
	return 1
}
