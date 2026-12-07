package fininv

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/servacode/rahalgo/backend/internal/officecash"
)

// KindContract عقدُ نوعِ قيدٍ واحد — **ولا نوعَ بلا عقد.**
//
// ```
// NEW LEDGER KIND WITHOUT FINANCIAL CONTRACT = FAIL
// ```
//
// **والحارسُ يقرأ القيدَ من القاعدة الحيّة** (`pg_get_constraintdef`) لا من
// نصٍّ في هجرة — **فمن أضاف نوعاً بهجرةٍ جديدةٍ سقط بناؤه حتّى يملأ الحقولَ
// الأربعة**: من يكتبه · ما دلالتُه الماليّة · أيُّ ثابتٍ يغطّيه · أيَشترط
// مرجعاً.
type KindContract struct {
	// Kind اسمُه في القاعدة.
	Kind string
	// Creators مواضعُ الكتابة — **مقيسةٌ لا مذكورة.**
	Creators []string
	// Path البابُ الذي يبلغه فعلٌ خارجيّ — فارغٌ إن كان داخليّاً محضاً.
	Path string
	// Semantics دلالتُه الماليّة في جملة.
	Semantics string
	// Sign الاتّجاهُ المسموح: "+" أو "-" أو "±".
	Sign string
	// RefRequired أيشترط مرجعاً غيرَ فارغ.
	RefRequired bool
	// RefTarget إلى أيّ جدولٍ يشير مرجعُه.
	RefTarget string
	// Invariants الثوابتُ التي تحرسه.
	Invariants []string
	// Reachable أيستطيع كودُ الإنتاجِ اليومَ أن يكتبه.
	Reachable bool
}

// Kinds العقودُ — **كلُّ نوعٍ يسمح به قيدُ القاعدة له عقدٌ هنا — ولا عددَ ثابتاً يُكتب بيد.**
var Kinds = map[string]KindContract{
	"topup": {
		Kind: "topup", Sign: "+", RefRequired: false,
		Creators: []string{"internal/server/accounts_wallet_requests.go",
			"internal/server/shamcash_topup_handlers.go"},
		Path: "POST /admin/wallet-requests/{id}/approve",
		Semantics: "شحنٌ نقديٌّ لمحفظةٍ بموافقة الماليّة — **ويقابله سطرٌ داخلٌ في صندوق المكتب.** " +
			"**أو شحنٌ بتحويل شام كاش** (٢٠٢٦-١١-٢٥، `POST /admin/shamcash-topups/{id}/approve`): مرجعُه " +
			"طلبُ الشحن، ويقابله حركةٌ داخلةٌ بسجلّ شام كاش لا سطرٌ بالصندوق. " +
			"**وشحنُ شام كاش (للزبون والمتجر، ٢٠٢٦-١١-٢٦) بيدخل رصيدَ الشحن اللي ما بينسحب** (`locked_delta`).",
		Invariants: []string{"FI-02.a", "FI-05.m", "FI-16.a", "FI-16.b", "FI-16.c"},
		Reachable:  true,
	},
	"order_payment": {
		Kind: "order_payment", Sign: "-", RefRequired: true, RefTarget: "orders",
		Creators: []string{"internal/orders/service.go:521", "internal/orders/custom.go:278",
			"internal/orders/whatsapp_commission.go", "internal/orders/order_edit.go",
			"internal/orders/wallet_scope.go"},
		Path: "POST /api/v1/orders",
		Semantics: "خصمُ ثمنِ الطلب من محفظة الزبون لحظةَ الإنشاء — **وعمولةُ متجرنا على طلب الواتساب " +
			"من محفظة صاحبه عند التسليم** (٢٠٢٦-١١-٠٨). **والحصّةُ ما اختاره الزبون: الكلُّ أو الأجرةُ " +
			"وحدَها، وفرقُ تبديلها قبل الباب** (٢٠٢٦-١١-٠٩).",
		Invariants: []string{"FI-01.d", "FI-03.e", "FI-04.b", "FI-06.a", "FI-06.e"},
		Reachable:  true,
	},
	"refund": {
		Kind: "refund", Sign: "+", RefRequired: true, RefTarget: "orders",
		Creators: []string{"internal/orders/transitions.go:659", "internal/orders/transitions.go:739", "internal/orders/undeliver.go",
			"internal/orders/whatsapp_commission.go", "internal/orders/order_edit.go",
			"internal/orders/removal_recompute.go", "internal/orders/wallet_scope.go"},
		Path: "انتقالُ حالةٍ إلى نهايةٍ غيرِ التسليم",
		Semantics: "ردُّ ما دفعه الزبون — **من المحفظة قبل التسليم، وكاملُ المبلغ بعده.** " +
			"**وعمولةُ طلب واتسابٍ مسترجَعٍ تعود لمحفظة المتجر** (٢٠٢٦-١١-٠٨). " +
			"**وفرقُ تبديل الدفع من «الكل» إلى «التوصيل من المحفظة» يُردّ فوراً** (٢٠٢٦-١١-٠٩).",
		Invariants: []string{"FI-01.d", "FI-05.g", "FI-06.a", "FI-06.e"},
		Reachable:  true,
	},
	"compensation": {
		Kind: "compensation", Sign: "+", RefRequired: false, RefTarget: "orders|tickets",
		Creators: []string{
			"internal/orders/goods.go:148",
			"internal/server/failure_aftermath.go:135", "internal/server/failure_aftermath.go:290",
			"internal/support/support.go:287",
		},
		Path:       "تعذّرُ التسليم بموافقة العمليات · وحلُّ تذكرةٍ بتعويض",
		Semantics:  "تعويضُ طرفٍ عن ضررٍ لا ذنبَ له فيه — **يخرج من الخزينة.**",
		Invariants: []string{"FI-05.a", "FI-05.b", "FI-06.a"},
		Reachable:  true,
	},
	"commission": {
		Kind: "commission", Sign: "±", RefRequired: true, RefTarget: "orders",
		Creators:   []string{"internal/orders/transitions.go:988", "internal/orders/commission_waiver.go", "internal/orders/undeliver.go"},
		Path:       "تسويةُ التسليم · وPOST /admin/orders/{id}/waive-commission",
		Semantics:  "نصيبُ المندوبِ من هامشِ طلبٍ سُلّم لمتجرٍ فعّله — **والسالبُ اقتطاعُ دَينٍ أو عكسُ نصيبه من عمولةٍ محيت** (٢٠٢٦-١٠-٢٦).",
		Invariants: []string{"FI-01.d", "FI-05.e", "FI-06.a", "FI-09.a", "FI-09.b"},
		Reachable:  true,
	},
	"merchant_earning": {
		Kind: "merchant_earning", Sign: "±", RefRequired: true, RefTarget: "orders",
		Creators: []string{
			"internal/orders/transitions.go:877", "internal/orders/transitions.go:923",
			"internal/orders/transitions.go:1089", "internal/orders/goods.go:178",
			"internal/server/driver_return.go:98",
		},
		Path:      "الاستلامُ من المتجر · والاستردادُ · وردُّ البضاعة",
		Semantics: "مستحقُّ المتجرِ عن بضاعةٍ خرجت من يده — **والسالبُ عكسٌ أو اقتطاعُ دَين.**",
		// **والاتّجاهان مقصودان**: القيدُ نفسُه يحمل الاستحقاقَ وعكسَه
		// **بالمرجع نفسِه**، **وهذا ما يجعل الاستردادَ مانعاً لنفسِه
		// من التكرار**: مجموعُ الصفوف يصير صفراً فلا يُعكَس ثانيةً.
		Invariants: []string{"FI-01.d", "FI-04.a", "FI-05.c", "FI-06.b"},
		Reachable:  true,
	},
	"driver_earning": {
		// **والسالبُ تصحيحٌ بالمرجع نفسِه** (0434: ثمنُ بضاعةِ مشترياتٍ قديمةٍ يعود للمنصّة)،
		// **أو اقتطاعُ دين السائق من أجره** (`offsetDriverDebt`، قرارُ المالك ٢٠٢٦-١٠-١٥).
		Kind: "driver_earning", Sign: "±", RefRequired: true, RefTarget: "orders",
		Creators:   []string{"internal/orders/transitions.go:1236", "internal/orders/custom.go:282", "internal/orders/undeliver.go"},
		Path:       "تسويةُ التسليم",
		Semantics:  "أجرُ توصيلِ طلبٍ سُلّم — **وهو أجرةُ الطلبِ المحفوظةُ لا إعدادٌ حيّ.**",
		Invariants: []string{"FI-01.d", "FI-05.f", "FI-06.c", "FI-13.e"},
		Reachable:  true,
	},
	// **رجعةُ ثمن بضاعة المشتريات للخزينة** (قرارُ المالك ٢٠٢٦-١٠-١٣) — المكتبُ يعطي
	// السائقَ ثمنَ البضاعة، فيعود إليه مع المقبوض. **ليس ربحاً**: يُطرح في
	// `creditTreasury` مع أنصبة الأطراف.
	"driver_fee_cash": {
		Kind: "driver_fee_cash", Sign: "±", RefRequired: true, RefTarget: "orders",
		Creators: []string{"internal/orders/payout_cycle.go"},
		Path:     "تسويةُ التسليم · وتصحيحُ تسليمٍ خاطئ",
		Semantics: "أجرُ كابتنٍ دورتُه يوميّة انصرف له كاشاً من نقد الطلب (قرارُ المالك ٢٠٢٦-١٢-٠٧) — سالبٌ " +
			"بقدر ما بقي بجيبه، ويقابله سطرُ `driver_fee_kept` بصندوقه بالمقدار نفسِه؛ والموجبُ عكسُه.",
		Invariants: []string{"FI-06.a", "FI-06.e", "FI-17.e", "FI-18.a", "FI-18.b"},
		Reachable:  true,
	},
	"custom_goods_return": {
		// **تاريخيٌّ وحدَه** (0435): عُكس كلُّه — ثمنُ البضاعة لا يدخل الدفتر.
		Kind: "custom_goods_return", Sign: "±", RefRequired: true, RefTarget: "orders",
		Creators:   []string{"internal/orders/custom.go"},
		Path:       "تسويةُ تسليم الطلب الخاصّ (مشتريات)",
		Semantics:  "ثمنُ بضاعةٍ دفعه المكتبُ للسائق يعود إلى الخزينة — **لا ربحٌ ولا أجر.**",
		Invariants: []string{"FI-01.d", "FI-06.a"},
		Reachable:  true,
	},
	"payout": {
		Kind: "payout", Sign: "-", RefRequired: false, RefTarget: "payout_requests",
		Creators:   []string{"internal/server/payout_handlers.go:290"},
		Path:       "PATCH /admin/payouts/{id}",
		Semantics:  "خروجُ مالٍ من محفظةٍ إلى صاحبها خارجَ المنظومة.",
		Invariants: []string{"FI-01.e", "FI-04.c", "FI-05.d", "FI-11.a", "FI-11.b", "FI-11.c", "FI-16.d"},
		Reachable:  true,
	},
	// **إرجاعُ سحبٍ مدفوع** — قرارُ المالك ٢٠٢٦-١٠-٠٤ (قسمُ طلبات السحب).
	// كان يُكتب `refund` — وذاك لاسترجاع الطلبات ويشترط طلباً قائماً.
	"payout_reversal": {
		Kind: "payout_reversal", Sign: "+", RefRequired: true, RefTarget: "payout_requests",
		Creators:   []string{"internal/server/payout_handlers.go"},
		Path:       "POST /admin/payouts/{id}/decide (reversed)",
		Semantics:  "سحبٌ صُرف ثمّ ارتدّ — **يعود المبلغُ إلى المحفظة ويبقى قيدُ الصرف الأوّل في الدفتر.**",
		Invariants: []string{"FI-01.g", "FI-05.k", "FI-11.h"},
		Reachable:  true,
	},
	// **إكراميةُ الكابتن** — قرارُ المالك ٢٠٢٦-١١-٢٥ (هجرة ٠٥٥٩).
	"tip": {
		Kind: "tip", Sign: "±", RefRequired: true, RefTarget: "orders",
		Creators: []string{"internal/orders/tip.go"},
		Path:     "تسويةُ التسليم · وتصحيحُ تسليمٍ خاطئ",
		Semantics: "إكراميةٌ حجزها الزبونُ من محفظته وانقيّدت بالتسليم: سالبٌ عليه، وموجبٌ للكابتن اللي سلّم، " +
			"ونسبةُ المنصّة للخزينة — **ومجموعُ سطور الطلب صفرٌ دايماً**، فلا ربحَ ولا أجر.",
		Invariants: []string{"FI-01.d", "FI-03.f", "FI-04.g", "FI-05.l", "FI-11.n"},
		Reachable:  true,
	},
	// **السلفة** — قرارُ المالك ٢٠٢٦-١٠-٢٦.
	"advance": {
		Kind: "advance", Sign: "-", RefRequired: true, RefTarget: "wallet_requests",
		Creators: []string{"internal/wallet/wallet.go", "internal/server/accounts_wallet_requests.go"},
		Path:     "POST /admin/wallet-requests/{id}/approve",
		Semantics: "سلفةٌ نقداً من درج المكتب لسائقٍ أو مندوبٍ أو موظّف — **تُنقص محفظتَه ولو صارت سالبة، " +
			"ويقابلها سطرٌ خارجٌ من الصندوق، ولا تمسّ الخزينة** (كالسحب النقديّ).",
		Invariants: []string{"FI-02.a", "FI-02.b", "FI-15.i"},
		Reachable:  true,
	},
	"adjustment": {
		Kind: "adjustment", Sign: "±", RefRequired: false,
		Creators:   []string{"internal/server/accounts_wallet_requests.go", "internal/server/disputes.go", "internal/server/obligations_actions.go", "internal/obligations/credit.go"},
		Path:       "POST /admin/wallet-requests/{id}/approve · ومطالبةُ المنصّة في نزاع",
		Semantics:  "تسويةٌ يدويّةٌ بموافقة غيرِ مقترِحها وتحت سقف — **ويقابلها قيدٌ في الخزينة.**",
		Invariants: []string{"FI-02.a", "FI-02.b"},
		Reachable:  true,
	},
	"platform_profit": {
		Kind: "platform_profit", Sign: "±", RefRequired: false, RefTarget: "orders|disputes",
		Creators:   []string{"internal/orders/treasury.go:166", "internal/orders/treasury.go:215", "internal/orders/treasury.go:CreditTreasuryDirectID"},
		Path:       "كلُّ انتقالٍ ماليٍّ للطلب — creditTreasury",
		Semantics:  "ما بقي للمنصّة بعد كلّ الأنصبة — **يُعاد حسابُه لا يُضاف تراكماً.**",
		Invariants: []string{"FI-06.a", "FI-12.a"},
		Reachable:  true,
	},
	"platform_expense": {
		Kind: "platform_expense", Sign: "-", RefRequired: false, RefTarget: "orders|office_cash_shortfalls",
		Creators:   []string{"internal/orders/treasury.go:184", "internal/server/treasury_cashbox.go"},
		Path:       "تعويضُ سائقٍ · ودعمُ متجرٍ عن بضاعةٍ رُدّت · ونقصُ صندوقٍ صار خسارة",
		Semantics:  "مالٌ خرج من الخزينة خارجَ تسويةِ الطلب.",
		Invariants: []string{"FI-06.a", "FI-12.a", "FI-15.f"},
		Reachable:  true,
	},
	// ══════════════════════════════════════════════════════════════════
	// **سحبُ الأدمن من رصيد الخزينة** — قرارُ المالك ٢٠٢٦-١٠-٠٤
	// ══════════════════════════════════════════════════════════════════
	//
	// «حتّى لو دفع من المحفظة رح يكون واضح إنّ الأدمن سحب من رصيد الخزينة».
	// **نوعٌ خاصٌّ لا `platform_expense`**: فلا يُقرأ خسارةً ولا مصروفاً
	// ولا ينقص الربح — يظهر في كشف الخزينة وحدَه.
	"treasury_withdrawal": {
		Kind: "treasury_withdrawal", Sign: "-", RefRequired: true, RefTarget: "treasury_withdrawals",
		Creators:   []string{"internal/server/treasury_handlers.go"},
		Path:       "POST /admin/treasury/withdrawals",
		Semantics:  "سحبُ مدير المنصّة من رصيد الخزينة باسمه — **لا خسارةٌ ولا مصروف.**",
		Invariants: []string{"FI-12.a", "FI-12.d", "FI-12.e", "FI-15.d"},
		Reachable:  true,
	},
	"operating_expense": {
		Kind: "operating_expense", Sign: "±", RefRequired: true, RefTarget: "expenses",
		Creators:   []string{"internal/server/expenses_handlers.go:689", "internal/server/expenses_handlers.go:846", "internal/server/expenses_handlers.go:989"},
		Path:       "POST /admin/expenses · وPOST /admin/expense-requests/{id}/approve · وPOST /admin/expenses/{id}/void",
		Semantics:  "مصروفُ تشغيلٍ من الخزينة — **والموجبُ إلغاؤه لا غير.**",
		Invariants: []string{"FI-01.f", "FI-04.d", "FI-04.e", "FI-12.a", "FI-12.b", "FI-15.h"},
		Reachable:  true,
	},
	"reward": {
		Kind: "reward", Sign: "±", RefRequired: false, RefTarget: "orders|users|—",
		Creators: []string{
			"internal/incentives/incentives.go:277", "internal/incentives/target.go:237",
			"internal/referrals/referrals.go:314", "internal/referrals/referrals.go:443",
			"internal/orders/undeliver.go", // عكسُ مكافأةِ دعوةٍ عن طلبٍ سُجّل تسليمُه خطأً (٢٠٢٦-١٠-٢٨)
		},
		Path:      "POST /admin/users/{id}/incentive · وبلوغُ هدفٍ · ودعوةٌ ومنحةُ حسابٍ جديد",
		Semantics: "مكافأةٌ تخرج من الخزينة إلى مستحقّها — **والسالبُ وجهُها في الخزينة.**",
		// **ومرجعُه يختلف باختلاف مصدره**: رقمُ الطلب في الدعوة، ومعرّفُ
		// الزبون في منحة الحساب، **وفارغٌ في الحافز وهدفِ المرحلة** —
		// **فلا يُشترط.** (ملاحظةٌ لا حكم: نوعٌ واحدٌ بثلاث دلالاتِ مرجع.)
		Invariants: []string{"FI-03.a", "FI-05.h"},
		Reachable:  true,
	},
	"penalty": {
		Kind: "penalty", Sign: "±", RefRequired: false,
		Creators: []string{"internal/incentives/incentives.go:277", "internal/incentives/incentives.go:286",
			"internal/server/late_shift_penalty.go", // عقوبةُ تأخير فتح الدوام الآليّة وإلغاؤها (٢٠٢٦-١١-١٤) ← GrantRoleTx · VoidPenaltyTx
		},
		Path:       "POST /admin/users/{id}/incentive · وتأخيرُ فتح الدوام (آليّ) · وPOST /admin/late-shift-penalties/{id}/cancel",
		Semantics:  "عقوبةٌ تُخصم من مخالفٍ وتدخل الخزينة — **وما زاد على متاحه يصير ديناً** (`penalty_remainder`). **والموجبُ إلغاؤها**: تردّ الخزينةُ ما قبضت ويسقط باقي دينها.",
		Invariants: []string{"FI-03.a", "FI-02.b"},
		Reachable:  true,
	},
	"merchant_cash_accrued": {
		Kind: "merchant_cash_accrued", Sign: "±", RefRequired: true, RefTarget: "orders",
		Creators: []string{
			"internal/orders/cash_settlement.go",   // accrueCashSettlement · postCashReversal · offsetMerchantDebtCash
			"internal/orders/commission_waiver.go", // عمولةٌ محيت أخذها المتجرُ من السائق (٢٠٢٦-١٠-٢٦)
		},
		Path: "الاستلامُ من متجرٍ طريقتُه «نقد» · وعكسُ استردادٍ · واقتطاعُ دَين",
		// **التزامٌ نقديٌّ للمتجر في محفظة الاحتباس** — تراه الخزينةُ في
		// `toParties` فلا تحسبه ربحاً. **والسالبُ عكسٌ (ردٌّ) أو اقتطاعُ دَينٍ
		// سابقٍ من المستحقّ** — بالنوع نفسِه فيتصافى في المجموع.
		Semantics:  "مستحقُّ المتجرِ نقداً في الاحتباس — **والسالبُ عكسٌ أو اقتطاعُ دَين.**",
		Invariants: []string{"FI-06.a", "FI-14.a", "FI-14.b", "FI-14.c", "FI-14.d", "FI-14.g"},
		Reachable:  true,
	},
	"merchant_cash_paid": {
		Kind: "merchant_cash_paid", Sign: "-", RefRequired: true, RefTarget: "orders",
		Creators:   []string{"internal/orders/cash_settlement.go", "internal/orders/commission_waiver.go"}, // payCashSettlement ← MarkCashSettlementPaid · payCashByDriver · والعمولةُ المحوّة
		Path:       "تأكيدُ الأدمنِ دفعَ مستحقٍّ نقديّ للمتجر · والسائقُ يدفعه عند الاستلام (٢٠٢٦-١٠-١٥)",
		Semantics:  "خروجُ نقدٍ من الاحتباس تسويةً لمستحقّ متجرٍ — **لا نصيبَ طرفٍ في ربح الطلب.** وما دفعه السائقُ يُطرح من نقد صندوقه.",
		Invariants: []string{"FI-14.a", "FI-14.f", "FI-14.g", "FI-06.a", "FI-10.b", "FI-10.d", "FI-15.b"},
		Reachable:  true,
	},
}

// contractedKindsSQL قائمةُ الأنواع المتعاقَدِ عليها نصّاً لاستعمالها في SQL.
//
// **وتُولَّد من الخريطة لا تُكتب بيدٍ ثانية** — فمن أضاف عقداً لم ينسَ
// تحديثَ الاستعلام.
var contractedKindsSQL = func() string {
	var ks []string
	for k := range Kinds {
		ks = append(ks, "'"+k+"'")
	}
	sort.Strings(ks)
	return strings.Join(ks, ",")
}()

// ContractedKinds الأنواعُ المتعاقَدُ عليها مرتَّبةً.
func ContractedKinds() []string {
	var ks []string
	for k := range Kinds {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// SchemaKinds يقرأ الأنواعَ التي تسمح بها القاعدةُ **الحيّة**.
//
// **ولا يُقرأ نصُّ هجرةٍ** — الهجراتُ تُسقط القيدَ وتعيد بناءه سبعَ مرّات،
// **ومن قرأ واحدةً منها قرأ تاريخاً لا حاضراً.** (**وهذا بعينه ما وقع في
// مستخرِج `P-2`**: كان يبحث عن `kind IN (` والهجرتان الأخيرتان تكتبان
// `kind = ANY (ARRAY[` — **فقرأ قيداً شائخاً ينقصه نوع.**)
func SchemaKinds(ctx context.Context, q Querier) ([]string, error) {
	var def string
	err := q.QueryRow(ctx, `
		SELECT pg_get_constraintdef(c.oid)
		FROM pg_constraint c
		JOIN pg_class t ON t.oid = c.conrelid
		WHERE t.relname = 'wallet_transactions'
		  AND c.conname = 'wallet_transactions_kind_check'`).Scan(&def)
	if err != nil {
		return nil, fmt.Errorf("قيدُ أنواع المحفظة غيرُ مقروء: %w", err)
	}
	var out []string
	for _, part := range strings.Split(def, "'") {
		if part != "" && !strings.ContainsAny(part, "(),: =[]") {
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("قيدُ الأنواع لم يُفهَم: %s", def)
	}
	sort.Strings(out)
	return out, nil
}

// KindDrift الفرقُ بين ما تسمح به القاعدةُ وما تعاقدت عليه المنظومة.
//
// يعيد الناقصَ عقداً والزائدَ عقداً — **وأيُّهما غيرُ فارغٍ يعني سقوطاً.**
func KindDrift(schema []string) (missingContract, staleContract []string) {
	have := map[string]bool{}
	for _, k := range schema {
		have[k] = true
	}
	for _, k := range schema {
		if _, ok := Kinds[k]; !ok {
			missingContract = append(missingContract, k)
		}
	}
	for k := range Kinds {
		if !have[k] {
			staleContract = append(staleContract, k)
		}
	}
	sort.Strings(missingContract)
	sort.Strings(staleContract)
	return
}

// officeCashSince **لحظةُ ميلاد صندوق المكتب** — ما قبلها لم يكن يُسجَّل.
const officeCashSince = `(SELECT applied_at FROM schema_migrations WHERE version = '0300_treasury_cashbox.sql')`

// officeCashSourcesSQL **المصادرُ المعروفةُ باتّجاهها** — مولَّدةٌ من
// `officecash.Sources` لا مكتوبةٌ بيدٍ ثانية.
var officeCashSourcesSQL = func() string {
	var parts []string
	for src, dir := range officecash.Sources {
		parts = append(parts, "('"+src+"','"+string(dir)+"')")
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}()
