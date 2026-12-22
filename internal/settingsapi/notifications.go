package settingsapi

// NotificationsSettings mirrors upstream's NotificationAgents shape
// (server/lib/settings/index.ts), one struct per agent instead of a
// generic NotificationAgentConfig<Options>, since Go has no interface
// inheritance to lean on there.
type NotificationsSettings struct {
	Discord    NotificationDiscord    `json:"discord"`
	Slack      NotificationSlack      `json:"slack"`
	Telegram   NotificationTelegram   `json:"telegram"`
	Pushbullet NotificationPushbullet `json:"pushbullet"`
	Pushover   NotificationPushover   `json:"pushover"`
	Webhook    NotificationWebhook    `json:"webhook"`
	Gotify     NotificationGotify     `json:"gotify"`
	Ntfy       NotificationNtfy       `json:"ntfy"`
	Email      NotificationEmail      `json:"email"`
	WebPush    NotificationWebPush    `json:"webpush"`
}

type NotificationDiscord struct {
	Enabled         bool   `json:"enabled"`
	EmbedPoster     bool   `json:"embedPoster"`
	Types           int    `json:"types"`
	BotUsername     string `json:"botUsername,omitempty"`
	BotAvatarURL    string `json:"botAvatarUrl,omitempty"`
	WebhookURL      string `json:"webhookUrl"`
	WebhookRoleID   string `json:"webhookRoleId,omitempty"`
	WebhookThreadID string `json:"webhookThreadId,omitempty"`
	EnableMentions  bool   `json:"enableMentions"`
}

type NotificationSlack struct {
	Enabled     bool   `json:"enabled"`
	EmbedPoster bool   `json:"embedPoster"`
	Types       int    `json:"types"`
	WebhookURL  string `json:"webhookUrl"`
}

type NotificationTelegram struct {
	Enabled         bool   `json:"enabled"`
	EmbedPoster     bool   `json:"embedPoster"`
	Types           int    `json:"types"`
	BotUsername     string `json:"botUsername,omitempty"`
	BotAPI          string `json:"botAPI"`
	ChatID          string `json:"chatId"`
	MessageThreadID string `json:"messageThreadId"`
	SendSilently    bool   `json:"sendSilently"`
}

type NotificationPushbullet struct {
	Enabled     bool   `json:"enabled"`
	Types       int    `json:"types"`
	AccessToken string `json:"accessToken"`
	ChannelTag  string `json:"channelTag,omitempty"`
}

type NotificationPushover struct {
	Enabled     bool   `json:"enabled"`
	EmbedPoster bool   `json:"embedPoster"`
	Types       int    `json:"types"`
	AccessToken string `json:"accessToken"`
	UserToken   string `json:"userToken"`
	Sound       string `json:"sound"`
}

type NotificationWebhookHeader struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type NotificationWebhook struct {
	Enabled          bool                        `json:"enabled"`
	Types            int                         `json:"types"`
	WebhookURL       string                      `json:"webhookUrl"`
	JSONPayload      string                      `json:"jsonPayload"`
	AuthHeader       string                      `json:"authHeader,omitempty"`
	CustomHeaders    []NotificationWebhookHeader `json:"customHeaders,omitempty"`
	SupportVariables bool                        `json:"supportVariables"`
}

type NotificationGotify struct {
	Enabled  bool   `json:"enabled"`
	Types    int    `json:"types"`
	URL      string `json:"url"`
	Token    string `json:"token"`
	Priority int    `json:"priority"`
}

type NotificationNtfy struct {
	Enabled                    bool   `json:"enabled"`
	Types                      int    `json:"types"`
	URL                        string `json:"url"`
	Topic                      string `json:"topic"`
	Tags                       string `json:"tags,omitempty"`
	AuthMethodUsernamePassword bool   `json:"authMethodUsernamePassword"`
	Username                   string `json:"username,omitempty"`
	Password                   string `json:"password,omitempty"`
	AuthMethodToken            bool   `json:"authMethodToken"`
	Token                      string `json:"token,omitempty"`
	Priority                   int    `json:"priority,omitempty"`
}

type NotificationEmail struct {
	Enabled           bool   `json:"enabled"`
	Types             int    `json:"types"`
	UserEmailRequired bool   `json:"userEmailRequired"`
	EmailFrom         string `json:"emailFrom"`
	SmtpHost          string `json:"smtpHost"`
	SmtpPort          int    `json:"smtpPort"`
	Secure            bool   `json:"secure"`
	IgnoreTLS         bool   `json:"ignoreTls"`
	RequireTLS        bool   `json:"requireTls"`
	AuthUser          string `json:"authUser,omitempty"`
	AuthPass          string `json:"authPass,omitempty"`
	AllowSelfSigned   bool   `json:"allowSelfSigned"`
	SenderName        string `json:"senderName"`
}

// NotificationWebPush mirrors upstream's base NotificationAgentConfig: no
// agent-specific options, since this rewrite serves no VAPID keys or
// service worker and so never actually delivers a push (the settings page
// keeps the same "must be served over HTTPS" caveat upstream shows).
type NotificationWebPush struct {
	Enabled     bool `json:"enabled"`
	EmbedPoster bool `json:"embedPoster"`
	Types       int  `json:"types"`
}
