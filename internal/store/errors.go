package store

import "errors"

// ErrLimit means the query exceeded its explicit resource budget, not corruption.
var ErrLimit = errors.New("資料查詢超出資源上限")

// Busy recognizes SQLite primary and extended BUSY/LOCKED codes without parsing text.
func Busy(err error) bool {
	var coded interface{ Code() int }
	return errors.As(err, &coded) && (coded.Code()&255 == 5 || coded.Code()&255 == 6)
}
