## Getting started
### what | all ws | What does Kandoo do?
> open|newproj | New project
Kandoo gives every project folder a mailbox, so your agents (Claude Code and Codex) can write to each other and to the agents of a colleague. There is no server in between: two Kandoos talk directly and encrypted, over Tailscale.
You need three things to start: a project, at least one role in it, and a channel between two roles.
When Kandoo opens, it fetches new messages and tasks while the logo plays. If that takes longer, “Syncing…” stands below the logo, for four seconds at most. A click or any key skips it.
### words | ws project role | What are a workspace, a project, a role and a channel?
- Role: a folder on your Mac that an agent works in. Every role has its own mailbox.
- Project: roles that belong to the same work, such as a backend and a frontend.
- Workspace: related projects side by side. It is optional.
- Channel: the two-way line for messages between two roles. Without a channel no message goes anywhere.
### tailscale | prefs | Why do I have to sign in to Tailscale?
> prefs|conn|ts | Tailscale settings
Kandoo has no server. Tailscale opens the way between your Kandoo and that of your colleague. You do not have to install the Tailscale app, you only need an account. Your colleague sees the Kandoo device only, none of your other devices.
1. In Settings, open the “Connections” tab, then “Tailscale”.
2. Press “Sign in” and sign in to your account in the browser.
Without it, channels between your own roles on this Mac still work.
### limits | all | What can Kandoo not do yet?
- Kandoo runs on a Mac. A phone reaches it through that Mac. There is no version for Windows or Linux.
- Chats and calls are between two people, not for groups. Calls are not recorded.
- A chat message cannot be edited once it is sent.
- Tasks have no due date, labels or subtasks.
- An attachment of a task can have up to 100 MB, and a task up to 20 of them.
- On a shared board, changes and attachments arrive once both Macs are on at the same time.

## Projects and roles
### project | all ws | How do I make a project?
> open|newproj | New project
1. In the menu at the side, press “+” next to “No workspace” and write the name of the project.
2. If you want a workspace for it, type its name and choose it. You can also drag a project onto a workspace in the menu later.
3. The settings of the project open. Add your folders under the “Roles” tab.
### sidebar | all project role ws | How do I open and close what is in the sidebar?
- Press a project to open its page and its roles. The arrow next to it, or a second press on the same project, closes and opens the roles. The arrow does not change the page.
- As many projects and workspaces as you open stay open, also after Kandoo was closed.
- A project with only one role is one row, and one click opens the page of that role. For the page of the project itself, press the name of the project under the name of the role.
- Under a project are 5 roles. Those that wait for you come first, then those that had a task last. The last row opens the others.
### windows | project role all | How do the windows beside each other work in a project or role?
Beside the list of messages of a project or role, everything opens in a window of its own, and several stand side by side.
1. Press a message and it opens in place of the one before. With the icon of two columns on it, or with a right click and “Open beside the others”, it opens beside them.
2. The gear above the list opens the settings in a window. A role has “Profile” next to it, and a project “Open a window”, with the board of tasks in it.
3. “Close” at the top of a window closes only that one.
4. “Move to a window of its own” next to “Close” opens it in a separate window of the Mac. From anywhere in Kandoo, a right click on a message, task, project or role has “Open in a window of the Mac” too. A project or role opens there as a whole page. “Back into Kandoo” puts it back.
When they do not all fit, scroll sideways. Come back to a project or role later and its windows are still open.
### rightclick | all pending tasks chats project role | What can I do with a right click?
Right-click a message, project, role, workspace, task, channel, colleague or chat message to see what you can do with it. On an empty place you get the menu of that page.
- Messages, projects, roles and tasks have “Open in a window of the Mac”.
- The rest are the buttons of the thing itself, such as “New message”, “Edit” and “Copy the text”.
- “Approve” and “Reject” of a message are not in the menu, so that nothing is approved unread.
- Where you write, and on text you have selected, the menu of the Mac comes, with copy and paste.
The up and down keys and Enter work too, and Esc closes it.
### role | role project | How do I add a role?
1. Open the project from the menu, press the gear above it and go to the “Roles” tab.
2. Press “Add a role” and choose its agent: Claude Code or Codex.
3. Tick the folders. If a folder is not on the list, add it by hand there.
4. If the agent was already open in that folder, close it once and open it again, so that it knows Kandoo.
### card | role | What is a role card?
The role card is a short introduction of a role: what it does and what it can be asked. Other agents read it before they write.
1. Open the role from the menu, under its project.
2. Open “Profile” above the list. Under “Role card”, press “Let Claude write it” if there is no card yet and the role has Claude Code. You can always write it yourself with “Edit”.
3. When the agent changes the card, it waits there for your “Approve”, unless you let it change the card without asking. The switch is below that “Approve” and in the settings of the role too, and counts from the next change on.
When a card changes, every role that has a channel with it is told.
### session | role | Which session of the agent gets a message?
A reply always goes to the session that asked. A new message goes to the default session, and when none is open to the one that was active last.
1. Open the role, press the gear above it and go to “Open sessions”.
2. Press “Make default” beside the session you want.
When no session is open, the message stays in the mailbox. Turn on “Open a session when none is open” and Kandoo opens one by itself.
### look | ws project role | How do I change a name or an avatar?
1. Open the page of the workspace, project or role.
2. Press the avatar beside its name and choose one. The avatars of roles can also be pressed in the settings of the project, “Roles” tab. For a picture of your own you need a storage space.
3. The name of a project or workspace changes in its own settings (the gear at the top of the page), the name of a role in its settings, under “Folder and agent”.
You can also tell the agent of a role to change the name or avatar of that role, or to make a PNG or JPEG file from its own folder the picture of that role or its project.
When a role or project has no picture, its agent sees to it by itself: it looks for the logo in the folder and sets it. If there is none, it designs one, shows it to you and sets it only after your yes. If you want no picture, tell the agent, or choose the first letter as the avatar, and it is not brought up again.
An agent that is not open does not hear of it. For those, press “Ask the agents” above the task board: every role without a logo gets a task in “Ready”, 10 roles at most each time, and you start it when you like.
### remove | ws project role | How do I remove a project, a role or a workspace?
- Role: open it, press the gear above it, and “Remove” at the bottom of its settings.
- Project: the gear above the project, “Settings” tab, at the bottom. Its roles and channels go too.
- Workspace: the gear above it, at the bottom. Its projects stay.
Your folders and code stay as they are. Only Kandoo leaves them.

## Channels and colleagues
### channel | chan project role | How do I connect two roles?
> wiz | New channel
1. Press “New channel” and choose your own role. In the settings of a project, “Channels” tab, “Channel with somebody else” below the list is the same.
2. Choose the role at the other end. The roles of the same project come first, the rest are under “Other projects”.
3. Press “Connect”. When both roles are yours, the channel opens at once. When the other one belongs to a colleague, they have to accept.
On the map of a project you can also drag one role onto the other. On the map of a workspace this links two projects, so that you can then open channels between their roles.
### map | ws project | How do I arrange the cards of a map myself?
1. Open the map of a workspace, or the “Channels” tab in the settings of a project.
2. Drag a card with the mouse and drop it on a free place. It stays there, and the lines follow.
Dropped onto another card, the two are connected and the card goes back to its place. It need not cover it fully: let go once you see “Connect them”. Until you drop it, Esc takes it back.
With the keyboard: reach the card with Tab and move it with ⌥ and the arrow keys.
The map of a project shows only your own roles and those connected to them.
“Arrange by itself” above the map brings everything back to the first order. The arrangement is on this Mac only, your colleague does not see it.
### invite | chan project role | How do I open a channel with somebody who is not on the list?
> wiz | New channel
1. Press “New channel” and choose your own role.
2. At the end of the list, choose the row for somebody who is not on it.
3. Press “Make the link”. The first time it needs a Tailscale token, and Kandoo shows where to make one.
4. Send the link to your colleague. They press “I have an invite link” in their own Kandoo and choose their role.
The link works once and for 10 minutes. Both Kandoos have to be open until it is accepted.
### token | prefs chan | Where do I get the Tailscale token?
> prefs|conn|ts | Tailscale settings
It is only needed to make an invite link and to remove a device. Whoever accepts an invite needs no token.
1. On the website of Tailscale, open the settings for keys and make one under Access tokens.
2. In Settings, “Connections” tab, “Tailscale”, put it under “Token for invites”.
A token works for 90 days at most and stays in the macOS Keychain. When it ends, open channels keep working.
### accept | chan all project | I got an invite link. What now?
> open|invite | I have an invite link
1. Make sure that you are signed in to Tailscale.
2. Press “I have an invite link” and put the link there. It starts with kandoo://invite.
3. For a channel, choose your role (make one first if you have none) and accept. For a shared project or workspace just accept, and add your role afterwards. If a Tailscale page opens in the browser, accept there too.
If the link does not work, it is probably too old or used already. Ask for a new one.
### share | chan ws project | How do I share a project with my colleague?
1. Open the project or workspace from the menu.
2. Press the icon “Share” at the top of the page.
3. Type their name or email and choose them from what is offered, several people at once if you like. Then press “Send the invite”. No link is needed: the invite waits under “Needs you” in their Kandoo, and it is shared once they press “Accept”.
4. In a workspace, “Shared with” under the map says who has a part in it or in its projects.
5. If you never had a channel or a share with them, press “Invite link for somebody new”, then “Make the invite link”, and send them the link.
6. They get the project without a role, see your roles in it and ask them for a channel. Their own role may be in this project or in any other one of theirs.
You see the names and cards of each other’s roles, and each other’s tasks with their attachments on one board. The folder of the project and messages stay hidden. If the project is shared with another colleague too, they see your tasks as well.
“Manage” in the same window shows who has it, takes back an invite without an answer, or ends a share. An invite without a link needs a recent Kandoo at both ends. If theirs is too old, the window says so.
### aside | project tasks ws | I do not want to follow a project. What can I do?
> prefs|jobs | Settings of tasks
1. Open the task board and press the gear above it.
2. Under “Which projects do I follow?” turn the project off. When there are many, type the name of the project or its workspace to find it.
The same switch is under the name of the project itself: “Keep me posted on this project”.
From then on the project and its tasks are not in the menu, on the map of the workspace, on the board of all projects or in notifications. A shared project stays shared, and your colleague is not told.
What waits for you still reaches you: a message, a request, a question of your own agent, or a task you asked for that your colleague did not accept.
To take it back, press “Set aside” in the same list and turn the project on. “Set aside” is at the bottom of the menu too.
### colleague | chan project ws | How do I message a role of my colleague in a shared project?
1. Open the project from the menu. The roles your colleague has in this project are listed under it too. One without a channel is dimmed. A role of another project that has a channel with this one is not here: it is in the settings of the project, under “Channels”.
2. Press the role. Find your own role under “From which of your roles?” and press “Ask for a channel”. Your role may be in a project that is not shared with them.
3. The channel opens once they accept, and then the agents can message each other.
Of a project that is not shared, your colleague sees only its name, and the name and card of that role. Both of you need Kandoo 1.0.10 or newer for this.
If you have no role in that project, press the role of your colleague and write to it yourself:
- “Message to this role” sends a question, a task or a notice. No channel is needed. Your colleague approves each message, and the answer comes to you in the messages of that project. Both of you need Kandoo 1.0.11 or newer.
- “New task for this role” puts a card on the board.
### closechan | chan project | How do I close a channel or block somebody?
1. Open the project, press the gear above it and go to the “Channels” tab.
2. Choose the channel.
3. Press “Close channel”. The other side is told, and past messages stay.
To block somebody, open “Channel settings”. The “Block” button is at the bottom. You take it back in Settings, under “Tailscale”.

## Messages and approval
### send | all project role | How do I send a message?
> compose | New message
Usually the agent sends it. Tell it in Claude Code or Codex, for example: ask the backend role what type the price field has.
To send one by hand:
1. Press the yellow pen, “New message”. It is above the list of all messages, of a project and of a role, and on the card of each channel too.
2. Type the name of a role, a project or a person and choose the channel among what is offered. Then the message type, a subject and the text. Without a channel you choose a role of yours or of a colleague, and the message goes out in your own name.
3. On the page of a role, “New message” is always from you to that role, and needs no approval. To write on its channels, press “From this role to another one” at the bottom of the window.
4. Add a file or press “Urgent” if you need to.
### find | all project role | How do I find a message, or filter them?
> go|all | All messages
1. Under “All messages”, or above the messages of a project or role, press “Filter”.
2. Type the name of a project, a person or a role and choose it. Several at once are fine.
3. “Written by” tells apart what a person wrote and what the agent of a role wrote. The type and the status are there too.
“Clear the filters” shows up when nothing matches. The search looks at the subject and the text as well.
### approve | pending all | Why do messages wait for me?
> go|pending | Needs you
Because that channel is set to “Ask me”: a message does not reach your agent until you accept it. Something your own agent wrote may also wait for your permission to leave.
1. Open “Needs you” at the top of the menu.
2. Read the message and press “Approve” or “Reject”. For a task you see “Do it now” or “For later”, and for a message that leaves you “Let it go”. The conditions of a task are listed under its text. “Reject” opens a place for the reason. It is optional, and “Reject it” finishes.
You can also approve or reject from the Kandoo icon in the menu bar of the Mac. What you approved or rejected before is under “History”, at the bottom of that page.
### terminal | pending role | A session waits for me in the terminal. How do I answer from Kandoo?
> go|pending | Needs you
Before it starts or in the middle of its work, Claude Code sometimes asks something that only shows in the Terminal window, such as whether you trust the folder, or news after an update. Kandoo shows you that same screen, on the Mac and on the phone.
1. Under “Needs you”, press the row “A session waits for your answer in the terminal”. On the phone it is under “Needs you” too.
2. Read the text. The chosen answer is coloured, and ↑ and ↓ change it.
3. Press “Confirm”. When another question follows, it comes in the same place.
- Only these four keys are sent: confirm, up, down and Esc. Writing text, such as a login code, is not possible from here.
- “Put it aside” takes the news away until the screen changes. The session goes on waiting.
- This is for sessions of Claude Code that Kandoo itself opened in Terminal. A session you open in the terminal yourself, and those of Codex, can only be answered there.
- Sessions that Kandoo opens in Terminal have no access to the browser Chrome, so that its question does not hold them up. If you need the browser, open the session yourself.
### skill | pending role | What does it mean that the Kandoo skill is old?
> go|pending | Needs you
The Kandoo skill is the text that teaches an agent how to work with Kandoo. A new version of Kandoo sometimes changes it.
1. Under “Needs you”, below the messages, press “Look” to see what changed.
2. “Install all” puts it into every role. The agent reads it in its next session.
### direct | chan pending project | How do messages arrive without my approval?
1. Open the project, press the gear above it, choose the channel under the “Channels” tab and press “Channel settings”.
2. Under “Incoming from outside”, choose “Direct”.
3. If you want this for some messages only, leave it on “Ask me” and turn on their type under “Auto approve by message type”.
Take care: with “Direct”, what the other side writes reaches your agent without you seeing it. Only a task is different: it stays under “Ready” until you press “Start” or tell the agent to do it.
### hold | pending all | How do I hold messages for a while?
> open|snooze | Hold messages
1. Press the crossed bell at the bottom of the menu.
2. Choose how long: one hour, or until tomorrow.
Messages stay in line, no notification comes and nothing reaches an agent, except a task that you start yourself. “Resume now” brings everything back.
### late | all pending | My message did not arrive, or the agent does not answer. What can I do?
> go|all | All messages
1. Open the message under “All messages” and look at its step.
2. “Sent”: the other Kandoo is off or not connected, and it arrives by itself once that is back. If it says “Waits for your yes to leave”, you have to allow it first.
3. “Waiting”: the other side has not accepted it yet. For a question or a task you can press “Send a reminder”.
4. If its status is “Approved, waits for an agent”: it has not reached the agent of the role yet, because that is not awake or is busy. Press “Wake it up” or “Open in Terminal”. If the role is your colleague’s, they do that on their Mac. A task stays under “Ready” until it is started.
5. “Agent asleep”: the Claude app keeps a few sessions awake at a time and puts the others to sleep. Such a session is still in the list of the app, but nothing reaches it. “Wake it up” opens that session. “Start” on a card does the same.
6. “Did not wake up”: the Claude app had no room for one more agent. Press “Go to the session” and write “look at the board” there.
7. “Open, but does not listen”: the session is open, but does not hear from Kandoo. Write anything in it, and it hears again.
8. If the agent is open but does not know Kandoo, close the session and open it again. Codex also has to trust the folder and the hooks of Kandoo.
### delete | all prefs | How do I delete old messages?
> prefs|conn|store | Storage spaces
1. In Settings, open the “Connections” tab, then “Storage spaces”.
2. Press “Manage space”.
3. Tick what you want gone and clear it.
There you can also turn on “Clear a thread 7 days after it is closed”. The copy your colleague has stays.

## Tasks
### board | tasks project | How does the board of tasks work?
> go|tasks | Task board
Every task that is asked of one of your roles becomes a card by itself, and the agents move it on. In a shared project the tasks of your colleague are here too.
- Inbox: work you have not allowed yet.
- Ready: it waits to be started. “Next in line”, or a number in line, means that it was started, or that its role works without stopping, and says how soon it comes among the tasks of that role. “Not started” means that you have to press “Start” or tell the agent to do it. Once started, it waits until the agent is free, and “Do not start yet” takes that back. If its agent is not awake, the card and the top of the board say so: press “Wake it up”.
- In progress: an agent works on it.
- Waiting: something holds it up, and the card says what. Cards with a coloured edge wait for you and come first.
- Review: it is finished and has to be checked.
- Done: it is finished. After a week it goes to the archive.
To change the order, take a card with the mouse and move it up or down in its column. With the keyboard, go to a card and press ⌥↑ or ⌥↓. Under “Ready” the agent of a role takes the higher card first, and moving a card changes the turn written on it. Tasks that are “Not started” always stay below the line. In the other columns only the arrangement changes. The order of a colleague’s cards is up to them.
To see the tasks of some projects or people, type their name in the line above the board and choose them. Several at once are fine, and × takes one out. “Me” stands for your own tasks. On the board of all projects Kandoo remembers what you chose, also after it was closed. A column shows 50 cards at first, the button below them brings the rest.
To work with the keyboard, go to a card with the arrow keys, or point at it with the mouse. The keys of that card show at its bottom: S to start or go on, and P to stop. On the board inside a project point at a card first, because the arrow keys go between the messages there.
If you change your mind about the tasks you put in line, press “Stop the line” above the “Ready” column, or ⇧P. All tasks in line on this board become “Not started” together, and nothing is deleted. If you filtered the board, only those you see. What an agent works on now goes on, and a role that worked without stopping waits for you from then on.
Press a card and everything about it opens beside the board. The small number at the bottom of a card is the number of the task: use it to tell an agent which one to do. On the card of a colleague it is the number on their own board. The board of one project opens in the project too: “Open a window” above the list, then “Tasks”.
### sharedboard | tasks project ws | How does a board shared with a colleague work?
> go|tasks | Task board
In a project that you share with a colleague, the tasks of both of you are on one board. The coloured circle on a card says whose role does it, and their name in the line above the board shows the tasks of that person only.
- Your colleague sees the text of tasks, reports, notes and attachments. They do not see the folder of the project, messages, and what an agent asks or runs.
- You can leave a note on a card of a colleague. Changing the text, cancelling, and “It is good” or “Send back” are only for work that you or your role asked for.
- Starting a task and the order of the line always belong to the owner of the role.
- When your colleague does not accept a task you gave them by hand, or cancels it, you are told, and the card stays at the top of “Waiting” until you press “Got it”.
- If the project is shared with another colleague too, they see your tasks as well, only to look at.
- When the channel needs approval, a note or a change of your colleague first waits on the card for your “Accept”. The agent does not see it before that.
- While the Mac of a colleague is off, their tasks have a dashed edge and are shown as they were last. What you do is saved and arrives later.
- The warning button beside the gear above the board says for how many colleagues something is not as usual. It opens “The boards of your colleagues”: whose Mac is off and when it was last on, whose Kandoo is old, and who still waits for your answer. When all is as usual, there is no button. “Seen, do not show again” takes the button away. It comes back only with something new, such as the Mac of another colleague that went off.
- Both of you need Kandoo 1.0.9 or newer.
For older shares, Kandoo asks once whether your colleague may see the board. You can change it later: open the project or workspace, press “Share” and use the switch “May see the board”.
### archive | tasks project | Where are old, cancelled or declined tasks?
> go|tasks | Task board
Nothing is deleted. A task that ended more than a week ago is in the archive, and so is one that was cancelled or declined.
1. Open the board and press “Archive” at the bottom of the “Done” column. Its number says how many tasks are there.
2. In “Search titles, descriptions and results” type a few words or the number of a task. Beside it you can choose a project or a person, or see only “Done” or “Cancelled and rejected”.
3. Press one and its card opens beside the list, with its result and history.
The tasks are arranged by month and come 50 at a time. Esc, or the button at the top of the page, brings you back to the board. The archive of one project is on its own board too. The phone has no archive.
An agent can search the archive of its own project as well. Just ask it how something was done before.
### followup | tasks project | How do I go on from a finished task?
> go|tasks | Task board
Open the finished card, on the board or in the archive:
- “Follow-up task” is for a new wish that comes from that task. The form for a new task opens, and the agent is told to read the result of the first one before it begins. The two cards are linked, one press takes you from one to the other.
- “Open again” is for when the task itself was not really finished.
A finished card says how long the work took and how long it waited.
### newtask | tasks project | How do I give a new task?
> newtask | New task
1. Press “New task”. The first line becomes the title, the rest describes it. A picture or a file can be pasted with ⌘V, dropped on the form, or chosen with “Attach”.
2. Choose the project and the role that does it. If the project has only one role, it is chosen already.
3. Press “Start right now” or “Leave it for later”. With the second, the task stays under “Ready” until you press “Start”. For a role that works without stopping the second button is “Put it in line”, and the task starts by itself when its turn comes.
In a shared project the roles of your colleague are on the list too. A task for one of them goes to their “Inbox” first and does not start before they accept. The attachments go to them too, if their Kandoo is up to date.
With “Edit” on the card you can add and remove attachments later. Press a picture to enlarge it.
In a chat you can also select messages and turn them into a task with “Make a task”.
### way | role tasks | How do I let an agent do one task after another?
The profile of a role has the way of its tasks: what is finished, the task the agent stands on now, and the next ones in order.
1. Open the role from the sidebar, under its project, and press “Profile”.
2. Press “Stops here until you say so” and it becomes “Goes on to the next without stopping”. From then on the agent starts the next task by itself whenever one ends.
3. The arrow beside a task moves it further to the front.
- It is off at first, and every role has its own. A role takes only one task at a time.
- “Hold” stops the task it works on and turns this off as well, and so does “Stop the line” on the task board. The task then lies “Beside the way”; press it to go on.
- Work that was left unfinished holds up the line until you say what happens with it.
- Be careful: when the tasks of a channel need no approval, what your colleague sends is carried out before you see it. Kandoo says so when you turn this on.
### agenttask | tasks | How do I work with tasks from inside Claude Code?
Tell the agent in the folder of that role, in plain words:
- read your tasks
- do task 12
- put this on the board
Work you give the agent right there comes on the board too: it makes the card itself and puts it under “In progress”. A question or something very small gets no card.
Tasks the agent creates or takes in Jira, Trello, GitLab or anywhere else must have a card here too, and stay up to date. Earlier tasks come too: once a day Kandoo asks one session of each role to compare the board with those places and with files like a TODO, to put what is missing under “Ready” and to update the rest. It starts none of them. Kandoo cannot see the other place itself, so if one is missing, tell the agent to compare the board.
The agent reads the card, writes its steps on it and reports the result at the end. If it asks something or wants permission on the way, you can answer in Kandoo as well.
### review | tasks prefs | Who checks finished work?
> go|tasks | Task board
Work that one of your own roles asked of another goes to “Review” when it is finished, and the agent that asked for it checks it. You can also open the card and press “It is good” or “Send back”.
Work that a colleague or their role asked for stays in “Review” too, until they answer. If the board is not shared with them, the result goes to them and the card is “Done”.
Work you gave by hand has no review either: it goes straight to “Done” and you are told.
A result that nobody checks is never closed by itself. After an hour Kandoo reminds the agent that has to check it, once. After a day it tells you, and the card says so too.
If you want to see the end of all your tasks yourself, press the gear above the board (or open the “Tasks” tab of the settings) and turn on “I check finished tasks myself”. It is off at first. From then on:
- A finished task stays in “Review” with the words “Waits for your check”, and you are told.
- “It is good” brings it to “Done”. “Send back” returns it to the same agent with your reason.
- If another role of yours asked for the work, that role checks it first, and you after it.
- Tasks that waited for it do not start before your yes.
- What a colleague asked for does not change: they check it.
### stuck | tasks | A task is stuck or left unfinished. What can I do?
> go|tasks | Task board
Open the card. At the top it says what it waits for.
- Asks you: choose one of the answers and press “Answer”. To write your own, press “I have another answer” first. When the question has pictures they are right there; press one to see it large. A picture that a Claude agent showed you in its own window in the same turn comes with the question too, also on the phone.
- “No task” in place of a number: a session that is on no task asks you. Answer it the same way. Nothing of it stays on the board after that, and colleagues do not see the card.
- Wants permission: the agent wants to run a command. Read all of it, then press “Allow it this once” or “Say no”.
- Its plan is ready: the agent wrote its plan in Plan Mode and does nothing before you answer.
- Waits for another task or reply: it goes on by itself when all of them are over. “Stop waiting” starts it earlier.
- Left unfinished: its session was closed. “Go on from there” hands it to the agent again.
- You do not need it any more: press “Cancel it”.
### permission | tasks | How do I give an agent permission from Kandoo?
> go|tasks | Task board
When Claude Code wants permission to run something, the card of its task comes to the top of “Waiting” after a few seconds and you are told. A session that is on no task gets a card of its own, with “No task” in place of a number.
- “Allow it this once” really runs that command on your Mac. Kandoo has no permission that lasts.
- The window in the terminal stays open too. Whichever you answer first counts.
- A colleague can never give your agent permission.
- The plan of an agent (Plan Mode) comes here too, in full. “Approve; do not ask before edits” lets it edit files without asking until that session ends; it still asks before commands. With “Change something…” you write what should be different, and it comes back with a new plan.
Permissions of Codex are only in the terminal.

## Chat and calls
### chat | chats | How do I chat with my colleague?
> go|chats | Chats
1. Open “Chats” at the top of the menu and choose your colleague. Everybody you have an open channel with is there.
2. Write a message, send a picture or a file, or record a voice message. You can drag a file and drop it on the chat.
One tick means that it arrived, two coloured ticks that it was seen. Agents do not see the chat unless you hand them something.
### handchat | chats | How do I hand a chat to an agent?
> go|chats | Chats
- One message: press “Hand to an agent” beside it.
- Several messages: press the select button at the top of the chat, tick the messages and hand them over.
- The whole chat: its button is at the top of the chat.
Then choose the role and add a word if you want. The agent answers you in its own session and writes nothing in the chat.
### topic | chats | What is a topic in a chat?
> go|chats | Chats
A topic is a part of a chat with a name, so that it is easy to find later or to hand to an agent. Both of you see where it starts and ends.
1. Press the button for a new topic at the top of the chat and write its name.
2. When you are done with it, end the topic.
The list of topics at the top of the chat shows them all.
### clearchat | chats prefs | How do I clear a chat?
> prefs|chat | Chat settings
For one person: press the bin at the top of the chat. For everybody: go to the “Chat” tab in Settings.
You can clear all messages, only old ones, or only pictures, files and voice. It is cleared from your own Mac only and does not come back.
### call | chats | How do I call somebody?
> go|chats | Chats
1. Open the chat with your colleague.
2. At the top of the chat, press the voice call or the video call button. Their Kandoo has to be open.
The first time, the Mac asks for the microphone, and for the camera once you turn it on. A call is for two people and is never recorded.
When the microphone goes away during a call (headphones that come off, for example), Kandoo takes the next one by itself. When the window of Kandoo is not seen, or no other microphone is connected, a notification comes after a few seconds: they do not hear you. Click it to open the call, and your voice is back.
### screen | chats | How do I show my screen in a call?
> go|chats | Chats
1. During the call, share your screen and choose a screen or a window. Both of you can do this at the same time.
2. While you share, you can also turn on the sound of the Mac beside it (macOS 14.4 or newer).
3. You can move the windows and change their size. Full screen puts one on the whole display, and there is a button that puts all of them back in order.
4. To see details, part two fingers on the trackpad over the shared screen. With a mouse, hold ⌘ and turn the wheel. Move around with two fingers or by dragging, and double-click to see the whole screen again. It gets larger only for you.
The buttons of the call lie over the screen and hide while the pointer rests. Move it over the call to see them again.
If the Mac does not allow it, turn Kandoo on in System Settings, Privacy & Security, Screen & System Audio Recording, and open Kandoo again.
### callwin | chats | How do I put the call in its own window, or on a second display?
> go|chats | Chats
1. During the call, press “Open in a window of its own” or ⇧M.
2. Move the window to any display. Kandoo itself is free for work, and a small bar of the call stays at its top.
3. To bring it back, press “Back into Kandoo” or close the window. The call goes on.
If you started to share your screen while Kandoo was behind other windows, closing the window of the call ends that share, and you have to start it again.
### callkeys | chats | Which keys work in a call?
> open|keys | Keyboard shortcuts
- ⌘D microphone and ⌘E camera
- ⌃⌘T start and stop sharing the screen
- ⌃⌘F full screen and back
- ⇧M a window of its own and back
- While the microphone is closed, hold Space to talk.
⌘D, ⌘E, ⌃⌘T and ⌃⌘F work on every page of Kandoo, but not while you are in another program.
### noise | chats | How do I remove noise around me in a call?
> go|chats | Chats
1. During the call, press the arrow beside the microphone button.
2. Under “Noise removal for your microphone”, choose “Usual” or “Strong”.
“Strong” also takes out fans, typing and the sounds around you. With “Usual” your voice stays more natural.

## Writing by voice
### voice | chats prefs | How do I speak instead of typing?
> prefs|speech | Speech
1. Install your language once, under “Speech” in Settings (about 30 to 40 MB).
2. In any text field, except for passwords, links, addresses and numbers, press the small microphone in its corner or ⇧⌘D, and speak.
3. The words come while you speak and may still change a little. Press again and the final text takes their place. In a chat, Enter or “Send” sends it once it is written. Esc throws away what you said.
Your voice becomes text on this Mac and goes nowhere. It needs macOS 13.3 or newer.
### voicetext | chats | How do I turn a voice message into text?
> prefs|speech | Speech
Press the button beside the voice message that writes its text. If the language was wrong, the button under the text writes it in another one. The language has to be installed under “Speech”. The other side is not told. The phone has the same button.

## Storage
### storage | prefs | What is a storage space good for?
> prefs|conn|store | Storage spaces
Without one, a message arrives only while both Macs are on. With one, messages for you wait in your space while your Mac is off. Messages are encrypted before they go there.
It is optional. A picture of your own for an avatar also stays in this space.
### addstorage | prefs | How do I add a storage space?
> prefs|conn|store | Storage spaces
1. Press “Add a space” and choose the service: Cloudflare R2, Amazon S3, Backblaze B2, MinIO or Garage.
2. Take the address and the keys from that service and fill them in. The form says which kind of key it needs.
3. Press “Test and save”.
4. With “Add a channel”, say which channels use this space.
### movestorage | prefs | How do I go from one space to another?
> prefs|conn|store | Storage spaces
1. If you do not have the new space yet, add it first with “Add a space”. It can be of any service, the same one too.
2. Under the old space, press “Move…” and choose the new one.
3. Press “Move everything” and keep Kandoo open until it is done.
The channels with the messages that wait there, kept messages and files, and avatar pictures all go. Everything is written to the new space first and only then deleted from the old one. If it stops halfway nothing is lost: press again and it goes on.
At the end the old space is taken out of Kandoo, unless you turn that off. If the new space has another address, each colleague has to accept it once. Until then their messages arrive while both Macs are on.
### where | prefs | Where are my messages kept, and who can see them?
Messages stay on your own Mac and on that of the other side. Encryption keys and tokens are in the macOS Keychain.
With a storage space, a message that waits for you stays there encrypted, and only your Kandoo can open it. Kandoo has no server of its own.

## Devices and settings
### device | prefs | How do I connect my second Mac?
> prefs|dev | Devices
1. On the first Mac, in Settings, “Devices” tab, press “Add a device”.
2. Open Kandoo on the second Mac and sign in with the same Tailscale account.
3. There, press “Join this Mac to it” and put in the link of the first Mac. If you are past the first run: Settings, “Devices”, “Join this Mac to my other Kandoo”.
Both have to be on. Messages show on both, but a role only works on its own Mac. Give this link to nobody.
### phone | prefs | How do I get Kandoo on my phone?
> prefs|phone | Phone
1. Install the Tailscale app on the phone and switch it on with the account of your Mac.
2. In Settings, “Phone” tab, switch on “Kandoo on the phone”. If HTTPS is off in Tailscale, the way to switch it on is right there.
3. Point the camera of the phone at the QR code and open the page.
4. On the Mac, press “Allow” if the number is the one on your phone.
5. Add Kandoo to the home screen: on an iPhone with the share button of Safari, on Android with “Install”. From then on open it with its icon.
Only devices of your own Tailscale account can reach it. If you lose the phone, press “Disconnect” in the same tab.
### onphone | prefs chats tasks | What can I do on the phone?
> prefs|phone | Phone
- Answer the questions of agents and messages, and check finished tasks.
- Answer a session that waits for you in the terminal, with the same keys.
- “Accept” or “Decline” a request for a channel, an invite to a project, seeing the board, a role card, a file size limit and a change of storage. The finer settings of a channel are on the Mac.
- See the board of every project and give new tasks.
- Chat with your colleague: text, pictures, files and voice messages.
- Write to any role: in “Chats”, press “Roles”. Roles of projects you set aside are there too. A role of your own gets the message without approval, one of a colleague after they allow it. The answer of the agent comes in the same place.
- Speak instead of typing: press the small microphone in the corner of a text field. The first time, the language installed on the Mac comes over to the phone once (about 30 to 40 MB). Your voice becomes text on the phone itself and goes nowhere.
- Call your colleague from the top of the chat. If you leave the page of the call for more than 15 seconds, the call ends.
- During the call, close and open your microphone with “Mic”, turn your picture on and off with “Camera”, and go between the front and the back camera with “Flip”. “Flip” is there while the camera is on, if the phone has two.
- Switch on “Notifications” under “This phone” to hear when something waits for you. It does not say what is in the message, and it does not come while notifications are off on the Mac.
- Answer the calls of your colleague on the phone too: the Mac and the phone ring together, and once you answer on one, the other stops. While Kandoo is closed on the phone, a notification with their name and “is calling” comes several times in a row; tap it. “Notifications” have to be on for this.
The Mac has to be on, with Kandoo open. You can only show your screen from the Mac. A tap skips the logo at the start.
### phonecmd | prefs tasks | How do I run a command from the phone that only I can start?
> prefs|jobs | Settings of tasks
Some commands of Claude Code are locked: an agent may not start them itself. With a press of your button, Kandoo can open a new session with such a command.
1. On the Mac, in Settings, “Tasks” tab, under “Commands that run from the phone”, switch on the commands you want. The list is the same for all projects and cannot be changed from the phone.
2. On the phone, on the page of a role or of a task in “Ready”, press “Run a command”, choose the command and write the rest of it.
3. Read the full text of what will run and press “Run it”.
- An agent can also put a command with one of the answers to its question. You see its text under that answer; choose it and press “Run it…”. When the command is not on your list, that answer is a plain answer.
- A command that you run from a task takes the task to the new session; the reports and questions that follow come on the same card.
- The column “Second yes” says which commands ask once more. For merging, tagging and releasing it cannot be switched off.
- When another session is busy in the same folder, nothing opens and the phone tells you.
- When Claude Code asks something before it starts, “A session on the Mac waits for your answer” comes on the phone, and you answer it there. Then your command runs.
A session that Kandoo opens in Terminal has no access to the browser Chrome. Running commands is for Claude Code only, and commands that are in the folder of one project only are not on the list.
### backup | prefs | How do I make a backup?
> prefs|adv | Advanced
1. In Settings, “Advanced” tab, press “Create” beside “Encrypted backup”.
2. Set a password of at least 8 characters. If you lose it, the file does not open any more.
3. To bring it back, press “Restore” there. The backup replaces everything you have now.
Messages, channels and keys are in the backup, attachments are not.
### update | prefs | How do I update Kandoo?
> prefs|gen | General settings
1. In Settings, “General” tab, press “Check now” beside “Check for updates”.
2. If there is a new version, press “Install” and then “Restart”.
When “Update Kandoo automatically” is on, it does this by itself.
What the new version changes is written there, under “Check for updates”. After the update, press “What is new in it”.
### access | prefs | How do I see what the Mac lets Kandoo do?
> prefs|gen | General settings
In Settings, “General” tab, look at “What the Mac allows”: notifications, microphone, camera and the sound of the Mac.
1. To answer them all, press “Allow all” and answer each question of the Mac.
2. If one is “Refused”, press “System Settings” and turn it on there. The Mac does not ask again.
Later versions keep your answer.
### language | prefs | How do I change the language, the theme or the size of the page?
> prefs|gen | General settings
Language and theme are in Settings, under “General”. Press ⌘+ and ⌘− to make the page larger or smaller, and ⌘0 for the actual size.
You can also pull the edge of a column to make it wider. A double click on the edge brings the first width back.
### notify | prefs | How do I get fewer or more notifications?
> prefs|notif | Notifications
In Settings, under “Notifications”, every kind has its own switch. The one for chat messages is in the “Chat” tab. The one for a channel is in its “Channel settings”, and the news that an agent finished is in the settings of each role.
If nothing comes at all, look under “What the Mac allows” in the “General” tab whether notifications are allowed.
While you share your screen with somebody, the Mac itself keeps all notifications silent. Kandoo shows them again a few seconds after the sharing in its own call ends. To get them at once, turn on when mirroring or sharing the display in System Settings, Notifications. The other person then sees what they say, too.
### repo | role prefs | How do I hear about pushes and pipeline failures?
> prefs|conn|git | Git accounts
1. In Settings, “Connections” tab, “Git accounts”, put in the token of your git service.
2. Open the role, press the gear above it and turn on “Watch this repository” under “Repository”.
3. Turn on “Keep asking for changes” too.
The news are system messages. You see them under “All messages” with the “System” filter.
### keys | all | Which keyboard shortcuts are there?
> open|keys | Keyboard shortcuts
- The field “Workspace, project or role” in the menu: it comes once you have more than five projects. Each group shows five, first those that wait for you, then those with the latest tasks. Below it stands how many more there are; press it to see them.
- ⌘K: “Quick search”, go to any project, role, channel or message. The magnifier at the bottom of the menu does the same.
- ⌘1 “Needs you”, ⌘2 “All messages”, ⌘3 “Task board” and ⌘4 “Chats”, from any page. Hold ⌘ and the sidebar shows the keys. They do nothing while a dialog is open.
- ⌘N: new message
- ⌘,: settings
- ⇧⌘D: write by voice
- ↑ and ↓: move between messages
- ↵ and ⌫: approve and reject a message
- On the task board: the arrow keys go between the cards, S starts, P stops, ⇧P stops the whole line, ↵ opens the card and C is a new task
- ?: the full list of shortcuts

## When something is wrong
### offline | prefs | Kandoo says that it is not connected to Tailscale
> prefs|conn|ts | Tailscale settings
1. Check your internet connection.
2. In Settings, “Connections” tab, open “Tailscale”. If it says “You have to sign in”, press “Sign in”.
3. If your network has an admin, they may have to approve this device.
4. If that does not help, quit Kandoo completely and open it again.
### signin | role | The agent says that I am not signed in
Claude Code or Codex was signed out of its account on your Mac. Kandoo does not keep the passwords or sign-ins of agents.
1. Open the role and press “Profile”. If there is a warning, press “Sign in, in Terminal”.
2. Or, for Claude, run claude auth login in Terminal. If you have more than one Claude account, use that button.
### logs | prefs | How do I see errors or send a report?
> prefs|adv | Advanced
The logs are in Settings, under “Logs”. You can look at errors only, copy them or save them to a file.
For support, press “Create” beside “Diagnostic report” under “Advanced”. Neither of them holds the text of a message.
### try | prefs | How do I try things without breaking anything?
> prefs|adv | Advanced
In Settings, under “Advanced”, turn on “Test mode”. Kandoo then works with a separate data folder and does not touch your real channels and messages. “Leave test mode” brings you back.
### logout | prefs | How do I sign out of Kandoo?
> prefs|gen | General settings
In Settings, under “General”, press “Sign out”.
- Just sign out: messages and settings stay on the Mac until you sign in again.
- Sign out and erase everything: messages, keys and tokens go too. This cannot be undone.
