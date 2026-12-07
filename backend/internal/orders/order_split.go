package orders

// ══════════════════════════════════════════════════════════════════════
// **«صاروا طلبين»** (قرارُ المالك ٢٠٢٦-١٢-٠٦)
// ══════════════════════════════════════════════════════════════════════
//
// الزبونُ طلب من مكانين والطلبُ مكتوبٌ واحداً — **فالأجرةُ تزيد رسمَ مصدرٍ إضافيٍّ واحد**
// (`orders.extra_source_fee` ونسبةُ `orders.source_mid_percent` من الأجرة)، كما يزيد طلبُ التطبيق
// من متجرين (`extraSourceFee`). و«رجع طلب واحد» يطرحها.
//
//	الكابتن   ⇐ يطلب، **والأجرةُ لا تتبدّل حتّى توافق الإدارة** (الكابتنُ يربح من الزيادة)
//	           و«رجع طلب واحد» فوراً بلا موافقة — يُنزل الأجرة
//	الواتساب  ⇐ الموظّفُ يكتب «صاروا طلبين» في محادثة الزبون فتقع فوراً، و«طلب واحد» يُرجعها
//
// **والأجرةُ اليدويّةُ لا تُمسّ** (`ErrFeeManualLocked`)، **وبعد التسليم لا تبديل.** والمالُ من باب
// «تعديل الأجرة» نفسِه (`editDeliveryFee`) بلا علامة اليد — **فلا قاعدةَ دفترٍ جديدة.**

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/httpx"
)

var (
	// ErrSplitAlready **الطلبُ صار طلبين أصلاً** — أو طلبٌ معلّقٌ ينتظر الإدارة.
	ErrSplitAlready = httpx.NewError(http.StatusConflict, "split_already", "errors.split_already")
	// ErrSplitNone **الطلبُ طلبٌ واحد** — لا شيءَ يُرجَع.
	ErrSplitNone = httpx.NewError(http.StatusConflict, "split_none", "errors.split_none")
	// ErrSplitNoExtra **رسمُ المصدر الإضافيّ صفر** — لا زيادةَ تُضاف (يُضبط من الإعدادات).
	ErrSplitNoExtra = httpx.NewError(http.StatusUnprocessableEntity, "split_no_extra", "errors.split_no_extra")
	// ErrSplitNotApplicable **طلبٌ خاصٌّ أجرتُه يحدّدها الكابتن** ولم تُوثَّق — يكتبها هو.
	ErrSplitNotApplicable = httpx.NewError(http.StatusConflict, "split_not_applicable", "errors.split_not_applicable")
	// ErrSplitRequestNotFound **لا طلبَ معلّقاً بهذا المعرّف.**
	ErrSplitRequestNotFound = httpx.NewError(http.StatusNotFound, "split_request_not_found", "errors.split_request_not_found")
)

// splitReasonOn/splitReasonOff **سببُ التعديل في سجلّ الطلب وإشعاراته.**
const (
	splitReasonOn  = "صاروا طلبين"
	splitReasonOff = "رجع طلب واحد"
)

// SplitExtra **زيادةُ «صاروا طلبين» على أجرةٍ** — رسمُ مصدرٍ إضافيٍّ واحد.
func (s *Service) SplitExtra(ctx context.Context, q dbtx.Querier, base int64) int64 {
	if s.settings == nil || base < 0 {
		return 0
	}
	st := s.settings.On(q)
	return base*st.GetInt(ctx, "orders.source_mid_percent")/100 + st.GetInt(ctx, "orders.extra_source_fee")
}

// SplitResult **ما وقع** — للردّ والتدقيق ورسالة الزبون.
type SplitResult struct {
	OrderID string `json:"order_id"`
	Number  int64  `json:"number"`
	On      bool   `json:"on"`
	Extra   int64  `json:"extra"`
	OldFee  int64  `json:"old_fee"`
	NewFee  int64  `json:"new_fee"`
	// CustomerFee **ما يدفعه الزبونُ للتوصيل بعدها** — بعد أيّ إعفاء.
	CustomerFee int64 `json:"customer_fee"`
	// Origin/RecipientPhone **لرسالة الواتساب** — `whatsapp` ورقمُ الزبون.
	Origin         string `json:"-"`
	RecipientPhone string `json:"-"`
	CustomerID     string `json:"-"`
	DriverID       string `json:"-"`
}

// ApplySplit **«صاروا طلبين» (`on`) أو «رجع طلب واحد»** — ذرّيّاً من باب تعديل الأجرة.
func (s *Service) ApplySplit(ctx context.Context, actorID, orderID string, on bool) (*SplitResult, error) {
	reason := splitReasonOff
	if on {
		reason = splitReasonOn
	}
	res := &SplitResult{OrderID: orderID, On: on}

	// **الخاصُّ قبل توثيق أجرته** — أجرةُ المنصّة لقطةٌ على الطلب (`custom_fee_snapshot`) تُبدَّل وحدَها.
	done, err := s.splitCustomSnapshot(ctx, actorID, orderID, on, res)
	if err != nil || done {
		return res, err
	}

	o, fr, err := s.editDeliveryFee(ctx, actorID, orderID, EditFeeRequest{Reason: reason}, nil,
		&autoFee{fee: func(ctx context.Context, tx pgx.Tx, row autoFeeRow) (int64, error) {
			before := row.FeeBefore
			if row.Kind == KindCustom {
				var fee *int64
				if err := tx.QueryRow(ctx, `SELECT custom_fee FROM orders WHERE id = $1`, orderID).Scan(&fee); err != nil {
					return 0, err
				}
				if fee == nil {
					return 0, ErrFeeEditNotAgreed
				}
				before = *fee
			}
			res.OldFee = before
			if on {
				if row.SplitFee > 0 {
					return 0, ErrSplitAlready
				}
				extra := s.SplitExtra(ctx, tx, before-row.SplitFee)
				if extra <= 0 {
					return 0, ErrSplitNoExtra
				}
				res.Extra = extra
				_, err := tx.Exec(ctx, `UPDATE orders SET split_fee = $2 WHERE id = $1`, orderID, extra)
				return before + extra, err
			}
			if row.SplitFee <= 0 {
				return 0, ErrSplitNone
			}
			res.Extra = row.SplitFee
			_, err := tx.Exec(ctx, `UPDATE orders SET split_fee = 0 WHERE id = $1`, orderID)
			return max64(before-row.SplitFee, 1), err
		}})
	if err != nil {
		return res, err
	}
	res.NewFee = fr.NewFee
	res.CustomerFee = fr.NewFee - fr.Waived
	if o != nil {
		res.Number, res.Origin, res.CustomerID = o.Number, o.Origin, o.CustomerID
		if o.DriverID != nil {
			res.DriverID = *o.DriverID
		}
		if o.Kind == KindCustom {
			res.CustomerFee = fr.NewFee
		}
	}
	_ = s.db.QueryRow(ctx, `SELECT COALESCE(recipient_phone, '') FROM orders WHERE id = $1`, orderID).
		Scan(&res.RecipientPhone)
	return res, nil
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// splitCustomSnapshot **خاصٌّ لم تُوثَّق أجرتُه** — المنصّةُ تحدّدها (`admin_defined`) فتُبدَّل لقطتُها،
// والكابتنُ يحدّدها فلا شيءَ يُبدَّل (`ErrSplitNotApplicable`). ويردّ أعالجه.
func (s *Service) splitCustomSnapshot(ctx context.Context, actorID, orderID string, on bool, res *SplitResult) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var kind, status, source string
	var fee, snap *int64
	var manual bool
	var split, number int64
	var driverID *string
	err = tx.QueryRow(ctx, `
		SELECT kind, status, custom_fee_source, custom_fee, custom_fee_snapshot, fee_manual, split_fee, number,
		       driver_id::text
		  FROM orders WHERE id = $1 FOR UPDATE`, orderID).
		Scan(&kind, &status, &source, &fee, &snap, &manual, &split, &number, &driverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, httpx.ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if kind != KindCustom || fee != nil {
		return false, nil
	}
	if terminal(status) {
		return true, ErrOrderEditClosed
	}
	if manual {
		return true, ErrFeeManualLocked
	}
	if source != "admin_defined" || snap == nil {
		return true, ErrSplitNotApplicable
	}
	before := *snap
	res.OldFee, res.Number = before, number
	var next int64
	if on {
		if split > 0 {
			return true, ErrSplitAlready
		}
		extra := s.SplitExtra(ctx, tx, before)
		if extra <= 0 {
			return true, ErrSplitNoExtra
		}
		res.Extra, next, split = extra, before+extra, extra
	} else {
		if split <= 0 {
			return true, ErrSplitNone
		}
		res.Extra, next, split = split, max64(before-split, 0), 0
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET custom_fee_snapshot = $2, split_fee = $3, updated_at = now()
		WHERE id = $1`, orderID, next, split); err != nil {
		return true, err
	}
	reason := splitReasonOff
	if on {
		reason = splitReasonOn
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO order_events (order_id, from_status, to_status, actor_id, note, driver_id)
		VALUES ($1, $2, $2, $3, $4, $5)`, orderID, status, actorRef(actorID),
		fmt.Sprintf("تعديل الأجرة: أجرة التوصيل %s ← %s ل.س — السبب: %s", groupDigits(before), groupDigits(next), reason),
		driverID); err != nil {
		return true, err
	}
	if err := tx.Commit(ctx); err != nil {
		return true, err
	}
	res.NewFee, res.CustomerFee = next, next
	if o, err := s.GetByID(ctx, orderID); err == nil {
		res.Origin, res.CustomerID = o.Origin, o.CustomerID
		if o.DriverID != nil {
			res.DriverID = *o.DriverID
		}
		s.publishOrder(o)
		s.notifyCustomPriceChanged(ctx, o, reason, false)
	}
	return true, nil
}

// ── طلبُ الكابتن ─────────────────────────────────────────────────────────

// SplitRequest **طلبُ «صاروا طلبين» كما يراه الكابتنُ واللوحة.**
type SplitRequest struct {
	ID        string  `json:"id"`
	OrderID   string  `json:"order_id"`
	Status    string  `json:"status"`
	Extra     int64   `json:"extra"`
	Note      string  `json:"note,omitempty"`
	CreatedAt string  `json:"created_at"`
	DecidedAt *string `json:"decided_at,omitempty"`
}

// RequestSplit **الكابتنُ يطلب «صاروا طلبين»** — على طلبه الحيّ، والمعلّقُ يرجع نفسه.
//
// **ويُردّ فوراً ما لا تقبله الإدارةُ أصلاً**: طلبين أصلاً، أجرةٌ يدويّة، خاصٌّ بأجرة الكابتن.
func (s *Service) RequestSplit(ctx context.Context, driverID, orderID string) (*SplitRequest, bool, error) {
	var status, kind, source string
	var manual bool
	var split int64
	var fee *int64
	err := s.db.QueryRow(ctx, `
		SELECT status, kind, custom_fee_source, fee_manual, split_fee, custom_fee
		  FROM orders WHERE id = $1 AND driver_id = $2`, orderID, driverID).
		Scan(&status, &kind, &source, &manual, &split, &fee)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, httpx.ErrNotFound
	}
	if err != nil {
		return nil, false, err
	}
	switch {
	case terminal(status):
		return nil, false, ErrOrderEditClosed
	case manual:
		return nil, false, ErrFeeManualLocked
	case split > 0:
		return nil, false, ErrSplitAlready
	case kind == KindCustom && fee == nil && source != "admin_defined":
		return nil, false, ErrSplitNotApplicable
	}
	var id string
	err = s.db.QueryRow(ctx, `
		INSERT INTO order_split_requests (order_id, driver_id) VALUES ($1, $2)
		ON CONFLICT (order_id) WHERE status = 'pending' DO NOTHING
		RETURNING id::text`, orderID, driverID).Scan(&id)
	created := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}
	r, err := s.LatestSplitRequest(ctx, orderID)
	return r, created, err
}

// LatestSplitRequest **آخرُ طلبٍ على الطلب** — المعلّقُ أو قرارُه الأخير.
func (s *Service) LatestSplitRequest(ctx context.Context, orderID string) (*SplitRequest, error) {
	var r SplitRequest
	var note *string
	err := s.db.QueryRow(ctx, `
		SELECT id::text, order_id::text, status, extra, note,
		       to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       to_char(decided_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		  FROM order_split_requests WHERE order_id = $1
		 ORDER BY (status = 'pending') DESC, created_at DESC LIMIT 1`, orderID).
		Scan(&r.ID, &r.OrderID, &r.Status, &r.Extra, &note, &r.CreatedAt, &r.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if note != nil {
		r.Note = *note
	}
	return &r, nil
}

// CancelSplitRequest **الكابتنُ يسحب طلبه المعلّق** — ويردّ أكان معلّقٌ.
func (s *Service) CancelSplitRequest(ctx context.Context, driverID, orderID string) (bool, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE order_split_requests SET status = 'cancelled', decided_at = now()
		 WHERE order_id = $1 AND driver_id = $2 AND status = 'pending'`, orderID, driverID)
	return tag.RowsAffected() > 0, err
}

// DriverOwnsOpenOrder **أهذا طلبُ الكابتن ولم يُسلَّم بعد؟**
func (s *Service) DriverOwnsOpenOrder(ctx context.Context, driverID, orderID string) error {
	var status string
	err := s.db.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1 AND driver_id = $2`, orderID, driverID).
		Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if terminal(status) {
		return ErrOrderEditClosed
	}
	return nil
}

// DecideSplitRequest **الإدارةُ توافق أو ترفض** — والموافقةُ تقع من باب `ApplySplit`، **فإن تعذّرت
// (أجرةٌ يدويّة، طلبٌ سُلّم) يبقى الطلبُ معلّقاً والخطأُ يُقال.**
func (s *Service) DecideSplitRequest(ctx context.Context, actorID, requestID string, approve bool,
	note string) (*SplitResult, string, string, error) {
	var orderID string
	var driverID *string
	err := s.db.QueryRow(ctx, `
		SELECT order_id::text, driver_id::text FROM order_split_requests WHERE id = $1 AND status = 'pending'`,
		requestID).Scan(&orderID, &driverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", "", ErrSplitRequestNotFound
	}
	if err != nil {
		return nil, "", "", err
	}
	driver := ""
	if driverID != nil {
		driver = *driverID
	}
	var res *SplitResult
	status := "rejected"
	if approve {
		status = "approved"
		if res, err = s.ApplySplit(ctx, actorID, orderID, true); err != nil {
			return nil, orderID, driver, err
		}
	}
	var extra int64
	if res != nil {
		extra = res.Extra
	}
	tag, err := s.db.Exec(ctx, `
		UPDATE order_split_requests
		   SET status = $2, decided_at = now(), decided_by = $3, note = NULLIF($4, ''), extra = $5
		 WHERE id = $1 AND status = 'pending'`, requestID, status, actorRef(actorID), note, extra)
	if err != nil {
		return res, orderID, driver, err
	}
	if tag.RowsAffected() == 0 {
		return res, orderID, driver, ErrSplitRequestNotFound
	}
	return res, orderID, driver, nil
}

// SplitAdminItem **سطرُ صفحة الطلبات في اللوحة.**
type SplitAdminItem struct {
	SplitRequest
	Number      int64  `json:"number"`
	OrderStatus string `json:"order_status"`
	Kind        string `json:"kind"`
	Origin      string `json:"origin"`
	DriverID    string `json:"driver_id"`
	DriverName  string `json:"driver_name"`
	DriverPhone string `json:"driver_phone"`
	// Fee/Preview **الأجرةُ الآن (قبل الإعفاء) وما تصيره بالموافقة.**
	Fee       int64  `json:"fee"`
	Preview   int64  `json:"preview"`
	FeeManual bool   `json:"fee_manual"`
	DecidedBy string `json:"decided_by,omitempty"`
}

// ListSplitRequests **طلباتُ سبعة أيّام** — المعلّقةُ أوّلاً، و`all` معها المقرَّرة.
func (s *Service) ListSplitRequests(ctx context.Context, all bool) ([]SplitAdminItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT q.id::text, q.order_id::text, q.status, q.extra, COALESCE(q.note, ''),
		       to_char(q.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       to_char(q.decided_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
		       o.number, o.status, o.kind, o.origin,
		       COALESCE(u.id::text, ''), COALESCE(u.full_name, ''), COALESCE(u.phone::text, ''),
		       CASE WHEN o.kind = 'custom' THEN COALESCE(o.custom_fee, o.custom_fee_snapshot, 0)
		            ELSE o.delivery_fee + o.promo_delivery_waived END,
		       o.fee_manual, COALESCE(d.full_name, '')
		  FROM order_split_requests q
		  JOIN orders o ON o.id = q.order_id
		  LEFT JOIN users u ON u.id = q.driver_id
		  LEFT JOIN users d ON d.id = q.decided_by
		 WHERE ($1 OR q.status = 'pending') AND q.created_at > now() - interval '7 days'
		 ORDER BY (q.status = 'pending') DESC, q.created_at DESC LIMIT 200`, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SplitAdminItem{}
	for rows.Next() {
		var it SplitAdminItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.Status, &it.Extra, &it.Note, &it.CreatedAt, &it.DecidedAt,
			&it.Number, &it.OrderStatus, &it.Kind, &it.Origin, &it.DriverID, &it.DriverName, &it.DriverPhone,
			&it.Fee, &it.FeeManual, &it.DecidedBy); err != nil {
			return nil, err
		}
		it.Preview = it.Fee
		if it.Status == "pending" {
			it.Preview = it.Fee + s.SplitExtra(ctx, s.db, it.Fee)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// SplitState **حالُ «صاروا طلبين» للكابتن على طلبه** — يُلحَق بنسخةٍ تعرف الزرّ وحدَها.
type SplitState struct {
	// Fee **الزيادةُ المطبّقة الآن** — وصفرٌ: طلبٌ واحد.
	Fee int64 `json:"fee"`
	// Pending **طلبُه ينتظر الإدارة.**
	Pending bool `json:"pending"`
	// Manual **الأجرةُ يدويّة** — الزرّ يقول إنّها لا تتبدّل.
	Manual bool `json:"manual"`
}

// SplitStates **حالُ قائمة طلباتٍ في استعلامٍ واحد.**
func (s *Service) SplitStates(ctx context.Context, ids []string) (map[string]SplitState, error) {
	out := map[string]SplitState{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT o.id::text, o.split_fee, o.fee_manual,
		       EXISTS (SELECT 1 FROM order_split_requests q WHERE q.order_id = o.id AND q.status = 'pending')
		  FROM orders o WHERE o.id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var st SplitState
		if err := rows.Scan(&id, &st.Fee, &st.Manual, &st.Pending); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

// ── أجرةُ المنطقة حين يصل موقعُ زبون الواتساب ───────────────────────────────

// applyWhatsAppZoneFee **موقعُ الزبون وصل وأجرةُ المنطقة تنتظره** (`zone_fee_pending`) — تصير أجرةَ
// الطلب ما لم يعدّلها المكتبُ بيده، **وتُمحى العلامةُ في الحالين.** ويردّ ما وقع (أو nil).
//
// **وطلبُ بوتٍ لم يُوافَق عليه بعد** (أجرةٌ صفر) لا يُسعَّر هنا — الموظّفُ يكتب أجرتَه بالموافقة.
func (s *Service) applyWhatsAppZoneFee(ctx context.Context, orderID string, lat, lng float64) (*EditFeeResult, error) {
	var pending bool
	var fee, split int64
	if err := s.db.QueryRow(ctx, `
		SELECT zone_fee_pending, delivery_fee + promo_delivery_waived, split_fee FROM orders WHERE id = $1`,
		orderID).Scan(&pending, &fee, &split); err != nil || !pending {
		return nil, err
	}
	clear := func() {
		if _, err := s.db.Exec(ctx, `UPDATE orders SET zone_fee_pending = false WHERE id = $1`, orderID); err != nil {
			s.logger.Warn("أجرة المنطقة: مسحُ العلامة سقط", "order", orderID, "error", err)
		}
	}
	zf, ok, err := s.ZoneFeeAt(ctx, s.db, lat, lng)
	if err != nil {
		return nil, err
	}
	if !ok || fee <= 0 {
		clear()
		return nil, nil
	}
	// **و«صاروا طلبين» تبقى فوق أجرة المنطقة.**
	target := zf + split
	if target == fee {
		clear()
		return nil, nil
	}
	_, res, err := s.editDeliveryFee(ctx, "", orderID, EditFeeRequest{Reason: zoneFeeReason}, nil,
		&autoFee{fee: func(ctx context.Context, tx pgx.Tx, row autoFeeRow) (int64, error) {
			_, err := tx.Exec(ctx, `UPDATE orders SET zone_fee_pending = false WHERE id = $1`, orderID)
			return zf + row.SplitFee, err
		}})
	if err != nil {
		clear()
		return nil, err
	}
	return &res, nil
}

// zoneFeeReason **سببُ تبديل الأجرة حين يصل الموقع.**
const zoneFeeReason = "وصل موقع الزبون — أجرة منطقته"
