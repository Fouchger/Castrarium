package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// getNotificationAgent and postNotificationAgent implement the GET/POST
// /api/v1/settings/notifications/{agent} pair for every agent: each is just
// "read/write one field of the settings row", mirroring upstream's own
// settings.notifications.agents.{agent} routes (server/routes/settings/notifications.ts).
func getNotificationAgent[T any](s *Server, get func(*settingsapi.Main) *T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		settings, err := settingsapi.Get(r.Context(), s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to load settings.")
			return
		}
		writeJSON(w, http.StatusOK, *get(&settings))
	}
}

func postNotificationAgent[T any](s *Server, get func(*settingsapi.Main) *T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body T
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "Invalid settings payload.")
			return
		}
		settings, err := settingsapi.Get(r.Context(), s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to load settings.")
			return
		}
		*get(&settings) = body
		if err := settingsapi.Save(r.Context(), s.DB, settings); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to save settings.")
			return
		}
		writeJSON(w, http.StatusOK, body)
	}
}

// testNotificationAgent implements POST /api/v1/settings/notifications/{agent}/test:
// sends a test notification using the (unsaved) config in the request body,
// to the signed-in admin, mirroring upstream's sendTestNotification.
func testNotificationAgent[T any](send func(T, notifications.Payload) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.UserFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "Please sign in.")
			return
		}
		var body T
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "Invalid settings payload.")
			return
		}
		err := send(body, notifications.Payload{
			Subject:    "Test Notification",
			Message:    "Check check, 1, 2, 3. Are we coming in clear?",
			NotifyUser: &user,
			NotifType:  notifications.TypeTest,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to send test notification: "+err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) registerNotificationRoutes(r interface {
	Get(string, http.HandlerFunc)
	Post(string, http.HandlerFunc)
}) {
	r.Get("/discord", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationDiscord { return &m.Notifications.Discord }))
	r.Post("/discord", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationDiscord { return &m.Notifications.Discord }))
	r.Post("/discord/test", testNotificationAgent(notifications.SendDiscord))

	r.Get("/slack", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationSlack { return &m.Notifications.Slack }))
	r.Post("/slack", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationSlack { return &m.Notifications.Slack }))
	r.Post("/slack/test", testNotificationAgent(notifications.SendSlack))

	r.Get("/telegram", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationTelegram { return &m.Notifications.Telegram }))
	r.Post("/telegram", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationTelegram { return &m.Notifications.Telegram }))
	r.Post("/telegram/test", testNotificationAgent(notifications.SendTelegram))

	r.Get("/pushbullet", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationPushbullet { return &m.Notifications.Pushbullet }))
	r.Post("/pushbullet", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationPushbullet { return &m.Notifications.Pushbullet }))
	r.Post("/pushbullet/test", testNotificationAgent(notifications.SendPushbullet))

	r.Get("/pushover", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationPushover { return &m.Notifications.Pushover }))
	r.Post("/pushover", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationPushover { return &m.Notifications.Pushover }))
	r.Post("/pushover/test", testNotificationAgent(notifications.SendPushover))

	r.Get("/webhook", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationWebhook { return &m.Notifications.Webhook }))
	r.Post("/webhook", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationWebhook { return &m.Notifications.Webhook }))
	r.Post("/webhook/test", testNotificationAgent(notifications.SendWebhook))

	r.Get("/gotify", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationGotify { return &m.Notifications.Gotify }))
	r.Post("/gotify", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationGotify { return &m.Notifications.Gotify }))
	r.Post("/gotify/test", testNotificationAgent(notifications.SendGotify))

	r.Get("/ntfy", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationNtfy { return &m.Notifications.Ntfy }))
	r.Post("/ntfy", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationNtfy { return &m.Notifications.Ntfy }))
	r.Post("/ntfy/test", testNotificationAgent(notifications.SendNtfy))

	r.Get("/email", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationEmail { return &m.Notifications.Email }))
	r.Post("/email", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationEmail { return &m.Notifications.Email }))
	r.Post("/email/test", testNotificationAgent(notifications.SendEmail))

	r.Get("/webpush", getNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationWebPush { return &m.Notifications.WebPush }))
	r.Post("/webpush", postNotificationAgent(s, func(m *settingsapi.Main) *settingsapi.NotificationWebPush { return &m.Notifications.WebPush }))
	r.Post("/webpush/test", testNotificationAgent(notifications.SendWebPush))
}
