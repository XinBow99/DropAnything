package server

import (
	"net/http"
	"time"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/progress"
)

type statusResponse struct {
	Device      string    `json:"device"`
	ConnectedAt time.Time `json:"connectedAt"`
	progress.Counts
}

// handleStatus reports what the server did with this session's files.
func (s *server) handleStatus(w http.ResponseWriter, r *http.Request) {
	sess, _ := auth.FromContext(r.Context()) // requireSession guarantees it
	writeJSON(w, http.StatusOK, statusResponse{
		Device:      sess.Device,
		ConnectedAt: sess.CreatedAt,
		Counts:      s.progress.Get(sess.ID),
	})
}
