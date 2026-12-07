package authz

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ══════════════════════════════════════════════════════════════════════
// **معجمُ الأفعال التي تحتاج تأكيداً بكلمةِ صاحبها** — `ADG-3`
// ══════════════════════════════════════════════════════════════════════
//
// # العقد
//
//	جلسةٌ صالحة · وقدرةٌ قائمة · وإثباتُ تأكيدٍ لهذا الفعل بعينه
//
// **وثلاثتُها شروطٌ لا بدائل** — **والإثباتُ ليس تخويلاً**، والتخويلُ
// ليس جلسة.
//
// # ولماذا معجمٌ واحدٌ لا رايةٌ في كلّ معالِج
//
// **`requiresStepUp = true` مبعثرةً تُنسى في المسار القادم** —
// **ومسارٌ نُسي لا يُكتشَف إلّا بعد أن يُستعمَل.** **والمعجمُ يُقرأ
// كلُّه في مكانٍ واحد**، ويحرسه فحصٌ يمشي على الموجِّه.
//
// # ولا يُدرَج فعلٌ لأنّه إداريّ
//
// **قراءةٌ وتحليلٌ وتذكرةُ دعمٍ ولافتةٌ وإعدادٌ عامّ ومراجعةُ متجرٍ
// وتوثيقُ سائقٍ وإيقافٌ عاديّ** — **كلُّها تمضي بلا تأكيد.** **ومن
// طلب كلمةً في كلّ ضغطةٍ علّم الناسَ أن يكتبوها بلا نظر.**

// Sensitive فعلٌ حسّاسٌ يلزمه إثباتُ تأكيد.
type Sensitive struct {
	// Method فعلُ HTTP — وفارغٌ يعني كلَّها.
	Method string
	// Pattern نمطُ المسار بعد `/api/v1/admin` — و`{}` معلَمةٌ متغيّرة.
	Pattern string
	// Action المعرّفُ الكانونيّ — **هو نفسُه فعلُ التدقيق حيث وُجد**،
	// فلا يُقرأ سجلّان باسمين لفعلٍ واحد.
	Action string
	// TargetType صنفُ الهدف — للقراءة في التدقيق.
	TargetType string
	// TargetSeg ترتيبُ المقطع الذي يحمل معرّفَ الهدف في المسار
	// (صفرٌ للأوّل بعد `/`)، **و`-1` لفعلٍ بلا هدفٍ في المسار.**
	TargetSeg int
	// Params حقولُ الجسم الجوهريّة التي تدخل البصمة.
	//
	// **ولا تُدرَج حقولُ تعليقٍ ولا سببٍ نصّيّ** — **تبديلُها لا
	// يبدّل معنى الفعل.**
	Params []string
	// Conditional اسمُ مصنِّفٍ يحسم أحسّاسٌ هذا النداءُ أم لا.
	//
	// **وفارغٌ يعني «دائماً»** — **وغيرُ الفارغ يعني أنّ الاسمَ لا
	// يكفي**: `PATCH /users/{id}` حظرٌ أو إيقافٌ عاديّ بحسب جسمه.
	Conditional string
}

// أسماءُ المصنِّفات المشروطة — **تُقرأ في الخادم حيث تعيش.**
const (
	// CondSettingSensitivity **تصنيفُ الإعداد بأثره** — الماليُّ
	// والأمنيُّ يلزمهما تأكيد، والعامُّ لا. **وهو تصنيفُ دورةِ ٢١
	// نفسُه** (`criticalSettingKey`) — ولا يُخترَع ثانيةً.
	CondSettingSensitivity = "settingSensitivity"
	// CondStatusIsStrong **الحظرُ والحذفُ يلزمهما تأكيد**،
	// **والإيقافُ العاديُّ لا** — وهو فرقُ دورةِ ١٧ بعينه.
	CondStatusIsStrong = "statusIsStrong"
	// CondUserUpdateStrong **حظرٌ أو حذفٌ أو تغييرُ رقم** — تغييرُ الرقم ينقل الحسابَ
	// كلَّه بمحفظته، فيُؤكَّد بكلمة الموظّف (قرارُ المالك ٢٠٢٦-١٠-٠٤).
	CondUserUpdateStrong = "userUpdateStrong"
	// CondTransitionRefund **نقلٌ إداريٌّ يعكس مالاً يلزمه تأكيد** — قرارُ
	// المالك ٢٠٢٦-٠٩-٢٧: `delivered→refunded` يعكس العمولاتِ والتسوياتِ
	// النقديّةَ ويردّ للزبون كاملاً، **فهو فعلٌ ماليٌّ حسّاس.** وبقيّةُ
	// الانتقالات (استلامٌ/طريقٌ/تسليم) تشغيليّةٌ لا تُؤكَّد.
	CondTransitionRefund = "transitionRefund"
	// CondPayoutMovesMoney **قرارُ سحبٍ يُخرج مالاً أو يُعيده يلزمه تأكيد** (قرارُ المالك
	// ٢٠٢٦-١٠-١٥): «تم الصرف» (`paid`) و«ارتدّ» (`reversed`). **و«بدأ الصرف» و«ارفض»
	// و«فشل» لا يحرّك مالاً** — الحجزُ يبقى أو يُفكّ لصاحبه — فتمضي بلا كلمة سرّ.
	CondPayoutMovesMoney = "payoutMovesMoney"
)

// sensitiveActions **الجدولُ الكانونيّ** — كلُّ سطرٍ مسارٌ قائم.
var sensitiveActions = []Sensitive{
	// ── سياسةُ الصلاحيّات — أشدُّ ما في المنصّة ──────────────────
	//
	// **ومن ملك `roles.manage` ملك كلَّ شيءٍ بالتعريف** — **فتأكيدُ
	// كلّ منحٍ هو الحدُّ الوحيدُ الباقي.**
	// **وإنشاءُ دورٍ أخطرُ من منح قدرة** — **هو خلقُ وعاءٍ يُملأ
	// لاحقاً**، **ومن أنشأ دوراً بلا تأكيدٍ مهّد لمنحٍ بلا تأكيد.**
	{"POST", "/roles", "admin.role_create",
		"role", -1, []string{"code"}, ""},
	// **وحذفُ دورٍ خالٍ** (قرارُ المالك ٢٠٢٦-١٠-٠٤) — فعلٌ لا يُعاد، فيُؤكَّد.
	{"DELETE", "/roles/{code}", "admin.role_delete",
		"role", 1, nil, ""},
	{"POST", "/roles/{code}/capabilities", "admin.role_capability_grant",
		"role", 1, []string{"capability"}, ""},
	{"DELETE", "/roles/{code}/capabilities/{cap}", "admin.role_capability_revoke",
		"role", 1, nil, ""},
	{"POST", "/users/{id}/roles", "admin.role_grant",
		"user", 1, []string{"role"}, ""},
	{"DELETE", "/users/{id}/roles/{role}", "admin.role_revoke",
		"user", 1, nil, ""},

	// ── استعادةُ الاعتماد وحالُ الحساب ──────────────────────────
	{"POST", "/users/{id}/password", "admin.password_reset", "user", 1, nil, ""},
	{"PATCH", "/users/{id}", "admin.user_update", "user", 1,
		[]string{"phone", "status"}, CondUserUpdateStrong},
	// **قسمُ الحسابات** (قراراتُ المالك ٢٠٢٦-١٠-٠٤): تغييرُ الرقم وموافقتُه الثانية ·
	// سقفُ النقد الخاصّ · رفعُ منع النقد.
	{"POST", "/phone-requests/{id}/approve", "admin.phone_change", "phone_request", 1, nil, ""},
	{"PATCH", "/users/{id}/cash-limit", "admin.driver_cash_limit", "user", 1,
		[]string{"limit"}, ""},
	{"POST", "/users/{id}/cash-ban/lift", "admin.cash_ban_lifted", "user", 1, nil, ""},

	// ── مالٌ يتحرّك ─────────────────────────────────────────────
	//
	// **والقراءةُ الماليّةُ لا تُؤكَّد** — **ولا يتحرّك بها شيء.**
	// **واقتراحُ الحركة بكلمة السرّ كذلك** — والموافقةُ بكلمة صاحبها (قرارُ المالك ٢٠٢٦-١٠-٠٤).
	{"POST", "/users/{id}/wallet", "finance.wallet_apply", "user", 1,
		[]string{"amount", "kind"}, ""},
	{"POST", "/wallet-requests/{id}/approve", "finance.wallet_request_approved",
		"wallet_request", 1, nil, ""},
	// **وموافقةُ دفعِ دينٍ بالمكتب أو شطبِه** — مالٌ يُقرّ (قسمُ الديون ٢٠٢٦-١٠-٠٤).
	{"POST", "/obligation-requests/{id}/approve", "finance.obligation_request_approved",
		"obligation_request", 1, nil, ""},
	{"POST", "/users/{id}/incentive", "finance.incentive_request", "user", 1,
		[]string{"amount", "kind"}, ""},
	{"POST", "/incentive-requests/{id}/approve", "finance.incentive",
		"incentive_request", 1, nil, ""},
	// **والبصمةُ على الحال والمبلغ وطريقة الصرف** (قسمُ طلبات السحب ٢٠٢٦-١٠-٠٤):
	// كانت على `approve` — حقلٌ لا يُرسَل، فلا تفرّق بين «اصرف» و«ارفض».
	// **وشرطيٌّ منذ ٢٠٢٦-١٠-١٥** — «بدأ الصرف» و«ارفض» لا يحرّكان مالاً (`CondPayoutMovesMoney`).
	{"POST", "/payouts/{id}/decide", "finance.payout_decide", "payout", 1,
		[]string{"status", "amount", "method"}, CondPayoutMovesMoney},
	// **«دفعت» لمستحقّات كابتن** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — مالٌ يخرج كطلب السحب.
	{"POST", "/captain-payouts/{id}/paid", "finance.cycle_payout", "user", 1,
		[]string{"amount", "method"}, ""},
	// **«خلص»: كلُّ الكباتن يومي** — يبدّل طريقَ مال كلّ كابتن.
	{"POST", "/captain-payouts/all-daily", "drivers.payout_cycle_all_daily", "user", -1, nil, ""},
	{"POST", "/drivers/{id}/settle", "finance.driver_settle", "user", 1,
		[]string{"amount"}, ""},
	{"POST", "/expenses", "finance.expense_added", "expense", -1,
		[]string{"amount", "category_id"}, ""},
	{"POST", "/expenses/{id}/void", "finance.expense_voided", "expense", 1, nil, ""},
	// **وموافقةُ مصروفٍ فوق السقف بكلمة صاحبها** — كموافقة حركة المحفظة.
	{"POST", "/expense-requests/{id}/approve", "finance.expense_request_approved",
		"expense_request", 1, nil, ""},
	{"POST", "/orders/{id}/compensate-driver", "finance.compensate_driver",
		"order", 1, []string{"amount"}, ""},
	// **وموافقةُ صفحة «التعويضات» بمعرّف الطلب** (قرارُ المالك ٢٠٢٦-١٠-٠٤).
	{"POST", "/compensations/{id}/approve", "finance.compensation_approved",
		"compensation", 1, []string{"amount"}, ""},
	// **وتعويضُ المتجر عن بضاعةٍ رُدّت — كأخيه تعويضِ السائق** (قرارُ المالك
	// ٢٠٢٦-١٠-٠٤، البند ١٣): مالٌ يخرج من الخزينة بتقدير إنسان.
	{"POST", "/orders/{id}/goods/compensation", "finance.goods_compensation",
		"order", 1, []string{"amount"}, ""},
	// **وإعادةُ حساب التسوية قيدٌ في الدفتر** (البند ١٥).
	{"POST", "/orders/{id}/recompute", "finance.settlement_recomputed",
		"order", 1, nil, ""},
	// **و«ما استلمت العمولة» تمحو مالاً عن السائق والمندوب والخزينة** (قرارُ المالك ٢٠٢٦-١٠-٢٦) —
	// والسببُ نصٌّ لا يدخل البصمة.
	{"POST", "/orders/{id}/waive-commission", "finance.commission_waived",
		"order", 1, nil, ""},
	// **وتصحيحُ جواب العمولة يحرّك صندوقَ الكابتن ودينَ المتجر** (قرارُ المالك ٢٠٢٦-١٢-٠٢).
	{"POST", "/orders/{id}/store-commission", "finance.store_commission_fixed",
		"order", 1, []string{"answer", "amount"}, ""},
	// **والنقلُ الإداريُّ إلى `refunded` يعكس مالاً** (قرارُ المالك ٢٠٢٦-٠٩-٢٧):
	// شرطيٌّ — يُؤكَّد حين `to=refunded` وحدَها، لا في كلّ انتقال. والاسمُ اسمُ
	// أثرِ التدقيق (`ops.order_transition`).
	{"POST", "/orders/{id}/transition", "ops.order_transition",
		"order", 1, []string{"to"}, CondTransitionRefund},
	// **وإذنُ استثناءِ إثبات التسليم — تجاوزُ قاعدةِ سلامةٍ بيدِ العمليّات**
	// (قرارُ المالك G، ٢٠٢٦-٠٩-٢٧): السائقُ لا يتخطّى بنفسه، والعملياتُ تأذن
	// بسببٍ إلزاميٍّ — وهي فعلٌ خطيرٌ يلزمه خطوةُ تحقّق كنظرائه.
	{"POST", "/orders/{id}/proof-exception", "ops.delivery_proof_exception",
		"order", 1, []string{"reason"}, ""},
	// **وتسويةُ مستحقّات المتجر — تغييرُ الطريقة وتأكيدُ الدفع نقداً.**
	{"PATCH", "/merchants/{id}/settlement-method", "admin.merchant_settlement_update",
		"merchant", 1, []string{"method"}, ""},
	// **وسقفُ دينِ «لدي توصيلة»** — يُدين به المتجرُ المنصّة (الخطوة ١٨).
	{"PATCH", "/merchants/{id}/delivery-credit", "admin.merchant_delivery_credit",
		"merchant", 1, []string{"limit"}, ""},
	{"POST", "/merchant-cash-settlements/{id}/pay", "finance.merchant_cash_paid",
		"merchant_settlement", 1, nil, ""},
	// **وتسويةُ نزاعٍ وحلُّ تذكرةٍ بتعويض — مالٌ يتحرّك بلا خطوةٍ ثانية** (جردُ
	// ٢٠٢٦-٠٩-٢٧): خصمُ مطالبةٍ من متجر/إعفاؤها، ودفعُ تعويضِ شكوى — **وكلُّ
	// نظرائهما من محرّكات المال مؤكَّدون.** والاسمُ نفسُه اسمُ أثرِ التدقيق.
	// **ومنذ ٢٠٢٦-١٠-٠٤ صار الحسمُ اقتراحاً وموافقة** — والمالُ يتحرّك عند الموافقة.
	{"POST", "/disputes/{id}/propose", "finance.dispute_proposed",
		"dispute", 1, []string{"action"}, ""},
	{"POST", "/dispute-resolutions/{id}/approve", "finance.dispute_resolution_approved",
		"dispute_resolution", 1, nil, ""},
	{"POST", "/tickets/{id}/resolve", "finance.ticket_resolve",
		"ticket", 1, []string{"compensation"}, ""},
	// **سحبُ الأدمن من رصيد الخزينة · ونقصُ الصندوق خسارةً على المنصّة** — مالٌ
	// يخرج من الخزينة بقرار إنسان (قرارُ المالك ٢٠٢٦-١٠-٠٤ — الخزينة).
	{"POST", "/treasury/withdrawals", "finance.treasury_withdrawal",
		"treasury_withdrawal", -1, []string{"amount"}, ""},
	{"POST", "/cashbox/shortfalls/{id}/approve", "finance.cash_shortfall_loss",
		"office_cash_shortfall", 2, nil, ""},
	// **وإيداعُ المالك في الدرج من جيبه** (قرارُ المالك ٢٠٢٦-١٠-١٥) — نقدٌ يدخل الصندوقَ بقرار
	// إنسان، **فيُؤكَّد بكلمة السرّ كالسحب.**
	{"POST", "/cashbox/deposits", "finance.cash_owner_deposit",
		"office_cash_entry", -1, []string{"amount"}, ""},

	// ── الإعداداتُ ذاتُ الأثر ───────────────────────────────────
	{"PUT", "/settings/{key}", "admin.setting_update", "setting", 1,
		[]string{"value"}, CondSettingSensitivity},
}

// LookupSensitive **أيلزم هذا النداءَ تأكيد؟**
//
// **والأخصُّ يغلب** — كما في جدول القدرات.
func LookupSensitive(method, pattern string) (Sensitive, bool) {
	best, found, bestScore := Sensitive{}, false, -1
	for _, s := range sensitiveActions {
		if s.Method != "" && s.Method != method {
			continue
		}
		if !patternsEqual(s.Pattern, pattern) {
			continue
		}
		score := literalSegments(s.Pattern) * 2
		if s.Method != "" {
			score++
		}
		if score > bestScore {
			best, found, bestScore = s, true, score
		}
	}
	return best, found
}

// SensitiveActions المعجمُ كما هو — **تقرؤه الحرّاسُ واللوحة.**
func SensitiveActions() []Sensitive { return sensitiveActions }

// SensitiveCount عددُ الأفعال المؤكَّدة.
func SensitiveCount() int { return len(sensitiveActions) }

// ══════════════════════════════════════════════════════════════════════
// **بصمةُ ما نوى الفاعلُ فعلَه — تُحسَب في موضعٍ واحد**
// ══════════════════════════════════════════════════════════════════════
//
// **يقرؤها الخادمُ عند الإصدار والاستهلاك، ويقرؤها المِسنَدُ حين
// يصنع إثباتاً لفحصٍ يقيس عقداً آخر** — **وحسابان يفترقان يومَ
// يُضاف حقل.**

// Material حقولُ التبديل الجوهريّةُ في نصٍّ ثابتِ الترتيب.
//
// **ولو أُخذ الجسمُ كلُّه لَبطل الإثباتُ بتبديل تعليق** — **ولو
// أُهملت الحقولُ لَصار «أكّدتُ قيدَ خمسين» إذناً بخمسِ مئة.**
func Material(act Sensitive, body []byte) string {
	if len(act.Params) == 0 {
		return ""
	}
	var in map[string]any
	if err := json.Unmarshal(body, &in); err != nil {
		return ""
	}
	keys := append([]string(nil), act.Params...)
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		v, ok := in[k]
		if !ok {
			continue
		}
		// **والقيمةُ تُكتب بترميزٍ واحد** — فرقمٌ نصّاً ورقمٌ رقماً
		// لا يُقرآن سواءً.
		enc, _ := json.Marshal(v)
		fmt.Fprintf(&b, "%s=%s;", k, enc)
	}
	return b.String()
}

// Target معرّفُ الهدف من المسار — **للقراءة في التدقيق.**
//
// **والحدُّ الفعليُّ في البصمة** — وهذا اسمٌ يُقرأ لا حارس.
func Target(act Sensitive, path string) string {
	if act.TargetSeg < 0 {
		return ""
	}
	rest := strings.TrimPrefix(path, "/api/v1/admin")
	segs := strings.Split(strings.Trim(rest, "/"), "/")
	if act.TargetSeg >= len(segs) {
		return ""
	}
	return segs[act.TargetSeg]
}

// AdminPattern **يحوّل مساراً حيّاً إلى نمطٍ يطابق الجدولين.**
func AdminPattern(path string) string {
	const prefix = "/api/v1/admin"
	rest := strings.TrimPrefix(path, prefix)
	segs := strings.Split(strings.Trim(rest, "/"), "/")
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		if looksLikeID(seg) {
			out = append(out, "{}")
			continue
		}
		out = append(out, seg)
	}
	return "/" + strings.Join(out, "/")
}

// looksLikeID **أهذا المقطعُ معرّفٌ لا اسمُ مورد؟**
//
// **ومقاطعُ الجدول كلُّها كلماتٌ لاتينيّةٌ قصيرةٌ بشرطة** — **والمعرّفُ
// `uuid` أو رقمٌ أو مفتاحُ إعدادٍ فيه نقطة.**
func looksLikeID(s string) bool {
	if s == "" {
		return false
	}
	if strings.Count(s, "-") == 4 && len(s) == 36 {
		return true // uuid
	}
	if strings.ContainsAny(s, ".") {
		return true // مفتاحُ إعدادٍ مثل `merchants.commission_percent`
	}
	for _, r := range s {
		if r < 'a' || r > 'z' {
			if r != '-' {
				return true
			}
		}
	}
	return false
}
