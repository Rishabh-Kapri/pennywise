package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type memoryRepo struct{ BaseRepository }

func NewMemoryRepository(pool *pgxpool.Pool) repository.MemoryRepository {
	return &memoryRepo{BaseRepository: NewBaseRepository(pool)}
}

const (
	memoryFeedbackColumns = `f.id,f.budget_id,f.user_id,f.episode_id,f.kind,f.verdict,f.subject,f.subject_key,f.suggested_category_id,f.category_id,f.created_at,f.transaction_id,COALESCE(f.applies,''),f.suggested_payee_id,f.payee_id`

	// A deleted category can't be suggested, so what was learned about it waits.
	memoryLiveCategory = `(%[1]s.category_id IS NULL OR EXISTS (SELECT 1 FROM categories c WHERE c.id=%[1]s.category_id AND NOT c.deleted))`

	// The feedback a note is a conclusion from, and which of it agrees.
	memoryNoteFeedback = `f.budget_id=%[1]s.budget_id AND f.kind=%[1]s.kind AND f.subject_key=%[1]s.subject_key
  AND (%[1]s.private_to IS NULL OR f.user_id=%[1]s.private_to) AND f.retired_at IS NULL`
	memoryNoteAgrees = `(%[1]s.category_id IS NULL OR f.category_id=%[1]s.category_id AND f.applies IS DISTINCT FROM 'once')`

	// A note stands only on feedback that is still there.
	memoryOpenNote = `%[1]s.closed_at IS NULL AND ` + memoryLiveCategory +
		` AND EXISTS (SELECT 1 FROM memory_feedback f WHERE ` + memoryNoteFeedback + ` AND ` + memoryNoteAgrees + `)`

	// What model.MemoryEpisode.Text returns.
	memoryEpisodeText = `(to_char(happened_on,'FMDD FMMonth YYYY')||'. '||summary)`

	memoryPreferenceLimit = 50
)

var (
	memoryFeedbackIsLive = `f.retired_at IS NULL AND ` + fmt.Sprintf(memoryLiveCategory, "f")
	memoryNoteIsOpen     = fmt.Sprintf(memoryOpenNote, "n")

	memoryNoteColumns = `n.id,n.budget_id,n.private_to,n.kind,n.body,n.subject_key,n.payee_id,n.category_id,
 ARRAY(SELECT f.id FROM memory_feedback f WHERE ` + fmt.Sprintf(memoryNoteFeedback+` AND `+memoryNoteAgrees, "n") + ` ORDER BY f.created_at DESC,f.id),
 ARRAY(SELECT f.id FROM memory_feedback f WHERE ` + fmt.Sprintf(memoryNoteFeedback+` AND NOT `+memoryNoteAgrees, "n") + ` ORDER BY f.created_at DESC,f.id),
 n.kind IN ('category','merchant') AND EXISTS (SELECT 1 FROM memory_notes o WHERE o.budget_id=n.budget_id AND o.kind=n.kind
   AND o.subject_key=n.subject_key AND o.id<>n.id AND ` + fmt.Sprintf(memoryOpenNote, "o") + `),
 n.updated_at,
 COALESCE((SELECT name FROM payees WHERE id=n.payee_id),''),COALESCE((SELECT name FROM categories WHERE id=n.category_id),'')`
)

// memoryLikeness orders rows by how alike their text is to a search: by meaning
// when both have a vector from the same model ($1, $2), else by their words ($3).
func memoryLikeness(alias, text string) string { return memoryScore(alias, text) + " DESC" }

func memoryScore(alias, text string) string {
	return fmt.Sprintf(`CASE WHEN %[1]s.embedding_model=$2 THEN 1-(%[1]s.embedding<=>$1::vector) ELSE similarity(%[1]s.%[2]s,$3) END`, alias, text)
}

// memoryVector is a vector's text form and model, both nil when there is none.
func memoryVector(v *model.MemoryVector) (values, name *string) {
	if v == nil {
		return nil, nil
	}
	s := model.FormatVector(v.Values)
	return &s, &v.Model
}

func (r *memoryRepo) Lock(ctx context.Context, budgetID uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('memory:'||$1::text,0))`, budgetID)
	return err
}

func (r *memoryRepo) SaveEpisode(ctx context.Context, e model.MemoryEpisode, v *model.MemoryVector) (*model.MemoryEpisode, error) {
	values, name := memoryVector(v)
	if e.Facts == nil {
		e.Facts = []model.MemoryFact{}
	}
	// With no new vector, the old one stays as long as the text it was made
	// from does, date included.
	err := r.Executor(ctx).QueryRow(ctx, `INSERT INTO memory_episodes AS m(budget_id,user_id,kind,key,summary,happened_on,dated_by,embedding,embedding_model,facts)
 VALUES($1,$2,$3,$4,$5,$6,$9,$7::vector,$8,$10)
 ON CONFLICT(budget_id,key) DO UPDATE SET kind=EXCLUDED.kind,summary=EXCLUDED.summary,happened_on=EXCLUDED.happened_on,dated_by=EXCLUDED.dated_by,updated_at=now(),
  facts=COALESCE((SELECT jsonb_agg(DISTINCT f) FROM jsonb_array_elements(m.facts||EXCLUDED.facts) f),'[]'),
  embedding=CASE WHEN EXCLUDED.embedding IS NULL AND m.summary=EXCLUDED.summary AND m.happened_on=EXCLUDED.happened_on THEN m.embedding ELSE EXCLUDED.embedding END,
  embedding_model=CASE WHEN EXCLUDED.embedding IS NULL AND m.summary=EXCLUDED.summary AND m.happened_on=EXCLUDED.happened_on THEN m.embedding_model ELSE EXCLUDED.embedding_model END
 RETURNING id,user_id`, e.BudgetID, e.UserID, e.Kind, e.Key, e.Summary, e.HappenedOn, values, name, e.DatedBy, e.Facts).Scan(&e.ID, &e.UserID)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *memoryRepo) EpisodesOf(ctx context.Context, budgetID uuid.UUID, fact model.MemoryFact) ([]uuid.UUID, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT id FROM memory_episodes WHERE budget_id=$1 AND facts @> $2 ORDER BY id`,
		budgetID, []model.MemoryFact{fact})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func (r *memoryRepo) DeleteEpisode(ctx context.Context, budgetID, id uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `DELETE FROM memory_episodes WHERE budget_id=$1 AND id=$2`, budgetID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("memory episode")
	}
	return err
}

func scanMemoryFeedback(row pgx.CollectableRow) (model.MemoryFeedback, error) {
	var f model.MemoryFeedback
	err := row.Scan(&f.ID, &f.BudgetID, &f.UserID, &f.EpisodeID, &f.Kind, &f.Verdict, &f.Subject, &f.SubjectKey, &f.SuggestedCategoryID, &f.CategoryID, &f.CreatedAt,
		&f.TransactionID, &f.Applies, &f.SuggestedPayeeID, &f.PayeeID)
	return f, err
}

func (r *memoryRepo) feedback(ctx context.Context, sql string, args ...any) ([]model.MemoryFeedback, error) {
	rows, err := r.Executor(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMemoryFeedback)
}

func (r *memoryRepo) AddFeedback(ctx context.Context, f model.MemoryFeedback, v *model.MemoryVector) (*model.MemoryFeedback, error) {
	values, name := memoryVector(v)
	var at *time.Time
	if !f.CreatedAt.IsZero() {
		at = &f.CreatedAt
	}
	err := r.Executor(ctx).QueryRow(ctx, `INSERT INTO memory_feedback(budget_id,user_id,episode_id,kind,verdict,subject,subject_key,
  suggested_category_id,category_id,embedding,embedding_model,transaction_id,applies,suggested_payee_id,payee_id,created_at)
 SELECT $1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7,$8::uuid,$9::uuid,$10::vector,$11,$12::uuid,NULLIF($13::text,''),$14::uuid,$15::uuid,COALESCE($16::timestamptz,clock_timestamp())
 WHERE ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM memory_episodes WHERE id=$3 AND budget_id=$1))
  AND ($8::uuid IS NULL OR EXISTS (SELECT 1 FROM categories WHERE id=$8 AND budget_id=$1))
  AND ($9::uuid IS NULL OR EXISTS (SELECT 1 FROM categories WHERE id=$9 AND budget_id=$1))
  AND ($12::uuid IS NULL OR EXISTS (SELECT 1 FROM transactions WHERE id=$12 AND budget_id=$1))
  AND ($14::uuid IS NULL OR EXISTS (SELECT 1 FROM payees WHERE id=$14 AND budget_id=$1))
  AND ($15::uuid IS NULL OR EXISTS (SELECT 1 FROM payees WHERE id=$15 AND budget_id=$1))
 RETURNING id,created_at`,
		f.BudgetID, f.UserID, f.EpisodeID, f.Kind, f.Verdict, f.Subject, f.SubjectKey, f.SuggestedCategoryID, f.CategoryID, values, name,
		f.TransactionID, f.Applies, f.SuggestedPayeeID, f.PayeeID, at,
	).Scan(&f.ID, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *memoryRepo) EpisodeFeedback(ctx context.Context, budgetID, episodeID uuid.UUID) ([]model.MemoryFeedback, error) {
	return r.feedback(ctx, `SELECT `+memoryFeedbackColumns+` FROM memory_feedback f
 WHERE f.budget_id=$1 AND f.episode_id=$2 AND f.retired_at IS NULL ORDER BY f.created_at DESC,f.id`, budgetID, episodeID)
}

func (r *memoryRepo) FeedbackAbout(ctx context.Context, budgetID uuid.UUID, s model.MemorySubject) ([]model.MemoryFeedback, error) {
	return r.feedback(ctx, `SELECT `+memoryFeedbackColumns+` FROM memory_feedback f
 WHERE f.budget_id=$1 AND f.kind=$2 AND f.subject_key=$3 AND ($4::uuid IS NULL OR f.user_id=$4) AND f.retired_at IS NULL
 ORDER BY f.created_at DESC,f.id`, budgetID, s.Kind, s.Key, s.Owner)
}

func (r *memoryRepo) RetireFeedback(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID) error {
	_, err := r.Executor(ctx).Exec(ctx, `UPDATE memory_feedback SET retired_at=now() WHERE budget_id=$1 AND id=ANY($2) AND retired_at IS NULL`, budgetID, ids)
	return err
}

func (r *memoryRepo) SetNotes(ctx context.Context, budgetID uuid.UUID, s model.MemorySubject, notes []model.MemoryNote) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		db := r.Executor(ctx)
		open := []uuid.UUID{}
		for _, n := range notes {
			if len(n.For) == 0 {
				return fmt.Errorf("a memory note needs feedback behind it")
			}
			var id uuid.UUID
			// updated_at says when it was last learned, not when it was last looked at.
			if err := db.QueryRow(ctx, `INSERT INTO memory_notes AS m(budget_id,private_to,kind,body,subject_key,category_id,payee_id,embedding,embedding_model)
 SELECT $1::uuid,$2::uuid,$3,$4,$5,$6::uuid,$8::uuid,f.embedding,f.embedding_model FROM memory_feedback f WHERE f.id=$7 AND f.budget_id=$1
 ON CONFLICT(budget_id,kind,subject_key,category_id,private_to) DO UPDATE SET body=EXCLUDED.body,payee_id=EXCLUDED.payee_id,closed_at=NULL,
  embedding=EXCLUDED.embedding,embedding_model=EXCLUDED.embedding_model,updated_at=now()
 RETURNING id`, budgetID, s.Owner, s.Kind, n.Body, s.Key, n.CategoryID, n.For[0], n.PayeeID).Scan(&id); err != nil {
				return err
			}
			open = append(open, id)
		}
		_, err := db.Exec(ctx, `UPDATE memory_notes SET closed_at=now(),updated_at=now()
 WHERE budget_id=$1 AND kind=$2 AND subject_key=$3 AND private_to IS NOT DISTINCT FROM $4 AND closed_at IS NULL AND NOT id=ANY($5)`,
			budgetID, s.Kind, s.Key, s.Owner, open)
		return err
	})
}

func scanMemoryNote(row pgx.CollectableRow) (model.MemoryNote, error) {
	var n model.MemoryNote
	err := row.Scan(&n.ID, &n.BudgetID, &n.PrivateTo, &n.Kind, &n.Body, &n.SubjectKey, &n.PayeeID, &n.CategoryID, &n.For, &n.Against, &n.Disputed, &n.UpdatedAt,
		&n.PayeeName, &n.CategoryName)
	return n, err
}

func (r *memoryRepo) notes(ctx context.Context, where string, args ...any) ([]model.MemoryNote, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT `+memoryNoteColumns+` FROM memory_notes n WHERE `+memoryNoteIsOpen+` AND `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMemoryNote)
}

func (r *memoryRepo) Notes(ctx context.Context, budgetID, userID uuid.UUID) ([]model.MemoryNote, error) {
	return r.notes(ctx, `n.budget_id=$1 AND (n.private_to IS NULL OR n.private_to=$2) ORDER BY n.updated_at DESC,n.id`, budgetID, userID)
}

func (r *memoryRepo) Note(ctx context.Context, budgetID, userID, id uuid.UUID) (*model.MemoryNote, error) {
	found, err := r.notes(ctx, `n.budget_id=$1 AND (n.private_to IS NULL OR n.private_to=$2) AND n.id=$3`, budgetID, userID, id)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, notFoundError("memory note")
	}
	return &found[0], nil
}

func (r *memoryRepo) Search(ctx context.Context, q model.MemorySearch) (model.MemoryRecall, error) {
	var out model.MemoryRecall
	values, name := memoryVector(q.Vector)
	var err error
	// Each person's answer about a thing counts once: their latest, and one they
	// chose themselves before one they only accepted.
	if out.Answers, err = r.feedback(ctx, `SELECT `+memoryFeedbackColumns+` FROM (
  SELECT DISTINCT ON (f.subject_key,f.user_id) f.* FROM memory_feedback f
  WHERE f.budget_id=$4 AND f.kind='category' AND `+memoryFeedbackIsLive+`
  ORDER BY f.subject_key,f.user_id,f.verdict='accepted',f.created_at DESC) f
 ORDER BY `+memoryLikeness("f", "subject")+`,f.created_at DESC,f.id LIMIT $5`, values, name, q.Text, q.BudgetID, q.Limit); err != nil {
		return out, fmt.Errorf("search answers: %w", err)
	}
	if out.Notes, err = r.notes(ctx, `n.budget_id=$4 AND n.private_to IS NULL AND n.kind<>'merchant'
 ORDER BY `+memoryLikeness("n", "body")+`,n.updated_at DESC,n.id LIMIT $5`, values, name, q.Text, q.BudgetID, q.Limit); err != nil {
		return out, fmt.Errorf("search notes: %w", err)
	}
	if out.Preferences, err = r.notes(ctx, `n.budget_id=$1 AND n.private_to=$2 ORDER BY n.updated_at DESC,n.id LIMIT $3`,
		q.BudgetID, q.UserID, memoryPreferenceLimit); err != nil {
		return out, fmt.Errorf("search preferences: %w", err)
	}
	if out.Episodes, err = r.Episodes(ctx, model.MemoryEpisodeSearch{
		BudgetID: q.BudgetID, UserID: q.UserID, Text: q.Text, Vector: q.Vector, Limit: q.Limit,
	}); err != nil {
		return out, fmt.Errorf("search episodes: %w", err)
	}
	return out, nil
}

func (r *memoryRepo) Alike(ctx context.Context, q model.MemorySearch) ([]model.MemoryAlike, error) {
	values, name := memoryVector(q.Vector)
	meaning := func(alias string) string { return `coalesce(` + alias + `.embedding_model=$2,false)` }
	rows, err := r.Executor(ctx).Query(ctx, `SELECT layer,text,embedded,category,verdict,score::float8,by_meaning FROM (
 SELECT 'feedback' AS layer,f.subject AS text,f.subject AS embedded,c.name AS category,f.verdict::text AS verdict,`+memoryScore("f", "subject")+` AS score,`+meaning("f")+` AS by_meaning
 FROM (SELECT DISTINCT ON (f.subject_key,f.user_id) f.* FROM memory_feedback f
  WHERE f.budget_id=$4 AND f.kind='category' AND `+memoryFeedbackIsLive+`
  ORDER BY f.subject_key,f.user_id,f.verdict='accepted',f.created_at DESC) f JOIN categories c ON c.id=f.category_id
 UNION ALL SELECT 'notes',n.body,n.body,'','',`+memoryScore("n", "body")+`,`+meaning("n")+`
 FROM memory_notes n WHERE n.budget_id=$4 AND n.private_to IS NULL AND n.kind='meaning' AND `+memoryNoteIsOpen+`
 UNION ALL SELECT 'episodes',e.summary,`+memoryEpisodeText+`,'','',`+memoryScore("e", "summary")+`,`+meaning("e")+`
 FROM memory_episodes e WHERE e.budget_id=$4 AND e.user_id=$5
) x ORDER BY score DESC,text LIMIT $6`, values, name, q.Text, q.BudgetID, q.UserID, q.Limit)
	if err != nil {
		return nil, fmt.Errorf("rank memory: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.MemoryAlike, error) {
		var a model.MemoryAlike
		return a, row.Scan(&a.Layer, &a.Text, &a.Embedded, &a.CategoryName, &a.Verdict, &a.Score, &a.ByMeaning)
	})
}

func (r *memoryRepo) Episodes(ctx context.Context, q model.MemoryEpisodeSearch) ([]model.MemoryEpisode, error) {
	values, name := memoryVector(q.Vector)
	// A purchase that has the words asked for, such as a brand, comes before one
	// that only means something alike.
	alike := `(word_similarity($3,e.summary)>=0.6) DESC,` + memoryLikeness("e", "summary")
	if q.Text == "" {
		alike = map[bool]string{true: "e.happened_on ASC", false: "e.happened_on DESC"}[q.Order == model.MemoryOrderOldest]
	}
	order := map[model.MemoryOrder]string{
		model.MemoryOrderAlike: "x.place", model.MemoryOrderNewest: "x.happened_on DESC,x.place", model.MemoryOrderOldest: "x.happened_on,x.place",
	}[q.Order]
	if order == "" {
		return nil, fmt.Errorf("unknown order %q", q.Order)
	}
	// $1 to $3 are named again in the inner WHERE because a search without text
	// uses them nowhere else, and Postgres wants to know their types.
	rows, err := r.Executor(ctx).Query(ctx, `SELECT x.id,x.budget_id,x.user_id,x.kind,x.key,x.summary,x.happened_on,x.dated_by,x.facts
 FROM (SELECT e.*,row_number() OVER (ORDER BY `+alike+`,e.happened_on DESC,e.id) AS place FROM memory_episodes e
  WHERE e.budget_id=$4 AND e.user_id=$5 AND ($6::date IS NULL OR e.happened_on>=$6) AND ($7::date IS NULL OR e.happened_on<=$7)
   AND ($1::text IS NULL OR $2::text IS NOT NULL) AND $3::text IS NOT NULL) x
 WHERE x.place<=$8 ORDER BY `+order, values, name, q.Text, q.BudgetID, q.UserID, q.From, q.To, q.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.MemoryEpisode, error) {
		var e model.MemoryEpisode
		return e, row.Scan(&e.ID, &e.BudgetID, &e.UserID, &e.Kind, &e.Key, &e.Summary, &e.HappenedOn, &e.DatedBy, &e.Facts)
	})
}

func (r *memoryRepo) Unembedded(ctx context.Context, budgetID uuid.UUID, embeddingModel string, limit int) ([]model.MemoryText, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
 SELECT 'notes',id,body FROM memory_notes WHERE budget_id=$1 AND closed_at IS NULL AND kind<>'merchant' AND embedding_model IS DISTINCT FROM $2
 UNION ALL SELECT 'feedback',id,subject FROM memory_feedback WHERE budget_id=$1 AND retired_at IS NULL AND kind<>'merchant' AND embedding_model IS DISTINCT FROM $2
 UNION ALL SELECT 'episodes',id,`+memoryEpisodeText+` FROM memory_episodes WHERE budget_id=$1 AND embedding_model IS DISTINCT FROM $2
 LIMIT $3`, budgetID, embeddingModel, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.MemoryText, error) {
		var t model.MemoryText
		return t, row.Scan(&t.Layer, &t.ID, &t.Text)
	})
}

func (r *memoryRepo) SetVector(ctx context.Context, budgetID uuid.UUID, t model.MemoryText, v model.MemoryVector) error {
	column, ok := map[model.MemoryLayer]string{
		model.MemoryLayerEpisodes: memoryEpisodeText, model.MemoryLayerFeedback: "subject", model.MemoryLayerNotes: "body",
	}[t.Layer]
	if !ok {
		return fmt.Errorf("unknown memory layer %q", t.Layer)
	}
	_, err := r.Executor(ctx).Exec(ctx, `UPDATE memory_`+string(t.Layer)+` SET embedding=$1::vector,embedding_model=$2
 WHERE budget_id=$3 AND id=$4 AND `+column+`=$5`, model.FormatVector(v.Values), v.Model, budgetID, t.ID, t.Text)
	return err
}

// memoryPlaceUsable is a payee (p) and category (c) a payment can still be filed
// under; b is the budget.
const memoryPlaceUsable = `NOT p.deleted AND NOT c.deleted AND NOT c.hidden AND NOT c.is_system
  AND lower(btrim(c.name))<>'uncategorized' AND c.id IS DISTINCT FROM (b.metadata->>'inflowCategoryId')::uuid
  AND (c.category_group_id=(b.metadata->>'ccGroupId')::uuid) IS NOT TRUE`

func (r *memoryRepo) Payments(ctx context.Context, budgetID uuid.UUID, ids []uuid.UUID, unseen bool) ([]model.MemoryPayment, error) {
	only := ""
	if unseen {
		only = ` AND NOT EXISTS (SELECT 1 FROM memory_feedback f WHERE f.transaction_id=t.id)`
	}
	// A hidden category still says where the merchant went. Statement lines don't
	// name a merchant: their text can be the bank's own charge, and its wording
	// rarely matches a message's. PastStatementChoices suggests for them.
	rows, err := r.Executor(ctx).Query(ctx, `SELECT t.id,s.lookup_key,s.merchant,t.payee_id,t.category_id,g.predicted_payee_id,g.predicted_category_id,
  t.date::date,t.amount::float8,COALESCE(a.actor_user_id,b.user_id)
 FROM transactions t
 JOIN budgets b ON b.id=t.budget_id
 JOIN payees p ON p.id=t.payee_id AND NOT p.deleted
 JOIN categories c ON c.id=t.category_id AND NOT c.deleted AND NOT c.is_system AND lower(btrim(c.name))<>'uncategorized'
 JOIN LATERAL (SELECT lookup_key,merchant FROM transaction_sources
  WHERE transaction_id=t.id AND budget_id=t.budget_id AND lookup_key IS NOT NULL AND kind<>'STATEMENT_LINE' ORDER BY created_at LIMIT 1) s ON true
 LEFT JOIN LATERAL (SELECT predicted_payee_id,predicted_category_id FROM cipher_predictions
  WHERE transaction_id=t.id AND budget_id=t.budget_id AND NOT deleted ORDER BY created_at LIMIT 1) g ON true
 LEFT JOIN LATERAL (SELECT o.actor_user_id FROM audit_history h JOIN audit_operations o ON o.budget_id=h.budget_id AND o.id=h.operation_id
  JOIN budget_members m ON m.budget_id=o.budget_id AND m.user_id=o.actor_user_id
  WHERE h.budget_id=t.budget_id AND h.entity_type='transactions' AND h.entity_id=t.id AND h.changes ?| ARRAY['payee_id','category_id','status']
  ORDER BY h.id DESC LIMIT 1) a ON true
 WHERE t.budget_id=$1 AND NOT t.deleted AND t.status IN ('APPROVED','MANUAL') AND t.transfer_account_id IS NULL AND t.category_parts IS NULL
  AND t.category_id IS DISTINCT FROM (b.metadata->>'inflowCategoryId')::uuid
  AND (c.category_group_id=(b.metadata->>'ccGroupId')::uuid) IS NOT TRUE
  AND COALESCE(a.actor_user_id,b.user_id) IS NOT NULL AND ($2::uuid[] IS NULL OR t.id=ANY($2))`+only+`
 ORDER BY t.date::date,t.created_at,t.id`, budgetID, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.MemoryPayment, error) {
		var p model.MemoryPayment
		return p, row.Scan(&p.TransactionID, &p.Key, &p.Merchant, &p.PayeeID, &p.CategoryID, &p.SuggestedPayeeID, &p.SuggestedCategoryID, &p.Date, &p.Amount, &p.By)
	})
}

func (r *memoryRepo) PaymentFeedback(ctx context.Context, budgetID uuid.UUID, transactionIDs []uuid.UUID) ([]model.MemoryFeedback, error) {
	return r.feedback(ctx, `SELECT `+memoryFeedbackColumns+` FROM memory_feedback f
 WHERE f.budget_id=$1 AND f.transaction_id=ANY($2) AND f.retired_at IS NULL`, budgetID, transactionIDs)
}

func (r *memoryRepo) SetApplies(ctx context.Context, budgetID, feedbackID uuid.UUID, applies model.MemoryApplies) error {
	_, err := r.Executor(ctx).Exec(ctx, `UPDATE memory_feedback SET applies=$3 WHERE budget_id=$1 AND id=$2 AND retired_at IS NULL`, budgetID, feedbackID, applies)
	return err
}

func (r *memoryRepo) Knew(ctx context.Context, budgetID uuid.UUID, s model.MemorySubject) (bool, error) {
	var knew bool
	err := r.Executor(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memory_feedback WHERE budget_id=$1 AND kind=$2 AND subject_key=$3)`,
		budgetID, s.Kind, s.Key).Scan(&knew)
	return knew, err
}

func (r *memoryRepo) Place(ctx context.Context, budgetID, payeeID, categoryID uuid.UUID) (model.MemoryPlace, error) {
	var p model.MemoryPlace
	err := r.Executor(ctx).QueryRow(ctx, `SELECT p.name,c.name,`+memoryPlaceUsable+`
 FROM payees p JOIN categories c ON c.budget_id=p.budget_id JOIN budgets b ON b.id=p.budget_id
 WHERE p.budget_id=$1 AND p.id=$2 AND c.id=$3`, budgetID, payeeID, categoryID).Scan(&p.PayeeName, &p.CategoryName, &p.Usable)
	return p, err
}

func (r *memoryRepo) Past(ctx context.Context, budgetID uuid.UUID, key string, limit int) ([]model.MemoryPast, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT p.name,c.name,COALESCE(t.date::date,f.created_at::date),COALESCE(t.amount,0)::float8,COALESCE(f.applies,'')
 FROM memory_feedback f JOIN payees p ON p.id=f.payee_id JOIN categories c ON c.id=f.category_id JOIN budgets b ON b.id=f.budget_id
 LEFT JOIN transactions t ON t.id=f.transaction_id
 WHERE f.budget_id=$1 AND f.kind='merchant' AND f.subject_key=$2 AND f.retired_at IS NULL AND `+memoryPlaceUsable+`
 ORDER BY f.created_at DESC,f.id LIMIT $3`, budgetID, key, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.MemoryPast, error) {
		var p model.MemoryPast
		return p, row.Scan(&p.PayeeName, &p.CategoryName, &p.Date, &p.Amount, &p.Applies)
	})
}

func (r *memoryRepo) Things(ctx context.Context, budgetID uuid.UUID, limit int) ([]string, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT subject FROM (
  SELECT DISTINCT ON (subject_key) subject,created_at FROM memory_feedback
  WHERE budget_id=$1 AND kind='category' AND retired_at IS NULL ORDER BY subject_key,created_at DESC) x
 ORDER BY created_at DESC,subject LIMIT $2`, budgetID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
