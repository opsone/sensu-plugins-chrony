package main

import (
	"testing"
	"time"

	"github.com/sensu/sensu-plugin-sdk/sensu"
)

const (
	syncedOutput   = "AC120002,172.18.0.2,4,1793637302.540862724,0.150027901,0.000013283,0.000015662,-3.136,0.785,12.448,0.299808651,0.000037704,1.0,Normal\n"
	unsyncedOutput = "00000000,,0,0.000000000,0.000000000,0.000000000,0.000000000,0.000,0.000,0.000,1.000000000,1.000000000,0.0,Not synchronised\n"
)

func TestParseTracking(t *testing.T) {
	got, err := parseTracking(syncedOutput)
	if err != nil {
		t.Fatal(err)
	}
	want := Tracking{
		Source:  "172.18.0.2",
		Stratum: 4,
		RefTime: time.Unix(1793637302, 540862724),
		Offset:  0.150027901,
		Leap:    "Normal",
	}
	if got.Source != want.Source || got.Stratum != want.Stratum || got.Offset != want.Offset || got.Leap != want.Leap ||
		got.RefTime.Sub(want.RefTime).Abs() > time.Microsecond {
		t.Errorf("parseTracking() = %+v, want %+v", got, want)
	}

	got, err = parseTracking(unsyncedOutput)
	if err != nil {
		t.Fatal(err)
	}
	if !got.RefTime.IsZero() || got.Leap != notSynchronised {
		t.Errorf("parseTracking(unsynced) = %+v", got)
	}

	for _, bad := range []string{
		"",
		"506 Cannot talk to daemon",
		"AC120002,x,four,1.0,0.1,0,0,0,0,0,0,0,1.0,Normal",
		"AC120002,x,4,now,0.1,0,0,0,0,0,0,0,1.0,Normal",
		"AC120002,x,4,1.0,slow,0,0,0,0,0,0,0,1.0,Normal",
	} {
		if _, err := parseTracking(bad); err == nil {
			t.Errorf("parseTracking(%q): expected an error", bad)
		}
	}
}

// From a production server: the selected source has had no good sample for 13863s
// (delay too high), the combined ones keep receiving them.
const sourcesOutput = `^,*,2001:678:8::123,2,10,377,13863,-0.002702940,0.000826849,0.090275206
^,+,2001:41d0:701:1100::285d,2,10,377,579,0.003829772,0.003829772,0.041617952
^,+,172.233.248.179,2,10,377,155,0.001659137,0.001659137,0.019646252
^,-,2a02:c6c1:4:20f::2,2,10,377,12,0.000503763,0.000503763,0.034905016
^,?,192.0.2.1,0,6,0,4294967295,0.000000000,0.000000000,0.000000000
`

func TestParseSources(t *testing.T) {
	sample, found, err := parseSources(sourcesOutput)
	if err != nil {
		t.Fatal(err)
	}
	want := SourceSample{Source: "172.233.248.179", LastRx: 155 * time.Second, Offset: -0.001659137}
	if !found || sample != want {
		t.Errorf("parseSources() = %+v, %v, want %+v, true", sample, found, want)
	}

	for _, out := range []string{"", "^,-,10.0.0.1,2,6,377,1,0,0,0\n^,?,10.0.0.2,0,6,0,4294967295,0,0,0\n"} {
		if _, found, err := parseSources(out); err != nil || found {
			t.Errorf("parseSources(%q) = %v, %v, want no source", out, found, err)
		}
	}

	for _, bad := range []string{
		"506 Cannot talk to daemon",
		"^,*,10.0.0.1,2,6,377,now,0,0,0",
		"^,*,10.0.0.1,2,6,377,-1,0,0,0",
		"^,*,10.0.0.1,2,6,377,1,fast,0,0",
	} {
		if _, _, err := parseSources(bad); err == nil {
			t.Errorf("parseSources(%q): expected an error", bad)
		}
	}
}

func TestEvaluate(t *testing.T) {
	now := time.Unix(1793640000, 0)
	th := Thresholds{WarnOffset: 50, CritOffset: 100, WarnAge: time.Hour, CritAge: 4 * time.Hour}
	synced := func(offset float64, age time.Duration) Tracking {
		return Tracking{Source: "10.0.0.1", Stratum: 3, RefTime: now.Add(-age), Offset: offset, Leap: "Normal"}
	}
	withSample := func(t Tracking, offset float64, age time.Duration) Tracking {
		t.LastSample = Sample{Source: "10.0.0.2", Time: now.Add(-age), Offset: offset}
		return t
	}

	tests := []struct {
		name string
		t    Tracking
		want Result
	}{
		{
			name: "synchronised",
			t:    synced(0.000012, 64*time.Second),
			want: Result{sensu.CheckStateOK, "synchronised to 10.0.0.1 (stratum 3), offset 0.012ms slow, last sync 1m4s ago"},
		},
		{
			name: "fast clock below warning",
			t:    synced(-0.0499, time.Second),
			want: Result{sensu.CheckStateOK, "synchronised to 10.0.0.1 (stratum 3), offset 49.900ms fast, last sync 1s ago"},
		},
		{
			name: "offset warning",
			t:    synced(-0.05, time.Second),
			want: Result{sensu.CheckStateWarning, "synchronised to 10.0.0.1 (stratum 3), offset 50.000ms fast (warning >= 50ms), last sync 1s ago"},
		},
		{
			name: "offset critical",
			t:    synced(0.150028, time.Second),
			want: Result{sensu.CheckStateCritical, "synchronised to 10.0.0.1 (stratum 3), offset 150.028ms slow (critical >= 100ms), last sync 1s ago"},
		},
		{
			name: "stale warning",
			t:    synced(0.000001, 2*time.Hour),
			want: Result{sensu.CheckStateWarning, "synchronised to 10.0.0.1 (stratum 3), offset 0.001ms slow, last sync 2h0m0s ago (warning >= 1h0m0s)"},
		},
		{
			name: "stale critical",
			t:    synced(0.000001, 5*time.Hour),
			want: Result{sensu.CheckStateCritical, "synchronised to 10.0.0.1 (stratum 3), offset 0.001ms slow, last sync 5h0m0s ago (critical >= 4h0m0s)"},
		},
		{
			name: "offset critical wins over stale warning",
			t:    synced(0.2, 2*time.Hour),
			want: Result{sensu.CheckStateCritical, "synchronised to 10.0.0.1 (stratum 3), offset 200.000ms slow (critical >= 100ms), last sync 2h0m0s ago (warning >= 1h0m0s)"},
		},
		{
			name: "stale clock update, fresh sample of a combined source",
			t:    withSample(synced(-0.003229, 5*time.Hour), -0.001659, 155*time.Second),
			want: Result{sensu.CheckStateOK, "synchronised to 10.0.0.1 (stratum 3), offset 3.229ms fast, last sync 2m35s ago with 10.0.0.2, offset 1.659ms fast"},
		},
		{
			name: "sample older than the clock update",
			t:    withSample(synced(0.000012, 64*time.Second), 0.2, 10*time.Minute),
			want: Result{sensu.CheckStateOK, "synchronised to 10.0.0.1 (stratum 3), offset 0.012ms slow, last sync 1m4s ago"},
		},
		{
			name: "fresh sample, clock drifted from the source: warning",
			t:    withSample(synced(-0.003229, 5*time.Hour), 0.06, 155*time.Second),
			want: Result{sensu.CheckStateWarning, "synchronised to 10.0.0.1 (stratum 3), offset 3.229ms fast, last sync 2m35s ago with 10.0.0.2, offset 60.000ms slow (warning >= 50ms)"},
		},
		{
			name: "fresh sample, clock drifted from the source: critical",
			t:    withSample(synced(-0.003229, 5*time.Hour), -0.15, 155*time.Second),
			want: Result{sensu.CheckStateCritical, "synchronised to 10.0.0.1 (stratum 3), offset 3.229ms fast, last sync 2m35s ago with 10.0.0.2, offset 150.000ms fast (critical >= 100ms)"},
		},
		{
			name: "stale clock update and samples",
			t:    withSample(synced(0.000001, 5*time.Hour), 0.000002, 2*time.Hour),
			want: Result{sensu.CheckStateWarning, "synchronised to 10.0.0.1 (stratum 3), offset 0.001ms slow, last sync 2h0m0s ago (warning >= 1h0m0s) with 10.0.0.2, offset 0.002ms slow"},
		},
		{
			name: "ref time in the future",
			t:    synced(0, -time.Minute),
			want: Result{sensu.CheckStateOK, "synchronised to 10.0.0.1 (stratum 3), offset 0.000ms slow, last sync 0s ago"},
		},
		{
			name: "not synchronised",
			t:    Tracking{Leap: notSynchronised},
			want: Result{sensu.CheckStateCritical, "clock not synchronised (no usable NTP source)"},
		},
		{
			name: "never updated",
			t:    Tracking{Source: "10.0.0.1", Stratum: 3, Leap: "Normal"},
			want: Result{sensu.CheckStateCritical, "clock not synchronised (no usable NTP source)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := evaluate(tt.t, th, now); got != tt.want {
				t.Errorf("evaluate() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestThresholdsValidate(t *testing.T) {
	valid := Thresholds{WarnOffset: 50, CritOffset: 100, WarnAge: time.Hour, CritAge: 4 * time.Hour}
	if err := valid.validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	equal := Thresholds{WarnOffset: 100, CritOffset: 100, WarnAge: time.Hour, CritAge: time.Hour}
	if err := equal.validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	for name, th := range map[string]Thresholds{
		"zero offset":     {WarnOffset: 0, CritOffset: 100, WarnAge: time.Hour, CritAge: 4 * time.Hour},
		"warn > crit":     {WarnOffset: 200, CritOffset: 100, WarnAge: time.Hour, CritAge: 4 * time.Hour},
		"negative age":    {WarnOffset: 50, CritOffset: 100, WarnAge: -time.Hour, CritAge: 4 * time.Hour},
		"age warn > crit": {WarnOffset: 50, CritOffset: 100, WarnAge: 5 * time.Hour, CritAge: 4 * time.Hour},
	} {
		if err := th.validate(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
