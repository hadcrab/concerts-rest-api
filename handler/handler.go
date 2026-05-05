package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	DB *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Handler {
	return &Handler{DB: db}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func urlInt(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

type Location struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ShowBrief struct {
	ID    int64     `json:"id"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type Concert struct {
	ID       int64       `json:"id"`
	Artist   string      `json:"artist"`
	Location Location    `json:"location"`
	Shows    []ShowBrief `json:"shows"`
}

type SeatingRow struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Seats struct {
		Total       int   `json:"total"`
		Unavailable []int `json:"unavailable"`
	} `json:"seats"`
}

type ConcertBrief struct {
	ID       int64    `json:"id"`
	Artist   string   `json:"artist"`
	Location Location `json:"location"`
}

type ShowWithConcert struct {
	ID      int64        `json:"id"`
	Start   time.Time    `json:"start"`
	End     time.Time    `json:"end"`
	Concert ConcertBrief `json:"concert"`
}

type Ticket struct {
	ID        int64           `json:"id"`
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	CreatedAt time.Time       `json:"created_at"`
	Row       Location        `json:"row"`
	Seat      int             `json:"seat"`
	Show      ShowWithConcert `json:"show"`
}
