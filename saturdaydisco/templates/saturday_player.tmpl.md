/* forward_player_count */

{{define "forward_player_count_body"}}Hey Boss,

I just got the email below.  I've set the player's count to {{.Message}}.  If I got it wrong, fix it on the dashboard: {{template "dashboard_link" .}}

Email debug key: {{.EmailDebugKey}}.

{{template "boss_status" .}}

{{template "signature" .}}{{end}}

/* error_player_command */

{{define "error_player_command_body"}}Hey Boss,

I got an error while processing this email:
{{.Error}}

Dashboard: {{.BossURL}}

{{template "signature" .}}{{end}}

/* player_signup */

{{define "player_signup_subject"}}{{.Attachment.Name}}{{if .Attachment.Count}}: {{.Attachment.Count}} for{{else}} can't make it{{end}} Saturday {{.GameDate}}{{end}}

{{define "player_signup_body"}}Hey Boss,

I just got a sign-up from the web: {{.Attachment.Name}} ({{.Attachment.Email}}) {{if .Attachment.Count}}is in for {{.Attachment.Count}}{{else}}can't make it{{end}}.  If that looks wrong, fix it on the dashboard: {{template "dashboard_link" .}}

{{template "boss_status" .}}

{{template "signature" .}}{{end}}
