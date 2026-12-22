package scoreboard

import (
	"fmt"
	"maps"
)

type EmailName string

// Drafts holds only the emails the boss customized.
type Drafts map[EmailName]Draft

func (d Drafts) Subject(name EmailName, standard string) string {
	if custom := d[name].Subject; custom != "" {
		return custom
	}
	return standard
}

type ListEmail struct {
	Name    EmailName
	Label   string
	Subject string
	Design  Email
}

// ListEmails are all the emails a mailing list gets, in the order the boss sees them.
type ListEmails []ListEmail

type Preview struct {
	Subject         string `json:"subject"`
	StandardSubject string `json:"standardSubject,omitempty"`
	HTML            string `json:"html"`
	// Note tells the boss how the preview differs from what would be sent.
	Note string `json:"note,omitempty"`
}

type StandardEmail struct {
	Name     EmailName `json:"name"`
	Label    string    `json:"label"`
	Subject  string    `json:"subject"`
	Emoji    string    `json:"emoji"`
	Headline string    `json:"headline"`
}

func (l ListEmail) Customized(drafts Drafts) ListEmail {
	l.Subject = drafts.Subject(l.Name, l.Subject)
	l.Design = l.Design.WithDraft(drafts[l.Name])
	return l
}

func (l ListEmail) Preview() Preview {
	return Preview{Subject: l.Subject, HTML: l.Design.HTML()}
}

func (l ListEmails) Named(name EmailName) (ListEmail, error) {
	for _, email := range l {
		if email.Name == name {
			return email, nil
		}
	}
	return ListEmail{}, fmt.Errorf("unknown email: %q", name)
}

func (l ListEmails) PreviewDraft(name EmailName, draft Draft) (Preview, error) {
	email, err := l.Named(name)
	if err != nil {
		return Preview{}, err
	}
	draft, err = draft.Tidy()
	if err != nil {
		return Preview{}, err
	}
	return email.Customized(Drafts{name: draft}).Preview(), nil
}

func (l ListEmails) Standards() []StandardEmail {
	out := []StandardEmail{}
	for _, email := range l {
		out = append(out, StandardEmail{Name: email.Name, Label: email.Label, Subject: email.Subject, Emoji: email.Design.Emoji, Headline: email.Design.Headline})
	}
	return out
}

// SaveDraft returns the new drafts and leaves the ones it was given alone; an empty draft goes back to the standard email.
func (l ListEmails) SaveDraft(drafts Drafts, name EmailName, draft Draft) (Drafts, error) {
	if _, err := l.Named(name); err != nil {
		return drafts, err
	}
	draft, err := draft.Tidy()
	if err != nil {
		return drafts, err
	}
	saved := maps.Clone(drafts)
	if draft.IsEmpty() {
		delete(saved, name)
		return saved, nil
	}
	if saved == nil {
		saved = Drafts{}
	}
	saved[name] = draft
	return saved, nil
}
