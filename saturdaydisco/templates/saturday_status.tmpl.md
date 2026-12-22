/* dashboard_link - the boss' secret link, with its URL as the link text so that the plain-text version carries it */
{{define "dashboard_link"}}[{{.BossURL}}]({{.BossURL}}){{end}}

/* boss_status snippet */
{{define "boss_status"}}- Current State: {{.StateName}}
- Next Event on: {{.NextEvent}}
{{- if .Poll}}
- Total Count: {{.Participants.Count}}
- Has Quorum: {{.HasQuorum}}
{{- range $idx, $participant := .Participants}}
- {{$participant.Address.Address}}: {{$participant.Count}}
{{- end}}
{{- else}}
- No poll this week
{{- end}}{{end}}


/* public_status */

{{define "public_status"}}**Weather Forecast**: {{.Forecast}}{{if .Poll}}

**Players**: {{.Participants.Public}}<br>
**Total**: {{.Participants.Count}}{{if .HasQuorum}} 🎉{{end}}{{end}}{{end}}

/* game_details */
{{define "game_details"}}**Where**: [James Bible Park](https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9)<br>
**When**: Saturday, {{.GameTime}}<br>
**What**: Bring a red shirt, a blue shirt, and a white shirt if you have them<br>{{end}}

/* sign_up_links */
{{define "sign_up_links"}}- [I'm in!]({{.PlayerURL}}?in=1)
- [Me +1]({{.PlayerURL}}?in=2)
- [Me +2]({{.PlayerURL}}?in=3)
- [More…]({{.PlayerURL}}){{end}}
