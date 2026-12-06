package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Actions is the team_actions table.
type Actions interface {
	// Add stores what a git tool did.
	Add(ctx context.Context, a TeamAction) (TeamAction, error)
}

// Actions returns the team_actions table.
func (db *DB) Actions() Actions { return actions{db.sql} }

type actions struct{ db *sql.DB }

func (s actions) Add(ctx context.Context, a TeamAction) (TeamAction, error) {
	if a.Repos == nil {
		a.Repos = []ActionRepo{}
	}
	repos, err := json.Marshal(a.Repos)
	if err != nil {
		return a, err
	}
	a.CreatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx, "INSERT INTO team_actions (deployment_id, instance, tool, branch, repos, error, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		a.DeploymentID, a.Instance, a.Tool, nullText(a.Branch), string(repos), nullText(a.Error), timeText(a.CreatedAt))
	if err != nil {
		return a, err
	}
	a.ID, err = res.LastInsertId()
	return a, err
}
