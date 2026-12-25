// Mirrors Seerr's server/interfaces/api/settingsInterfaces.ts exactly, so
// ported components (written against the real type) need no changes. Some
// fields (movie4kEnabled, vapidPublic, emailEnabled, ...) belong to
// features not yet ported; the Go backend returns sensible defaults for
// them (false/empty) until those features land.
export interface PublicSettingsResponse {
  initialized: boolean;
  applicationTitle: string;
  applicationUrl: string;
  hideAvailable: boolean;
  hideBlocklisted: boolean;
  hideRequested: boolean;
  localLogin: boolean;
  mediaServerLogin: boolean;
  movie4kEnabled: boolean;
  series4kEnabled: boolean;
  discoverRegion: string;
  streamingRegion: string;
  originalLanguage: string;
  mediaServerType: number;
  partialRequestsEnabled: boolean;
  enableSpecialEpisodes: boolean;
  cacheImages: boolean;
  vapidPublic: string;
  enablePushRegistration: boolean;
  locale: string;
  emailEnabled: boolean;
  newPlexLogin: boolean;
  youtubeUrl: string;
  versionCheck: boolean;
  plexClientIdentifier: string;
  // Theme and colorImpairedMode have no Seerr/Jellyseerr upstream
  // equivalent — a local addition (ported from Prowlarr's own UI settings,
  // see issue #75), not part of the otherwise-exact mirror described above.
  theme: 'light' | 'dark' | 'auto';
  colorImpairedMode: boolean;
  // Mirrors Radarr's/Sonarr's own Settings > UI tab (Calendar/Movies/Dates
  // sections) — see issue #268. Another local addition, no Seerr upstream
  // equivalent.
  uiSettings: UISettings;
}

export interface UISettings {
  calendarFirstDayOfWeek: 'sunday' | 'monday';
  calendarWeekColumnHeader: string;
  movieRuntimeFormat: 'hoursMinutes' | 'minutes';
  shortDateFormat: string;
  longDateFormat: string;
  timeFormat: string;
  showRelativeDates: boolean;
}
