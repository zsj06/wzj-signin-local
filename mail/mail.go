package mail

import (
	"fmt"
	"wzj_signin/config"

	"gopkg.in/gomail.v2"
)

func SendEmail(title string, message string, to string) {
	cfg := config.Current().Mail
	if !cfg.Enabled {
		return
	}

	m := gomail.NewMessage()
	m.SetHeader("From", cfg.From)
	m.SetHeader("To", to)
	m.SetHeader("Subject", title)
	m.SetBody("text/plain", message)

	d := gomail.NewDialer(cfg.Host, cfg.Port, cfg.Username, cfg.Password)

	if err := d.DialAndSend(m); err != nil {
		fmt.Println("Error sending email:", err)
	} else {
		fmt.Println("Email sent successfully!")
	}
}
