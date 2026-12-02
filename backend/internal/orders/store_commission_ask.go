package orders

// ══════════════════════════════════════════════════════════════════════
// **سؤالُ العمولة عند الاستلام** — قرارُ المالك ٢٠٢٦-١٢-٠٢
// ══════════════════════════════════════════════════════════════════════
//
// الكابتنُ يُسأل لحظةَ «استلمت»/«اشتريت» في **المشتريات** و**طلبِ الواتساب من النموذج ٢**:
//
//	متجرٌ تابع   «نقّصت X؟»  نعم   ⇐ كما كان: الثمنُ ناقصَ العمولة، وصندوقُه يقبضها
//	                         أقلّ  ⇐ ما أخذه يقبضه الصندوق، **والفرقُ دينٌ على المتجر**
//	                         رفض   ⇐ العمولةُ كلُّها دينٌ على المتجر، والكابتنُ لا يحملها
//	                         نسيت  ⇐ الكابتنُ يحملها كما كان، **وسجلُّ المتجر يقول ما دفعها** (لا دين)
//	محلٌّ غيرُ تابع «أخدت عمولة؟» نعم بمبلغ ⇐ للمنصّة: صندوقُه يقبضها فوق حسابه
//
// **والجوابُ يُحفظ عند الاستلام، والمالُ يُقيَّد عند التسليم في التسوية نفسِها** (`customStoreCutOf` و
// `whatsAppCutFor`) — بالثمن والنسبة النهائيّين. **والخزينةُ تقرأ الوقائع** فلا قيدَ ربحٍ يُخترع: ما لم
// يُقبض لا يُحسب، وما قُبض لاحقاً من دين المتجر يُحسب في طلبه.
//
// **ودينُ المتجر يُقتطع من دفعته** في هذين النوعين كالطلب العاديّ: يُعرض في `pay_merchants.debt_cut`،
// ويُلقط عند الاستلام، ويُسدّ عند التسليم بما قبضه الصندوقُ زيادة. **والدفعُ بالدولار لا يُقتطع منه.**
//
// **والنسخةُ القديمة لا تُسأل** (`not_asked`) — سلوكُها كما كان. **والنموذج ١ في الواتساب لا سؤالَ فيه**:
// العمولةُ تُخصم من محفظة المتجر أصلاً.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/obligations"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// أجوبةُ الكابتن.
const (
	StoreCommFull     = "full"
	StoreCommPartial  = "partial"
	StoreCommRefused  = "refused"
	StoreCommForgot   = "forgot"
	StoreCommOtherYes = "other_yes"
	StoreCommOtherNo  = "other_no"
	StoreCommNotAsked = "not_asked"
)

var (
	// ErrStoreCommissionRequired النسخةُ تعرف السؤالَ ولم تجب.
	ErrStoreCommissionRequired = httpx.NewError(http.StatusUnprocessableEntity,
		"store_commission_required", "errors.store_commission_required")
	// ErrStoreCommissionInvalid جوابٌ لا يخصّ هذا الطلب أو مبلغٌ غيرُ معقول.
	ErrStoreCommissionInvalid = httpx.NewError(http.StatusUnprocessableEntity,
		"store_commission_invalid", "errors.store_commission_invalid")
	// ErrStoreCommissionNotFixable لا جوابَ على هذا الطلب يُصحَّح، أو حالُه لا تسمح.
	ErrStoreCommissionNotFixable = httpx.NewError(http.StatusConflict,
		"store_commission_not_fixable", "errors.store_commission_not_fixable")
	// ErrStoreCommissionDebtPaid المتجرُ سدّ من دين هذا الطلب — لا يُصحَّح.
	ErrStoreCommissionDebtPaid = httpx.NewError(http.StatusConflict,
		"store_commission_debt_paid", "errors.store_commission_debt_paid")
	// ErrStoreCommissionReason السببُ إلزاميّ.
	ErrStoreCommissionReason = httpx.NewError(http.StatusBadRequest,
		"store_commission_reason", "errors.store_commission_reason")
)

// CommissionAsk **ما يُسأل عنه الكابتنُ قبل «استلمت»** — وغيابُه لا سؤال.
type CommissionAsk struct {
	// Kind `partner` متجرٌ تابع · `other` محلٌّ غيرُ تابع.
	Kind       string `json:"kind"`
	MerchantID string `json:"-"`
	Merchant   string `json:"merchant_name"`
	// Amount **ما يجب أن ينقص من حقّ المتجر** — العمولةُ وما معها من دينه، بعملة `Currency`.
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	// Max أعلى ما يُكتب — ثمنُ البضاعة.
	Max int64 `json:"max"`

	cut, debt int64
}

// CommissionAnswer **جوابُ الكابتن** كما يصل.
type CommissionAnswer struct {
	Answer string `json:"answer"`
	Amount int64  `json:"amount"`
}

// StoreCommission **جوابُ الطلب وما قُيّد عنه** — للمكتب.
type StoreCommission struct {
	Answer      string     `json:"answer"`
	MerchantID  string     `json:"merchant_id"`
	Currency    string     `json:"currency"`
	Cut         int64      `json:"cut"`
	DebtCut     int64      `json:"debt_cut"`
	Received    int64      `json:"received"`
	Full        *int64     `json:"booked_full"`
	Realized    *int64     `json:"booked_realized"`
	DebtTaken   int64      `json:"debt_taken"`
	Corrections int        `json:"corrections"`
	Reason      string     `json:"correction_reason"`
	AnsweredAt  *time.Time `json:"answered_at"`

	driverID string
}

// storeCommissionOf جوابُ الطلب — و`nil` بلا جواب.
func storeCommissionOf(ctx context.Context, q dbtx.Querier, orderID string) (*StoreCommission, error) {
	var sc StoreCommission
	err := q.QueryRow(ctx, `
		SELECT answer, COALESCE(merchant_id::text, ''), currency, cut, debt_cut, received, booked_full,
		       booked_realized, debt_taken, corrections, COALESCE(correction_reason, ''), answered_at,
		       COALESCE(driver_id::text, '')
		  FROM order_store_commissions WHERE order_id = $1`, orderID).
		Scan(&sc.Answer, &sc.MerchantID, &sc.Currency, &sc.Cut, &sc.DebtCut, &sc.Received, &sc.Full,
			&sc.Realized, &sc.DebtTaken, &sc.Corrections, &sc.Reason, &sc.AnsweredAt, &sc.driverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sc, nil
}

// StoreCommissionOf جوابُ الطلب — لكرت اللوحة.
func (s *Service) StoreCommissionOf(ctx context.Context, orderID string) (*StoreCommission, error) {
	return storeCommissionOf(ctx, s.db, orderID)
}

// realizedOf **كم تحقّق من العمولة `full`** (بالليرة) بهذا الجواب — والباقي لم يدفعه المتجر.
func (sc *StoreCommission) realizedOf(full int64, merchantID string) int64 {
	if sc == nil || merchantID == "" || !strings.EqualFold(sc.MerchantID, merchantID) {
		return full
	}
	switch sc.Answer {
	case StoreCommRefused:
		return 0
	case StoreCommPartial:
		if sc.Cut <= 0 {
			return full
		}
		got := min(sc.Received, sc.Cut)
		return min(full, int64(math.Round(float64(full)*float64(got)/float64(sc.Cut))))
	}
	return full
}

// otherReceived **ما أخذه الكابتنُ من محلٍّ غيرِ تابع** (بالليرة) — للمنصّة.
func (sc *StoreCommission) otherReceived(goods int64) int64 {
	if sc == nil || sc.Answer != StoreCommOtherYes {
		return 0
	}
	return min(sc.Received, max(goods, 0))
}

// debtToTake **كم اقتُطع من حقّ المتجر عن دينه القديم** بهذا الجواب.
func (sc *StoreCommission) debtToTake(merchantID string) int64 {
	if sc == nil || sc.Currency == CurrencyUSD || merchantID == "" || !strings.EqualFold(sc.MerchantID, merchantID) {
		return 0
	}
	switch sc.Answer {
	case StoreCommFull, StoreCommNotAsked:
		return sc.DebtCut
	case StoreCommPartial:
		return min(max(sc.Received-sc.Cut, 0), sc.DebtCut)
	}
	return 0
}

// storeDebtCut **كم يُقتطع من دفعة المتجر عن دينه** — الملقوطُ بعد الاستلام، وتقديرُ اليوم قبله.
func storeDebtCut(ctx context.Context, q dbtx.Querier, orderID, merchantID string, pay int64) (int64, error) {
	sc, err := storeCommissionOf(ctx, q, orderID)
	if err != nil {
		return 0, err
	}
	if sc != nil {
		return min(sc.debtToTake(merchantID), max(pay, 0)), nil
	}
	// **وما استُلم قبل هذه الميزة لا يُقتطع منه** — دفعه الكابتنُ بالرقم القديم. **والخطوةُ نفسُها** (حالُه
	// صار `picked_up` في معاملة «استلمت») **تُحسب قبلَه** — يُعرف من حدثِ استلامٍ سابق.
	var before bool
	if err := q.QueryRow(ctx, `
		SELECT o.status IN ('pending', 'accepted', 'preparing', 'dispatching', 'assigned', 'at_pickup')
		    OR (o.status = 'picked_up' AND o.updated_at >= now())
		  FROM orders o WHERE o.id = $1`, orderID).Scan(&before); err != nil || !before {
		return 0, err
	}
	debt, err := obligations.Balance(ctx, q, obligations.PartyMerchant, merchantID)
	if err != nil {
		return 0, err
	}
	return min(max(debt, 0), max(pay, 0)), nil
}

// takeStoreDebt **يسدّ دينَ المتجر بما اقتُطع من دفعته** — عند التسليم، ويُرجع ما سُدّ فعلاً.
func takeStoreDebt(ctx context.Context, q wallet.Querier, orderID, merchantID string,
	sc *StoreCommission, limit int64, actorID string) (int64, error) {
	want := min(sc.debtToTake(merchantID), max(limit, 0))
	if want <= 0 || sc.DebtTaken > 0 {
		return 0, nil
	}
	took, err := obligations.Settle(ctx, q, obligations.PartyMerchant, merchantID, want, orderID, 0, actorPtr(actorID))
	if err != nil || took == 0 {
		return 0, err
	}
	_, err = q.Exec(ctx, `UPDATE order_store_commissions SET debt_taken = $2 WHERE order_id = $1`, orderID, took)
	return took, err
}

func actorPtr(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// bookStoreCommission **يختم ما قُيّد ويكتب الدينَ على المتجر** — عند التسليم، مرّةً واحدة.
func bookStoreCommission(ctx context.Context, q wallet.Querier, orderID, merchantID string,
	full, realized int64, actorID string) error {
	tag, err := q.Exec(ctx, `
		UPDATE order_store_commissions SET booked_full = $2, booked_realized = $3
		 WHERE order_id = $1 AND booked_full IS NULL`, orderID, full, realized)
	if err != nil || tag.RowsAffected() == 0 || merchantID == "" {
		return err
	}
	return createStoreCommissionDebt(ctx, q, orderID, merchantID, full-realized, "", actorID)
}

func createStoreCommissionDebt(ctx context.Context, q wallet.Querier, orderID, merchantID string,
	amount int64, source, actorID string) error {
	if amount <= 0 {
		return nil
	}
	_, err := obligations.CreateRef(ctx, q, obligations.PartyMerchant, merchantID, amount,
		obligations.CauseStoreCommission, orderID, source, actorPtr(actorID))
	return err
}

// voidStoreCommissionDebt **يُسقط باقيَ دين عمولة هذا الطلب** — استرجاعٌ أو تصحيح.
func voidStoreCommissionDebt(ctx context.Context, q wallet.Querier, orderID, actorID string) error {
	var merchantID string
	err := q.QueryRow(ctx, `
		SELECT party_id::text FROM financial_obligations
		 WHERE order_id = $1 AND cause = $2 AND party_kind = $3 AND closed_at IS NULL LIMIT 1`,
		orderID, obligations.CauseStoreCommission, obligations.PartyMerchant).Scan(&merchantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return obligations.VoidForOrder(ctx, q, obligations.PartyMerchant, merchantID, orderID,
		obligations.CauseStoreCommission, actorPtr(actorID))
}

// ── السؤال ──────────────────────────────────────────────────────────────

// CommissionAsks **ما يُسأل عنه الكابتنُ في كلّ طلبٍ من القائمة** — والمنادي يمرّر ما لم يُستلم بعد.
func (s *Service) CommissionAsks(ctx context.Context, q dbtx.Querier, orderIDs []string) (map[string]*CommissionAsk, error) {
	out := map[string]*CommissionAsk{}
	for _, id := range orderIDs {
		ask, err := s.commissionAskFor(ctx, q, id)
		if err != nil {
			return nil, err
		}
		if ask != nil {
			out[id] = ask
		}
	}
	return out, nil
}

// commissionAskFor **أفي هذا الطلب سؤال؟** — بحسبة الدفع نفسِها، ولا تنظر في الحال.
func (s *Service) commissionAskFor(ctx context.Context, q dbtx.Querier, orderID string) (*CommissionAsk, error) {
	var kind, mode, origin, store, currency string
	var model int16
	var partner, pickup, amanah, documented bool
	var limit int64
	var collect *int64
	err := q.QueryRow(ctx, `
		SELECT kind, COALESCE(custom_mode, ''), origin, money_model, partner_merchant_id IS NOT NULL,
		       pickup_merchant_id IS NOT NULL, wa_amanah,
		       (custom_goods_amount IS NOT NULL OR custom_goods_usd IS NOT NULL) AND NOT custom_goods_pending,
		       COALESCE(custom_goods_amount, 0) + goods_usd_syp, collect_amount, COALESCE(amount_currency, ''),
		       COALESCE(pickup_name, '')
		  FROM orders WHERE id = $1`, orderID).
		Scan(&kind, &mode, &origin, &model, &partner, &pickup, &amanah, &documented,
			&limit, &collect, &currency, &store)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	switch {
	case kind == KindCustom && mode == CustomModePurchase:
		if !documented {
			return nil, nil
		}
	case origin == OriginWhatsApp && model == MoneyModelGoodsOutside:
		if collect == nil || *collect <= 0 || (amanah && !pickup) {
			return nil, nil
		}
		partner, limit = pickup, *collect
		// **وثمنٌ بالدولار من محلٍّ غيرِ تابع لا سقفَ له بالليرة** — لا سؤال.
		if currency == CurrencyUSD {
			limit = 0
		}
	default:
		return nil, nil
	}
	if !partner {
		// **وغيرُ التابع يُكتب بالليرة** — وسقفُه الثمن.
		if limit <= 0 {
			return nil, nil
		}
		return &CommissionAsk{Kind: "other", Merchant: store, Currency: "SYP", Max: limit}, nil
	}
	list, err := s.payMerchantsFor(ctx, q, orderID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	p := list[0]
	// **والمتجرُ بلا عمولةٍ لا سؤالَ عنه** (عمولةُ صفر).
	if p.Cut <= 0 {
		return nil, nil
	}
	cur := p.Currency
	if cur == "" {
		cur = "SYP"
	}
	total := p.Cut + p.DebtCut
	return &CommissionAsk{Kind: "partner", MerchantID: p.MerchantID, Merchant: p.MerchantName,
		Amount: total, Currency: cur, Max: total, cut: p.Cut, debt: p.DebtCut}, nil
}

// RecordStoreCommissionTx **يحفظ جوابَ الكابتن لحظةَ «استلمت»** — في معاملة الانتقال نفسِها.
//
// `required` النسخةُ تعرف السؤال. **وإعادةُ النداء لا تبدّل جواباً قائماً.**
func (s *Service) RecordStoreCommissionTx(ctx context.Context, q dbtx.Querier, orderID, driverID string,
	ans *CommissionAnswer, required bool) error {
	var done bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_store_commissions WHERE order_id = $1)`,
		orderID).Scan(&done); err != nil || done {
		return err
	}
	ask, err := s.on(q).commissionAskFor(ctx, q, orderID)
	if err != nil || ask == nil {
		return err
	}
	answer, received := StoreCommNotAsked, int64(0)
	switch {
	case ans != nil:
		if answer, received, err = ask.resolve(*ans); err != nil {
			return err
		}
	case required:
		return ErrStoreCommissionRequired
	case ask.Kind != "partner":
		return nil
	}
	var merchant any
	if ask.MerchantID != "" {
		merchant = ask.MerchantID
	}
	_, err = q.Exec(ctx, `
		INSERT INTO order_store_commissions (order_id, merchant_id, driver_id, answer, currency, cut, debt_cut, received)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (order_id) DO NOTHING`,
		orderID, merchant, driverID, answer, ask.Currency, ask.cut, ask.debt, received)
	return err
}

// resolve **يطابق الجوابَ بالسؤال.**
func (a *CommissionAsk) resolve(ans CommissionAnswer) (answer string, received int64, err error) {
	if a.Kind == "other" {
		switch {
		case ans.Answer == StoreCommOtherNo:
			return StoreCommOtherNo, 0, nil
		case ans.Answer == StoreCommOtherYes && ans.Amount > 0 && ans.Amount <= a.Max:
			return StoreCommOtherYes, ans.Amount, nil
		}
		return "", 0, ErrStoreCommissionInvalid
	}
	switch ans.Answer {
	case StoreCommFull:
		return StoreCommFull, a.Amount, nil
	case StoreCommRefused, StoreCommForgot:
		return ans.Answer, 0, nil
	case StoreCommPartial:
		if ans.Amount == a.Amount {
			return StoreCommFull, a.Amount, nil
		}
		if ans.Amount > 0 && ans.Amount < a.Amount {
			return StoreCommPartial, ans.Amount, nil
		}
	}
	return "", 0, ErrStoreCommissionInvalid
}

// ── تصحيحُ المكتب ───────────────────────────────────────────────────────

// CommissionFix ما وقع في التصحيح — للردّ والتدقيق.
type CommissionFix struct {
	OrderID  string `json:"order_id"`
	Number   int64  `json:"number"`
	From     string `json:"from"`
	To       string `json:"to"`
	BoxDelta int64  `json:"box_delta"`
	StoreDue int64  `json:"store_debt"`
	DriverID string `json:"-"`
}

// FixStoreCommissionTx **المكتبُ يصحّح جوابَ الكابتن** — قبل التسليم يُبدَّل الجوابُ وحدَه، وبعده يُقيَّد
// الفرقُ بقيودٍ جديدة: سطرُ صندوقٍ (`store_commission_fix`) ودينُ المتجر يُسقَط ويُكتب من جديد.
//
// **ونصيبُ المندوب لا يُعاد حسابُه** — بقي بما قُيّد عند التسليم. **ودينٌ سُدّ منه شيءٌ لا يُصحَّح.**
func (s *Service) FixStoreCommissionTx(ctx context.Context, q wallet.Querier, orderID string,
	ans CommissionAnswer, reason, actorID string) (CommissionFix, error) {
	res := CommissionFix{OrderID: orderID}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return res, ErrStoreCommissionReason
	}
	var status string
	var commission, goods int64
	err := q.QueryRow(ctx, `
		SELECT number, status, platform_commission,
		       CASE WHEN kind = 'custom' THEN COALESCE(custom_goods_amount, 0) + goods_usd_syp
		            ELSE COALESCE(collect_amount, 0) END
		  FROM orders WHERE id = $1 FOR UPDATE`, orderID).
		Scan(&res.Number, &status, &commission, &goods)
	if errors.Is(err, pgx.ErrNoRows) {
		return res, httpx.ErrNotFound
	}
	if err != nil {
		return res, err
	}
	sc, err := storeCommissionOf(ctx, q, orderID)
	if err != nil {
		return res, err
	}
	if sc == nil || sc.driverID == "" {
		return res, ErrStoreCommissionNotFixable
	}
	res.From, res.DriverID = sc.Answer, sc.driverID

	ask := CommissionAsk{Kind: "other", Currency: sc.Currency, Max: goods, cut: sc.Cut, debt: sc.DebtCut}
	if sc.MerchantID != "" {
		ask.Kind, ask.Amount = "partner", sc.Cut+sc.DebtCut
	}
	answer, received, err := ask.resolve(ans)
	if err != nil {
		return res, err
	}
	res.To = answer
	next := *sc
	next.Answer, next.Received = answer, received

	switch status {
	case StPickedUp, StOnTheWay, StAtDropoff:
		// لا مالَ قُيّد بعد — التسليمُ يقرأ الجوابَ الجديد.
	case StDelivered:
		if sc.Full == nil || sc.Realized == nil {
			return res, ErrStoreCommissionNotFixable
		}
		// **وما سُدّ من دين المتجر القديم يبقى كما قُيّد** — التصحيحُ للعمولة وحدَها.
		realized := next.realizedOf(*sc.Full, sc.MerchantID)
		if sc.MerchantID == "" {
			realized = next.otherReceived(goods)
		}
		if res.BoxDelta = realized - *sc.Realized; res.BoxDelta != 0 {
			if _, err := s.cashbox.FixStoreCommissionTx(ctx, q, sc.driverID, res.BoxDelta, orderID, reason, actorID); err != nil {
				return res, err
			}
		}
		if sc.MerchantID != "" && res.BoxDelta != 0 {
			var settled int64
			if err := q.QueryRow(ctx, `
				SELECT COALESCE(sum(st.amount), 0)::bigint FROM obligation_settlements st
				  JOIN financial_obligations f ON f.id = st.obligation_id
				 WHERE f.order_id = $1 AND f.cause = $2 AND st.method <> $3`,
				orderID, obligations.CauseStoreCommission, obligations.MethodVoided).Scan(&settled); err != nil {
				return res, err
			}
			if settled > 0 {
				return res, ErrStoreCommissionDebtPaid
			}
			if err := voidStoreCommissionDebt(ctx, q, orderID, actorID); err != nil {
				return res, err
			}
			res.StoreDue = *sc.Full - realized
			if err := createStoreCommissionDebt(ctx, q, orderID, sc.MerchantID, res.StoreDue,
				fmt.Sprintf("%s:%d", orderID, sc.Corrections+1), actorID); err != nil {
				return res, err
			}
		}
		if _, err := q.Exec(ctx, `UPDATE orders SET platform_commission = $2, updated_at = now() WHERE id = $1`,
			orderID, commission+res.BoxDelta); err != nil {
			return res, err
		}
		if _, err := q.Exec(ctx, `
			UPDATE order_store_commissions SET booked_realized = $2,
			       booked_full = CASE WHEN merchant_id IS NULL THEN $2 ELSE booked_full END,
			       box_fix = box_fix + $3 WHERE order_id = $1`, orderID, realized, res.BoxDelta); err != nil {
			return res, err
		}
	default:
		return res, ErrStoreCommissionNotFixable
	}
	if _, err := q.Exec(ctx, `
		UPDATE order_store_commissions SET answer = $2, received = $3, corrections = corrections + 1,
		       corrected_by = NULLIF($4, '')::uuid, corrected_at = now(), correction_reason = $5
		 WHERE order_id = $1`, orderID, answer, received, actorID, reason); err != nil {
		return res, err
	}
	if status == StDelivered {
		return res, s.creditTreasury(ctx, q, orderID, actorID)
	}
	return res, nil
}

// UnpaidStoreCommission **سطرٌ في «عمولات ما دفعها المتجر».**
type UnpaidStoreCommission struct {
	OrderID string    `json:"order_id"`
	Number  int64     `json:"number"`
	At      time.Time `json:"at"`
	Answer  string    `json:"answer"`
	// Amount ما لم يدفعه · Debt ما كُتب ديناً منه · Open الباقي اليوم. **و«نسيت» دينُها صفر**: حملها الكابتن.
	Amount int64  `json:"amount"`
	Debt   int64  `json:"debt"`
	Open   int64  `json:"open"`
	Driver string `json:"driver"`
}

// UnpaidStoreCommissions **العمولاتُ التي لم يدفعها المتجر** — الأحدثُ أوّلاً، والمسلَّمُ وحدَه.
func (s *Service) UnpaidStoreCommissions(ctx context.Context, merchantID string) ([]UnpaidStoreCommission, error) {
	rows, err := s.db.Query(ctx, `
		SELECT o.id::text, o.number, sc.answered_at, sc.answer,
		       CASE WHEN sc.answer = 'forgot' THEN COALESCE(sc.booked_full, 0)
		            ELSE COALESCE(sc.booked_full - sc.booked_realized, 0) END,
		       COALESCE(f.amount, 0)::bigint, COALESCE(f.open, 0)::bigint, COALESCE(u.full_name, '')
		  FROM order_store_commissions sc
		  JOIN orders o ON o.id = sc.order_id
		  LEFT JOIN users u ON u.id = sc.driver_id
		  LEFT JOIN LATERAL (
		       SELECT sum(x.amount) AS amount, sum(x.amount - x.settled) AS open
		         FROM financial_obligations x
		        WHERE x.order_id = o.id AND x.cause = 'store_commission_unpaid'
		          AND NOT EXISTS (SELECT 1 FROM obligation_settlements st
		                           WHERE st.obligation_id = x.id AND st.method = 'voided')) f ON true
		 WHERE sc.merchant_id = $1 AND o.status = 'delivered'
		   AND sc.answer IN ('refused', 'partial', 'forgot')
		 ORDER BY sc.answered_at DESC LIMIT 200`, merchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnpaidStoreCommission{}
	for rows.Next() {
		var x UnpaidStoreCommission
		if err := rows.Scan(&x.OrderID, &x.Number, &x.At, &x.Answer, &x.Amount, &x.Debt, &x.Open, &x.Driver); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
