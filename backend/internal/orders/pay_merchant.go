package orders

// ══════════════════════════════════════════════════════════════════════
// **كم يدفع السائقُ لكلّ متجرٍ عند الاستلام** — قرارُ المالك ٢٠٢٦-١٠-١٥
// ══════════════════════════════════════════════════════════════════════
//
// السائقُ يدفع للمتجر «نقداً» صافيه عند الاستلام (`payCashByDriver`). **فيلزمه أن
// يعرف الرقمَ قبل أن يصل** — والرقمُ من حسبة التسوية نفسِها (`merchantShares`)
// لا من حسبةٍ ثانيةٍ في الشاشة:
//
//	قبل الاستلام  ←  سعرُ الشراء − العمولة − دَينُ المتجر القائم (تقديرٌ بدَين اليوم)
//	بعد الاستلام  ←  ما دفعه فعلاً (القائمُ في صفّ التسوية)
//
// **والمتجرُ «محفظة» لا يُدفع له شيء** — مستحقُّه في محفظته. **والتوصيلةُ خارجَ هذا**،
// **والطلبُ الخاصُّ داخلَه إن رُبط بمتجرٍ تابع** (قرارُ المالك ٢٠٢٦-١٠-١٥): الثمنُ ناقصَ العمولة.

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/obligations"
	"github.com/servacode/rahalgo/backend/internal/pricing"
)

// StorePay **ما يدفعه السائقُ لمتجرٍ واحدٍ عند الاستلام.**
type StorePay struct {
	MerchantID   string `json:"merchant_id"`
	MerchantName string `json:"merchant_name"`
	Amount       int64  `json:"amount"`
	// Currency **«USD» حين يدفع للمتجر التابع بالدولار** (قرارُ المالك ٢٠٢٦-١١-٠٩) — و`Amount` حينها
	// بالسنتات، **ولا يدخل مجموعَ `PayMerchant` بالليرة.** وفارغٌ: ليرة.
	Currency string `json:"currency,omitempty"`
	// **ولماذا أقلُّ من الفاتورة** (قرارُ المالك ٢٠٢٦-١١-١٢: «مربع صغير للعمولة… ليعرف ليش الخصم
	// من المتجر») — عرضٌ للسائق من الحسبة نفسِها، **لا يدخل حساباً**. بعملة `Amount`.
	Gross      int64             `json:"store_gross,omitempty"`
	Cut        int64             `json:"platform_cut,omitempty"`
	CutPercent *pricing.Percent2 `json:"platform_cut_percent,omitempty"`
	// DebtCut **دَينُ المتجر القائمُ المقتطَعُ من دفعته** — يُقال كي لا يُظنّ خطأً في الرقم.
	DebtCut int64 `json:"debt_cut,omitempty"`
}

// PayMerchants **ما يدفعه السائقُ لكلّ متجرٍ في كلّ طلب** — والطلبُ بلا دفعٍ غائبٌ.
func (s *Service) PayMerchants(ctx context.Context, q dbtx.Querier, orderIDs []string) (map[string][]StorePay, error) {
	out := map[string][]StorePay{}
	for _, id := range orderIDs {
		list, err := s.payMerchantsFor(ctx, q, id)
		if err != nil {
			return nil, err
		}
		if len(list) > 0 {
			out[id] = list
		}
	}
	return out, nil
}

func (s *Service) payMerchantsFor(ctx context.Context, q dbtx.Querier, orderID string) ([]StorePay, error) {
	var kind string
	if err := q.QueryRow(ctx, `SELECT kind FROM orders WHERE id = $1`, orderID).Scan(&kind); err != nil {
		return nil, err
	}
	if kind == KindCustom {
		return s.payPartnerFor(ctx, q, orderID)
	}
	// **وطلبُ الواتساب في النموذج ٢: الثمنُ ناقصَ عمولة متجرنا** (`payWhatsAppStoreFor`).
	if kind == KindMerchantDelivery {
		return s.payWhatsAppStoreFor(ctx, q, orderID)
	}
	if kind != "standard" {
		return nil, nil
	}
	shares, _, err := s.merchantShares(ctx, q, orderID)
	if err != nil {
		return nil, err
	}
	// **النموذج ٢: كلُّ متجرٍ نقداً يدفعه الكابتن** — ولو بقيت لقطةُ بنده «محفظة».
	var model int16
	if err := q.QueryRow(ctx, `SELECT money_model FROM orders WHERE id = $1`, orderID).Scan(&model); err != nil {
		return nil, err
	}
	if model == MoneyModelGoodsOutside {
		for i := range shares {
			shares[i].method = "cash"
		}
	}
	var out []StorePay
	for _, sh := range shares {
		if sh.ownerID == nil || sh.due <= 0 {
			continue
		}
		pct := sh.pct
		p := StorePay{MerchantID: sh.merchantID, Gross: sh.due + sh.commission, Cut: sh.commission, CutPercent: &pct}
		if err := q.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, sh.merchantID).
			Scan(&p.MerchantName); err != nil {
			return nil, err
		}
		// **صفُّ التسوية إن نشأ هو الحقيقة** — طريقتُه ومبلغُه وحالُه.
		var method, state string
		var amount, reversed int64
		err := q.QueryRow(ctx, `
			SELECT method, state, amount + adjusted_amount, reversed_amount FROM merchant_settlements
			 WHERE order_id = $1 AND merchant_id = $2`, orderID, sh.merchantID).
			Scan(&method, &state, &amount, &reversed)
		switch {
		case err == nil:
			if method != "cash" || state == "cash_reversed" {
				continue
			}
			p.Amount = amount - reversed
		case errors.Is(err, pgx.ErrNoRows):
			if sh.method != "cash" {
				continue
			}
			// **النموذج ٢: حقُّ المتجر كاملاً** — دينُه القديم لا يُقتطع من دفعة الكابتن (قرارُ المالك
			// ٢٠٢٦-١٢-١١)؛ الإدارةُ تحصّله لحالها.
			if model == MoneyModelGoodsOutside {
				p.Amount = sh.due
				break
			}
			// **تقديرٌ بدَين اليوم** (طلبٌ قديمٌ من النموذج ١) — والاقتطاعُ الفعليُّ لحظةَ الاستلام.
			debt, err := obligations.Balance(ctx, q, obligations.PartyMerchant, sh.merchantID)
			if err != nil {
				return nil, err
			}
			if debt < 0 {
				debt = 0
			}
			if debt > sh.due {
				debt = sh.due
			}
			p.Amount = sh.due - debt
		default:
			return nil, err
		}
		if d := sh.due - p.Amount; d > 0 {
			p.DebtCut = d
		}
		if p.Amount > 0 {
			out = append(out, p)
		}
	}
	return out, nil
}

// payPartnerFor **ما يدفعه السائقُ للمتجر التابع في المشتريات** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
// الثمنُ ناقصَ العمولة (`customStoreCut`)، **بعد توثيق الثمن وحدَه**: قبله لا يُعرف رقم.
// **والمشترياتُ بلا متجرٍ تابعٍ غائبةٌ هنا** — يرى السائقُ «ثمنَ البضاعة» كما كان.
func (s *Service) payPartnerFor(ctx context.Context, q dbtx.Querier, orderID string) ([]StorePay, error) {
	var p StorePay
	var documented bool
	var usd *int64
	var pct *pricing.Percent2
	err := q.QueryRow(ctx, `
		SELECT o.partner_merchant_id::text, m.name,
		       o.custom_goods_amount IS NOT NULL AND NOT o.custom_goods_pending,
		       o.custom_goods_usd, o.partner_commission_percent
		FROM orders o JOIN merchants m ON m.id = o.partner_merchant_id
		WHERE o.id = $1 AND o.custom_mode = 'purchase'`, orderID).
		Scan(&p.MerchantID, &p.MerchantName, &documented, &usd, &pct)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !documented {
		return nil, nil
	}
	// **ثمنٌ بالدولار يُدفع للمتجر دولاراً** (٢٠٢٦-١١-٠٩) — الثمنُ ناقصَ عمولتِه بالسنتات، بالنسبة
	// نفسِها؛ **والعمولةُ بالليرة في الدفتر من المعادل** (`customStoreCut`).
	if usd != nil {
		p.Amount, p.Currency = *usd, CurrencyUSD
		p.Gross, p.CutPercent = *usd, pct
		if pct != nil {
			p.Cut = pricing.Amount{Mode: pricing.ModePercent2, Value: int64(*pct)}.Of(*usd)
			p.Amount -= p.Cut
		}
		if p.Amount <= 0 {
			return nil, nil
		}
		return []StorePay{p}, nil
	}
	cut, err := customStoreCutOf(ctx, q, orderID)
	if err != nil {
		return nil, err
	}
	// **والعرضُ بالعمولة المستحقّة** — الجوابُ عمّا وقع يُقرأ في `store_commission`.
	p.Gross, p.Cut, p.CutPercent = cut.storePaid+cut.commission, cut.full, pct
	p.Amount = p.Gross - p.Cut
	// **ودينُ المتجر القائمُ يُقتطع من دفعته** كالطلب العاديّ (قرارُ المالك ٢٠٢٦-١٢-٠٢).
	if p.DebtCut, err = storeDebtCut(ctx, q, orderID, p.MerchantID, p.Amount); err != nil {
		return nil, err
	}
	p.Amount -= p.DebtCut
	if p.Amount <= 0 && p.DebtCut == 0 {
		return nil, nil
	}
	return []StorePay{p}, nil
}

// fillPayMerchant **يملأ ما يدفعه السائقُ في الطلب** — للعاديّ، وللمشتريات من متجرٍ تابع.
func (s *Service) fillPayMerchant(ctx context.Context, q dbtx.Querier, o *Order) error {
	if o.Kind != "standard" && o.Kind != KindCustom && o.Kind != KindMerchantDelivery {
		return nil
	}
	list, err := s.payMerchantsFor(ctx, q, o.ID)
	if err != nil {
		return err
	}
	o.PayMerchants = list
	if o.TakeFromStores, err = takeFromStoresFor(ctx, q, o.ID); err != nil {
		return err
	}
	o.PayMerchant = 0
	for _, p := range list {
		if p.Currency == "" {
			o.PayMerchant += p.Amount
		}
	}
	return nil
}

// FillPayMerchantList **ما يدفعه السائقُ للمتاجر — لقائمة اللوحة** (قرارُ المالك ٢٠٢٦-١٠-٢٦: «لازم يكون
// واضح شقد يعطي للمتجر وشقد يسلّم للمكتب»). للطلبات الجارية وحدَها — المغلقُ تسوّى ودفترُه يحكي.
func (s *Service) FillPayMerchantList(ctx context.Context, list []Order) {
	for i := range list {
		if list[i].ClosedAt != nil {
			continue
		}
		_ = s.fillPayMerchant(ctx, s.db, &list[i])
	}
}
