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
	mux.Handle("GET /docker/lab", s.requireToken(http.HandlerFunc(s.handleLabStatus)))
	mux.Handle("GET /docker/build-cache", s.requireToken(http.HandlerFunc(s.handleBuildCache)))
	mux.Handle("DELETE /docker/build-cache", s.requireToken(http.HandlerFunc(s.handleBuildCache)))
}

// handleBuildCache reports the build cache's size (GET) or clears the
// unused part of it (DELETE, which answers {"freedBytes": n} plus the new size).
func (s *Server) handleBuildCache(w http.ResponseWriter, r *http.Request) {
	e, err := docker.Connect(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	defer e.Close()
	var freed uint64
	if r.Method == http.MethodDelete {
		if freed, err = e.PruneBuildCache(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	bc, err := e.BuildCacheUsage(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totalBytes": bc.TotalBytes, "reclaimableBytes": bc.ReclaimableBytes, "freedBytes": freed})
}

// handleLabStatus reports whether a lab is set up and its containers' state:
// ?course=…&lesson=…
func (s *Server) handleLabStatus(w http.ResponseWriter, r *http.Request) {
	l, err := s.labLesson(r.URL.Query().Get("course"), r.URL.Query().Get("lesson"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	e, err := docker.Connect(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	defer e.Close()
	st, err := e.LabStatus(r.Context(), l.CourseID+"/"+l.ID, l.Docker.DaemonVerify)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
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
