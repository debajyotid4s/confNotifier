// Google sign-in without Firebase, as app version 0.2.0 does it. Newer versions sign
// in to Google through Firebase (firebase.go).
//
// A Google ID token is an RS256 JWT signed by Google. The signature is checked
// against Google's published keys, then the issuer, audience and expiry. The
// client is never trusted, exactly as Python's verify_oauth2_token.
package api

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// googleKeysURL is the jwks_uri of https://accounts.google.com/.well-known/openid-configuration.
const googleKeysURL = "https://www.googleapis.com/oauth2/v3/certs"

const (
	// googleKeysTTL is how long fetched keys are used; Google rotates them over days.
	googleKeysTTL = time.Hour
	// googleKeysRetry is the shortest time between two fetches, so that tokens
	// naming an unknown key cannot make the server call Google every time.
	googleKeysRetry = time.Minute
)

// googleIssuers are the `iss` values Google documents for its ID tokens.
var googleIssuers = []string{"https://accounts.google.com", "accounts.google.com"}

var (
	errGoogleInvalid     = &apiError{http.StatusUnauthorized, "Invalid Google token"}
	errGoogleUnavailable = &apiError{http.StatusServiceUnavailable, "Google sign-in is temporarily unavailable — try again"}
)

// errKeysUnavailable means Google's keys could not be fetched, which says
// nothing about the token.
var errKeysUnavailable = errors.New("google signing keys unavailable")

// verifyGoogle verifies a Google ID token issued to the app's web client.
func (s *Server) verifyGoogle(r *http.Request, token string) (identity, *apiError) {
	audience := getenvDefault("WEB_CLIENT_ID", getenvDefault("GOOGLE_CLIENT_ID", ""))
	if audience == "" {
		return identity{}, &apiError{http.StatusServiceUnavailable, "Google sign-in is not configured"}
	}
	claims, err := s.google.verify(r.Context(), token)
	if err != nil {
		log.Printf("google token rejected: %v", err)
		if errors.Is(err, errKeysUnavailable) {
			return identity{}, errGoogleUnavailable
		}
		return identity{}, errGoogleInvalid
	}
	if err := checkIDTokenClaims(claims, audience); err != nil {
		return identity{}, err
	}
	if claims.Subject == "" || claims.Email == "" {
		return identity{}, &apiError{http.StatusBadRequest, "Google token missing sub/email"}
	}
	return identity{column: "google_subject_id", id: claims.Subject, email: claims.Email, ownsEmail: claims.ownsEmail()}, nil
}

// idTokenClaims is the subset of an ID token we read.
type idTokenClaims struct {
	jwt.RegisteredClaims
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	HostedDomain  string `json:"hd"`
}

// ownsEmail reports whether Google is the authority for the address: only Gmail and
// Workspace ones are certain to still belong to the account.
func (c *idTokenClaims) ownsEmail() bool {
	return c.EmailVerified && (c.HostedDomain != "" || strings.HasSuffix(strings.ToLower(c.Email), "@gmail.com"))
}

// checkIDTokenClaims validates the audience, issuer and expiry of a token whose
// signature is already verified.
func checkIDTokenClaims(c *idTokenClaims, audience string) *apiError {
	if !slices.Contains(c.Audience, audience) || !isGoogleIssuer(c.Issuer) ||
		c.ExpiresAt == nil || c.ExpiresAt.Before(time.Now()) {
		return errGoogleInvalid
	}
	return nil
}

func isGoogleIssuer(iss string) bool { return slices.Contains(googleIssuers, iss) }

// googleKeys holds Google's public keys by key id. Safe for concurrent use.
type googleKeys struct {
	url string

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time // last successful fetch
	tried   time.Time // last fetch, successful or not
}

// verify checks an ID token's RS256 signature and returns its claims.
func (g *googleKeys) verify(ctx context.Context, raw string) (*idTokenClaims, error) {
	var claims idTokenClaims
	_, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return g.lookup(ctx, kid)
	}, jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		return nil, err
	}
	return &claims, nil
}

// lookup returns the key named kid, fetching the keys when they are old or kid
// is new. Keys already held keep working while Google cannot be reached.
func (g *googleKeys) lookup(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := g.keys[kid]
	if key != nil && time.Since(g.fetched) < googleKeysTTL {
		return key, nil
	}
	if g.keys == nil || time.Since(g.tried) > googleKeysRetry {
		g.tried = time.Now()
		keys, err := fetchGoogleKeys(ctx, g.url)
		if err != nil {
			log.Printf("google keys: %v", err)
			if key == nil {
				return nil, errKeysUnavailable
			}
			return key, nil
		}
		g.keys, g.fetched = keys, time.Now()
		key = keys[kid]
	}
	if key == nil {
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}
	return key, nil
}

func fetchGoogleKeys(ctx context.Context, url string) (map[string]*rsa.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %d", url, resp.StatusCode)
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return nil, err
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if pub, err := k.publicKey(); err == nil {
			keys[k.Kid] = pub
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("no usable RSA key in the response")
	}
	return keys, nil
}

// jwk is one RSA key of a JSON Web Key Set: base64url modulus and exponent.
type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func (k jwk) publicKey() (*rsa.PublicKey, error) {
	if k.Kty != "RSA" {
		return nil, fmt.Errorf("key type %q is not RSA", k.Kty)
	}
	n, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	e, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, err
	}
	exponent := new(big.Int).SetBytes(e)
	if len(n) < 256 || !exponent.IsInt64() || exponent.Int64() < 3 {
		return nil, errors.New("weak or malformed RSA key")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exponent.Int64())}, nil
}
