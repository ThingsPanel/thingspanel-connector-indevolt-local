package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const fixtureSerial = "TP819-P021-SN"
const fixtureUser = "fixture-user"
const fixturePass = "fixture-password"
const batteryResponse = `{"0":"TP819-P021-SN","6000":0,"6002":65,"6007":123.5}`
const gridResponse = `{"0":"TP819-P021-SN","2101":125,"2108":350,"2107":78.5}`

func allowLoop(t *testing.T) []*net.IPNet {
	t.Helper()
	n, e := parseCIDRs("127.0.0.0/8", true)
	if e != nil {
		t.Fatal(e)
	}
	return n
}
func credentials(host string, port int, profile, mode string) map[string]any {
	m := map[string]any{"host": host, "port": port, "profile": profile, "auth_mode": mode, "interval_seconds": 1, "timeout_seconds": 1}
	if mode == "digest" {
		m["user"] = fixtureUser
		m["password"] = fixturePass
	}
	return m
}
func gateway(t *testing.T, profile, mode string, fail *atomic.Bool) (string, int, func()) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail != nil && fail.Load() {
			w.WriteHeader(503)
			return
		}
		b, e := io.ReadAll(r.Body)
		if e != nil || r.Method != "POST" || r.URL.Path != readPath || len(r.URL.Query()) != 1 || r.URL.Query().Get("config") != readQuery(profile) || len(b) != 0 {
			t.Error("unexpected operation")
			w.WriteHeader(400)
			return
		}
		a := r.Header.Get("Authorization")
		if mode == "digest" {
			if a == "" {
				w.Header().Set("WWW-Authenticate", `Digest realm="battery", nonce="challenge", qop="auth", algorithm=MD5`)
				w.WriteHeader(401)
				return
			}
			fields, e := digestFields(a)
			h := func(x string) string { v := md5.Sum([]byte(x)); return hex.EncodeToString(v[:]) }
			if e != nil || fields["uri"] != r.URL.RequestURI() || fields["username"] != fixtureUser || fields["response"] != h(h(fixtureUser+":battery:"+fixturePass)+":challenge:00000001:"+fields["cnonce"]+":auth:"+h("POST:"+r.URL.RequestURI())) {
				w.WriteHeader(403)
				return
			}
		} else if a != "" {
			t.Error("unexpected auth")
			w.WriteHeader(403)
			return
		}
		if profile == "battery" {
			_, _ = io.WriteString(w, batteryResponse)
		} else {
			_, _ = io.WriteString(w, gridResponse)
		}
	}))
	u, _ := url.Parse(s.URL)
	p, _ := strconv.Atoi(u.Port())
	return u.Hostname(), p, s.Close
}
func TestProtocolMapping(t *testing.T) {
	s, e := parseFrame([]byte(batteryResponse), "battery")
	if e != nil || s.values["battery_power_raw_w"] != float64(0) || s.values["soc_percent"] != float64(65) || s.values["battery_discharge_energy_kwh"] != 123.5 {
		t.Fatal(s, e)
	}
	g, e := parseFrame([]byte(gridResponse), "grid")
	if e != nil || g.values["grid_power_w"] != float64(-225) || g.remoteID == s.remoteID {
		t.Fatal(g, e)
	}
	for _, bad := range []string{"{}", strings.Replace(batteryResponse, "6000\":0", "6000\":null", 1), strings.Replace(batteryResponse, "6000\":0", "6000\":\"0\"", 1), strings.Replace(batteryResponse, "6000\":0", "6000\":1e999", 1), strings.Replace(batteryResponse, "6002\":65", "6002\":125", 1), strings.Replace(batteryResponse, "6007\":123.5", "6007\":-1", 1), batteryResponse + "{}", strings.Replace(batteryResponse, "6000\":0", "6000\":0,\"6000\":4", 1), strings.Repeat("x", maxFrame+1)} {
		if _, e := parseFrame([]byte(bad), "battery"); e == nil {
			t.Fatal("invalid sample accepted")
		}
	}
}
func TestActualGetData(t *testing.T) {
	for _, tc := range []struct{ profile, mode string }{{"battery", "none"}, {"grid", "digest"}} {
		t.Run(tc.profile, func(t *testing.T) {
			host, p, close := gateway(t, tc.profile, tc.mode, nil)
			defer close()
			c, e := parseConfig(credentials(host, p, tc.profile, tc.mode))
			if e != nil {
				t.Fatal(e)
			}
			s, e := collect(context.Background(), c, allowLoop(t))
			if e != nil || s.remoteID != serialID(fixtureSerial, tc.profile) {
				t.Fatal("sample", e)
			}
			if _, e := collect(context.Background(), c, nil); e == nil {
				t.Fatal("unauthorized address")
			}
		})
	}
}
func TestNoRedirect(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer other.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 307) }))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	p, _ := strconv.Atoi(u.Port())
	c, _ := parseConfig(credentials(u.Hostname(), p, "battery", "none"))
	if _, e := collect(context.Background(), c, allowLoop(t)); e == nil || hits.Load() != 0 {
		t.Fatal("redirect followed")
	}
}
func TestSDKDiscovery(t *testing.T) {
	host, p, close := gateway(t, "battery", "digest", nil)
	defer close()
	h := newHandler(sdk.ConnectorInfo{}, allowLoop(t))
	defer h.clearBindings()
	voucher := marshal(credentials(host, p, "battery", "digest"))
	d, e := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: voucher, Page: 1})
	if e != nil || len(d.List) != 1 {
		t.Fatal(e)
	}
	device := d.List[0]
	pc := parseMap(device.ProtocolConfig)
	if value(pc, "remote_id") != device.DeviceNumber || value(pc, "device_number") != device.DeviceNumber || strings.Contains(device.ProtocolConfig, fixturePass) || strings.Contains(device.ProtocolConfig, fixtureSerial) {
		t.Fatal("discovery identity error")
	}
	s := httptest.NewServer(sdk.NewServer(sdk.ConnectorInfo{ServiceIdentifier: "indevolt-local", InstanceID: "test"}, h))
	defer s.Close()
	for path, needle := range map[string]string{"/health": "ok", "/api/v1/form/config": "profile", "/api/v1/plugin/device/list?voucher=" + url.QueryEscape(voucher) + "&page=1": device.DeviceNumber} {
		resp, e := http.Get(s.URL + path)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(b), needle) || strings.Contains(string(b), fixturePass) {
			t.Fatal("SDK response")
		}
	}
	cmd, e := http.Post(s.URL+"/api/v1/device/command", "application/json", strings.NewReader(`{"device_id":"test","command":{"set":1}}`))
	if e != nil {
		t.Fatal(e)
	}
	defer cmd.Body.Close()
	if cmd.StatusCode < 300 {
		t.Fatal("control accepted")
	}
}
func TestMockLifecycle(t *testing.T) {
	var fail atomic.Bool
	host, p, close := gateway(t, "battery", "digest", &fail)
	defer close()
	cfg := credentials(host, p, "battery", "digest")
	remote := serialID(fixtureSerial, "battery")
	var present atomic.Bool
	present.Store(true)
	var token atomic.Value
	token.Store("token1")
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer runtime" || r.URL.Path != "/api/v1/plugin/service/access/list" {
			w.WriteHeader(403)
			return
		}
		var devs []map[string]any
		if present.Load() {
			devs = append(devs, map[string]any{"id": "platform-a", "device_number": "svc-namespaced", "voucher": map[string]any{"username": token.Load()}, "protocol_config": map[string]any{"remote_id": remote, "device_number": remote, "host": "169.254.169.254"}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"voucher": cfg, "devices": devs}}})
	}))
	defer mock.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "indevolt-local", RuntimeToken: "runtime", BackendURL: mock.URL}
	h := newHandler(info, allowLoop(t))
	defer h.clearBindings()
	events := make(chan string, 30)
	h.sink = func(id, key string, s *sample) error {
		if id != "platform-a" {
			return fmt.Errorf("wrong id")
		}
		events <- fmt.Sprintf("%s:%t", key, s != nil)
		return nil
	}
	client := sdk.NewPlatformClient(info, nil)
	apply := func() {
		t.Helper()
		if e := reconcileOnce(context.Background(), client, h); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(want string) {
		t.Helper()
		deadline := time.After(9 * time.Second)
		for {
			select {
			case got := <-events:
				if got == want {
					return
				}
			case <-deadline:
				t.Fatal("missing", want)
			}
		}
	}
	apply()
	wait("token1:true")
	b, _ := h.snapshot()
	if value(b["platform-a"], "device_number") != remote {
		t.Fatal("external number lost")
	}
	fail.Store(true)
	wait("token1:false")
	fail.Store(false)
	wait("token1:true")
	token.Store("token2")
	apply()
	wait("token2:true")
	present.Store(false)
	apply()
	b, _ = h.snapshot()
	if len(b) != 0 {
		t.Fatal("unbind failed")
	}
}
