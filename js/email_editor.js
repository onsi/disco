import m from "mithril"
import { MemeMaker } from "./meme_maker.js"

const PREVIEW_DELAY = 300
const QUICK_EMOJI = ["🥏", "🎉", "📣", "☀️", "❄️", "🌧️", "🦃", "🎄", "🎃", "🔥", "💪", "😕"]

const GIF_TABS = [{ name: "search", label: "Search" }, { name: "meme", label: "Make a meme" }]

const noGIF = () => ({ url: "", alt: "", width: 0, height: 0 })
const standard = () => ({ subject: "", emoji: "", headline: "", message: "", gif: noGIF() })
const same = (a, b) => JSON.stringify(a) == JSON.stringify(b)

export class Drafts {
    constructor(saved, selected) {
        this.selected = selected
        this.edits = {}
        this.update(saved)
    }

    update(saved) {
        this.saved = saved || {}
    }

    get(name) {
        return this.edits[name] || this.saved[name] || standard()
    }

    change(name, fields) {
        this.edits[name] = { ...this.get(name), ...fields }
    }

    // Edits made while the save was in flight are newer than what was saved, so they stay.
    settle(name, submitted) {
        if (this.edits[name] === submitted) delete this.edits[name]
    }

    discardEdits() {
        this.edits = {}
    }

    isUnsaved(name) {
        return name in this.edits && !same(this.edits[name], this.saved[name] || standard())
    }

    hasUnsaved() {
        return Object.keys(this.edits).some(name => this.isUnsaved(name))
    }

    isCustomized(name) {
        return name in this.saved
    }
}

export function emailFrame(html, title) {
    return m("iframe.preview-body", {
        title: title,
        sandbox: "",
        srcdoc: `<!doctype html><meta charset="utf-8"><title>${title}</title><body style="margin:0;background:#e9efeb">${html}</body>`,
    })
}

const wrapWith = (marker, placeholder) => (text, start, end) => {
    const selected = text.slice(start, end)
    const inner = selected.trim()
    const from = inner ? start + selected.indexOf(inner) : start
    const to = from + inner.length
    const size = marker.length
    if (inner && text.slice(from - size, from) == marker && text.slice(to, to + size) == marker) {
        return { text: text.slice(0, from - size) + inner + text.slice(to + size), start: from - size, end: to - size }
    }
    const content = inner || placeholder
    return {
        text: text.slice(0, from) + marker + content + marker + text.slice(inner ? to : end),
        start: from + size,
        end: from + size + content.length,
    }
}

function link(text, start, end) {
    const selected = text.slice(start, end)
    const isAddress = /^https?:\/\/\S+$/.test(selected.trim())
    const label = isAddress ? "link text" : selected || "link text"
    const address = isAddress ? selected.trim() : "https://"
    const from = isAddress ? start + 1 : start + label.length + 3
    return {
        text: `${text.slice(0, start)}[${label}](${address})${text.slice(end)}`,
        start: from,
        end: from + (isAddress ? label : address).length,
    }
}

function list(text, start, end) {
    const from = text.slice(0, start).lastIndexOf("\n") + 1
    const lineEnd = text.indexOf("\n", Math.max(from, end > start && text[end - 1] == "\n" ? end - 1 : end))
    const to = lineEnd == -1 ? text.length : lineEnd
    const lines = text.slice(from, to).split("\n")
    const isItem = (line) => line.startsWith("- ")
    const isGap = (line) => line == "" && lines.length > 1
    const isList = lines.every(line => isItem(line) || isGap(line))
    const items = lines.map(line => isGap(line) ? line : isList ? line.slice(2) : isItem(line) ? line : "- " + line).join("\n")
    // Markdown only sees a list when blank lines set it apart from the text around it.
    const before = isList || from == 0 || /(^|\n)(\n|- [^\n]*\n)$/.test(text.slice(0, from)) ? "" : "\n"
    const after = isList || to == text.length || /^\n(\n|- |$)/.test(text.slice(to)) ? "" : "\n"
    const caret = from + before.length + items.length
    return {
        text: text.slice(0, from) + before + items + after + text.slice(to),
        start: start == end ? caret : from + before.length,
        end: caret,
    }
}

const insert = (value) => (text, start, end) => ({
    text: text.slice(0, start) + value + text.slice(end),
    start: start + value.length,
    end: start + value.length,
})

// `preview` throws an Error whose message is shown to the boss; a new `context` redraws the preview.
export class LivePreview {
    oninit() {
        this.shown = null
        this.failure = null
        this.request = 0
    }

    oncreate(vnode) {
        this.refresh(vnode.attrs)
    }

    onupdate(vnode) {
        this.refresh(vnode.attrs)
    }

    onremove() {
        clearTimeout(this.timer)
        this.request++
    }

    refresh(attrs) {
        const name = attrs.name
        const draft = attrs.draft
        const last = this.requested
        if (last && last.name == name && last.context === attrs.context && same(last.draft, draft)) return
        this.requested = { name: name, context: attrs.context, draft: draft }
        clearTimeout(this.timer)
        const request = ++this.request
        const redrawing = last && last.name == name
        this.timer = setTimeout(async () => {
            let shown = null
            let error = null
            try {
                shown = { name: name, ...await attrs.preview(name, draft) }
            } catch (e) {
                error = e.message
            }
            if (request != this.request) return
            shown && attrs.onshow && attrs.onshow(shown)
            this.shown = shown || this.shown
            this.failure = error && { name: name, message: error }
            m.redraw()
        }, redrawing ? PREVIEW_DELAY : 0)
    }

    view({ attrs }) {
        const shown = this.shown && this.shown.name == attrs.name ? this.shown : null
        const failure = this.failure && this.failure.name == attrs.name ? this.failure : null
        return m(".preview", { id: attrs.id },
            failure && m(".editor-error", { id: attrs.id + "-error" }, failure.message),
            shown ?
                [
                    shown.note && m(".hint", { "data-test": "preview-note" }, shown.note),
                    m(".preview-subject", "Subject: " + shown.subject),
                    emailFrame(shown.html, attrs.title),
                ] :
                !failure && m(".editor-hint", "Drawing the preview…"),
        )
    }
}

// `preview` and `searchGIFs` throw an Error whose message is shown to the boss; a new `context` redraws the preview; no `searchGIFs` means no search.
export class EmailEditor {
    oninit() {
        this.standardSubjects = {}
        this.pickingEmoji = false
        this.query = ""
        this.search = null
        this.gifTab = "search"
        this.openedMemes = false
    }

    openGIFTab(name) {
        this.gifTab = name
        this.openedMemes = this.openedMemes || name == "meme"
    }

    edit(change, transform) {
        const area = this.messageArea
        const result = transform(area.value, area.selectionStart, area.selectionEnd)
        change({ message: result.text })
        area.value = result.text
        area.focus()
        area.setSelectionRange(result.start, result.end)
    }

    async searchGIFs(attrs) {
        const query = this.query.trim()
        if (!query || (this.search && this.search.busy)) return
        this.search = { id: this.search ? this.search.id + 1 : 0, query: query, busy: true, gifs: [], error: null }
        try {
            this.search.gifs = await attrs.searchGIFs(query)
        } catch (e) {
            this.search.error = e.message
        }
        this.search.busy = false
        m.redraw()
    }

    tabs(attrs) {
        const drafts = attrs.drafts
        return m(".editor-tabs", { role: "group", "aria-label": "Which email" }, attrs.emails.map(email => {
            const selected = email.name == drafts.selected
            return m("button.editor-tab", {
                key: email.name,
                "data-email": email.name,
                "aria-pressed": String(selected),
                onclick: () => { drafts.selected = email.name },
            },
                email.label,
                drafts.isCustomized(email.name) && m("span.customized-mark", { title: "Customized", role: "img", "aria-label": "customized" }, " ✏️"),
                drafts.isUnsaved(email.name) && m("span.unsaved-mark", { title: "Unsaved changes", role: "img", "aria-label": "unsaved changes" }, " ●"),
            )
        }))
    }

    emojiRow(id, onpick) {
        return m(".emoji-row", { id: id }, QUICK_EMOJI.map(emoji =>
            m("button.emoji-pick", { "data-emoji": emoji, "aria-label": "Use " + emoji, onclick: () => onpick(emoji) }, emoji),
        ))
    }

    subject(email, draft, change, hint) {
        return m(".editor-subject",
            m("label", m("span.editor-label", "Subject"),
                m("input#editor-subject", {
                    type: "text",
                    autocomplete: "off",
                    // The preview knows what the page has chosen but not yet sent.
                    placeholder: this.standardSubjects[email.name] || email.subject,
                    value: draft.subject,
                    oninput: (e) => change({ subject: e.target.value }),
                }),
            ),
            hint && m(".editor-hint", { "data-test": "subject-hint" }, hint),
        )
    }

    heading(email, draft, change) {
        return [
            m(".editor-heading",
                m("label.editor-emoji", m("span.editor-label", "Emoji"),
                    m("input#editor-emoji", {
                        type: "text",
                        autocomplete: "off",
                        placeholder: email.emoji,
                        value: draft.emoji,
                        oninput: (e) => change({ emoji: e.target.value }),
                    }),
                ),
                m("label.editor-headline", m("span.editor-label", "Headline"),
                    m("input#editor-headline", {
                        type: "text",
                        autocomplete: "off",
                        placeholder: email.headline,
                        value: draft.headline,
                        oninput: (e) => change({ headline: e.target.value }),
                    }),
                ),
            ),
            this.emojiRow("editor-quick-emoji", (emoji) => change({ emoji: emoji })),
        ]
    }

    message(draft, change) {
        const tool = (name, title, label, transform) =>
            m("button.tool", { "data-tool": name, title: title, "aria-label": title, onclick: () => this.edit(change, transform) }, label)
        return m(".editor-field",
            m("label.editor-label", { for: "editor-message" }, "Message"),
            m(".message-editor",
                m(".toolbar", { role: "toolbar", "aria-label": "Format the message" },
                    tool("bold", "Bold", m("b", "B"), wrapWith("**", "bold text")),
                    tool("italic", "Italic", m("i", "I"), wrapWith("_", "italic text")),
                    tool("link", "Link", "🔗", link),
                    tool("list", "List", "• List", list),
                    m("button.tool", {
                        "data-tool": "emoji",
                        title: "Emoji",
                        "aria-label": "Emoji",
                        "aria-expanded": String(this.pickingEmoji),
                        onclick: () => { this.pickingEmoji = !this.pickingEmoji },
                    }, "😀"),
                ),
                this.pickingEmoji && this.emojiRow("message-emoji", (emoji) => this.edit(change, insert(emoji))),
                m("textarea#editor-message", {
                    rows: 6,
                    placeholder: "Optional.  Goes at the top of the email.",
                    value: draft.message,
                    oncreate: (vnode) => { this.messageArea = vnode.dom },
                    oninput: (e) => change({ message: e.target.value }),
                }),
            ),
        )
    }

    gifs(attrs, draft, change) {
        const chosen = draft.gif
        return m(".editor-field",
            m("span.editor-label", "GIF"),
            chosen.url && m("#chosen-gif.chosen-gif",
                m("img", { src: chosen.url, alt: chosen.alt || "The chosen GIF" }),
                m(".chosen-gif-details",
                    m(".chosen-gif-alt", chosen.alt),
                    m("button#gif-remove.quiet", { onclick: () => change({ gif: noGIF() }) }, "Remove"),
                ),
            ),
            attrs.searchGIFs ? this.gifTabs(attrs, draft, change) : this.memeMaker(draft, change),
            m("label.editor-hint", { for: "gif-address" }, attrs.searchGIFs ? "Or paste a GIF's address" : "Paste a GIF's address"),
            m("input#gif-address", {
                type: "text",
                inputmode: "url",
                autocomplete: "off",
                autocapitalize: "off",
                placeholder: "https://",
                value: chosen.url,
                oninput: (e) => change({ gif: { ...noGIF(), url: e.target.value } }),
            }),
        )
    }

    gifTabs(attrs, draft, change) {
        // Both panels stay on the page, so that each keeps what was typed and found in it.
        const panel = (name, content) => m("", {
            id: "gif-panel-" + name,
            role: "tabpanel",
            "aria-labelledby": "gif-tab-" + name,
            hidden: name != this.gifTab,
        }, content)
        return [
            m(".gif-tabs", {
                role: "tablist",
                "aria-label": "Where the GIF comes from",
                onkeydown: (e) => {
                    const step = { ArrowLeft: -1, ArrowRight: 1 }[e.key]
                    if (!step) return
                    e.preventDefault()
                    const from = GIF_TABS.findIndex(tab => tab.name == this.gifTab)
                    const to = GIF_TABS[(from + step + GIF_TABS.length) % GIF_TABS.length]
                    this.openGIFTab(to.name)
                    document.getElementById("gif-tab-" + to.name).focus()
                },
            }, GIF_TABS.map(tab => m("button.gif-tab", {
                id: "gif-tab-" + tab.name,
                role: "tab",
                "aria-selected": String(tab.name == this.gifTab),
                "aria-controls": "gif-panel-" + tab.name,
                tabindex: tab.name == this.gifTab ? 0 : -1,
                onclick: () => this.openGIFTab(tab.name),
            }, tab.label))),
            panel("search", this.gifSearch(attrs, draft, change)),
            panel("meme", this.openedMemes && this.memeMaker(draft, change)),
        ]
    }

    memeMaker(draft, change) {
        return m(MemeMaker, { chosen: draft.gif.url, onuse: (gif) => change({ gif: gif }) })
    }

    gifSearch(attrs, draft, change) {
        const search = this.search
        return m("#gif-search",
            m("form.gif-form", { onsubmit: (e) => { e.preventDefault(); this.searchGIFs(attrs) } },
                m("input#gif-query", {
                    type: "text",
                    enterkeyhint: "search",
                    autocomplete: "off",
                    "aria-label": "Search GIFs and memes",
                    placeholder: "Search GIFs and memes",
                    maxLength: 50,
                    value: this.query,
                    oninput: (e) => { this.query = e.target.value },
                }),
                m("button#gif-go", { type: "submit", disabled: !!search && search.busy }, search && search.busy ? "Searching…" : "Search"),
            ),
            m(".gif-credits",
                m("a.giphy-mark", { href: "https://giphy.com", target: "_blank", rel: "noopener" },
                    m("img", { src: "/img/powered-by-giphy.png", alt: "Powered by GIPHY", width: 160 })),
                m("a.klipy-mark", { href: "https://klipy.com", target: "_blank", rel: "noopener" }, "Powered by KLIPY"),
            ),
            m("#gif-status", { role: "status" },
                search && search.error && m("#gif-error.editor-error", search.error),
                search && !search.busy && !search.error && search.gifs.length == 0 &&
                    m("#gif-none.editor-hint", `No GIFs for “${search.query}”.  Try other words.`),
            ),
            // The key gives each search a new element, so its results start scrolled to the top.
            search && search.gifs.length > 0 && [m("#gif-results.gif-results", { key: search.id }, search.gifs.map(gif =>
                m("button.gif-result", {
                    "aria-label": gif.alt || "GIF",
                    "aria-pressed": String(gif.image.url == draft.gif.url),
                    onclick: () => change({ gif: { url: gif.image.url, alt: gif.alt, width: gif.image.width, height: gif.image.height } }),
                }, m("img", { src: gif.thumbnail.url, alt: "", width: gif.thumbnail.width || undefined, height: gif.thumbnail.height || undefined })),
            ))],
        )
    }

    actions(attrs) {
        const drafts = attrs.drafts
        const name = drafts.selected
        const unsaved = drafts.isUnsaved(name)
        return [
            m(".editor-actions",
                m("button#editor-standard.quiet", {
                    disabled: attrs.busy || !(unsaved || drafts.isCustomized(name)),
                    onclick: () => attrs.onstandard(name),
                }, "Back to standard"),
                m("button#editor-save", { disabled: attrs.busy || !unsaved, onclick: () => attrs.onsave(name) }, "Save"),
            ),
            m("#editor-status", { role: "status" },
                unsaved ? "Unsaved changes" : drafts.isCustomized(name) ? "Customized and saved" : "This is the standard email"),
            m(".editor-hint", "Saved for this week only.  Emails Disco sends on its own use it too."),
        ]
    }

    view({ attrs }) {
        const name = attrs.drafts.selected
        const email = attrs.emails.find(email => email.name == name)
        const draft = attrs.drafts.get(name)
        const change = (fields) => attrs.drafts.change(name, fields)
        return m(".email-editor",
            this.tabs(attrs),
            m(".editor-columns",
                m(".editor-form",
                    this.subject(email, draft, change, attrs.subjectHint),
                    this.heading(email, draft, change),
                    this.message(draft, change),
                    this.gifs(attrs, draft, change),
                    this.actions(attrs),
                ),
                m(LivePreview, {
                    id: "editor-preview",
                    title: `Preview of the ${email.label} email`,
                    name: name,
                    draft: draft,
                    context: attrs.context,
                    preview: attrs.preview,
                    onshow: (shown) => { this.standardSubjects[shown.name] = shown.standardSubject },
                }),
            ),
        )
    }
}
