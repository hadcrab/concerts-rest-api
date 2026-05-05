package handler

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"time"
)

type bookingReq struct {
	Token   string `json:"reservation_token"`
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
	Zip     string `json:"zip"`
	Country string `json:"country"`
}

const codeChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func randomCode() string {
	b := make([]byte, 10)
	for i := range b {
		b[i] = codeChars[rand.Intn(len(codeChars))]
	}
	return string(b)
}

func (h *Handler) PostBooking(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	concertID, err := urlInt(r, "concertID")
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "A concert or show with this ID does not exist"})
		return
	}
	showID, err := urlInt(r, "showID")
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "A concert or show with this ID does not exist"})
		return
	}

	var exists bool
	h.DB.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM shows s JOIN concerts c ON s.concert_id = c.id
			WHERE c.id = $1 AND s.id = $2
		)
	`, concertID, showID).Scan(&exists)
	if !exists {
		writeJSON(w, 404, map[string]string{"error": "A concert or show with this ID does not exist"})
		return
	}

	var req bookingReq
	json.NewDecoder(r.Body).Decode(&req)

	fields := map[string]string{}
	for _, f := range []struct{ name, val string }{
		{"reservation_token", req.Token},
		{"name", req.Name},
		{"address", req.Address},
		{"city", req.City},
		{"zip", req.Zip},
		{"country", req.Country},
	} {
		if f.val == "" {
			fields[f.name] = fmt.Sprintf("The %s field is required.", f.name)
		}
	}
	if len(fields) > 0 {
		writeJSON(w, 422, map[string]any{"error": "Validation failed", "fields": fields})
		return
	}

	var resID int64
	var expiresAt time.Time
	if err := h.DB.QueryRow(ctx, `SELECT id, expires_at FROM reservations WHERE token = $1`, req.Token).Scan(&resID, &expiresAt); err != nil || expiresAt.Before(time.Now()) {
		writeJSON(w, 401, map[string]string{"error": "Invalid reservation token"})
		return
	}

	type reservedSeat struct {
		seatID  int64
		number  int
		rowID   int64
		rowName string
	}
	rows, err := h.DB.Query(ctx, `
		SELECT ls.id, ls.number, lsr.id, lsr.name
		FROM location_seats ls
		JOIN location_seat_rows lsr ON ls.location_seat_row_id = lsr.id
		WHERE ls.reservation_id = $1 AND lsr.show_id = $2
		ORDER BY lsr.sort_order, ls.number
	`, resID, showID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "internal error"})
		return
	}
	var seats []reservedSeat
	for rows.Next() {
		var s reservedSeat
		rows.Scan(&s.seatID, &s.number, &s.rowID, &s.rowName)
		seats = append(seats, s)
	}
	rows.Close()

	var bookingID int64
	h.DB.QueryRow(ctx, `
		INSERT INTO bookings (name, address, city, zip, country)
		VALUES ($1, $2, $3, $4, $5) RETURNING id
	`, req.Name, req.Address, req.City, req.Zip, req.Country).Scan(&bookingID)

	var show ShowWithConcert
	h.DB.QueryRow(ctx, `
		SELECT s.id, s.start_time, s.end_time, c.id, c.artist, l.id, l.name
		FROM shows s
		JOIN concerts c ON s.concert_id = c.id
		JOIN locations l ON c.location_id = l.id
		WHERE s.id = $1
	`, showID).Scan(
		&show.ID, &show.Start, &show.End,
		&show.Concert.ID, &show.Concert.Artist,
		&show.Concert.Location.ID, &show.Concert.Location.Name,
	)

	tickets := []Ticket{}
	for _, seat := range seats {
		code := randomCode()
		var ticketID int64
		var ticketCreatedAt time.Time
		h.DB.QueryRow(ctx, `INSERT INTO tickets (code, booking_id) VALUES ($1, $2) RETURNING id, created_at`,
			code, bookingID).Scan(&ticketID, &ticketCreatedAt)
		h.DB.Exec(ctx, `UPDATE location_seats SET ticket_id = $1, reservation_id = NULL WHERE id = $2`,
			ticketID, seat.seatID)
		tickets = append(tickets, Ticket{
			ID: ticketID, Code: code, Name: req.Name,
			CreatedAt: ticketCreatedAt,
			Row:       Location{ID: seat.rowID, Name: seat.rowName},
			Seat:      seat.number, Show: show,
		})
	}

	h.DB.Exec(ctx, `DELETE FROM reservations WHERE id = $1`, resID)

	writeJSON(w, 201, map[string]any{"tickets": tickets})
}
