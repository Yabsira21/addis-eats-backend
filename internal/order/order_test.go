package order

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestPhoneLogValueRedactsFullNumber(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	o, err := New("u-1", "Bole", "0911223344", []Item{{DishID: "d1", Name: "Doro Wat", PriceSantim: 18500, Quantity: 1}})
	if err != nil {
		t.Fatal(err)
	}

	// Even if someone logs the entire Order struct, the full phone number never appears.
	logger.Info("order debug", "order", o)

	out := buf.String()
	if strings.Contains(out, "0911223344") {
		t.Fatalf("full phone number leaked into log: %s", out)
	}
	if !strings.Contains(out, "********44") {
		t.Fatalf("expected redacted phone ending in 44, got: %s", out)
	}
}
