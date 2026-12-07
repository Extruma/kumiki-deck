// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

package sender_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	. "github.com/extruma/kumiki-deck/internal/sender"
	"github.com/extruma/kumiki-deck/internal/sender/sendertest"
)

const (
	tSender = "0123456789abcdef01234567"
	tSecret = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
)

func cred() Credential {
	return Credential{Sender: tSender, Topic: "deck", Secret: tSecret, Device: "192.168.1.20"}
}

func TestSignatureVector(t *testing.T) {
	// Referenzwert mit Python-hmac (Standardbibliothek) berechnet.
	got, err := Signature(tSecret, tSender, "fedcba9876543210fedcba9876543210", "kd-1", "deck", `{"k":"rl","q":5} ä`)
	if err != nil || got != "2d78c81612b1bebf76b8d02c6da756647318b9c54a479368d5fb1fb389516fd7" {
		t.Fatalf("%s %v", got, err)
	}
}

func TestCredentialValidation(t *testing.T) {
	if err := cred().Validate(); err != nil {
		t.Fatal(err)
	}
	mod := []func(*Credential){
		func(c *Credential) { c.Sender = strings.ToUpper(c.Sender) },
		func(c *Credential) { c.Secret = c.Secret[:63] },
		func(c *Credential) { c.Topic = "mit leerzeichen" },
		func(c *Credential) { c.Topic = strings.Repeat("a", 41) },
		func(c *Credential) { c.Device = "8.8.8.8" },
		func(c *Credential) { c.Device = "127.0.0.1" },
		func(c *Credential) { c.Device = "kumiki.local" },
		func(c *Credential) { c.Device = "::ffff:192.168.1.2" },
		func(c *Credential) { c.Device = "172.32.0.1" },
	}
	for i, m := range mod {
		c := cred()
		m(&c)
		if c.Validate() == nil {
			t.Errorf("Fall %d müsste ungültig sein: %+v", i, c)
		}
	}
	for _, ok := range []string{"10.1.2.3", "172.16.0.1", "172.31.255.254", "192.168.178.5"} {
		if !IsPrivateIPv4(ok) {
			t.Errorf("%s ist privat", ok)
		}
	}
	b, _ := json.Marshal(cred())
	if c, err := ParseCredential(b); err != nil || c != cred() {
		t.Fatal(c, err)
	}
	if _, err := ParseCredential([]byte("{")); err == nil {
		t.Fatal("kaputtes JSON")
	}
	if ValidValue(strings.Repeat("ä", 193)) == nil || ValidValue("a\tb") == nil || ValidValue("a\nb") != nil || ValidValue("\u0085") == nil {
		t.Fatal("Wertprüfung")
	}
	if ValidEventID(strings.Repeat("a", 49)) || !ValidEventID("kd-abc.1_2") {
		t.Fatal("ID-Prüfung")
	}
}

func TestSendStatusHandling(t *testing.T) {
	k := sendertest.New(t, cred())
	defer k.Close()
	c := k.Client()
	ctx := context.Background()

	res, err := c.Send(ctx, cred(), "id-1", `{"k":"st"}`)
	if err != nil || res.Status != 202 {
		t.Fatalf("202 erwartet: %+v %v", res, err)
	}
	time.Sleep(5 * time.Millisecond)
	k.SetMinGap(0)
	res, err = c.Send(ctx, cred(), "id-1", `{"k":"st"}`)
	if err != nil || res.Status != 200 || !res.Duplicate {
		t.Fatalf("duplicate erwartet: %+v %v", res, err)
	}
	// 503 einmal, dann ok → gleiche ID erneut
	k.FailNext(503)
	res, err = c.Send(ctx, cred(), "id-2", "x")
	if err != nil || res.Status != 202 {
		t.Fatalf("Retry nach 503: %+v %v", res, err)
	}
	ev := k.Events()
	if n := len(ev); ev[n-1].ID != "id-2" || k.Posts("id-2") != 2 {
		t.Fatalf("Retry mit gleicher ID fehlt: %d Posts", k.Posts("id-2"))
	}
	// 403: falscher Schlüssel → kein Retry
	bad := cred()
	bad.Secret = strings.Repeat("1", 64)
	if _, err := c.Send(ctx, bad, "id-3", "x"); !errors.Is(err, ErrForbidden) || k.Posts("id-3") != 1 {
		t.Fatalf("403: %v, %d Posts", err, k.Posts("id-3"))
	}
	// Ungültige Werte gar nicht senden
	if _, err := c.Send(ctx, cred(), "id 4", "x"); err == nil {
		t.Fatal("ID mit Leerzeichen")
	}
	if _, err := c.Send(ctx, cred(), "id-5", strings.Repeat("x", 385)); err == nil {
		t.Fatal("Wert zu lang")
	}
	if k.BadHeaders() != 0 {
		t.Fatalf("%d Anfragen ohne X-Buddy-Action/Content-Length/Content-Type", k.BadHeaders())
	}
}

type src struct {
	mu sync.Mutex
	v  string
}

func (s *src) set(v string) { s.mu.Lock(); s.v = v; s.mu.Unlock() }
func (s *src) SenderValue(kind string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == KindReload {
		return EncodeReload(9)
	}
	return s.v
}

func TestPublisherCoalesceAndRate(t *testing.T) {
	k := sendertest.New(t, cred())
	defer k.Close()
	k.SetMinGap(150 * time.Millisecond) // Gerät lehnt schnellere Ereignisse mit 429 ab
	p := &Publisher{Client: k.Client(), MinInterval: 200 * time.Millisecond}
	s := &src{v: `{"k":"st","n":0}`}
	p.SetSource(s)
	p.Notify(KindState) // ohne Sender: verworfen
	p.SetCredential(cred())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	for i := 1; i <= 20; i++ {
		s.set(`{"k":"st","n":` + string(rune('0'+i%10)) + `}`)
		p.Notify(KindState)
		if i == 10 {
			p.Notify(KindReload)
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.set(`{"k":"st","n":"letzter"}`)
	p.Notify(KindState)
	deadline := time.Now().Add(3 * time.Second)
	for {
		ev := k.Events()
		if len(ev) > 0 && ev[len(ev)-1].Value == `{"k":"st","n":"letzter"}` {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("neuester Zustand kam nicht an: %+v", ev)
		}
		time.Sleep(10 * time.Millisecond)
	}
	ev := k.Events()
	if len(ev) > 6 {
		t.Fatalf("nicht zusammengefasst: %d Ereignisse", len(ev))
	}
	ids := map[string]bool{}
	hasRL := false
	for i, e := range ev {
		if ids[e.ID] || len(e.ID) > 48 || !ValidEventID(e.ID) {
			t.Fatalf("ID %q nicht eindeutig/gültig", e.ID)
		}
		ids[e.ID] = true
		hasRL = hasRL || e.Value == EncodeReload(9)
		if i > 0 && e.At.Sub(ev[i-1].At) < 190*time.Millisecond {
			t.Fatalf("Rate verletzt: %s", e.At.Sub(ev[i-1].At))
		}
	}
	if !hasRL || k.Rejected429() != 0 {
		t.Fatalf("rl=%v 429=%d", hasRL, k.Rejected429())
	}
	if st := p.Status(); !st.Configured || st.LastOK == "" || st.LastError != "" {
		t.Fatalf("Status %+v", st)
	}
	if res, err := p.Test(ctx); err != nil || res.Status != 202 {
		t.Fatalf("Test: %+v %v", res, err)
	}
	p.SetCredential(Credential{})
	if _, err := p.Test(ctx); err == nil || p.Status().Configured {
		t.Fatal("ohne Sender")
	}
}

func TestEncodeStateFits(t *testing.T) {
	s := State{Seq: 1796293222583, Mic: true, On: map[int]string{0: "01000000", 1: "000000"},
		Feedback: []int{0, 3, 1}, Msg: "OBS: Szene gewechselt"}
	got := EncodeState(s)
	want := `{"k":"st","q":1796293222583,"m":1,"l":0,"r":0,"o":{"0":"01000000","1":"000000"},"f":[0,3,1],"x":"OBS: Szene gewechselt"}`
	if got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
	big := State{Seq: 1, On: map[int]string{}, CurPage: 7, Msg: strings.Repeat("ü", 60)}
	for i := 0; i < 30; i++ {
		big.On[i] = strings.Repeat("1", 15)
	}
	v := EncodeState(big)
	if len(v) > MaxValueBytes || ValidValue(v) != nil || !strings.Contains(v, `"o":{"7":"111111111111111"}`) {
		t.Fatalf("%d Bytes: %s", len(v), v)
	}
	if EncodeReload(42) != `{"k":"rl","q":42}` {
		t.Fatal("rl")
	}
}
