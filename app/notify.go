package app

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
)

// Note is one notification of the system.
type Note struct {
	ID       string
	Title    string
	Subtitle string
	Body     string
	Decide   bool   // with a button for yes and one for no; ID is the message
	Yes, No  string // what stands on the two buttons
	Page     string // where a click leads, the list of messages when it is empty
	Phone    bool   // it waits for the user, who can answer it on a phone
}

// notifier finds out what is new since it looked the last time.
// checkedWithin is how long a result may wait for the agent that asked for it.
const checkedWithin = 24 * time.Hour

type notifier struct {
	app    *App
	ready  bool // the first look is no news
	status map[string]core.Status
	jobs   map[string]core.JobState
	stuck  map[string]string // what each job asked last
	event  string            // the newest one that was told
	asks   map[string]bool
	shown  map[string]bool
	unread map[string]int // chat messages by person, as far as they were told
	rang   string         // the call that was told
	deaf   Note           // that nobody hears the user in a call
	missed string         // the person whose missed call the phones were told of
}

type news struct {
	settings map[string]string
	names    names
	projects map[string]core.Project
	spaces   map[string]core.Workspace
	messages []core.Message
	jobs     []core.Job
	events   []core.Event // newest first
	held     map[string]bool
	chats    []core.ChatRoom
	shares   []core.Share
	invites  []core.Invite
	skills   map[string]bool // the roles whose newer skill waits for a yes
	reading  string          // the person whose chat is in front of the user
	call     *CallView
	over     CallOver
	late     []agent.Run
	screens  []agent.Screen
}

func (n *notifier) step(ctx context.Context) error {
	c := n.app.core
	l := loader{ctx: ctx}
	roles, channels, peers := load(&l, c.Roles), load(&l, c.Channels), load(&l, c.Peers)
	in := news{settings: load(&l, c.Settings), messages: load(&l, c.Messages), jobs: load(&l, c.Jobs), projects: map[string]core.Project{}, spaces: map[string]core.Workspace{}, held: map[string]bool{}, skills: map[string]bool{}}
	in.events = load(&l, func(ctx context.Context) ([]core.Event, error) { return c.Events(ctx, 200) })
	for _, p := range load(&l, c.Projects) {
		in.projects[p.ID] = p
	}
	for _, w := range load(&l, c.Workspaces) {
		in.spaces[w.ID] = w
	}
	for scope := range load(&l, c.Snoozes) {
		in.held[scope] = true
	}
	in.jobs, in.late = append(in.jobs, load(&l, c.Asks)...), n.app.server.Late()
	in.screens = load(&l, n.app.server.Screens)
	in.chats, in.shares, in.invites = load(&l, c.ChatRooms), load(&l, c.Shares), load(&l, c.Invites)
	if l.err != nil {
		return l.err
	}
	for _, r := range roles {
		if !r.Removed && r.DeviceID == "" {
			_, _, changed, err := n.app.agents.SkillChange(r)
			in.skills[r.ID] = err == nil && changed
		}
	}
	n.app.mu.Lock()
	in.reading, in.call, in.over = n.app.reading, n.app.calling.view(), n.app.callOver
	n.app.mu.Unlock()
	in.names = namesOf(n.app.lang(in.settings), roles, channels, peers)
	n.record(ctx, in)
	rang := n.rang
	notes, gone, waiting, trouble := n.look(in)
	for _, id := range gone {
		n.app.Shell.Withdraw(id)
	}
	if n.rang != rang && rang != "" {
		if err := n.app.phones.called(ctx, in.over.ID == rang && in.over.Missed); err != nil {
			return err
		}
	}
	if n.rang != rang && n.rang != "" {
		if err := n.app.phones.calling(ctx, n.rang, PushWord{Who: in.caller(), Video: in.call.Video}); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(notes, func(n Note) bool { return n.Phone }) {
		if err := n.app.phones.ring(ctx, pushKept); err != nil {
			return err
		}
	}
	for _, note := range notes {
		if n.app.test {
			note.Title = in.names.say("آزمایشی · %s", "Test · %s", note.Title)
		}
		n.app.Shell.Notify(note)
	}
	if in.settings["badge"] == "0" {
		waiting = 0
	}
	n.app.Shell.Badge(waiting, trouble)
	return nil
}

// record leaves in the log how far each message came, never what is in it.
func (n *notifier) record(ctx context.Context, in news) {
	if !n.ready {
		return
	}
	for _, m := range in.messages {
		if n.status[m.ID] != m.Status {
			n.app.Log.InfoContext(ctx, "message", "id", m.ID, "kind", m.Kind, "status", m.Status, "to_role", m.ToRole)
		}
	}
	for _, j := range in.jobs {
		if n.jobs[j.ID] != j.State {
			n.app.Log.InfoContext(ctx, "task", "id", j.ID, "state", j.State, "role", j.RoleID)
		}
	}
	for _, e := range in.events {
		if e.ID == n.event {
			break
		}
		n.app.Log.InfoContext(ctx, "event", "code", e.Code, "role", e.RoleID)
	}
}

func (in news) caller() string { return strings.TrimSpace(in.names.peers[in.call.PeerID].Name) }

func on(settings map[string]string, key string) bool { return settings[key] != "0" }

// look compares and remembers. It has no other effect, so that it can be tested.
func (n *notifier) look(in news) (notes []Note, gone []string, waiting int, trouble bool) {
	first := !n.ready
	if first {
		n.ready, n.shown = true, map[string]bool{}
	}
	words, aside := in.names, asideOf(in.settings)
	ring, quiet := n.lookCall(in)
	lost, back := n.lookVoice(in)
	notes, gone = n.lookChats(in, first)
	notes, gone = slices.Concat(notes, ring, lost), slices.Concat(gone, quiet, back)
	// place says whether a side wants to be told, and whether it is held back.
	place := func(channelID, roleID string) (notify, held bool) {
		r := words.roles[roleID]
		p := in.projects[r.ProjectID]
		notify = true
		for _, s := range words.channels[channelID].Sides {
			if s.RoleID == roleID {
				notify = s.Notify
			}
		}
		if w, ok := in.spaces[p.WorkspaceID]; ok && !w.Notify {
			notify = false
		}
		return notify, in.held[core.SnoozeAll] || in.held[core.SnoozeProject(p.ID)] || in.held[core.SnoozeChannel(channelID)]
	}

	onBoard := map[string]bool{}
	jobs, stuckOn := make(map[string]core.JobState, len(in.jobs)), map[string]string{}
	for _, j := range in.jobs {
		onBoard[j.MessageID], jobs[j.ID] = true, j.State
		// What waits for a yes is counted with its message.
		stuck := (j.State == core.JobWaiting || j.State == core.JobReview) && j.ForUser && j.PeerID == ""
		notify, held := place("", j.RoleID)
		if j.PeerID != "" {
			held = in.held[core.SnoozeAll] || in.held[core.SnoozeProject(j.ProjectID)]
		}
		if stuck && !held {
			waiting++
		}
		what := string(j.State) + j.Reason // a role that passes it leaves it in review, for the user
		if j.Ask != nil {
			what = j.Ask.ID
		}
		if stuck {
			stuckOn[j.ID] = what
		} else if _, was := n.stuck[j.ID]; was {
			gone = append(gone, "job:"+j.ID)
		}
		before, known := n.jobs[j.ID]
		same := before == j.State && n.stuck[j.ID] == stuckOn[j.ID] || j.PeerID != "" && !known // a board that arrives is full of old tasks
		// The user hears of the end of their own tasks, and of those an agent made that they started. Agents tell each other.
		own := j.Manual || j.PeerID == "" && j.FromRole == j.RoleID && slices.ContainsFunc(j.Log, func(e core.JobEntry) bool { return e.Kind == "ask" && e.Who == "" })
		ended := j.State == core.JobDone && own && j.AskedBy == "" && len(j.Log) > 0 && j.Log[len(j.Log)-1].Who != "" && (j.PeerID != "" || words.roles[j.RoleID].DoneMessage)
		ended = ended || j.Ended != ""
		if ended && j.Ended == "" && aside[j.ProjectID] {
			continue // nobody waits for the user
		}
		if first || held || !notify || j.DeviceID != "" || same || !stuck && !ended || !on(in.settings, "notify_mac") {
			continue
		}
		title := words.say("کار %d منتظر توست", "Task %d waits for you", j.Num)
		if j.State == core.JobReview {
			title = words.say("کار %d تمام شد و منتظر تأیید توست", "Task %d is finished and waits for your check", j.Num)
		}
		if j.Loose {
			title = words.say("یک ایجنت از تو می‌پرسد", "An agent asks you")
			if j.Ask.Tool != "" {
				title = words.say("یک ایجنت اجازه می‌خواهد", "An agent wants permission")
			}
			if j.Ask.Tool == core.PlanTool {
				title = words.say("طرح یک ایجنت آماده است", "The plan of an agent is ready")
			}
		}
		if ended {
			title = words.say("کار %d انجام شد", "Task %d is done", j.Num)
			if j.PeerID != "" {
				title = words.say("%s کارت را انجام داد", "%s did your task", j.Owner)
			}
		}
		subtitle, body := cmp.Or(words.role(j.RoleID), j.Names[j.RoleID]), j.Title
		switch j.Ended {
		case core.EndRefused:
			title = words.say("%s کارت را قبول نکرد", "%s did not accept your task", j.Owner)
		case core.EndDropped:
			title = words.say("%s کارت را لغو کرد", "%s cancelled your task", j.Owner)
		case core.EndClosed:
			title = words.say("کارت با بسته شدن کانال تمام شد", "Your task ended with its channel")
		}
		if j.Ended != "" && j.Reason != "" {
			subtitle, body = j.Title, j.Reason
		}
		if stuck && j.Ask != nil {
			switch {
			case len(j.Ask.Questions) > 0:
				body = j.Ask.Questions[0].Text
			case j.Ask.Tool == core.PlanTool:
				body = words.say("طرحش آماده است. در کندو بخوان و تأیید کن.", "Its plan is ready. Read it in Kandoo and approve it.")
			default:
				body = words.say("می‌خواهد %s را اجرا کند. در کندو ببین و جواب بده.", "It wants to run %s. See it in Kandoo and answer.", j.Ask.Tool)
			}
		}
		notes = append(notes, Note{ID: "job:" + j.ID, Title: title, Subtitle: subtitle, Body: body, Page: "job:" + j.ID, Phone: stuck})
	}
	for id := range n.stuck {
		if _, there := jobs[id]; !there { // the question of a session without a task, answered
			gone = append(gone, "job:"+id)
		}
	}
	n.jobs, n.stuck = jobs, stuckOn

	// What a colleague wants on this board waits for a yes, like a message.
	asked := map[string]bool{}
	for _, j := range in.jobs {
		if j.PeerID != "" {
			continue
		}
		notify, held := place("", j.RoleID)
		ask := func(id, title, body string) {
			asked[id] = true
			if held {
				return
			}
			waiting++
			if !first && !n.shown[id] && notify && j.DeviceID == "" && on(in.settings, "notify_mac") {
				notes = append(notes, Note{ID: id, Title: title, Subtitle: words.role(j.RoleID), Body: body, Page: "job:" + j.ID, Phone: true})
			}
			n.shown[id] = true
		}
		who := cmp.Or(words.peers[j.AskedBy].Name, "?")
		if j.State == core.JobInbox && j.MessageID == "" {
			ask("new:"+j.ID, words.say("%s یک کار تازه می‌خواهد", "%s wants something done", who), j.Title)
		}
		for _, w := range j.Wishes {
			if w.Here {
				continue
			}
			title, body := words.say("یادداشت همکار روی کار %d", "A colleague left a note on task %d", j.Num), w.Text
			switch w.Kind {
			case core.WishEdit:
				title, body = words.say("همکار متن کار %d را عوض کرده", "A colleague changed the text of task %d", j.Num), j.Title
			case core.WishReview:
				title = words.say("کار %d از بررسی برگشته", "Task %d came back from its check", j.Num)
			}
			ask("wish:"+w.ID, title, body)
		}
	}
	// The agent that asked was reminded long ago. After a day its user hears of it.
	for _, j := range in.jobs {
		id := "check:" + j.ID
		checked := slices.ContainsFunc(j.Wishes, func(w core.Wish) bool { return w.Here && w.Kind == core.WishReview && w.Status != core.WishRefused })
		if j.State != core.JobReview || j.ForUser || j.AskedBy != "" || j.DeviceID != "" || words.roles[j.FromRole].ID == "" || checked || time.Since(j.Since) < checkedWithin {
			continue
		}
		asked[id] = true
		if notify, held := place("", j.FromRole); !held {
			if !first && !n.shown[id] && notify && !aside[j.ProjectID] && on(in.settings, "notify_mac") {
				notes = append(notes, Note{ID: id, Title: words.say("نتیجهٔ یک کار یک روز است بررسی نشده", "A result has waited a day for its check"), Subtitle: words.role(j.FromRole), Body: j.Title, Page: "job:" + j.ID})
			}
			n.shown[id] = true
		}
	}
	// The user pressed a button on the phone and waits for what comes of it, so no snooze holds this back.
	for _, r := range in.late {
		id := "late:" + r.ID
		asked[id] = true
		if !n.shown[id] && on(in.settings, "notify_mac") {
			notes = append(notes, Note{ID: id, Title: words.say("Claude روی مک منتظر جواب توست", "Claude waits for your answer on the Mac"), Subtitle: words.role(r.RoleID),
				Body: words.say("سشنی که از گوشی باز کردی شروع نشد. پنجرهٔ Terminal را ببین.", "The session you opened from the phone did not start. Look at the Terminal window."), Page: "role:" + r.RoleID, Phone: true})
		}
		n.shown[id] = true
	}
	// A session that Kandoo opened stands at a question of its own in the terminal.
	for _, x := range in.screens {
		id := "screen:" + x.ID
		asked[id] = true
		notify, held := place("", x.RoleID)
		if held {
			continue
		}
		waiting++
		if !first && !n.shown[id] && !x.Next && notify && on(in.settings, "notify_mac") {
			notes = append(notes, Note{ID: id, Title: words.say("سشن در ترمینال منتظر جواب توست", "A session waits for your answer in the terminal"), Subtitle: words.role(x.RoleID),
				Body: words.say("در کندو ببین چه می‌پرسد و همان‌جا جواب بده.", "See in Kandoo what it asks, and answer there."), Page: id, Phone: true})
		}
		n.shown[id] = true
	}
	for id := range n.shown {
		if (strings.HasPrefix(id, "new:") || strings.HasPrefix(id, "wish:") || strings.HasPrefix(id, "check:") || strings.HasPrefix(id, "late:") || strings.HasPrefix(id, "screen:")) && !asked[id] {
			delete(n.shown, id)
			gone = append(gone, id)
		}
	}

	status := make(map[string]core.Status, len(in.messages))
	for _, m := range in.messages {
		status[m.ID] = m.Status
		trouble = trouble || m.Error != "" && m.Status != core.Rejected
		before, known := n.status[m.ID]
		if title, me := words.personal(m, known, before); title != "" && !first && !(m.Kind == core.Result && onBoard[m.ReplyTo]) && on(in.settings, "notify_mac") { // the card tells it
			if _, held := place(m.ChannelID, me); !held {
				notes = append(notes, Note{ID: "line:" + m.ID, Title: title, Body: m.Title, Phone: true})
			}
		}
		mine := m.ToRole
		if m.Status == core.Held {
			mine = m.FromRole
		}
		if _, here := words.roles[mine]; !here {
			continue
		}
		notify, held := place(m.ChannelID, mine)
		switch asks := m.Status == core.Waiting || m.Status == core.Held; {
		case asks:
			if !held {
				waiting++
			}
			// After a snooze the ones that came meanwhile are told too.
			if first || n.shown[m.ID] || held || !notify || !on(in.settings, "notify_mac") {
				n.shown[m.ID] = n.shown[m.ID] || first && !held
				continue
			}
			n.shown[m.ID] = true
			note := Note{ID: m.ID, Title: words.sender(m), Subtitle: words.role(m.ToRole), Body: m.Title, Decide: true, Phone: true,
				Yes: words.say("تأیید", "Approve"), No: words.say("رد", "Reject")}
			if m.Status == core.Held {
				note.Title = words.say("%s می‌خواهد بفرستد", "%s wants to send", words.role(m.FromRole))
				note.Subtitle = words.say("به %s", "To %s", words.channel(m.ChannelID))
			}
			notes = append(notes, note)
		case n.shown[m.ID]:
			delete(n.shown, m.ID)
			gone = append(gone, m.ID)
		}
		if !first && known && !words.roles[m.ToRole].Person && !words.roles[m.FromRole].Person && !onBoard[m.ID] && before != core.Done && m.Status == core.Done && words.roles[m.ToRole].DoneMessage && words.roles[m.ToRole].DeviceID == "" && !held && !aside[words.roles[m.ToRole].ProjectID] {
			notes = append(notes, Note{ID: "done:" + m.ID, Title: words.say("درخواست %s انجام شد", "The request of %s is done", words.sender(m)), Subtitle: words.role(m.ToRole), Body: m.Title})
		}
	}
	n.status = status

	// wait counts what else the page of what waits shows, like asks in views.js.
	wait := func(channelID, roleID string) {
		if _, held := place(channelID, roleID); !held {
			waiting++
		}
	}
	for _, s := range in.shares {
		if s.Board == core.BoardUnasked && s.TheirBoard != core.BoardUnasked {
			waiting++
		}
		for _, a := range s.Asks {
			_, there := s.Other(a)
			if a.Status == core.Asked && !a.Here && there {
				wait("", a.RoleID)
			}
		}
	}
	for _, v := range in.invites {
		if !v.Here && v.Status == core.Asked {
			waiting++
		}
	}
	asks := map[string]bool{}
	ask := func(key string, r core.Role, title string) {
		asks[key] = true
		if !first && !n.asks[key] && !in.held[core.SnoozeAll] && on(in.settings, "notify_channels") {
			notes = append(notes, Note{ID: key, Title: title, Body: r.Name})
		}
	}
	stale := false // however many roles have an old skill, it is one thing that waits
	for _, r := range words.roles {
		if r.Removed || r.DeviceID != "" {
			continue
		}
		trouble = trouble || r.InstallError != ""
		if in.skills[r.ID] {
			_, held := place("", r.ID)
			stale = stale || !held
		}
		if r.CardNew != "" {
			wait("", r.ID)
			ask("card:"+r.ID+":"+r.CardNew, r, words.say("ایجنت می‌خواهد کارت نقش را عوض کند", "The agent wants to change the role card"))
		}
	}
	if stale {
		waiting++
	}
	for _, c := range words.channels {
		if !c.Open || c.DeviceID != "" {
			continue
		}
		trouble = trouble || c.Error != ""
		if c.AccessNew != "" && len(c.Sides) > 0 {
			wait(c.ID, c.Sides[0].RoleID)
		}
		if c.CapAskedMB != 0 && !c.CapAskedHere && len(c.Sides) > 0 {
			wait(c.ID, c.Sides[0].RoleID)
			ask("cap:"+c.ID, words.roles[c.Sides[0].RoleID], words.say("%s سقف فایل %d مگابایت می‌خواهد", "%s asks for a file cap of %d MB", words.channel(c.ID), c.CapAskedMB))
		}
	}
	n.asks = asks

	for _, e := range in.events {
		if e.ID == n.event || first {
			break
		}
		r := words.roles[e.RoleID]
		if in.held[core.SnoozeAll] || r.ProjectID != "" && (in.held[core.SnoozeProject(r.ProjectID)] || aside[r.ProjectID]) {
			continue
		}
		tell := on(in.settings, "notify_"+string(e.Topic))
		if e.Topic == core.AgentTopic {
			tell = in.settings["notify_agents"] == "1" // each start of an agent would be too much for most
		}
		if e.Code == "session.done" {
			tell = r.DoneDirect
		}
		if tell {
			notes = append(notes, Note{ID: e.ID, Title: words.say("کندو", "Kandoo"), Body: words.sentence(e)})
		}
	}
	if len(in.events) > 0 {
		n.event = in.events[0].ID
	} else {
		n.event = ""
	}
	return notes, gone, waiting, trouble
}
