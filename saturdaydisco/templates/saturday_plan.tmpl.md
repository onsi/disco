/* Plan */

{{define "plan_subject"}}Plan Saturday {{.GameDate}}{{end}}

{{define "plan_body"}}Hey boss,

Here's the plan for Saturday **{{.GameDate}}** at {{.GameTime}}.

**Forecast**: {{.Forecast}}

**{{.Recommendation.Text}}**

Nothing goes to the list unless you run a poll.  By default, **game on goes out on its own {{.FridayCall}}** with no player counts, followed by a reminder on Saturday morning.

## {{template "dashboard_link" .}}

{{template "signature" .}}{{end}}
