package main

import (
	"fmt"
	"net/smtp"
	"os"
	"sort"
	"strings"
	"time"

	imap "github.com/BrianLeishman/go-imap"
)

const (
	forwardAddress   = "website@dev-sync.nidus.cloud"
	smtpHost         = "smtp.forwardemail.net"
	smtpPort         = "587"
	imapHost         = "imap.forwardemail.net"
	imapPort         = 993
	pollInterval     = 10 * time.Second
	autoReplySubject = "Automated test reply"
	autoReplyMessage = "This is a predetermined test message sent by EmailGoBot. " +
		"Your email was received successfully."
)

func sendMailSimple(subject, message string, to []string, extraHeaders ...string) error {
	password := os.Getenv("EMAIL_PASSWORD")

	auth := smtp.PlainAuth(
		"",
		forwardAddress,
		password,
		smtpHost,
	)

	var msg strings.Builder
	fmt.Fprintf(&msg, "From: %s\r\n", forwardAddress)
	fmt.Fprintf(&msg, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&msg, "Subject: %s\r\n", subject)
	for _, header := range extraHeaders {
		fmt.Fprintf(&msg, "%s\r\n", header)
	}
	fmt.Fprintf(&msg, "\r\n%s", message)

	return smtp.SendMail(
		smtpHost+":"+smtpPort,
		auth,
		forwardAddress,
		to,
		[]byte(msg.String()),
	)
}

func firstAddress(addrs imap.EmailAddresses) string {
	for addr := range addrs {
		return addr
	}
	return ""
}

func hasAddress(addrs imap.EmailAddresses, want string) bool {
	for addr := range addrs {
		if strings.EqualFold(addr, want) {
			return true
		}
	}
	return false
}

func printEmail(uid int, email *imap.Email) {
	fmt.Printf("=== New email received (UID %d) ===\n", uid)
	fmt.Printf("From: %s\n", email.From)
	fmt.Printf("To: %s\n", email.To)
	fmt.Printf("Subject: %s\n", email.Subject)
	fmt.Printf("Date: %s\n", email.Sent)
	fmt.Printf("Message-ID: %s\n", email.MessageID)
	if email.Text != "" {
		fmt.Printf("Body:\n%s\n", email.Text)
	} else if email.HTML != "" {
		fmt.Printf("Body (HTML):\n%s\n", email.HTML)
	} else {
		fmt.Println("Body: <empty>")
	}
	fmt.Println("===================================")
}

func replyToEmail(email *imap.Email) {
	to := firstAddress(email.ReplyTo)
	if to == "" {
		to = firstAddress(email.From)
	}
	if to == "" {
		fmt.Println("Cannot reply: no sender address found")
		return
	}

	// Avoid reply loops with our own address or automated senders.
	if hasAddress(email.From, forwardAddress) || strings.EqualFold(to, forwardAddress) {
		fmt.Printf("Skipping reply to %s (own address)\n", to)
		return
	}
	lowerTo := strings.ToLower(to)
	if strings.Contains(lowerTo, "mailer-daemon") || strings.Contains(lowerTo, "no-reply") ||
		strings.Contains(lowerTo, "noreply") {
		fmt.Printf("Skipping reply to automated sender %s\n", to)
		return
	}

	headers := []string{
		"Auto-Submitted: auto-replied",
		"X-Auto-Response-Suppress: All",
	}
	if email.MessageID != "" {
		headers = append(headers,
			"In-Reply-To: "+email.MessageID,
			"References: "+email.MessageID,
		)
	}

	if err := sendMailSimple(autoReplySubject, autoReplyMessage, []string{to}, headers...); err != nil {
		fmt.Printf("Failed to reply to %s: %v\n", to, err)
		return
	}
	fmt.Printf("Sent automated reply to %s\n", to)
}

func connectIMAP() (*imap.Dialer, error) {
	password := os.Getenv("EMAIL_PASSWORD")
	m, err := imap.New(forwardAddress, password, imapHost, imapPort)
	if err != nil {
		return nil, fmt.Errorf("connect to IMAP: %w", err)
	}
	if err := m.SelectFolder("INBOX"); err != nil {
		_ = m.Close()
		return nil, fmt.Errorf("select INBOX: %w", err)
	}
	return m, nil
}

func currentMaxUID(m *imap.Dialer) (int, error) {
	uid, err := m.GetMaxUID()
	if err == nil {
		return uid, nil
	}

	uids, err := m.GetUIDs("ALL")
	if err != nil {
		return 0, err
	}
	max := 0
	for _, u := range uids {
		if u > max {
			max = u
		}
	}
	return max, nil
}

func monitor() error {
	m, err := connectIMAP()
	if err != nil {
		return err
	}
	defer m.Close()

	lastUID, err := currentMaxUID(m)
	if err != nil {
		return fmt.Errorf("determine current mailbox position: %w", err)
	}
	fmt.Printf("Monitoring %s for new mail (starting after UID %d)\n", forwardAddress, lastUID)

	for {
		time.Sleep(pollInterval)

		uids, err := m.GetUIDs(fmt.Sprintf("UID %d:*", lastUID+1))
		if err != nil {
			fmt.Printf("Failed to check for new mail: %v\n", err)
			if rcErr := m.Reconnect(); rcErr != nil {
				return fmt.Errorf("reconnect to IMAP: %w", rcErr)
			}
			continue
		}

		sort.Ints(uids)
		for _, uid := range uids {
			if uid <= lastUID {
				continue
			}

			emails, err := m.GetEmails(uid)
			if err != nil {
				fmt.Printf("Failed to fetch email UID %d: %v\n", uid, err)
				continue
			}
			email, ok := emails[uid]
			if !ok {
				continue
			}

			printEmail(uid, email)
			replyToEmail(email)
			lastUID = uid
		}
	}
}

func main() {
	fmt.Printf("EmailGoBot starting. Forward address: %s\n", forwardAddress)
	if err := monitor(); err != nil {
		fmt.Printf("EmailGoBot stopped: %v\n", err)
		os.Exit(1)
	}
}
