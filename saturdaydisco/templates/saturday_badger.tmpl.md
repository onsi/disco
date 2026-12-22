/* Badger Email */

{{define "badger_subject"}}Last Call! {{.GameDate}}{{end}}

{{define "badger_body"}}{{- if .Message}}{{.Message}}

{{end}}**We're still short**.  Here are the folks who've signed up so far: {{.Participants.Public}}

**How do I sign up?**

{{template "sign_up_links" .}}

Or just [reply to this e-mail and say "in" if you're coming](mailto:{{.DiscoEmailAddress}}?subject=Re:Saturday Bible Park Frisbee {{.GameDate}}&body=in) .  If you're bringing players with you say something like "[In and bringing 2 others.](mailto:{{.DiscoEmailAddress}}?subject=Re:Saturday Bible Park Frisbee {{.GameDate}}&body=In and bringing 2 others)"

If we missed your reply, please let us know ASAP!

{{template "signature" .}}{{end}}

/* Badger Nudge */

{{define "badger_nudge_subject"}}{{.Participants.Count}} of {{.Quorum}} so far: send a badger?{{end}}

{{define "badger_nudge_body"}}Hey boss,

We have {{.Participants.Count}} of the {{.Quorum}} we need.  Want me to badger the list?

Send a badger from the dashboard: {{template "dashboard_link" .}}

I'll check for quorum again {{.NextEvent}} and ask you to call game on or no game.

{{template "signature" .}}

Here's our status:

{{template "boss_status" .}}

Here's what the badger would say:

---

**Subject: {{template "badger_subject" .}}**

{{template "badger_body" .}}

---{{end}}
