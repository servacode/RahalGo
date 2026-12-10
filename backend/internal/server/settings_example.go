package server

// ══════════════════════════════════════════════════════════════════════
// **مثالٌ ماليٌّ حيٌّ بجانب مفاتيح المال** — قرارُ المالك ٢٠٢٦-١٠-٠٤ (الإعدادات، البند ١٧)
// ══════════════════════════════════════════════════════════════════════
//
// «طلبٌ بخمسمئة (بالليرة الجديدة) وأجرةُ التوصيل ← الزبونُ يدفع… المتجرُ… السائقُ…
// المندوبُ… المنصّة…» — **محسوبٌ بدوالّ المحرّك نفسِها** (`pricing` و
// `orders.DriverFeeAfterShare`) **لا في الشاشة**: حسبتان تفترقان يومَ يتبدّل
// شيء، فيقرأ المالكُ رقماً ويُحاسَب الناسُ بغيره.
//
// **وهو تقديرٌ لصنفٍ واحدٍ بلا تجاوزٍ خاصٍّ للمتجر ولا عرض** — يقول القاعدةَ
// العامّةَ بالأرقام، لا فاتورةَ طلبٍ بعينه.

import (
	"net/http"
	"strconv"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/pricing"
)

// moneyExample ما يُعرض تحت مفاتيح المال.
type moneyExample struct {
	Amount             int64 `json:"amount"`               // سعرُ الأصناف عند المتجر
	DeliveryFee        int64 `json:"delivery_fee"`         // أجرةُ التوصيل النافذة
	Margin             int64 `json:"margin"`               // الهامشُ فوق السعر
	CustomerPays       int64 `json:"customer_pays"`        // السعرُ مع الهامش + الأجرة
	MerchantCommission int64 `json:"merchant_commission"`  // عمولةُ المنصّة من المتجر
	MerchantGets       int64 `json:"merchant_gets"`        // ما يقبضه المتجر
	DriverGets         int64 `json:"driver_gets"`          // أجرُ السائق بعد حصّة المنصّة
	PlatformFeeShare   int64 `json:"platform_fee_share"`   // حصّةُ المنصّة من الأجرة
	RepGets            int64 `json:"rep_gets"`             // عمولةُ المندوب من ربح المنصّة
	PlatformGets       int64 `json:"platform_gets"`        // ما يبقى للمنصّة
	PlatformDeliveryPc int64 `json:"platform_delivery_pc"` // نسبةُ الحصّة النافذة
}

// computeMoneyExample **الحسبةُ نفسُها التي تجري على الطلب.**
func computeMoneyExample(r *http.Request, st pricing.Store, amount int64, platformPct, platformFixed int64) moneyExample {
	ctx := r.Context()
	ex := moneyExample{Amount: amount}
	sale := pricing.RuleFrom(ctx, st).SalePrice(amount, nil, nil)
	ex.Margin = sale - amount
	ex.DeliveryFee = pricing.DeliveryFee(ctx, st)
	ex.CustomerPays = sale + ex.DeliveryFee
	ex.MerchantCommission = pricing.MerchantCommission(ctx, st, nil).Of(amount)
	ex.MerchantGets = amount - ex.MerchantCommission
	ex.PlatformDeliveryPc = platformPct
	ex.DriverGets = orders.DriverFeeWithShare(ex.DeliveryFee, platformPct, platformFixed)
	ex.PlatformFeeShare = ex.DeliveryFee - ex.DriverGets
	base := pricing.RepCommissionBase(pricing.RepCommissionSourceFixed, ex.MerchantCommission, ex.Margin, 0)
	ex.RepGets = pricing.RepCommission(ctx, st).Of(base)
	ex.PlatformGets = ex.Margin + ex.MerchantCommission + ex.PlatformFeeShare - ex.RepGets
	return ex
}

// handleSettingsMoneyExample `GET /admin/settings/money-example?amount=500`.
func (s *Server) handleSettingsMoneyExample(w http.ResponseWriter, r *http.Request) {
	amount := int64(500)
	if raw := r.URL.Query().Get("amount"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 || n > 1_000_000 {
			s.respondErr(w, errValidation)
			return
		}
		amount = n
	}
	// **مثالُ الطلب العاديّ — بحصّته هو** (٢٠٢٦-١٠-١٣: لكلّ نوعٍ حصّتُه)، **أو بالحصّة الموحّدة
	// والمفتاحُ شغّال** (٢٠٢٦-١٢-١٠).
	key := orders.SettingShare(orders.ShareKeyFor(r.Context(), s.settings, orders.ShareStandard))
	v := s.settings.GetInt(r.Context(), key)
	var pct, fixed int64
	switch {
	case v <= 0:
	case s.settings.GetString(r.Context(), key+"_mode") == "fixed":
		fixed = v
	case v > 90:
		pct = 90
	default:
		pct = v
	}
	httpx.JSON(w, http.StatusOK, computeMoneyExample(r, s.settings, amount, pct, fixed))
}
