import m from "mithril"

const MEMEGEN = "https://api.memegen.link"
const DRAW_DELAY = 500
const THUMBNAIL_WIDTH = 200
// Memegen draws each thumbnail for us, so the grid only asks for more as the boss scrolls to them.
const PAGE = 30
const STILL_WIDTH = 600
// An animated meme weighs about ten times what a still one does.
const ANIMATED_WIDTH = 480
const MAX_LINE_LENGTH = 150

const ESCAPES = {
    "_": "__", "-": "--", " ": "_", "\n": "~n", "?": "~q", "&": "~a", "%": "~p",
    "#": "~h", "/": "~s", "\\": "~b", "<": "~l", ">": "~g", "\"": "''",
}

function escapeLine(line) {
    const text = line.trim()
    if (!text) return "_"
    const escaped = encodeURIComponent(text.replace(/[_\- \n?&%#/\\<>"]/g, character => ESCAPES[character]))
    // Browsers resolve a lone "." or ".." as a step in the path; the "_" is a space that nobody sees.
    return /^\.{1,2}$/.test(escaped) ? escaped + "_" : escaped
}

function memeURL(template, lines, animated) {
    const [extension, width] = animated ? ["gif", ANIMATED_WIDTH] : ["jpg", STILL_WIDTH]
    return `${MEMEGEN}/images/${template.id}/${lines.map(escapeLine).join("/")}.${extension}?width=${width}`
}

function matches(template, filter) {
    const text = [template.name, ...template.keywords].join(" ").toLowerCase()
    return filter.toLowerCase().split(/\s+/).every(word => text.includes(word))
}

// `onuse` gets the finished meme as a GIF for the draft, and `chosen` is the address of the one the draft has.
export class MemeMaker {
    oninit() {
        this.templates = null
        this.failed = false
        this.filter = ""
        this.shown = PAGE
        this.template = null
        this.words = []
        this.animated = false
        this.requested = null
        this.drawn = null
        this.undrawable = null
        this.load()
    }

    onremove() {
        clearTimeout(this.timer)
    }

    async load() {
        this.failed = false
        try {
            const response = await fetch(MEMEGEN + "/templates/")
            if (!response.ok) throw new Error(response.statusText)
            this.templates = await response.json()
        } catch (e) {
            this.failed = true
        }
        m.redraw()
    }

    lines() {
        return Array.from({ length: this.template.lines }, (_, i) => this.words[i] || "")
    }

    url() {
        return memeURL(this.template, this.lines(), this.animated)
    }

    draw(delay) {
        clearTimeout(this.timer)
        this.timer = setTimeout(() => {
            this.requested = this.url()
            this.undrawable = null
            m.redraw()
        }, delay)
    }

    pick(template) {
        this.template = template
        this.draw(0)
    }

    alt() {
        const words = this.lines().map(line => line.trim()).filter(Boolean).join(" / ")
        return words ? `${this.template.name}: ${words}` : this.template.name
    }

    templateGrid() {
        const found = this.templates.filter(template => matches(template, this.filter.trim()))
        return [
            m("input#meme-filter", {
                type: "text",
                autocomplete: "off",
                "aria-label": "Find a meme by name",
                placeholder: "Find a meme by name",
                value: this.filter,
                oninput: (e) => {
                    this.filter = e.target.value
                    this.shown = PAGE
                    if (this.grid) this.grid.scrollTop = 0
                },
            }),
            m("div", { role: "status" },
                found.length == 0 && m("#meme-none.editor-hint", `No memes called “${this.filter.trim()}”.  Try other words.`)),
            found.length > 0 && m("#meme-templates.gif-results", {
                oncreate: (vnode) => { this.grid = vnode.dom },
                onremove: () => { this.grid = null },
                onscroll: (e) => {
                    const { scrollTop, clientHeight, scrollHeight } = e.target
                    if (this.shown < found.length && scrollHeight - scrollTop - clientHeight < clientHeight) this.shown += PAGE
                    else e.redraw = false
                },
            }, found.slice(0, this.shown).map(template =>
                m("button.gif-result.meme-template", {
                    key: template.id,
                    title: template.name,
                    "aria-label": template.name,
                    "aria-pressed": String(template === this.template),
                    onclick: () => this.pick(template),
                }, m("img", { src: `${MEMEGEN}/images/${template.id}.jpg?width=${THUMBNAIL_WIDTH}`, alt: "" })),
            )),
        ]
    }

    captions() {
        const examples = this.template.example.text
        return [
            m("#meme-name.editor-label", this.template.name),
            this.lines().map((line, i) => m("input.meme-line", {
                type: "text",
                autocomplete: "off",
                maxLength: MAX_LINE_LENGTH,
                "aria-label": `Line ${i + 1} of ${this.template.lines}`,
                placeholder: examples[i] ? "Such as: " + examples[i] : `Line ${i + 1}`,
                value: line,
                oninput: (e) => {
                    this.words[i] = e.target.value
                    this.draw(DRAW_DELAY)
                },
            })),
            m("label.meme-animated",
                m("input#meme-animated", {
                    type: "checkbox",
                    checked: this.animated,
                    onchange: (e) => {
                        this.animated = e.target.checked
                        this.draw(0)
                    },
                }),
                "Animated"),
        ]
    }

    preview(attrs) {
        const url = this.url()
        const ready = this.drawn && this.drawn.url == url
        const undrawable = this.undrawable == url
        return [
            this.requested && m("img#meme-preview", {
                class: ready ? "" : "stale",
                src: this.requested,
                alt: "Preview of the meme",
                onload: (e) => { this.drawn = { url: this.requested, width: e.target.naturalWidth, height: e.target.naturalHeight } },
                onerror: () => { this.undrawable = this.requested },
            }),
            m("#meme-status", { role: "status" },
                undrawable ? m("#meme-undrawable.editor-error", "Memegen couldn't draw that. Change the words, or try again later.") :
                    !ready && m(".editor-hint", "Drawing the meme…")),
            m("button#meme-use", {
                disabled: !ready || attrs.chosen == url,
                onclick: () => attrs.onuse({ url: url, alt: this.alt(), width: this.drawn.width, height: this.drawn.height }),
            }, "Use this meme"),
        ]
    }

    view({ attrs }) {
        return m("#meme-maker",
            this.failed ?
                m("#meme-failed", { role: "alert" },
                    m(".editor-error", "The memes couldn't be loaded from Memegen."),
                    m("button#meme-retry.quiet", { onclick: () => { this.load() } }, "Try again")) :
                this.templates ? this.templateGrid() : m(".editor-hint", { role: "status" }, "Loading the memes…"),
            this.template && m("#meme-editor", this.captions(), this.preview(attrs)),
            m("a.meme-credit", { href: "https://memegen.link", target: "_blank", rel: "noopener" }, "Memes by Memegen"),
        )
    }
}
