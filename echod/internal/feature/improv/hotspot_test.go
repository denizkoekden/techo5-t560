//go:build linux && !panel

package improv

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	proto "github.com/HuskerMinion/techo5/echod/internal/lib/improv"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wifi"
)

func pageHotspot() *hotspot {
	return &hotspot{sent: make(chan proto.WiFi, 1), touched: make(chan struct{}, 1), name: "Setup Echo", nets: []wifi.Network{
		{SSID: "Home", Signal: -50, Secured: true}, {SSID: `<b>"Cafe"</b>`, Signal: -80},
		{SSID: "Campus", Signal: -60, Secured: true, Enterprise: true}, {SSID: "Setup Echo", Signal: -20}}}
}

func get(h http.Handler, at, lang string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, at, nil)
	r.Header.Set("Accept-Language", lang)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func post(h http.Handler, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "http://"+hotspotIP+"/join", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAPhoneLookingForTheInternetIsSentToThePage(t *testing.T) {
	h := pageHotspot().page()
	for _, at := range []string{"http://captive.apple.com/hotspot-detect.html", "http://connectivitycheck.gstatic.com/generate_204"} {
		if w := get(h, at, ""); w.Code != http.StatusFound || w.Header().Get("Location") != "http://"+hotspotIP+"/" {
			t.Errorf("%s: %d to %q", at, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestThePageListsTheNetworks(t *testing.T) {
	body := get(pageHotspot().page(), "http://"+hotspotIP+"/", "de-DE,de;q=0.9").Body.String()
	for _, want := range []string{`lang="de"`, `<span>Home</span>`, `name="key0"`, "&lt;b&gt;"} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in the page", want)
		}
	}
	for _, not := range []string{"<b>", "Campus", "Setup Echo", "ZgotmplZ", " checked", `name="key1"`} {
		if strings.Contains(body, not) {
			t.Errorf("%q is in the page", not)
		}
	}
	if body := get(pageHotspot().page(), "http://"+hotspotIP+"/", "fr,de").Body.String(); !strings.Contains(body, `lang="en"`) {
		t.Error("French did not get English")
	}
}

func TestANetworkSentGoesThroughItsSteps(t *testing.T) {
	s := pageHotspot()
	h := s.page()
	if w := post(h, url.Values{"net": {"0"}, "key0": {"short"}}); !strings.Contains(w.Body.String(), `role="alert"`) || len(s.sent) != 0 {
		t.Fatal("a password too short was taken")
	}
	if w := post(h, url.Values{"net": {"0"}, "key0": {""}, "keyother": {"password3"}}); !strings.Contains(w.Body.String(), "Home needs its password") || !strings.Contains(w.Body.String(), `value="0" checked`) || len(s.sent) != 0 {
		t.Fatal("a secured network was taken without its password")
	}
	if w := post(h, url.Values{"net": {"other"}, "name": {" "}}); w.Code != http.StatusOK || len(s.sent) != 0 {
		t.Fatal("a network with no name was taken")
	}
	if w := post(h, url.Values{"net": {"other"}, "name": {"Hidden"}, "keyother": {"password1"}, "key0": {"password9"}}); w.Code != http.StatusSeeOther {
		t.Fatal("code", w.Code)
	}
	if got := <-s.sent; got.SSID != "Hidden" || got.Passphrase != "password1" {
		t.Fatalf("sent %+v", got)
	}
	post(h, url.Values{"net": {"0"}, "key0": {"password2"}})
	if len(s.sent) != 0 {
		t.Fatal("a second network was taken while the first waits")
	}
	if body := get(h, "http://"+hotspotIP+"/", "").Body.String(); !strings.Contains(body, pageEnglish.Press) || !strings.Contains(body, "refresh") {
		t.Error("the page does not ask for the press")
	}
	s.show(stepJoin)
	if body := get(h, "http://"+hotspotIP+"/", "").Body.String(); !strings.Contains(body, "connects to Hidden") || strings.Contains(body, "password1") {
		t.Error("the page does not say what is being joined")
	}
	s.show(stepPick)
	s.failed = "Hidden"
	if body := get(h, "http://"+hotspotIP+"/", "").Body.String(); !strings.Contains(body, "Could not connect to Hidden") {
		t.Error("the page does not say what failed")
	}
}

func TestTheHotspotsFirewall(t *testing.T) {
	var rules []string // iptables-legacy's INPUT
	old := iptables
	defer func() { iptables = old }()
	iptables = func(tool string, args ...string) error {
		if tool != "iptables-legacy" {
			if args[0] == "-D" {
				return http.ErrNoLocation
			}
			return nil
		}
		switch args[0] {
		case "-I":
			rules = append([]string{strings.Join(args[3:], " ")}, rules...)
			return nil
		case "-D":
			for i, r := range rules {
				if r == strings.Join(args[2:], " ") {
					rules = append(rules[:i:i], rules[i+1:]...)
					return nil
				}
			}
		}
		return http.ErrNoLocation
	}
	rules = []string{"others"}
	hotspotDoor(true)
	hotspotDoor(true) // what is there already is not doubled
	if len(rules) != 5 || !strings.Contains(rules[0], "--dport 67 -j ACCEPT") || !strings.HasSuffix(rules[3], "-j DROP") || rules[4] != "others" {
		t.Fatalf("rules %q", rules)
	}
	hotspotDoor(false)
	if len(rules) != 1 {
		t.Fatalf("left %q", rules)
	}
}

func TestHotspotName(t *testing.T) {
	if n := hotspotName("Küchenlautsprecher im Erdgeschoß links"); len(n) > 32 || !strings.HasPrefix(n, "Setup Küchen") || strings.Contains(n, "�") {
		t.Errorf("%q, %d bytes", n, len(n))
	}
}

func TestNoHotspotIsHarmless(t *testing.T) {
	var h *hotspot
	h.show(stepJoin)
	h.leave(t.Context())
	h.back(t.Context(), "x")
	h.lonely()
	h.close()
	if h.asks() != nil || h.touches() != nil {
		t.Error("channels from no hotspot")
	}
}

// A network from the list goes out by its name, an open one without a password.
func TestANetworkPickedFromTheList(t *testing.T) {
	for pick, want := range map[string]proto.WiFi{"0": {SSID: "Home", Passphrase: "password1"}, "1": {SSID: `<b>"Cafe"</b>`}} {
		s := pageHotspot()
		post(s.page(), url.Values{"net": {pick}, "key0": {"password1"}, "name": {"else"}})
		select {
		case got := <-s.sent:
			if got != want {
				t.Errorf("sent %+v, want %+v", got, want)
			}
		default:
			t.Errorf("%s was not taken", pick)
		}
	}
}
