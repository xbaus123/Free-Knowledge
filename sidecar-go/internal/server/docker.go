package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/docker"
	"freeknowledge/engine/internal/runner"
)

func (s *Server) dockerRoutes(mux *http.ServeMux) {
	mux.Handle("GET /docker/status", s.requireToken(http.HandlerFunc(s.handleDockerStatus)))
	mux.Handle("POST /docker/compose/topology", s.requireToken(http.HandlerFunc(s.handleTopology)))
}

// handleDockerStatus reports whether Docker is running and, with ?course=,
// which of the course's precache_images aren't downloaded yet.
func (s *Server) handleDockerStatus(w http.ResponseWriter, r *http.Request) {
	var images []string
	if id := r.URL.Query().Get("course"); id != "" {
		c, err := s.cfg.Courses.Course(id)
		if err != nil {
			writeCourseError(w, err)
			return
		}
		images = c.PrecacheImages
	}
	writeJSON(w, http.StatusOK, docker.GetStatus(r.Context(), images))
}

// handleTopology parses a Compose file into services, networks, and volumes
// for the topology diagram: {"content": "services: …"}.
func (s *Server) handleTopology(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	c, err := docker.ParseCompose([]byte(body.Content))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type wsPullMsg struct {
	Type string `json:"type"` // "pull_progress"
	docker.PullProgress
}

// wsDockerJob runs the WebSocket's Docker jobs:
//
//	{"type":"docker_pull","course":"…"}          pulls the course's precache_images
//	  → {"type":"pull_progress","image","status","percent","done","error"} (repeated)
//	  → {"type":"pull_done","missingImages":[…]}
//	{"type":"lab_reset","course","lesson"}       seeds a daemon_verify lab
//	  → output messages, then {"type":"lab_ready"}
//	{"type":"lab_clean","course","lesson"}       removes the lab
//	  → {"type":"lab_cleaned"}
//
// Verifying a lab is an ordinary "submit", so it's recorded as an attempt.
func (s *Server) wsDockerJob(ctx context.Context, conn *websocket.Conn, msg wsClientMsg, onOutput runner.OutputFunc) (any, error) {
	e, err := docker.Connect(ctx)
	if err != nil {
		return nil, err
	}
	defer e.Close()
	switch msg.Type {
	case "docker_pull":
		c, err := s.cfg.Courses.Course(msg.Course)
		if err != nil {
			return nil, err
		}
		missing := e.MissingImages(ctx, c.PrecacheImages)
		err = e.Pull(ctx, missing, func(p docker.PullProgress) {
			_ = wsjson.Write(ctx, conn, wsPullMsg{Type: "pull_progress", PullProgress: p})
		})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		reply := map[string]any{"type": "pull_done", "missingImages": e.MissingImages(ctx, c.PrecacheImages)}
		if err != nil {
			reply["error"] = err.Error()
		}
		return reply, nil
	case "lab_reset", "lab_clean":
		l, err := s.labLesson(msg.Course, msg.Lesson)
		if err != nil {
			return nil, err
		}
		lab := l.CourseID + "/" + l.ID
		if msg.Type == "lab_clean" {
			if err := e.CleanLab(ctx, lab, l.Docker.DaemonVerify); err != nil {
				return nil, err
			}
			return map[string]string{"type": "lab_cleaned"}, nil
		}
		if err := e.ResetLab(ctx, lab, l.Docker.DaemonVerify, onOutput); err != nil {
			return nil, err
		}
		return map[string]string{"type": "lab_ready"}, nil
	}
	return nil, errors.New("unknown docker job")
}

var dockerJobs = []string{"docker_pull", "lab_reset", "lab_clean"}

func isDockerJob(t string) bool { return slices.Contains(dockerJobs, t) }

// labLesson loads a daemon_verify lesson.
func (s *Server) labLesson(courseID, lessonID string) (*course.Lesson, error) {
	l, err := s.cfg.Courses.Lesson(courseID, lessonID)
	if err != nil {
		return nil, err
	}
	if l.Kind != course.KindDocker || l.Docker == nil || l.Docker.Mode != docker.ModeDaemon {
		return nil, errors.New("this lesson isn't a Docker lab")
	}
	if !l.Valid() {
		return nil, errors.New("this lesson has problems: " + l.Problems[0])
	}
	return l, nil
}
