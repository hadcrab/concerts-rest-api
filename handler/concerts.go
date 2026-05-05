package handler

import "net/http"

func (h *Handler) GetConcerts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := h.DB.Query(ctx, `
		SELECT c.id, c.artist, l.id, l.name
		FROM concerts c
		JOIN locations l ON c.location_id = l.id
		ORDER BY c.id
	`)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "internal error"})
		return
	}
	defer rows.Close()

	concerts := []Concert{}
	for rows.Next() {
		var c Concert
		rows.Scan(&c.ID, &c.Artist, &c.Location.ID, &c.Location.Name)
		concerts = append(concerts, c)
	}

	showRows, err := h.DB.Query(ctx, `SELECT id, concert_id, start_time, end_time FROM shows ORDER BY concert_id, id`)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "internal error"})
		return
	}
	defer showRows.Close()

	showMap := map[int64][]ShowBrief{}
	for showRows.Next() {
		var s ShowBrief
		var concertID int64
		showRows.Scan(&s.ID, &concertID, &s.Start, &s.End)
		showMap[concertID] = append(showMap[concertID], s)
	}

	for i := range concerts {
		if shows, ok := showMap[concerts[i].ID]; ok {
			concerts[i].Shows = shows
		} else {
			concerts[i].Shows = []ShowBrief{}
		}
	}

	writeJSON(w, 200, map[string]any{"concerts": concerts})
}

func (h *Handler) GetConcert(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := urlInt(r, "concertID")
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "A concert with this ID does not exist"})
		return
	}

	var c Concert
	err = h.DB.QueryRow(ctx, `
		SELECT c.id, c.artist, l.id, l.name
		FROM concerts c
		JOIN locations l ON c.location_id = l.id
		WHERE c.id = $1
	`, id).Scan(&c.ID, &c.Artist, &c.Location.ID, &c.Location.Name)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "A concert with this ID does not exist"})
		return
	}

	rows, err := h.DB.Query(ctx, `SELECT id, start_time, end_time FROM shows WHERE concert_id = $1 ORDER BY id`, id)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "internal error"})
		return
	}
	defer rows.Close()

	c.Shows = []ShowBrief{}
	for rows.Next() {
		var s ShowBrief
		rows.Scan(&s.ID, &s.Start, &s.End)
		c.Shows = append(c.Shows, s)
	}

	writeJSON(w, 200, map[string]any{"concert": c})
}
