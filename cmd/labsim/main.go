// Synthetic Indevolt GetData only. All writes and unknown point lists refused.
package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"time"
)

const serial = "TP819-P021-LAB-SN"
const batteryQuery = `{"t":[0,6000,6002,6007]}`
const gridQuery = `{"t":[0,2101,2108,2107]}`

var headerRE = regexp.MustCompile(`([a-zA-Z]+)="([^"]*)"|([a-zA-Z]+)=([a-zA-Z0-9-]+)`)

func hash(s string) string { x := md5.Sum([]byte(s)); return hex.EncodeToString(x[:]) }
func authenticated(r *http.Request) bool {
	m := map[string]string{}
	for _, v := range headerRE.FindAllStringSubmatch(r.Header.Get("Authorization"), -1) {
		if v[1] != "" {
			m[v[1]] = v[2]
		} else {
			m[v[3]] = v[4]
		}
	}
	return m["username"] == "fixture-user" && m["uri"] == r.URL.RequestURI() && m["response"] == hash(hash("fixture-user:battery:fixture-password")+":challenge:00000001:"+m["cnonce"]+":auth:"+hash("POST:"+r.URL.RequestURI()))
}
func serve(profile, path string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, e := io.ReadAll(io.LimitReader(r.Body, 4096))
		query := batteryQuery
		if profile == "grid" {
			query = gridQuery
		}
		if e != nil || len(b) != 0 || r.Method != "POST" || r.URL.Path != "/rpc/Indevolt.GetData" || len(r.URL.Query()) != 1 || r.URL.Query().Get("config") != query {
			w.WriteHeader(400)
			return
		}
		if profile == "grid" && !authenticated(r) {
			w.Header().Set("WWW-Authenticate", `Digest realm="battery", nonce="challenge", qop="auth", algorithm=MD5`)
			w.WriteHeader(401)
			return
		}
		if profile == "battery" && r.Header.Get("Authorization") != "" {
			w.WriteHeader(403)
			return
		}
		raw, e := os.ReadFile(path)
		var f map[string]string
		if e != nil || json.Unmarshal(raw, &f) != nil {
			w.WriteHeader(503)
			return
		}
		phase := f["phase"]
		if phase != "baseline" && phase != "recovery" {
			w.WriteHeader(503)
			return
		}
		if profile == "battery" {
			power, soc, energy := -250, 65, 123.5
			if phase == "recovery" {
				power = 0
				soc = 66
				energy = 124.25
			}
			fmt.Fprintf(w, `{"0":"%s","6000":%d,"6002":%d,"6007":%.2f}`, serial, power, soc, energy)
		} else {
			imp, exp, energy := 125, 350, 78.5
			if phase == "recovery" {
				imp = 0
				exp = 0
				energy = 79.25
			}
			fmt.Fprintf(w, `{"0":"%s","2101":%d,"2108":%d,"2107":%.2f}`, serial, imp, exp, energy)
		}
	})
}
func main() {
	path := os.Getenv("P021_LAB_STATE")
	if path == "" {
		log.Fatal("state path required")
	}
	go func() {
		s := http.Server{Addr: ":8080", Handler: serve("battery", path), ReadHeaderTimeout: 3 * time.Second}
		log.Fatal(s.ListenAndServe())
	}()
	s := http.Server{Addr: ":8081", Handler: serve("grid", path), ReadHeaderTimeout: 3 * time.Second}
	log.Fatal(s.ListenAndServe())
}
