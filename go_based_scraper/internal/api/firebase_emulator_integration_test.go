// Firebase sign-in from end to end: sign-up, email verification, password reset and
// Google, against Google's Firebase Auth emulator. The calls to the emulator are the
// ones the Android SDK makes. Skipped without FIREBASE_AUTH_EMULATOR_HOST; see
// .github/workflows/ci.yml for how to run it.
//go:build integration

package api

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

const emulatorProject = "demo-call4paper"

type firebaseEmulator struct {
	t    *testing.T
	host string
}

func startFirebase(t *testing.T) *firebaseEmulator {
	t.Helper()
	host := os.Getenv("FIREBASE_AUTH_EMULATOR_HOST")
	if host == "" {
		t.Skip("FIREBASE_AUTH_EMULATOR_HOST not set")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	account, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": emulatorProject, "client_email": "test@" + emulatorProject + ".iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": "https://example.invalid",
	})
	t.Setenv("FIREBASE_SERVICE_ACCOUNT_JSON", string(account))
	f := &firebaseEmulator{t, host}
	req, _ := http.NewRequest("DELETE", "http://"+host+"/emulator/v1/projects/"+emulatorProject+"/accounts", nil)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 200 {
		t.Fatalf("clear the emulator: %v %v", resp, err)
	}
	return f
}

// post calls the Identity Toolkit API the way the app's SDK does.
func (f *firebaseEmulator) post(method string, body map[string]any) map[string]any {
	f.t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post("http://"+f.host+"/identitytoolkit.googleapis.com/v1/accounts:"+method+"?key=fake", "application/json", bytes.NewReader(raw))
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 {
		f.t.Fatalf("accounts:%s = %d %v", method, resp.StatusCode, out)
	}
	return out
}

// mailedCode is the code in the last email Firebase "sent" to the address.
func (f *firebaseEmulator) mailedCode(kind, email string) string {
	f.t.Helper()
	resp, err := http.Get("http://" + f.host + "/emulator/v1/projects/" + emulatorProject + "/oobCodes")
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		OobCodes []struct{ Email, RequestType, OobCode string }
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	code := ""
	for _, c := range out.OobCodes {
		if c.Email == email && c.RequestType == kind {
			code = c.OobCode
		}
	}
	if code == "" {
		f.t.Fatalf("no %s email for %s in %+v", kind, email, out)
	}
	return code
}

func (f *firebaseEmulator) signIn(email, password string) string {
	f.t.Helper()
	out := f.post("signInWithPassword", map[string]any{"email": email, "password": password, "returnSecureToken": true})
	return out["idToken"].(string)
}

// google signs in with a Google account through Firebase.
func (f *firebaseEmulator) google(sub, email string) string {
	f.t.Helper()
	claims := fmt.Sprintf(`{"sub":%q,"email":%q,"email_verified":true}`, sub, email)
	out := f.post("signInWithIdp", map[string]any{"requestUri": "http://localhost", "returnSecureToken": true, "returnIdpCredential": true,
		"postBody": "providerId=google.com&id_token=" + url.QueryEscape(claims)})
	return out["idToken"].(string)
}

func (l *live) firebaseLogin(want int, idToken string) (jwt, userID string) {
	l.t.Helper()
	var out struct {
		Token string
		User  struct{ ID string }
	}
	_ = json.Unmarshal([]byte(l.call(want, "POST", "/auth/login", "", fmt.Sprintf(`{"provider":"firebase","id_token":%q}`, idToken))), &out)
	return out.Token, out.User.ID
}

func TestLiveFirebaseSignIn(t *testing.T) {
	f := startFirebase(t)
	l := startLive(t)
	const alice = "alice@example.org"

	// Sign-up: no account here until the address is verified.
	signedUp := f.post("signUp", map[string]any{"email": alice, "password": "first-pass-1", "returnSecureToken": true})["idToken"].(string)
	l.firebaseLogin(403, signedUp)
	if n := l.count("SELECT count(*) FROM users"); n != 0 {
		t.Errorf("%d users before verification, want 0", n)
	}
	f.post("sendOobCode", map[string]any{"requestType": "VERIFY_EMAIL", "idToken": signedUp})
	f.post("update", map[string]any{"oobCode": f.mailedCode("VERIFY_EMAIL", alice)})
	// The token from before the click still says "not verified"; Firebase knows better.
	phone, id := l.firebaseLogin(200, signedUp)
	l.call(200, "GET", "/me", phone, "")
	l.register(201, phone, fcmToken("phone"))

	// A normal second sign-in, on a tablet, leaves the phone signed in.
	tablet, sameID := l.firebaseLogin(200, f.signIn(alice, "first-pass-1"))
	if sameID != id {
		t.Errorf("second sign-in made another account: %s and %s", id, sameID)
	}
	l.call(200, "GET", "/me", phone, "")

	// Forgotten password: the old password's tokens stop working, and the first
	// sign-in with the new one ends every older session.
	stolen := f.signIn(alice, "first-pass-1")
	time.Sleep(1100 * time.Millisecond) // Firebase counts in whole seconds
	f.post("sendOobCode", map[string]any{"requestType": "PASSWORD_RESET", "email": alice})
	f.post("resetPassword", map[string]any{"oobCode": f.mailedCode("PASSWORD_RESET", alice), "newPassword": "second-pass-2"})
	l.firebaseLogin(401, stolen)
	fresh, sameID := l.firebaseLogin(200, f.signIn(alice, "second-pass-2"))
	if sameID != id {
		t.Errorf("sign-in after the reset made another account")
	}
	l.call(200, "GET", "/me", fresh, "")
	l.call(401, "GET", "/me", phone, "")
	l.call(401, "GET", "/me", tablet, "")
	if n := l.count("SELECT count(*) FROM device_tokens"); n != 0 {
		t.Errorf("%d devices of ended sessions left, want 0", n)
	}
	again, _ := l.firebaseLogin(200, f.signIn(alice, "second-pass-2"))
	l.call(200, "GET", "/me", fresh, "") // only once
	l.call(200, "GET", "/me", again, "")

	l.firebaseLogin(401, "garbage")
	l.firebaseLogin(401, strings.Replace(fresh, ".", ".x", 1))

	// Deleting the account also deletes the sign-in, and the address is free again.
	idToken := f.signIn(alice, "second-pass-2")
	l.call(200, "DELETE", "/me", again, "")
	l.call(401, "GET", "/me", again, "")
	l.firebaseLogin(401, idToken)
	f.post("signUp", map[string]any{"email": alice, "password": "third-pass-3", "returnSecureToken": true})
}

// TestLiveFirebaseKeepsAccounts: whoever signed up with app 0.2.0 through Google, or
// in an earlier Firebase project, keeps the account and its bookmarks.
func TestLiveFirebaseKeepsAccounts(t *testing.T) {
	f := startFirebase(t)
	l := startLive(t)
	conf := l.save(map[string]any{"title": "Conf", "website": "https://c.example.org", "abstract_deadline": inDays(5)})
	old := l.login("bob")
	l.call(201, "POST", fmt.Sprintf("/me/bookmarks/%d", conf), old, "")

	now, _ := l.firebaseLogin(200, f.google("bob-google", "Bob@example.org"))
	if got := l.names("/me/bookmarks", now); got != "Conf" {
		t.Errorf("bookmarks after moving to Firebase = %q, want Conf", got)
	}
	if n := l.count("SELECT count(*) FROM users WHERE google_subject_id IS NOT NULL AND firebase_uid IS NOT NULL"); n != 1 {
		t.Errorf("%d linked accounts, want 1", n)
	}
	l.exec("UPDATE users SET firebase_uid = 'uid-of-another-project'")
	l.firebaseLogin(200, f.google("bob-google", "bob@example.org"))
	if n := l.count("SELECT count(*) FROM users"); n != 1 {
		t.Errorf("%d accounts, want 1", n)
	}
}
