package iot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func (s *PostgresStore) FindUserByUsername(ctx context.Context, tenantID int64, username string) (UserAccount, error) {
	var acc UserAccount
	err := s.pool.QueryRow(ctx, `
        SELECT u.id,u.tenant_id,u.username,u.password_hash,u.status,t.status
        FROM system_users u JOIN system_tenant t ON t.id=u.tenant_id
        WHERE u.tenant_id=$1 AND u.username=$2`, tenantID, username).
		Scan(&acc.ID, &acc.TenantID, &acc.Username, &acc.PasswordHash, &acc.Status, &acc.TenantStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserAccount{}, newError(CodeNotFound, "account not found")
	}
	return acc, err
}

func (s *PostgresStore) LogRejectedLogin(ctx context.Context, tenantID, userID int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO system_login_log (tenant_id,user_id,result) VALUES ($1,NULLIF($2::bigint,0),0)`, tenantID, userID)
	return err
}

// 权限按请求重新解析，停用用户、租户或角色后立即生效。
func resolveSession(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, hash string) (Principal, time.Time, error) {
	var p Principal
	var expires time.Time
	err := q.QueryRow(ctx, `
        SELECT u.id,u.tenant_id,u.username,s.expires_at,
               COALESCE(array_agg(DISTINCT r.code ORDER BY r.code) FILTER (WHERE r.code IS NOT NULL),'{}'),
               COALESCE(array_agg(DISTINCT g.permission ORDER BY g.permission) FILTER (WHERE g.permission IS NOT NULL),'{}')
        FROM system_session s
        JOIN system_users u ON u.id=s.user_id AND u.tenant_id=s.tenant_id
        JOIN system_tenant t ON t.id=u.tenant_id
        LEFT JOIN system_user_role ur ON ur.tenant_id=u.tenant_id AND ur.user_id=u.id
        LEFT JOIN system_role r ON r.tenant_id=u.tenant_id AND r.code=ur.role_code AND r.status=1
        LEFT JOIN system_role_permission g ON g.tenant_id=r.tenant_id AND g.role_code=r.code
        WHERE s.token_hash=$1 AND u.status=1 AND t.status=1 AND s.expires_at>now()
        GROUP BY u.id,s.expires_at`, hash).Scan(&p.UserID, &p.TenantID, &p.Username, &expires, &p.Roles, &p.Permissions)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, time.Time{}, newError(CodeUnauthorized, "invalid or expired access token")
	}
	return p, expires, err
}

func (s *PostgresStore) ResolveAccessToken(ctx context.Context, hash string) (Principal, time.Time, error) {
	return resolveSession(ctx, s.pool, hash)
}

func (s *PostgresStore) IssueSession(ctx context.Context, tenantID, userID int64, hash string, expires time.Time) (Principal, error) {
	var p Principal
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM system_session WHERE expires_at<=now()`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO system_session (tenant_id,user_id,token_hash,expires_at) VALUES ($1,$2,$3,$4)`, tenantID, userID, hash, expires); err != nil {
			return err
		}
		var err error
		p, _, err = resolveSession(ctx, tx, hash)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO system_login_log (tenant_id,user_id,result) VALUES ($1,$2,1)`, tenantID, userID)
		return err
	})
	return p, err
}

func (s *PostgresStore) DeleteAccessToken(ctx context.Context, hash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM system_session WHERE token_hash=$1`, hash)
	return err
}

// BootstrapAccounts 只为本次新建的账号分配角色。重复初始化保留密码、状态和现有授权。
func BootstrapAccounts(ctx context.Context, pool *pgxpool.Pool, adminName, adminPassword, demoPassword string) error {
	adminName = strings.TrimSpace(adminName)
	if (adminName == "") != (adminPassword == "") || utf8.RuneCountInString(adminName) > 64 {
		return errors.New("APP_ADMIN_USERNAME (up to 64 characters) and APP_ADMIN_PASSWORD must be supplied together")
	}
	type seed struct {
		tenant                           int64
		username, role, source, password string
	}
	var users []seed
	if adminName != "" {
		users = append(users, seed{1, adminName, "admin", "bootstrap", adminPassword})
	}
	if demoPassword != "" {
		for _, tenant := range []int64{1, 2} {
			for _, role := range []string{"admin", "operator", "viewer"} {
				users = append(users, seed{tenant, role, role, "demo", demoPassword})
			}
		}
	}
	if len(users) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, u := range users {
			hash, err := bcrypt.GenerateFromPassword([]byte(u.password), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("hash initial password: %w", err)
			}
			var id int64
			err = tx.QueryRow(ctx, `INSERT INTO system_users (tenant_id,username,password_hash,bootstrap)
                VALUES ($1,$2,$3,$4) ON CONFLICT (tenant_id,username) DO NOTHING RETURNING id`, u.tenant, u.username, string(hash), u.source).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				var source string
				if err := tx.QueryRow(ctx, `SELECT bootstrap FROM system_users WHERE tenant_id=$1 AND username=$2`, u.tenant, u.username).Scan(&source); err != nil {
					return err
				}
				if source != u.source {
					return fmt.Errorf("initial account conflicts with existing account in tenant %d", u.tenant)
				}
				continue
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO system_user_role (tenant_id,user_id,role_code) VALUES ($1,$2,$3)`, u.tenant, id, u.role); err != nil {
				return err
			}
		}
		return nil
	})
}
