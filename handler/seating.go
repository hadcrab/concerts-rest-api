package handler

import "net/http"

func (h *Handler) GetSeating(w http.ResponseWriter, r *http.Request) {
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
			SELECT 1 FROM shows s
			JOIN concerts c ON s.concert_id = c.id
			WHERE c.id = $1 AND s.id = $2
		)
	`, concertID, showID).Scan(&exists)
	if !exists {
		writeJSON(w, 404, map[string]string{"error": "A concert or show with this ID does not exist"})
		return
	}

	rows, err := h.DB.Query(ctx, `
		SELECT
			lsr.id,
			lsr.name,
			COUNT(ls.id) AS total,
			COALESCE(
				ARRAY_AGG(ls.number ORDER BY ls.number)
				FILTER (
					WHERE ls.ticket_id IS NOT NULL
					OR (ls.reservation_id IS NOT NULL AND r.expires_at > NOW())
				),
				'{}'
			) AS unavailable
		FROM location_seat_rows lsr
		JOIN location_seats ls ON ls.location_seat_row_id = lsr.id
		LEFT JOIN reservations r ON ls.reservation_id = r.id
		WHERE lsr.show_id = $1
		GROUP BY lsr.id, lsr.name, lsr.sort_order
		ORDER BY lsr.sort_order
	`, showID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "internal error"})
		return
	}
	defer rows.Close()

	result := []SeatingRow{}
	for rows.Next() {
		var row SeatingRow
		rows.Scan(&row.ID, &row.Name, &row.Seats.Total, &row.Seats.Unavailable)
		if row.Seats.Unavailable == nil {
			row.Seats.Unavailable = []int{}
		}
		result = append(result, row)
	}

	writeJSON(w, 200, map[string]any{"rows": result})
}
