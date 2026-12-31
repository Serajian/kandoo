package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

// What a job waits for: other jobs, replies to messages, and the user. It goes
// on when nothing of it is left.

// How something a job waited for ended.
const (
	WaitOK   = "ok"
	WaitLost = "lost" // it will not come any more
)

// Wait is one thing that has to end before a job goes on. It names a job or a
// message, and stays on the job after its end.
type Wait struct {
	Job     string
	Message string // a question or a task of the role that wants its reply
	Name    string // what people call it
	Over    string // "" while it is open
}

// Option is an answer the user can choose.
type Option struct {
	Label   string
	Note    string
	Command string `json:",omitempty"` // for Claude Code, starts a new session when the user chooses it
	Picture *File  `json:",omitempty"` // what it would look like
}

type AskQuestion struct {
	Text     string
	Options  []Option
	Multi    bool   // more than one may be chosen
	Pictures []File `json:",omitempty"`
}

// PlanTool is the tool with which a session asks its user to approve its plan.
const PlanTool = "ExitPlanMode"

// JobAsk is what the session on a job wants from the user: an answer, the
// permission to use a tool, or with PlanTool a yes to the plan in Text.
type JobAsk struct {
	ID        string
	Session   string
	Hook      bool // the session shows a window of its own for it and stands still
	Questions []AskQuestion
	Tool      string // for a permission
	Text      string // what the tool is about to do, in full
	Folder    string
	Answer    *AskAnswer // on its way to the session
}

// Pictures are all that the user is shown with the questions.
func (a *JobAsk) Pictures() (out []*File) {
	if a == nil {
		return nil
	}
	for i := range a.Questions {
		q := &a.Questions[i]
		for k := range q.Pictures {
			out = append(out, &q.Pictures[k])
		}
		for _, o := range q.Options {
			if o.Picture != nil {
				out = append(out, o.Picture)
			}
		}
	}
	return out
}

// AskAnswer is what the user says to a JobAsk: a text for each question, or yes or no.
type AskAnswer struct {
	Texts []string
	OK    bool
	Note  string // why not
	Edits bool   // yes to a plan, and to the edits of files that follow from it
}

// Hold is an agent that cannot go on. With After or Replies the text only
// explains; without them it is the reason itself.
type Hold struct {
	Text     string
	ForUser  bool      // Text is a question to the user
	Options  []Option  // answers to choose from
	Pictures []Picture // what the question is about
	After    []string  // jobs
	Replies  []string  // messages
}

// Picture comes from an agent with its content, not with a path: Kandoo reads
// with the rights of the user, and the agent may have fewer.
type Picture struct {
	Name   string
	Data   []byte
	Option int // the number of the answer it belongs to, 0 for the question
}

const (
	MaxPictures  = 8
	MaxPictureMB = 5
)

// takePictures keeps the pictures of a question and gives each its place.
func (c *Core) takePictures(h Hold) (q AskQuestion, taken []File, err error) {
	q = AskQuestion{Text: h.Text, Options: slices.Clone(h.Options)}
	for i := range q.Options {
		o := &q.Options[i]
		if o.Picture, o.Command = nil, strings.TrimSpace(o.Command); o.Command == "" {
			continue
		}
		if _, err := CommandNames(o.Command); err != nil {
			return q, nil, fmt.Errorf("command of %q: %w", o.Label, err)
		}
	}
	if len(h.Pictures) > 0 && !h.ForUser {
		return q, nil, fmt.Errorf("pictures go with a question to the user: %w", ErrInvalid)
	}
	if len(h.Pictures) > MaxPictures {
		return q, nil, fmt.Errorf("a question can have %d pictures: %w", MaxPictures, ErrInvalid)
	}
	for _, p := range h.Pictures {
		f, err := c.takePicture(p, len(q.Options))
		if err != nil {
			c.removeFiles(taken)
			return q, nil, fmt.Errorf("picture %s: %w", p.Name, err)
		}
		taken = append(taken, f)
		if p.Option == 0 {
			q.Pictures = append(q.Pictures, f)
		} else {
			q.Options[p.Option-1].Picture = &f
		}
	}
	return q, taken, nil
}

// Shows says whether a page can show the picture.
func (p Picture) Shows() bool {
	switch http.DetectContentType(p.Data) {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return IsSVG(p.Data)
}

func (c *Core) takePicture(p Picture, options int) (File, error) {
	name := filepath.Base(p.Name)
	if p.Option < 0 || p.Option > options || name == "." || name == ".." || name == string(filepath.Separator) {
		return File{}, ErrInvalid
	}
	if !p.Shows() {
		return File{}, fmt.Errorf("neither PNG, JPEG, GIF, WebP nor an SVG with its xmlns: %w", ErrInvalid)
	}
	return c.keepFile(File{ID: newID(), Name: name, Size: int64(len(p.Data))}, bytes.NewReader(p.Data), MaxPictureMB)
}

// IsSVG says whether the data is a drawing that a page can show. One with
// entities of its own is none, a few lines of them can fill the memory.
func IsSVG(data []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, err := d.Token()
		if err != nil {
			return false
		}
		switch t := t.(type) {
		case xml.Directive:
			if bytes.Contains(t, []byte("ENTITY")) {
				return false
			}
		case xml.StartElement:
			return t.Name.Local == "svg" && t.Name.Space == "http://www.w3.org/2000/svg"
		}
	}
}

func waitsJSON(j *Job) string {
	if len(j.Waits) == 0 {
		return "[]"
	}
	return toJSON(j.Waits)
}

func (j Job) blocked() bool {
	return slices.ContainsFunc(j.Waits, func(w Wait) bool { return w.Over == "" })
}

// GoesOn says that a session got the job back by itself because nothing is left
// that it waited for, not because the user started it.
func (j Job) GoesOn() bool {
	for _, l := range slices.Backward(j.Log) {
		if l.Kind == "free" || l.Kind == "ask" {
			return l.Kind == "free"
		}
	}
	return false
}

// goesOn is GoesOn for a job on its way to that session. No other may take it.
func (j Job) goesOn() bool { return j.Asked && j.GoesOn() }

// waitOver finds out how something a job waits for ended, "" for not yet.
func (c *Core) waitOver(ctx context.Context, q querier, w Wait) (string, error) {
	if w.Job != "" {
		j, err := c.anyJob(ctx, q, w.Job)
		switch {
		case errors.Is(err, ErrNotFound) || err == nil && j.State == JobDropped:
			return WaitLost, nil
		case err == nil && j.State == JobDone:
			return WaitOK, nil
		}
		return "", err
	}
	// A reply counts once it may go to the agent.
	var over string
	err := q.QueryRowContext(ctx, `SELECT CASE
			WHEN EXISTS (SELECT 1 FROM message a WHERE a.reply_to = m.id AND a.kind IN (?2, ?3) AND a.status IN (?4, ?5, ?6)) THEN ?7
			WHEN m.status = ?8 OR c.status <> 'open' OR EXISTS (SELECT 1 FROM message a WHERE a.reply_to = m.id AND a.kind IN (?2, ?3) AND a.status = ?8) THEN ?9
			ELSE '' END FROM message m JOIN channel c ON c.id = m.channel_id WHERE m.id = ?1`,
		w.Message, Answer, Result, Approved, Delivered, Done, WaitOK, Rejected, WaitLost).Scan(&over)
	if errors.Is(err, sql.ErrNoRows) {
		return WaitLost, nil
	}
	return over, err
}

func (c *Core) waitName(ctx context.Context, q querier, w Wait) (string, error) {
	if w.Job != "" {
		j, err := c.anyJob(ctx, q, w.Job)
		return strings.TrimSpace(fmt.Sprintf("%s #%d %s", j.Owner, j.Num, j.Title)), err
	}
	m, err := message(ctx, q, w.Message)
	return m.Title, err
}

// circle says whether waiting for w ends at the job itself.
func (c *Core) circle(ctx context.Context, q querier, id string, w Wait, seen map[string]bool) (bool, error) {
	next := w.Job
	if next == "" { // the work somebody else does for it is a job as well
		j, ok, err := c.anyJobOf(ctx, q, w.Message)
		if err != nil || !ok {
			return false, err
		}
		next = j.ID
	}
	if next == id || seen[next] {
		return next == id, nil
	}
	seen[next] = true
	j, err := c.anyJob(ctx, q, next)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			err = nil
		}
		return false, err
	}
	for _, w := range j.Waits {
		if w.Over != "" {
			continue
		}
		if yes, err := c.circle(ctx, q, id, w, seen); err != nil || yes {
			return yes, err
		}
	}
	return false, nil
}

// waitFor adds one more thing a job waits for.
func (c *Core) waitFor(ctx context.Context, q querier, j *Job, w Wait) error {
	if yes, err := c.circle(ctx, q, j.ID, w, map[string]bool{}); err != nil {
		return err
	} else if yes {
		return fmt.Errorf("the two would wait for each other: %w", ErrInvalid)
	}
	var err error
	if w.Over, err = c.waitOver(ctx, q, w); err != nil {
		return err
	}
	if w.Name, err = c.waitName(ctx, q, w); err != nil {
		return err
	}
	j.Waits = append(j.Waits, w)
	return nil
}

// setAfter lets a job wait for these jobs, and leaves the replies it waits for.
func (c *Core) setAfter(ctx context.Context, q querier, j *Job, after []string) error {
	old := j.Waits
	j.Waits = nil
	for _, w := range old {
		if w.Job == "" || slices.Contains(after, w.Job) {
			j.Waits = append(j.Waits, w)
		}
	}
	for _, id := range after {
		if id == "" || slices.ContainsFunc(j.Waits, func(w Wait) bool { return w.Job == id }) {
			continue
		}
		if _, err := c.anyJob(ctx, q, id); err != nil {
			return err
		}
		if err := c.waitFor(ctx, q, j, Wait{Job: id}); err != nil {
			return err
		}
	}
	return nil
}

// HoldJob lets a job wait. An agent has to say what for.
func (c *Core) HoldJob(ctx context.Context, id, who string, h Hold) (Job, error) {
	q, taken, err := c.takePictures(h)
	if err != nil {
		return Job{}, err
	}
	j, err := c.change(ctx, id, func(tx *sql.Tx, j *Job) error { return c.hold(ctx, tx, j, who, h, q) })
	if err != nil {
		c.removeFiles(taken)
	}
	return j, err
}

func (c *Core) hold(ctx context.Context, tx *sql.Tx, j *Job, who string, h Hold, q AskQuestion) error {
	if j.State != JobReady && j.State != JobDoing && j.State != JobWaiting {
		return ErrWrongStatus
	}
	named := len(h.After)+len(h.Replies) > 0
	if h.Text = strings.TrimSpace(h.Text); h.Text == "" && (h.ForUser || who != "" && !named) {
		return fmt.Errorf("say what it waits for: %w", ErrInvalid)
	}
	j.Waits, j.Ask, j.Reason, j.ForUser = nil, nil, h.Text, h.ForUser
	if err := c.setAfter(ctx, tx, j, h.After); err != nil {
		return err
	}
	for _, id := range h.Replies {
		m, err := message(ctx, tx, id)
		if err != nil {
			return err
		}
		if m.FromRole != j.RoleID || m.Kind != Question && m.Kind != Task {
			return fmt.Errorf("%q is no question or task that this role sent: %w", m.Title, ErrInvalid)
		}
		if err := c.waitFor(ctx, tx, j, Wait{Message: id}); err != nil {
			return err
		}
	}
	if named && !h.ForUser && !j.blocked() {
		return fmt.Errorf("all of that is over already: %w", ErrInvalid)
	}
	kind := "move"
	if h.ForUser {
		kind, j.Reason = "question", ""
		j.Ask = &JobAsk{ID: newID(), Session: j.Session, Questions: []AskQuestion{q}}
	} else if h.Text == "" && !named {
		j.Reason = ReasonHeld
	}
	if who == "" && j.State == JobDoing { // a person who stops the agent does not want it to take the next one
		if _, err := tx.ExecContext(ctx, `UPDATE role SET nonstop = 0 WHERE id = ?`, j.RoleID); err != nil {
			return err
		}
	}
	return c.turnBoth(ctx, tx, j, JobWaiting, who, kind, h.Text)
}

// heard looks for jobs that waited for a message, or for the reply it is.
func (c *Core) heard(ctx context.Context, tx *sql.Tx, m Message) error {
	if m.Status == Rejected {
		if err := c.waitsOver(ctx, tx, m.ID); err != nil {
			return err
		}
	}
	if (m.Kind == Answer || m.Kind == Result) && (m.Status == Approved || m.Status == Rejected) {
		return c.waitsOver(ctx, tx, m.ReplyTo)
	}
	return nil
}

// waitsOver looks again at every job that waits for a job or a message, or at
// all of them for "".
func (c *Core) waitsOver(ctx context.Context, tx *sql.Tx, id string) error {
	all, err := jobs(ctx, tx, `WHERE j.state = ?1 AND j.device_id = '' AND EXISTS (SELECT 1 FROM json_each(j.waits) w
			WHERE w.value ->> 'Over' = '' AND ?2 IN ('', w.value ->> 'Job', w.value ->> 'Message'))`, JobWaiting, id)
	if err != nil {
		return err
	}
	for _, j := range all {
		lost := false
		for i, w := range j.Waits {
			if w.Over != "" {
				continue
			}
			over, err := c.waitOver(ctx, tx, w)
			if err != nil {
				return err
			}
			if j.Waits[i].Over = over; over == WaitLost {
				if err := c.lose(ctx, tx, &j, w); err != nil {
					return err
				}
				lost = true
			}
		}
		if err := saveJob(ctx, tx, j); err != nil {
			return err
		}
		if !lost {
			if err := c.goOn(ctx, tx, &j); err != nil {
				return err
			}
		}
	}
	return nil
}

// lose tells the session on a job that something it waits for will not come.
// Without a session the user decides.
func (c *Core) lose(ctx context.Context, tx *sql.Tx, j *Job, w Wait) error {
	open, err := sessionOpen(ctx, tx, j.Session)
	if err != nil {
		return err
	}
	if !open {
		j.askWhetherToGoOn()
	}
	return c.logJob(ctx, tx, *j, ByKandoo, "lost", w.Name, open)
}

func (j *Job) askWhetherToGoOn() {
	if j.Ask == nil && j.Reason != ReasonHeld && j.Reason != ReasonRounds {
		j.Reason, j.ForUser = ReasonLost, true
	}
}

// goOn frees a job when nothing is left that it waits for. The session that
// worked on it goes on with it, if it is still open and has no other job.
func (c *Core) goOn(ctx context.Context, tx *sql.Tx, j *Job) error {
	words := j.Reason != "" && len(j.Waits) == 0
	if j.State != JobWaiting || j.ForUser || words || j.Reason == ReasonHeld ||
		slices.ContainsFunc(j.Waits, func(w Wait) bool { return w.Over != WaitOK }) {
		return nil
	}
	var names []string
	for _, w := range j.Waits {
		names = append(names, w.Name)
	}
	open, err := sessionOpen(ctx, tx, j.Session)
	if err != nil {
		return err
	}
	other, err := workOf(ctx, tx, j.Session, j.ID)
	if err != nil {
		return err
	}
	if err := c.turn(ctx, tx, j, JobReady, ByKandoo, "free", strings.Join(names, "\n")); err != nil || !open || other != nil {
		return err
	}
	j.Asked = true
	return saveJob(ctx, tx, *j)
}

// leaveJobs is for the jobs of a session that closed.
func (c *Core) leaveJobs(ctx context.Context, tx *sql.Tx, session string) error {
	all, err := jobs(ctx, tx, `WHERE j.session = ? AND j.device_id = '' AND j.state IN (?, ?, ?)`, session, JobReady, JobDoing, JobWaiting)
	if err != nil {
		return err
	}
	for _, j := range all {
		switch {
		case j.State == JobDoing:
			err = c.logJob(ctx, tx, j, ByKandoo, "left", "", false)
		case j.Ask != nil && j.Ask.Hook: // its window is gone
			err = c.turn(ctx, tx, &j, JobDoing, ByKandoo, "left", "")
		case j.goesOn():
			j.Asked = false
			err = saveJob(ctx, tx, j)
		case j.State == JobWaiting && slices.ContainsFunc(j.Waits, func(w Wait) bool { return w.Over == WaitLost }):
			j.askWhetherToGoOn()
			err = saveJob(ctx, tx, j)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

/* ---------- questions of a session ---------- */

// PutAsk shows on the board what a session asks in a window of its own: on the
// job it works on, or without one as a card for itself. It returns ErrNotFound
// for an unknown session, and ErrWrongStatus while the board shows another
// question of it. The pictures belong to its first question.
func (c *Core) PutAsk(ctx context.Context, a JobAsk, shown ...Picture) (jobID, askID string, failed error) {
	a.ID, a.Hook, a.Answer = newID(), true, nil
	if len(a.Questions) > 0 && len(shown) > 0 {
		q, taken, err := c.takePictures(Hold{ForUser: true, Pictures: shown})
		if err != nil {
			return "", "", err
		}
		defer func() {
			if failed != nil {
				c.removeFiles(taken)
			}
		}()
		a.Questions = slices.Clone(a.Questions)
		a.Questions[0].Pictures = q.Pictures
	}
	err := c.inTx(ctx, func(tx *sql.Tx) error {
		all, err := jobs(ctx, tx, `WHERE j.session = ? AND j.device_id = '' AND (j.state = ? OR j.state = ? AND j.ask ->> 'Hook')`, a.Session, JobDoing, JobWaiting)
		j, err := one(all, err, "task of this session")
		if err != nil {
			return err
		}
		if j.Ask != nil {
			return ErrWrongStatus
		}
		jobID, j.Ask, j.ForUser = j.ID, &a, true
		// The command stays out of the history, it can hold a secret.
		kind, text := "command", ""
		if a.Tool == PlanTool {
			kind = "plan"
		}
		if len(a.Questions) > 0 {
			kind = "question"
			for _, q := range a.Questions {
				text += "\n" + q.Text
			}
		}
		return c.turn(ctx, tx, &j, JobWaiting, j.RoleID, kind, strings.TrimSpace(text))
	})
	if errors.Is(err, ErrNotFound) {
		if err = c.addLoose(ctx, a); err == nil {
			jobID = a.ID
			c.changed()
		}
	}
	return jobID, a.ID, err
}

// EndAsk takes a question of PutAsk off the board, answered or not.
func (c *Core) EndAsk(ctx context.Context, jobID, askID string) error {
	if c.endLoose(jobID) {
		return nil
	}
	_, err := c.change(ctx, jobID, func(tx *sql.Tx, j *Job) error {
		if j.Ask == nil || j.Ask.ID != askID {
			return nil
		}
		if j.State == JobWaiting {
			return c.turn(ctx, tx, j, JobDoing, ByKandoo, "move", "")
		}
		j.Ask = nil
		return saveJob(ctx, tx, *j)
	})
	return err
}

// EndAsks is EndAsk for every one that a Kandoo before this one left behind.
func (c *Core) EndAsks(ctx context.Context) error {
	all, err := jobs(ctx, c.db, `WHERE j.device_id = '' AND j.ask ->> 'Hook'`)
	for _, j := range all {
		err = errors.Join(err, c.EndAsk(ctx, j.ID, j.Ask.ID))
	}
	return err
}

// AnswerJob is the user's answer to what a job asks.
func (c *Core) AnswerJob(ctx context.Context, id, askID string, a AskAnswer) (Job, error) {
	if j, ok, err := c.answerLoose(id, askID, a); ok {
		return j, err
	}
	return c.change(ctx, id, func(tx *sql.Tx, j *Job) error {
		if j.State != JobWaiting || j.Ask == nil || j.Ask.ID != askID {
			return ErrWrongStatus
		}
		ask := *j.Ask
		kind, text, err := ask.take(&a)
		if err != nil {
			return err
		}
		if ask.Hook {
			if err := c.turn(ctx, tx, j, JobDoing, "", kind, text); err != nil {
				return err
			}
			ask.Answer = &a
			j.Ask = &ask
			return saveJob(ctx, tx, *j)
		}
		j.Ask, j.Reason, j.ForUser = nil, "", false
		// Whatever will not come is part of what the user has just answered.
		j.Waits = slices.DeleteFunc(j.Waits, func(w Wait) bool { return w.Over == WaitLost })
		if err := saveJob(ctx, tx, *j); err != nil {
			return err
		}
		if err := c.logJob(ctx, tx, *j, "", kind, text, false); err != nil {
			return err
		}
		return c.goOn(ctx, tx, j)
	})
}
