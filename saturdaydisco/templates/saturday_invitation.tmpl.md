/* Invitation */

{{define "invitation_subject"}}Saturday Bible Park Frisbee {{.GameDate}}{{end}}

{{define "invitation_body"}}{{- if .Message}}{{.Message}}

{{end}}Please let me know if you'll be joining us this Saturday **{{.GameDate}}**.

**How do I sign up?**

{{template "sign_up_links" .}}

Or just [reply to this e-mail and say "in" if you're coming](mailto:{{.DiscoEmailAddress}}?subject=Re:Saturday Bible Park Frisbee {{.GameDate}}&body=in) .  If you're bringing players with you say something like "[In and bringing 2 others.](mailto:{{.DiscoEmailAddress}}?subject=Re:Saturday Bible Park Frisbee {{.GameDate}}&body=In and bringing 2 others)"

{{template "game_details" .}}
**Weather Forecast**: {{.Forecast}}

Reminder that we also play at lunch during the week. Visit [sedenverultimate.net](https://www.sedenverultimate.net) to sign up for the lunchtime mailing list.

{{template "signature" .}}{{end}}
