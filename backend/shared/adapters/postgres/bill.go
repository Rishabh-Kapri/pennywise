package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type billRepo struct{ BaseRepository }

func NewBillRepository(pool *pgxpool.Pool) repository.BillRepository {
	return &billRepo{BaseRepository: NewBaseRepository(pool)}
}

// livePayment holds for a transactions row t that can pay a bill.
const livePayment = `t.amount<0 AND NOT t.deleted AND t.status<>'REJECTED'`

// openBill holds for a bills row b nothing has settled.
const openBill = `b.closed IS NULL AND NOT EXISTS (SELECT FROM transactions t WHERE t.id=b.transaction_id AND ` + livePayment + `)`

// billPayments pairs a bill b with debits t that could have paid it. sure is
// the billed amount from the same payee, or near an estimate for one; a payee
// known only by name needs the exact billed amount.
const billPayments = `transactions t LEFT JOIN payees p ON p.id=t.payee_id
 CROSS JOIN LATERAL (SELECT t.payee_id=b.payee_id AS same,
  greatest(word_similarity(lower(p.name),lower(b.party)),word_similarity(lower(b.party),lower(p.name)))>0.6 AS named,
  abs(-t.amount::numeric(14,2)-coalesce(b.billed,b.estimate)) AS off) fit
 CROSS JOIN LATERAL (SELECT coalesce(CASE WHEN b.billed IS NOT NULL THEN fit.off<1 AND (fit.same OR fit.named)
  ELSE fit.same AND fit.off<=b.estimate*0.25 END,false) AS sure) s
 WHERE t.budget_id=b.budget_id AND ` + livePayment + ` AND t.date::date BETWEEN b.due_date-25 AND b.due_date+20
 AND t.id<>ALL(b.refused) AND NOT EXISTS (SELECT FROM bills o WHERE o.transaction_id=t.id)`

// billFilesJSON are the saved PDFs of a bills row b, without ones deleted from
// the payment they were put on.
const billFilesJSON = `SELECT coalesce(jsonb_agg(jsonb_build_object('id',f.id,'fileName',f.file_name,'size',f.size_bytes,'mailbox',f.mailbox,
  'sourceKey',f.source_key,'position',f.position,'storagePath',f.storage_path) ORDER BY f.created_at,f.position),'[]') FROM bill_files f
 WHERE f.bill_id=b.id AND NOT EXISTS (SELECT FROM transaction_documents d WHERE d.id=f.id AND d.deleted)`

func (r *billRepo) BillFiles(ctx context.Context, b, id uuid.UUID) ([]model.BillFile, error) {
	out := []model.BillFile{}
	err := r.Executor(ctx).QueryRow(ctx, `SELECT (`+billFilesJSON+`) FROM bills b WHERE b.id=$2 AND b.budget_id=$1`, b, id).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFoundError("bill")
	}
	return out, err
}

func (r *billRepo) KeepBillFiles(ctx context.Context, b, id uuid.UUID, sourceKey string) ([]int, error) {
	rows, err := r.Executor(ctx).Query(ctx, `UPDATE bill_files SET bill_id=(SELECT id FROM bills WHERE id=$3 AND budget_id=$1)
 WHERE budget_id=$1 AND source_key=$2 RETURNING position`, b, sourceKey, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int])
}

func (r *billRepo) AddBillFile(ctx context.Context, b, id uuid.UUID, f model.BillFile) (bool, error) {
	tag, err := r.Executor(ctx).Exec(ctx, `INSERT INTO bill_files(id,budget_id,bill_id,source_key,position,mailbox,file_name,size_bytes,storage_path)
 SELECT $3,$1,b.id,$4,$5,lower($6),$7,$8,$9 FROM bills b WHERE b.id=$2 AND b.budget_id=$1 ON CONFLICT (budget_id,source_key,position) DO NOTHING`,
		b, id, f.ID, f.SourceKey, f.Position, f.Mailbox, f.FileName, f.Size, f.StoragePath)
	return err == nil && tag.RowsAffected() > 0, err
}

func (r *billRepo) AttachBillFiles(ctx context.Context, budget *uuid.UUID) error {
	db := r.Executor(ctx)
	if _, err := db.Exec(ctx, `DELETE FROM transaction_documents d USING bill_files f JOIN bills b ON b.id=f.bill_id
 WHERE d.id=f.id AND NOT d.deleted AND b.transaction_id IS NULL AND ($1::uuid IS NULL OR f.budget_id=$1)`, budget); err != nil {
		return err
	}
	// One the user deleted keeps its row, so it isn't put back.
	_, err := db.Exec(ctx, `INSERT INTO transaction_documents(id,budget_id,transaction_id,file_name,mime_type,size_bytes,storage_path,mailbox)
 SELECT f.id,f.budget_id,b.transaction_id,coalesce(nullif(regexp_replace(b.party,'[^a-zA-Z0-9]+','','g'),''),'Bill')||'_'||to_char(coalesce(b.due_date,f.created_at::date),'YYYYMMDD')
  ||CASE WHEN f.position>0 THEN '-'||(f.position+1) ELSE '' END||'.pdf','application/pdf',f.size_bytes,f.storage_path,f.mailbox
 FROM bill_files f JOIN bills b ON b.id=f.bill_id
 WHERE b.transaction_id IS NOT NULL AND ($1::uuid IS NULL OR f.budget_id=$1)
 AND NOT EXISTS (SELECT FROM transaction_documents d WHERE d.id=f.id AND (d.deleted OR d.transaction_id=b.transaction_id))
 ON CONFLICT (id) DO UPDATE SET transaction_id=excluded.transaction_id,updated_at=now()`, budget)
	return err
}

func (r *billRepo) Bills(ctx context.Context, b uuid.UUID, since, today, until string) ([]model.Bill, error) {
	out := []model.Bill{}
	err := r.Executor(ctx).QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',b.id,'ruleId',b.rule_id,'party',b.party,
  'accountId',b.account_id,'account',coalesce((SELECT name FROM accounts WHERE id=b.account_id),''),'dueDate',b.due_date,
  'amount',coalesce(b.billed,b.estimate),'estimated',b.billed IS NULL,'autopay',b.autopay,
  'connection',b.connection,'problem',b.problem,'fromMessage',b.source_key<>'','files',(`+billFilesJSON+`),'arrivedOn',b.arrived_on,'status',x.status,
  'payment',(SELECT `+expectedTransactionJSON+` FROM transactions t WHERE t.id=b.transaction_id AND `+livePayment+`),
  'suggestion',CASE WHEN x.status IN ('upcoming','unconfirmed') THEN (SELECT `+expectedTransactionJSON+` FROM (
   SELECT t.* FROM `+billPayments+` AND (fit.same OR fit.named) AND fit.off<=coalesce(b.billed,b.estimate)
   ORDER BY fit.off,t.date DESC LIMIT 1) t) END
  ) ORDER BY b.due_date,b.party),'[]')
 FROM bills b CROSS JOIN LATERAL (SELECT CASE WHEN NOT (`+openBill+`) THEN coalesce(b.closed,'paid')
  WHEN b.due_date<$3::text::date THEN 'unconfirmed' ELSE 'upcoming' END AS status) x
 WHERE b.budget_id=$1 AND (b.due_date<=$4::text::date OR b.problem<>'')
 -- A reminder about a card statement is the statement, not another bill.
 AND NOT (b.rule_id IS NULL AND EXISTS (SELECT FROM card_dues d WHERE d.budget_id=b.budget_id AND abs(d.due_date-b.due_date)<=3 AND b.billed IN (d.total,d.minimum)))
 AND (x.status IN ('upcoming','unconfirmed') OR b.due_date>=$2::text::date)`,
		b, since, today, until).Scan(&out)
	return out, err
}

func (r *billRepo) BillSource(ctx context.Context, b, id uuid.UUID) (string, error) {
	key := ""
	err := r.Executor(ctx).QueryRow(ctx, `SELECT source_key FROM bills WHERE id=$1 AND budget_id=$2`, id, b).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && key == "" {
		return "", notFoundError("bill")
	}
	return key, err
}

func (r *billRepo) AddOccurrence(ctx context.Context, rule model.RecurringTransaction, date model.Date) error {
	db := r.Executor(ctx)
	// The estimate follows what was actually paid lately.
	const estimate = `coalesce((SELECT round(avg(x.a),2) FROM (SELECT -t.amount::numeric(14,2) AS a FROM bills o JOIN transactions t ON t.id=o.transaction_id
  WHERE o.rule_id=$2 AND ` + livePayment + ` ORDER BY t.date DESC LIMIT 3) x),abs($3::numeric))`
	tag, err := db.Exec(ctx, `UPDATE bills SET rule_id=$2,period=$4::text::date,estimate=`+estimate+`,payee_id=coalesce(payee_id,$6),
  account_id=coalesce(account_id,$7),autopay=autopay OR $8,updated_at=now()
 WHERE id=(SELECT b.id FROM bills b WHERE b.budget_id=$1 AND b.rule_id IS NULL AND abs(b.due_date-$4::text::date)<=10
  AND (b.payee_id=$6 OR greatest(word_similarity(lower($5),lower(b.party)),word_similarity(lower(b.party),lower($5)))>0.6)
  ORDER BY abs(b.due_date-$4::text::date) LIMIT 1)
 AND NOT EXISTS (SELECT FROM bills WHERE rule_id=$2 AND period=$4::text::date)`,
		rule.BudgetID, rule.ID, rule.Amount, date, rule.Name, rule.PayeeID, rule.AccountID, rule.Autopay)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO bills(budget_id,rule_id,estimate,period,due_date,party,payee_id,account_id,autopay)
 VALUES($1,$2,`+estimate+`,$4::text::date,$4::text::date,$5,$6,$7,$8) ON CONFLICT (rule_id,period) DO NOTHING`,
		rule.BudgetID, rule.ID, rule.Amount, date, rule.Name, rule.PayeeID, rule.AccountID, rule.Autopay)
	return err
}

func (r *billRepo) MatchPayments(ctx context.Context, budget *uuid.UUID) error {
	// Each debit goes to one bill and each bill to one debit: the pairs that
	// are nearest from both sides win, and the rest wait for the next pass.
	_, err := r.Executor(ctx).Exec(ctx, `WITH pairs AS (
  SELECT b.id,t.id AS txn,row_number() OVER (PARTITION BY b.id ORDER BY fit.off,abs(t.date::date-b.due_date),t.id) AS for_bill,
   row_number() OVER (PARTITION BY t.id ORDER BY abs(t.date::date-b.due_date),b.id) AS for_txn
  FROM bills b CROSS JOIN LATERAL (SELECT t.id,t.date,fit.off FROM `+billPayments+` AND s.sure) t(id,date,off)
  CROSS JOIN LATERAL (SELECT t.off) fit
  WHERE ($1::uuid IS NULL OR b.budget_id=$1) AND `+openBill+`)
 UPDATE bills SET transaction_id=pairs.txn,updated_at=now() FROM pairs WHERE pairs.id=bills.id AND for_bill=1 AND for_txn=1`, budget)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return nil // another pass got there first
	}
	return err
}

func (r *billRepo) SaveNotice(ctx context.Context, b uuid.UUID, n model.BillNotice) (uuid.UUID, error) {
	db := r.Executor(ctx)
	// One notice at a time, so two reminders can't both add a bill.
	if _, err := db.Exec(ctx, `SELECT 1 FROM budgets WHERE id=$1 FOR UPDATE`, b); err != nil {
		return uuid.Nil, err
	}
	if n.SourceKey != "" {
		// Reading a message again replaces a bill still waiting for a person,
		// and leaves alone one somebody has dealt with.
		if _, err := db.Exec(ctx, `DELETE FROM bills b WHERE b.budget_id=$1 AND b.source_key=$2 AND b.problem<>'' AND `+openBill, b, n.SourceKey); err != nil {
			return uuid.Nil, err
		}
		var known uuid.UUID
		err := db.QueryRow(ctx, `SELECT id FROM bills WHERE budget_id=$1 AND source_key=$2`, b, n.SourceKey).Scan(&known)
		if !errors.Is(err, pgx.ErrNoRows) {
			return known, err
		}
	}
	if n.Amount > 0 && n.DueDate != "" {
		id, fit, listed, err := nearestBill(ctx, db, b, n)
		if err != nil {
			return uuid.Nil, err
		}
		if fit != 0 && fit != billUnclear {
			// Settled or not: a late reminder must not open a paid bill again.
			// One matched by amount alone keeps the due date its bill gave, and
			// so does one whose payment failed.
			_, err = db.Exec(ctx, `UPDATE bills b SET arrived_on=CASE WHEN billed IS NULL AND `+openBill+` THEN CURRENT_DATE ELSE arrived_on END,
  billed=CASE WHEN `+openBill+` THEN $2::numeric ELSE billed END,
  due_date=CASE WHEN `+openBill+` AND $6='' AND (connection='' OR $5<>'') THEN $3::text::date ELSE due_date END,
  problem=CASE WHEN `+openBill+` AND $6<>'' THEN $6 ELSE problem END,
  connection=CASE WHEN $5<>'' THEN $5 ELSE connection END,autopay=autopay OR $4,updated_at=now() WHERE id=$1`,
				id, n.Amount, n.DueDate, n.Autopay, n.Connection, n.Problem)
			return id, err
		}
		if fit == billUnclear && n.Problem == "" {
			n.Problem = "This may be the " + listed + " bill you already have. Keep it if it's another one."
		}
	}
	var added uuid.UUID
	err := db.QueryRow(ctx, `INSERT INTO bills(budget_id,party,billed,due_date,period,autopay,connection,problem,source_key,arrived_on)
 VALUES($1,$2,nullif($3::numeric,0),nullif($4,'')::date,coalesce(nullif($4,'')::date,CURRENT_DATE),$5,$6,$7,$8,CURRENT_DATE) RETURNING id`,
		b, n.Biller, n.Amount, n.DueDate, n.Autopay, n.Connection, n.Problem, n.SourceKey).Scan(&added)
	return added, err
}

// billUnclear is nearestBill's fit for a bill that may or may not be the one.
const billUnclear = 5

// nearestBill finds the bill a notice is most likely about and how well it
// fits: 1 the same connection, 2 the same amount, 3 an estimate waiting for its
// bill, 4 a settled one that a late reminder repeats, billUnclear, or 0 for
// none. Bills with two different connection numbers never fit.
func nearestBill(ctx context.Context, db DBTX, b uuid.UUID, n model.BillNotice) (id uuid.UUID, fit int, listed string, err error) {
	err = db.QueryRow(ctx, `SELECT b.id,x.fit,b.party FROM bills b LEFT JOIN payees p ON p.id=b.payee_id
 CROSS JOIN LATERAL (SELECT CASE WHEN b.connection<>'' AND $5<>'' THEN 1 WHEN b.billed=$3::numeric THEN 2 WHEN b.billed IS NULL THEN 3
  WHEN NOT (`+openBill+`) AND b.connection='' AND $5='' THEN 4 ELSE 5 END AS fit) x
 WHERE b.budget_id=$1 AND abs(b.due_date-$4::text::date)<=12 AND (b.connection='' OR $5='' OR b.connection=$5)
 AND greatest(word_similarity(lower($2),lower(b.party)),word_similarity(lower(b.party),lower($2)),
  word_similarity(lower($2),lower(p.name)),word_similarity(lower(p.name),lower($2)))>0.6
 ORDER BY x.fit,abs(b.due_date-$4::text::date),b.rule_id NULLS LAST LIMIT 1`, b, n.Biller, n.Amount, n.DueDate, n.Connection).Scan(&id, &fit, &listed)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return id, fit, listed, err
}

func (r *billRepo) SaveBill(ctx context.Context, op model.AuditOperation, id uuid.UUID, in model.BillInput, create bool) error {
	db := r.Executor(ctx)
	action, sql := "UPDATE", `UPDATE bills SET party=coalesce(nullif($3,''),party),
 billed=CASE WHEN $4::numeric=0 OR billed IS NULL AND estimate=$4::numeric THEN billed ELSE $4::numeric END,
 due_date=coalesce(nullif($5::text,'')::date,due_date),problem=CASE WHEN $4::numeric=0 OR $5::text='' THEN problem ELSE '' END,closed=nullif($6,''),account_id=coalesce((SELECT id FROM accounts WHERE id=$7 AND budget_id=$2 AND NOT deleted),account_id),updated_at=now() WHERE id=$1 AND budget_id=$2`
	if create {
		action, sql = "CREATE", `INSERT INTO bills(id,budget_id,party,billed,due_date,period,closed,account_id) VALUES($1,$2,$3,$4::numeric,$5::text::date,$5::text::date,nullif($6,''),
 (SELECT id FROM accounts WHERE id=$7 AND budget_id=$2 AND NOT deleted))`
	}
	tag, err := db.Exec(ctx, sql, id, op.BudgetID, in.Party, in.Amount, in.DueDate, in.Closed, in.AccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFoundError("bill")
	}
	changes := map[string]any{"amount": map[string]any{"type": "set", "to": in.Amount}, "due_date": map[string]any{"type": "set", "to": in.DueDate}}
	if in.Closed != "" {
		changes = map[string]any{"closed": map[string]any{"type": "set", "to": in.Closed}}
	}
	return auditBill(ctx, db, op, id, action, changes)
}

func (r *billRepo) PayBill(ctx context.Context, op model.AuditOperation, id uuid.UUID, transaction *uuid.UUID) error {
	db := r.Executor(ctx)
	// Unlinking keeps the debit off this bill, or the next pass would link it
	// again: the bill waits for the user instead.
	tag, err := db.Exec(ctx, `UPDATE bills b SET transaction_id=$3,closed=NULL,updated_at=now(),
  refused=CASE WHEN $3::uuid IS NULL AND b.transaction_id IS NOT NULL THEN array_append(array_remove(b.refused,b.transaction_id),b.transaction_id) ELSE array_remove(b.refused,$3) END
 WHERE b.id=$1 AND b.budget_id=$2 AND ($3::uuid IS NULL OR EXISTS (SELECT FROM transactions t WHERE t.id=$3 AND t.budget_id=$2 AND `+livePayment+`))`,
		id, op.BudgetID, transaction)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFoundError("bill or payment")
	}
	return auditBill(ctx, db, op, id, "UPDATE", map[string]any{"paid": map[string]any{"type": "set", "to": transaction != nil}})
}

func (r *billRepo) BillCandidates(ctx context.Context, b, id uuid.UUID) ([]model.ExpectedTransaction, error) {
	out := []model.ExpectedTransaction{}
	err := r.Executor(ctx).QueryRow(ctx, `SELECT coalesce(jsonb_agg(`+expectedTransactionJSON+` ORDER BY rank),'[]') FROM (
  SELECT t.*,row_number() OVER (ORDER BY s.sure DESC,(fit.same OR fit.named) DESC NULLS LAST,fit.off,t.date DESC) AS rank
  FROM bills b CROSS JOIN LATERAL (SELECT t.*,fit.same,fit.named,fit.off,s.sure FROM `+billPayments+`) x
  JOIN transactions t ON t.id=x.id CROSS JOIN LATERAL (SELECT x.same,x.named,x.off) fit CROSS JOIN LATERAL (SELECT x.sure) s
  WHERE b.id=$2 AND b.budget_id=$1 ORDER BY rank LIMIT 20) t`, b, id).Scan(&out)
	return out, err
}

func (r *billRepo) CardDues(ctx context.Context, b uuid.UUID, today string) ([]model.CardDue, error) {
	out := []model.CardDue{}
	err := r.Executor(ctx).QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('statementId',d.statement_id,'accountId',d.account_id,'card',d.name,
  'dueDate',d.due_date,'total',d.total,'minimum',d.minimum,'paid',d.paid,'remaining',greatest(d.total-d.paid,0),'newSpending',d.new_spending,
  'status',CASE WHEN d.confirmed OR d.paid>=d.total THEN 'paid' WHEN d.due_date<$2::text::date THEN 'unconfirmed' ELSE 'due' END,'confirmed',d.confirmed)
  ORDER BY d.due_date,d.name),'[]') FROM card_dues d WHERE d.budget_id=$1`, b, today).Scan(&out)
	return out, err
}

func (r *billRepo) ConfirmCardDue(ctx context.Context, op model.AuditOperation, statement, account uuid.UUID, paid bool) error {
	db := r.Executor(ctx)
	sql := `INSERT INTO card_due_confirmations(statement_id,account_id) SELECT statement_id,account_id FROM card_dues
 WHERE budget_id=$1 AND statement_id=$2 AND account_id=$3 ON CONFLICT DO NOTHING`
	if !paid {
		sql = `DELETE FROM card_due_confirmations c USING statement_imports i WHERE i.id=c.statement_id AND i.budget_id=$1 AND c.statement_id=$2 AND c.account_id=$3`
	}
	tag, err := db.Exec(ctx, sql, op.BudgetID, statement, account)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return notFoundError("card statement")
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 VALUES($1,$2,'card_due',$3,1,'UPDATE',jsonb_build_object('paid',jsonb_build_object('type','set','to',$4::bool)))`, op.BudgetID, op.ID, account, paid)
	return err
}

func (r *billRepo) Suggestions(ctx context.Context, b uuid.UUID, today string) ([]model.RecurringSuggestion, error) {
	out := []model.RecurringSuggestion{}
	err := r.Executor(ctx).QueryRow(ctx, `WITH paid AS (
  SELECT t.payee_id,t.account_id,CASE WHEN t.category_parts IS NULL THEN t.category_id END AS category_id,t.date::date AS on_date,-t.amount::numeric(14,2) AS amount,
   t.date::date-lag(t.date::date) OVER w AS gap,row_number() OVER (PARTITION BY t.payee_id,t.account_id ORDER BY t.date DESC,t.id) AS n
  FROM transactions t WHERE t.budget_id=$1 AND `+livePayment+` AND t.transfer_account_id IS NULL AND t.payee_id IS NOT NULL
   AND t.date::date>$2::text::date-160 WINDOW w AS (PARTITION BY t.payee_id,t.account_id ORDER BY t.date,t.id)
 ), monthly AS (
  SELECT payee_id,account_id,max(on_date) AS last,round(avg(amount),2) AS amount,min(amount)=max(amount) AS fixed,
   (array_agg(category_id ORDER BY on_date DESC))[1] AS category_id
  FROM paid WHERE n<=3 GROUP BY payee_id,account_id
  HAVING count(*)=3 AND bool_and(n=3 OR gap BETWEEN 26 AND 35) AND max(amount)<=min(amount)*2 AND max(on_date)>=$2::text::date-40
 )
 SELECT coalesce(jsonb_agg(jsonb_build_object('payeeId',p.id,'payee',p.name,'accountId',a.id,'account',a.name,'categoryId',m.category_id,
  'amount',-m.amount,'fixed',m.fixed,'lastDate',m.last,'nextDate',(m.last+interval '1 month')::date) ORDER BY m.amount DESC),'[]')
 FROM monthly m JOIN payees p ON p.id=m.payee_id AND NOT p.deleted JOIN accounts a ON a.id=m.account_id AND NOT a.deleted AND NOT a.closed
 WHERE NOT EXISTS (SELECT FROM recurring_transactions r WHERE r.budget_id=$1 AND r.payee_id=p.id AND NOT r.deleted)
 AND NOT EXISTS (SELECT FROM recurring_dismissals d WHERE d.payee_id=p.id)`, b, today).Scan(&out)
	return out, err
}

func (r *billRepo) DismissSuggestion(ctx context.Context, b, payee uuid.UUID) error {
	tag, err := r.Executor(ctx).Exec(ctx, `INSERT INTO recurring_dismissals(payee_id,budget_id) SELECT id,budget_id FROM payees WHERE id=$2 AND budget_id=$1
 ON CONFLICT (payee_id) DO UPDATE SET created_at=now()`, b, payee)
	if err == nil && tag.RowsAffected() == 0 {
		return notFoundError("payee")
	}
	return err
}

func auditBill(ctx context.Context, db DBTX, op model.AuditOperation, id uuid.UUID, action string, changes map[string]any) error {
	_, err := db.Exec(ctx, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 VALUES($1,$2,'bill',$3,1,$4,$5)`, op.BudgetID, op.ID, id, action, changes)
	return err
}
