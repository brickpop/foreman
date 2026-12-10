package messaging

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/brickpop/foreman/internal/store"
)

// QuietFor is how long a topic goes with no post (or, empty, since its
// creation) before Foreman deletes it on its own.
const QuietFor = 30 * 24 * time.Hour

// gapAfter is how long between two runs of the automatic delete counts as
// Foreman having been off, or the clock having jumped.
const gapAfter = 24 * time.Hour

// DeleteTopic is the CEO deleting a topic of the project with all it holds,
// tags still waiting included: store.ErrNotFound when the project has none.
func (m *Messenger) DeleteTopic(ctx context.Context, project string, topic int64) error {
	if _, err := m.Topics.Delete(ctx, project, topic, time.Time{}); err != nil {
		return err
	}
	m.publish("topic.deleted", TopicDeletedEvent{ProjectID: project, TopicID: topic})
	return nil
}

// RunQuietDelete deletes quiet topics now, then every hour until ctx ends.
func (m *Messenger) RunQuietDelete(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := m.DeleteQuiet(ctx, time.Now()); err != nil {
			slog.Error("deleting quiet topics", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// DeleteQuiet is one run of the automatic delete at now: every topic of
// every project quiet for QuietFor goes, each in its own transaction that
// checks again, so a post since the listing keeps it. While the clock guard
// holds (sweep), nothing goes: logged when the hold starts or moves.
func (m *Messenger) DeleteQuiet(ctx context.Context, now time.Time) error {
	last, err := m.Topics.Sweep(ctx)
	if err != nil {
		return err
	}
	next, held := sweep(last, now.UTC())
	if err := m.Topics.SetSweep(ctx, next); err != nil {
		return err
	}
	if held != "" {
		// Every reason sets a new hold, so this logs once per hold, not
		// every hour.
		if !next.HoldUntil.Equal(last.HoldUntil) {
			slog.Info("not deleting quiet topics", "why", held, "until", next.HoldUntil)
		}
		return nil
	}
	before := now.Add(-QuietFor)
	quiet, err := m.Topics.Quiet(ctx, before)
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range quiet {
		deleted, err := m.Topics.Delete(ctx, t.ProjectID, t.ID, before)
		switch {
		case errors.Is(err, store.ErrNotFound): // deleted by hand meanwhile
		case err != nil:
			errs = append(errs, err)
		case deleted:
			slog.Info("deleted a quiet topic", "project", t.ProjectID, "topic", t.ID, "kind", t.Kind, "name", t.Name,
				"posts", t.Posts, "active", t.ActiveAt().UTC().Format(time.DateOnly))
			m.publish("topic.deleted", TopicDeletedEvent{ProjectID: t.ProjectID, TopicID: t.ID})
		}
	}
	return errors.Join(errs...)
}

// sweep is the clock guard of the automatic delete (wiki/product/models/
// team-message.md): the clock after a run at now, and why that run deletes
// nothing ("" when it may). After a gap of over a day between runs, Foreman
// holds as long as the gap lasted, at most QuietFor, so the CEO sees what is
// there first; gaps add up within that cap. A first run, or a clock gone
// back, holds QuietFor.
func sweep(last store.Sweep, now time.Time) (store.Sweep, string) {
	switch {
	case last.LastAt.IsZero():
		return store.Sweep{LastAt: now, HoldUntil: now.Add(QuietFor)}, "the automatic delete has just been turned on"
	case now.Before(last.LastAt):
		return store.Sweep{LastAt: now, HoldUntil: now.Add(QuietFor)}, "the clock went back"
	}
	next := store.Sweep{LastAt: now, HoldUntil: last.HoldUntil}
	if gap := now.Sub(last.LastAt); gap > gapAfter {
		from := last.HoldUntil
		if from.Before(now) {
			from = now
		}
		next.HoldUntil = from.Add(gap)
		if limit := now.Add(QuietFor); next.HoldUntil.After(limit) {
			next.HoldUntil = limit
		}
	}
	if now.Before(next.HoldUntil) {
		return next, "Foreman was off, or the clock jumped"
	}
	return next, ""
}
