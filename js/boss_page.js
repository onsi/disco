import m from "mithril"
import { Drafts, EmailEditor } from "./email_editor.js"

async function fetchJSON(url, options) {
    let response
    try {
        response = await fetch(url, options)
    } catch (e) {
        throw new Error("Couldn't reach Disco: " + e.message)
    }
    const text = await response.text()
    if (!response.ok) throw Object.assign(new Error(text), { status: response.status })
    return JSON.parse(text)
}

const post = (url, body) => fetchJSON(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
})

// A boss page sends commands to its own url, and redraws from the fresh data each one answers with.
export class BossPage {
    constructor(url, data) {
        this.url = url
        this.data = data
        this.busy = false
        this.error = null
        this.drafts = new Drafts(data.drafts, data.emails[0].name)
        this.openPreviews = {}
        window.addEventListener("beforeunload", (e) => { if (this.drafts.hasUnsaved()) e.preventDefault() })
    }

    receive(data) {
        this.data = data
        this.drafts.update(data.drafts)
    }

    async act(command, onSuccess) {
        if (this.busy) return false
        this.busy = true
        this.error = null
        m.redraw()
        try {
            this.receive(await post(this.url, command))
            onSuccess && onSuccess()
        } catch (e) {
            this.error = { status: e.status, text: e.message }
        }
        this.busy = false
        m.redraw()
        return !this.error
    }

    saveDraft(name) {
        const draft = this.drafts.get(name)
        return this.act({ commandType: "save_draft", email: name, draft: draft }, () => this.drafts.settle(name, draft))
    }

    standardEmail(name) {
        this.drafts.change(name, new Drafts().get(name))
        return this.saveDraft(name)
    }

    // The caller builds the command before the save, so it still carries what the boss was looking at.
    async send(emailName, command, onSuccess) {
        if (this.drafts.isUnsaved(emailName) && !await this.saveDraft(emailName)) return
        this.act(command, onSuccess)
    }

    previewDraft(name, draft, extra) {
        return post(this.url + "/preview", { email: name, draft: draft, ...extra })
    }

    openInEditor(name) {
        this.drafts.selected = name
        document.querySelector("#emails-section").scrollIntoView()
    }

    emailNamed(name) {
        return this.data.emails.find(email => email.name == name)
    }

    // `preview` draws the email, and is only called while the boss has it open.
    emailSent(id, name, verb, preview) {
        const email = this.emailNamed(name)
        const open = !!this.openPreviews[id]
        return m(".email-sent", { id: "sends-" + id },
            m(".email-sent-summary",
                m("span", verb + " the ", m("b", email.label), " email: ",
                    m("span", { "data-test": "customized" }, this.drafts.isCustomized(name) ? "✏️ customized" : "standard")),
                m("button.text-button", { id: "edit-" + id, onclick: () => this.openInEditor(name) }, "Edit it"),
            ),
            this.drafts.isUnsaved(name) && m(".hint", { "data-test": "unsaved" }, "You have unsaved changes to it.  They're saved when you send."),
            m("button.preview-toggle", {
                id: "toggle-preview-" + id,
                "aria-expanded": String(open),
                onclick: () => { this.openPreviews[id] = !open },
            }, `${open ? "Hide" : "Show"} the ${email.label} email`),
            open && preview(email),
        )
    }

    errorBanner(advice) {
        if (!this.error) return null
        return m("#error-banner.banner.error", { role: "alert" }, m("#error-text", this.error.text), advice)
    }

    // A new `context` redraws the preview.
    emailsSection(context, preview, subjectHint) {
        return m("section#emails-section",
            m("h2", "This week's emails"),
            m(EmailEditor, {
                emails: this.data.emails,
                drafts: this.drafts,
                busy: this.busy,
                context: context,
                subjectHint: subjectHint,
                onsave: (name) => this.saveDraft(name),
                onstandard: (name) => this.standardEmail(name),
                preview: preview,
                searchGIFs: window.HAS_GIF_SEARCH ? (query) => fetchJSON(this.url + "/gifs?q=" + encodeURIComponent(query)) : null,
            }),
        )
    }
}
