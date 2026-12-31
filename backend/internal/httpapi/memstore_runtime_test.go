package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"reflect"
	"time"

	"golang.org/x/crypto/bcrypt"

	"go-ai-baseline/internal/iot"
)

func randomTestCredential() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(value[:])
}

var (
	testAdminToken  = randomTestCredential()
	testViewerToken = randomTestCredential()
	testPassword    = randomTestCredential()
)

var memTestPasswordHash = func() string {
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(hash)
}()

type memToken struct {
	principal iot.Principal
	expiresAt time.Time
}

var (
	_ iot.BusinessStore = (*memStore)(nil)
	_ iot.AuthStore     = (*memStore)(nil)
)

func testTenant(ctx context.Context) int64 { return iot.TenantIDFromContext(ctx) }

func testActor(ctx context.Context) string {
	if p, ok := iot.PrincipalFromContext(ctx); ok {
		return p.Username
	}
	return ""
}

func userKey(tenant int64, username string) string {
	return fmt.Sprintf("%d/%s", tenant, username)
}

func (s *memStore) seedAuth() {
	s.users[userKey(1, "admin")] = iot.UserAccount{
		ID: 1, TenantID: 1, Username: "admin", PasswordHash: memTestPasswordHash, Status: 1, TenantStatus: 1,
	}
	s.perms[1] = []string{iot.PermRead, iot.PermWrite, iot.PermServiceCall}
	s.users[userKey(1, "viewer")] = iot.UserAccount{
		ID: 2, TenantID: 1, Username: "viewer", PasswordHash: memTestPasswordHash, Status: 1, TenantStatus: 1,
	}
	s.perms[2] = []string{iot.PermRead}
	expires := time.Now().UTC().Add(24 * time.Hour)
	s.tokens[iot.HashAccessToken(testAdminToken)] = memToken{
		principal: iot.Principal{TenantID: 1, UserID: 1, Username: "admin", Permissions: append([]string{}, s.perms[1]...)},
		expiresAt: expires,
	}
	s.tokens[iot.HashAccessToken(testViewerToken)] = memToken{
		principal: iot.Principal{TenantID: 1, UserID: 2, Username: "viewer", Permissions: append([]string{}, s.perms[2]...)},
		expiresAt: expires,
	}
}

func sameJSONValue(a, b any) bool {
	return reflect.DeepEqual(a, b)
}

func (s *memStore) FindUserByUsername(ctx context.Context, tenantID int64, username string) (iot.UserAccount, error) {
	acc, ok := s.users[userKey(tenantID, username)]
	if !ok {
		return iot.UserAccount{}, &iot.Error{Code: iot.CodeNotFound, Message: fmt.Sprintf("user %q not found", username)}
	}
	return acc, nil
}

func (s *memStore) IssueSession(_ context.Context, tenantID, userID int64, hash string, expires time.Time) (iot.Principal, error) {
	for _, acc := range s.users {
		if acc.TenantID == tenantID && acc.ID == userID {
			principal := iot.Principal{TenantID: tenantID, UserID: userID, Username: acc.Username, Permissions: s.perms[userID], Roles: []string{acc.Username}}
			s.tokens[hash] = memToken{principal: principal, expiresAt: expires}
			return principal, nil
		}
	}
	return iot.Principal{}, &iot.Error{Code: iot.CodeNotFound, Message: "user not found"}
}
func (s *memStore) LogRejectedLogin(_ context.Context, tenantID, userID int64) error { return nil }

func (s *memStore) ResolveAccessToken(ctx context.Context, tokenHash string) (iot.Principal, time.Time, error) {
	t, ok := s.tokens[tokenHash]
	if !ok {
		return iot.Principal{}, time.Time{}, &iot.Error{Code: iot.CodeUnauthorized, Message: "invalid access token"}
	}
	return t.principal, t.expiresAt, nil
}

func (s *memStore) DeleteAccessToken(ctx context.Context, tokenHash string) error {
	delete(s.tokens, tokenHash)
	return nil
}
