package htmlpage

import (
	"regexp"
	"strings"
)

// Ask is something that a form asks a person for.
type Ask string

// What a field can ask for.
const (
	AskCode    Ask = "one_time_code"
	AskPrivate Ask = "private" // a password, or the number of a card, a bank account or an identity document
	AskEmail   Ask = "email"
	AskPhone   Ask = "phone"
	AskWebsite Ask = "website"
	AskMessage Ask = "message"
	AskName    Ask = "name" // of a person, not of a company
	AskConsent Ask = "consent"
)

var (
	asks = map[Ask]*regexp.Regexp{
		AskCode: regexp.MustCompile(`(?i)\b(?:otp|one[-_ ]?time|verification[-_ ]?code|verify[-_ ]?code|passcode|2fa|mfa)\b`),
		AskPrivate: regexp.MustCompile(`(?i)\b(?:ssn|social_?security|aadhaar|aadhar|pan_?card|pan_?number|passport|credit_?card|card_?number|cvv|cvc|` +
			`iban|routing_?number|bank_?account|tax_?id|ein|tin|national_?id|driver_?licen[cs]e|dob|date_?of_?birth|birth_?date|password|passwd|` +
			`secret_?key|pin_?number)\b`),
		AskEmail:   regexp.MustCompile(`\b(?:e[-_ ]?mail|mail)\b`),
		AskPhone:   regexp.MustCompile(`\b(?:phone|mobile|tel|telephone|whatsapp|contact_?no|contact_?number|cell)\b`),
		AskWebsite: regexp.MustCompile(`\b(?:website|site_?url|linkedin|portfolio|url)\b`),
		AskMessage: regexp.MustCompile(`\b(?:message|comment|details|description|requirements|query|enquiry_?details|remarks|notes)\b`),
		AskName:    regexp.MustCompile(`(?i)\b(?:name|full_?name|your_?name|first_?name|contact_?name)\b`),
		AskConsent: regexp.MustCompile(`\b(?:consent|agree|opt[-_ ]?in|allow|authori[sz]e|permission|contact|call|whatsapp|sms|updates|marketing|promotional)\b`),
	}
	// asksNot has words that mean something else.
	asksNot = map[Ask]*regexp.Regexp{
		AskEmail: regexp.MustCompile(`\b(?:mailing_?address|postal)\b`),
		AskName:  regexp.MustCompile(`(?i)\b(?:company|business|org|school|city|state|product)\b`),
	}
	codePlaceholder = regexp.MustCompile(`(?i)^[x0*_-]{4,8}$`)
	// privateWords is for words that are apart, in lower case and without apostrophes. Those of the browser's autocomplete
	// are in it too, such as cc-number.
	privateWords = regexp.MustCompile(`\b(?:(?:credit|debit|bank|payment|atm) ?card|card ?(?:number|no|num|code|expiry|expiration|security|verification)|` +
		`cc ?(?:number|num|no|csc|cvc|cvv|exp)|cvv2?|cvc2?|csc|expiry date|expiration date|` +
		`bank ?account|account ?(?:number|no)|sort ?code|routing ?(?:number|no)|iban|` +
		`ssn|social ?(?:security|insurance)|national ?insurance|national ?(?:id|identity|identification)|identity ?(?:card|number|document)|id ?(?:card|number)|` +
		`aadhaa?r|pan ?(?:card|number|no)|permanent account number|tax ?(?:id|identification|number|payer)|taxpayer|passport|(?:drivers?|driving) ?licen[cs]e|` +
		`date ?of ?birth|birth ?da(?:te|y)|dob|bday|pass ?word|passwd|secret ?key|pin ?number)\b`)
	capital = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

// In reports whether the words beside a field say that it asks for this. The words are English, and those of a name in the
// HTML may be joined by "_". It is a guess. The same words can fit more than one.
func (a Ask) In(words string) bool {
	yes, no := asks[a], asksNot[a]
	// In JavaScript the small letter of İ is an i and a dot.
	words = strings.ToLower(strings.ReplaceAll(words, "İ", "i\u0307"))
	return yes != nil && yes.MatchString(words) && (no == nil || !no.MatchString(words))
}

// IsCode reports whether a field looks like one for a code that a person gets in a message: by its words, by a placeholder
// like "000000", or because it takes four to eight characters and says nothing about itself.
func (f *Field) IsCode() bool {
	name := f.Name
	if name == "" {
		name = f.ID
	}
	if AskCode.In(name+" "+f.Label+" "+f.Placeholder+" "+Trim(value(f.Node, "autocomplete"))) || codePlaceholder.MatchString(f.Placeholder) {
		return true
	}
	most := f.MaxLength()
	return most >= 4 && most <= 8 && name == "" && f.Label == ""
}

// maxWords is how much of each text beside a field is looked at to tell what it asks for.
const maxWords = 200

// Purpose guesses what a field asks for, from its type or else from the words beside it: its name, id, label, placeholder and
// autocomplete. It is empty if they do not say. A field from Details has no Node any more, and its answer in Asks.
func (f *Field) Purpose() Ask {
	if f.Node == nil {
		return f.Asks
	}
	switch f.Type {
	case "email":
		return AskEmail
	case "url":
		return AskWebsite
	case "password":
		return AskPrivate
	case "textarea":
		return AskMessage
	case "text", "number", "checkbox", "tel", "date":
	default:
		return ""
	}
	short := func(s string) string { return s[:ahead(s, 0, maxWords)] }
	name := capital.ReplaceAllString(short(f.Name)+" "+short(f.ID), "${1}_$2")
	label, placeholder := short(f.Label), short(f.Placeholder)
	autocomplete := strings.ToLower(short(Trim(value(f.Node, "autocomplete"))))
	switch autocomplete {
	case "on", "off", "country-name":
		autocomplete = ""
	}
	apart := strings.NewReplacer("_", " ", "-", " ")
	words := strings.Join([]string{name, apart.Replace(name), label, placeholder, autocomplete, apart.Replace(autocomplete)}, " ")
	if f.Type == "checkbox" {
		if AskConsent.In(words) {
			return AskConsent
		}
		return ""
	}
	if f.Type != "date" {
		// The code of a card is no code from a message, though some pages call it a verification code.
		if AskCode.In(words) && !strings.Contains(strings.ToLower(words), "card") {
			return AskCode
		}
		// How a field looks counts only if nothing says what it is. A label can be a copy of the placeholder.
		silent := Trim(name) == "" && autocomplete == "" && (label == "" || label == CleanLabel(placeholder))
		most := f.MaxLength()
		if silent && (codePlaceholder.MatchString(placeholder) || label == "" && most >= 4 && most <= 8) {
			return AskCode
		}
	}
	plain := strings.NewReplacer("_", " ", "-", " ", "'", "", "’", "").Replace(strings.ToLower(words))
	if AskPrivate.In(words) || privateWords.MatchString(strings.Join(Fields(plain), " ")) {
		return AskPrivate
	}
	switch f.Type {
	case "tel":
		return AskPhone
	case "date":
		return ""
	}
	for _, ask := range []Ask{AskEmail, AskPhone, AskWebsite, AskMessage, AskName} {
		if ask.In(words) {
			return ask
		}
	}
	return ""
}
