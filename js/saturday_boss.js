import m from "mithril"
import { EmailAddress } from "./email.js"

let data = window.DATA

const askPreviewKey = { game_on: "gameOn", no_game: "noGame" }

class SaturdayBoss {
    oninit() {
        this.busy = false
        this.error = null
        this.messages = { ask: "", poll: "", gameOn: "", noGame: "", badger: "" }
        this.openPreviews = {}
        this.openPlayers = {}
        this.countEdits = {}
        this.delayHours = "2"
        this.newPlayerAddress = ""
        this.newPlayerCount = "1"
        this.confirmingReset = false
    }

    async act(command, onSuccess) {
        if (this.busy) return
        this.busy = true
        this.error = null
        m.redraw()
        try {
            const response = await fetch("/saturday/" + data.bossGuid, {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify(command),
            })
            const text = await response.text()
            if (response.ok) {
                data = JSON.parse(text)
                onSuccess && onSuccess()
            } else {
                this.error = { status: response.status, text: text }
            }
        } catch (e) {
            this.error = { status: 0, text: "Couldn't reach Disco: " + e.message }
        }
        this.busy = false
        m.redraw()
    }

    answerAsk(commandType, extra) {
        this.act({
            commandType: commandType,
            state: data.state,
            message: this.messages.ask,
            ...extra,
        }, () => { this.messages.ask = "" })
    }

    delay() {
        const hours = parseInt(this.delayHours, 10)
        this.answerAsk("delay", { hours: isNaN(hours) ? 0 : hours })
    }

    sendNow(commandType, key) {
        this.act({ commandType: commandType, message: this.messages[key] }, () => { this.messages[key] = "" })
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
            this.messages = { ask: "", poll: "", gameOn: "", noGame: "", badger: "" }
            this.openPlayers = {}
            this.countEdits = {}
        })
    }

    button(id, label, onclick, classes, disabled) {
        return m("button", { id: id, class: classes, disabled: this.busy || !!disabled, onclick: onclick }, label)
    }

    messageBox(id, key) {
        return m("textarea.message-box", {
            id: id,
            rows: 3,
            maxLength: 1000,
            placeholder: "Optional message, sent at the top of the email",
            value: this.messages[key],
            oninput: (e) => { this.messages[key] = e.target.value },
        })
    }

    preview(key, preview, label) {
        if (!preview) return null
        const open = !!this.openPreviews[key]
        return [
            m("button.preview-toggle", {
                id: "toggle-preview-" + key,
                "aria-expanded": String(open),
                onclick: () => { this.openPreviews[key] = !open },
            }, (open ? "Hide " : "Show ") + label),
            open && m(".preview", { id: "preview-" + key },
                m(".preview-subject", "Subject: " + preview.subject),
                m("iframe.preview-body", {
                    title: label,
                    sandbox: "",
                    srcdoc: `<!doctype html><meta charset="utf-8"><body style="margin:0;background:#e9efeb">${preview.html}</body>`,
                }),
            ),
        ]
    }

    errorBanner() {
        if (!this.error) return null
        const stale = this.error.status == 409 && this.error.text.includes("out of date")
        return m("#error-banner.banner.error", { role: "alert" },
            m("#error-text", this.error.text),
            stale && m(".reload",
                "Another action, or the clock, has moved the week on.",
                m("button#reload", { onclick: () => location.reload() }, "Reload the page"),
            ),
        )
    }

    thisSaturday() {
        const recommendation = data.recommendation
        const forecast = data.forecast
        return m("section#this-saturday",
            m("h2", "This Saturday"),
            m("#game-when", `${data.gameDate} at ${data.gameTime}`),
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
        const key = askPreviewKey[data.ask]
        return m("section#whats-next-section",
            m("h2", "What's next"),
            m("#whats-next", data.whatsNext),
            data.ask && data.allowed.approve && m("#ask",
                this.messageBox("ask-message", "ask"),
                this.preview("ask", data.previews[key], "the email Approve sends"),
                m(".button-row",
                    this.button("approve", "Approve", () => this.answerAsk("approve")),
                    this.button("deny", "Deny", () => this.answerAsk("deny"), "red"),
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
        if (!data.allowed.runPoll) return null
        return m("section#run-poll-section",
            m("h2", "Run a poll"),
            m("p.hint", "Sends the invitation to the list now, and Disco starts counting replies."),
            this.messageBox("poll-message", "poll"),
            this.preview("poll", data.previews.invitation, "the invitation"),
            m(".button-row",
                this.button("run-poll", "Run a poll", () => this.act({
                    commandType: "run_poll",
                    message: this.messages.poll,
                }, () => { this.messages.poll = "" })),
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
        if (!data.poll) return null
        const newAddress = this.newPlayerAddress.trim()
        const addressIsValid = newAddress.length > 0 && EmailAddress.fromEmail(newAddress).isValid
        return m("section#players-section",
            m("h2", "Players"),
            m("#total", { class: data.hasQuorum ? "quorum" : "", "data-has-quorum": String(data.hasQuorum) },
                m("span#total-count", data.total), ` of ${data.quorum} needed`,
                data.hasQuorum && " - we have quorum",
            ),
            data.participants.length == 0 && m("#no-players", "Nobody has replied yet."),
            data.participants.map(p => this.player(p)),
            data.allowed.setCount && m("#add-player-form",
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

    sendNowCard(id, title, commandType, key, previewKey, previewLabel) {
        return m(".card", { id: id + "-card" },
            m("h3", title),
            this.messageBox(id + "-message", key),
            this.preview(key, data.previews[previewKey], previewLabel),
            m(".button-row", this.button(id, title, () => this.sendNow(commandType, key), id == "no-game" ? "red" : "")),
        )
    }

    badger() {
        if (!data.allowed.badger) return null
        return m("section#badger-section",
            m("h2", "Badger"),
            m("p.hint", "Emails the list that we're still short.  Send it as often as you like; it doesn't change what Disco does next."),
            this.messageBox("badger-message", "badger"),
            this.preview("badger", data.previews.badger, "the badger email"),
            m(".button-row", this.button("send-badger", "Send a badger", () => this.sendNow("badger", "badger"))),
            data.lastBadgerAt && m("#last-badger", "Last sent " + data.lastBadgerAt),
        )
    }

    always() {
        return m("section#always-section",
            m("h2", "Any time"),
            data.allowed.gameOn && this.sendNowCard("game-on", "Game on now", "game_on", "gameOn", "gameOn", "the game-on email"),
            data.allowed.noGame && this.sendNowCard("no-game", "No game now", "no_game", "noGame", "noGame", "the no-game email"),
            data.allowed.pause && m(".card",
                m("p.hint", "No further automatic e-mails this week" + (data.poll ? ", though replies keep being counted." : ".")),
                m(".button-row", this.button("pause", "Pause Disco this week", () => this.act({ commandType: "pause" }), "blue")),
            ),
            data.allowed.reset && m(".card",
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
            this.errorBanner(),
            m("h1", "🪩 ", m("span.green", "Saturday Disco")),
            this.thisSaturday(),
            this.whatsNext(),
            this.runPoll(),
            this.players(),
            this.badger(),
            this.always(),
        )
    }
}

m.mount(document.querySelector("#content"), SaturdayBoss)
