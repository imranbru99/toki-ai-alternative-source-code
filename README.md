<p align="center"><img src="web/static/icon.svg" width="72" alt="Halfpast logo"></p>
<h1 align="center">Halfpast: Toki alternative in Go</h1>
<p align="center">A self-hosted AI calendar assistant that you use by writing one line, with booking pages, group polls and time zones.<br>Full source code: public site, user panel, team roles, billing, support desk and admin.</p>

![Week view with entries in pastel colours](docs/screenshots/week.jpg)

## What it does

Write “lunch with Ana Thursday 12:30 for an hour”. Halfpast shows a card with the time before and after, and saves it when you confirm. Fixed rules read the line, so everything works without a language model, in English.

- **One line**: add, move, shorten, rename, cancel, search, set habits and take changes back
- **A card before every change**, with a warning when something shares the time, and undo afterwards
- **Two readings, two choices**: “call at 8” or “next Friday” can mean two things, so you pick one. When a part is not understood, the answer names it and nothing changes
- **Free time**: “when am I free for two hours before Friday?” respects working hours, breaks, travel, days off and the space between meetings
- **Series with exceptions**: change one date, this and all following, or the whole series
- **Time zones, clock changes and trips**: series keep their local time, and your hours follow you to another city
- **Booking pages** with space before and after, notice, daily limits and no double booking. Guests can move or cancel
- **Group polls** without an account for the people who answer
- **Week view** with drag and drop by mouse, touch and keyboard, plus day and month
- **Colleagues** see busy times only, unless you share titles. Find a common time and send a suggestion that they confirm
- **ICS** import with a preview, export, and a secret read-only address that you can renew
- **Telegram** through your own bot, for one linked chat, with buttons to confirm and undo
- **Reminders** that include travel, and a plan of the day by Telegram or email

## Lines it understands

```
Lunch with Ana Thursday 12:30 for an hour
Standup every weekday at 9:15 until 30 June
Move my dentist to next week
Move all standups to 9:30
When am I free for two hours before Friday?
No meetings before 10
I'm in Tokyo from 3 to 8 March
Cancel everything on Friday afternoon
Undo that
```

## Screenshots

| Conversation | One date or the whole series |
| --- | --- |
| ![Conversation with a card before saving](docs/screenshots/today.jpg) | ![Choices for a repeating entry](docs/screenshots/choice.jpg) |

| Booking page | Colleagues |
| --- | --- |
| ![Free times for a guest](docs/screenshots/book.jpg) | ![Busy times and a common gap](docs/screenshots/people.jpg) |

| Group poll | Answering a poll |
| --- | --- |
| ![Answers of a group](docs/screenshots/poll.jpg) | ![Public voting page](docs/screenshots/vote.jpg) |

| Public site | Mobile |
| --- | --- |
| ![Home page](docs/screenshots/home.jpg) | <img src="docs/screenshots/mobile.jpg" width="260" alt="The conversation on a phone"> |

The people and entries in the demo workspace are samples, and the screenshots were taken without a language model.

## Who can see what

| Who | What they see |
| --- | --- |
| You | Everything in your calendar |
| Colleagues | Busy times without titles. You can share titles or nothing. Private entries never show a title |
| Owner, manager, support staff | The same as other colleagues. They cannot open your entries in the app |
| Guests on a booking page | Free times only |
| The secret ICS address | Full entries or busy times, as you choose. Anyone with the address can read it |
| Whoever runs the server | The database, which holds entries as plain text |

## Telegram

Create a bot with BotFather, paste its token under **Connections** and send the shown code to the bot. With a public HTTPS address in `BASE_URL`, Telegram calls the server and every call must carry a secret. Without one, the server asks Telegram for messages every few seconds. Bot chats are not end-to-end encrypted.

## API example

A personal key opens one calendar, to read or to read and write.

```bash
curl -X POST http://127.0.0.1:8080/api/v1/me/say \
  -H "Authorization: Bearer $PERSONAL_KEY" \
  -d '{"text": "lunch with Ana Thursday 12:30 for an hour"}'

curl -X POST http://127.0.0.1:8080/api/v1/me/changes/17 \
  -H "Authorization: Bearer $PERSONAL_KEY" \
  -d '{"do": "confirm", "choice": 0}'
```

The first call returns a card with its number and changes nothing. The second one saves it. The full list is on the `/docs` page.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | Personal keys for one calendar, workspace keys for shared lists, read-only or read and write, 120 requests a minute per key |
| Data | ICS export of your calendar, search and CSV export for shared lists |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Team, API keys, model connection, activity log, days off, and everything an editor can do |
| Editor | Booking pages, polls and usual meetings, and an own calendar |
| Viewer | An own calendar with conversation, connections and personal keys. Reads shared lists |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/toki-ai-alternative-source-code.git
cd toki-ai-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

This is optional. A connected model is asked only when the rules do not understand a line. It rewrites the line in simple English, the rules read that, and you confirm the card as usual. This also helps with other languages. The model gets the line and the current date, not your calendar. Any OpenAI-compatible endpoint works.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/say         reads one line of English
internal/cal         series, time zones, free time and ICS
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- The rules read English. Other languages need a language model.
- No CalDAV and no two-way sync. Google Calendar, Outlook and others can import files or subscribe to the read-only address, and changes there do not come back.
- Telegram was tested against a stand-in server, not against the real service. Language models were tested with a stand-in as well.
- Imported series with rules that Halfpast does not know are left out and listed before you confirm. Guest lists and attachments of imported entries are not kept.
- A suggestion to a colleague is copied into their calendar. Later changes do not follow on either side.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Halfpast is an independent project. It is not affiliated with or endorsed by Toki or its makers, and it contains none of their code. Product names belong to their owners.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
