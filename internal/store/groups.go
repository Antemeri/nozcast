package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Errors of the groups.
var (
	ErrGroupNotFound = errors.New("group not found")
	ErrInvalidGroup  = errors.New("invalid group")
)

// NoGroup, as the group of an EpisodeFilter, asks for the episodes that are in no group.
const NoGroup int64 = -1

// Group is a series of episodes of a podcast, found by a rule on their titles.
type Group struct {
	ID        int64
	PodcastID int64
	Name      string
	Rule      Rule
	Mode      *DownloadMode // nil when the group follows the mode of its podcast
	Episodes  int           // set when listed
}

// NewGroup is what is needed to create a group.
type NewGroup struct {
	Name string
	Rule Rule
}

const groupColumns = `id, podcast_id, name, rule_kind, rule_value, download_mode,
       (SELECT count(*) FROM episodes WHERE group_id = podcast_groups.id)`

func (g *Group) fields() []any {
	return []any{&g.ID, &g.PodcastID, &g.Name, &g.Rule.Kind, &g.Rule.Value, &g.Mode, &g.Episodes}
}

// SetGroupsEnabled turns the groups of a podcast on or off. Off, the groups are kept
// but sort nothing and change nothing to the downloads.
func (s *Store) SetGroupsEnabled(ctx context.Context, podcastID int64, enabled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE podcasts SET groups_enabled = ? WHERE id = ?", enabled, podcastID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrPodcastNotFound
	}
	if err := assignGroups(ctx, tx, podcastID); err != nil {
		return err
	}
	return tx.Commit()
}

// ListGroups returns the groups of a podcast, in the order of their rules.
func (s *Store) ListGroups(ctx context.Context, podcastID int64) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+groupColumns+" FROM podcast_groups WHERE podcast_id = ? ORDER BY position, id", podcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var groups []Group
	for rows.Next() {
		var g Group
		if err := rows.Scan(g.fields()...); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

// GetGroup returns one group.
func (s *Store) GetGroup(ctx context.Context, id int64) (Group, error) {
	var g Group
	err := s.db.QueryRowContext(ctx, "SELECT "+groupColumns+" FROM podcast_groups WHERE id = ?", id).Scan(g.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, ErrGroupNotFound
	}
	return g, err
}

// AnalyzeGroups proposes groups from the titles of a podcast. It changes nothing.
func (s *Store) AnalyzeGroups(ctx context.Context, podcastID int64) ([]Proposal, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT title FROM episodes WHERE podcast_id = ? ORDER BY published_at DESC NULLS LAST, id DESC", podcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var titles []string
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, err
		}
		titles = append(titles, title)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	groups, err := s.ListGroups(ctx, podcastID)
	if err != nil {
		return nil, err
	}
	rules := make([]Rule, len(groups))
	for i, g := range groups {
		rules[i] = g.Rule
	}
	return DetectGroups(titles, rules), nil
}

// AddGroups creates groups, after the ones that exist, and sorts the episodes. A name
// is refused when it is empty or already taken (without regard to case and accents),
// and so is a rule that already makes a group; then none is created.
func (s *Store) AddGroups(ctx context.Context, podcastID int64, wanted ...NewGroup) ([]Group, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM podcasts WHERE id = ?)", podcastID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrPodcastNotFound
	}
	taken, err := namesAndRules(ctx, tx, podcastID)
	if err != nil {
		return nil, err
	}
	var next int
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(position), 0) + 1 FROM podcast_groups WHERE podcast_id = ?", podcastID).Scan(&next); err != nil {
		return nil, err
	}
	var ids []int64
	for _, w := range wanted {
		name := strings.TrimSpace(w.Name)
		key := normalize(name)
		ruleKey := string(w.Rule.Kind) + "\x00" + normalize(w.Rule.Value)
		switch {
		case name == "":
			return nil, fmt.Errorf("%w: a group needs a name", ErrInvalidGroup)
		case !w.Rule.Valid():
			return nil, fmt.Errorf("%w: unusable rule %v", ErrInvalidGroup, w.Rule)
		case taken[key]:
			return nil, fmt.Errorf("%w: the name %q is already taken", ErrInvalidGroup, name)
		case taken[ruleKey]:
			return nil, fmt.Errorf("%w: %v already makes a group", ErrInvalidGroup, w.Rule)
		}
		taken[key], taken[ruleKey] = true, true
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO podcast_groups (podcast_id, name, rule_kind, rule_value, position)
VALUES (?, ?, ?, ?, ?) RETURNING id`, podcastID, name, w.Rule.Kind, strings.TrimSpace(w.Rule.Value), next).Scan(&id)
		if err != nil {
			return nil, fmt.Errorf("create group %q: %w", name, err)
		}
		ids = append(ids, id)
		next++
	}
	if err := assignGroups(ctx, tx, podcastID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	created := make([]Group, 0, len(ids))
	for _, id := range ids {
		g, err := s.GetGroup(ctx, id)
		if err != nil {
			return nil, err
		}
		created = append(created, g)
	}
	return created, nil
}

// namesAndRules returns the names (as normalized) and rules (kind, NUL, normalized value) of the groups of a podcast.
func namesAndRules(ctx context.Context, q querier, podcastID int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT name, rule_kind, rule_value FROM podcast_groups WHERE podcast_id = ?", podcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	taken := map[string]bool{}
	for rows.Next() {
		var name, kind, value string
		if err := rows.Scan(&name, &kind, &value); err != nil {
			return nil, err
		}
		taken[normalize(name)] = true
		taken[kind+"\x00"+normalize(value)] = true
	}
	return taken, rows.Err()
}

// RenameGroup changes the name of a group.
func (s *Store) RenameGroup(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: a group needs a name", ErrInvalidGroup)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var podcastID int64
	if err := tx.QueryRowContext(ctx, "SELECT podcast_id FROM podcast_groups WHERE id = ?", id).Scan(&podcastID); errors.Is(err, sql.ErrNoRows) {
		return ErrGroupNotFound
	} else if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, name FROM podcast_groups WHERE podcast_id = ?", podcastID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var otherID int64
		var otherName string
		if err := rows.Scan(&otherID, &otherName); err != nil {
			rows.Close()
			return err
		}
		if otherID != id && normalize(otherName) == normalize(name) {
			rows.Close()
			return fmt.Errorf("%w: the name %q is already taken", ErrInvalidGroup, name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, "UPDATE podcast_groups SET name = ? WHERE id = ?", name, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetGroupMode chooses what happens to the episodes of a group: nil makes it follow its podcast.
func (s *Store) SetGroupMode(ctx context.Context, id int64, mode *DownloadMode) error {
	if mode != nil && !mode.Valid() {
		return fmt.Errorf("%w: unknown download mode %q", ErrInvalidSettings, *mode)
	}
	res, err := s.db.ExecContext(ctx, "UPDATE podcast_groups SET download_mode = ? WHERE id = ?", mode, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// DeleteGroup removes a group. Its episodes stay, in no group any more: they follow their podcast, its rule on copies included.
func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM podcast_groups WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// assignGroups puts every episode of a podcast in the first group whose rule matches its title,
// or in none; when the groups are off, in none. Only what changes is written.
func assignGroups(ctx context.Context, tx *sql.Tx, podcastID int64) error {
	var enabled bool
	if err := tx.QueryRowContext(ctx, "SELECT groups_enabled FROM podcasts WHERE id = ?", podcastID).Scan(&enabled); err != nil {
		return err
	}
	type rule struct {
		id    int64
		match func(string) bool
	}
	var rules []rule
	if enabled {
		rows, err := tx.QueryContext(ctx, "SELECT id, rule_kind, rule_value FROM podcast_groups WHERE podcast_id = ? ORDER BY position, id", podcastID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var r Rule
			if err := rows.Scan(&id, &r.Kind, &r.Value); err != nil {
				return err
			}
			rules = append(rules, rule{id, r.matcher()})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
	}

	type change struct{ episode, group int64 }
	var changes []change
	rows, err := tx.QueryContext(ctx, "SELECT id, title, coalesce(group_id, 0) FROM episodes WHERE podcast_id = ?", podcastID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, current int64
		var title string
		if err := rows.Scan(&id, &title, &current); err != nil {
			return err
		}
		var want int64
		for _, r := range rules {
			if r.match(title) {
				want = r.id
				break
			}
		}
		if want != current {
			changes = append(changes, change{id, want})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, "UPDATE episodes SET group_id = nullif(?, 0) WHERE id = ?", c.group, c.episode); err != nil {
			return fmt.Errorf("sort episode %d: %w", c.episode, err)
		}
	}
	return nil
}

// AutoEpisodes keeps, among episodes, those that are downloaded by themselves when they
// are new: their podcast is subscribed and their mode, the one of their group else the one of their
// podcast, is automatic. The order is kept.
func (s *Store) AutoEpisodes(ctx context.Context, episodeIDs []int64) ([]int64, error) {
	var kept []int64
	for _, id := range episodeIDs {
		var auto bool
		err := s.db.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM podcasts p WHERE p.id = e.podcast_id AND p.subscribed)
   AND coalesce((SELECT g.download_mode FROM podcast_groups g WHERE g.id = e.group_id),
                (SELECT p.download_mode FROM podcasts p WHERE p.id = e.podcast_id)) = 'auto'
FROM episodes e WHERE e.id = ?`, id).Scan(&auto)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if auto {
			kept = append(kept, id)
		}
	}
	return kept, nil
}
