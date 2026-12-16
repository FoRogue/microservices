package internal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ForRogue/microservices/eventing"
)

type ApplicationRequest struct {
	Requester string `json:"requester" example:"student-203m"`
}

type Application struct {
	ID        string    `json:"id"`
	Requester string    `json:"requester"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateApplication godoc
// @Summary Create an application and queue a notification
// @Tags applications
// @Accept json
// @Produce json
// @Param request body ApplicationRequest true "Requester"
// @Success 201 {object} Application
// @Failure 400 {object} ErrorResponse
// @Router /api/applications [post]
func (h *Handler) CreateApplication(w http.ResponseWriter, r *http.Request) {
	var req ApplicationRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || strings.TrimSpace(req.Requester) == "" || utf8.RuneCountInString(req.Requester) > 128 || strings.ContainsRune(req.Requester, 0) {
		writeJSON(w, 400, ErrorResponse{"requester must contain 1 to 128 characters"})
		return
	}
	app, err := h.service.repo.CreateApplication(r.Context(), strings.TrimSpace(req.Requester))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, app)
}

func (r *Repository) CreateApplication(ctx context.Context, requester string) (Application, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Application{}, err
	}
	defer tx.Rollback()
	app := Application{Requester: requester}
	err = tx.QueryRowContext(ctx, `INSERT INTO applications(requester) VALUES ($1) RETURNING id,status,created_at`, requester).Scan(&app.ID, &app.Status, &app.CreatedAt)
	if err != nil {
		return Application{}, err
	}
	event := eventing.New(eventing.ApplicationCreated, app.ID, eventing.Payload{Requester: requester, Status: app.Status})
	if err := eventing.Enqueue(ctx, tx, eventing.ApplicationsCreated, event); err != nil {
		return Application{}, err
	}
	return app, tx.Commit()
}
