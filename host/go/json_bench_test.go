package host_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// records is the sample the bridge's targets are measured on
// (design/CLI-BASE-LAYER.0.md §7 and Appendix A): 10,000 records, 1.3 MB
// of JSON.
func records() []byte {
	var b bytes.Buffer
	b.WriteByte('[')
	for i := range 10000 {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"record-%d","email":"user%d@example.com","active":%t,"score":%d.%02d,"tags":["alpha","beta"],"note":null}`,
			i, i, i, i%2 == 0, i%100, i%97)
	}
	b.WriteByte(']')
	return b.Bytes()
}

// The four benchmarks below are the two targets, each beside what it is
// measured against:
//
//	go test -run '^$' -bench 'JSON' -benchmem ./host/go
//
// FromJSON is to stay within 1.3 times json.Unmarshal into an any, and
// ToJSON within 1.5 times json.Marshal of that any.

func BenchmarkFromJSON(b *testing.B) {
	data := records()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := host.FromJSON(bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFromJSONAgainstUnmarshal(b *testing.B) {
	data := records()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		var x any
		if err := json.Unmarshal(data, &x); err != nil {
			b.Fatal(err)
		}
	}
}

// What FromJSON replaces: json.Unmarshal into an any, and the bridge over
// the result.
func BenchmarkFromJSONAgainstUnmarshalAndBridge(b *testing.B) {
	data := records()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		var x any
		if err := json.Unmarshal(data, &x); err != nil {
			b.Fatal(err)
		}
		if _, err := core.FromNativeStrict(x); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkToJSON(b *testing.B) {
	data := records()
	v, err := host.FromJSON(bytes.NewReader(data))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if err := host.ToJSON(io.Discard, v); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkToJSONAgainstMarshal(b *testing.B) {
	data := records()
	var x any
	if err := json.Unmarshal(data, &x); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := json.Marshal(x); err != nil {
			b.Fatal(err)
		}
	}
}

// No test holds a time: on a machine it shares, a benchmark moves by a
// fifth from run to run. What a test can hold is what the times are made
// of. The reader allocates for the values it makes and for nothing else —
// 33 times a record of the sample, where a reader on encoding/json's token
// stream allocates 50 times — and the writer once for each map, and a few
// times for the text. The counts are those of linux/amd64; the ceilings
// leave room for another platform, the race detector and coverage.
func TestJSONAllocations(t *testing.T) {
	data := records()
	v, err := host.FromJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	const perRecord = 10000
	read := testing.AllocsPerRun(3, func() {
		if _, err := host.FromJSON(bytes.NewReader(data)); err != nil {
			t.Error(err)
		}
	}) / perRecord
	written := testing.AllocsPerRun(3, func() {
		if err := host.ToJSON(io.Discard, v); err != nil {
			t.Error(err)
		}
	}) / perRecord
	t.Logf("allocations a record: FromJSON %.2f, ToJSON %.2f", read, written)
	if read > 40 {
		t.Errorf("FromJSON allocates %.1f times a record, past its ceiling of 40", read)
	}
	if written > 2 {
		t.Errorf("ToJSON allocates %.1f times a record, past its ceiling of 2", written)
	}
}

// The sample reads back as it was written: FromJSON and ToJSON are each
// other's inverse on it, byte for byte, with one difference the two
// agree on — a whole Float in the Integer range is an Integer.
func TestJSONSampleRoundTrip(t *testing.T) {
	data := records()
	v, err := host.FromJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := host.ToJSON(&out, v); err != nil {
		t.Fatal(err)
	}
	// "score":7.00 is read as the Integer 7, and written 7; a score with
	// a fraction is written with the fewest digits (7.5 for 7.50).
	again, err := host.FromJSON(&out)
	if err != nil {
		t.Fatal(err)
	}
	if again.String() != v.String() {
		t.Error("the sample does not read back as the value it was written from")
	}
}
