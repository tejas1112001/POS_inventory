package campaigns

import (
	"html"
	"regexp"
	"strings"

	"github.com/tejas1112001/POS_inventory/backend/internal/mailtmpl"
)

// Merge fields a shop can write in a subject or HTML: {{name}} is the
// customer's name and {{shop}} the shop's. They are filled per customer,
// escaped for HTML.
var mergeField = regexp.MustCompile(`\{\{\s*(name|shop)\s*\}\}`)

// Shop is what the footer of every campaign email says about the shop.
type Shop struct {
	Name, Address, Phone, Email string
}

// Message is one campaign email for one customer.
type Message struct {
	Subject, HTML string // the campaign's subject and cleaned HTML
	Name          string // the customer's name
	Shop          Shop
	BaseURL       string // the shop's address, for its own pictures
	Unsubscribe   string // the customer's unsubscribe link ("" in a preview)
}

func fill(s string, m Message, escape bool) string {
	return mergeField.ReplaceAllStringFunc(s, func(f string) string {
		v := m.Shop.Name
		if strings.Contains(f, "name") {
			v = m.Name
		}
		if escape {
			return html.EscapeString(v)
		}
		return v
	})
}

var ownSrc = regexp.MustCompile(`(src="|url\(\s*['"]?)(/files/t/[0-9a-fA-F-]{36})`)

// Render builds the email: the shop's content in a plain frame, and a
// footer the shop cannot remove that says why the customer gets it, with
// the unsubscribe link.
func Render(m Message) mailtmpl.Rendered {
	subject := strings.Join(strings.Fields(fill(m.Subject, m, false)), " ")
	styles, body := splitStyles(fill(m.HTML, m, true))
	if m.BaseURL != "" {
		body = ownSrc.ReplaceAllString(body, "${1}"+m.BaseURL+"${2}")
		styles = ownSrc.ReplaceAllString(styles, "${1}"+m.BaseURL+"${2}")
	}
	shop := html.EscapeString(m.Shop.Name)
	var contact []string
	for _, v := range []string{m.Shop.Address, m.Shop.Phone, m.Shop.Email} {
		if v = strings.Join(strings.Fields(v), " "); v != "" {
			contact = append(contact, v)
		}
	}
	unsub := m.Unsubscribe
	if unsub == "" {
		unsub = "#"
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`)
	b.WriteString(`<title>` + html.EscapeString(subject) + `</title>` + styles + `</head>`)
	b.WriteString(`<body style="margin:0;padding:0;background:#f4f4f5;">`)
	b.WriteString(`<div style="max-width:640px;margin:0 auto;padding:16px 8px;">`)
	b.WriteString(`<div style="background:#ffffff;border-radius:8px;overflow:hidden;font-family:Arial,Helvetica,sans-serif;color:#1f2937;">`)
	b.WriteString(body)
	b.WriteString(`</div>`)
	b.WriteString(`<div style="padding:16px 8px;font-family:Arial,Helvetica,sans-serif;font-size:12px;line-height:18px;color:#6b7280;text-align:center;">`)
	b.WriteString(`You are getting this email because you agreed to receive offers from ` + shop + `.`)
	if len(contact) > 0 {
		b.WriteString(`<br>` + html.EscapeString(strings.Join(contact, " · ")))
	}
	b.WriteString(`<br><a href="` + html.EscapeString(unsub) + `" style="color:#6b7280;text-decoration:underline;">Unsubscribe</a> from these emails.`)
	b.WriteString(`</div></div></body></html>`)

	text := PlainText(fill(m.HTML, m, true))
	text += "\n\n--\nYou are getting this email because you agreed to receive offers from " + m.Shop.Name + "."
	if len(contact) > 0 {
		text += "\n" + strings.Join(contact, " · ")
	}
	if m.Unsubscribe != "" {
		text += "\nUnsubscribe: " + m.Unsubscribe
	}
	return mailtmpl.Rendered{Subject: subject, HTML: b.String(), Text: text}
}

// Design is a ready-made template.
type Design struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

// Designs are the ready-made templates every shop starts with.
var Designs = []Design{
	{Key: "festival", Name: "Festival greeting", Subject: "Happy Diwali from {{shop}}!", HTML: `<div style="background:#7c2d12;padding:40px 24px;text-align:center;">
<p style="margin:0;font-size:40px;line-height:48px;">🪔</p>
<h1 style="margin:12px 0 0;font-size:30px;line-height:38px;color:#fde68a;font-family:Georgia,serif;">Happy Diwali</h1>
<p style="margin:8px 0 0;color:#fed7aa;font-size:16px;">Wishing you light, joy and prosperity</p>
</div>
<div style="padding:28px 24px;font-size:16px;line-height:24px;">
<p style="margin:0 0 16px;">Dear {{name}},</p>
<p style="margin:0 0 16px;">Thank you for being a valued customer of {{shop}}. May this festival of lights bring happiness to you and your family.</p>
<p style="margin:0 0 16px;">Visit us this week for our festive collection and special gifts.</p>
<p style="margin:0;">Warm wishes,<br><strong>Team {{shop}}</strong></p>
</div>`},
	{Key: "offer", Name: "Special offer", Subject: "{{name}}, 20% off this weekend at {{shop}}", HTML: `<div style="background:#0f766e;padding:36px 24px;text-align:center;">
<p style="margin:0;color:#99f6e4;font-size:14px;letter-spacing:2px;text-transform:uppercase;">This weekend only</p>
<h1 style="margin:8px 0 0;font-size:44px;line-height:52px;color:#ffffff;">20% OFF</h1>
<p style="margin:8px 0 0;color:#ccfbf1;font-size:16px;">on everything in store</p>
</div>
<div style="padding:28px 24px;font-size:16px;line-height:24px;">
<p style="margin:0 0 16px;">Hi {{name}},</p>
<p style="margin:0 0 16px;">As one of our regular customers, you get an early look at our weekend sale. Show this email at the counter to get your discount.</p>
<table role="presentation" cellpadding="0" cellspacing="0" style="margin:0 0 16px;"><tr><td style="background:#f0fdfa;border:2px dashed #0f766e;padding:12px 20px;font-size:20px;font-weight:bold;color:#0f766e;letter-spacing:2px;">WEEKEND20</td></tr></table>
<p style="margin:0 0 16px;font-size:13px;color:#6b7280;">Valid on Saturday and Sunday. Cannot be combined with other offers.</p>
<p style="margin:0;">See you soon,<br><strong>{{shop}}</strong></p>
</div>`},
	{Key: "new_arrivals", Name: "New arrivals", Subject: "New arrivals at {{shop}}", HTML: `<div style="padding:32px 24px 8px;">
<h1 style="margin:0;font-size:28px;line-height:36px;color:#111827;">Just arrived</h1>
<p style="margin:8px 0 0;font-size:16px;line-height:24px;color:#4b5563;">Hi {{name}}, our new stock is here. Here is what is new this month:</p>
</div>
<div style="padding:16px 24px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr>
<td width="50%" style="padding:8px;vertical-align:top;"><div style="background:#f3f4f6;border-radius:6px;padding:20px;text-align:center;"><p style="margin:0;font-weight:bold;">Product one</p><p style="margin:4px 0 0;color:#0f766e;">₹499</p></div></td>
<td width="50%" style="padding:8px;vertical-align:top;"><div style="background:#f3f4f6;border-radius:6px;padding:20px;text-align:center;"><p style="margin:0;font-weight:bold;">Product two</p><p style="margin:4px 0 0;color:#0f766e;">₹799</p></div></td>
</tr></table>
</div>
<div style="padding:8px 24px 32px;font-size:16px;line-height:24px;">
<p style="margin:0;">Drop in and have a look. We'd love to see you.<br><strong>{{shop}}</strong></p>
</div>`},
	{Key: "thank_you", Name: "Thank you", Subject: "Thank you for shopping with {{shop}}", HTML: `<div style="padding:40px 24px;text-align:center;font-size:16px;line-height:24px;">
<p style="margin:0;font-size:40px;line-height:48px;">🙏</p>
<h1 style="margin:12px 0 16px;font-size:26px;line-height:34px;color:#111827;">Thank you, {{name}}!</h1>
<p style="margin:0 0 16px;color:#4b5563;">We are grateful to have customers like you. Your support keeps our shop going.</p>
<p style="margin:0;color:#4b5563;">With thanks,<br><strong>{{shop}}</strong></p>
</div>`},
	{Key: "message", Name: "Plain message", Subject: "A message from {{shop}}", HTML: `<div style="padding:32px 24px;font-size:16px;line-height:24px;">
<p style="margin:0 0 16px;">Dear {{name}},</p>
<p style="margin:0 0 16px;">Write your message here.</p>
<p style="margin:0;">Regards,<br><strong>{{shop}}</strong></p>
</div>`},
}
