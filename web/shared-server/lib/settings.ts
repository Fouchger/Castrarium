// Trimmed shim of Seerr's server/lib/settings/index.ts: notifications are
// not in this rewrite's scope yet, but the enum is referenced by shared
// frontend types (useUser's UserSettings), so it's kept here verbatim.
export enum NotificationAgentKey {
  DISCORD = 'discord',
  EMAIL = 'email',
  GOTIFY = 'gotify',
  NTFY = 'ntfy',
  PUSHBULLET = 'pushbullet',
  PUSHOVER = 'pushover',
  SLACK = 'slack',
  TELEGRAM = 'telegram',
  WEBHOOK = 'webhook',
  WEBPUSH = 'webpush',
}
