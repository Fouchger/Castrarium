package httpapi

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
)

func TestRedactUser(t *testing.T) {
	target := models.User{ID: 5, Email: "a@example.test"}.Public()

	other := redactUser(models.User{ID: 6, Permissions: models.PermissionManageRequests}, target)
	if other.Email != "" || other.DisplayName != "User #5" || other.Settings != nil {
		t.Errorf("another user can see private details: %+v", other)
	}
	for name, viewer := range map[string]models.User{
		"self":    {ID: 5},
		"manager": {ID: 6, Permissions: models.PermissionManageUsers},
		"admin":   {ID: 6, Permissions: models.PermissionAdmin},
	} {
		if got := redactUser(viewer, target); got.Email != target.Email {
			t.Errorf("%s: email hidden", name)
		}
	}
}
