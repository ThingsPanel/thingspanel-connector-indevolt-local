package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"time"
)

const maxFrame = 64 * 1024
const readPath = "/rpc/Indevolt.GetData"

type sample struct {
	remoteID string
	observed time.Time
	values   map[string]any
}

func readQuery(profile string) string {
	if profile == "grid" {
		return `{"t":[0,2101,2108,2107]}`
	}
	return `{"t":[0,6000,6002,6007]}`
}

var serialPat = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

func serialID(sn, profile string) string {
	sum := sha256.Sum256([]byte(sn + "\x00" + profile))
	return "indevolt-" + hex.EncodeToString(sum[:16])
}
func parseFrame(b []byte, profile string) (sample, error) {
	invalid := errors.New("invalid required Indevolt GetData fields")
	if len(b) > maxFrame {
		return sample{}, invalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	tok, e := d.Token()
	if e != nil || tok != json.Delim('{') {
		return sample{}, invalid
	}
	fields := map[string]any{}
	for d.More() {
		key, e := d.Token()
		if e != nil {
			return sample{}, invalid
		}
		k, ok := key.(string)
		if !ok {
			return sample{}, invalid
		}
		if _, ok := fields[k]; ok {
			return sample{}, invalid
		}
		var v any
		if d.Decode(&v) != nil {
			return sample{}, invalid
		}
		fields[k] = v
		if len(fields) > 128 {
			return sample{}, invalid
		}
	}
	tok, e = d.Token()
	if e != nil || tok != json.Delim('}') {
		return sample{}, invalid
	}
	if d.Decode(new(any)) != io.EOF {
		return sample{}, invalid
	}
	sn, ok := fields["0"].(string)
	if !ok || !serialPat.MatchString(sn) {
		return sample{}, invalid
	}
	numeric := func(k string) (float64, bool) {
		n, ok := fields[k].(json.Number)
		if !ok {
			return 0, false
		}
		f, e := strconv.ParseFloat(string(n), 64)
		return f, e == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
	}
	v := map[string]any{}
	if profile == "battery" {
		power, ok1 := numeric("6000")
		soc, ok2 := numeric("6002")
		energy, ok3 := numeric("6007")
		if !ok1 || !ok2 || !ok3 || soc < 0 || soc > 100 || energy < 0 {
			return sample{}, invalid
		}
		// Manufacturer and pinned reference disagree on sign: retain raw telemetry.
		v["battery_power_raw_w"] = power
		v["soc_percent"] = soc
		v["battery_discharge_energy_kwh"] = energy
	} else if profile == "grid" {
		imp, ok1 := numeric("2101")
		exp, ok2 := numeric("2108")
		energy, ok3 := numeric("2107")
		if !ok1 || !ok2 || !ok3 || imp < 0 || exp < 0 || energy < 0 || math.IsInf(imp-exp, 0) {
			return sample{}, invalid
		}
		v["grid_power_w"] = imp - exp
		v["ac_input_power_w"] = imp
		v["ac_output_power_w"] = exp
		v["ac_input_energy_kwh"] = energy
	} else {
		return sample{}, invalid
	}
	return sample{remoteID: serialID(sn, profile), observed: time.Now().UTC(), values: v}, nil
}
