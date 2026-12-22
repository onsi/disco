/* Request Game On Approval */

{{define "request_game_on_approval_subject"}}Can I call GAME ON?{{end}}

{{define "request_game_on_approval_body"}}Hey boss,

Can I call game on?

Approve, deny or delay on the dashboard: {{template "dashboard_link" .}}

Approving sends the game on email.  Denying sends the no game e-mail.  Ignore this e-mail and I'll send the game on email on my own {{.NextEvent}}.

{{template "signature" .}}

Here's our status:

{{template "boss_status" .}}

Here's what I'm thinking:{{end}}

/* Request No Game Approval */

{{define "request_no_game_approval_subject"}}Can I call NO GAME?{{end}}

{{define "request_no_game_approval_body"}}Hey boss,

Can I call no game?

Approve, deny or delay on the dashboard: {{template "dashboard_link" .}}

Approving sends the no game email.  Denying pauses Disco for the week.  Ignore this e-mail and I'll send the no game email on my own {{.NextEvent}}.

{{template "signature" .}}

Here's our status:

{{template "boss_status" .}}

Here's what I'm thinking:{{end}}
