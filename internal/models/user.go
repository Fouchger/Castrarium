// Package models holds the application's persisted domain types.
package models

import "time"

type UserType int

const (
	UserTypePlex     UserType = 1
	UserTypeLocal    UserType = 2
	UserTypeJellyfin UserType = 3
	UserTypeEmby     UserType = 4
)

// MediaServerType values, mirrored from Seerr's own enum (server/constants/server.ts).
// Note NOT_CONFIGURED is 4, the last member — not 0.
const (
	MediaServerTypePlex          = 1
	MediaServerTypeJellyfin      = 2
	MediaServerTypeEmby          = 3
	MediaServerTypeNotConfigured = 4
)

// Permission bits, mirrored from Seerr's own permission bitmask so the
// semantics (e.g. ADMIN=2) line up with the reference app.
const (
	PermissionNone               = 0
	PermissionAdmin              = 2
	PermissionManageSettings     = 4
	PermissionManageUsers        = 8
	PermissionManageRequests     = 16
	PermissionRequest            = 32
	PermissionAutoApprove        = 128
	PermissionAutoApproveMovie   = 256
	PermissionAutoApproveTv      = 512
	PermissionRequestAdvanced    = 8192
	PermissionRequestView        = 16384
	PermissionRequestMovie       = 262144
	PermissionRequestTv          = 524288
	PermissionAutoApprove4k      = 32768
	PermissionAutoApprove4kMovie = 65536
	PermissionAutoApprove4kTv    = 131072
	PermissionManageBlocklist    = 268435456
	PermissionViewBlocklist      = 1073741824
)

type User struct {
	ID               int
	Email            string
	Username         string
	Password         string // bcrypt hash; never serialized to the client
	UserType         UserType
	PlexID           *int
	PlexUsername     string
	PlexToken        string // never serialized to the client
	JellyfinID       *string
	JellyfinUsername string
	JellyfinToken    string // never serialized to the client
	EmbyID           *string
	EmbyUsername     string
	EmbyToken        string // never serialized to the client
	Permissions      int
	Avatar           string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Locale           string
	DiscoverRegion   string
	OriginalLanguage string
	StreamingRegion  string
}

func (u User) HasPermission(permission int) bool {
	if u.Permissions&PermissionAdmin == PermissionAdmin {
		return true
	}
	return u.Permissions&permission == permission
}

// PublicUser is the shape returned to API clients: it excludes password,
// plexToken and other fields Seerr's User.filter() also strips.
type PublicUser struct {
	ID               int                 `json:"id"`
	Email            string              `json:"email"`
	Username         string              `json:"username,omitempty"`
	DisplayName      string              `json:"displayName"`
	UserType         UserType            `json:"userType"`
	PlexUsername     string              `json:"plexUsername,omitempty"`
	JellyfinUsername string              `json:"jellyfinUsername,omitempty"`
	EmbyUsername     string              `json:"embyUsername,omitempty"`
	Permissions      int                 `json:"permissions"`
	Avatar           string              `json:"avatar"`
	Warnings         []string            `json:"warnings"`
	CreatedAt        time.Time           `json:"createdAt"`
	UpdatedAt        time.Time           `json:"updatedAt"`
	RequestCount     int                 `json:"requestCount"`
	Settings         *PublicUserSettings `json:"settings,omitempty"`
}

// PublicUserSettings is the subset of a user's saved preferences the
// frontend reads off of GET /api/v1/auth/me (e.g. to apply their saved
// locale on page load, _app.tsx's `user?.settings?.locale`). Without this,
// #292: a user's saved locale was only ever applied within the tab that
// just saved it, never on a fresh load/login.
type PublicUserSettings struct {
	Locale           string `json:"locale,omitempty"`
	DiscoverRegion   string `json:"discoverRegion,omitempty"`
	OriginalLanguage string `json:"originalLanguage,omitempty"`
	StreamingRegion  string `json:"streamingRegion,omitempty"`
}

func (u User) Public() PublicUser {
	displayName := u.Username
	if displayName == "" {
		displayName = u.PlexUsername
	}
	if displayName == "" {
		displayName = u.JellyfinUsername
	}
	if displayName == "" {
		displayName = u.EmbyUsername
	}
	if displayName == "" {
		displayName = u.Email
	}
	return PublicUser{
		ID:               u.ID,
		Email:            u.Email,
		Username:         u.Username,
		DisplayName:      displayName,
		UserType:         u.UserType,
		PlexUsername:     u.PlexUsername,
		JellyfinUsername: u.JellyfinUsername,
		EmbyUsername:     u.EmbyUsername,
		Permissions:      u.Permissions,
		Avatar:           u.Avatar,
		Warnings:         []string{},
		CreatedAt:        u.CreatedAt,
		UpdatedAt:        u.UpdatedAt,
		Settings: &PublicUserSettings{
			Locale:           u.Locale,
			DiscoverRegion:   u.DiscoverRegion,
			OriginalLanguage: u.OriginalLanguage,
			StreamingRegion:  u.StreamingRegion,
		},
	}
}
