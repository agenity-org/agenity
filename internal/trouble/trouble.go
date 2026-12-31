// Package trouble has the words for a person when Agenity itself cannot write or read something. The words of a database
// and of the system stay in the log: on a page nobody can do anything with "disk I/O error (778)". A sentence says what
// did not work and what the person can do, and never only that there is a log.
package trouble

import (
	"errors"
	"syscall"
)

const (
	// Full is for a disk that takes nothing more, or no more from this account.
	Full = "The disk of this Agenity takes nothing more, so this was not kept. Make room on it, then try again."
	// Later is for what can be over in a moment.
	Later = "Try again in a moment. If it stays so, whoever runs this Agenity finds the reason in its log."
	// InTheLog is for what does not pass by itself.
	InTheLog = "Whoever runs this Agenity finds the reason in its log."
)

// NotKept is for something that could not be written down. The caller has put err into the log.
func NotKept(err error) string { return Says("Agenity could not write this down.", err) }

// Says is what did not work, in one sentence, and what the person can do. The caller has put err into the log.
func Says(what string, err error) string {
	if IsFull(err) {
		return Full
	}
	return what + " " + Later
}

// Of the two databases, by the numbers that they give (sqlite.org/rescode.html, table A-1 of the manual of PostgreSQL).
const (
	sqliteFull       = 13
	sqliteIOErr      = 10
	sqliteIOErrWrite = sqliteIOErr | 3<<8 // 778: the system took no more, for example over a quota
	sqliteIOErrFsync = sqliteIOErr | 4<<8
	postgresDiskFull = "53100"
)

// The errors of modernc.org/sqlite and of pgx, without a need for either here.
type (
	ofSQLite   interface{ Code() int }
	ofPostgres interface{ SQLState() string }
)

// IsFull says that the disk takes nothing more.
func IsFull(err error) bool {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return true
	}
	var lite ofSQLite
	if errors.As(err, &lite) {
		code := lite.Code()
		return code&0xff == sqliteFull || code == sqliteIOErrWrite || code == sqliteIOErrFsync
	}
	var pg ofPostgres
	return errors.As(err, &pg) && pg.SQLState() == postgresDiskFull
}

// OfTheStore says that the words of err are of a database or of a full disk, and not for a person.
func OfTheStore(err error) bool {
	return IsFull(err) || errors.As(err, new(ofSQLite)) || errors.As(err, new(ofPostgres))
}
