package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/Joelsitovs/pase/apps/api/internal/domain"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/crypto"
	"github.com/Joelsitovs/pase/apps/api/internal/infrastructure/postgres"
	"github.com/google/uuid"
)

const DemoPassword = "demo-1234"

type holderSeed struct {
	name, email, seat, ref string
	event                  uuid.UUID
	zone                   uuid.UUID
	status                 domain.TicketStatus
}

type Resetter struct {
	Store *postgres.Store
}

func (r Resetter) Reset(ctx context.Context) error {
	return Apply(ctx, r.Store)
}

func Apply(ctx context.Context, store *postgres.Store) error {
	hash, err := crypto.HashPassword(DemoPassword)
	if err != nil {
		return err
	}
	now := time.Now().UTC()

	organizer, err := store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "organizador@pase.example.test", PasswordHash: hash,
		FullName: "Lucía Méndez", Role: domain.RoleOrganizer, CreatedAt: now,
	})
	if err != nil {
		return err
	}
	operator, err := store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "puerta@pase.example.test", PasswordHash: hash,
		FullName: "Carlos Vega", Role: domain.RoleGateOperator, CreatedAt: now,
	})
	if err != nil {
		return err
	}
	attendee, err := store.UpsertByEmail(ctx, domain.User{
		ID: uuid.New(), Email: "asistente@pase.example.test", PasswordHash: hash,
		FullName: "Sofía Ruiz", Role: domain.RoleAttendee, CreatedAt: now,
	})
	if err != nil {
		return err
	}

	noche, err := store.UpsertEventBySlug(ctx, domain.Event{
		ID: uuid.New(), Slug: "noche-sonora-madrid-2026", Name: "Noche Sonora Madrid 2026",
		VenueName: "Recinto Ferial Sur", City: "Madrid",
		StartsAt: time.Date(2026, 6, 20, 19, 0, 0, 0, time.UTC),
		EndsAt:   time.Date(2026, 6, 21, 4, 0, 0, 0, time.UTC),
		Status:   domain.EventLive, TotalCapacity: 4200, CreatedBy: organizer.ID, CreatedAt: now,
	})
	if err != nil {
		return err
	}
	costa, err := store.UpsertEventBySlug(ctx, domain.Event{
		ID: uuid.New(), Slug: "festival-costa-sur-2026", Name: "Festival Costa Sur 2026",
		VenueName: "Puerto de la Farola", City: "Málaga",
		StartsAt: time.Date(2026, 7, 11, 17, 30, 0, 0, time.UTC),
		EndsAt:   time.Date(2026, 7, 12, 3, 0, 0, 0, time.UTC),
		Status:   domain.EventDraft, TotalCapacity: 2800, CreatedBy: organizer.ID, CreatedAt: now,
	})
	if err != nil {
		return err
	}

	pista, err := upsertZone(ctx, store, noche.ID, "Pista General", "PISTA", 2800, "#22D3EE", domain.ReentryLimited, 1)
	if err != nil {
		return err
	}
	grada, err := upsertZone(ctx, store, noche.ID, "Grada Norte", "GRADA", 1000, "#A78BFA", domain.ReentryNone, 0)
	if err != nil {
		return err
	}
	vip, err := upsertZone(ctx, store, noche.ID, "VIP Backstage", "VIP", 400, "#F59E0B", domain.ReentryUnlimited, 0)
	if err != nil {
		return err
	}
	arena, err := upsertZone(ctx, store, costa.ID, "Arena Central", "ARENA", 2000, "#34D399", domain.ReentryUnlimited, 0)
	if err != nil {
		return err
	}
	palco, err := upsertZone(ctx, store, costa.ID, "Palco del Puerto", "PALCO", 800, "#FB7185", domain.ReentryNone, 0)
	if err != nil {
		return err
	}

	gatePistaA, err := upsertGate(ctx, store, noche.ID, pista.ID, "Puerta Pista A", "P-A", domain.GateActive)
	if err != nil {
		return err
	}
	gatePistaB, err := upsertGate(ctx, store, noche.ID, pista.ID, "Puerta Pista B", "P-B", domain.GateActive)
	if err != nil {
		return err
	}
	gateGrada, err := upsertGate(ctx, store, noche.ID, grada.ID, "Acceso Grada Norte", "G-N", domain.GateActive)
	if err != nil {
		return err
	}
	gateVIP, err := upsertGate(ctx, store, noche.ID, vip.ID, "Control VIP", "VIP-1", domain.GateActive)
	if err != nil {
		return err
	}
	gateArena, err := upsertGate(ctx, store, costa.ID, arena.ID, "Muelle Principal", "M-1", domain.GateActive)
	if err != nil {
		return err
	}
	if _, err = upsertGate(ctx, store, costa.ID, palco.ID, "Palco Este", "PE-1", domain.GateActive); err != nil {
		return err
	}

	holders := []holderSeed{
		{"Sofía Ruiz", attendee.Email, "Pista · de pie", "NS-0001", noche.ID, pista.ID, domain.TicketValid},
		{"Mateo Álvarez", "mateo.alvarez@correo.example.test", "Pista · de pie", "NS-0002", noche.ID, pista.ID, domain.TicketValid},
		{"Inés Romero", "ines.romero@correo.example.test", "Pista · de pie", "NS-0003", noche.ID, pista.ID, domain.TicketValid},
		{"Hugo Navarro", "hugo.navarro@correo.example.test", "Pista · de pie", "NS-0004", noche.ID, pista.ID, domain.TicketCheckedIn},
		{"Valeria Soto", "valeria.soto@correo.example.test", "Pista · de pie", "NS-0005", noche.ID, pista.ID, domain.TicketRevoked},
		{"Diego Prieto", "diego.prieto@correo.example.test", "Grada N-12", "NS-0006", noche.ID, grada.ID, domain.TicketCheckedIn},
		{"Carmen Iglesias", "carmen.iglesias@correo.example.test", "Grada N-13", "NS-0007", noche.ID, grada.ID, domain.TicketValid},
		{"Pablo Herrera", "pablo.herrera@correo.example.test", "Grada N-14", "NS-0008", noche.ID, grada.ID, domain.TicketValid},
		{"Nora Campos", "nora.campos@correo.example.test", "VIP · Mesa 3", "NS-0009", noche.ID, vip.ID, domain.TicketValid},
		{"Álvaro Peña", "alvaro.pena@correo.example.test", "VIP · Mesa 4", "NS-0010", noche.ID, vip.ID, domain.TicketCheckedIn},
		{"Laia Ferrer", "laia.ferrer@correo.example.test", "Pista · de pie", "NS-0011", noche.ID, pista.ID, domain.TicketValid},
		{"Bruno Salas", "bruno.salas@correo.example.test", "Pista · de pie", "NS-0012", noche.ID, pista.ID, domain.TicketValid},
		{"Martina León", "martina.leon@correo.example.test", "Grada N-21", "NS-0013", noche.ID, grada.ID, domain.TicketValid},
		{"Iker Molina", "iker.molina@correo.example.test", "Pista · de pie", "NS-0014", noche.ID, pista.ID, domain.TicketCheckedIn},
		{"Jimena Costa", "jimena.costa@correo.example.test", "VIP · Mesa 1", "NS-0015", noche.ID, vip.ID, domain.TicketValid},
		{"Nicolás Rivas", "nicolas.rivas@correo.example.test", "Pista · de pie", "NS-0016", noche.ID, pista.ID, domain.TicketValid},
		{"Emma Vidal", "emma.vidal@correo.example.test", "Grada N-08", "NS-0017", noche.ID, grada.ID, domain.TicketRevoked},
		{"Gael Ortega", "gael.ortega@correo.example.test", "Pista · de pie", "NS-0018", noche.ID, pista.ID, domain.TicketValid},
		{"Olivia Marín", "olivia.marin@correo.example.test", "Pista · de pie", "NS-0019", noche.ID, pista.ID, domain.TicketValid},
		{"Leo Santana", "leo.santana@correo.example.test", "Grada N-30", "NS-0020", noche.ID, grada.ID, domain.TicketValid},
		{"Chloe Duarte", "chloe.duarte@correo.example.test", "Pista · de pie", "NS-0021", noche.ID, pista.ID, domain.TicketValid},
		{"Mario Escudero", "mario.escudero@correo.example.test", "VIP · Mesa 7", "NS-0022", noche.ID, vip.ID, domain.TicketValid},
		{"Aitana Blanco", "aitana.blanco@correo.example.test", "Pista · de pie", "NS-0023", noche.ID, pista.ID, domain.TicketValid},
		{"Erik Soler", "erik.soler@correo.example.test", "Grada N-04", "NS-0024", noche.ID, grada.ID, domain.TicketValid},
		{"Daniela Cruz", "daniela.cruz@correo.example.test", "Pista · de pie", "NS-0025", noche.ID, pista.ID, domain.TicketValid},
		{"Sofía Ruiz", attendee.Email, "Arena · de pie", "CS-0001", costa.ID, arena.ID, domain.TicketValid},
		{"Rubén Paredes", "ruben.paredes@correo.example.test", "Arena · de pie", "CS-0002", costa.ID, arena.ID, domain.TicketValid},
		{"Nerea Gallardo", "nerea.gallardo@correo.example.test", "Arena · de pie", "CS-0003", costa.ID, arena.ID, domain.TicketValid},
		{"Adrián Cano", "adrian.cano@correo.example.test", "Palco B-2", "CS-0004", costa.ID, palco.ID, domain.TicketValid},
		{"Celia Montes", "celia.montes@correo.example.test", "Palco B-3", "CS-0005", costa.ID, palco.ID, domain.TicketValid},
		{"Marcos Julián", "marcos.julian@correo.example.test", "Arena · de pie", "CS-0006", costa.ID, arena.ID, domain.TicketValid},
		{"Teresa Quiroga", "teresa.quiroga@correo.example.test", "Arena · de pie", "CS-0007", costa.ID, arena.ID, domain.TicketValid},
		{"Iván Beltrán", "ivan.beltran@correo.example.test", "Palco A-1", "CS-0008", costa.ID, palco.ID, domain.TicketValid},
		{"Lara Benítez", "lara.benitez@correo.example.test", "Arena · de pie", "CS-0009", costa.ID, arena.ID, domain.TicketValid},
		{"Héctor Salinas", "hector.salinas@correo.example.test", "Arena · de pie", "CS-0010", costa.ID, arena.ID, domain.TicketValid},
		{"Noa Fuentes", "noa.fuentes@correo.example.test", "Palco C-6", "CS-0011", costa.ID, palco.ID, domain.TicketValid},
		{"Samuel Reyes", "samuel.reyes@correo.example.test", "Arena · de pie", "CS-0012", costa.ID, arena.ID, domain.TicketValid},
		{"Vera Lozano", "vera.lozano@correo.example.test", "Arena · de pie", "CS-0013", costa.ID, arena.ID, domain.TicketValid},
		{"Joel Aranda", "joel.aranda@correo.example.test", "Palco A-8", "CS-0014", costa.ID, palco.ID, domain.TicketValid},
		{"Mía Cordero", "mia.cordero@correo.example.test", "Arena · de pie", "CS-0015", costa.ID, arena.ID, domain.TicketValid},
	}

	extraNames := []string{
		"Aroa Jiménez", "Unai Pastor", "Lola Méndez", "Thiago Ramos", "Candela Núñez",
		"Enzo Cabrera", "Vera Solano", "Marco Ibáñez", "Julia Pardo", "Hugo Belmonte",
		"Noelia Roca", "Izan Fuentes", "Alba Serrano", "Dario Molina", "Naiara Gil",
		"Pol Navarro", "Irene Calvo", "Saúl Prieto", "Marina Costa", "Leo Vidal",
		"Ainhoa Rey", "Bruno Ortega", "Celia Marín", "Nico Herrera", "Lara Soto",
		"Gael Romero", "Olivia Peña", "Mateo Campos", "Inés Duarte", "Pablo León",
		"Valeria Cruz", "Diego Blanco", "Carmen Soler", "Hugo Ferrer", "Nora Álvarez",
		"Laia Molina", "Iker Vidal", "Jimena Rivas", "Nicolás Iglesias", "Emma Pastor",
	}
	for i, name := range extraNames {
		ref := fmt.Sprintf("NS-%04d", 26+i)
		email := fmt.Sprintf("extra%02d@correo.example.test", i+1)
		zone := pista.ID
		seat := "Pista · de pie"
		if i%5 == 1 {
			zone = grada.ID
			seat = fmt.Sprintf("Grada N-%02d", 10+i)
		} else if i%5 == 2 {
			zone = vip.ID
			seat = fmt.Sprintf("VIP · Mesa %d", 8+i)
		}
		holders = append(holders, holderSeed{name, email, seat, ref, noche.ID, zone, domain.TicketValid})
	}

	gateForZone := map[uuid.UUID]uuid.UUID{
		pista.ID: gatePistaA.ID,
		grada.ID: gateGrada.ID,
		vip.ID:   gateVIP.ID,
		arena.ID: gateArena.ID,
	}

	if _, err := store.Pool().Exec(ctx, `
		DELETE FROM offline_scan_receipts
		WHERE gate_id IN (SELECT id FROM gates WHERE event_id IN ($1,$2))
	`, noche.ID, costa.ID); err != nil {
		return err
	}
	if _, err := store.Pool().Exec(ctx, `DELETE FROM webhook_deliveries WHERE event_id IN ($1,$2)`, noche.ID, costa.ID); err != nil {
		return err
	}
	if _, err := store.Pool().Exec(ctx, `
		DELETE FROM ticket_transfers
		WHERE ticket_id IN (SELECT id FROM tickets WHERE event_id IN ($1,$2))
	`, noche.ID, costa.ID); err != nil {
		return err
	}
	if _, err := store.Pool().Exec(ctx, `DELETE FROM security_alerts WHERE event_id IN ($1,$2)`, noche.ID, costa.ID); err != nil {
		return err
	}
	if err := store.UnpauseAllGates(ctx); err != nil {
		return err
	}

	tickets := map[string]domain.Ticket{}
	for _, h := range holders {
		secret, err := crypto.NewTicketSecret()
		if err != nil {
			return err
		}
		seat := h.seat
		ref := h.ref
		var checked *time.Time
		var lastGate *uuid.UUID
		if h.status == domain.TicketCheckedIn {
			t := now.Add(-45 * time.Minute)
			checked = &t
			if gid, ok := gateForZone[h.zone]; ok {
				lastGate = &gid
			}
		}
		ticket, err := store.UpsertTicketByExternalRef(ctx, domain.Ticket{
			ID: uuid.New(), EventID: h.event, ZoneID: h.zone, HolderName: h.name, HolderEmail: h.email,
			SeatLabel: &seat, TOTPSecret: secret, Status: h.status, CheckedInAt: checked, LastGateID: lastGate,
			ExternalRef: &ref, CreatedAt: now,
		})
		if err != nil {
			return err
		}
		if _, err := store.Pool().Exec(ctx, `UPDATE tickets SET totp_secret=$2 WHERE id=$1`, ticket.ID, secret); err != nil {
			return err
		}
		ticket.TOTPSecret = secret
		tickets[h.ref] = ticket
	}

	if _, err := store.Pool().Exec(ctx, `DELETE FROM access_logs WHERE event_id IN ($1,$2)`, noche.ID, costa.ID); err != nil {
		return err
	}

	logs := []domain.AccessLog{
		logEntry(noche.ID, tickets["NS-0004"].ID, gatePistaB.ID, operator.ID, domain.ActionEntry, domain.ResultGranted, "Acceso concedido.", now.Add(-42*time.Minute)),
		logEntry(noche.ID, tickets["NS-0006"].ID, gateGrada.ID, operator.ID, domain.ActionEntry, domain.ResultGranted, "Acceso concedido.", now.Add(-38*time.Minute)),
		logEntry(noche.ID, tickets["NS-0010"].ID, gatePistaA.ID, operator.ID, domain.ActionEntry, domain.ResultRejectedWrongZone, "Este billete no corresponde a la zona de esta puerta.", now.Add(-33*time.Minute)),
		logEntry(noche.ID, tickets["NS-0010"].ID, gateVIP.ID, operator.ID, domain.ActionEntry, domain.ResultGranted, "Acceso concedido.", now.Add(-30*time.Minute)),
		logEntry(noche.ID, tickets["NS-0005"].ID, gatePistaA.ID, operator.ID, domain.ActionEntry, domain.ResultRejectedRevoked, "El billete ha sido revocado.", now.Add(-28*time.Minute)),
		logEntry(noche.ID, tickets["NS-0014"].ID, gatePistaB.ID, operator.ID, domain.ActionEntry, domain.ResultGranted, "Acceso concedido.", now.Add(-18*time.Minute)),
		logEntry(noche.ID, tickets["NS-0002"].ID, gatePistaA.ID, operator.ID, domain.ActionEntry, domain.ResultRejectedExpiredQR, "El código QR ha caducado. Pide al asistente que actualice su pase.", now.Add(-12*time.Minute)),
		logEntry(costa.ID, tickets["CS-0002"].ID, gateArena.ID, operator.ID, domain.ActionEntry, domain.ResultRejectedInvalidQR, "La firma del código QR no es válida.", now.Add(-8*time.Minute)),
	}
	for _, l := range logs {
		if err := store.CreateAccessLog(ctx, l); err != nil {
			return err
		}
	}
	return nil
}

func upsertZone(ctx context.Context, store *postgres.Store, eventID uuid.UUID, name, code string, capacity int, color string, policy domain.ReentryPolicy, maxReentries int) (domain.Zone, error) {
	zone := domain.Zone{
		ID: uuid.New(), EventID: eventID, Name: name, Code: code, Capacity: capacity, ColorHex: color,
		ReentryPolicy: policy, MaxReentries: maxReentries, CreatedAt: time.Now().UTC(),
	}
	zone.SyncReentry()
	return store.UpsertZoneByCode(ctx, zone)
}

func upsertGate(ctx context.Context, store *postgres.Store, eventID, zoneID uuid.UUID, name, code string, status domain.GateStatus) (domain.Gate, error) {
	return store.UpsertGateByCode(ctx, domain.Gate{
		ID: uuid.New(), EventID: eventID, ZoneID: zoneID, Name: name, Code: code, Status: status, CreatedAt: time.Now().UTC(),
	})
}

func logEntry(eventID, ticketID, gateID, operatorID uuid.UUID, action domain.AccessAction, result domain.AccessResult, reason string, at time.Time) domain.AccessLog {
	tid := ticketID
	op := operatorID
	return domain.AccessLog{
		ID: uuid.New(), EventID: eventID, TicketID: &tid, GateID: gateID, OperatorID: &op,
		Action: action, Result: result, Reason: reason, ScannedAt: at,
	}
}
