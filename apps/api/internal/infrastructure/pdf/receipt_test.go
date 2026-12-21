package pdf

import (
	"bytes"
	"testing"
	"time"
)

func TestRenderReceiptIsValidPDF(t *testing.T) {
	body := RenderReceipt(Receipt{
		EventName:     "Noche Sonora Madrid 2026",
		VenueName:     "Recinto Ferial Sur",
		City:          "Madrid",
		StartsAt:      time.Date(2026, 6, 20, 19, 0, 0, 0, time.UTC),
		HolderName:    "Sofía Ruiz",
		HolderEmail:   "asistente@pase.example.test",
		ZoneName:      "Pista General",
		SeatLabel:     "Pista · de pie",
		Reference:     "NS-0001",
		ReentryPolicy: "Hasta 1 reentrada",
		Status:        "valid",
	})
	if !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatalf("missing PDF header: %q", body[:min(12, len(body))])
	}
	if !bytes.Contains(body, []byte("%%EOF")) {
		t.Fatal("missing EOF marker")
	}
	if !bytes.Contains(body, []byte("NS-0001")) {
		t.Fatal("missing ticket reference")
	}
}
