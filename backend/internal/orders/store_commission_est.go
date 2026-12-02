package orders

// ══════════════════════════════════════════════════════════════════════
// **عمولةُ المتجر التابع على كرت الطلب وعند الكابتن** — قرارُ المالك ٢٠٢٦-١٢-٠١
// ══════════════════════════════════════════════════════════════════════
//
// «وقت يكون طلب واتس او طلب خاص مشتريات واحوله لمتجر تابع النا وفي عمولة لازم تطلع ع كرت الطلب
// وعند الكابتن». **قراءةٌ للعرض وحدَه، والدفترُ يحسب عند التسليم كما كان:**
//
//	مشترياتٌ من متجرٍ تابع  ⇐ الثمنُ × النسبةِ الملقوطة لحظةَ الربط (`customStoreCut`)
//	واتسابٌ من متاجرنا      ⇐ الثمنُ (`collect_amount`) × نسبةِ المتجر أو لقطةِ الطلب
//	                          (`chargeWhatsAppCommission` و`whatsAppCutFor`)
//
// **والكابتنُ يراها من `pay_merchants`** (`platform_cut*` تحت «ادفع للمتجر») — لا من هنا.
//
// **والمسلَّمُ يُعرض بما قُيّد** (`platform_commission`) لا بالتقدير.

import (
	"context"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/pricing"
)

// storeCommissionTarget **طلبٌ له عمولةُ متجرٍ تابعٍ خارجَ الطلب العاديّ.**
func storeCommissionTarget(o *Order) bool {
	if o.Kind == KindCustom && o.CustomMode == CustomModePurchase && o.PartnerMerchantID != "" {
		return true
	}
	return o.Origin == "whatsapp" && o.PickupMerchantID != ""
}

// FillStoreCommissionEst **لقائمة اللوحة.** وتعذّرُه لا يُسقط القائمة.
func (s *Service) FillStoreCommissionEst(ctx context.Context, list []Order) {
	ptrs := make([]*Order, 0, len(list))
	for i := range list {
		ptrs = append(ptrs, &list[i])
	}
	_ = s.fillStoreCommissionEst(ctx, s.db, ptrs)
}

func (s *Service) fillStoreCommissionEst(ctx context.Context, q dbtx.Querier, list []*Order) error {
	for _, o := range list {
		if o.Kind == KindCustom || o.Origin == OriginWhatsApp {
			sc, err := storeCommissionOf(ctx, q, o.ID)
			if err != nil {
				return err
			}
			o.StoreCommission = sc
		}
	}
	byID := map[string]*Order{}
	ids := make([]string, 0, len(list))
	for _, o := range list {
		if storeCommissionTarget(o) {
			byID[o.ID] = o
			ids = append(ids, o.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, `
		SELECT o.id::text, o.kind, o.status, o.platform_commission,
		       COALESCE(o.custom_goods_amount, 0) + o.goods_usd_syp,
		       (o.custom_goods_amount IS NOT NULL OR o.custom_goods_usd IS NOT NULL) AND NOT o.custom_goods_pending,
		       o.partner_commission_percent,
		       o.collect_amount, o.amount_currency,
		       COALESCE(m.commission_percent, o.snap_merchant_commission_percent),
		       COALESCE(o.goods_fx_rate, m.exchange_rate)::float8
		  FROM orders o LEFT JOIN merchants m ON m.id = o.pickup_merchant_id
		 WHERE o.id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ref float64
	refRead := false
	for rows.Next() {
		var id, kind, status, currency string
		var booked, customGoods int64
		var goodsKnown bool
		var partnerPct, waPct *pricing.Percent2
		var collect *int64
		var rate *float64
		if err := rows.Scan(&id, &kind, &status, &booked, &customGoods, &goodsKnown, &partnerPct,
			&collect, &currency, &waPct, &rate); err != nil {
			return err
		}
		o := byID[id]
		if o == nil {
			continue
		}
		if kind == KindCustom {
			if partnerPct == nil {
				continue
			}
			p := *partnerPct
			o.StoreCommissionPct = &p
			if status == StDelivered {
				o.StoreCommissionEst = &booked
			} else if goodsKnown {
				c := pricing.Amount{Mode: pricing.ModePercent2, Value: int64(p)}.Of(customGoods)
				o.StoreCommissionEst = &c
			}
			continue
		}
		p := pricing.MerchantCommission(ctx, s.settings, waPct).Percent()
		o.StoreCommissionPct = &p
		if status == StDelivered {
			o.StoreCommissionEst = &booked
			continue
		}
		if collect == nil || *collect <= 0 {
			continue
		}
		if currency == CurrencyUSD && (rate == nil || *rate <= 0) {
			if !refRead {
				ref, refRead = s.usdReferenceRate(ctx, s.db), true
			}
			if ref > 0 {
				rate = &ref
			}
		}
		if base, ok := whatsAppGoodsSYP(*collect, currency, rate); ok {
			c := pricing.Amount{Mode: pricing.ModePercent2, Value: int64(p)}.Of(base)
			o.StoreCommissionEst = &c
		}
	}
	return rows.Err()
}
