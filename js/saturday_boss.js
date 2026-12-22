import m from "mithril"
import { EmailAddress } from "./email.js"
import { BossPage } from "./boss_page.js"
import { emailFrame } from "./email_editor.js"

class SaturdayBoss extends BossPage {
    constructor() {
        super("/saturday/" + window.DATA.bossGuid, window.DATA)
        this.openPlayers = {}
        this.countEdits = {}
        this.delayHours = "2"
        this.newPlayerAddress = ""
        this.newPlayerCount = "1"
        this.confirmingReset = false
    }

    answer(commandType) {
        this.send(this.answers()[commandType], { commandType: commandType, state: this.data.state })
    }

    // Denying no game sends nothing.
    answers() {
        return { game_on: { approve: "game_on", deny: "no_game" }, no_game: { approve: "no_game" } }[this.data.ask]
    }

    delay() {
        const hours = parseInt(this.delayHours, 10)
        this.act({ commandType: "delay", state: this.data.state, hours: isNaN(hours) ? 0 : hours })
    }

    setCount(address, participant) {
        const key = address.address.toLowerCase()
        const parsed = parseInt(key in this.countEdits ? this.countEdits[key] : participant.count, 10)
        this.act({
            commandType: "set_count",
            emailAddress: address.string,
            count: isNaN(parsed) ? -1 : parsed,
        }, () => { delete this.countEdits[address.address.toLowerCase()] })
    }

    addPlayer() {
        const parsed = parseInt(this.newPlayerCount, 10)
        this.act({
            commandType: "set_count",
            emailAddress: this.newPlayerAddress.trim(),
            count: isNaN(parsed) ? -1 : parsed,
        }, () => {
            this.newPlayerAddress = ""
            this.newPlayerCount = "1"
        })
    }

    reset() {
        this.act({ commandType: "reset" }, () => {
            this.confirmingReset = false
            this.drafts.discardEdits()
            this.openPlayers = {}
            this.countEdits = {}
        })
    }

    button(id, label, onclick, classes, disabled) {
        return m("button", { id: id, class: classes, disabled: this.busy || !!disabled, onclick: onclick }, label)
    }

    emailSent(id, name, verb) {
        const preview = this.data.previews[name]
        return super.emailSent(id, name, verb, (email) => m(".preview", { id: "preview-" + id },
            this.drafts.isUnsaved(name) && m(".hint", "Without your unsaved changes:"),
            m(".preview-subject", "Subject: " + preview.subject),
            emailFrame(preview.html, `The ${email.label} email`),
        ))
    }

    staleAdvice() {
        if (!this.error || this.error.status != 409 || !this.error.text.includes("out of date")) return null
        return m(".reload",
            "Another action, or the clock, has moved the week on.",
            m("button#reload", { onclick: () => location.reload() }, "Reload the page"),
        )
    }

    thisSaturday() {
        const recommendation = this.data.recommendation
        const forecast = this.data.forecast
        return m("section#this-saturday",
            m("h2", "This Saturday"),
            m("#game-when", `${this.data.gameDate} at ${this.data.gameTime}`),
            recommendation.hasForecast ?
                m("#forecast.forecast",
                    m("#forecast-emoji.emoji", forecast.ShortForecastEmoji),
                    m(".forecast-details",
                        m("#forecast-short", forecast.shortForecast),
                        m("#forecast-temperature", `${forecast.temperature}°${forecast.temperatureUnit}`),
                        m("#forecast-wind", `Wind ${forecast.windSpeed}`),
                        m("#forecast-precipitation", `${forecast.ProbabilityOfPrecipitation}% chance of precipitation`),
                    ),
                ) :
                m("#forecast.forecast.none", "No forecast yet"),
            m("#recommendation.banner", {
                class: recommendation.poll ? "poll" : (recommendation.hasForecast ? "fine" : "unknown"),
                "data-poll": String(recommendation.poll),
            }, recommendation.text),
        )
    }

    whatsNext() {
        const answers = this.answers()
        return m("section#whats-next-section",
            m("h2", "What's next"),
            m("#whats-next", this.data.whatsNext),
            this.data.ask && this.data.allowed.approve && m("#ask",
                this.emailSent("approve", answers.approve, "Approve sends"),
                answers.deny ?
                    this.emailSent("deny", answers.deny, "Deny sends") :
                    m("#sends-deny.email-sent", "Deny sends nothing and pauses Disco for the week."),
                m(".button-row",
                    this.button("approve", "Approve", () => this.answer("approve")),
                    this.button("deny", "Deny", () => this.answer("deny"), "red"),
                ),
                m(".button-row.delay-row",
                    this.button("delay", "Delay", () => this.delay(), "blue"),
                    m("input#delay-hours", {
                        type: "number",
                        min: 1,
                        inputmode: "numeric",
                        value: this.delayHours,
                        oninput: (e) => { this.delayHours = e.target.value },
                    }),
                    m("span", "hours"),
                ),
            ),
        )
    }

    runPoll() {
        if (!this.data.allowed.runPoll) return null
        return m("section#run-poll-section",
            m("h2", "Run a poll"),
            m("p.hint", "Sends the invitation to the list now, and Disco starts counting replies."),
            this.emailSent("poll", "invitation", "Sends"),
            m(".button-row",
                this.button("run-poll", "Run a poll", () => this.send("invitation", { commandType: "run_poll" })),
            ),
        )
    }

    player(participant) {
        const address = EmailAddress.fromEmail(participant.address)
        const key = address.address.toLowerCase()
        const open = !!this.openPlayers[key]
        const edit = key in this.countEdits ? this.countEdits[key] : String(participant.count)
        return m(".player", { key: key, "data-test": "player", "data-address": address.address },
            m(".player-header",
                m(".player-who",
                    m(".player-name", { "data-test": "name" }, address.fullName),
                    m(".player-address", { "data-test": "address" }, address.address),
                ),
                m(".player-count", { "data-test": "count" }, participant.count),
            ),
            m(".player-controls",
                m("input.count-input", {
                    "data-test": "count-input",
                    type: "number",
                    min: 0,
                    inputmode: "numeric",
                    value: edit,
                    oninput: (e) => { this.countEdits[key] = e.target.value },
                }),
                this.button(null, "Set", () => this.setCount(address, participant), "set-count"),
                participant.emails.length > 0 && m("button.replies-toggle", {
                    "data-test": "replies-toggle",
                    "aria-expanded": String(open),
                    onclick: () => { this.openPlayers[key] = !open },
                }, `${open ? "Hide" : "Show"} replies (${participant.emails.length})`),
            ),
            open && m(".replies", { "data-test": "replies" },
                participant.emails.map(email => m(".reply",
                    m(".reply-meta", email.date ? `${email.from} · ${email.date}` : email.from),
                    m(".reply-subject", email.subject),
                    m(".reply-text", email.text),
                )),
            ),
        )
    }

    players() {
        if (!this.data.poll) return null
        const newAddress = this.newPlayerAddress.trim()
        const addressIsValid = newAddress.length > 0 && EmailAddress.fromEmail(newAddress).isValid
        return m("section#players-section",
            m("h2", "Players"),
            m("#total", { class: this.data.hasQuorum ? "quorum" : "", "data-has-quorum": String(this.data.hasQuorum) },
                m("span#total-count", this.data.total), ` of ${this.data.quorum} needed`,
                this.data.hasQuorum && " - we have quorum",
            ),
            this.data.participants.length == 0 && m("#no-players", "Nobody has replied yet."),
            this.data.participants.map(p => this.player(p)),
            this.data.allowed.setCount && m("#add-player-form",
                m("h3", "Add a player"),
                m("input#new-player-address", {
                    type: "text",
                    placeholder: "Name <player@example.com>",
                    autocapitalize: "off",
                    value: this.newPlayerAddress,
                    oninput: (e) => { this.newPlayerAddress = e.target.value },
                }),
                m(".button-row",
                    m("input#new-player-count", {
                        type: "number",
                        min: 0,
                        inputmode: "numeric",
                        value: this.newPlayerCount,
                        oninput: (e) => { this.newPlayerCount = e.target.value },
                    }),
                    this.button("add-player", "Add", () => this.addPlayer(), "", !addressIsValid),
                ),
                newAddress.length > 0 && !addressIsValid && m(".validation-error", "That doesn't look like an e-mail address"),
            ),
        )
    }

    // Sending an email now is the command of the same name.
    sendNowCard(id, title, name) {
        return m(".card", { id: id + "-card" },
            m("h3", title),
            this.emailSent(id, name, "Sends"),
            m(".button-row", this.button(id, title, () => this.send(name, { commandType: name }), id == "no-game" ? "red" : "")),
        )
    }

    badger() {
        if (!this.data.allowed.badger) return null
        return m("section#badger-section",
            m("h2", "Badger"),
            m("p.hint", "Emails the list a last call for players.  Send it as often as you like; it doesn't change what Disco does next."),
            this.emailSent("badger", "badger", "Sends"),
            m(".button-row", this.button("send-badger", "Send a badger", () => this.send("badger", { commandType: "badger" }))),
            this.data.lastBadgerAt && m("#last-badger", "Last sent " + this.data.lastBadgerAt),
        )
    }

    always() {
        return m("section#always-section",
            m("h2", "Any time"),
            this.data.allowed.gameOn && this.sendNowCard("game-on", "Game on now", "game_on"),
            this.data.allowed.noGame && this.sendNowCard("no-game", "No game now", "no_game"),
            this.data.allowed.pause && m(".card",
                m("p.hint", "No further automatic e-mails this week" + (this.data.poll ? ", though replies keep being counted." : ".")),
                m(".button-row", this.button("pause", "Pause Disco this week", () => this.act({ commandType: "pause" }), "blue")),
            ),
            this.data.allowed.reset && m(".card",
                this.confirmingReset ?
                    m("#reset-confirm",
                        m("p.bold", "Really wipe this week?"),
                        m(".button-row",
                            this.button("reset-confirm-yes", "Confirm", () => this.reset(), "red"),
                            this.button("reset-cancel", "Cancel", () => { this.confirmingReset = false }),
                        ),
                    ) :
                    m(".button-row", this.button("reset", "Reset", () => { this.confirmingReset = true }, "red")),
            ),
        )
    }

    view() {
        return m("#page", { "data-busy": String(this.busy) },
            this.errorBanner(this.staleAdvice()),
            m("h1", "🪩 ", m("span.green", "Saturday Disco")),
            this.thisSaturday(),
            this.whatsNext(),
            this.runPoll(),
            this.emailsSection(this.data, (name, draft) => this.previewDraft(name, draft)),
            this.players(),
            this.badger(),
            this.always(),
        )
    }
}

m.mount(document.querySelector("#content"), SaturdayBoss)
