package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// BoardKeeps is how long finished work stays on the board before it goes to the archive.
const BoardKeeps = 7 * 24 * time.Hour

// JobRef names another job of the same project.
type JobRef struct {
	ID    string
	Num   int
	Title string
}

// Archived says that a job lies in the archive: what is dropped goes there at
// once, except what a colleague dropped and the user has not seen yet.
func (j Job) Archived(now time.Time) bool {
	return j.State == JobDropped && j.Ended == "" || j.Over() && now.Sub(j.DoneAt) > BoardKeeps
}

// ArchiveQuery narrows the archive down. What is empty lets everything through.
type ArchiveQuery struct {
	Text     string   // every word of it is in the title, the description, the result or the number
	Projects []string // only these
	Without  []string // projects that are left out
	Roles    []string
	People   []string // whose Kandoo has them, "" for this one
	State    JobState
	Limit    int // how many jobs to give
}

// Archive is what a query found, the last that ended first.
type Archive struct {
	Jobs []Job   // the first ones, with no more than a list shows
	Ends []int64 // when each of all that were found ended, in milliseconds
}

// Archive looks through the jobs that left the board.
//
// shortcut: it reads every job each time, search in the database once a board
// has many thousands.
func (c *Core) Archive(ctx context.Context, q ArchiveQuery) (Archive, error) {
	all, err := c.Jobs(ctx)
	if err != nil {
		return Archive{}, err
	}
	in := func(list []string, x string) bool { return len(list) == 0 || slices.Contains(list, x) }
	now := c.now()
	all = slices.DeleteFunc(all, func(j Job) bool {
		return !j.Archived(now) || q.State != "" && j.State != q.State || !in(q.Projects, j.ProjectID) || slices.Contains(q.Without, j.ProjectID) ||
			!in(q.Roles, j.RoleID) || !in(q.People, j.PeerID) || !j.Has(q.Text)
	})
	slices.SortStableFunc(all, func(a, b Job) int { return cmp.Or(b.DoneAt.Compare(a.DoneAt), cmp.Compare(b.ID, a.ID)) })
	out := Archive{Jobs: []Job{}, Ends: make([]int64, len(all))}
	for i, j := range all {
		out.Ends[i] = j.DoneAt.UnixMilli()
		if i < q.Limit {
			out.Jobs = append(out.Jobs, Job{ID: j.ID, Num: j.Num, ProjectID: j.ProjectID, RoleID: j.RoleID, Title: j.Title, State: j.State, DoneAt: j.DoneAt, PeerID: j.PeerID, Owner: j.Owner, Names: j.Names})
		}
	}
	return out, nil
}

// Has says whether every word of a search stands somewhere in a job: in the
// title, the description, the reason, what was reported or the number.
func (j Job) Has(search string) bool {
	words := strings.Fields(strings.ToLower(search))
	if len(words) == 0 {
		return true
	}
	num := fmt.Sprintf("#%d", j.Num)
	persian := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r - '0' + '۰'
		}
		return r
	}, num)
	text := []string{j.Title, j.Body, j.Reason, num, persian}
	for _, l := range j.Log {
		if l.Kind == "result" || l.Kind == "report" {
			text = append(text, l.Text)
		}
	}
	all := strings.ToLower(strings.Join(text, "\n"))
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(all, w) })
}

/* ---------- a job that goes on from another ---------- */

// follow links a new job to the finished one of the same board it goes on from.
func follow(ctx context.Context, tx *sql.Tx, j *Job, id string) error {
	if id == "" {
		return nil
	}
	old, err := job(ctx, tx, id)
	if err != nil {
		return err
	}
	if old.ProjectID != j.ProjectID || old.State != JobDone {
		return fmt.Errorf("a task goes on from a finished one of its own project: %w", ErrInvalid)
	}
	j.Follows = &JobRef{ID: old.ID, Num: old.Num, Title: old.Title}
	return nil
}

/* ---------- work that nobody checks ---------- */

// FromCheck is the kind of the word that a result still waits for the check of
// the role that asked for it. Nobody can send it as a message.
const FromCheck Kind = "check"

// checkAfter is how long a result may lie before its asker hears of it again.
const checkAfter = time.Hour

const checkMark = "check:" // before the id of the job, which is that of a message too

// unchecked reminds a role of the results it asked for and has not looked at,
// once for each time one comes to the check.
func (c *Core) unchecked(ctx context.Context, q querier, roleID string) ([]Message, error) {
	before := c.now().Add(-checkAfter).UnixMilli()
	// A result that waits for a yes or for a session, or has just been handed over, is no reason to hurry.
	const came = ` AND NOT EXISTS (SELECT 1 FROM message m WHERE m.reply_to <> '' AND m.reply_to = x.message_id AND m.kind = 'result' AND (m.status IN ('waiting', 'held', 'approved') OR m.updated_at > ?2))`
	own, err := jobs(ctx, q, `WHERE j.id IN (SELECT x.id FROM job x WHERE x.from_role = ?1 AND x.role_id <> ?1 AND NOT x.manual AND NOT x.for_user AND x.state = 'review' AND x.device_id = ''
		AND x.since <= ?2 AND NOT EXISTS (SELECT 1 FROM nudge n WHERE n.job_id = x.id AND n.since = x.since)`+came+`)`, roleID, before)
	if err != nil {
		return nil, err
	}
	far, err := c.farJobs(ctx, q, `WHERE f.id IN (SELECT x.id FROM far_job x WHERE x.data ->> 'from' = ?1 AND x.data ->> 'state' = 'review'
		AND x.data ->> 'since' <= ?2 AND NOT EXISTS (SELECT 1 FROM nudge n WHERE n.job_id = x.id AND n.since = x.data ->> 'since')
		AND NOT EXISTS (SELECT 1 FROM job_wish w WHERE w.here AND w.job_id = x.id AND w.kind = 'review' AND w.status <> 'refused')`+came+`)`, roleID, before)
	if err != nil {
		return nil, err
	}
	far = slices.DeleteFunc(far, func(j Job) bool { return !j.Direct || j.AskedBy != "" || j.Manual || j.ForUser })
	var out []Message
	for _, j := range slices.Concat(own, far) {
		out = append(out, Message{ID: checkMark + j.ID, ToRole: roleID, Kind: FromCheck, Status: Approved, ReplyTo: j.MessageID, Title: j.Title, CreatedAt: j.Since, Job: &j})
	}
	return out, nil
}

func claimCheck(ctx context.Context, tx *sql.Tx, j Job, session string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO nudge (job_id, since, session) VALUES (?, ?, ?)
		ON CONFLICT (job_id) DO UPDATE SET since = excluded.since, session = excluded.session`, j.ID, j.Since.UnixMilli(), session)
	return err
}

// unclaimCheck puts such a word back, and says whether id is one.
func unclaimCheck(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	jobID, ok := strings.CutPrefix(id, checkMark)
	if !ok {
		return false, nil
	}
	told, err := list(ctx, tx, scanString, `DELETE FROM nudge WHERE job_id = ? RETURNING session`, jobID)
	if session, err := one(told, err, "reminder"); errors.Is(err, ErrNotFound) {
		return true, nil
	} else if err != nil {
		return true, err
	} else {
		return true, freeSession(ctx, tx, session)
	}
}
