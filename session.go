package ista

import (
	"strconv"
	"time"
)

// session is what a successful login yields besides the cookies held by the engine: the CSRF
// token that every API call must echo in the X-CSRF-TOKEN-ista-NL_TP header. Treat it like a
// credential.
type session struct {
	csrfToken string
	userKey   string
	createdAt time.Time
}

func (s session) String() string {
	return "ista.session{createdAt: " + strconv.FormatInt(s.createdAt.Unix(), 10) + "}"
}

func (s session) GoString() string {
	return s.String()
}
