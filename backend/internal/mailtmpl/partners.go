package mailtmpl

// Partner program emails (docs/PARTNER_PROGRAM.md).

// PartnerLink is a set-password (after approval) or password reset email
// to a marketing partner.
type PartnerLink struct {
	PlatformName, Name, Link, Expires string
	Reset                             bool
}

// RenderPartnerLink renders the email. The link is the only action.
func RenderPartnerLink(d PartnerLink) (Rendered, error) {
	p := oneLine(d.PlatformName, 60)
	v := linkView{
		Heading: "Welcome to the " + p + " partner program",
		Intro:   "Your partner application is approved. Set a password to open your partner dashboard, where you find your partner ID and referral link.",
		Action:  "Set your password",
		Ignore:  "If you did not apply to the " + p + " partner program, ignore this email.",
	}
	subj := "Your " + p + " partner account is ready"
	if d.Reset {
		v.Heading = "Reset your partner password"
		v.Intro = "Someone asked to reset the password of your " + p + " partner account."
		v.Action = "Choose a new password"
		v.Ignore = "If you did not ask for this, ignore this email; your password stays the same."
		subj = "Reset your " + p + " partner password"
	}
	v.Name = oneLine(d.Name, 120)
	if v.Name == "" {
		v.Name = "there"
	}
	v.Link, v.Expires = d.Link, oneLine(d.Expires, 40)
	v.page = page{Title: subject(subj), Footnote: "Sent by the " + p + " partner program."}
	text, html, err := render("link", v)
	return Rendered{Subject: subject(subj), Text: text, HTML: html}, err
}

// RenderPartnerNotice renders a short notice to an applicant or partner
// (application received, not approved).
func RenderPartnerNotice(platformName string, d PlatformUserNotice) (Rendered, error) {
	v := platformNoticeView{Name: oneLine(d.Name, 120), Heading: oneLine(d.Heading, 120)}
	for _, l := range d.Lines {
		v.Lines = append(v.Lines, oneLine(l, 600))
	}
	v.Title = subject(v.Heading)
	v.Footnote = "Sent by the " + oneLine(platformName, 60) + " partner program."
	text, html, err := render("platformnotice", v)
	return Rendered{Subject: subject(v.Heading), Text: text, HTML: html}, err
}
