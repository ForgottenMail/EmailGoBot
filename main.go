package main

import (
	"fmt"
	"net/smtp"
	"os"
	"strings"
)

func sendMailSimple(subject, message string, to []string) {
	password := os.Getenv("EMAIL_PASSWORD")
	from := "website@dev-sync.nidus.cloud"
	host := "smtp.forwardemail.net"

	auth := smtp.PlainAuth(
		"",
		from,
		password,
		host,
	)
	msg := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n%s",
		from,
		strings.Join(to, ", "),
		subject,
		message,
	)

	error := smtp.SendMail(
		host+":587",
		auth,
		from,
		to,
		[]byte(msg),
	)
	if error != nil {
		fmt.Println(error)
	}
}

func main() {
	fmt.Println("Hello World")
	sendMailSimple(
		"NEW SCAM",
		"Would you like to buy this non-malware",
		[]string{"notliam43@gmail.com"})
}
