// Firebase sign-in: email and password, and Google through Firebase. The app signs
// in with Firebase and sends the ID token here; sign-up, email verification and
// password reset happen between the app and Firebase.
package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"firebase.google.com/go/v4/auth"

	"confnotifier/internal/firebaseapp"
)

var (
	errFirebaseInvalid     = &apiError{http.StatusUnauthorized, "Invalid Firebase token"}
	errFirebaseUnavailable = &apiError{http.StatusServiceUnavailable, "Firebase sign-in is temporarily unavailable — try again"}
	errNotVerified         = &apiError{http.StatusForbidden, "Email not verified — check your inbox"}
)

// firebaseAuth opens the Firebase auth client on first use and keeps it. A failure
// is not kept, so the next sign-in tries again.
type firebaseAuth struct {
	mu     sync.Mutex
	client *auth.Client
}

func (f *firebaseAuth) get() (*auth.Client, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.client != nil {
		return f.client, nil
	}
	app, err := firebaseapp.New(context.Background())
	if err != nil {
		return nil, err
	}
	f.client, err = app.Auth(context.Background())
	return f.client, err
}

// verifyFirebase accepts a Firebase ID token whose email address is verified. The
// SDK checks the signature, issuer, project and expiry. The user is then read from
// Firebase, so a disabled account, a token from before a password reset, and an
// address verified after the token was made are all seen as they are now.
func (s *Server) verifyFirebase(r *http.Request, raw string) (identity, *apiError) {
	client, err := s.firebase.get()
	if errors.Is(err, firebaseapp.ErrNotConfigured) {
		return identity{}, &apiError{http.StatusServiceUnavailable, "Firebase sign-in is not configured"}
	}
	if err != nil {
		log.Printf("firebase: %v", err)
		return identity{}, errFirebaseUnavailable
	}
	token, err := client.VerifyIDToken(r.Context(), raw)
	if err != nil {
		log.Printf("firebase token rejected: %v", err)
		if auth.IsCertificateFetchFailed(err) {
			return identity{}, errFirebaseUnavailable
		}
		return identity{}, errFirebaseInvalid
	}
	user, err := client.GetUser(r.Context(), token.UID)
	if auth.IsUserNotFound(err) {
		return identity{}, errFirebaseInvalid
	}
	if err != nil {
		log.Printf("firebase user: %v", err)
		return identity{}, errFirebaseUnavailable
	}
	validAfter := time.UnixMilli(user.TokensValidAfterMillis)
	switch {
	case user.Disabled:
		return identity{}, &apiError{http.StatusForbidden, "This account is disabled"}
	case token.IssuedAt < validAfter.Unix():
		return identity{}, errFirebaseInvalid
	case user.Email == "":
		return identity{}, &apiError{http.StatusBadRequest, "Firebase account has no email address"}
	case !user.EmailVerified:
		return identity{}, errNotVerified
	}
	return identity{column: "firebase_uid", id: user.UID, email: user.Email, ownsEmail: true, validAfter: validAfter}, nil
}

// deleteFirebaseUser removes the sign-in, and with it the email address and password
// Firebase keeps. One that is already gone is fine, and so is a server without
// Firebase, which has no sign-ins to remove.
func (s *Server) deleteFirebaseUser(ctx context.Context, uid string) *apiError {
	client, err := s.firebase.get()
	if errors.Is(err, firebaseapp.ErrNotConfigured) {
		return nil
	}
	if err == nil {
		err = client.DeleteUser(ctx, uid)
	}
	if err != nil && !auth.IsUserNotFound(err) {
		log.Printf("firebase delete: %v", err)
		return errFirebaseUnavailable
	}
	return nil
}
