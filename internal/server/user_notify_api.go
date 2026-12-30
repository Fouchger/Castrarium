package server

import (
	"net/http"
	"regexp"
	"strings"

	"castrarium/internal/store"
)

// The masked value Seerr returns for a saved token. Sending it back means "keep what is stored".
const maskedToken = "****************"

var (
	reDiscordID  = regexp.MustCompile(`^\d{17,20}$`)
	reChatID     = regexp.MustCompile(`^-?\d{1,20}$`)
	reThreadID   = regexp.MustCompile(`^\d{1,20}$`)
	rePushoverTk = regexp.MustCompile(`^[A-Za-z0-9]{30}$`)
	rePGP        = regexp.MustCompile(`(?s)^-----BEGIN PGP PUBLIC KEY BLOCK-----.+-----END PGP PUBLIC KEY BLOCK-----\s*$`)
)

func mask(enc string) string {
	if enc == "" {
		return ""
	}
	return maskedToken
}

// notifyView is GET /user/{id}/settings/notifications. No notification agent exists yet, so none of the
// "enabled" flags is true; the person can still store their own details for when they do.
func (a *authAPI) notifyView(n store.Notify) map[string]any {
	return map[string]any{
		"emailEnabled": false, "pgpKey": n.PGPKey,
		"discordEnabled": false, "discordEnabledTypes": 0, "discordIds": n.DiscordIDs,
		"pushbulletAccessToken": mask(n.PushbulletTokenE), "pushoverApplicationToken": mask(n.PushoverAppTokenE), "pushoverUserKey": mask(n.PushoverUserKeyE),
		"pushoverSound": n.PushoverSound, "telegramEnabled": false, "telegramBotUsername": "",
		"telegramChatId": n.TelegramChatID, "telegramMessageThreadId": n.TelegramThreadID, "telegramSendSilently": n.TelegramSilent,
		"webPushEnabled": false, "notificationTypes": n.Types,
	}
}

func (a *authAPI) getUserNotifications(w http.ResponseWriter, r *http.Request) {
	u, ok := a.ownProfile(w, r)
	if !ok {
		return
	}
	n, err := a.users.Notify(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	writeJSON(w, http.StatusOK, a.notifyView(n))
}

// saveUserNotifications merges what was sent into what is stored: only the keys present change.
func (a *authAPI) saveUserNotifications(w http.ResponseWriter, r *http.Request) {
	u, ok := a.ownProfile(w, r)
	if !ok {
		return
	}
	var body struct {
		PGPKey                   *string        `json:"pgpKey"`
		DiscordIDs               *[]string      `json:"discordIds"`
		PushbulletAccessToken    *string        `json:"pushbulletAccessToken"`
		PushoverApplicationToken *string        `json:"pushoverApplicationToken"`
		PushoverUserKey          *string        `json:"pushoverUserKey"`
		PushoverSound            *string        `json:"pushoverSound"`
		TelegramChatID           *string        `json:"telegramChatId"`
		TelegramThreadID         *string        `json:"telegramMessageThreadId"`
		TelegramSendSilently     *bool          `json:"telegramSendSilently"`
		NotificationTypes        map[string]int `json:"notificationTypes"`
	}
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	n, err := a.users.Notify(ctx, u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	bad := func(msg string) { writeErr(w, http.StatusBadRequest, msg) }
	// a token field: the mask or nothing keeps the stored value; an empty string clears it
	token := func(in *string, cur *string, re *regexp.Regexp, what string) bool {
		if in == nil || *in == maskedToken {
			return true
		}
		v := strings.TrimSpace(*in)
		if v == "" {
			*cur = ""
			return true
		}
		if (re != nil && !re.MatchString(v)) || len(v) > 200 {
			bad("invalid " + what)
			return false
		}
		sealed, err := a.box.Seal(v)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to save")
			return false
		}
		*cur = sealed
		return true
	}
	if body.PGPKey != nil {
		k := strings.TrimSpace(*body.PGPKey)
		if k != "" && (len(k) > 16384 || !rePGP.MatchString(k)) {
			bad("invalid PGP public key")
			return
		}
		n.PGPKey = k
	}
	if body.DiscordIDs != nil {
		ids := []string{}
		for _, id := range *body.DiscordIDs {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			if !reDiscordID.MatchString(id) || len(ids) >= 10 {
				bad("invalid Discord user ID")
				return
			}
			ids = append(ids, id)
		}
		n.DiscordIDs = ids
	}
	if !token(body.PushbulletAccessToken, &n.PushbulletTokenE, nil, "access token") ||
		!token(body.PushoverApplicationToken, &n.PushoverAppTokenE, rePushoverTk, "application token") ||
		!token(body.PushoverUserKey, &n.PushoverUserKeyE, rePushoverTk, "user or group key") {
		return
	}
	if body.PushoverSound != nil {
		if len(*body.PushoverSound) > 40 {
			bad("invalid sound")
			return
		}
		n.PushoverSound = *body.PushoverSound
	}
	if body.TelegramChatID != nil {
		v := strings.TrimSpace(*body.TelegramChatID)
		if v != "" && !reChatID.MatchString(v) {
			bad("invalid chat ID")
			return
		}
		n.TelegramChatID = v
	}
	if body.TelegramThreadID != nil {
		v := strings.TrimSpace(*body.TelegramThreadID)
		if v != "" && !reThreadID.MatchString(v) {
			bad("invalid thread ID")
			return
		}
		n.TelegramThreadID = v
	}
	if body.TelegramSendSilently != nil {
		n.TelegramSilent = *body.TelegramSendSilently
	}
	for agent, bits := range body.NotificationTypes { // unknown agents are dropped, as in Seerr
		for _, known := range store.NotifyAgents {
			if agent == known {
				n.Types[agent] = bits & store.AllNotifications
			}
		}
	}
	if err := a.users.SaveNotify(ctx, u.ID, n); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save")
		return
	}
	writeJSON(w, http.StatusOK, a.notifyView(n))
}
