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

// gather collects the metrics with a fake SendGrid API: path -> body, 403 for the other paths.
func gather(t *testing.T, bodies map[string]string) map[string]float64 {
	t.Helper()

	*sendGridAPIKey, *sendGridUserName = "key", "user"
	previous := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = previous })
	http.DefaultClient.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		if got := r.Header.Get("Authorization"); got != "Bearer key" {
			t.Errorf("Authorization = %q", got)
		}
		body, ok := bodies[r.URL.Path]
		status := http.StatusOK
		if !ok {
			status = http.StatusForbidden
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
		labels := map[string]string{}
		for _, l := range m.GetLabel() {
			labels[l.GetName()] = l.GetValue()
		}
		if labels["user_name"] != "user" {
			t.Errorf("%s: unexpected labels %v", f.GetName(), labels)
		}
		values[f.GetName()] = m.GetGauge().GetValue()
	}
	return values
}

const stats = `[{"date":"2026-01-01","stats":[{"metrics":{"requests":12,"delivered":10,"bounces":2}}]}]`

func check(t *testing.T, got map[string]float64, count int, want map[string]float64) {
	t.Helper()
	if len(got) != count {
		t.Errorf("got %d metrics, want %d", len(got), count)
	}
	for name, w := range want {
		if v, ok := got[name]; !ok || v != w {
			t.Errorf("%s = %v (present: %v), want %v", name, v, ok, w)
		}
	}
}

func TestCollect(t *testing.T) {
	got := gather(t, map[string]string{"/v3/stats": stats})
	check(t, got, 16, map[string]float64{"sendgrid_requests": 12, "sendgrid_delivered": 10, "sendgrid_bounces": 2, "sendgrid_opens": 0})
}

func TestCollectAPIError(t *testing.T) {
	check(t, gather(t, nil), 0, nil)
}

func TestCollectAccount(t *testing.T) {
	*accountMetrics = true
	t.Cleanup(func() { *accountMetrics = false })

	got := gather(t, map[string]string{"/v3/stats": stats, "/v3/user/account": `{"type":"paid","reputation":99.7}`})
	check(t, got, 18, map[string]float64{"sendgrid_reputation": 99.7, "sendgrid_account_info": 1, "sendgrid_requests": 12})

	// a key without the scope must not lose the stats
	check(t, gather(t, map[string]string{"/v3/stats": stats}), 16, map[string]float64{"sendgrid_requests": 12})
}
