package notifications

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

func postJSON(endpoint string, headers map[string]string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s returned status %d", endpoint, resp.StatusCode)
	}
	return nil
}

func discordMessage(subject, body string) string {
	if body == "" {
		return subject
	}
	return subject + "\n" + body
}

type discordEmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordEmbed struct {
	Title       string              `json:"title"`
	Description string              `json:"description,omitempty"`
	Color       int                 `json:"color"`
	Thumbnail   *discordThumbnail   `json:"thumbnail,omitempty"`
	Fields      []discordEmbedField `json:"fields,omitempty"`
}

type discordThumbnail struct {
	URL string `json:"url"`
}

func discordPayload(opts settingsapi.NotificationDiscord, content string, payload Payload) map[string]any {
	embed := discordEmbed{
		Title:       payload.Subject,
		Description: payload.Message,
		Color:       0x8457e5,
	}
	if opts.EmbedPoster && payload.Image != "" {
		embed.Thumbnail = &discordThumbnail{URL: payload.Image}
	}
	for _, e := range payload.Extra {
		embed.Fields = append(embed.Fields, discordEmbedField{Name: e.Name, Value: e.Value, Inline: true})
	}
	body := map[string]any{
		"content": content,
		"embeds":  []discordEmbed{embed},
	}
	if opts.BotUsername != "" {
		body["username"] = opts.BotUsername
	}
	if opts.BotAvatarURL != "" {
		body["avatar_url"] = opts.BotAvatarURL
	}
	return body
}

func discordEndpoint(webhookURL, threadID string) string {
	if threadID == "" {
		return webhookURL
	}
	sep := "?"
	if strings.Contains(webhookURL, "?") {
		sep = "&"
	}
	return webhookURL + sep + "thread_id=" + url.QueryEscape(threadID)
}

func sendDiscord(opts settingsapi.NotificationDiscord, payload Payload) error {
	if opts.WebhookURL == "" {
		return errors.New("discord webhook URL is not configured")
	}
	content := ""
	if opts.EnableMentions && opts.WebhookRoleID != "" {
		content = "<@&" + opts.WebhookRoleID + ">"
	}
	return postJSON(discordEndpoint(opts.WebhookURL, opts.WebhookThreadID), nil, discordPayload(opts, content, payload))
}

// sendDiscordMentions is the per-user variant: @-mentions each of the
// user's own linked Discord IDs instead of (or alongside) the role mention.
func sendDiscordMentions(opts settingsapi.NotificationDiscord, discordIDs []string, payload Payload) error {
	if opts.WebhookURL == "" {
		return errors.New("discord webhook URL is not configured")
	}
	mentions := make([]string, len(discordIDs))
	for i, id := range discordIDs {
		mentions[i] = "<@" + id + ">"
	}
	return postJSON(discordEndpoint(opts.WebhookURL, opts.WebhookThreadID), nil, discordPayload(opts, strings.Join(mentions, " "), payload))
}

func sendSlack(opts settingsapi.NotificationSlack, payload Payload) error {
	if opts.WebhookURL == "" {
		return errors.New("slack webhook URL is not configured")
	}
	text := "*" + payload.Subject + "*"
	if payload.Message != "" {
		text += "\n" + payload.Message
	}
	return postJSON(opts.WebhookURL, nil, map[string]any{"text": text})
}

func sendTelegram(opts settingsapi.NotificationTelegram, chatID, messageThreadID string, sendSilently bool, payload Payload) error {
	if opts.BotAPI == "" || chatID == "" {
		return errors.New("telegram bot token or chat ID is not configured")
	}
	form := url.Values{}
	form.Set("chat_id", chatID)
	form.Set("text", discordMessage(payload.Subject, payload.Message))
	if messageThreadID != "" {
		form.Set("message_thread_id", messageThreadID)
	}
	if sendSilently {
		form.Set("disable_notification", "true")
	}
	resp, err := httpClient.PostForm("https://api.telegram.org/bot"+opts.BotAPI+"/sendMessage", form)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("telegram returned status %d", resp.StatusCode)
	}
	return nil
}

func sendPushbullet(opts settingsapi.NotificationPushbullet, payload Payload) error {
	if opts.AccessToken == "" {
		return errors.New("pushbullet access token is not configured")
	}
	body := map[string]any{
		"type":  "note",
		"title": payload.Subject,
		"body":  payload.Message,
	}
	if opts.ChannelTag != "" {
		body["channel_tag"] = opts.ChannelTag
	}
	return postJSON("https://api.pushbullet.com/v2/pushes", map[string]string{"Access-Token": opts.AccessToken}, body)
}

func sendPushover(opts settingsapi.NotificationPushover, appToken, userKey, sound string, payload Payload) error {
	if appToken == "" || userKey == "" {
		return errors.New("pushover application token or user key is not configured")
	}
	form := url.Values{}
	form.Set("token", appToken)
	form.Set("user", userKey)
	form.Set("title", payload.Subject)
	form.Set("message", payload.Message)
	if sound != "" {
		form.Set("sound", sound)
	}
	resp, err := httpClient.PostForm("https://api.pushover.net/1/messages.json", form)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("pushover returned status %d", resp.StatusCode)
	}
	return nil
}

// sendWebhook posts a fixed JSON shape, not opts.JSONPayload's Mustache-style
// template (not implemented here): {subject, message, image, extra}.
func sendWebhook(opts settingsapi.NotificationWebhook, payload Payload) error {
	if opts.WebhookURL == "" {
		return errors.New("webhook URL is not configured")
	}
	headers := map[string]string{}
	if opts.AuthHeader != "" {
		headers["Authorization"] = opts.AuthHeader
	}
	for _, h := range opts.CustomHeaders {
		if h.Key != "" {
			headers[h.Key] = h.Value
		}
	}
	extra := map[string]string{}
	for _, e := range payload.Extra {
		extra[e.Name] = e.Value
	}
	return postJSON(opts.WebhookURL, headers, map[string]any{
		"subject": payload.Subject,
		"message": payload.Message,
		"image":   payload.Image,
		"extra":   extra,
	})
}

func sendGotify(opts settingsapi.NotificationGotify, payload Payload) error {
	if opts.URL == "" || opts.Token == "" {
		return errors.New("gotify URL or token is not configured")
	}
	endpoint := strings.TrimRight(opts.URL, "/") + "/message?token=" + url.QueryEscape(opts.Token)
	return postJSON(endpoint, nil, map[string]any{
		"title":    payload.Subject,
		"message":  payload.Message,
		"priority": opts.Priority,
	})
}

func sendNtfy(opts settingsapi.NotificationNtfy, payload Payload) error {
	if opts.URL == "" || opts.Topic == "" {
		return errors.New("ntfy URL or topic is not configured")
	}
	endpoint := strings.TrimRight(opts.URL, "/") + "/" + opts.Topic
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(payload.Message))
	if err != nil {
		return err
	}
	req.Header.Set("Title", payload.Subject)
	if opts.Tags != "" {
		req.Header.Set("Tags", opts.Tags)
	}
	if opts.Priority > 0 {
		req.Header.Set("Priority", fmt.Sprintf("%d", opts.Priority))
	}
	if opts.AuthMethodToken && opts.Token != "" {
		req.Header.Set("Authorization", "Bearer "+opts.Token)
	} else if opts.AuthMethodUsernamePassword && opts.Username != "" {
		req.SetBasicAuth(opts.Username, opts.Password)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("ntfy returned status %d", resp.StatusCode)
	}
	return nil
}

// sendEmail sends a plain-text email to payload.NotifyUser's address only:
// this rewrite has no admin-email-roster lookup, so admin-wide email
// notifications (sent to every MANAGE_REQUESTS admin upstream) are not
// delivered here, only the per-request "notify the requester" email.
func sendEmail(opts settingsapi.NotificationEmail, payload Payload) error {
	if opts.SmtpHost == "" {
		return errors.New("SMTP host is not configured")
	}
	if payload.NotifyUser == nil || payload.NotifyUser.Email == "" {
		return nil
	}
	from := opts.EmailFrom
	if from == "" {
		from = opts.AuthUser
	}
	addr := fmt.Sprintf("%s:%d", opts.SmtpHost, opts.SmtpPort)
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n%s\r\n",
		from, payload.NotifyUser.Email, payload.Subject, payload.Message)

	var auth smtp.Auth
	if opts.AuthUser != "" {
		auth = smtp.PlainAuth("", opts.AuthUser, opts.AuthPass, opts.SmtpHost)
	}

	switch {
	case opts.Secure:
		return sendEmailTLS(addr, opts.SmtpHost, auth, from, payload.NotifyUser.Email, []byte(msg), opts.AllowSelfSigned)
	case opts.IgnoreTLS:
		return sendEmailNoTLS(addr, opts.SmtpHost, auth, from, payload.NotifyUser.Email, []byte(msg))
	case opts.RequireTLS:
		return sendEmailStartTLSRequired(addr, opts.SmtpHost, auth, from, payload.NotifyUser.Email, []byte(msg), opts.AllowSelfSigned)
	default:
		return smtp.SendMail(addr, auth, from, []string{payload.NotifyUser.Email}, []byte(msg))
	}
}

// sendEmailNoTLS mirrors smtp.SendMail but never calls StartTLS, even when
// the server advertises it, for the "None" encryption option.
func sendEmailNoTLS(addr, host string, auth smtp.Auth, from, to string, msg []byte) error {
	client, err := smtp.Dial(addr)
	if err != nil {
		return err
	}
	defer client.Close()
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	return deliverEmail(client, from, to, msg)
}

// sendEmailStartTLSRequired mirrors smtp.SendMail but fails instead of
// silently sending in plaintext when the server doesn't offer STARTTLS,
// for the "Always use STARTTLS" option.
func sendEmailStartTLSRequired(addr, host string, auth smtp.Auth, from, to string, msg []byte, allowSelfSigned bool) error {
	client, err := smtp.Dial(addr)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("SMTP server does not support STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: host, InsecureSkipVerify: allowSelfSigned}); err != nil {
		return err
	}
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	return deliverEmail(client, from, to, msg)
}

func deliverEmail(client *smtp.Client, from, to string, msg []byte) error {
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// sendWebPush always fails: this rewrite serves no VAPID keys, service
// worker or push-subscription storage, so there is nothing to deliver to.
func sendWebPush(_ settingsapi.NotificationWebPush, _ Payload) error {
	return errors.New("Web Push is not implemented in this rewrite (requires HTTPS, VAPID keys and a service worker)")
}

// Exported wrappers, one per agent, all with the signature (opts, Payload)
// error so httpapi's generic test-send handler can call any of them.
func SendDiscord(opts settingsapi.NotificationDiscord, payload Payload) error { return sendDiscord(opts, payload) }
func SendSlack(opts settingsapi.NotificationSlack, payload Payload) error     { return sendSlack(opts, payload) }
func SendTelegram(opts settingsapi.NotificationTelegram, payload Payload) error {
	return sendTelegram(opts, opts.ChatID, opts.MessageThreadID, opts.SendSilently, payload)
}
func SendPushbullet(opts settingsapi.NotificationPushbullet, payload Payload) error {
	return sendPushbullet(opts, payload)
}
func SendPushover(opts settingsapi.NotificationPushover, payload Payload) error {
	return sendPushover(opts, opts.AccessToken, opts.UserToken, opts.Sound, payload)
}
func SendWebhook(opts settingsapi.NotificationWebhook, payload Payload) error { return sendWebhook(opts, payload) }
func SendGotify(opts settingsapi.NotificationGotify, payload Payload) error   { return sendGotify(opts, payload) }
func SendNtfy(opts settingsapi.NotificationNtfy, payload Payload) error       { return sendNtfy(opts, payload) }
func SendEmail(opts settingsapi.NotificationEmail, payload Payload) error    { return sendEmail(opts, payload) }
func SendWebPush(opts settingsapi.NotificationWebPush, payload Payload) error { return sendWebPush(opts, payload) }

func sendEmailTLS(addr, host string, auth smtp.Auth, from, to string, msg []byte, allowSelfSigned bool) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host, InsecureSkipVerify: allowSelfSigned})
	if err != nil {
		return err
	}
	defer conn.Close()
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	return deliverEmail(client, from, to, msg)
}
