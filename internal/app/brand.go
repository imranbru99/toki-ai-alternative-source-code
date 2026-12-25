// Package app contains the product modules.
package app

import "github.com/imranbru99/toki-ai-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Halfpast", Tagline: "A calendar you talk to in one line",
	Description: "Halfpast is a self-hosted AI calendar assistant. Write “lunch with Ana Thursday 12:30”, check the card and save. With free time search, booking pages, group polls, time zones, ICS and Telegram.",
	Repo:        "https://github.com/imranbru99/toki-ai-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "chat", Title: "One line is enough", Text: "Add, move, shorten, rename or cancel by writing how you would say it. Fixed rules read the line, so it works without a language model and gives the same answer every time."},
		{Icon: "check", Title: "A card before every change", Text: "You see before and after, what shares the time, and what the words could also mean. Nothing is saved until you confirm, and every change can be taken back."},
		{Icon: "search", Title: "Free time that is really free", Text: "“When am I free for two hours before Friday?” looks at your hours, breaks, travel, days off and the space you want between meetings."},
		{Icon: "globe", Title: "Clocks and journeys", Text: "Series keep their clock time when the clocks change. Say that you are in Tokyo for a week, and your hours and new entries follow you."},
		{Icon: "layers", Title: "Series with exceptions", Text: "Change one date, this and all later ones, or the whole series. Dates that you moved or removed on their own stay that way."},
		{Icon: "users", Title: "Booking pages", Text: "Let others book a time with space before and after, notice and a limit for each day. Two people can never get the same slot."},
		{Icon: "list", Title: "Group polls", Text: "Offer some times, send one link and see what suits everybody. People answer without an account."},
		{Icon: "shield", Title: "Yours by default", Text: "Colleagues see only when you are busy. Owners and support staff cannot open your entries in the app."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need a language model?", A: "No. Everything on this page works without one, in English. A connected model is asked only when the rules do not understand a line. It rewrites the line in simple words, the rules read it, and you still confirm the card. That also helps with other languages."},
		{Q: "What happens when a line can mean two things?", A: "You get both on one card, such as this Friday and next Friday, or 8 in the morning and 8 in the evening. When a part is not understood, the answer names that part and nothing is changed."},
		{Q: "Who can see my calendar?", A: "You. Colleagues in the workspace see busy times without titles, and you can switch that to titles or to nothing. People on a booking page see only the times they can book. Whoever runs the server can reach the database."},
		{Q: "Can I use it with Google Calendar, Outlook or Apple Calendar?", A: "You can import .ics files, and those programs can subscribe to a secret address that shows your calendar. Changes there do not come back. CalDAV and two-way sync are not included."},
		{Q: "How does the Telegram bot work?", A: "You create your own bot with BotFather and paste its token. The bot answers only the one chat that you link with a code."},
		{Q: "Is Halfpast the same as Toki?", A: "No. It is an independent project with its own code and has no connection to Toki."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Pocket", Blurb: "For one person who wants to try it.", Limits: map[string]int64{"lines": 300, "model": 50, "pages": 1, "polls": 2, "seats": 2}, Perks: []string{"300 lines a month", "1 booking page", "2 open polls", "2 seats"}},
		{Key: "desk", Name: "Desk", Blurb: "For freelancers and small teams.", Price: 800, Limits: map[string]int64{"lines": 5000, "model": 1000, "pages": 15, "polls": 30, "seats": 10}, Perks: []string{"5,000 lines a month", "15 booking pages", "30 open polls", "10 seats"}},
		{Key: "wall", Name: "Wall", Blurb: "For studios, clinics and companies.", Price: 5900, Limits: map[string]int64{"lines": -1, "model": -1, "pages": -1, "polls": -1, "seats": -1}, Perks: []string{"Unlimited lines", "Unlimited booking pages", "Unlimited polls", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/week", Label: "Calendar", Icon: "layers", Min: "viewer"}, {Href: "/app/people", Label: "Colleagues", Icon: "users", Min: "viewer"}, {Href: "/app/pages", Label: "Booking pages", Icon: "globe", Min: "viewer"}, {Href: "/app/polls", Label: "Polls", Icon: "list", Min: "viewer"}, {Href: "/app/changes", Label: "Changes", Icon: "clock", Min: "viewer"}, {Href: "/app/hours", Label: "Hours and habits", Icon: "bell", Min: "viewer"}, {Href: "/app/connect", Label: "Connections", Icon: "plug", Min: "viewer"}, {Href: "/app/kinds", Label: "Usual meetings", Icon: "book", Min: "viewer"}, {Href: "/app/holidays", Label: "Days off", Icon: "home", Min: "viewer"},
	},
	Metrics: map[string]string{"lines": "lines", "model": "lines read by the language model"},
	Post: platform.Post{Title: "Two times are better than ten", Summary: "How to find an appointment without a week of messages.",
		Body: "“When does it suit you?” sounds polite and hands the work to the other person. Ten suggestions are no better, because somebody now has to compare ten.\n\nOffer two times that differ, one in the morning and one in the afternoon, on different days. Say how long it will take and add the time zone if you do not live in the same place. If neither suits, the answer will usually bring a third.\n\nFor larger groups Halfpast has polls, and for strangers it has booking pages that show only times that are really free."},
	About:     []string{"People do not think in forms. They say “half past twelve on Thursday”, and a calendar should be able to take that.", "We also think that software should not guess with your time. Halfpast shows what it understood, asks when there are two answers, says so when there is none, and can take every change back."},
	DocsIntro: "Read and change your own calendar with a personal key, and manage shared lists with a workspace key.",
}
