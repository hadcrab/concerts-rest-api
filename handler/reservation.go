package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type reservationReq struct {
	Token        string      `json:"reservation_token"`
	Reservations *[]seatSpec `json:"reservations"`
	Duration     *int        `json:"duration"`
}

type seatSpec struct {
	Row  int64 `json:"row"`
	Seat int   `json:"seat"`
}

func newToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *Handler) PostReservation(w http.ResponseWriter, r *http.Request) {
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

	var req reservationReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 422, map[string]any{"error": "Validation failed", "fields": map[string]string{"reservations": "The reservations field is required."}})
		return
	}

	fields := map[string]string{}

	duration := 300
	if req.Duration != nil {
		if *req.Duration < 1 || *req.Duration > 300 {
			fields["duration"] = "The duration must be between 1 and 300."
		} else {
			duration = *req.Duration
		}
	}

	if req.Reservations == nil {
		fields["reservations"] = "The reservations field is required."
	}

	if len(fields) > 0 {
		writeJSON(w, 422, map[string]any{"error": "Validation failed", "fields": fields})
		return
	}

	token := req.Token
	if token != "" {
		var oldID int64
		if err := h.DB.QueryRow(ctx, `SELECT id FROM reservations WHERE token = $1`, token).Scan(&oldID); err != nil {
			writeJSON(w, 403, map[string]string{"error": "Invalid reservation token"})
			return
		}
		h.DB.Exec(ctx, `
			UPDATE location_seats ls SET reservation_id = NULL
			FROM location_seat_rows lsr
			WHERE ls.reservation_id = $1 AND ls.location_seat_row_id = lsr.id AND lsr.show_id = $2
		`, oldID, showID)
		h.DB.Exec(ctx, `DELETE FROM reservations WHERE id = $1`, oldID)
	} else {
		token = newToken()
	}

	specs := *req.Reservations
	for _, spec := range specs {
		var rowExists bool
		h.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM location_seat_rows WHERE id = $1 AND show_id = $2)`, spec.Row, showID).Scan(&rowExists)
		if !rowExists {
			fields["reservations"] = fmt.Sprintf("Seat %d in row %d is invalid.", spec.Seat, spec.Row)
			break
		}
		var seatID int64
		var ticketID, reservationID *int64
		var expiresAt *time.Time
		if err := h.DB.QueryRow(ctx, `
			SELECT ls.id, ls.ticket_id, ls.reservation_id, r.expires_at
			FROM location_seats ls
			LEFT JOIN reservations r ON ls.reservation_id = r.id
			WHERE ls.location_seat_row_id = $1 AND ls.number = $2
		`, spec.Row, spec.Seat).Scan(&seatID, &ticketID, &reservationID, &expiresAt); err != nil {
			fields["reservations"] = fmt.Sprintf("Seat %d in row %d is invalid.", spec.Seat, spec.Row)
			break
		}
		if ticketID != nil || (reservationID != nil && expiresAt != nil && expiresAt.After(time.Now())) {
			fields["reservations"] = fmt.Sprintf("Seat %d in row %d is already taken.", spec.Seat, spec.Row)
			break
		}
	}

	if len(fields) > 0 {
		writeJSON(w, 422, map[string]any{"error": "Validation failed", "fields": fields})
		return
	}

	if len(specs) == 0 {
		writeJSON(w, 201, map[string]any{"reserved": false, "reservation_token": token})
		return
	}

	var resID int64
	var expiresAt time.Time
	h.DB.QueryRow(ctx, `
		INSERT INTO reservations (token, expires_at)
		VALUES ($1, NOW() + ($2 * interval '1 second'))
		RETURNING id, expires_at
	`, token, duration).Scan(&resID, &expiresAt)

	for _, spec := range specs {
		h.DB.Exec(ctx, `
			UPDATE location_seats SET reservation_id = $1
			WHERE location_seat_row_id = $2 AND number = $3
		`, resID, spec.Row, spec.Seat)
	}

	writeJSON(w, 201, map[string]any{
		"reserved":          true,
		"reservation_token": token,
		"reserved_until":    expiresAt.UTC().Format(time.RFC3339),
	})
}
