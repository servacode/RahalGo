package orders

// ══════════════════════════════════════════════════════════════════════
// **قبضُ مستحقّات الكابتن: يومي · أسبوعي · شهري** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — هجرة ٠٥٨٠
// ══════════════════════════════════════════════════════════════════════
//
// الكابتنُ يختار من تطبيقه ويغيّر بأيّ وقت، **والتغييرُ يمشي من طلبه الجاي**: الدورةُ تنلقط على
// الطلب لحظةَ إسناده (`orders.payout_cycle`، مُطلِقُ القاعدة) متل `money_model`.
//
//	يومي     ⇐ أجرتُه بتضلّ بجيبه من نقد الزبون — صندوقُه بيطالبه بحصّة المنصّة بس
//	أسبوعي   ⇐ متل اليوم: بيسلّم كلّ النقد وأجرتُه بمحفظته، والإدارةُ بتدفعله يوم الدفع
//	شهري     ⇐ متل الأسبوعي، والدفعُ أوّلَ الشهر
//
// # والتصميمُ: «انقيّدت ثمّ انصرفت كاش» — لا «ما انقيّدت»
//
// **الأجرُ بينقيّد متل اليوم بالضبط** (`payDriver`/`payCustomDriver`: `driver_earning` ثمّ اقتطاعُ دينه)،
// **وبعدها سطران بنفس المرجع وبنفس المقدار** `K`:
//
//	محفظتُه   `driver_fee_cash`  −K   «أجرتك قبضتها كاش من الزبون»
//	صندوقُه   `driver_fee_kept`  −K   «خليتها معك — ما بتسلّمها»
//
// فمحفظتُه ما بتتغيّر بالطلب، وصندوقُه بيطالبه بـ`النقد − ما دفعه للمتجر − K` = حصّةُ المنصّة.
// **والخزينةُ ما بتتغيّر حسبتُها** (النوعان برّا «الأطراف» وبرّا «المقبوض» — `creditTreasury`)،
// **ومعادلةُ الطلب** (FI-06.a · FI-17.e) **بتنقص من الطرفين بنفس K** فبتضلّ متوازنة. وFI-18 بيحرسهم.
//
// # و`K` كم؟
//
//	K = min( صافي أجره من هالطلب بعد اقتطاع دينه − ما انصرف قبل ,
//	         ما بيتسحب من محفظته هلّق ,  نقدُ هالطلب بصندوقه ,  صندوقُه كلّه )
//
//   - **الدينُ القديم** (`offsetDriverDebt`) بياكل من الأجر قبل ما ينصرف ⇒ **بينضاف لّلي بيسلّمه** لحتّى
//     يخلص، والالتزامُ بيتسوّى بلحظة التسليم بنفس القيد (فـ`obligations` وFI-13.e متل ما هنّن).
//   - **السلفة** (محفظة سالبة): الأجرُ بيسدّها أوّلاً بالمُطلِق، فـ«ما بيتسحب» صفر ⇒ ما بينصرف شي
//     وبيسلّم كلّ النقد لحتّى تنسدّ.
//   - **زبونٌ دفع من محفظته** (ما في نقد بالصندوق): ما في شي يخلّيه معه ⇒ الأجرُ بيضلّ بمحفظته.
//
// **ونداءٌ تاني ما بيكتب شي** — بالفرق متل الخزينة.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// دوراتُ القبض.
const (
	PayoutDaily   = "daily"
	PayoutWeekly  = "weekly"
	PayoutMonthly = "monthly"
)

// ErrPayoutCycle **دورةٌ غيرُ معروفة.**
var ErrPayoutCycle = httpx.NewError(http.StatusBadRequest, "payout_cycle_invalid", "errors.validation")

// ValidPayoutCycle **أهي من الثلاث؟**
func ValidPayoutCycle(c string) bool {
	return c == PayoutDaily || c == PayoutWeekly || c == PayoutMonthly
}

// keptNote نصُّ السطرين.
const (
	keptWalletNote = "أجرتك قبضتها كاش من الزبون — قبض يومي"
	keptBoxNote    = "أجرتك خليتها معك — قبض يومي"
	unkeptNote     = "رجوع أجرة القبض اليومي — طلبٌ أُلغي بعد تسجيل تسليمه خطأً"
)

// applyDailyKeepTx **يصرف أجرَ الكابتن اليوميّ من نقد الطلب** — بعد كلّ التسوية، داخل معاملتها.
// طلبٌ دورتُه غيرُ يوميّة، أو بلا كابتن، لا يمسّه.
func (s *Service) applyDailyKeepTx(ctx context.Context, q wallet.Querier, orderID string,
	driverID *string, actorID string, out *settled) error {
	if driverID == nil || *driverID == "" {
		return nil
	}
	var cycle *string
	if err := q.QueryRow(ctx, `SELECT payout_cycle FROM orders WHERE id = $1`, orderID).Scan(&cycle); err != nil {
		return err
	}
	if cycle == nil || *cycle != PayoutDaily {
		return nil
	}
	d := *driverID
	var earned, kept, orderCash, held int64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE((SELECT sum(amount) FROM wallet_transactions
		                  WHERE ref = $1 AND user_id = $2::uuid AND kind = 'driver_earning'), 0)::bigint,
		       COALESCE((SELECT -sum(amount) FROM wallet_transactions
		                  WHERE ref = $1 AND user_id = $2::uuid AND kind = 'driver_fee_cash'), 0)::bigint,
		       COALESCE((SELECT sum(amount) FROM driver_cash_entries
		                  WHERE ref = $1 AND driver_id = $2::uuid), 0)::bigint,
		       COALESCE((SELECT held FROM driver_cash_boxes WHERE driver_id = $2::uuid), 0)::bigint`,
		orderID, d).Scan(&earned, &kept, &orderCash, &held); err != nil {
		return err
	}
	want := earned - kept
	if want <= 0 {
		return nil
	}
	layers, err := s.wallet.LayersTx(ctx, q, d)
	if err != nil {
		return err
	}
	k := min(want, layers.Withdrawable, orderCash, held)
	if k <= 0 {
		return nil
	}
	actor := actorRef(actorID)
	if _, err := s.wallet.ApplyTx(ctx, q, d, -k, "driver_fee_cash", orderID, keptWalletNote, actor); err != nil {
		return err
	}
	if _, err := s.cashbox.KeepDriverFeeTx(ctx, q, d, -k, orderID, keptBoxNote, actor); err != nil {
		return err
	}
	// **وإشعارُ «نزل بمحفظتك» بيقول الصافي** — اللي انصرف كاش ما نزل.
	if out != nil {
		for i := range out.credits {
			if out.credits[i].userID == d && out.credits[i].amount > 0 {
				take := min(out.credits[i].amount, k)
				out.credits[i].amount -= take
				k -= take
			}
			if k == 0 {
				break
			}
		}
		rest := out.credits[:0]
		for _, c := range out.credits {
			if c.amount != 0 {
				rest = append(rest, c)
			}
		}
		out.credits = rest
	}
	return nil
}

// unwindDailyKeepTx **تصحيحُ تسليمٍ خاطئ: الأجرُ اليوميُّ يرجع** (`undeliver.go`) — قبل عكس التحصيل
// والأجر: سطرٌ موجبٌ بالمحفظة وسطرٌ موجبٌ بالصندوق بقدر ما انصرف لكلّ كابتن. **فبعدها الطلبُ متل
// طلبٍ أسبوعيّ**، وباقي التصحيح بيمشي متل ما هو.
func (s *Service) unwindDailyKeepTx(ctx context.Context, q wallet.Querier, orderID, actorID string) (int64, error) {
	rows, err := q.Query(ctx, `
		SELECT user_id::text, -sum(amount)::bigint FROM wallet_transactions
		 WHERE ref = $1 AND kind = 'driver_fee_cash' GROUP BY user_id ORDER BY user_id`, orderID)
	if err != nil {
		return 0, err
	}
	type back struct {
		driver string
		amount int64
	}
	var list []back
	for rows.Next() {
		var b back
		if err := rows.Scan(&b.driver, &b.amount); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var total int64
	actor := actorRef(actorID)
	for _, b := range list {
		if b.amount <= 0 {
			continue
		}
		if _, err := s.wallet.ApplyTx(ctx, q, b.driver, b.amount, "driver_fee_cash", orderID, unkeptNote, actor); err != nil {
			return 0, err
		}
		if _, err := s.cashbox.KeepDriverFeeTx(ctx, q, b.driver, b.amount, orderID, unkeptNote, actor); err != nil {
			return 0, err
		}
		total += b.amount
	}
	return total, nil
}

// ── اختيارُ الكابتن ─────────────────────────────────────────────────────

// PayoutCycleOf **دورةُ الكابتن الحاليّة** — وتاريخُ آخر تغيير.
func (s *Service) PayoutCycleOf(ctx context.Context, driverID string) (string, error) {
	var c string
	err := s.db.QueryRow(ctx, `SELECT payout_cycle FROM users WHERE id = $1`, driverID).Scan(&c)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.ErrNotFound
	}
	return c, err
}

// SetPayoutCycleTx **الكابتنُ يختار** — والطلبُ المسنَدُ له هلّق بيضلّ على لقطته.
// يردّ الدورةَ القديمة (فراغٌ إن ما تغيّر شي).
func SetPayoutCycleTx(ctx context.Context, q dbtx.Querier, driverID, cycle string) (string, error) {
	if !ValidPayoutCycle(cycle) {
		return "", ErrPayoutCycle
	}
	var old string
	err := q.QueryRow(ctx, `SELECT payout_cycle FROM users WHERE id = $1 FOR UPDATE`, driverID).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if old == cycle {
		return "", nil
	}
	if _, err := q.Exec(ctx, `UPDATE users SET payout_cycle = $2, payout_cycle_at = now() WHERE id = $1`,
		driverID, cycle); err != nil {
		return "", err
	}
	return old, nil
}

// SwitchAllDriversDailyTx **«خلص» من اللوحة** — كلُّ الكباتن يومي، وكلّ واحد بيقدر يرجع يختار بعدها.
// يردّ عددَ من تغيّرت دورتُه.
func SwitchAllDriversDailyTx(ctx context.Context, q dbtx.Querier) (int64, error) {
	tag, err := q.Exec(ctx, `
		UPDATE users u SET payout_cycle = 'daily', payout_cycle_at = now()
		 WHERE u.payout_cycle <> 'daily'
		   AND EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role_code = 'driver')`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ── ما يراه الكابتن بالمشوار ─────────────────────────────────────────────

// Handover **ما بيسلّمه الكابتن عن هالطلب ولمين بيروح كلّ قسم** (قرارُ المالك ٢٠٢٦-١٢-٠٧، البند ٧) —
// عمولةُ المتجر ظاهرة بالعاديّ والمشتريات والواتساب.
type Handover struct {
	// Cycle دورةُ الطلب (لقطته) — وفراغُها أسبوعي.
	Cycle string `json:"cycle"`
	// StoreCommission **عمولةُ المتجر** اللي بتطلع من حقّ المتجر وبيسلّمها للمكتب.
	StoreCommission int64 `json:"store_commission"`
	// DeliveryFee أجرةُ التوصيل قبل أيّ إعفاء · DriverFee حصّتُه منها · PlatformFeeShare حصّةُ المنصّة.
	DeliveryFee      int64 `json:"delivery_fee"`
	DriverFee        int64 `json:"driver_fee"`
	PlatformFeeShare int64 `json:"platform_fee_share"`
	// KeepsFee **يومي: أجرتُه بتضلّ بجيبه** — وإلّا بتنزل بمحفظته.
	KeepsFee bool `json:"keeps_fee"`
}

// Handovers **لكلّ طلبٍ ما بيسلّمه** — بحسبة الدفع للمتاجر نفسِها (`payMerchantsFor`)، وبعد الاستلام
// من العمود المقيَّد.
func (s *Service) Handovers(ctx context.Context, q dbtx.Querier, orderIDs []string) (map[string]Handover, error) {
	out := map[string]Handover{}
	for _, id := range orderIDs {
		var h Handover
		var cycle *string
		var status, kind string
		var commission, waived int64
		if err := q.QueryRow(ctx, `
			SELECT payout_cycle, status, kind, platform_commission, delivery_fee + promo_delivery_waived,
			       driver_fee, commission_waived
			  FROM orders WHERE id = $1`, id).
			Scan(&cycle, &status, &kind, &commission, &h.DeliveryFee, &h.DriverFee, &waived); err != nil {
			return nil, err
		}
		h.Cycle = PayoutWeekly
		if cycle != nil {
			h.Cycle = *cycle
		}
		h.KeepsFee = h.Cycle == PayoutDaily
		if h.DriverFee > h.DeliveryFee {
			h.PlatformFeeShare = 0
		} else {
			h.PlatformFeeShare = h.DeliveryFee - h.DriverFee
		}
		h.StoreCommission = commission
		if h.StoreCommission == 0 && !terminal(status) {
			list, err := s.payMerchantsFor(ctx, q, id)
			if err != nil {
				return nil, err
			}
			for _, p := range list {
				if p.Currency == "" || p.Currency == "SYP" {
					h.StoreCommission += p.Cut
				}
			}
			// **والطلبُ العاديُّ قبل التسليم**: العمولةُ بتنحسب بالتسليم — فتُقدَّر من لقطة الطلب نفسِها.
			if h.StoreCommission == 0 && kind == KindStandard {
				_, total, err := s.merchantShares(ctx, q, id)
				switch {
				case err == nil:
					h.StoreCommission = total
				case !errors.Is(err, ErrNoSnapshot):
					return nil, err
				}
			}
		}
		out[id] = h
	}
	return out, nil
}

// PayoutCycleLabel **اسمُ الدورة بالعربي** — للسجلّ والإشعار.
func PayoutCycleLabel(c string) string {
	switch c {
	case PayoutDaily:
		return "يومي"
	case PayoutMonthly:
		return "شهري"
	case PayoutWeekly:
		return "أسبوعي"
	}
	return fmt.Sprint(c)
}
