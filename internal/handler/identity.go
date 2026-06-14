package handler

import (
	"context"
	"strings"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
)

// resolveUserIdentities best-effort resolves a set of user ids to display-only
// identities (username + name) for admin tables. Duplicates and blanks are
// dropped. A downstream failure returns nil so the caller's list still renders
// (rows fall back to the raw id client-side).
func resolveUserIdentities(ctx context.Context, userClient *client.UserClient, media *MediaProxy, ids []string) []*adminv1.AdminUserIdentity {
	seen := make(map[string]struct{}, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil
	}
	users, err := userClient.GetUsersBatch(ctx, unique)
	if err != nil {
		return nil
	}
	out := make([]*adminv1.AdminUserIdentity, 0, len(users))
	for _, u := range users {
		if u == nil {
			continue
		}
		out = append(out, &adminv1.AdminUserIdentity{
			UserId:      u.GetId(),
			Username:    u.GetUsername(),
			DisplayName: strings.TrimSpace(u.GetFirstName() + " " + u.GetLastName()),
			AvatarUrl:   media.RewriteURL(u.GetAvatarUrl()),
		})
	}
	return out
}
