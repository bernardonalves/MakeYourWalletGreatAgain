package views

import "math/rand/v2"

// taglines are shown on the login page, one at random, and all together on Home.
var taglines = []string{
	"This is the greatest budgeting app in the history of budgeting apps. Maybe ever.",
	"Nobody tracks money better than me. Nobody. Ask anyone.",
	"Duplicate transactions? Not here. Zero. Other apps have tons of them. Very sad!",
	"We're going to build a budget, a beautiful budget, and your wallet is going to love it.",
	"Sync problems? We don't do sync. One server. A very strong server, the strongest.",
	"Your savings will be so big, you'll get tired of saving. You'll say: please, no more saving.",
	"Spreadsheets? Total disaster. Low energy. Everybody knows it.",
	"Many people are saying these are the best rollovers. Tremendous rollovers.",
	"We have the best categories. Groceries, restaurants, beautiful categories.",
	"Believe me, this budget is going to be huge. Really huge.",
}

func Tagline() string { return taglines[rand.IntN(len(taglines))] }

func Taglines() []string { return taglines }
