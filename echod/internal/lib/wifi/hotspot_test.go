package wifi

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// stubSupplicant is a wpa_cli that writes down what it is asked, answers status with the file "status",
// and says yes to the rest. ask reads back what it was asked.
func stubSupplicant(t *testing.T, status string) (asked func() string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nshift 4\necho \"$*\" >> " + bin + "/asked\ncase \"$1\" in\nadd_network) echo 3 ;;\nstatus) printf '" + status + "' ;;\n*) echo OK ;;\nesac\n"
	if err := os.WriteFile(bin+"/wpa_cli", []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	oldIP, oldUp, oldPoll := ip, hotspotUp, joinPoll
	t.Cleanup(func() { ip, hotspotUp, joinPoll = oldIP, oldUp, oldPoll })
	hotspotUp, joinPoll = 50*time.Millisecond, time.Millisecond
	ip = func(_ context.Context, args ...string) error {
		f, err := os.OpenFile(bin+"/asked", os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.WriteString("ip " + strings.Join(args, " ") + "\n")
		return err
	}
	return func() string { b, _ := os.ReadFile(bin + "/asked"); return string(b) }
}

func TestOpenHotspot(t *testing.T) {
	asked := stubSupplicant(t, "mode=AP\\nwpa_state=COMPLETED\\n")
	if err := OpenHotspot(t.Context(), "Setup Küche", "192.168.77.1/24"); err != nil {
		t.Fatal(err)
	}
	got := asked()
	for _, want := range []string{"set_network 3 ssid 5365747570204bc3bc636865\n", "set_network 3 mode 2\n",
		"set_network 3 key_mgmt NONE\n", "select_network 3\n", "ip addr replace 192.168.77.1/24 dev "} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "reconfigure") || strings.Contains(got, "save_config") {
		t.Errorf("the configuration was touched:\n%s", got)
	}
}

// One that does not start is undone: the device goes back to the networks it knows.
func TestAHotspotThatDoesNotStartIsUndone(t *testing.T) {
	asked := stubSupplicant(t, "mode=station\\nwpa_state=SCANNING\\n")
	if err := OpenHotspot(t.Context(), "Setup", "192.168.77.1/24"); err == nil {
		t.Fatal("no error")
	}
	if got := asked(); !strings.HasSuffix(strings.TrimSpace(got), "reconfigure") || strings.Contains(got, "addr replace") {
		t.Errorf("asked\n%s", got)
	}
}
