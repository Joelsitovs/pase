package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
)

const SecurityNotice = "Comprobante informativo: para entrar en puerta se requiere el QR dinámico en directo"

type Receipt struct {
	EventName     string
	VenueName     string
	City          string
	StartsAt      time.Time
	HolderName    string
	HolderEmail   string
	ZoneName      string
	SeatLabel     string
	Reference     string
	ReentryPolicy string
	Status        string
}

func FromPass(pass domain.TicketPass) Receipt {
	seat := "General"
	if pass.Ticket.SeatLabel != nil && strings.TrimSpace(*pass.Ticket.SeatLabel) != "" {
		seat = *pass.Ticket.SeatLabel
	}
	ref := pass.Ticket.ID.String()
	if pass.Ticket.ExternalRef != nil && strings.TrimSpace(*pass.Ticket.ExternalRef) != "" {
		ref = *pass.Ticket.ExternalRef
	}
	return Receipt{
		EventName:     pass.Event.Name,
		VenueName:     pass.Event.VenueName,
		City:          pass.Event.City,
		StartsAt:      pass.Event.StartsAt,
		HolderName:    pass.Ticket.HolderName,
		HolderEmail:   pass.Ticket.HolderEmail,
		ZoneName:      pass.Zone.Name,
		SeatLabel:     seat,
		Reference:     ref,
		ReentryPolicy: policyLabel(pass.Zone),
		Status:        string(pass.Ticket.Status),
	}
}

func policyLabel(zone domain.Zone) string {
	switch zone.Policy() {
	case domain.ReentryLimited:
		if zone.MaxReentries == 1 {
			return "Hasta 1 reentrada"
		}
		return fmt.Sprintf("Hasta %d reentradas", zone.MaxReentries)
	case domain.ReentryUnlimited:
		return "Ilimitada"
	default:
		return "Sin reentrada"
	}
}

func RenderReceipt(r Receipt) []byte {
	lines := []string{
		"PASE  ·  COMPROBANTE DE ENTRADA",
		"",
		"Evento: " + r.EventName,
		"Recinto: " + r.VenueName + " · " + r.City,
		"Fecha: " + r.StartsAt.UTC().Format("02/01/2006 15:04 UTC"),
		"Titular: " + r.HolderName,
		"Correo: " + r.HolderEmail,
		"Zona: " + r.ZoneName,
		"Asiento: " + r.SeatLabel,
		"Referencia: " + r.Reference,
		"Reentrada: " + r.ReentryPolicy,
		"Estado: " + r.Status,
		"",
		SecurityNotice,
	}

	var content bytes.Buffer
	content.WriteString("BT\n/F1 16 Tf\n50 780 Td\n")
	content.WriteString("(" + pdfEscape(lines[0]) + ") Tj\n")
	content.WriteString("/F1 11 Tf\n")
	for _, line := range lines[1:] {
		content.WriteString("0 -18 Td\n")
		content.WriteString("(" + pdfEscape(line) + ") Tj\n")
	}
	content.WriteString("ET\n")
	stream := content.Bytes()

	var body bytes.Buffer
	offsets := make([]int, 6)
	write := func(s string) { body.WriteString(s) }
	write("%PDF-1.4\n")
	offsets[1] = body.Len()
	write("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	offsets[2] = body.Len()
	write("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	offsets[3] = body.Len()
	write("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")
	offsets[4] = body.Len()
	write(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n", len(stream)))
	body.Write(stream)
	write("\nendstream\nendobj\n")
	offsets[5] = body.Len()
	write("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>\nendobj\n")
	xref := body.Len()
	write("xref\n0 6\n")
	write("0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		write(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	write(fmt.Sprintf("trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref))
	return body.Bytes()
}

func pdfEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
		case '\\', '(', ')':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n', '\r':
			b.WriteString(" ")
		default:
			if r < 128 {
				b.WriteRune(r)
				continue
			}
			if encoded, ok := winAnsi[r]; ok {
				b.WriteByte('\\')
				b.WriteString(fmt.Sprintf("%03o", encoded))
				continue
			}
			b.WriteByte('?')
		}
	}
	return b.String()
}

var winAnsi = map[rune]byte{
	'Á': 0xC1, 'É': 0xC9, 'Í': 0xCD, 'Ó': 0xD3, 'Ú': 0xDA, 'Ü': 0xDC, 'Ñ': 0xD1,
	'á': 0xE1, 'é': 0xE9, 'í': 0xED, 'ó': 0xF3, 'ú': 0xFA, 'ü': 0xFC, 'ñ': 0xF1,
	'·': 0xB7, '¿': 0xBF, '¡': 0xA1, 'º': 0xBA, 'ª': 0xAA,
}
