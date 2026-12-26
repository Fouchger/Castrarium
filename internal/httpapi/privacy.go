package httpapi

import (
	"context"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// redactUser returns u as the viewer may see it: everyone's contact details and
// preferences are limited to the user themself and MANAGE_USERS.
func redactUser(viewer models.User, u models.PublicUser) models.PublicUser {
	if viewer.ID == u.ID || viewer.HasPermission(models.PermissionManageUsers) {
		return u
	}
	// The display name falls back to the email address.
	if u.DisplayName == u.Email {
		u.DisplayName = fmt.Sprintf("User #%d", u.ID)
	}
	u.Email = ""
	u.Settings = nil
	return u
}

// redactRequest applies redactUser to the people attached to a request.
func redactRequest(ctx context.Context, req models.MediaRequest) models.MediaRequest {
	viewer, _ := auth.UserFromContext(ctx)
	req.RequestedBy = redactUser(viewer, req.RequestedBy)
	if req.ModifiedBy != nil {
		modifier := redactUser(viewer, *req.ModifiedBy)
		req.ModifiedBy = &modifier
	}
	return req
}

func redactRequests(ctx context.Context, requests []models.MediaRequest) []models.MediaRequest {
	for i := range requests {
		requests[i] = redactRequest(ctx, requests[i])
	}
	return requests
}

// redactBlocklistEntry applies redactUser to whoever added the entry.
func redactBlocklistEntry(viewer models.User, e db.BlocklistEntry) db.BlocklistEntry {
	if e.User != nil {
		user := redactUser(viewer, *e.User)
		e.User = &user
	}
	return e
}
