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
