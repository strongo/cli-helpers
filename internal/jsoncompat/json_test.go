package jsoncompat_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/strongo/cli-helpers/cliinstall"
	installui "github.com/strongo/cli-helpers/cliinstall/cliui"
	"github.com/strongo/cli-helpers/internal/jsoncompat"
	"github.com/strongo/cli-helpers/selfupdate"
	updateui "github.com/strongo/cli-helpers/selfupdate/cliui"
	"github.com/strongo/cli-helpers/skillsync"
	syncui "github.com/strongo/cli-helpers/skillsync/cliui"
)

type recordingWriter struct {
	bytes.Buffer
	writes int
	err    error
	short  bool
}

func (w *recordingWriter) Write(raw []byte) (int, error) {
	w.writes++
	if w.err != nil {
		return 0, w.err
	}
	if w.short {
		return 0, nil
	}
	return w.Buffer.Write(raw)
}

func TestPublicJSONWriterGoldenBytesAndBoundaries(t *testing.T) {
	text := "<>&\u2028\u2029雪\xff"
	rows := []installui.Row{{Entry: cliinstall.Entry{ID: "tool", Description: text}, Status: cliinstall.Status{ID: "tool"}}}
	writers := map[string]func(io.Writer) error{
		"list":   func(w io.Writer) error { return installui.WriteListJSON(w, io.Discard, text, rows) },
		"result": func(w io.Writer) error { return installui.WriteResultJSON(w, io.Discard, text, rows, nil) },
		"uninstall": func(w io.Writer) error {
			return installui.WriteUninstallJSON(w, text, []installui.UninstallRow{{Entry: cliinstall.Entry{ID: "tool"}}})
		},
		"upgrade": func(w io.Writer) error {
			return installui.WriteUpgradeReportJSON(w, io.Discard, text, []installui.UpgradeRow{{Entry: cliinstall.Entry{ID: "tool"}}}, nil)
		},
		"outcome": func(w io.Writer) error { return updateui.WriteOutcomeJSON(w, selfupdate.Outcome{Target: text}) },
		"check": func(w io.Writer) error {
			return updateui.WriteCheckJSON(w, selfupdate.Config{}, selfupdate.CheckResult{Current: text}, selfupdate.Detection{})
		},
		"skills": func(w io.Writer) error {
			return syncui.WriteTargetJSON(w, []syncui.TargetReport{{Harness: text, Dir: "/fixture", Report: skillsync.Report{Dir: "/fixture"}}})
		},
	}
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/" + name + ".golden")
			if err != nil {
				t.Fatal(err)
			}
			out := &recordingWriter{}
			if err := write(out); err != nil || !bytes.Equal(out.Bytes(), want) || out.writes != 1 {
				t.Fatalf("bytes=%q writes=%d error=%v; want %q", out.Bytes(), out.writes, err, want)
			}
			failure := errors.New("fixture writer failed")
			out = &recordingWriter{err: failure}
			if err := write(out); err != failure || out.writes != 1 {
				t.Fatalf("writer error=%v writes=%d", err, out.writes)
			}
			out = &recordingWriter{short: true}
			if err := write(out); err != nil || out.writes != 1 {
				t.Fatalf("legacy short write=%v writes=%d", err, out.writes)
			}
		})
	}
}

type customValue struct{ failure error }

func (c customValue) MarshalJSON() ([]byte, error) {
	return []byte(` {"z": "<>&", "n": -0} `), c.failure
}

type nestedValue struct {
	Duration time.Duration   `json:"duration"`
	Number   json.Number     `json:"number"`
	Raw      json.RawMessage `json:"raw"`
	Values   []any           `json:"values"`
	Empty    []any           `json:"empty,omitempty"`
}

func TestWriteLegacyNestedValuesAndErrors(t *testing.T) {
	failure := errors.New("custom fixture failure")
	values := []any{nil, []any(nil), []any{}, map[string]any{"z": nil, "a": []byte(nil)},
		nestedValue{Duration: time.Second + 1, Number: json.Number("9007199254740993"), Raw: json.RawMessage(` {"b": 1e2, "b": null} `), Values: []any{int64(math.MaxInt64), math.Copysign(0, -1), "<>&\u2028\u2029雪\xff", []byte{0, 255}, customValue{}}},
		customValue{failure: failure}, json.RawMessage(`{"broken":`), math.Inf(1), make(chan int)}
	for _, indent := range []string{"", "  "} {
		for _, value := range values {
			old, new := &recordingWriter{}, &recordingWriter{}
			enc := json.NewEncoder(old)
			enc.SetIndent("", indent)
			wantErr := enc.Encode(value)
			gotErr := jsoncompat.Write(new, value, indent)
			if !bytes.Equal(old.Bytes(), new.Bytes()) || old.writes != new.writes || reflect.TypeOf(gotErr) != reflect.TypeOf(wantErr) || errorText(gotErr) != errorText(wantErr) {
				t.Fatalf("%T indent%q got=%q/%T %v/%d want=%q/%T %v/%d", value, indent, new.Bytes(), gotErr, gotErr, new.writes, old.Bytes(), wantErr, wantErr, old.writes)
			}
			if errors.Is(gotErr, failure) != errors.Is(wantErr, failure) {
				t.Fatal("custom error identity changed")
			}
		}
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type decodedValue struct {
	A        int
	Map      map[string]int
	Raw      json.RawMessage
	Values   []any
	Duration time.Duration
}
type dataErrorReader struct {
	data []byte
	err  error
}

func (r *dataErrorReader) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, r.err
}

func compareDecoders(t *testing.T, source string, reader func(string) io.Reader, strict bool) {
	t.Helper()
	old, new := json.NewDecoder(reader(source)), jsoncompat.NewDecoder(reader(source))
	if strict {
		old.DisallowUnknownFields()
		new.DisallowUnknownFields()
	}
	for i := 0; i < 3; i++ {
		want, got := decodedValue{A: 7, Map: map[string]int{"keep": 1}}, decodedValue{A: 7, Map: map[string]int{"keep": 1}}
		wantErr, gotErr := old.Decode(&want), new.Decode(&got)
		if !reflect.DeepEqual(want, got) || !reflect.DeepEqual(wantErr, gotErr) {
			t.Fatalf("input=%q strict=%t decode%d got=%#v/%T %#v want=%#v/%T %#v", source, strict, i, got, gotErr, gotErr, want, wantErr, wantErr)
		}
	}
}

func TestDecoderLegacyFramingMutationAndErrors(t *testing.T) {
	sources := []string{"", " \n", "null", `{}`, `{} {} junk`, `{"A":1,"a":2,"Map":{"x":1,"x":2}}`, `{"A":"bad","Map":{"x":2}} {"A":3}`, `{"unknown":true,"A":"bad","Map":{"x":2}}`, `{"Raw":{"a":1,"a":2},"Values":[9007199254740993,-0,null],"Duration":1}`, "{\"Raw\":\"\xff\",\"A\":\"bad\"}", `{"Raw":"\ud800","A":3}`, `{"A":9223372036854775808}`, `{"A":1.0}`, `{"A":1,}`, `[true]`}
	complete := `{"A":1,"Map":{"x":2},"Raw":[null]}`
	for i := 0; i < len(complete); i++ {
		sources = append(sources, complete[:i])
	}
	sentinel := errors.New("fixture reader error")
	readers := []func(string) io.Reader{
		func(s string) io.Reader { return strings.NewReader(s) },
		func(s string) io.Reader { return iotest.OneByteReader(strings.NewReader(s)) },
		func(s string) io.Reader { return &dataErrorReader{data: []byte(s), err: sentinel} },
	}
	for _, source := range sources {
		for _, reader := range readers {
			for _, strict := range []bool{false, true} {
				compareDecoders(t, source, reader, strict)
			}
		}
	}
}

func TestDecoderRetainsAppendableBufferSemantics(t *testing.T) {
	oldBuffer, newBuffer := bytes.NewBufferString(`{"A":1}`), bytes.NewBufferString(`{"A":1}`)
	old, new := json.NewDecoder(oldBuffer), jsoncompat.NewDecoder(newBuffer)
	for _, source := range []string{"", ` {"A":"bad"}`, ` {"A":3}`} {
		oldBuffer.WriteString(source)
		newBuffer.WriteString(source)
		var want, got decodedValue
		if wantErr, gotErr := old.Decode(&want), new.Decode(&got); !reflect.DeepEqual(want, got) || !reflect.DeepEqual(wantErr, gotErr) {
			t.Fatalf("append %q: %#v/%v %#v/%v", source, want, wantErr, got, gotErr)
		}
	}
}
