package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type agentConnectionRepo struct{ BaseRepository }

func NewAgentConnectionRepository(pool *pgxpool.Pool) repository.AgentConnectionRepository {
	return &agentConnectionRepo{BaseRepository: NewBaseRepository(pool)}
}

const agentConnectionColumns = `id,budget_id,user_id,name,key_hash,key_hint,access,privacy,created_at,last_used_at`

func scanAgentConnection(row pgx.Row) (*model.AgentConnection, error) {
	var c model.AgentConnection
	err := row.Scan(&c.ID, &c.BudgetID, &c.UserID, &c.Name, &c.KeyHash, &c.KeyHint, &c.Access, &c.Privacy, &c.CreatedAt, &c.LastUsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFoundError("agent connection")
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *agentConnectionRepo) Create(ctx context.Context, c model.AgentConnection) (*model.AgentConnection, error) {
	return scanAgentConnection(r.Executor(ctx).QueryRow(ctx,
		`INSERT INTO agent_connections(budget_id,user_id,name,key_hash,key_hint,access,privacy) VALUES($1,$2,$3,$4,$5,$6,$7)
 RETURNING `+agentConnectionColumns, c.BudgetID, c.UserID, c.Name, c.KeyHash, c.KeyHint, c.Access, c.Privacy))
}

func (r *agentConnectionRepo) List(ctx context.Context, budgetID, userID uuid.UUID) ([]model.AgentConnection, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT `+agentConnectionColumns+` FROM agent_connections
 WHERE budget_id=$1 AND user_id=$2 AND revoked_at IS NULL ORDER BY created_at DESC,id`, budgetID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AgentConnection{}
	for rows.Next() {
		c, err := scanAgentConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (r *agentConnectionRepo) Update(ctx context.Context, c model.AgentConnection) (*model.AgentConnection, error) {
	return scanAgentConnection(r.Executor(ctx).QueryRow(ctx, `UPDATE agent_connections SET name=$4,privacy=$5
 WHERE id=$1 AND budget_id=$2 AND user_id=$3 AND revoked_at IS NULL RETURNING `+agentConnectionColumns,
		c.ID, c.BudgetID, c.UserID, c.Name, c.Privacy))
}

func (r *agentConnectionRepo) Revoke(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `UPDATE agent_connections SET revoked_at=now()
 WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL`, id, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("agent connection")
	}
	return err
}

func (r *agentConnectionRepo) Use(ctx context.Context, keyHash string) (*model.AgentConnection, error) {
	return scanAgentConnection(r.Executor(ctx).QueryRow(ctx, `UPDATE agent_connections SET last_used_at=now()
 WHERE key_hash=$1 AND revoked_at IS NULL RETURNING `+agentConnectionColumns, keyHash))
}
