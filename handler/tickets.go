package handler

import (
	"encoding/json"
	"net/http"
)

type ticketLookupReq struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (h *Handler) loadTicketsByBooking(r *http.Request, bookingID int64) ([]Ticket, error) {
	ctx := r.Context()
	rows, err := h.DB.Query(ctx, `
		SELECT
			t.id, t.code, t.created_at, b.name, ls.number,
			lsr.id, lsr.name,
			s.id, s.start_time, s.end_time,
			c.id, c.artist, l.id, l.name
		FROM tickets t
		JOIN bookings b ON t.booking_id = b.id
		JOIN location_seats ls ON ls.ticket_id = t.id
		JOIN location_seat_rows lsr ON ls.location_seat_row_id = lsr.id
		JOIN shows s ON lsr.show_id = s.id
		JOIN concerts c ON s.concert_id = c.id
		JOIN locations l ON c.location_id = l.id
		WHERE t.booking_id = $1
		ORDER BY t.id
	`, bookingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tickets := []Ticket{}
	for rows.Next() {
		var t Ticket
		rows.Scan(
			&t.ID, &t.Code, &t.CreatedAt, &t.Name, &t.Seat,
			&t.Row.ID, &t.Row.Name,
			&t.Show.ID, &t.Show.Start, &t.Show.End,
			&t.Show.Concert.ID, &t.Show.Concert.Artist,
			&t.Show.Concert.Location.ID, &t.Show.Concert.Location.Name,
		)
		tickets = append(tickets, t)
	}
	return tickets, nil
}

func (h *Handler) GetTickets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req ticketLookupReq
	json.NewDecoder(r.Body).Decode(&req)

	if req.Code == "" || req.Name == "" {
		writeJSON(w, 401, map[string]string{"error": "Unauthorized"})
		return
	}

	var bookingID int64
	var bookingName string
	if err := h.DB.QueryRow(ctx, `
		SELECT b.id, b.name FROM tickets t
		JOIN bookings b ON t.booking_id = b.id
		WHERE t.code = $1
	`, req.Code).Scan(&bookingID, &bookingName); err != nil || bookingName != req.Name {
		writeJSON(w, 401, map[string]string{"error": "Unauthorized"})
		return
	}

	tickets, err := h.loadTicketsByBooking(r, bookingID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, 200, map[string]any{"tickets": tickets})
}

func (h *Handler) CancelTicket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ticketID, err := urlInt(r, "ticketID")
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "A ticket with this ID does not exist"})
		return
	}

	var code, bookingName string
	if err := h.DB.QueryRow(ctx, `
		SELECT t.code, b.name FROM tickets t
		JOIN bookings b ON t.booking_id = b.id
		WHERE t.id = $1
	`, ticketID).Scan(&code, &bookingName); err != nil {
		writeJSON(w, 404, map[string]string{"error": "A ticket with this ID does not exist"})
		return
	}

	var req ticketLookupReq
	json.NewDecoder(r.Body).Decode(&req)

	if req.Code != code || req.Name != bookingName {
		writeJSON(w, 401, map[string]string{"error": "Unauthorized"})
		return
	}

	h.DB.Exec(ctx, `UPDATE location_seats SET ticket_id = NULL WHERE ticket_id = $1`, ticketID)
	h.DB.Exec(ctx, `DELETE FROM tickets WHERE id = $1`, ticketID)

	w.WriteHeader(204)
}
