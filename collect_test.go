package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/promslog"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// gather collects the metrics with a fake SendGrid API.
func gather(t *testing.T, status int, body string) map[string]float64 {
	t.Helper()

	*sendGridAPIKey, *sendGridUserName = "key", "user"
	previous := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = previous })
	http.DefaultClient.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		if got := r.Header.Get("Authorization"); got != "Bearer key" {
			t.Errorf("Authorization = %q", got)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})

	registry := prometheus.NewRegistry()
	registry.MustRegister(collector(promslog.NewNopLogger()))
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}

	values := map[string]float64{}
	for _, f := range families {
		m := f.GetMetric()[0]
		if l := m.GetLabel()[0]; l.GetName() != "user_name" || l.GetValue() != "user" {
			t.Errorf("%s: unexpected label %v", f.GetName(), l)
		}
		values[f.GetName()] = m.GetGauge().GetValue()
	}
	return values
}

func TestCollect(t *testing.T) {
	got := gather(t, http.StatusOK, `[{"date":"2026-01-01","stats":[{"metrics":{"requests":12,"delivered":10,"bounces":2}}]}]`)
	if len(got) != 16 {
		t.Errorf("got %d metrics, want 16", len(got))
	}
	for name, want := range map[string]float64{"sendgrid_requests": 12, "sendgrid_delivered": 10, "sendgrid_bounces": 2, "sendgrid_opens": 0} {
		if v, ok := got[name]; !ok || v != want {
			t.Errorf("%s = %v (present: %v), want %v", name, v, ok, want)
		}
	}
}

func TestCollectAPIError(t *testing.T) {
	if got := gather(t, http.StatusUnauthorized, `{}`); len(got) != 0 {
		t.Errorf("got %v, want no metric", got)
	}
}
