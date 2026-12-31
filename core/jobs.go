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

// A job is one card on the board of a project: work for the agent of a role.
// People and agents call it a task; that name belongs to a kind of message here.

type JobState string

const (
	JobInbox   JobState = "inbox"   // the user has not allowed it yet
	JobReady   JobState = "ready"   // may be started
	JobDoing   JobState = "doing"   // a session works on it
	JobWaiting JobState = "waiting" // cannot go on, for a reason
	JobReview  JobState = "review"  // done, and the role that asked checks it, or the user (ForUser)
	JobDone    JobState = "done"
	JobDropped JobState = "dropped" // cancelled or rejected
)

// Reasons to wait that Kandoo gives by itself. Any other reason is somebody's own words.
const (
	ReasonHeld   = "held"   // the user stopped it
	ReasonRounds = "rounds" // it came back from the check too often
	ReasonLost   = "lost"   // what it waited for will not come
)

// maxRounds is how often a job may come back before a person has to decide.
const maxRounds = 3

var errNoChecks = fmt.Errorf("the role that asked needs conditions to check the work by: %w", ErrInvalid)

// ByKandoo is who changed a job when neither a person nor a role did.
const ByKandoo = "kandoo"

// FromBoard is the kind of a job on its way to an agent, FromNote that of a
// word about a job in work. Nobody can send them as a message.
const (
	FromBoard Kind = "board"
	FromNote  Kind = "note"
)

// Check is one line that can be ticked off: a condition or a step.
type Check struct {
	Text string
	Done bool
}

// JobEntry is one line of the talk or the history of a job.
type JobEntry struct {
	ID    string
	At    time.Time
	Who   string   // a role, ByKandoo, a colleague, or "" for the user
	Kind  string   // made, move, edit, ask, note, report, result, back, ok, cancel, question, command, answer, allow, deny, free, lost, left or run
	State JobState // where the job stood after it
	Text  string   // for an edit the text before it
}

type Job struct {
	ID        string
	Num       int // counts within the project
	ProjectID string
	RoleID    string // who does it, "" while nobody is chosen
	FromRole  string // the role that asked for it, "" for a person
	Manual    bool   // a person asked for it
	AskedBy   string // the colleague who asked, or whose role did; "" for the user
	MessageID string // the message it came with
	Title     string
	Body      string
	Checks    []Check // what must be true in the end
	Steps     []Check // how the agent goes about it
	Files     []File
	Urgent    bool
	Rank      int      // its place in its column, from the user, 0 for none. Among those that are ready it is the front of the line
	Waits     []Wait   // what had or has to end first
	Follows   *JobRef  // the finished one it goes on from
	Next      []JobRef // those that go on from it
	Ask       *JobAsk  // what its session asks the user
	Loose     bool     `json:",omitempty"` // no task, only the question of a session that is on none
	State     JobState
	Reason    string // why it waits or was dropped
	ForUser   bool   // it waits for the user
	Asked     bool   // the user started it and no agent has it yet
	Session   string // the one that works or worked on it
	Rounds    int    // how often it came back from the check
	Worked    int64  // milliseconds in work, without the present stretch
	Since     time.Time
	CreatedAt time.Time
	StartedAt time.Time
	DoneAt    time.Time
	DeviceID  string
	Log       []JobEntry
	Wishes    []Wish `json:",omitempty"` // about it, between two people and not settled yet

	// Only for the copy of a card that a colleague has, see board.go.
	PeerID string            `json:",omitempty"` // whose it is
	Owner  string            `json:",omitempty"` // their name
	Direct bool              `json:",omitempty"` // this user shares the project with them, and not only through somebody
	Live   bool              `json:",omitempty"` // its session is open
	Ended  string            `json:",omitempty"` // how it ended against the wish of this user, until they have seen it
	Names  map[string]string `json:",omitempty"` // of the people and roles in it
}

// Over says that nothing happens with the job any more.
func (j Job) Over() bool { return j.State == JobDone || j.State == JobDropped }

type NewJob struct {
	ProjectID string // needed without a role
	RoleID    string
	FromRole  string // the agent that makes it, "" for the user
	Title     string
	Body      string
	Checks    []string
	Urgent    bool
	After     []string // the jobs that have to end first
	Follows   string   // the finished job it goes on from
	Files     []string // absolute paths, from the user only
	Start     bool     // hand it to the agent now
}

// JobEdit changes what is not nil.
type JobEdit struct {
	Title, Body *string
	Checks      *[]string
	Steps       *[]Check
	Urgent      *bool
	RoleID      *string
	After       *[]string
	Report      string    // what the agent says about its work
	Files       *[]string // the ids of the attachments that stay and the paths of new ones, from the user only

	files *[]File // the same, once there are copies
}

func checksOf(lines []string) []Check {
	out := []Check{}
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, Check{Text: l})
		}
	}
	return out
}

/* ---------- reading ---------- */

const jobColumns = `j.id, j.num, j.project_id, j.role_id, j.from_role, j.from_peer, j.manual, j.message_id, j.title, j.body, j.checks, j.steps, j.files,
	j.urgent, j.rank, j.waits, j.ask, j.state, j.reason, j.for_user, j.asked, j.session, j.rounds, j.worked, j.since, j.created_at, j.started_at, j.done_at, j.device_id`

func jobs(ctx context.Context, q querier, where string, args ...any) ([]Job, error) {
	return list(ctx, q, func(scan func(...any) error) (Job, error) {
		var j Job
		var checks, steps, files, waits, ask, log, follows, next string
		var since, created, started, done int64
		if err := scan(&j.ID, &j.Num, &j.ProjectID, &j.RoleID, &j.FromRole, &j.AskedBy, &j.Manual, &j.MessageID, &j.Title, &j.Body, &checks, &steps, &files,
			&j.Urgent, &j.Rank, &waits, &ask, &j.State, &j.Reason, &j.ForUser, &j.Asked, &j.Session, &j.Rounds, &j.Worked, &since, &created, &started, &done, &j.DeviceID, &log, &follows, &next); err != nil {
			return j, err
		}
		var lines []struct {
			ID, Who, Kind, Text string
			State               JobState
			At                  int64
		}
		if err := errors.Join(fromJSON(checks, &j.Checks), fromJSON(steps, &j.Steps), fromJSON(files, &j.Files), fromJSON(waits, &j.Waits), fromJSON(ask, &j.Ask), fromJSON(log, &lines), fromJSON(follows, &j.Follows), fromJSON(next, &j.Next)); err != nil {
			return j, fmt.Errorf("read job %s: %w", j.ID, err)
		}
		for _, l := range lines {
			j.Log = append(j.Log, JobEntry{ID: l.ID, At: time.UnixMilli(l.At), Who: l.Who, Kind: l.Kind, State: l.State, Text: l.Text})
		}
		j.Since, j.CreatedAt = time.UnixMilli(since), time.UnixMilli(created)
		if started > 0 {
			j.StartedAt = time.UnixMilli(started)
		}
		if done > 0 {
			j.DoneAt = time.UnixMilli(done)
		}
		return j, nil
	}, `SELECT `+jobColumns+`, (SELECT json_group_array(json_object('ID', l.id, 'At', l.at, 'Who', l.who, 'Kind', l.kind, 'State', l.state, 'Text', l.text) ORDER BY l.id)
			FROM job_log l WHERE l.job_id = j.id),
			COALESCE((SELECT json_object('ID', p.id, 'Num', p.num, 'Title', p.title) FROM job p WHERE p.id = j.follows), 'null'),
			(SELECT json_group_array(json_object('ID', n.id, 'Num', n.num, 'Title', n.title) ORDER BY n.id) FROM job n WHERE n.follows = j.id)
		FROM job j `+where+` ORDER BY j.rank = 0, j.rank, j.urgent DESC, j.waits <> '[]' DESC, j.rounds > 0 DESC, j.id`, args...)
}

func job(ctx context.Context, q querier, id string) (Job, error) {
	all, err := jobs(ctx, q, `WHERE j.id = ?`, id)
	return one(all, err, "task")
}

// jobOf is the job a message brought. ok is false for a message without one.
func jobOf(ctx context.Context, q querier, messageID string) (j Job, ok bool, err error) {
	if messageID == "" {
		return j, false, nil
	}
	all, err := jobs(ctx, q, `WHERE j.message_id = ?`, messageID)
	if err != nil || len(all) == 0 {
		return j, false, err
	}
	return all[0], true, nil
}

func sessionOpen(ctx context.Context, q querier, id string) (open bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM session WHERE id = ?)`, id).Scan(&open)
	return open, err
}

// checked says whether the role that asked for a job looks at the result. One of
// this Kandoo can, and one of a colleague who sees the board; never the one that
// did the work.
func checked(ctx context.Context, q querier, j Job) (bool, error) {
	if j.Manual || j.FromRole == "" || j.FromRole == j.RoleID {
		return false, nil
	}
	if j.AskedBy != "" {
		return seesBoard(ctx, q, j.AskedBy, j.ProjectID)
	}
	var here bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE id = ? AND device_id = '' AND NOT removed)`, j.FromRole).Scan(&here)
	return here, err
}

// checkedByUser says whether the user passes a job at the very end. What a
// colleague asked for is theirs to check.
func checkedByUser(ctx context.Context, q querier, j Job) (bool, error) {
	on, err := setting(ctx, q, SettingJobCheck)
	return on == "1" && j.AskedBy == "", err
}

/* ---------- writing ---------- */

func (c *Core) insertJob(ctx context.Context, tx *sql.Tx, j *Job, who string) error {
	now := c.now()
	j.ID, j.Since, j.CreatedAt = cmp.Or(j.ID, newID()), now, now
	if j.Files == nil {
		j.Files = []File{}
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(num), 0) + 1 FROM job WHERE project_id = ?`, j.ProjectID).Scan(&j.Num); err != nil {
		return err
	}
	follows := ""
	if j.Follows != nil {
		follows = j.Follows.ID
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO job (id, num, project_id, role_id, from_role, from_peer, manual, message_id, title, body, checks, files, urgent, after_id, follows, waits, state, asked, since, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?)`, j.ID, j.Num, j.ProjectID, j.RoleID, j.FromRole, j.AskedBy, j.Manual, j.MessageID, j.Title, j.Body,
		toJSON(j.Checks), toJSON(j.Files), j.Urgent, follows, waitsJSON(j), j.State, j.Asked, now.UnixMilli(), now.UnixMilli()); err != nil {
		return err
	}
	return c.logJob(ctx, tx, *j, who, "made", "", false)
}

func saveJob(ctx context.Context, tx *sql.Tx, j Job) error {
	at := func(t time.Time) int64 {
		if t.IsZero() {
			return 0
		}
		return t.UnixMilli()
	}
	if j.Over() {
		// A yes could not change it any more. Notes can still be read.
		if _, err := tx.ExecContext(ctx, `UPDATE job_wish SET status = ?, reason = ? WHERE NOT here AND job_id = ? AND status = ? AND kind <> ?`, WishRefused, RefusedLate, j.ID, WishWaits, WishNote); err != nil {
			return err
		}
	}
	return mustAffect(tx.ExecContext(ctx, `UPDATE job SET role_id = ?, title = ?, body = ?, checks = ?, steps = ?, files = ?, urgent = ?, rank = ?, waits = ?, ask = ?, state = ?, reason = ?, for_user = ?,
			asked = ?, session = ?, rounds = ?, worked = ?, since = ?, started_at = ?, done_at = ? WHERE id = ? AND device_id = ''`,
		j.RoleID, j.Title, j.Body, toJSON(j.Checks), toJSON(j.Steps), toJSON(j.Files), j.Urgent, j.Rank, waitsJSON(&j), toJSON(j.Ask), j.State, j.Reason, j.ForUser,
		j.Asked, j.Session, j.Rounds, j.Worked, at(j.Since), at(j.StartedAt), at(j.DoneAt), j.ID))
}

// logJob adds a line. tell brings it to the session that works on the job.
func (c *Core) logJob(ctx context.Context, tx *sql.Tx, j Job, who, kind, text string, tell bool) error {
	session := ""
	if tell && who != j.RoleID {
		session = j.Session
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO job_log (id, job_id, at, who, kind, state, text, tell) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		newID(), j.ID, c.now().UnixMilli(), who, kind, j.State, text, session)
	return err
}

// turn brings a job to another state, writes down who did it, and frees the
// jobs that waited for its end. The message it came with is left alone.
func (c *Core) turn(ctx context.Context, tx *sql.Tx, j *Job, to JobState, who, kind, text string) error {
	now, wasDoing := c.now(), j.State == JobDoing
	if to != JobReady || j.State != JobReady {
		j.Rank = 0 // a place counts in one column, and what asks the user comes up again
	}
	if wasDoing {
		j.Worked += now.Sub(j.Since).Milliseconds()
	}
	j.State, j.Since, j.Asked, j.DoneAt = to, now, false, time.Time{}
	switch to {
	case JobDoing:
		if j.StartedAt.IsZero() {
			j.StartedAt = now
		}
	case JobDone:
		j.DoneAt = now
	}
	if to != JobWaiting {
		j.Reason, j.Ask = "", nil
		j.ForUser = j.ForUser && to == JobReview // whoever brings it there says so
	}
	if to == JobDropped {
		j.Reason, j.DoneAt = text, now
	}
	if err := saveJob(ctx, tx, *j); err != nil {
		return err
	}
	// A cancel reaches the session as a message.
	if err := c.logJob(ctx, tx, *j, who, kind, text, wasDoing && kind != "cancel"); err != nil || !j.Over() {
		return err
	}
	return c.waitsOver(ctx, tx, j.ID)
}

// turnBoth is turn, and the message the job came with follows.
func (c *Core) turnBoth(ctx context.Context, tx *sql.Tx, j *Job, to JobState, who, kind, text string) error {
	if err := c.turn(ctx, tx, j, to, who, kind, text); err != nil {
		return err
	}
	status := map[JobState]Status{JobReady: Approved, JobDoing: Delivered, JobReview: Done, JobDone: Done, JobDropped: Rejected}[to]
	if j.MessageID == "" || status == "" {
		return nil
	}
	m, err := message(ctx, tx, j.MessageID)
	if errors.Is(err, ErrNotFound) {
		return nil // it went with its channel
	}
	if err != nil || m.Status == status {
		return err
	}
	ch, err := channel(ctx, tx, m.ChannelID)
	if err != nil {
		return err
	}
	m.Status, m.ToSession, m.Reason = status, j.Session, j.Reason
	return c.saveStatus(ctx, tx, ch, m)
}

/* ---------- with the message it came with ---------- */

// openJob makes a job of a message that asks a role of this computer for work.
func (c *Core) openJob(ctx context.Context, tx *sql.Tx, m Message) error {
	r, err := role(ctx, tx, m.ToRole)
	if err != nil {
		return err
	}
	j := Job{ProjectID: r.ProjectID, RoleID: r.ID, FromRole: m.FromRole, Manual: m.Manual, MessageID: m.ID, Title: m.Title, Body: m.Body,
		Checks: checksOf(m.Checks), Urgent: m.Urgent, State: JobReady}
	if m.Status == Waiting {
		j.State = JobInbox
	}
	ch, err := channel(ctx, tx, m.ChannelID)
	if err != nil {
		return err
	}
	j.AskedBy = ch.PeerID
	if ch.Remote.Person {
		j.FromRole = ""
	}
	who := m.FromRole
	if m.Manual {
		who = j.AskedBy
	}
	return c.insertJob(ctx, tx, &j, who)
}

// jobFollows brings a job to where the user has just put its message. start
// hands it to the agent at once.
func (c *Core) jobFollows(ctx context.Context, tx *sql.Tx, m Message, start bool) error {
	j, ok, err := jobOf(ctx, tx, m.ID)
	if err != nil || !ok {
		return err
	}
	to := map[Status]JobState{Waiting: JobInbox, Approved: JobReady, Rejected: JobDropped}[m.Status]
	if err := c.turn(ctx, tx, &j, to, "", "move", m.Reason); err != nil || !start {
		return err
	}
	j.Asked = true
	return saveJob(ctx, tx, j)
}

// jobAnswered ends the job of a task that got its result, or that the one who
// asked takes back. begun says whether an agent knows about it.
func (c *Core) jobAnswered(ctx context.Context, tx *sql.Tx, m Message) (begun bool, err error) {
	j, ok, err := jobOf(ctx, tx, m.ReplyTo)
	if err != nil || !ok || j.Over() {
		return true, err
	}
	begun = j.State == JobDoing || j.Session != ""
	if m.Kind == Cancel {
		return begun, c.turnBoth(ctx, tx, &j, JobDropped, m.FromRole, "cancel", m.Title)
	}
	return begun, c.finish(ctx, tx, &j, m.FromRole, strings.TrimSpace(m.Title+"\n\n"+m.Body))
}

func (c *Core) finish(ctx context.Context, tx *sql.Tx, j *Job, who, report string) error {
	check, err := checked(ctx, tx, *j)
	if err != nil {
		return err
	}
	user, err := checkedByUser(ctx, tx, *j)
	if err != nil {
		return err
	}
	to := JobDone
	if check || user {
		to = JobReview
	}
	j.ForUser = user && !check // the role that asked looks first
	return c.turnBoth(ctx, tx, j, to, who, "result", report)
}

// dropJobs ends the jobs of messages that go away with their channel.
func (c *Core) dropJobs(ctx context.Context, tx *sql.Tx, channelID string, gone ...Status) error {
	all, err := jobs(ctx, tx, `WHERE j.state NOT IN (?, ?) AND j.message_id IN (SELECT id FROM message WHERE channel_id = ? AND status IN (SELECT value FROM json_each(?)))`,
		JobDone, JobDropped, channelID, toJSON(gone))
	if err != nil {
		return err
	}
	for _, j := range all {
		if err := c.turn(ctx, tx, &j, JobDropped, ByKandoo, "move", ""); err != nil {
			return err
		}
	}
	return nil
}

// freeJobs takes the open jobs of a role that goes away back to nobody. What the
// user has not allowed yet still needs their yes.
func (c *Core) freeJobs(ctx context.Context, tx *sql.Tx, roleID string) error {
	all, err := jobs(ctx, tx, `WHERE j.role_id = ? AND j.state NOT IN (?, ?)`, roleID, JobDone, JobDropped)
	if err != nil {
		return err
	}
	for _, j := range all {
		to := j.State
		if to != JobWaiting && to != JobInbox || j.Ask != nil && j.Ask.Hook { // the window of its question closes
			to = JobReady
		}
		j.RoleID, j.Session = "", ""
		if err := c.turn(ctx, tx, &j, to, ByKandoo, "move", ""); err != nil {
			return err
		}
	}
	return nil
}

/* ---------- what people and agents do ---------- */

// AddJob puts work on a board. What one role wants from another goes as a
// message instead, so that it takes the way the users allowed.
func (c *Core) AddJob(ctx context.Context, n NewJob) (Job, error) {
	n.Title = strings.TrimSpace(n.Title)
	if n.Title == "" || strings.ContainsAny(n.Title, "\r\n") {
		return Job{}, fmt.Errorf("a task needs a title of one line: %w", ErrInvalid)
	}
	if n.FromRole != "" && (len(n.Files) > 0 || n.RoleID != "" && n.RoleID != n.FromRole) {
		return Job{}, fmt.Errorf("work for another role goes as a message of kind task: %w", ErrNotAllowed)
	}
	if n.RoleID != "" {
		var here bool
		if err := c.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE id = ?)`, n.RoleID).Scan(&here); err != nil {
			return Job{}, err
		} else if !here {
			return c.askJob(ctx, n)
		}
	}
	files, err := c.takeJobFiles(n.Files)
	if err != nil {
		return Job{}, err
	}
	j := Job{ProjectID: n.ProjectID, RoleID: n.RoleID, FromRole: n.FromRole, Manual: n.FromRole == "", Title: n.Title, Body: strings.TrimSpace(n.Body), Checks: checksOf(n.Checks), Files: files,
		Urgent: n.Urgent, State: JobReady, Asked: n.Start && n.RoleID != ""}
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		if n.RoleID != "" {
			r, err := hereRole(ctx, tx, n.RoleID)
			if err != nil {
				return err
			}
			j.ProjectID = r.ProjectID
		}
		var known bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM project WHERE id = ? AND NOT removed AND device_id = '')`, j.ProjectID).Scan(&known); err != nil {
			return err
		}
		if !known {
			return fmt.Errorf("project: %w", ErrNotFound)
		}
		if err := follow(ctx, tx, &j, n.Follows); err != nil {
			return err
		}
		if err := c.setAfter(ctx, tx, &j, n.After); err != nil {
			return err
		} else if j.blocked() {
			j.State, j.Asked = JobWaiting, false
		}
		return c.insertJob(ctx, tx, &j, n.FromRole)
	})
	if err != nil {
		c.removeFiles(files)
		return Job{}, err
	}
	return c.Job(ctx, j.ID)
}

func hereRole(ctx context.Context, q querier, id string) (Role, error) {
	r, err := role(ctx, q, id)
	switch {
	case err != nil:
		return r, err
	case r.Removed:
		return r, fmt.Errorf("role: %w", ErrNotFound)
	case r.DeviceID != "":
		return r, ErrElsewhere
	}
	return r, nil
}

// change runs one step on a job of this device.
func (c *Core) change(ctx context.Context, id string, step func(*sql.Tx, *Job) error) (Job, error) {
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		j, err := c.anyJob(ctx, tx, id)
		if err != nil {
			return err
		}
		if j.PeerID != "" {
			return fmt.Errorf("a colleague has this task in their Kandoo: %w", ErrNotAllowed)
		}
		if j.DeviceID != "" {
			return ErrElsewhere
		}
		return step(tx, &j)
	})
	if err != nil {
		return Job{}, err
	}
	return c.Job(ctx, id)
}

// EditJob changes the text of a job, its steps, or who does it. Whoever works
// on it hears about a new text.
func (c *Core) EditJob(ctx context.Context, id, who string, e JobEdit) (_ Job, failed error) {
	if e.Files != nil {
		if who != "" {
			return Job{}, fmt.Errorf("only a person attaches files: %w", ErrNotAllowed)
		}
		j, err := c.Job(ctx, id)
		if err != nil {
			return Job{}, err
		}
		files, fresh, err := c.pickFiles(j, *e.Files)
		if err != nil {
			return Job{}, err
		}
		e.files = &files
		defer func() {
			if failed != nil {
				c.removeFiles(fresh)
			}
		}()
	}
	if j, far := c.isFar(ctx, id); far {
		switch {
		case e.Steps != nil || e.RoleID != nil || e.After != nil || strings.TrimSpace(e.Report) != "":
			return Job{}, fmt.Errorf("only the one who does a task changes its steps, its role, its report and what it waits for: %w", ErrNotAllowed)
		case e.Title == nil && e.Body == nil && e.Checks == nil && e.Urgent == nil && e.files == nil:
			return j, nil
		case j.Over():
			return Job{}, ErrWrongStatus
		case e.Title != nil && (strings.TrimSpace(*e.Title) == "" || strings.ContainsAny(strings.TrimSpace(*e.Title), "\r\n")):
			return Job{}, fmt.Errorf("a task needs a title of one line: %w", ErrInvalid)
		case e.Checks != nil && len(checksOf(*e.Checks)) == 0 && !j.Manual && j.FromRole != "" && j.FromRole != j.RoleID:
			return Job{}, errNoChecks
		}
		if e.files != nil {
			files, err := asTheyKnow(ctx, c.db, j, *e.files)
			if err != nil {
				return Job{}, err
			}
			e.files = &files
		}
		return c.wish(ctx, j, who, WishEdit, WishBody{Title: e.Title, Body: e.Body, Checks: e.Checks, Urgent: e.Urgent, Files: e.files})
	}
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error { return c.edit(ctx, tx, j, who, e) })
}

func (c *Core) edit(ctx context.Context, tx *sql.Tx, j *Job, who string, e JobEdit) error {
	if j.Over() {
		return ErrWrongStatus
	}
	before := editText(*j)
	if e.Title != nil || e.Body != nil || e.Checks != nil || e.files != nil {
		if err := j.byAsker(who); err != nil {
			return err
		}
	}
	if e.Title != nil {
		if j.Title = strings.TrimSpace(*e.Title); j.Title == "" || strings.ContainsAny(j.Title, "\r\n") {
			return fmt.Errorf("a task needs a title of one line: %w", ErrInvalid)
		}
	}
	if e.Body != nil {
		j.Body = strings.TrimSpace(*e.Body)
	}
	if e.Checks != nil {
		j.Checks = checksOf(*e.Checks)
		if check, err := checked(ctx, tx, *j); err != nil {
			return err
		} else if check && len(j.Checks) == 0 {
			return errNoChecks
		}
	}
	if e.files != nil {
		j.Files = *e.files // the copy of one that was taken away goes when Kandoo starts again
	}
	if e.Steps != nil {
		j.Steps = *e.Steps
	}
	if e.Urgent != nil {
		j.Urgent = *e.Urgent
	}
	if e.RoleID != nil && *e.RoleID != j.RoleID {
		if err := giveJob(ctx, tx, j, *e.RoleID); err != nil {
			return err
		}
	}
	if e.After != nil {
		if err := c.putAfter(ctx, tx, j, *e.After, who); err != nil {
			return err
		}
	}
	if err := saveJob(ctx, tx, *j); err != nil {
		return err
	}
	if editText(*j) != before {
		if err := c.logJob(ctx, tx, *j, who, "edit", before, j.State == JobDoing); err != nil {
			return err
		}
	}
	if r := strings.TrimSpace(e.Report); r != "" {
		return c.logJob(ctx, tx, *j, who, "report", r, false)
	}
	return nil
}

// byAsker keeps the agent that does the work from changing what was asked.
func (j Job) byAsker(who string) error {
	if who != "" && who == j.RoleID && !j.Manual && j.FromRole != "" && j.FromRole != who {
		return fmt.Errorf("another role asked for it, so only that role or a person changes or drops it: %w", ErrNotAllowed)
	}
	return nil
}

func editText(j Job) string {
	text := j.Title + "\n\n" + j.Body
	for _, c := range j.Checks {
		text += "\n- " + c.Text
	}
	for _, f := range j.Files {
		text += "\n+ " + f.Name + " " + f.ID
	}
	return strings.TrimSpace(text)
}

func giveJob(ctx context.Context, tx *sql.Tx, j *Job, roleID string) error {
	if j.MessageID != "" {
		return fmt.Errorf("another role asked this one for it: %w", ErrNotAllowed)
	}
	if j.State != JobReady && j.State != JobWaiting {
		return ErrWrongStatus
	}
	if roleID != "" {
		r, err := hereRole(ctx, tx, roleID)
		if err != nil {
			return err
		}
		if r.ProjectID != j.ProjectID {
			return fmt.Errorf("a role of another project: %w", ErrInvalid)
		}
	}
	j.RoleID, j.Session, j.Asked, j.Rank = roleID, "", false, 0
	return nil
}

// putAfter lets a job wait for other ones instead of those it waited for.
func (c *Core) putAfter(ctx context.Context, tx *sql.Tx, j *Job, after []string, who string) error {
	before := j.Waits
	if err := c.setAfter(ctx, tx, j, after); err != nil || slices.Equal(before, j.Waits) {
		return err
	}
	switch {
	case j.State != JobReady && j.State != JobWaiting:
		return ErrWrongStatus
	case j.State == JobWaiting:
		return c.goOn(ctx, tx, j)
	case j.blocked():
		return c.turn(ctx, tx, j, JobWaiting, who, "move", "")
	}
	return nil
}

// NoteJob adds to the talk of a job. The session that works on it gets the note.
func (c *Core) NoteJob(ctx context.Context, id, who, text string) (Job, error) {
	if text = strings.TrimSpace(text); text == "" {
		return Job{}, fmt.Errorf("a note without text: %w", ErrInvalid)
	}
	if j, far := c.isFar(ctx, id); far {
		return c.wish(ctx, j, who, WishNote, WishBody{Text: text})
	}
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error { return c.note(ctx, tx, j, who, text) })
}

func (c *Core) note(ctx context.Context, tx *sql.Tx, j *Job, who, text string) error {
	if text = strings.TrimSpace(text); text == "" {
		return ErrInvalid
	}
	return c.logJob(ctx, tx, *j, who, "note", text, j.State == JobDoing)
}

// isFar finds the card of a colleague. An error shows when the job is looked
// for again.
func (c *Core) isFar(ctx context.Context, id string) (Job, bool) {
	j, err := c.anyJob(ctx, c.db, id)
	return j, err == nil && j.PeerID != ""
}

// AskJob is the user who starts a job from Kandoo: the next free session of the
// role gets it.
func (c *Core) AskJob(ctx context.Context, id string) (Job, error) {
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error {
		if j.RoleID == "" {
			return fmt.Errorf("nobody is chosen to do it: %w", ErrInvalid)
		}
		switch j.State {
		case JobReady:
		case JobInbox:
			if j.MessageID != "" {
				return ErrWrongStatus // the yes to its message does it
			}
			if err := c.toReady(ctx, tx, j, "", ""); err != nil {
				return err
			}
		case JobWaiting:
			if err := c.toReady(ctx, tx, j, "", ""); err != nil {
				return err
			}
		case JobDoing: // its session is gone, another one goes on
			if open, err := sessionOpen(ctx, tx, j.Session); err != nil {
				return err
			} else if open {
				return ErrWrongStatus
			}
		default:
			return ErrWrongStatus
		}
		j.Asked = true
		if err := saveJob(ctx, tx, *j); err != nil {
			return err
		}
		return c.logJob(ctx, tx, *j, "", "ask", "", false)
	})
}

// RaiseJob puts a job one place further to the front of the line of its role.
func (c *Core) RaiseJob(ctx context.Context, id string) (Job, error) {
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error {
		if j.State != JobReady || j.RoleID == "" {
			return ErrWrongStatus
		}
		line, err := jobs(ctx, tx, `WHERE j.role_id = ? AND j.state = ? AND NOT j.asked AND j.device_id = ''`, j.RoleID, JobReady)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(line, func(x Job) bool { return x.ID == id })
		if i < 1 {
			return nil
		}
		line[i-1], line[i] = line[i], line[i-1]
		for n, x := range line {
			// Those behind it stay without a place, so that an urgent one still comes before them.
			if n >= i && x.Rank == 0 {
				break
			}
			x.Rank = n + 1
			if err := saveJob(ctx, tx, x); err != nil {
				return err
			}
		}
		return nil
	})
}

// OrderJobs gives the jobs of this device in one state their places, in the
// order of ids. Those that are not named, or left the state meanwhile, get none.
// What the user started goes before the rest of a line that does not stop, so
// a job put in front of it is started as well.
func (c *Core) OrderJobs(ctx context.Context, state JobState, ids []string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		if err := mustAffect(tx.ExecContext(ctx, `UPDATE job SET rank = COALESCE((SELECT key + 1 FROM json_each(?) WHERE value = job.id), 0) WHERE state = ? AND device_id = ''`, toJSON(ids), state)); err != nil || state != JobReady {
			return err
		}
		ahead, err := jobs(ctx, tx, `WHERE j.state = ?1 AND j.device_id = '' AND NOT j.asked AND j.rank > 0 AND j.role_id IN (SELECT id FROM role WHERE nonstop)
			AND EXISTS (SELECT 1 FROM job b WHERE b.role_id = j.role_id AND b.state = ?1 AND b.device_id = '' AND b.asked AND (b.rank = 0 OR b.rank > j.rank))`, state)
		if err != nil {
			return err
		}
		for _, j := range ahead {
			j.Asked = true
			if err := saveJob(ctx, tx, j); err != nil {
				return err
			}
			if err := c.logJob(ctx, tx, j, "", "ask", "", false); err != nil {
				return err
			}
		}
		return nil
	})
}

// StopLine takes back the start of the named jobs, but for those an agent took
// meanwhile. Their roles do not work nonstop any more: they would go on with the
// same jobs at once.
func (c *Core) StopLine(ctx context.Context, ids []string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		line, err := jobs(ctx, tx, `WHERE j.state = ? AND j.device_id = '' AND j.id IN (SELECT value FROM json_each(?))`, JobReady, toJSON(ids))
		if err != nil {
			return err
		}
		for _, j := range line {
			if _, err := tx.ExecContext(ctx, `UPDATE role SET nonstop = 0 WHERE id = ?`, j.RoleID); err != nil {
				return err
			}
			if !j.Asked {
				continue
			}
			if err := c.move(ctx, tx, &j, "", JobReady, ""); err != nil {
				return err
			}
		}
		return nil
	})
}

// StartJob is an agent that takes a job. A job without a role becomes its own.
func (c *Core) StartJob(ctx context.Context, id, roleID, session string) (Job, error) {
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error {
		if j.State == JobDoing && j.Session == session && j.RoleID == roleID {
			return nil
		}
		return c.start(ctx, tx, j, roleID, session)
	})
}

// RunJob is StartJob for the session that the user opened for the job with a
// command. When the job had a question, that was the answer.
func (c *Core) RunJob(ctx context.Context, id, roleID, session, command string) (Job, error) {
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error {
		if err := c.logJob(ctx, tx, *j, "", "run", command, false); err != nil {
			return err
		}
		return c.start(ctx, tx, j, roleID, session)
	})
}

// CanRun says why RunJob would refuse a job.
func (c *Core) CanRun(ctx context.Context, id, roleID string) error {
	_, err := c.change(ctx, id, func(tx *sql.Tx, j *Job) error { return startable(ctx, tx, j, roleID) })
	return err
}

func (c *Core) start(ctx context.Context, tx *sql.Tx, j *Job, roleID, session string) error {
	if err := startable(ctx, tx, j, roleID); err != nil {
		return err
	}
	if other, err := workOf(ctx, tx, session, j.ID); err != nil {
		return err
	} else if other != nil {
		return fmt.Errorf("this session works on task %d, %q; finish it or let it wait first: %w", other.Num, other.Title, ErrNotAllowed)
	}
	j.Session = session
	return c.turnBoth(ctx, tx, j, JobDoing, roleID, "move", "")
}

// startable says why a role cannot take a job. One without a role becomes its own.
func startable(ctx context.Context, q querier, j *Job, roleID string) error {
	if j.RoleID == "" {
		r, err := role(ctx, q, roleID)
		if err != nil {
			return err
		}
		if r.ProjectID == j.ProjectID {
			j.RoleID = roleID
		}
	}
	if j.RoleID != roleID {
		return fmt.Errorf("another role does this task: %w", ErrNotAllowed)
	}
	switch j.State {
	case JobReady, JobWaiting:
		if i := slices.IndexFunc(j.Waits, func(w Wait) bool { return w.Over == "" }); i >= 0 {
			return fmt.Errorf("it waits for %q: %w", j.Waits[i].Name, ErrNotAllowed)
		}
	case JobDoing:
		if open, err := sessionOpen(ctx, q, j.Session); err != nil {
			return err
		} else if open {
			return fmt.Errorf("another session works on it: %w", ErrNotAllowed)
		}
	case JobInbox:
		return fmt.Errorf("the user has not allowed it yet: %w", ErrNotAllowed)
	default:
		return ErrWrongStatus
	}
	return nil
}

// workOf is the job a session has in work, other than the one named.
func workOf(ctx context.Context, q querier, session, but string) (*Job, error) {
	if session == "" {
		return nil, nil
	}
	all, err := jobs(ctx, q, `WHERE j.session = ? AND j.state = ? AND j.id <> ?`, session, JobDoing, but)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return &all[0], nil
}

// OpenWork is what a session has in work or let wait.
func (c *Core) OpenWork(ctx context.Context, session string) ([]Job, error) {
	return jobs(ctx, c.db, `WHERE j.session = ? AND j.state IN (?, ?)`, session, JobDoing, JobWaiting)
}

// FinishJob is the agent that did the work and says what came out. A role that
// asked for it gets the report as a message and checks it.
func (c *Core) FinishJob(ctx context.Context, id, roleID, session, report string) (Job, error) {
	if report = strings.TrimSpace(report); report == "" {
		return Job{}, fmt.Errorf("a finished task needs a report: %w", ErrInvalid)
	}
	j, err := c.Job(ctx, id)
	if err != nil {
		return j, err
	}
	if j.RoleID != roleID {
		return Job{}, fmt.Errorf("another role does this task: %w", ErrNotAllowed)
	}
	if j.State != JobReady && j.State != JobDoing && j.State != JobWaiting {
		return Job{}, ErrWrongStatus
	}
	if j.MessageID != "" {
		m, err := c.Message(ctx, j.MessageID)
		if err == nil {
			_, err = c.Send(ctx, NewMessage{ChannelID: m.ChannelID, FromRole: roleID, Kind: Result, Title: j.Title, Body: report, ReplyTo: m.ID, Session: session})
		}
		if err == nil {
			return c.Job(ctx, id)
		}
		if !errors.Is(err, ErrClosed) && !errors.Is(err, ErrNotFound) {
			return Job{}, err
		}
	}
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error { return c.finish(ctx, tx, j, roleID, report) })
}

// ReviewJob is the answer of the one who asked: good, or back with a reason.
// failed are the numbers of the conditions that are not met, from 1 on.
func (c *Core) ReviewJob(ctx context.Context, id, who string, ok bool, note string, failed []int) (Job, error) {
	if j, far := c.isFar(ctx, id); far {
		if err := reviewable(j, ok, strings.TrimSpace(note), failed); err != nil {
			return Job{}, err
		}
		return c.wish(ctx, j, who, WishReview, WishBody{OK: ok, Text: strings.TrimSpace(note), Failed: failed})
	}
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error { return c.review(ctx, tx, j, who, ok, note, failed) })
}

func reviewable(j Job, ok bool, note string, failed []int) error {
	if j.State != JobReview {
		return ErrWrongStatus
	}
	if ok && len(failed) > 0 || !ok && note == "" {
		return fmt.Errorf("work goes back with a reason, and only good work passes: %w", ErrInvalid)
	}
	return nil
}

func (c *Core) review(ctx context.Context, tx *sql.Tx, j *Job, who string, ok bool, note string, failed []int) error {
	note = strings.TrimSpace(note)
	if err := reviewable(*j, ok, note, failed); err != nil {
		return err
	}
	if who == "" && j.AskedBy != "" {
		return fmt.Errorf("a colleague asked for it, so they check the work: %w", ErrNotAllowed)
	}
	if who != "" && j.ForUser {
		return fmt.Errorf("the user checks this one: %w", ErrNotAllowed)
	}
	if who != "" && who != j.FromRole && who != j.AskedBy {
		return fmt.Errorf("only the role that asked for it checks the work: %w", ErrNotAllowed)
	}
	for i := range j.Checks {
		j.Checks[i].Done = ok || len(failed) > 0 && !slices.Contains(failed, i+1)
	}
	if ok {
		user, err := checkedByUser(ctx, tx, *j)
		if err != nil {
			return err
		}
		if user && who != "" {
			j.ForUser = true
			return c.turnBoth(ctx, tx, j, JobReview, who, "ok", note)
		}
		return c.turnBoth(ctx, tx, j, JobDone, who, "ok", note)
	}
	j.Rounds++
	if j.ForUser { // the user has decided, so the agent goes on at once
		if err := c.turnBoth(ctx, tx, j, JobReady, who, "back", note); err != nil {
			return err
		}
		j.Asked = j.RoleID != ""
		return saveJob(ctx, tx, *j)
	}
	if j.Rounds < maxRounds {
		return c.turnBoth(ctx, tx, j, JobReady, who, "back", note)
	}
	j.Reason, j.ForUser = ReasonRounds, true
	return c.turnBoth(ctx, tx, j, JobWaiting, who, "back", note)
}

// MoveJob puts a job elsewhere by hand. An agent ends its own work with
// FinishJob; who asked for work closes it with ReviewJob.
func (c *Core) MoveJob(ctx context.Context, id, who string, to JobState, note string) (Job, error) {
	if j, far := c.isFar(ctx, id); far && to == JobDropped {
		if j.Over() {
			return Job{}, ErrWrongStatus
		}
		return c.wish(ctx, j, who, WishDrop, WishBody{Text: strings.TrimSpace(note)})
	}
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error { return c.move(ctx, tx, j, who, to, note) })
}

func (c *Core) move(ctx context.Context, tx *sql.Tx, j *Job, who string, to JobState, note string) error {
	note = strings.TrimSpace(note)
	if j.State == JobReady && to == JobReady && j.Asked && who == "" { // the user takes the start back
		j.Asked = false
		if err := saveJob(ctx, tx, *j); err != nil {
			return err
		}
		return c.logJob(ctx, tx, *j, who, "move", note, false)
	}
	if j.State == to {
		return ErrWrongStatus
	}
	if j.State == JobInbox {
		switch {
		case to == JobDropped && who != "" && (who == j.AskedBy || who == j.FromRole): // they take it back
		case j.MessageID != "" || to != JobReady && to != JobDropped:
			return ErrWrongStatus // a yes or a no to its message moves it
		case who != "":
			return ErrNotAllowed
		}
	}
	switch to {
	case JobReady:
		if j.State == JobReview {
			return fmt.Errorf("the check brings it back: %w", ErrNotAllowed)
		}
		if j.State == JobDone && note == "" {
			return fmt.Errorf("say why it is open again: %w", ErrInvalid)
		}
		return c.toReady(ctx, tx, j, who, note)
	case JobWaiting:
		return c.hold(ctx, tx, j, who, Hold{Text: note}, AskQuestion{})
	case JobDone:
		if who != "" {
			return fmt.Errorf("an agent finishes a task with a report: %w", ErrNotAllowed)
		}
		if j.FromRole != "" && !j.Manual && j.FromRole != j.RoleID {
			check, err := checked(ctx, tx, *j)
			if err != nil {
				return err
			}
			// When nobody is left who could check, the user closes it.
			if j.AskedBy != "" && check || !check && j.State != JobReview {
				return fmt.Errorf("somebody else asked for it, so it ends with a result and their check: %w", ErrNotAllowed)
			}
		}
		return c.turnBoth(ctx, tx, j, JobDone, who, "move", note)
	case JobDropped:
		if j.State == JobDone {
			return ErrWrongStatus
		}
		if err := j.byAsker(who); err != nil {
			return err
		}
		return c.turnBoth(ctx, tx, j, JobDropped, who, "move", note)
	}
	return fmt.Errorf("state %q: %w", to, ErrInvalid)
}

// toReady also stops waiting for what is still open.
func (c *Core) toReady(ctx context.Context, tx *sql.Tx, j *Job, who, note string) error {
	j.Waits = slices.DeleteFunc(j.Waits, func(w Wait) bool { return w.Over == "" })
	if j.Reason == ReasonRounds {
		j.Rounds = 0 // a person decided to go on
	}
	return c.turnBoth(ctx, tx, j, JobReady, who, "move", note)
}

/* ---------- on the way to an agent ---------- */

// nextInLine is the job a role that works nonstop takes now, or nil. It takes
// one at a time: two sessions of a role would work on the same files. Work that
// a closed session left behind stops the line until somebody decides about it.
func nextInLine(ctx context.Context, q querier, r Role) (*Job, error) {
	if !r.Nonstop {
		return nil, nil
	}
	all, err := jobs(ctx, q, `WHERE j.role_id = ? AND j.state IN (?, ?, ?) AND j.device_id = ''`, r.ID, JobReady, JobDoing, JobWaiting)
	if err != nil || slices.ContainsFunc(all, func(j Job) bool { return j.State == JobDoing || j.Asked || j.Ask != nil && j.Ask.Hook }) {
		return nil, err
	}
	i := slices.IndexFunc(all, func(j Job) bool { return j.State == JobReady })
	if i < 0 {
		return nil, nil
	}
	return &all[i], nil
}

// boardWork lists the jobs the user started, the next one of a role that works
// nonstop, the notes about jobs in work, and the results that nobody checks, in
// the form of messages.
func (c *Core) boardWork(ctx context.Context, q querier, r Role) ([]Message, error) {
	asked, err := jobs(ctx, q, `WHERE j.role_id = ? AND j.asked AND j.device_id = ''`, r.ID)
	if err != nil {
		return nil, err
	}
	next, err := nextInLine(ctx, q, r)
	if err != nil {
		return nil, err
	}
	var out []Message
	for _, j := range asked {
		out = append(out, Message{ID: j.ID, ToRole: r.ID, Kind: FromBoard, Status: Approved, Urgent: j.Urgent, Title: j.Title, CreatedAt: j.CreatedAt, Job: &j})
	}
	if next != nil {
		m := Message{ID: next.ID, ToRole: r.ID, Kind: FromBoard, Status: Approved, Urgent: next.Urgent, Title: next.Title, CreatedAt: next.CreatedAt, Job: next, InLine: true}
		if next.MessageID != "" { // held back with its channel
			from, err := message(ctx, q, next.MessageID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			m.ChannelID = from.ChannelID
		}
		out = append(out, m)
	}
	type note struct{ id, job, tell, text, kind string }
	notes, err := list(ctx, q, func(scan func(...any) error) (note, error) {
		var n note
		return n, scan(&n.id, &n.job, &n.tell, &n.text, &n.kind)
	}, `SELECT l.id, l.job_id, l.tell, l.text, l.kind FROM job_log l JOIN job j ON j.id = l.job_id WHERE l.tell <> '' AND j.role_id = ?`, r.ID)
	if err != nil {
		return nil, err
	}
	for _, n := range notes {
		j, err := job(ctx, q, n.job)
		if err != nil {
			return nil, err
		}
		out = append(out, Message{ID: n.id, ToRole: r.ID, Kind: FromNote, Status: Approved, ToSession: n.tell, Title: n.kind, Body: n.text, Job: &j})
	}
	late, err := c.unchecked(ctx, q, r.ID)
	return append(out, late...), err
}

// boardFor says whether a session is the one for a job or a note.
func boardFor(ctx context.Context, q querier, m Message, sessionID, chosen string, open []Session) (bool, error) {
	if m.Kind == FromNote {
		return m.ToSession == sessionID, nil
	}
	if m.Kind == FromCheck { // the one that asked knows what it wanted
		asked, err := askedBy(ctx, q, m, m.ToRole)
		return pickSession(asked, chosen, open) == sessionID, err
	}
	if m.Job.goesOn() && m.Job.Session != sessionID {
		return false, nil
	}
	var free []Session // one job for a session at a time
	for _, s := range open {
		other, err := workOf(ctx, q, s.ID, m.ID)
		if err != nil {
			return false, err
		}
		if other == nil {
			free = append(free, s)
		}
	}
	if len(free) == 0 && len(open) > 0 {
		return false, nil
	}
	return pickSession(m.Job.Session, chosen, free) == sessionID, nil
}

func (c *Core) claimBoard(ctx context.Context, tx *sql.Tx, m *Message, sessionID string) error {
	if m.Kind == FromNote {
		_, err := tx.ExecContext(ctx, `UPDATE job_log SET tell = '' WHERE id = ?`, m.ID)
		return err
	}
	m.Job.Session = sessionID
	return c.turnBoth(ctx, tx, m.Job, JobDoing, m.ToRole, "move", "")
}

// unclaimBoard puts a job or a note back, and says whether id is one.
func (c *Core) unclaimBoard(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	j, err := job(ctx, tx, id)
	if err == nil {
		if j.State != JobDoing {
			return true, ErrWrongStatus
		}
		if err := freeSession(ctx, tx, j.Session); err != nil {
			return true, err
		}
		if err := c.turnBoth(ctx, tx, &j, JobReady, ByKandoo, "move", ""); err != nil {
			return true, err
		}
		j.Asked = true
		return true, saveJob(ctx, tx, j)
	}
	if !errors.Is(err, ErrNotFound) {
		return false, err
	}
	told, err := list(ctx, tx, scanString, `UPDATE job_log SET tell = (SELECT session FROM job WHERE job.id = job_id) WHERE id = ? RETURNING tell`, id)
	if err != nil || len(told) == 0 {
		return false, err
	}
	return true, freeSession(ctx, tx, told[0])
}

// freeSession takes back that a session is busy with what it did not get.
func freeSession(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `UPDATE session SET busy = 0, from_message = 0 WHERE id = ?`, id)
	return err
}

// comparedAt is followed by the id of a role: when an agent of it was last asked
// to compare the board with the other places where its tasks are.
const comparedAt = "compared_at:"

// TakeCompare reports whether it is time for the next comparison, and takes that
// turn: of several sessions only one hears yes, and the others make no second
// card for the same task.
func (c *Core) TakeCompare(ctx context.Context, roleID string, every time.Duration) (bool, error) {
	now := c.now()
	res, err := c.db.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?1, ?2)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value WHERE CAST(value AS INTEGER) <= ?3`,
		comparedAt+roleID, now.UnixMilli(), now.Add(-every).UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
