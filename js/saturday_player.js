import m from "mithril"

let data = window.DATA

const MAX_COUNT = 20

const signUpOpen = () => data.status == "open" || data.status == "game_on"
const savedCount = () => (data.you && data.you.count) || 0

// The count comes out of the address bar as soon as it's read, so a reload or a restored tab can't apply it again.
function takeLinkCount() {
    const url = new URL(window.location.href)
    const raw = url.searchParams.get("in")
    if (raw === null) return null
    url.searchParams.delete("in")
    window.history.replaceState(window.history.state, "", url)
    const count = /^[0-9]+$/.test(raw) ? parseInt(raw, 10) : 0
    return count >= 1 && count <= MAX_COUNT ? count : null
}

class SaturdayPlayer {
    oninit() {
        this.linkCount = takeLinkCount()
        this.busy = false
        this.failure = null
        this.autoSignUp = null
        this.wantsForm = false
        this.declined = false
        this.name = data.you ? data.you.name : ""
        this.email = data.you ? data.you.email : ""
        this.count = savedCount() || this.linkCount || 1

        if (this.linkCount && data.you && signUpOpen()) {
            const player = data.you
            const previous = savedCount()
            this.save(player, this.linkCount, () => { this.autoSignUp = { player, previous } })
        }
    }

    async save(player, count, then) {
        if (this.busy) return
        this.busy = true
        this.failure = null
        const fail = (text) => { this.failure = { text, retry: () => this.save(player, count, then) } }
        try {
            const response = await fetch("/saturday/" + data.guid, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ name: player.name, email: player.email, count }),
            })
            const text = await response.text()
            if (response.ok) {
                data = JSON.parse(text)
                this.name = data.you.name
                this.email = data.you.email
                this.count = data.you.count || 1
                this.wantsForm = false
                this.declined = data.you.count == 0
                // Once someone else has signed up here, there is nothing of the first player's left to undo.
                if (this.autoSignUp && this.autoSignUp.player.email.toLowerCase() != data.you.email.toLowerCase()) this.autoSignUp = null
                then && then()
            } else {
                fail(text)
            }
        } catch (e) {
            fail("Couldn't reach Disco. Check your connection.")
        }
        this.busy = false
        m.redraw()
    }

    showEmptyForm() {
        this.wantsForm = true
        this.failure = null
        this.name = ""
        this.email = ""
        this.count = this.linkCount || 1
    }

    // Opening the link signed this browser's player up, so someone else saying so has to undo that first.
    notMe() {
        if (!this.autoSignUp) return this.showEmptyForm()
        const { player, previous } = this.autoSignUp
        this.save(player, previous, () => {
            this.autoSignUp = null
            this.declined = false
            this.showEmptyForm()
        })
    }

    button(attrs, label) {
        return m("button", { type: "button", ...attrs, disabled: this.busy || !!attrs.disabled }, label)
    }

    header(tone, title) {
        return m("header.header", { class: tone },
            m("h1", title),
            data.status == "game_on" && m(".game-on", "Game on!"),
            m(".when", `Saturday ${data.gameDate} · ${data.gameTime}`),
        )
    }

    stepper() {
        return m(".stepper",
            this.button({ id: "fewer", class: "step", "aria-label": "One fewer", disabled: this.count <= 1, onclick: () => { this.count-- } }, "−"),
            m("output#count", { "aria-live": "polite" }, this.count),
            this.button({ id: "more", class: "step", "aria-label": "One more", disabled: this.count >= MAX_COUNT, onclick: () => { this.count++ } }, "+"),
        )
    }

    roster() {
        const names = data.players.map(p => p.count > 1 ? `${p.name} (${p.count})` : p.name)
        const last = names.pop()
        return m(".roster",
            m("#total", `${data.total} in so far`),
            m("#players", last === undefined ? "No one's signed up yet" : (names.length ? `${names.join(", ")} and ${last}` : last)),
        )
    }

    errorBanner() {
        if (!this.failure) return null
        return m("#error-banner.error", { role: "alert" },
            m("#error-text", this.failure.text),
            this.button({ id: "retry", onclick: this.failure.retry }, "Try again"),
        )
    }

    closed() {
        const noGame = data.status == "no_game"
        return [
            this.header("closed", noGame ? "No game this week" : "No sign-up needed"),
            m(".body",
                m("p#closed-message.prompt", noGame ?
                    "There's no game this week. See you next time!" :
                    "No sign-up needed this week. Just show up if game on goes out."),
            ),
        ]
    }

    form() {
        return [
            this.header("asking", "🥏 Who's in?"),
            m(".body",
                this.errorBanner(),
                m("form", {
                    onsubmit: (e) => {
                        e.preventDefault()
                        this.save({ name: this.name, email: this.email }, this.count)
                    },
                },
                    m("input#name", {
                        type: "text", required: true, maxLength: 100, autocomplete: "name",
                        placeholder: "Your name", "aria-label": "Your name",
                        value: this.name, oninput: (e) => { this.name = e.target.value },
                    }),
                    m("input#email", {
                        type: "email", required: true, autocomplete: "email",
                        placeholder: "Your email", "aria-label": "Your email",
                        value: this.email, oninput: (e) => { this.email = e.target.value },
                    }),
                    m("p.prompt", "How many, counting you?"),
                    this.stepper(),
                    this.button({ id: "count-in", type: "submit", class: "go" }, this.count > 1 ? "Count us in" : "Count me in"),
                ),
                this.roster(),
            ),
        ]
    }

    signedIn() {
        const firstName = data.you.name.split(" ")[0]
        return [
            this.header("in", `🎉 You're in, ${firstName}!`),
            m(".body",
                this.errorBanner(),
                m("p.prompt", "Bringing more? Tap to change."),
                this.stepper(),
                this.count != data.you.count && this.button({ id: "update", class: "go", onclick: () => this.save(data.you, this.count) }, "Update"),
                m(".links",
                    this.button({ id: "cant-make-it", class: "link", onclick: () => this.save(data.you, 0) }, "I can't make it"),
                    m("span", { "aria-hidden": "true" }, "·"),
                    this.button({ id: "not-me", class: "link", onclick: () => this.notMe() }, `Not ${firstName}?`),
                ),
                this.roster(),
            ),
        ]
    }

    out() {
        return [
            this.header("asking", "👋 Maybe next time"),
            m(".body",
                this.errorBanner(),
                m("p#out-message.prompt", "Thanks for letting us know."),
                this.button({ id: "back-in", class: "go", onclick: () => { this.wantsForm = true; this.failure = null } }, "Actually, I can make it"),
                this.roster(),
            ),
        ]
    }

    view() {
        let screen = "form"
        if (!signUpOpen()) screen = "closed"
        else if (!this.wantsForm && this.declined) screen = "out"
        else if (!this.wantsForm && savedCount() > 0) screen = "signedIn"
        return m("#card", { "data-view": screen, "data-busy": String(this.busy) }, this[screen]())
    }
}

m.mount(document.querySelector("#player-page"), SaturdayPlayer)
