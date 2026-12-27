package main

import (
	"crypto/md5" // RFC 7616 legacy local devices; explicitly selected challenge, no password logging.
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

func digestFields(raw string) (map[string]string, error) {
	errBad := errors.New("unsupported digest challenge")
	if len(raw) > 4096 || !strings.HasPrefix(strings.ToLower(raw), "digest ") {
		return nil, errBad
	}
	s := strings.TrimSpace(raw[7:])
	m := map[string]string{}
	for s != "" {
		i := strings.IndexByte(s, '=')
		if i < 1 {
			return nil, errBad
		}
		k := strings.ToLower(strings.TrimSpace(s[:i]))
		s = strings.TrimSpace(s[i+1:])
		if k == "" || m[k] != "" || s == "" {
			return nil, errBad
		}
		var v string
		if s[0] == '"' {
			s = s[1:]
			var b strings.Builder
			closed := false
			for len(s) > 0 {
				c := s[0]
				s = s[1:]
				if c == '"' {
					closed = true
					break
				}
				if c == '\\' {
					if s == "" {
						return nil, errBad
					}
					c = s[0]
					s = s[1:]
				}
				b.WriteByte(c)
			}
			if !closed {
				return nil, errBad
			}
			v = b.String()
		} else {
			i = strings.IndexByte(s, ',')
			if i < 0 {
				v = strings.TrimSpace(s)
				s = ""
			} else {
				v = strings.TrimSpace(s[:i])
				s = s[i:]
			}
		}
		if strings.ContainsAny(v, "\r\n\x00") {
			return nil, errBad
		}
		m[k] = v
		s = strings.TrimSpace(s)
		if s != "" {
			if s[0] != ',' {
				return nil, errBad
			}
			s = strings.TrimSpace(s[1:])
		}
	}
	return m, nil
}
func digestAuthorization(headers []string, user, pass, requestURI string) (string, error) {
	var m map[string]string
	var e error
	for _, h := range headers {
		h = strings.TrimSpace(h)
		if strings.HasPrefix(strings.ToLower(h), "digest ") {
			if m != nil {
				return "", errors.New("ambiguous digest challenge")
			}
			m, e = digestFields(h)
			if e != nil {
				return "", e
			}
		}
	}
	if m == nil || m["realm"] == "" || m["nonce"] == "" {
		return "", errors.New("digest challenge required")
	}
	alg := strings.ToUpper(m["algorithm"])
	if alg == "" {
		alg = "MD5"
	}
	if alg != "MD5" && alg != "SHA-256" {
		return "", errors.New("unsupported digest algorithm")
	}
	if m["userhash"] == "true" {
		return "", errors.New("unsupported digest userhash")
	}
	qop := ""
	for _, q := range strings.Split(m["qop"], ",") {
		if strings.EqualFold(strings.TrimSpace(q), "auth") {
			qop = "auth"
		}
	}
	if m["qop"] != "" && qop == "" {
		return "", errors.New("unsupported digest qop")
	}
	hash := func(s string) string {
		if alg == "MD5" {
			h := md5.Sum([]byte(s))
			return hex.EncodeToString(h[:])
		}
		h := sha256.Sum256([]byte(s))
		return hex.EncodeToString(h[:])
	}
	h1 := hash(user + ":" + m["realm"] + ":" + pass)
	h2 := hash("POST:" + requestURI)
	nonce := m["nonce"]
	var cnonce [16]byte
	if _, e := rand.Read(cnonce[:]); e != nil {
		return "", errors.New("cannot create digest nonce")
	}
	cn := hex.EncodeToString(cnonce[:])
	resume := h1 + ":" + nonce + ":" + h2
	if qop != "" {
		resume = h1 + ":" + nonce + ":00000001:" + cn + ":auth:" + h2
	}
	q := func(s string) string {
		return "\"" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "\"", "\\\"") + "\""
	}
	a := fmt.Sprintf("Digest username=%s, realm=%s, nonce=%s, uri=%s, algorithm=%s, response=%s", q(user), q(m["realm"]), q(nonce), q(requestURI), alg, q(hash(resume)))
	if qop != "" {
		a += ", qop=auth, nc=00000001, cnonce=" + q(cn)
	}
	if o := m["opaque"]; o != "" {
		a += ", opaque=" + q(o)
	}
	return a, nil
}
