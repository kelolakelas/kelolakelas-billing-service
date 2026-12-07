package email

import (
	"context"
	"encoding/json"
	"github.com/kelolakelas/kelolakelas-billing-service/internal/domain"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestLocalEmailTransport(t *testing.T) {
	var count atomic.Int32
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Method != "POST" || r.URL.Path != "/emails" || r.Header.Get("Authorization") != "Bearer dummy-fixture-key" || r.Header.Get("Idempotency-Key") != "fixture-idempotency" {
			t.Error("request contract changed")
		}
		var body struct {
			From    string
			To      []string
			Subject string
			Html    string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.From != "fixture@example.test" || len(body.To) != 1 || body.To[0] != "parent@example.test" || body.Subject != "Fixture" || body.Html != "<p>Fixture</p>" {
			t.Errorf("payload changed: %+v", body)
		}
		w.WriteHeader(200)
	}))
	defer sink.Close()
	c, err := NewResendClientWithEndpoint("dummy-fixture-key", "fixture@example.test", sink.URL)
	if err != nil {
		t.Fatal(err)
	}
	msg := domain.EmailMessage{To: "parent@example.test", Subject: "Fixture", HTML: "<p>Fixture</p>", IdempotencyKey: "fixture-idempotency"}
	if err := c.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if count.Load() != 1 {
		t.Fatal("no measured send")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Send(ctx, msg); err == nil {
		t.Fatal("canceled context ignored")
	}
	if count.Load() != 1 {
		t.Fatal("canceled send reached sink")
	}
}

func TestEmailNoRedirect(t *testing.T) {
	var count atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1) }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(307)
	}))
	defer source.Close()
	c, err := NewResendClientWithEndpoint("dummy-fixture-key", "fixture@example.test", source.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Send(context.Background(), domain.EmailMessage{To: "parent@example.test"}); err == nil {
		t.Fatal("redirect accepted")
	}
	if count.Load() != 0 {
		t.Fatal("request leaked")
	}
}
