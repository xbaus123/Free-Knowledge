package docker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/moby/moby/client"
)

// Reap removes every resource labelled for session, or every ephemeral
// resource if session is "" (the startup sweep for runs cut short by a crash
// or a killed engine). Containers go first, since networks and volumes in
// use can't be removed. It keeps going past errors and returns them joined.
func (e *Engine) Reap(ctx context.Context, session string) error {
	f := client.Filters{}
	if session == "" {
		f.Add("label", LabelEphemeral+"=true")
	} else {
		f.Add("label", LabelSession+"="+session)
	}
	return e.reap(ctx, f)
}

// ReapLab removes a lab's labelled resources (see LabelLab).
func (e *Engine) ReapLab(ctx context.Context, lab string) error {
	return e.reap(ctx, client.Filters{}.Add("label", LabelLab+"="+lab))
}

func (e *Engine) reap(ctx context.Context, f client.Filters) error {
	// Cleanup must finish even when the run that needs it was cancelled.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer cancel()
	var errs []error
	if cs, err := e.Client.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f.Clone()}); err != nil {
		errs = append(errs, err)
	} else {
		for _, c := range cs.Items {
			if _, err := e.Client.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true}); err != nil && !isNotFound(err) {
				errs = append(errs, fmt.Errorf("container %s: %w", short(c.ID), err))
			}
		}
	}
	if ns, err := e.Client.NetworkList(ctx, client.NetworkListOptions{Filters: f.Clone()}); err != nil {
		errs = append(errs, err)
	} else {
		for _, n := range ns.Items {
			if _, err := e.Client.NetworkRemove(ctx, n.ID, client.NetworkRemoveOptions{}); err != nil && !isNotFound(err) {
				errs = append(errs, fmt.Errorf("network %s: %w", n.Name, err))
			}
		}
	}
	if vs, err := e.Client.VolumeList(ctx, client.VolumeListOptions{Filters: f.Clone()}); err != nil {
		errs = append(errs, err)
	} else {
		for _, v := range vs.Items {
			if _, err := e.Client.VolumeRemove(ctx, v.Name, client.VolumeRemoveOptions{Force: true}); err != nil && !isNotFound(err) {
				errs = append(errs, fmt.Errorf("volume %s: %w", v.Name, err))
			}
		}
	}
	if is, err := e.Client.ImageList(ctx, client.ImageListOptions{Filters: f.Clone()}); err != nil {
		errs = append(errs, err)
	} else {
		for _, im := range is.Items {
			if _, err := e.Client.ImageRemove(ctx, im.ID, client.ImageRemoveOptions{Force: true, PruneChildren: true}); err != nil && !isNotFound(err) {
				errs = append(errs, fmt.Errorf("image %s: %w", short(im.ID), err))
			}
		}
	}
	return errors.Join(errs...)
}

// ReapOrphans is the startup sweep. It does nothing if Docker isn't running.
func ReapOrphans(ctx context.Context) {
	e, err := Connect(ctx)
	if err != nil {
		return
	}
	defer e.Close()
	if err := e.Reap(ctx, ""); err != nil {
		slog.Warn("docker: removing leftover grading resources", "err", err)
	}
	if err := e.ReapStaleLabs(ctx, StaleLabAge); err != nil {
		slog.Warn("docker: removing old labs", "err", err)
	}
}

// StaleLabAge is how long a lab can sit untouched before the startup sweep
// removes it. Labs aren't ephemeral (learners work on them between app
// launches), but one abandoned for a day is just using memory.
const StaleLabAge = 24 * time.Hour

// ReapStaleLabs removes labs whose resources were all created more than
// maxAge ago. Resetting a lab recreates them, which restarts the clock.
func (e *Engine) ReapStaleLabs(ctx context.Context, maxAge time.Duration) error {
	return e.reapStaleLabs(ctx, maxAge, LabelLab)
}

// reapStaleLabs looks only at resources with label (a key, or key=value).
func (e *Engine) reapStaleLabs(ctx context.Context, maxAge time.Duration, label string) error {
	f := client.Filters{}.Add("label", label)
	newest := map[string]time.Time{}
	seen := func(lab string, t time.Time) {
		if cur, ok := newest[lab]; lab != "" && (!ok || t.After(cur)) {
			newest[lab] = t
		}
	}
	cs, err := e.Client.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f.Clone()})
	if err != nil {
		return err
	}
	for _, c := range cs.Items {
		seen(c.Labels[LabelLab], time.Unix(c.Created, 0))
	}
	ns, err := e.Client.NetworkList(ctx, client.NetworkListOptions{Filters: f.Clone()})
	if err != nil {
		return err
	}
	for _, n := range ns.Items {
		seen(n.Labels[LabelLab], n.Created)
	}
	vs, err := e.Client.VolumeList(ctx, client.VolumeListOptions{Filters: f.Clone()})
	if err != nil {
		return err
	}
	for _, v := range vs.Items {
		t, _ := time.Parse(time.RFC3339, v.CreatedAt) // zero (stale) if unparseable
		seen(v.Labels[LabelLab], t)
	}
	var errs []error
	cutoff := time.Now().Add(-maxAge)
	for _, lab := range sortedKeys(newest) {
		if newest[lab].Before(cutoff) {
			slog.Info("docker: removing an old lab", "lab", lab)
			errs = append(errs, e.ReapLab(ctx, lab))
		}
	}
	return errors.Join(errs...)
}

func short(id string) string {
	if len(id) > 19 && id[:7] == "sha256:" {
		return id[7:19]
	}
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
