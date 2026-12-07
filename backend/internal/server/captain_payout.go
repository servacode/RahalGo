package server

// ══════════════════════════════════════════════════════════════════════
// **قبضُ مستحقّات الكابتن: يومي · أسبوعي · شهري** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — `orders/payout_cycle.go`
// ══════════════════════════════════════════════════════════════════════
//
//	GET  /driver/payout-cycle                     دورةُ الكابتن، وهل نسختُه تعرف الاختيار
//	PUT  /driver/payout-cycle {"cycle":"daily"}    الكابتنُ يختار — يمشي من طلبه الجاي
//	GET  /admin/captain-payouts                    المستحقّون اليوم والمتأخّرون، وعددُ كلّ دورة
//	POST /admin/captain-payouts/{id}/paid          «دفعت» — بطريق طلبات السحب نفسِه (payout_requests + payout)
//	POST /admin/captain-payouts/all-daily          «خلص»: كلُّ الكباتن يومي — للأدمن وحدَه، وبتأكيدٍ بالصفحة
//
// **ويومُ الدفع من الإعدادات** (`payouts.weekly_day` الخميس، `payouts.monthly_day` أوّل الشهر) بتوقيت دمشق.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/approval"
	"github.com/servacode/rahalgo/backend/internal/authz"
	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/officecash"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// payoutCycleBuildKey **أوّلُ نسخةِ كابتنٍ فيها الاختيار** — وما دونها لا يصلها شي.
const payoutCycleBuildKey = "drivers.payout_cycle_build"

var (
	errCyclePayoutNothing = httpx.NewError(http.StatusConflict, "cycle_payout_nothing", "errors.cycle_payout_nothing")
	errAllDailyConfirm    = httpx.NewError(http.StatusBadRequest, "all_daily_confirm", "errors.validation")
	errAllDailyAdminOnly  = httpx.NewError(http.StatusForbidden, "all_daily_admin_only", "errors.forbidden")
)

// damascusZone **توقيتُ الخدمة** — كحساب اليوم (٩←٩) وحملات الواتساب.
var damascusZone = time.FixedZone("Asia/Damascus", 3*60*60)

// payoutCycleAllowed **أتعرف نسخةُ هذا النداء الاختيارَ وبطاقةَ التسليم؟**
func (s *Server) payoutCycleAllowed(r *http.Request) bool {
	kind, build := requestAppBuild(r)
	min := s.settings.GetInt(r.Context(), payoutCycleBuildKey)
	return kind == "driver" && min > 0 && int64(build) >= min
}

// attachHandovers **بطاقةُ «شو بتسلّم» للنسخة التي تعرفها** — عمولةُ المتجر وحصّتُه ودورتُه.
func (s *Server) attachHandovers(r *http.Request, list []driverOrder) error {
	if !s.payoutCycleAllowed(r) || len(list) == 0 {
		return nil
	}
	ids := make([]string, 0, len(list))
	for i := range list {
		if list[i].ReturnTo == "" {
			ids = append(ids, list[i].ID)
		}
	}
	got, err := s.orders.Handovers(r.Context(), s.pg, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if h, ok := got[list[i].ID]; ok {
			h := h
			list[i].Handover = &h
		}
	}
	return nil
}

// handleDriverPayoutCycle `GET /driver/payout-cycle`.
func (s *Server) handleDriverPayoutCycle(w http.ResponseWriter, r *http.Request) {
	uid := userIDFrom(r)
	var cycle string
	var at *time.Time
	if err := s.pg.QueryRow(r.Context(), `SELECT payout_cycle, payout_cycle_at FROM users WHERE id = $1`, uid).
		Scan(&cycle, &at); err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"cycle": cycle, "changed_at": at, "available": s.payoutCycleAllowed(r),
		"weekly_day":  s.settings.GetInt(r.Context(), "payouts.weekly_day"),
		"monthly_day": s.settings.GetInt(r.Context(), "payouts.monthly_day"),
	})
}

// handleDriverSetPayoutCycle `PUT /driver/payout-cycle` — والطلبُ المسنَدُ له هلّق يبقى على لقطته.
func (s *Server) handleDriverSetPayoutCycle(w http.ResponseWriter, r *http.Request) {
	req, err := decode[struct {
		Cycle string `json:"cycle"`
	}](r)
	if err != nil || !orders.ValidPayoutCycle(req.Cycle) {
		s.respondErr(w, errValidation)
		return
	}
	uid := userIDFrom(r)
	ctx := r.Context()
	tx, err := s.pg.Begin(ctx)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	old, err := orders.SetPayoutCycleTx(ctx, tx, uid, req.Cycle)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		s.respondErr(w, err)
		return
	}
	if old != "" {
		s.audit(r, "driver.payout_cycle_changed", "user", uid, map[string]any{"from": old, "to": req.Cycle})
		s.touch("driver", "ops")
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"cycle": req.Cycle, "changed": old != ""})
}

// captainDue صفٌّ في قائمة «مين لازم ندفعله».
type captainDue struct {
	DriverID string `json:"driver_id"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Cycle    string `json:"cycle"`
	// DueDate يومُ الدفع (بتوقيت دمشق) · Overdue فات ولسّا ما اندفع.
	DueDate string `json:"due_date"`
	Overdue bool   `json:"overdue"`
	// Amount **ما بينسحب من محفظته هلّق** — وهو ما يُدفع بـ«دفعت».
	Amount     int64      `json:"amount"`
	LastPaidAt *time.Time `json:"last_paid_at"`
	// OpenRequest طلبُ سحبٍ مفتوحٌ منه — يُقرَّر من صفحة السحب أوّلاً.
	OpenRequest string `json:"open_request,omitempty"`
}

// payDayOf **آخرُ يوم دفعٍ وصل** (اليوم أو قبله) لدورةٍ — بتوقيت دمشق.
func payDayOf(cycle string, today time.Time, weekday, monthDay int) time.Time {
	d := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, damascusZone)
	if cycle == orders.PayoutMonthly {
		if d.Day() >= monthDay {
			return time.Date(d.Year(), d.Month(), monthDay, 0, 0, 0, 0, damascusZone)
		}
		return time.Date(d.Year(), d.Month()-1, monthDay, 0, 0, 0, 0, damascusZone)
	}
	back := (int(d.Weekday()) - weekday + 7) % 7
	return d.AddDate(0, 0, -back)
}

// captainsDue **المستحقّون**: كابتنٌ أسبوعيّ أو شهريّ بمحفظته ما بينسحب، ويومُ دفعه وصل ولا دفعةَ
// مدفوعةً له من يومها.
func (s *Server) captainsDue(ctx context.Context, now time.Time) ([]captainDue, map[string]int64, error) {
	weekday := int(s.settings.GetInt(ctx, "payouts.weekly_day"))
	monthDay := int(s.settings.GetInt(ctx, "payouts.monthly_day"))
	today := now.In(damascusZone)
	counts := map[string]int64{orders.PayoutDaily: 0, orders.PayoutWeekly: 0, orders.PayoutMonthly: 0}
	crow, err := s.pg.Query(ctx, `
		SELECT u.payout_cycle, count(*) FROM users u
		 WHERE EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role_code = 'driver')
		 GROUP BY u.payout_cycle`)
	if err != nil {
		return nil, nil, err
	}
	for crow.Next() {
		var c string
		var n int64
		if err := crow.Scan(&c, &n); err != nil {
			crow.Close()
			return nil, nil, err
		}
		counts[c] = n
	}
	crow.Close()
	rows, err := s.pg.Query(ctx, `
		SELECT u.id::text, COALESCE(NULLIF(u.full_name, ''), u.phone::text), COALESCE(u.phone::text, ''),
		       u.payout_cycle,
		       GREATEST(w.balance - w.reserved - w.topup_locked, 0)::bigint,
		       (SELECT max(p.decided_at) FROM payout_requests p WHERE p.user_id = u.id AND p.status = 'paid'),
		       COALESCE((SELECT p.id::text FROM payout_requests p
		                  WHERE p.user_id = u.id AND p.status IN ('pending', 'processing') LIMIT 1), '')
		  FROM users u JOIN wallets w ON w.user_id = u.id
		 WHERE u.payout_cycle IN ('weekly', 'monthly')
		   AND EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role_code = 'driver')
		   AND w.balance - w.reserved - w.topup_locked > 0`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []captainDue{}
	todayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, damascusZone)
	for rows.Next() {
		var d captainDue
		if err := rows.Scan(&d.DriverID, &d.Name, &d.Phone, &d.Cycle, &d.Amount, &d.LastPaidAt, &d.OpenRequest); err != nil {
			return nil, nil, err
		}
		day := payDayOf(d.Cycle, today, weekday, monthDay)
		if d.LastPaidAt != nil && !d.LastPaidAt.Before(day) {
			continue
		}
		d.DueDate = day.Format("2006-01-02")
		d.Overdue = day.Before(todayStart)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	// **المتأخّرُ أوّلاً، ثمّ الأكبرُ مبلغاً.**
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Overdue != out[j].Overdue {
			return out[i].Overdue
		}
		return out[i].Amount > out[j].Amount
	})
	return out, counts, nil
}

// handleAdminCaptainPayouts `GET /admin/captain-payouts`.
func (s *Server) handleAdminCaptainPayouts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now()
	list, counts, err := s.captainsDue(ctx, now)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	weekday := int(s.settings.GetInt(ctx, "payouts.weekly_day"))
	monthDay := int(s.settings.GetInt(ctx, "payouts.monthly_day"))
	today := now.In(damascusZone)
	var total int64
	for _, d := range list {
		total += d.Amount
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"today":       today.Format("2006-01-02"),
		"weekly_day":  weekday,
		"monthly_day": monthDay,
		"weekly_due":  payDayOf(orders.PayoutWeekly, today, weekday, monthDay).Format("2006-01-02"),
		"monthly_due": payDayOf(orders.PayoutMonthly, today, weekday, monthDay).Format("2006-01-02"),
		"counts":      counts,
		"due":         list,
		"total":       total,
	})
}

// handleAdminCaptainPaid `POST /admin/captain-payouts/{id}/paid` — **«دفعت»**: طلبُ سحبٍ يُكتب ويُصرف بفعلٍ
// واحد بطريق `handleDecidePayout` نفسِه (حجزٌ ثمّ `SettleReservedTx` بنوع `payout`، والنقدُ يخرج من الدرج).
func (s *Server) handleAdminCaptainPaid(w http.ResponseWriter, r *http.Request) {
	driverID := chi.URLParam(r, "id")
	if !isUUID(driverID) {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	req, err := decode[struct {
		Amount int64  `json:"amount"`
		Method string `json:"method"`
		Note   string `json:"note"`
	}](r)
	if err != nil {
		s.respondErr(w, errValidation)
		return
	}
	method := "cash"
	switch req.Method {
	case "", "cash":
	case "transfer":
		method = "transfer"
	default:
		s.respondErr(w, errValidation)
		return
	}
	actor := userIDFrom(r)
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "دفعة مستحقات الكابتن"
	}
	note = clip(note, 300)
	s.WithIdempotentTx(w, r, func(ctx context.Context, q dbtx.Querier) (IdempotentBody, error) {
		var cycle string
		err := q.QueryRow(ctx, `
			SELECT u.payout_cycle FROM users u
			 WHERE u.id = $1 AND EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role_code = 'driver')`,
			driverID).Scan(&cycle)
		if errors.Is(err, pgx.ErrNoRows) {
			return IdempotentBody{}, httpx.ErrNotFound
		}
		if err != nil {
			return IdempotentBody{}, err
		}
		if _, e := q.Exec(ctx, `INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, driverID); e != nil {
			return IdempotentBody{}, e
		}
		var bal, res, locked int64
		if e := q.QueryRow(ctx, `SELECT balance, reserved, topup_locked FROM wallets WHERE user_id = $1 FOR UPDATE`,
			driverID).Scan(&bal, &res, &locked); e != nil {
			return IdempotentBody{}, e
		}
		amount := wallet.WithdrawableOf(bal, res, locked)
		if amount <= 0 {
			return IdempotentBody{}, errCyclePayoutNothing
		}
		// **والمبلغُ الذي رآه المدير هو المحفوظ** — شاشةٌ قديمةٌ بمبلغٍ آخرَ تُردّ.
		if req.Amount != 0 && req.Amount != amount {
			return IdempotentBody{}, errPayoutAmountChanged
		}
		var open bool
		if e := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payout_requests
			WHERE user_id = $1 AND status IN ('pending', 'processing'))`, driverID).Scan(&open); e != nil {
			return IdempotentBody{}, e
		}
		if open {
			return IdempotentBody{}, errPayoutPending
		}
		verdict, err := approval.Check(ctx, q, approval.Request{
			ProposedBy: driverID, Actor: actor, Capability: authz.PayoutsDecide, OwnFunds: true,
		})
		if err != nil {
			return IdempotentBody{}, err
		}
		var id string
		if e := q.QueryRow(ctx, `
			INSERT INTO payout_requests (user_id, amount, note, role, cycle_payout)
			VALUES ($1, $2, $3, 'driver', true) RETURNING id::text`, driverID, amount, note).Scan(&id); e != nil {
			if isUniqueViolation(e) {
				return IdempotentBody{}, errPayoutPending
			}
			return IdempotentBody{}, e
		}
		if e := s.wallet.ReserveTx(ctx, q, driverID, amount); e != nil {
			return IdempotentBody{}, e
		}
		if _, e := s.wallet.SettleReservedTx(ctx, q, driverID, amount, "payout", id, note, &actor); e != nil {
			return IdempotentBody{}, e
		}
		if method == "cash" {
			if e := officecash.Record(ctx, q, officecash.Entry{
				Direction: officecash.Out, Amount: amount, Source: officecash.SourcePayoutPaid,
				Ref: id, UserID: driverID, Actor: actor, Note: note,
			}); e != nil {
				return IdempotentBody{}, e
			}
		}
		if _, e := q.Exec(ctx, `
			UPDATE payout_requests SET status = 'paid', decision = $2, decided_by = $3, decided_at = now(), paid_via = $4
			 WHERE id = $1`, id, note, actor, method); e != nil {
			return IdempotentBody{}, e
		}
		details := map[string]any{"amount": amount, "user_id": driverID, "cycle": cycle, "method": method, "payout_id": id}
		for k, v := range verdict.AuditFields() {
			details[k] = v
		}
		if e := s.auditTx(ctx, q, r, "finance.cycle_payout", "payout", id, details); e != nil {
			return IdempotentBody{}, e
		}
		return IdempotentBody{
			Status:  http.StatusOK,
			Payload: map[string]any{"paid": true, "payout_id": id, "amount": amount},
			AfterCommit: func() {
				s.notify.Notify(r.Context(), notifications.Input{
					UserID: driverID, Kind: notifications.KindWallet, Title: notifTitles.payoutPaid,
					Body:   "انصرفت مستحقاتك: " + fmtMoneyAr(amount) + " — خُصم من رصيدك",
					Entity: "payout", EntityID: id, Href: "/portal/wallet",
					Apps: []string{notifications.AppDriver},
				})
				s.touch("wallet", "ops")
				s.touchUser(driverID, "wallet")
			},
		}, nil
	})
}

// handleAdminCaptainsAllDaily `POST /admin/captain-payouts/all-daily` {"confirm": true} — **«خلص»**.
// للأدمن (أو المالك) وحدَه، والتأكيدُ بالصفحة نفسِها يُرسل `confirm`.
func (s *Server) handleAdminCaptainsAllDaily(w http.ResponseWriter, r *http.Request) {
	roles, _ := r.Context().Value(ctxRoles).([]string)
	if !slices.Contains(roles, "admin") && !slices.Contains(roles, "owner_super_admin") {
		s.respondErr(w, errAllDailyAdminOnly)
		return
	}
	req, err := decode[struct {
		Confirm bool `json:"confirm"`
	}](r)
	if err != nil || !req.Confirm {
		s.respondErr(w, errAllDailyConfirm)
		return
	}
	ctx := r.Context()
	tx, err := s.pg.Begin(ctx)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	n, err := orders.SwitchAllDriversDailyTx(ctx, tx)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if err := s.auditTx(ctx, tx, r, "drivers.payout_cycle_all_daily", "user", "", map[string]any{"switched": n}); err != nil {
		s.respondErr(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		s.respondErr(w, err)
		return
	}
	s.touch("driver", "ops")
	httpx.JSON(w, http.StatusOK, map[string]any{"switched": n})
}
