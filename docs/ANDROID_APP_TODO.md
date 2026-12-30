# Call4Paper Android app: open work

The app matches the API in `go_based_scraper/docs/api-spec.yaml`.

- **Device token in the URL.** `DELETE /me/devices/{token}` carries the token in the
  path. The backend hides it from its log; a later API version should take it in the
  body, as sign-out does.
- **Someday:** Bengali, a countdown widget, a submission tracker, an iOS app.
