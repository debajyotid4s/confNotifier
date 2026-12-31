// The announcement of a new version of the app: one push to every installed app, and
// the page that the versions before 1.3.1 open from it.
package api

import (
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"confnotifier/internal/store"
)

const (
	// releaseURL is where the newest version is downloaded.
	releaseURL = "https://github.com/debajyotid4s/confNotifier/releases/latest"
	// updatePage is an id that no conference has. From a push, the versions before
	// 1.3.1 can open a conference but not a web page. So they open this one, a page
	// about the new version, whose "Official Website" button leads to releaseURL.
	updatePage = 2_000_000_000
)

var versionNumber = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// handleNotifyUpdate tells every installed app that a version is out, once per
// version. An app that has it already shows nothing.
func (s *Server) handleNotifyUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version string `json:"version"`
	}
	if err := jsonBody(r, &in); err != nil || !versionNumber.MatchString(in.Version) {
		writeError(w, http.StatusBadRequest, `Send the version as {"version": "1.2.3"}`)
		return
	}
	topic, title, body, data := broadcastTopic, "Call4Paper "+in.Version+" is out", updateBody, updateData(in.Version)
	sent, err := s.queueOnce(r.Context(), "push:update:"+in.Version, time.Time{}, func(tx pgx.Tx) (bool, error) {
		_, err := store.EnqueueOutbox(r.Context(), tx, "update", body, nil, &topic, &title, &data, nil)
		return true, err
	})
	if err != nil {
		writeDBError(w, "queue update push", err)
		return
	}
	if !sent {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": false, "message": "Already sent for this version"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": true, "topic": topic, "title": title, "body": body})
}

// updateBody is what the versions before 1.3.1 show. Later ones have their own words,
// because a tap takes them to GitHub at once.
const updateBody = "Please update to the latest version. Tap here, then tap “Official Website” to download it from GitHub:\n" + releaseURL

// updateData is what the app acts on: conference_id for the versions before 1.3.1,
// version and link for the others.
func updateData(version string) string {
	return pushData(map[string]string{
		"type": "update", "version": version, "link": releaseURL, "conference_id": strconv.Itoa(updatePage),
	})
}

// updatePageJSON is the page about the new version, in the form of a conference.
func updatePageJSON() map[string]any {
	return conferenceJSON(conferenceRow{
		id:        updatePage,
		title:     "A new version of Call4Paper is out",
		organizer: "Tap “Official Website” to download it from GitHub, then open the file to install it. Your bookmarks stay.",
		website:   releaseURL,
	}, nowDate())
}
