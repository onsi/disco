import m from "mithril"
import { LunchtimeCell, ClassForCount } from "./lunchtime_cell.js"
import { EmailAddress } from "./email.js"
import { BossPage } from "./boss_page.js"
import { LivePreview } from "./email_editor.js"

const allGames = ["A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P"]

const messages = {
    "Invite": { commandType: "admin_invite", email: "invitation" },
    "No Invite": { commandType: "admin_no_invite", email: "no_invitation" },
    "Badger": { commandType: "admin_badger", email: "badger" },
    "Game On": { commandType: "admin_game_on", email: "game_on" },
    "No Game": { commandType: "admin_no_game", email: "no_game" },
}

function withAddresses(data) {
    data.historicalParticipants = data.historicalParticipants ? data.historicalParticipants.map(e => EmailAddress.fromEmail(e)) : []
    data.participants.forEach(p => {
        p.address = EmailAddress.fromEmail(p.address)
        let i = data.historicalParticipants.findIndex(e => e.equals(p.address))
        if (i == -1) {
            data.historicalParticipants.push(p.address)
        } else {
            data.historicalParticipants[i] = p.address
        }
    })
    return data
}

class LunchtimeBoss extends BossPage {
    constructor() {
        super("/lunchtime/" + window.DATA.bossGuid, withAddresses(window.DATA))
        this.version = 0
        this.succeeded = null
        this.selectedMessage = null
        this.resetGameChoice()
    }

    receive(data) {
        super.receive(withAddresses(data))
        this.version++
    }

    async act(command, onSuccess) {
        this.succeeded = null
        const editing = command.commandType == "set_games" ? null : this.currentParticipant
        return super.act(command, () => {
            if (editing) this.keepEditing(editing)
            onSuccess && onSuccess()
        })
    }

    // Fresh data would otherwise drop the games the boss has picked for a player but not submitted.
    keepEditing(participant) {
        const i = this.data.participants.findIndex(p => p.address.equals(participant.address))
        if (i == -1) {
            this.data.participants.push(participant)
        } else {
            this.data.participants[i] = participant
        }
    }

    resetGameChoice() {
        this.gameOnGameKey = this.data.gameOnGameKey
        this.gameOnAdjustedTime = this.data.gameOnAdjustedTime
    }

    get gameChoice() {
        return { gameOnGameKey: this.gameOnGameKey, gameOnAdjustedTime: this.gameOnAdjustedTime }
    }

    get previewContext() {
        return JSON.stringify([this.version, this.gameChoice])
    }

    get showInvite() {
        return this.data.state == "pending" || this.data.state == "no_invite_sent"
    }

    get showNoInvite() {
        return this.data.state == "pending"
    }

    get showBadger() {
        return this.data.state == "invite_sent"
    }

    get showGameOn() {
        return this.data.state == "invite_sent" || this.data.state == "no_game_sent" || this.data.state == "no_invite_sent"
    }

    get showNoGame() {
        return this.data.state == "invite_sent" || this.data.state == "game_on_sent" || this.data.state == "no_invite_sent" || this.data.state == "reminder_sent"
    }

    playersForGame(key) {
        return this.data.participants.filter(p => p.gameKeys.includes(key)).map(p => p.address.fullName)
    }

    countForGame(key) {
        return this.playersForGame(key).length
    }

    get currentParticipant() {
        if (!this.currentParticipantEmailIsValid) return null
        let p = this.data.participants.find(p => p.address.equals(this.currentParticipantEmail))
        if (!p) {
            p = { gameKeys: [] }
            this.data.participants.push(p)
        }
        p.address = this.currentParticipantEmail
        return p
    }

    game(key) {
        return this.data.games.find(g => g.key == key)
    }

    selectedByCurrentParticipant(key) {
        if (!this.currentParticipant) return false
        return this.currentParticipant.gameKeys.includes(key)
    }

    toggleGameForCurrentPlayer(key) {
        let p = this.currentParticipant
        if (!p) return
        let i = p.gameKeys.indexOf(key)
        if (i >= 0) {
            p.gameKeys.splice(i, 1)
        } else {
            p.gameKeys.push(key)
        }
    }

    toggleSelectedMessage(message) {
        this.selectedMessage = (this.selectedMessage == message) ? null : message
    }

    get showMessageSendForm() {
        return !!this.selectedMessage
    }

    get enableMessageSendButton() {
        if (this.busy) return false
        if (this.selectedMessage == "Game On") return !!this.gameOnGameKey
        return this.showMessageSendForm
    }

    get showGamePicker() {
        return this.selectedMessage == "Game On"
    }

    get historicalParticipants() {
        return this.data.historicalParticipants
    }

    get currentParticipantEmailIsValid() {
        if (!this.currentParticipantEmail) return false
        return this.currentParticipantEmail.hasExplicitName && this.currentParticipantEmail.isValid
    }

    get currentParticipantEmailIsNew() {
        if (!this.currentParticipantEmail) return false
        if (this.historicalParticipants.some(e => e.equals(this.currentParticipantEmail))) return false
        return this.currentParticipantEmailIsValid
    }

    sendMessage() {
        const { commandType, email } = messages[this.selectedMessage]
        this.send(email, { commandType: commandType, ...this.gameChoice }, () => {
            this.selectedMessage = null
            this.succeeded = "send"
            this.resetGameChoice()
        })
    }

    submitGames() {
        this.act({ commandType: "set_games", participant: this.currentParticipant }, () => {
            this.currentParticipantEmail = null
            this.succeeded = "set-games"
        })
    }

    emailToSend() {
        const name = messages[this.selectedMessage].email
        return this.emailSent("message", name, "Sends", (email) => m(LivePreview, {
            id: "preview-message",
            title: `The ${email.label} email`,
            name: name,
            draft: this.drafts.get(name),
            context: this.previewContext,
            preview: (name, draft) => this.previewDraft(name, draft, this.gameChoice),
        }))
    }

    dayCell(key) {
        return m(LunchtimeCell, {
            game: this.game(key),
            players: this.playersForGame(key),
            selected: this.selectedByCurrentParticipant(key),
            onclick: () => {
                if (this.currentParticipantEmailIsValid) {
                    this.toggleGameForCurrentPlayer(key)
                } else {
                    document.querySelector("#participant-address").focus()
                }
            },
        })
    }

    view() {
        let currentStateMessage = ""
        if (this.data.gameOnGameKey) {
            let winner = this.data.games.find(g => g.key == this.data.gameOnGameKey)
            currentStateMessage = `Game at: ${winner.day} at ${this.data.gameOnAdjustedTime ? this.data.gameOnAdjustedTime : winner.time}`
        }
        return m("#page",
            this.errorBanner(),
            m("h2", "🅱️ ", m("span.green", "Lunchtime"), " (week of ", this.data.weekOf, ")"),
            m("h3", "Current State: ", m("span.bold.green", this.data.state.toUpperCase()), m("span.bold", ` `)),
            this.data.gameOnGameKey && m("h3", `Game On: ${this.data.gameOnGameFullStartTime}`),
            m("h3", "Send a Message"),
            // a row of buttons to select the kind of message to send
            m(".info", "I want to..."),
            m(".button-row",
                this.showInvite && m("button#invite", {
                    class: this.selectedMessage && this.selectedMessage != "Invite" ? "dim" : "",
                    onclick: () => this.toggleSelectedMessage("Invite")
                }, "Send the Invite"),
                this.showNoInvite && m("button.red#no-invite", {
                    class: this.selectedMessage && this.selectedMessage != "No Invite" ? "dim" : "",
                    onclick: () => this.toggleSelectedMessage("No Invite")
                }, "Send the NO Invite"),
                this.showBadger && m("button.blue#badger", {
                    class: this.selectedMessage && this.selectedMessage != "Badger" ? "dim" : "",
                    onclick: () => this.toggleSelectedMessage("Badger")
                }, "Send a Badger"),
                this.showGameOn && m("button#game-on", {
                    class: this.selectedMessage && this.selectedMessage != "Game On" ? "dim" : "",
                    onclick: () => this.toggleSelectedMessage("Game On")
                }, "Send Game On"),
                this.showNoGame && m("button.red#no-game", {
                    class: this.selectedMessage && this.selectedMessage != "No Game" ? "dim" : "",
                    onclick: () => this.toggleSelectedMessage("No Game")
                }, "Send No Game"),
            ),

            this.showGamePicker && m(".info.bold", "Choose the winning game:"),
            this.showGamePicker && m(".button-row",
                this.data.games.map(game => {
                    let count = this.countForGame(game.key)
                    return m(".game-option", {
                        id: "game-option-" + game.key,
                        onclick: () => this.gameOnGameKey = game.key,
                        class: ClassForCount(count) + (this.gameOnGameKey == game.key ? " selected" : ""),
                    },
                        m(".day", game.day),
                        m(".time", game.time),
                        m(".count", count),
                    )
                })
            ),
            this.showGamePicker && m("input#override-start-time.full-width", {
                type: "text",
                placeholder: "Override Start Time (optional).  Use this to pick out half-times",
                value: this.gameOnAdjustedTime,
                oninput: (e) => {
                    this.gameOnAdjustedTime = e.target.value
                }
            }),
            this.succeeded == "send" && m(".message.success.full-width", { role: "status" }, "Got it, thanks!"),
            this.showMessageSendForm && this.emailToSend(),
            this.showMessageSendForm && m(".button-row",
                m("button.confirm-message", {
                    disabled: !this.enableMessageSendButton,
                    onclick: () => this.sendMessage(),
                }, "Send " + this.selectedMessage),
            ),
            this.emailsSection(this.previewContext, (name, draft) => this.previewDraft(name, draft, this.gameChoice),
                "A new subject starts a new conversation in Gmail."),
            m("h3", "Manage Players"),
            m(".pcs",
                this.data.participants.map(p => m(".pc",
                    {
                        class: this.currentParticipantEmail && this.currentParticipantEmail.equals(p.address) ? "selected" : "",
                        onclick: () => {
                            if (this.currentParticipantEmail && this.currentParticipantEmail.equals(p.address)) {
                                this.currentParticipantEmail = null
                            } else {
                                this.currentParticipantEmail = p.address
                            }
                        }
                    },
                    m(".pc-name", p.address.fullName),
                    m(".pc-email", p.address.address),
                    m(".pc-games",
                        allGames.map(key => m(".pc-game", { class: p.gameKeys.includes(key) && "active" })),
                    ),
                    !!p.comments && m(".pc-comment", p.comments),
                )),
            ),

            m("input#participant-address.full-width", {
                type: "text",
                list: "historical-participants",
                class: (this.currentParticipantEmailIsValid === false) ? "invalid" : "",
                value: this.currentParticipantEmail ? this.currentParticipantEmail.email : "",
                placeholder: "Participant: First Last <email@example.com>",
                onchange: (e) => this.currentParticipantEmail = EmailAddress.fromEmail(e.target.value),
            },
                m("datalist#historical-participants",
                    this.historicalParticipants.map(p => m("option", { value: p.string }))
                ),
            ),
            (this.currentParticipantEmailIsValid === false) && m(".validation-error", "Invalid Participant"),
            this.currentParticipantEmailIsNew && m(".info", "This is a new participant.  They will be added to the list when you submit."),

            m("table.games",
                m("tr", m("th.date", { colspan: 4 }, this.game("A").date)),
                m("tr", ["A", "B", "C", "D"].map(key => this.dayCell(key))),
                m("tr", m("th.date", { colspan: 4 }, this.game("E").date)),
                m("tr", ["E", "F", "G", "H"].map(key => this.dayCell(key))),
                m("tr", m("th.date", { colspan: 4 }, this.game("I").date)),
                m("tr", ["I", "J", "K", "L"].map(key => this.dayCell(key))),
                m("tr", m("th.date", { colspan: 4 }, this.game("M").date)),
                m("tr", ["M", "N", "O", "P"].map(key => this.dayCell(key))),
            ),

            m("textarea#comments", {
                placeholder: "Comments (optional)",
                rows: 3,
                maxLength: 1000,
                disabled: !this.currentParticipantEmailIsValid,
                value: this.currentParticipantEmailIsValid ? this.currentParticipant.comments : "",
                onchange: (e) => {
                    if (this.currentParticipantEmailIsValid) {
                        this.currentParticipant.comments = e.target.value
                    }
                }
            }),
            this.succeeded == "set-games" && m(".message.set-games.success.full-width", { role: "status" }, "Got it, thanks!"),
            m("button.submit.full-width", {
                disabled: this.busy || !this.currentParticipantEmailIsValid,
                onclick: () => this.submitGames(),
            }, "Submit"),
        )
    }
}

m.mount(document.querySelector("#content"), LunchtimeBoss)