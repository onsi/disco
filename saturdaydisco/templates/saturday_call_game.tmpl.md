/* Game On */

{{define "game_on_subject"}}GAME ON THIS SATURDAY! {{.GameDate}}{{end}}

{{define "game_on_body"}}{{- if .Message}}{{.Message}}

{{end}}{{if .Poll}}We have quorum!  {{end}}**GAME ON** for **{{.GameDate}}**.

{{template "game_details" .}}
{{template "public_status" .}}

{{template "signature" .}}{{end}}

/* No Game */

{{define "no_game_subject"}}No Saturday Game This Week {{.GameDate}}{{end}}

{{define "no_game_body"}}{{- if .Message}}{{.Message}}

{{end}}No Saturday game this week.  We'll try again next week!

{{if .Poll}}Here are the folks who've signed up so far: {{.Participants.Public}}

If we missed your reply, please let us know ASAP!

{{end}}Reminder that we also play at lunch during the week. Visit [sedenverultimate.net](https://www.sedenverultimate.net) to sign up for the lunchtime mailing list.

{{template "signature" .}}{{end}}

/* Request Game On Approval */

{{define "request_game_on_approval_subject"}}Can I call GAME ON?{{end}}

{{define "request_game_on_approval_body"}}Hey boss,

Can I call game on?

Approve, deny or delay on the dashboard: {{template "dashboard_link" .}}

Approving sends the game on email.  Denying sends the no game e-mail.  Ignore this e-mail and I'll send the game on email on my own {{.NextEvent}}.

{{template "signature" .}}

Here's our status:

{{template "boss_status" .}}

Here's what I'm thinking:

---

**Game On Email - Subject: {{template "game_on_subject" .}}**

{{template "game_on_body" .}}

---

**No Game Email - Subject: {{template "no_game_subject" .}}**

{{template "no_game_body" .}}

---{{end}}

/* Request No Game Approval */

{{define "request_no_game_approval_subject"}}Can I call NO GAME?{{end}}

{{define "request_no_game_approval_body"}}Hey boss,

Can I call no game?

Approve, deny or delay on the dashboard: {{template "dashboard_link" .}}

Approving sends the no game email.  Denying pauses Disco for the week.  Ignore this e-mail and I'll send the no game email on my own {{.NextEvent}}.

{{template "signature" .}}

Here's our status:

{{template "boss_status" .}}

Here's what I'm thinking:

---

**No Game Email - Subject: {{template "no_game_subject" .}}**

{{template "no_game_body" .}}

---{{end}}
