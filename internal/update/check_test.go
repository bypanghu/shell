package update

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheck(t *testing.T) {
	const latest = `{"tag_name":"v0.1.10"}`
	for _, tc := range []struct {
		name, current string
		status        int
		body          string
		want          Result
		wantErr       bool
	}{
		{"new release", "0.1.9", 200, latest, Result{"v0.1.10", true}, false},
		{"same version", "0.1.10", 200, latest, Result{"v0.1.10", false}, false},
		{"local ahead", "0.2.0", 200, latest, Result{"v0.1.10", false}, false},
		{"local unversioned", "", 200, latest, Result{"v0.1.10", false}, false},
		{"no releases yet", "0.1.0", 404, `{"message":"Not Found"}`, Result{}, false},
		{"rate limited", "0.1.0", 403, "", Result{}, true},
		{"invalid response", "0.1.0", 200, "{", Result{}, true},
		{"invalid tag", "0.1.0", 200, `{"tag_name":"../other"}`, Result{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer s.Close()
			got, err := check(context.Background(), s.Client(), s.URL, tc.current)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("got %+v, %v; want %+v, error=%t", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
