package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"concerts/handler"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://concerts:concerts@localhost:5432/concerts?sslmode=disable"
	}

	ctx := context.Background()
	var db *pgxpool.Pool
	var err error
	for i := range 10 {
		db, err = pgxpool.New(ctx, dsn)
		if err == nil {
			if err = db.Ping(ctx); err == nil {
				break
			}
		}
		log.Printf("db not ready (%d/10), retrying...", i+1)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	h := handler.New(db)
	r := chi.NewRouter()

	r.Get("/api/v1/concerts", h.GetConcerts)
	r.Get("/api/v1/concerts/{concertID}", h.GetConcert)
	r.Get("/api/v1/concerts/{concertID}/shows/{showID}/seating", h.GetSeating)
	r.Post("/api/v1/concerts/{concertID}/shows/{showID}/reservation", h.PostReservation)
	r.Post("/api/v1/concerts/{concertID}/shows/{showID}/booking", h.PostBooking)
	r.Post("/api/v1/tickets", h.GetTickets)
	r.Post("/api/v1/tickets/{ticketID}/cancel", h.CancelTicket)

	log.Println("Listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", r))
}
