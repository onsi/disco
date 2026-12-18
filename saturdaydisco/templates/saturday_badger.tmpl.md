/* Badger Email */

{{define "badger_subject"}}Last Call! {{.GameDate}}{{end}}

{{define "badger_body"}}{{- if .Message}}{{.Message}}

{{end}}**We're still short**.  Here are the folks who've signed up so far: {{.Participants.Public}}

**How do I sign up?**

Just [reply to this e-mail and say "in" if you're coming](mailto:{{.DiscoEmailAddress}}?subject=Re:Saturday Bible Park Frisbee {{.GameDate}}&body=in) .  If you're bringing players with you say something like "[In and bringing 2 others.](mailto:{{.DiscoEmailAddress}}?subject=Re:Saturday Bible Park Frisbee {{.GameDate}}&body=In and bringing 2 others)"

If we missed your reply, please let us know ASAP!

{{template "signature" .}}{{end}}

/* Request Badger Approval */

{{define "request_badger_approval_subject"}}Can I badger folks?{{end}}

{{define "request_badger_approval_body"}}Hey boss,

Can I badger folks?

Approve, deny or delay on the dashboard: {{template "dashboard_link" .}}

Ignore this e-mail and I'll send the badger on my own {{.NextEvent}}.

{{template "signature" .}}

Here's our status:

{{template "boss_status" .}}

Here's what I'm thinking:

---

**Subject: {{template "badger_subject" .}}**

{{template "badger_body" .}}

---{{end}}
