package app

import "time"

// MailBytes shows tests what is sent.
func MailBytes(m Mail) ([]byte, error) { return m.bytes(time.Now()) }
