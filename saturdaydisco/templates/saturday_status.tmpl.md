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
