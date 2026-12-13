package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	"github.com/3thanHead/consultancy/packages/go/server"
)

// StaffHeader tells a service which staff member made a request. Only the
// gateway sets it: newProxy drops the one a client sends.
const StaffHeader = "X-Staff-Email"

// StaffAuth returns the email of the staff member who made a request, or
// false if it isn't from one.
type StaffAuth func(r *http.Request) (email string, ok bool)

// NewStaffAuth returns the StaffAuth that mode names:
//
//   - "local": everyone is the staff member with this email. It checks
//     nothing, so it's refused on Cloud Run.
//   - "off": nobody is staff.
//
// Signing staff in through IAP comes with #27.
func NewStaffAuth(mode, email string, onCloudRun bool) (StaffAuth, error) {
	switch mode {
	case "local":
		if onCloudRun {
			return nil, errors.New(`STAFF_AUTH=local lets everyone in, so it can't run in the cloud: use "off"`)
		}
		email = strings.ToLower(email)
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
			return nil, errors.New("STAFF_EMAIL must be an email address")
		}
		return func(*http.Request) (string, bool) { return email, true }, nil
	case "off":
		return func(*http.Request) (string, bool) { return "", false }, nil
	}
	return nil, fmt.Errorf(`STAFF_AUTH is %q: use "local" or "off"`, mode)
}

type staffKey struct{}

// staffOnly answers 403 unless the request is from staff, and passes who it
// is to next in the context. It also refuses changes sent by other websites,
// since a browser attaches the sign-in to those too.
func staffOnly(auth StaffAuth, next http.Handler) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		email, ok := auth(r)
		if !ok {
			server.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "only staff can use this"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), staffKey{}, email)))
	}))
}

func staffEmail(ctx context.Context) string {
	email, _ := ctx.Value(staffKey{}).(string)
	return email
}
