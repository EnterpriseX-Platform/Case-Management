package app

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Mail is one message: plain text, the same as a page, and attachments.
type Mail struct {
	ID                string // kept over retries, so that a mail program sees it once
	From              *mail.Address
	ReplyTo           string
	To, Subject, Body string
	HTML              string
	Logo              string // data: URL shown at the top (cid:logo)
	Files             []store.MailFile
}

// Mailer sends one e-mail. The default uses SMTP_* settings; tests replace it.
var Mailer = func(m Mail) error {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		return errNoMailer
	}
	if m.From == nil {
		m.From = smtpFrom()
	}
	port := firstNonEmpty(os.Getenv("SMTP_PORT"), "587")
	var auth smtp.Auth
	if u := os.Getenv("SMTP_USER"); u != "" {
		auth = smtp.PlainAuth("", u, os.Getenv("SMTP_PASSWORD"), host)
	}
	msg, err := m.bytes(time.Now())
	if err != nil {
		return err
	}
	return sendSMTP(host, port, auth, m.From.Address, m.To, msg)
}

// mailPatience is how long one e-mail may take from the first knock to the
// last word: shorter than its lease, or another worker sends it as well.
var mailPatience = 90 * time.Second

// sendSMTP is smtp.SendMail for a server that may say nothing: that one waits
// for ever, and no other mail left meanwhile.
func sendSMTP(host, port string, auth smtp.Auth, from, to string, msg []byte) error {
	until := time.Now().Add(mailPatience)
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), min(mailPatience, 15*time.Second))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(until); err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	if err := c.Hello("localhost"); err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if auth != nil {
		if ok, _ := c.Extension("AUTH"); !ok {
			return errors.New("smtp: server doesn't support AUTH")
		}
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = c.Quit() // it has the mail: sending it again because of a bad farewell would be worse
	return nil
}

// oneLine keeps text that people typed (a case title) inside its header.
var oneLine = strings.NewReplacer("\r", " ", "\n", " ")

func (m Mail) bytes(now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	mixed := multipart.NewWriter(&buf)
	fmt.Fprintf(&buf, "Date: %s\r\nAuto-Submitted: auto-generated\r\n", now.Format(time.RFC1123Z))
	if _, d, _ := strings.Cut(m.From.Address, "@"); m.ID != "" && d != "" {
		fmt.Fprintf(&buf, "Message-ID: <%s@%s>\r\n", m.ID, d)
	}
	if m.ReplyTo != "" {
		fmt.Fprintf(&buf, "Reply-To: %s\r\n", oneLine.Replace(m.ReplyTo))
	}
	fmt.Fprintf(&buf, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n",
		oneLine.Replace(m.From.String()), oneLine.Replace(m.To), mime.BEncoding.Encode("utf-8", oneLine.Replace(m.Subject)), mixed.Boundary())
	part := func(w *multipart.Writer, typ string, data []byte, more ...string) error {
		h := textproto.MIMEHeader{"Content-Type": {typ}, "Content-Transfer-Encoding": {"base64"}}
		for i := 0; i+1 < len(more); i += 2 {
			h.Set(more[i], more[i+1])
		}
		p, err := w.CreatePart(h)
		if err == nil {
			writeB64(p, data)
		}
		return err
	}
	nested := func(w *multipart.Writer, kind string, fill func(*multipart.Writer) error) error {
		var b bytes.Buffer
		in := multipart.NewWriter(&b)
		if err := fill(in); err != nil {
			return err
		}
		if err := in.Close(); err != nil {
			return err
		}
		p, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/" + kind + "; boundary=" + in.Boundary()}})
		if err == nil {
			_, err = p.Write(b.Bytes())
		}
		return err
	}
	err := nested(mixed, "related", func(rel *multipart.Writer) error {
		if err := nested(rel, "alternative", func(alt *multipart.Writer) error {
			if err := part(alt, "text/plain; charset=utf-8", []byte(m.Body)); err != nil || m.HTML == "" {
				return err
			}
			return part(alt, "text/html; charset=utf-8", []byte(m.HTML))
		}); err != nil {
			return err
		}
		if typ, data, ok := mailLogo(m.Logo); ok && m.HTML != "" {
			return part(rel, typ, data, "Content-ID", "<logo>", "Content-Disposition", "inline")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, f := range m.Files {
		if err := part(mixed, oneLine.Replace(firstNonEmpty(f.Type, "application/octet-stream")), f.Data,
			"Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})); err != nil {
			return nil, err
		}
	}
	if err := mixed.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeB64(w io.Writer, b []byte) {
	s := base64.StdEncoding.EncodeToString(b)
	for len(s) > 76 {
		_, _ = io.WriteString(w, s[:76]+"\r\n")
		s = s[76:]
	}
	_, _ = io.WriteString(w, s+"\r\n")
}

// mailLogo reads a logo mail programs can show (they do not draw SVG).
func mailLogo(url string) (string, []byte, bool) {
	typ, b64, ok := strings.Cut(strings.TrimPrefix(url, "data:"), ";base64,")
	if !ok || (typ != "image/png" && typ != "image/jpeg") {
		return "", nil, false
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	return typ, data, err == nil
}

var reURL = regexp.MustCompile(`https?://[^\s<>"']+`)

// mailPage puts a plain message into the look of the organisation.
func mailPage(t *store.Theme, subject, body string) string {
	accent, header := firstNonEmpty(t.Accent, "#0f62fe"), firstNonEmpty(t.Header, "#161616")
	var text strings.Builder
	paras := strings.Split(strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n")), "\n\n")
	if len(paras) > 0 { // the subject is the heading already
		paras[0] = strings.TrimPrefix(paras[0], subject+"\n")
	}
	link := func(s string) string {
		var b strings.Builder
		at := 0
		for _, m := range reURL.FindAllStringIndex(s, -1) {
			u := html.EscapeString(s[m[0]:m[1]])
			fmt.Fprintf(&b, `%s<a href="%s" style="color:%s">%s</a>`, html.EscapeString(s[at:m[0]]), u, readableOnWhite(accent), u)
			at = m[1]
		}
		return b.String() + html.EscapeString(s[at:])
	}
	for _, p := range paras {
		if p = strings.TrimSpace(p); p != "" && p != subject {
			fmt.Fprintf(&text, `<p style="margin:0 0 16px">%s</p>`, strings.ReplaceAll(link(p), "\n", "<br>"))
		}
	}
	logo := ""
	if _, _, ok := mailLogo(t.Logo); ok {
		logo = `<img src="cid:logo" alt="" height="28" style="vertical-align:middle;margin-right:12px">`
	}
	foot := html.EscapeString(strings.TrimSpace(t.Org))
	if t.Footer != "" {
		foot = strings.TrimPrefix(foot+"<br>"+html.EscapeString(t.Footer), "<br>")
	}
	return fmt.Sprintf(`<!DOCTYPE html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"></head>`+
		`<body style="margin:0;background:#f4f4f4;color:#161616;font:16px/1.6 Sarabun,Tahoma,Arial,sans-serif"><table role="presentation" width="100%%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:24px 12px">`+
		`<table role="presentation" width="600" cellpadding="0" cellspacing="0" style="max-width:600px;width:100%%;background:#ffffff"><tr><td style="background:%s;color:%s;padding:14px 24px;font-weight:600">%s%s</td></tr>`+
		`<tr><td style="padding:28px 24px 12px"><h1 style="margin:0 0 16px;font-size:20px;line-height:1.4">%s</h1>%s</td></tr>`+
		`<tr><td style="padding:12px 24px 20px;color:#525252;font-size:13px;border-top:1px solid #e0e0e0">%s</td></tr></table></td></tr></table></body></html>`,
		header, onColor(header), logo, html.EscapeString(firstNonEmpty(t.Product, "Case Management")), html.EscapeString(subject), text.String(), foot)
}

func luminance(hex string) float64 {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return 0
	}
	f := func(v int) float64 { x := float64(v) / 255; return x * x } // close enough to choose black or white
	return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(b)
}

func onColor(bg string) string {
	if luminance(bg) > 0.18 {
		return "#000000"
	}
	return "#ffffff"
}

// readableOnWhite darkens a colour until text in it can be read.
func readableOnWhite(c string) string {
	for i := 0; i < 20 && luminance(c) > 0.17; i++ {
		var r, g, b int
		_, _ = fmt.Sscanf(c, "#%02x%02x%02x", &r, &g, &b)
		c = fmt.Sprintf("#%02x%02x%02x", r*9/10, g*9/10, b*9/10)
	}
	return c
}
