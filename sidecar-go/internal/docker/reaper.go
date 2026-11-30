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
