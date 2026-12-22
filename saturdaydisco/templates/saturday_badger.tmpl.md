/* Badger Nudge */

{{define "badger_nudge_subject"}}{{.Participants.Count}} of {{.Quorum}} so far: send a badger?{{end}}

{{define "badger_nudge_body"}}Hey boss,

We have {{.Participants.Count}} of the {{.Quorum}} we need.  Want me to badger the list?

Send a badger from the dashboard: {{template "dashboard_link" .}}

I'll check for quorum again {{.NextEvent}} and ask you to call game on or no game.

{{template "signature" .}}

Here's our status:

{{template "boss_status" .}}

Here's what the badger would say:{{end}}
