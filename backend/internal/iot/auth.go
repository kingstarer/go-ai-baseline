package iot

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// 权限码与令牌有效期（最小 RBAC 口径）。
const (
	PermRead        = "iot:read"
	PermWrite       = "iot:write"
	PermServiceCall = "iot:service:call"

	AccessTokenTTL = 24 * time.Hour
)

// Principal 是认证中间件解析出的当前用户；租户与用户名由令牌绑定，不再从请求头读取。
type Principal struct {
	TenantID    int64
	UserID      int64
	Username    string
	Permissions []string
	Roles       []string
}

// HasPermission 判断当前用户是否拥有指定权限码。
func (p Principal) HasPermission(perm string) bool {
	for _, item := range p.Permissions {
		if item == perm {
			return true
		}
	}
	return false
}

type principalCtxKey struct{}

// WithPrincipal 把认证结果放入请求 context。
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalCtxKey{}, p)
}

// PrincipalFromContext 取出认证结果。
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalCtxKey{}).(Principal)
	return p, ok
}

// TenantIDFromContext 返回请求租户；缺失时返回无效标识 0。
func TenantIDFromContext(ctx context.Context) int64 {
	if p, ok := PrincipalFromContext(ctx); ok && p.TenantID > 0 {
		return p.TenantID
	}
	return 0
}

func actorFromContext(ctx context.Context) string {
	if p, ok := PrincipalFromContext(ctx); ok {
		return p.Username
	}
	return ""
}

// UserAccount 是登录校验用的账号记录。
type UserAccount struct {
	ID           int64
	TenantID     int64
	Username     string
	PasswordHash string
	Status       int16
	TenantStatus int16
}

// LoginInput 是登录请求体。
type LoginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
	TenantID int64  `json:"tenantId"`
}

// Profile 是当前登录用户信息。
type Profile struct {
	UserID      int64    `json:"userId"`
	TenantID    int64    `json:"tenantId"`
	Username    string   `json:"username"`
	Permissions []string `json:"permissions"`
	Roles       []string `json:"roles"`
}

// LoginResult 是登录响应；Token 仅在登录时明文返回一次。
type LoginResult struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	Profile   Profile   `json:"profile"`
}

// AuthStore 是认证与 RBAC 的持久化抽象（PostgreSQL 实现见 PostgresStore）。
type AuthStore interface {
	FindUserByUsername(ctx context.Context, tenantID int64, username string) (UserAccount, error)
	IssueSession(ctx context.Context, tenantID, userID int64, tokenHash string, expiresAt time.Time) (Principal, error)
	LogRejectedLogin(ctx context.Context, tenantID, userID int64) error
	ResolveAccessToken(ctx context.Context, tokenHash string) (Principal, time.Time, error)
	DeleteAccessToken(ctx context.Context, tokenHash string) error
}

// HashAccessToken 返回令牌的 SHA-256 十六进制摘要；库内只保存摘要。
func HashAccessToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (p Principal) profile() Profile {
	return Profile{TenantID: p.TenantID, UserID: p.UserID, Username: p.Username, Permissions: p.Permissions, Roles: p.Roles}
}

// Login 要求明确的租户和可用账号。会话只向调用者返回一次明文令牌。
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	if s.auth == nil {
		return LoginResult{}, errors.New("auth store is not configured")
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.TenantID <= 0 || in.Username == "" || in.Password == "" {
		return LoginResult{}, newError(CodeInvalidRequest, "tenantId, username and password are required")
	}
	account, err := s.auth.FindUserByUsername(ctx, in.TenantID, in.Username)
	if err != nil {
		var domainErr *Error
		if !errors.As(err, &domainErr) || domainErr.Code != CodeNotFound {
			return LoginResult{}, err
		}
	}
	if err != nil || account.Status != 1 || account.TenantStatus != 1 || bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(in.Password)) != nil {
		if err := s.auth.LogRejectedLogin(ctx, in.TenantID, account.ID); err != nil {
			return LoginResult{}, err
		}
		return LoginResult{}, newError(CodeBadCredentials, "invalid tenant or credentials")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return LoginResult{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expiresAt := time.Now().UTC().Add(AccessTokenTTL)
	principal, err := s.auth.IssueSession(ctx, account.TenantID, account.ID, HashAccessToken(token), expiresAt)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Token: token, ExpiresAt: expiresAt, Profile: principal.profile()}, nil
}

// Authenticate 校验 Bearer 令牌并返回当前用户。
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Principal{}, newError(CodeUnauthorized, "missing or invalid access token")
	}
	if s.auth == nil {
		return Principal{}, errors.New("auth store is not configured")
	}
	principal, expiresAt, err := s.auth.ResolveAccessToken(ctx, HashAccessToken(token))
	if err != nil {
		return Principal{}, err
	}
	if !time.Now().Before(expiresAt) || principal.TenantID <= 0 {
		return Principal{}, newError(CodeUnauthorized, "invalid or expired access token")
	}
	if principal.Permissions == nil {
		principal.Permissions = []string{}
	}
	return principal, nil
}

// Profile 返回当前登录用户的资料与权限。
func (s *Service) Profile(ctx context.Context) (Profile, error) {
	p, ok := PrincipalFromContext(ctx)
	if !ok || p.UserID == 0 {
		return Profile{}, newError(CodeUnauthorized, "not authenticated")
	}
	return p.profile(), nil
}

// Logout 删除当前 Bearer 令牌。
func (s *Service) Logout(ctx context.Context, token string) error {
	if s.auth == nil {
		return errors.New("auth store is not configured")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	return s.auth.DeleteAccessToken(ctx, HashAccessToken(token))
}
