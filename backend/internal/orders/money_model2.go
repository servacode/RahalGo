package orders

// ══════════════════════════════════════════════════════════════════════
// **النموذج ٢: البضاعةُ خارجَ كلّ حساب** — خطّةُ المال ٢٠٢٦-١١-١٠ (الدفعة B4)
// ══════════════════════════════════════════════════════════════════════
//
// طلبٌ `money_model = 2`: **الكابتن يدفع للمتجر من جيبه عند الاستلام** (الثمنُ ناقصَ العمولة)
// **ويقبض من الزبون عند التسليم.** والمنصّةُ تلمس الأجرةَ والعمولةَ (مع الهامش) وحدَهما:
//
//	صفُّ التسوية   سجلٌّ بلا دفتر (`off_ledger`): «الكابتن دفع للمتجر X» — لا احتباسَ ولا دفعَ
//	               (`merchant_cash_accrued` / `merchant_cash_paid`) ولا مستحقَّ محفظة.
//	صندوقُ الكابتن يقبض `cash_due − ما دفعه للمتجر` (الأجرة + العمولة + الهامش) — ولا سلفةَ درج.
//	الخزينة        = المدفوعُ من المحفظة + ما قبضه الصندوقُ − المردود − أجرُ الكابتن − نصيبُ المندوب
//	               (`creditTreasuryGoodsOutside`) — **ولا حدَّ للبضاعة فيها**، فلا تهبط تحت الصفر
//	               بين الاستلام والتسليم.
//
// **والنموذج ١ لا يُمسّ** — كلُّ فرعٍ هنا يُسأل بعمود الطلب، والقديمُ على مساره حرفاً.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/pricing"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// orderMoneyModel **نموذجُ مال الطلب** كما خُتم عند إنشائه.
func orderMoneyModel(ctx context.Context, q wallet.Querier, orderID string) (int16, error) {
	var m int16
	err := q.QueryRow(ctx, `SELECT money_model FROM orders WHERE id = $1`, orderID).Scan(&m)
	if errors.Is(err, pgx.ErrNoRows) {
		return MoneyModelLegacy, nil
	}
	return m, err
}

// goodsOutside **أهو طلبٌ من النموذج ٢؟** — والخطأُ يُعامَل كالقديم (لا يُغيّر سلوكَ مال).
func goodsOutside(ctx context.Context, q wallet.Querier, orderID string) (bool, error) {
	m, err := orderMoneyModel(ctx, q, orderID)
	return m == MoneyModelGoodsOutside, err
}

// settleMerchantRecord **صفُّ تسويةٍ سجلٌّ بلا دفتر** — النموذج ٢ (انظر رأسَ الملفّ).
//
//   - يُنشأ نقداً `cash_due` بلا قيد — **والكابتنُ دفع حقَّ المتجر كاملاً** ⇒ `cash_paid` بجهة `driver`،
//     سجلٌّ يقرؤه تطبيقُه وصندوقُه.
//   - **ودينُ المتجر القديم لا يُقتطع من دفعة الكابتن** (قرارُ المالك ٢٠٢٦-١٢-١١، يلغي اقتطاعَ
//     ٢٠٢٦-١١-١٠): الإدارةُ تحصّله من المتجر لحالها — فمن الكابتن لا يدخل الحساباتِ إلّا العمولةُ
//     والأجرة. (وصفوفٌ قديمةٌ اقتُطع منها تبقى كما هي — `reversed_amount`.)
//
// **ومُعادُ النداء لا يكرّر** (هُويّةُ `(order_id, merchant_id)`) — ويُتحقَّق مبلغُه.
func (s *Service) settleMerchantRecord(ctx context.Context, q wallet.Querier, orderID string,
	sh sourceShare, driverID *string) error {
	var settleID string
	err := q.QueryRow(ctx, `
		INSERT INTO merchant_settlements
		       (order_id, merchant_id, owner_user_id, method, amount, state, commission_percent, off_ledger)
		VALUES ($1, $2, $3, 'cash', $4, 'cash_due', $5, true)
		ON CONFLICT (order_id, merchant_id) DO NOTHING
		RETURNING id::text`,
		orderID, sh.merchantID, *sh.ownerID, sh.due, sh.pct).Scan(&settleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return validateSettlementRecord(ctx, q, orderID, sh.merchantID, sh.due)
	}
	if err != nil {
		return err
	}
	// ── والكابتنُ دفع حقَّ المتجر من جيبه ──
	if driverID != nil && sh.due > 0 {
		if _, err := q.Exec(ctx, `
			UPDATE merchant_settlements ms
			   SET state = 'cash_paid', paid_by = $2, paid_via = 'driver', paid_at = now(),
			       paid_owner_user_id = (SELECT owner_user_id FROM merchants WHERE id = ms.merchant_id),
			       note = 'دفعه الكابتن من جيبه عند الاستلام'
			 WHERE id = $1 AND state = 'cash_due'`, settleID, *driverID); err != nil {
			return err
		}
	}
	return nil
}

// validateSettlementRecord **صفُّ سجلٍّ قائم يُطابَق ولا يُتجاوَز** — كنظيره `validateSettlement`.
func validateSettlementRecord(ctx context.Context, q wallet.Querier, orderID, merchantID string, due int64) error {
	var offLedger bool
	var amount int64
	if err := q.QueryRow(ctx, `
		SELECT off_ledger, amount + adjusted_amount FROM merchant_settlements
		WHERE order_id = $1 AND merchant_id = $2 FOR UPDATE`, orderID, merchantID).
		Scan(&offLedger, &amount); err != nil {
		return err
	}
	if !offLedger {
		return fmt.Errorf("XS-1 صفُّ تسويةٍ بالدفتر على طلبٍ من النموذج ٢ (طلب %s متجر %s)", orderID, merchantID)
	}
	if amount != due {
		return fmt.Errorf("XS-1 صفُّ سجلٍّ بمبلغٍ مخالف (طلب %s متجر %s): %d ≠ %d", orderID, merchantID, amount, due)
	}
	return nil
}

// creditTreasuryGoodsOutside **نصيبُ المنصّة من طلبٍ في النموذج ٢** — من الوقائع وحدَها:
//
//	المدفوعُ  = قيودُ الدفع من المحفظة (`order_payment`) + ما قبضه صندوقُ الكابتن عنه
//	            (`order_collection` + `commission_waived` + `collection_reversed`)
//	الربحُ    = المدفوع − المردود − أجرُ الكابتن − نصيبُ المندوب − ما قُيّد سابقاً
//
// **ولا حدَّ للبضاعة**: لا `merchant_*` ولا `custom_goods_return` ولا خسارةَ ولا معادلَ دولار —
// البضاعةُ لم تدخل حساباً. **وبالفرق** كأختها: نداءٌ ثانٍ بلا تغيّرٍ لا يكتب شيئاً.
func (s *Service) creditTreasuryGoodsOutside(ctx context.Context, q wallet.Querier, tid, orderID, actorID string) error {
	var paid, toParties, refunded, posted int64
	if err := q.QueryRow(ctx, `
		SELECT
			COALESCE((SELECT -sum(amount) FROM wallet_transactions
			           WHERE ref = $1 AND kind = 'order_payment'), 0)
			+ COALESCE((SELECT sum(amount) FROM driver_cash_entries
			             WHERE ref = $1 AND kind IN ('order_collection', 'commission_waived',
			                                         'collection_reversed', 'store_commission_fix')), 0),
			COALESCE((SELECT sum(amount) FROM wallet_transactions
			           WHERE ref = $1 AND kind IN ('driver_earning', 'commission')), 0)
			-- **«ديون الطلبات»** (٢٠٢٦-١١-٢٠): حقُّ البضاعة للكابتن ليس ربحاً — مفتوحاً أو مدفوعاً.
			+ COALESCE((SELECT sum(amount) FROM order_driver_debts
			             WHERE order_id = $1::uuid AND state IN ('open', 'paid')), 0),
			COALESCE((SELECT sum(amount) FROM wallet_transactions WHERE ref = $1 AND kind = 'refund'), 0),
			COALESCE((SELECT sum(amount) FROM wallet_transactions WHERE ref = $1 AND kind = 'platform_profit'), 0)`,
		orderID).Scan(&paid, &toParties, &refunded, &posted); err != nil {
		return err
	}
	// **وما ردّه الدرجُ للكابتن من تحصيلٍ لم يقع** (تصحيحُ تسليمٍ خاطئ بعد أن سلّم نقدَه للمكتب) —
	// نقدٌ خرج من المنصّة فيُطرح من المقبوض.
	var drawerBack int64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(sum(amount), 0) FROM office_cash_entries
		 WHERE ref = $1 AND source = 'undelivered_return'`, orderID).Scan(&drawerBack); err != nil {
		return err
	}
	paid -= drawerBack
	delta := (paid - refunded - toParties) - posted
	if delta == 0 {
		return nil
	}
	_, err := s.wallet.ApplyTx(ctx, q, tid, delta, "platform_profit",
		orderID, "تسويةُ نصيب المنصة", &actorID)
	return err
}

// ══════════════════════════════════════════════════════════════════════
// **البضاعةُ الراجعةُ بعد الاستلام — النموذج ٢** (القرار ٤، الدفعة B5)
// ══════════════════════════════════════════════════════════════════════
//
//	إلى المتجر   صفوفُ السجلّ `goods_returned` — والمتجرُ يردّ للكابتن ما دفعه (برّا الحسابات).
//	إلى المكتب   **المتجرُ رفض** (أو بضاعةٌ من عدّة متاجر) — صفوفُ السجلّ `held_by_driver`،
//	             و`stuck_goods_amount` = ما دفعه الكابتنُ ولم يرجع له: «مصاري الكابتن عالقة»،
//	             والمكتبُ يقرّر (`DecideStuckGoodsTx`).
//
// **ولا خزينةَ ولا خسارةَ ولا دينَ بضاعة** — المنصّةُ لم تشترِ شيئاً.
func (s *Service) settleGoodsOutside(ctx context.Context, q wallet.Querier, orderID, to string) error {
	state := "goods_returned"
	if to == GoodsToOffice {
		state = "held_by_driver"
	}
	if _, err := q.Exec(ctx, `
		UPDATE merchant_settlements SET state = $2
		 WHERE order_id = $1 AND off_ledger AND state IN ('cash_due', 'cash_paid')`,
		orderID, state); err != nil {
		return err
	}
	stuck := int64(0)
	if to == GoodsToOffice {
		// **ما دفعه الكابتنُ للمتجر** — صفوفُ السجلّ (العاديّ) أو ما دفعه في المشتريات.
		if err := q.QueryRow(ctx, `
			SELECT COALESCE((SELECT sum(ms.amount + ms.adjusted_amount - ms.reversed_amount)
			                   FROM merchant_settlements ms
			                  WHERE ms.order_id = o.id AND ms.off_ledger AND ms.paid_via = 'driver'), 0)
			       + CASE WHEN o.kind = 'custom' THEN COALESCE(o.custom_store_paid, 0) ELSE 0 END
			  FROM orders o WHERE o.id = $1`, orderID).Scan(&stuck); err != nil {
			return err
		}
		if stuck < 0 {
			stuck = 0
		}
	}
	returned := "NULL"
	if to == GoodsToMerchant {
		returned = "now()"
	}
	_, err := q.Exec(ctx, `UPDATE orders SET goods_settled_to = $2, stuck_goods_amount = $3, returned_at = `+
		returned+` WHERE id = $1`, orderID, to, stuck)
	return err
}

// قرارا المكتب على «مصاري الكابتن عالقة».
const (
	// StuckByPlatform **المنصّةُ تعوّض الكابتن** — من الخزينة إلى محفظته.
	StuckByPlatform = "platform"
	// StuckByCustomer **دينٌ على الزبون** — سجلٌّ يُقرأ في تقرير البضاعة، ولا مالَ يتحرّك الآن.
	StuckByCustomer = "customer"
)

// StuckGoodsResult ما وقع — للردّ والتدقيق.
type StuckGoodsResult struct {
	OrderID  string `json:"order_id"`
	Number   int64  `json:"number"`
	Amount   int64  `json:"amount"`
	Decision string `json:"decision"`
	DriverID string `json:"-"`
}

var (
	// ErrStuckGoodsNone لا مصاري عالقة للكابتن على هذا الطلب.
	ErrStuckGoodsNone = httpx.NewError(http.StatusConflict, "stuck_goods_none", "errors.stuck_goods_none")
	// ErrStuckGoodsDecided قُرّر سابقاً — والثاني لا يدفع مرّتين.
	ErrStuckGoodsDecided = httpx.NewError(http.StatusConflict, "stuck_goods_decided", "errors.stuck_goods_decided")
	// ErrStuckGoodsBadDecision القرارُ واحدٌ من اثنين.
	ErrStuckGoodsBadDecision = httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")
)

// DecideStuckGoodsTx **المكتبُ يقرّر على مصاري الكابتن العالقة** — في معاملة المستدعي.
//
//	platform  تعويضُ الكابتن من الخزينة (`compensation` له و`platform_expense` على الخزينة،
//	          بمرجع `stuck:<الطلب>` — فلا يُخلط بتعويض مشواره).
//	customer  سجلٌّ: الزبونُ مدينٌ بالمبلغ — لا مالَ يتحرّك (يظهر في تقرير البضاعة).
//
// **ومرّةً واحدة** — القرارُ يُقفل الطلب.
func (s *Service) DecideStuckGoodsTx(ctx context.Context, q wallet.Querier, orderID, decision, actorID string) (StuckGoodsResult, error) {
	res := StuckGoodsResult{OrderID: orderID, Decision: decision}
	if decision != StuckByPlatform && decision != StuckByCustomer {
		return res, ErrStuckGoodsBadDecision
	}
	var driverID, decided *string
	err := q.QueryRow(ctx, `
		SELECT number, stuck_goods_amount, stuck_goods_decision, driver_id::text
		  FROM orders WHERE id = $1 FOR UPDATE`, orderID).
		Scan(&res.Number, &res.Amount, &decided, &driverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return res, httpx.ErrNotFound
	}
	if err != nil {
		return res, err
	}
	if decided != nil {
		return res, ErrStuckGoodsDecided
	}
	if res.Amount <= 0 || driverID == nil {
		return res, ErrStuckGoodsNone
	}
	res.DriverID = *driverID
	if decision == StuckByPlatform {
		ref := "stuck:" + orderID
		if _, err := s.wallet.ApplyTx(ctx, q, *driverID, res.Amount, "compensation", ref,
			"تعويض المنصّة عن بضاعة رفض المتجر يرجّع ثمنها", &actorID); err != nil {
			return res, err
		}
		if err := s.DebitTreasury(ctx, q, res.Amount, ref,
			"مصاري الكابتن العالقة — بضاعة رفض المتجر يرجّع ثمنها", actorID); err != nil {
			return res, err
		}
	}
	_, err = q.Exec(ctx, `
		UPDATE orders SET stuck_goods_decision = $2, stuck_goods_decided_at = now(),
		       stuck_goods_decided_by = NULLIF($3, '')::uuid
		 WHERE id = $1`, orderID, decision, actorID)
	return res, err
}

// refundDeliveredFeeOnly **استرجاعُ طلبٍ عاديٍّ مُسلَّمٍ في النموذج ٢** (القرار ٦، الدفعة B6).
//
//	محفظةُ الزبون  ← ما دفعه للتوصيل فعلاً: `delivery_fee` (بعد كود الخصم والتوصيل المجانيّ)،
//	                 مقصوراً على ما دفعه أصلاً — **وصفرٌ لا يُقيَّد**
//	ثمنُ البضاعة   ← لا يُردّ من التطبيق — بين الزبون والمتجر نقداً برّا الحسابات
//	المتجر         ← لا دينَ عليه (`reverseCashSettlements` لا يُنادى) — صفوفُه سجلّ
//	المندوب        ← عمولتُه تبقى (`reverseCommissions` كما في كلّ استرجاع — لا تمسّ إلّا ما قُيّد)
//	الكابتن        ← أجرُه وصندوقُه كما هما
//	الخزينة        ← تتحمّل المردود (`creditTreasury`)
func (s *Service) refundDeliveredFeeOnly(ctx context.Context, q wallet.Querier, in settlement, out *settled) error {
	var fee int64
	var already bool
	if err := q.QueryRow(ctx, `
		SELECT LEAST(GREATEST(delivery_fee, 0), wallet_paid + cash_due),
		       EXISTS(SELECT 1 FROM wallet_transactions
		               WHERE ref = orders.id::text AND kind = 'refund'
		                 AND created_at >= COALESCE(orders.delivered_at, orders.created_at))
		FROM orders WHERE id = $1 FOR UPDATE`, in.orderID).Scan(&fee, &already); err != nil {
		return err
	}
	if fee > 0 && !already {
		if _, err := s.wallet.ApplyTx(ctx, q, in.customerID, fee, "refund",
			in.orderID, "استرجاع أجرة توصيل طلب مُسلَّم", &in.actorID); err != nil {
			return err
		}
		out.credit(in.customerID, fee, t.refunded2, notifications.AppCustomer)
	}
	if err := s.reverseCommissions(ctx, q, in.orderID, in.actorID); err != nil {
		return err
	}
	return s.creditTreasury(ctx, q, in.orderID, in.actorID)
}

// ══════════════════════════════════════════════════════════════════════
// **طلبُ الواتساب في النموذج ٢: العمولةُ عبر الصندوق** (القرار ٢، الدفعة B7)
// ══════════════════════════════════════════════════════════════════════
//
// **لا خصمَ من محفظة متجرنا ولا دينَ عليه**: الكابتنُ يدفع للمتجر الثمنَ ناقصَ العمولة عند
// الاستلام (`payWhatsAppStoreFor` يقول له كم)، ويقبض من المستلِم الثمنَ والأجرة، **فصندوقُه يقبض
// الأجرةَ والعمولةَ** عند التسليم. وثمنٌ بالدولار: يدفع للمتجر دولاراً ناقصَ عمولته بالسنتات،
// **والعمولةُ بالليرة في الصندوق من معادله** بالسعر الملقوط.

// whatsAppCut **ثمنُ طلب الواتساب وعمولةُ متجرنا عليه** — بلا أثر (حسابٌ وحدَه).
type whatsAppCut struct {
	merchantID, merchantName, currency string
	goods                              int64 // بعملته: ليرةٌ أو سنتات
	commission                         int64 // بالليرة — المستحقّة
	pct                                *pricing.Percent2
	// answer **جوابُ الكابتن عن العمولة** · realized ما تحقّق منها (`store_commission_ask.go`).
	answer   *StoreCommission
	realized int64
}

func (s *Service) whatsAppCutFor(ctx context.Context, q wallet.Querier, orderID string) (*whatsAppCut, error) {
	var c whatsAppCut
	var goods *int64
	var override *pricing.Percent2
	var rate *float64
	err := q.QueryRow(ctx, `
		SELECT COALESCE(o.pickup_merchant_id::text, ''), COALESCE(m.name, ''), o.collect_amount,
		       o.amount_currency, m.commission_percent, COALESCE(o.goods_fx_rate, m.exchange_rate)::float8
		  FROM orders o LEFT JOIN merchants m ON m.id = o.pickup_merchant_id
		 WHERE o.id = $1 AND o.origin = 'whatsapp'`, orderID).
		Scan(&c.merchantID, &c.merchantName, &goods, &c.currency, &override, &rate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if c.merchantID == "" || goods == nil || *goods <= 0 {
		return nil, nil
	}
	c.goods = *goods
	if c.currency == CurrencyUSD && (rate == nil || *rate <= 0) {
		if ref := s.usdReferenceRate(ctx, q); ref > 0 {
			rate = &ref
		}
	}
	base, ok := whatsAppGoodsSYP(c.goods, c.currency, rate)
	if !ok {
		return nil, nil
	}
	snap, err := s.snapshotOf(ctx, q, orderID)
	if err != nil {
		return nil, err
	}
	c.pct = orderPct(override, snap)
	c.commission = pricing.MerchantCommission(ctx, nil, c.pct).Of(base)
	if c.answer, err = storeCommissionOf(ctx, q, orderID); err != nil {
		return nil, err
	}
	c.realized = c.answer.realizedOf(c.commission, c.merchantID)
	return &c, nil
}

// collectWhatsAppGoodsOutside **تسليمُ طلب واتساب في النموذج ٢** — الأجرةُ والعمولةُ في قيدِ
// تحصيلٍ واحد (`order_collection` مرّةً للطلب)، و`platform_commission` = العمولة.
func (s *Service) collectWhatsAppGoodsOutside(ctx context.Context, q wallet.Querier, in settlement) error {
	cut, err := s.whatsAppCutFor(ctx, q, in.orderID)
	if err != nil {
		return err
	}
	// **ومحلٌّ غيرُ تابعٍ أعطى الكابتنَ عمولةً** — للمنصّة (قرارُ المالك ٢٠٢٦-١٢-٠٢).
	var commission, storeCash int64
	var payer string
	if cut == nil {
		sc, err := storeCommissionOf(ctx, q, in.orderID)
		if err != nil {
			return err
		}
		if sc != nil {
			payer = sc.driverID
			if commission = sc.otherReceived(sc.Received); sc.MerchantID == "" {
				if err := bookStoreCommission(ctx, q, in.orderID, "", commission, commission, in.actorID); err != nil {
					return err
				}
			}
		}
	} else {
		commission = cut.realized
		// **ودينُ متجرنا القديمُ المقتطَعُ من دفعته** — لطلبٍ لُقط اقتطاعُه قبل ٢٠٢٦-١٢-١١ وحدَه
		// (`storeDebtCut`): صندوقُ من دفع يقبضه مع العمولة.
		pay := int64(0)
		if cut.currency != CurrencyUSD {
			pay = cut.goods - cut.commission
		}
		took, err := takeStoreDebt(ctx, q, in.orderID, cut.merchantID, cut.answer, pay, in.actorID)
		if err != nil {
			return err
		}
		storeCash = took
		if err := bookStoreCommission(ctx, q, in.orderID, cut.merchantID, cut.commission, commission, in.actorID); err != nil {
			return err
		}
		if cut.answer != nil {
			payer = cut.answer.driverID
		}
	}
	if commission > 0 {
		if _, err := q.Exec(ctx, `UPDATE orders SET platform_commission = $2 WHERE id = $1`,
			in.orderID, commission); err != nil {
			return err
		}
		storeCash += commission
	}
	// **وطلبٌ انتقل بعد الاستلام** (قرارُ المالك ٢٠٢٦-١٢-١١): مَن دفع لمتجرنا صندوقُه يقبض العمولة،
	// والمُسلِّمُ الأجرةَ وحدَها — وثمنُ البضاعة بين الاثنين برّا الحسابات.
	if payer == "" || in.driverID == nil || strings.EqualFold(payer, *in.driverID) {
		in.cashDue += storeCash
		return s.collectMerchantDeliveryCash(ctx, q, in)
	}
	if err := s.collectMerchantDeliveryCash(ctx, q, in); err != nil {
		return err
	}
	if storeCash <= 0 {
		return nil
	}
	return s.cashbox.CollectTx(ctx, q, payer, storeCash, in.orderID, &in.actorID)
}

// payWhatsAppStoreFor **ما يدفعه الكابتنُ لمتجرنا في طلب واتساب من النموذج ٢** — الثمنُ ناقصَ العمولة.
func (s *Service) payWhatsAppStoreFor(ctx context.Context, q dbtx.Querier, orderID string) ([]StorePay, error) {
	var model int16
	var origin string
	if err := q.QueryRow(ctx, `SELECT money_model, origin FROM orders WHERE id = $1`, orderID).
		Scan(&model, &origin); err != nil {
		return nil, err
	}
	if model != MoneyModelGoodsOutside || origin != "whatsapp" {
		return nil, nil
	}
	cut, err := s.whatsAppCutFor(ctx, q, orderID)
	if err != nil || cut == nil {
		return nil, err
	}
	p := StorePay{MerchantID: cut.merchantID, MerchantName: cut.merchantName, Amount: cut.goods - cut.commission,
		Gross: cut.goods, Cut: cut.commission, CutPercent: cut.pct}
	if cut.currency == CurrencyUSD {
		p.Currency = CurrencyUSD
		p.Cut = pricing.MerchantCommission(ctx, nil, cut.pct).Of(cut.goods)
		p.Amount = cut.goods - p.Cut
	} else if p.DebtCut, err = storeDebtCut(ctx, q, orderID, cut.merchantID, p.Amount); err != nil {
		return nil, err
	} else {
		p.Amount -= p.DebtCut
	}
	if p.Amount <= 0 && p.DebtCut == 0 {
		return nil, nil
	}
	return []StorePay{p}, nil
}

// TakeFromStores **«خد من المتجر X»** لقائمة الكابتن — انظر `takeFromStoresFor`.
func (s *Service) TakeFromStores(ctx context.Context, q dbtx.Querier, orderID string) ([]StorePay, error) {
	return takeFromStoresFor(ctx, q, orderID)
}

// takeFromStoresFor **«خد من المتجر X»** — صافي تصحيحات حقّ كلّ متجرٍ نقصاً في طلبٍ من النموذج ٢
// لم ينتهِ بعد (B8، جوابُ المالك): **الكابتنُ دفع للمتجر أكثرَ ممّا صار حقَّه فيسترجع الفرقَ منه.**
func takeFromStoresFor(ctx context.Context, q dbtx.Querier, orderID string) ([]StorePay, error) {
	rows, err := q.Query(ctx, `
		SELECT ms.merchant_id::text, m.name, -sum(a.delta)::bigint
		FROM merchant_settlement_adjustments a
		JOIN merchant_settlements ms ON ms.id = a.settlement_id
		JOIN merchants m ON m.id = ms.merchant_id
		JOIN orders o ON o.id = a.order_id
		WHERE a.order_id = $1 AND ms.off_ledger AND a.paid_via = 'driver'
		  AND o.status NOT IN ('delivered', 'refunded', 'cancelled', 'rejected', 'failed')
		GROUP BY ms.merchant_id, m.name
		HAVING sum(a.delta) < 0
		ORDER BY m.name`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StorePay
	for rows.Next() {
		var p StorePay
		if err := rows.Scan(&p.MerchantID, &p.MerchantName, &p.Amount); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ══════════════════════════════════════════════════════════════════════
// **نقدُ التسليم في النموذج ٢ — كلُّ كابتنٍ بما يخصّه** (قرارُ المالك ٢٠٢٦-١٢-١١)
// ══════════════════════════════════════════════════════════════════════
//
// **من الكابتن لا يدخل الحساباتِ إلّا عمولةُ المتجر وأجرةُ التوصيل.** وطلبٌ انتقل بعد الاستلام:
//
//	الكابتن الأوّل (دفع للمتجر)  صندوقُه يقبض **عمولةَ المتاجر التي دفع لها**
//	الكابتن الثاني (سلّم)        صندوقُه يقبض **الأجرة** (وما زاد عن ثمن البضاعة) — وأجرُه له
//	ثمنُ البضاعة بين الاثنين     برّا الحسابات
//
// **كان صندوقُ الثاني يقبض نقدَ الطلب كلَّه** (ثمنَ البضاعة معه) والأوّلُ لا شيء — فيظهر في كشف
// النقد «زيادة» بثمن البضاعة. **ونقدُ الزبون يغطّي أوّلاً ما دفعه المُسلِّم، ثمّ ما دفعه غيرُه**؛
// وما لم يغطّه (زبونٌ دفع من محفظته) دينٌ عالمنصّة لمن دفع (`order_driver_debts`).
//
// **والمجموعُ كما كان**: ما قبضته الصناديقُ كلُّها = نقدُ الطلب − ما دُفع للمتاجر — فالخزينةُ
// (`creditTreasuryGoodsOutside`) لا تتغيّر.
func (s *Service) collectGoodsOutside(ctx context.Context, q wallet.Querier, orderID string,
	driverID *string, cashDue int64, actorID string) error {
	if driverID == nil {
		return nil
	}
	payers, err := goodsPayersFor(ctx, q, orderID)
	if err != nil {
		return err
	}
	var usd int64
	if err := q.QueryRow(ctx, `SELECT goods_usd_syp FROM orders WHERE id = $1`, orderID).Scan(&usd); err != nil {
		return err
	}
	var mine int64
	var others []goodsPayer
	for _, p := range payers {
		if p.driverID == *driverID {
			mine += p.paid
		} else {
			others = append(others, p)
		}
	}
	if len(others) > 0 {
		shares, _, err := s.merchantShares(ctx, q, orderID)
		if err != nil {
			return err
		}
		byMerchant := map[string]int64{}
		for _, sh := range shares {
			byMerchant[strings.ToLower(sh.merchantID)] = sh.commission
		}
		for i := range others {
			for _, m := range others[i].merchants {
				others[i].commission += byMerchant[strings.ToLower(m)]
			}
		}
	}
	return s.postGoodsOutsideCash(ctx, q, orderID, *driverID, cashDue, usd, mine, others, actorID)
}

// postGoodsOutsideCash **يقسم نقدَ الزبون على الكباتن** — يغطّي ما دفعه المُسلِّمُ أوّلاً، ثمّ ثمنَ ما
// دفعه غيرُه (ما دفعه + عمولتُه): **مَن دفع صندوقُه يقبض المغطّى ناقصَ ما دفعه** (العمولة)، وما لم يُغطَّ
// دينٌ له عالمنصّة؛ **والمُسلِّمُ يقبض الباقي** (الأجرة) ودينُه إن دفع أكثرَ ممّا قبض.
func (s *Service) postGoodsOutsideCash(ctx context.Context, q wallet.Querier, orderID, driverID string,
	cashDue, usd, mine int64, others []goodsPayer, actorID string) error {
	cashIn := cashDue + usd
	rem := cashIn - min(cashIn, mine)
	for _, p := range others {
		cover := min(rem, max(p.paid+p.commission, 0))
		rem -= cover
		if net := cover - p.paid; net > 0 {
			if err := s.cashbox.CollectTx(ctx, q, p.driverID, net, orderID, &actorID); err != nil {
				return err
			}
		}
		id := p.driverID
		if err := recordOrderDriverDebt(ctx, q, orderID, &id, p.paid, cover, MoneyModelGoodsOutside); err != nil {
			return err
		}
	}
	if collect := min(rem, cashDue-min(cashDue, mine)); collect > 0 {
		if err := s.cashbox.CollectTx(ctx, q, driverID, collect, orderID, &actorID); err != nil {
			return err
		}
	}
	return recordOrderDriverDebt(ctx, q, orderID, &driverID, mine, cashIn, MoneyModelGoodsOutside)
}

// goodsPayer **كابتنٌ دفع لمتاجر الطلب** — ما دفعه، والمتاجرُ التي دفع لها، وعمولتُها.
type goodsPayer struct {
	driverID   string
	paid       int64
	merchants  []string
	commission int64
}

// goodsPayersFor **مَن دفع للمتاجر في طلبٍ من النموذج ٢** — من صفوف السجلّ وتصحيحاتها (`driverPaidFor`
// نفسُه مقسوماً على الدافع).
func goodsPayersFor(ctx context.Context, q wallet.Querier, orderID string) ([]goodsPayer, error) {
	rows, err := q.Query(ctx, `
		SELECT p.paid_by::text, sum(p.amount)::bigint,
		       COALESCE(array_agg(DISTINCT p.merchant_id::text) FILTER (WHERE p.is_row), '{}')
		FROM (
			SELECT ms.amount - ms.reversed_amount AS amount, ms.paid_by, ms.merchant_id, true AS is_row
			FROM merchant_settlements ms
			WHERE ms.order_id = $1 AND ms.off_ledger AND ms.paid_via = 'driver' AND ms.paid_by IS NOT NULL
			UNION ALL
			SELECT a.delta, a.paid_by, ms.merchant_id, false
			FROM merchant_settlement_adjustments a
			JOIN merchant_settlements ms ON ms.id = a.settlement_id
			WHERE a.order_id = $1 AND ms.off_ledger AND a.paid_via = 'driver' AND a.paid_by IS NOT NULL
		) p
		GROUP BY p.paid_by
		ORDER BY p.paid_by`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []goodsPayer
	for rows.Next() {
		var p goodsPayer
		if err := rows.Scan(&p.driverID, &p.paid, &p.merchants); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
