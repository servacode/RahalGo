package fininv

import "sort"

// Export صورةُ المحرّك القابلةُ للقراءة آليّاً — **لا Markdown مصدراً وحيداً.**
//
// **و`P-10` سيحتاجها**: محرّكُ أثر التغيير يسأل «أيُّ ثابتٍ ماليٍّ يمسّه
// هذا الملفّ؟» — **وسؤالٌ كهذا لا يُجاب من نصٍّ عربيٍّ منسَّق.**
type Export struct {
	Families   []FamilyOut `json:"families"`
	Checks     []CheckOut  `json:"checks"`
	Kinds      []KindOut   `json:"kinds"`
	Counts     Counts      `json:"counts"`
	SettingIDs []string    `json:"financial_settings"`
}

type FamilyOut struct {
	ID     string   `json:"id"`
	Checks []string `json:"checks"`
}

type CheckOut struct {
	ID        string   `json:"id"`
	Family    string   `json:"family"`
	Name      string   `json:"name"`
	Status    string   `json:"status"`
	Ops       bool     `json:"ops"`
	Flows     []string `json:"flows,omitempty"`
	Registers []string `json:"registers,omitempty"`
	Kinds     []string `json:"kinds,omitempty"`
}

type KindOut struct {
	Kind        string   `json:"kind"`
	Semantics   string   `json:"semantics"`
	Sign        string   `json:"sign"`
	RefRequired bool     `json:"ref_required"`
	RefTarget   string   `json:"ref_target,omitempty"`
	Path        string   `json:"path,omitempty"`
	Creators    []string `json:"creators"`
	Invariants  []string `json:"invariants"`
	Reachable   bool     `json:"reachable"`
}

type Counts struct {
	Families       int `json:"families"`
	Checks         int `json:"checks"`
	ProvableNow    int `json:"provable_now"`
	NotImplemented int `json:"not_implemented"`
	DeferredP5     int `json:"deferred_p5"`
	DeferredP6     int `json:"deferred_p6"`
	Kinds          int `json:"kinds"`
}

// FinancialSettings مفاتيحُ الإعدادات التي تدخل حساباً ماليّاً.
//
// **ولا يُنسَخ مفتاحٌ من ذاكرة** (البند ٩): كلُّ مفتاحٍ هنا مقروءٌ من موضع
// قراءتِه في `internal/pricing` و`internal/cashbox` و`internal/server`،
// **وحارسٌ في الاختبار يطابقها بمعجم الإعدادات فيسقط إن اختفى مفتاح.**
var FinancialSettings = []string{
	"merchants.commission_percent", // pricing.go:153 — عمولةُ المنصّة
	"merchants.usd_reference_rate", // goods_fx.go — سعرُ الدولار المرجعيّ لعمولة ثمنٍ بالدولار (٢٠٢٦-١١-٠٩)
	"sales.commission_percent",     // pricing.go:164 — عمولةُ المندوب
	"pricing.margin_fixed",         // pricing.go:69  — هامشُ التسعير
	"delivery.fee",                 // pricing.go:195 — أجرةُ التوصيل
	"delivery.merchant_fee",        // orders/merchant_delivery.go — أجرةُ «لدي توصيلة» (٢٠٢٦-١٠-٠٥)
	"delivery.merchant_debt_open",  // متروكٌ منذ ٢٠٢٦-١٠-١٥ لا يُقرأ — ويبقى محميّاً ما بقي في الفهرس
	// **مفاتيحُ أجرة «لدي توصيلة» وحدَها** (قرارُ المالك ٢٠٢٦-١٠-١٦) — pricing.MerchantDeliveryFeeKeys.
	"delivery.merchant_base_fee", "delivery.merchant_by_distance",
	"delivery.merchant_per_km", "delivery.merchant_max_fee",
	// **ومفاتيحُ أجرة «طلب واتساب» وحدَه** (قرارُ المالك ٢٠٢٦-١١-٠٥) — pricing.WhatsAppFeeKeys.
	"delivery.whatsapp_base_fee", "delivery.whatsapp_by_distance",
	"delivery.whatsapp_per_km", "delivery.whatsapp_max_fee",
	"delivery.per_km",                       // pricing.go:229
	"delivery.max_fee",                      // pricing.go:236
	"delivery.by_distance",                  // pricing.go:226
	"delivery.custom_fee_source",            // orders/custom.go — من يحدّد أجرةَ المخصَّص
	"delivery.custom_fee",                   // orders/custom.go — أجرةُ المخصَّص حين تحدّدها المنصة
	"delivery.custom_driver_may_change_fee", // orders/custom.go — هل يغيّرها السائق
	"drivers.cash_limit",                    // cashbox.go:52  — سقفُ النقد
	"customers.cod_limit",                   // orders/service.go — سقفُ نقد الزبون غيرِ المسدَّد
	"payouts.min_amount",                    // payout_handlers.go:120
	"customers.signup_bonus",                // referrals.go:443
	"referral.reward_1",
	"referral.reward_2",
	"referral.reward_3",
	"referral.reward_4",
	"referral.reward_rest",
	"referral.reward_on",
	// **سقفُ إعفاء بطاقة رحّال غو وكرت اليوم** (orders/loyalty_cards.go، ٢٠٢٦-١١-٢٧) — المنصّةُ تتحمّل.
	"stamp_card.max_free_fee",
	"daily_card.max_free_fee",
	// **جوائزُ السحب الشهريّ** (prizes/prizes.go) — رصيدٌ يُصرف خصماً على المنصّة (٢٠٢٦-١١-٢٣).
	"prizes.amount_1",
	"prizes.amount_2",
	"prizes.amount_3",
	"prizes.amount_4",
	"prizes.amount_5",
	// **إكراميةُ الكابتن** (orders/tip.go) — حصّةُ المنصّة منها (٢٠٢٦-١١-٢٥).
	"tips.enabled",
	"tips.platform_percent",
	"drivers.target_reward",
	"drivers.reward_2",
	"drivers.reward_3",
	"drivers.rewards_enabled", // مفتاحُ مكافآت السائقين كلِّها (٢٠٢٦-١١-١٨)
	"sales.target_reward",
	"sales.reward_2",
	"sales.reward_3",
	"customers.cash_ban_days",
	"customers.cash_ban_failures",
	"orders.extra_source_fee",
	"orders.route_margin_pct",
	// **نسبةٌ تدخل حساباً ماليّاً وكانت خارجَ القائمة** (جردُ الأدمن ٢٠٢٦-٠٩-٢٧):
	// تعويضُ السائق عند تعذّر التسليم (`orders/transitions.go`). **فبإضافتها هنا
	// تنال القدرةَ الماليّةَ + خطوةَ التحقّق + الإدراجَ في الصورة الماليّة.**
	// **ودعمُ المتجر عن بضاعةٍ رُدّت حُذف** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — صار مبلغاً
	// تكتبه الإدارةُ عند الحسم لا نسبةً في الإعدادات.
	"drivers.failed_compensation_percent",
	// **قائمةُ الخطورة الواحدة** (قرارُ المالك ٢٠٢٦-١٠-٠٤، الإعدادات البند ٧):
	// كلُّ مفتاحٍ عليه شارةُ «يمسّ المال» هنا — وحارسٌ يُسقط البناءَ إن غاب.
	// **وحُذف منها مصدرُ عمولة المندوب وعتبةُ التفعيل** — صارا ثابتين.
	"delivery.share_standard", "delivery.share_standard_mode", // orders — حصّةُ المنصّة لكلّ نوعٍ وحدَه (٢٠٢٦-١٠-١٣)
	"delivery.share_merchant", "delivery.share_merchant_mode",
	"delivery.share_purchase", "delivery.share_purchase_mode",
	"delivery.share_amanah", "delivery.share_amanah_mode",
	"delivery.share_whatsapp", "delivery.share_whatsapp_mode", // «طلب واتساب» (٢٠٢٦-١١-٠٥)
	"delivery.share_unified", "delivery.share_all", "delivery.share_all_mode", // حصّةٌ وحدةٌ للكلّ (٢٠٢٦-١٢-١٠)
	"delivery.custom_fee_amanah", // أجرةُ الأمانة حين تحدّدها المنصّة (٢٠٢٦-١٠-١٣)
	"delivery.custom_fee_min",    // orders/custom.go — أدنى أجرةِ الخاصّ
	"delivery.custom_fee_max",    // orders/custom.go — أعلاها
	// **سقف تعديل السائق لثمن البضاعة بعد الاستلام** (قرار المالك ٢٠٢٦-١١-٠٦) — driver_price_request.go.
	"delivery.driver_price_edit_max_percent",
	"finance.manual_wallet_max", // accounts — سقفُ الحركة اليدويّة
	// **البضاعةُ خارجَ الحسابات** (خطّةُ المال ٢٠٢٦-١١-١٠، B1) — orders/money_model.go: نموذجُ مال الطلب الجديد.
	"finance.goods_outside",
	// **وما وسمته أقسامٌ أخرى «يمسّ المال»** (كشفه الحارسُ عند الدمج ٢٠٢٦-١٠-٠٤):
	"compensations.cap_driver",
	"compensations.cap_merchant_goods",
	"compensations.cap_complaint",
	"finance.expense_approval_threshold",
	// **حدّا ما يضبطه المندوبُ من عمولة متجره** (قرارُ المالك ٢٠٢٦-١١-٠٤) — rep_commission_handlers.go.
	"sales.rep_commission_min",
	"sales.rep_commission_max",
	// **شحن المحفظة وشام كاش عند الاستلام** (قرار المالك ٢٠٢٦-١١-٢٥) — shamcash_topup_handlers.go وorders/wallet_scope.go.
	"shamcash.topup_enabled",
	"shamcash.pay_on_delivery_enabled",
	"shamcash.min_topup",
}

// Snapshot يبني الصورة.
func Snapshot() Export {
	e := Export{SettingIDs: append([]string(nil), FinancialSettings...)}
	byFam := map[Family][]string{}
	for _, c := range All {
		byFam[c.Family] = append(byFam[c.Family], c.ID)
		e.Checks = append(e.Checks, CheckOut{
			ID: c.ID, Family: string(c.Family), Name: c.Name,
			Status: string(c.Status), Ops: c.Ops,
			Flows: c.Flows, Registers: c.Registers, Kinds: c.Kinds,
		})
		switch c.Status {
		case ProvableNow:
			e.Counts.ProvableNow++
		case NotImplemented:
			e.Counts.NotImplemented++
		case DeferredP5:
			e.Counts.DeferredP5++
		case DeferredP6:
			e.Counts.DeferredP6++
		}
	}
	for _, f := range Families() {
		e.Families = append(e.Families, FamilyOut{ID: string(f), Checks: byFam[f]})
	}
	for _, k := range ContractedKinds() {
		c := Kinds[k]
		e.Kinds = append(e.Kinds, KindOut{
			Kind: c.Kind, Semantics: c.Semantics, Sign: c.Sign,
			RefRequired: c.RefRequired, RefTarget: c.RefTarget, Path: c.Path,
			Creators: c.Creators, Invariants: c.Invariants, Reachable: c.Reachable,
		})
	}
	sort.Slice(e.Checks, func(i, j int) bool { return e.Checks[i].ID < e.Checks[j].ID })
	e.Counts.Families = len(e.Families)
	e.Counts.Checks = len(e.Checks)
	e.Counts.Kinds = len(e.Kinds)
	return e
}
