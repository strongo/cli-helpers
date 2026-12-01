package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestReleaseDecoderLegacyFirstValueAndErrors(t *testing.T) {
	sources := []string{"", `null`, `[]`, `[] {"trailing":true}`, `[{"TAG_NAME":"v1.0.0","tag_name":"v2.0.0","draft":false}] junk`, `[{"tag_name":null}]`, `[{"tag_name":42}]`, `[{"tag_name":"\ud800"}]`, "[{\"tag_name\":\"\xff\"}]", `[{"draft":"bad","tag_name":"v1.0.0"}]`}
	complete := `[{"tag_name":"v1.2.3","draft":false}]`
	for i := 0; i < len(complete); i++ {
		sources = append(sources, complete[:i])
	}
	for _, source := range sources {
		var want []releaseJSON
		wantErr := json.NewDecoder(strings.NewReader(source)).Decode(&want)
		if wantErr != nil {
			want = nil
		}
		cfg := Config{ReleasesAPIURL: "https://fixture.invalid/releases", HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(source))}, nil
		})}}
		got, gotErr := cfg.fetchReleases(context.Background())
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(errors.Unwrap(gotErr), wantErr) {
			t.Fatalf("input=%q got=%#v/%T %#v want=%#v/%T %#v", source, got, errors.Unwrap(gotErr), errors.Unwrap(gotErr), want, wantErr, wantErr)
		}
	}
}
