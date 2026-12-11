package fininv

// All كلُّ الثوابت — **مرتَّبةً بعوائلها.**
//
// # من أين جاءت الصيغ
//
// **لم تُخترَع صيغةٌ واحدة.** كلُّ علاقةٍ هنا مقروءةٌ من موضعها:
//
//	مستحقُّ المتجر   internal/orders/transitions.go:761  settleMerchant
//	أجرُ السائق      internal/orders/transitions.go:1229 payDriver
//	عمولةُ المندوب   internal/orders/transitions.go:936  settleRep
//	نصيبُ المنصّة    internal/orders/treasury.go:120     creditTreasury
//	العكسُ           internal/orders/transitions.go:1006 reverseCommissions
//	نقدُ السائق      internal/cashbox/cashbox.go:125     applyTx
//	السحب            internal/server/payout_handlers.go:183
//	المصروف          internal/server/expenses_handlers.go:224
//
// **وثلاثةَ عشرَ فحصاً منها كانت في `cmd/moneycheck`** — نُقلت بنصّها
// ومُنحت معرّفاتٍ ونُسبت إلى عوائلها. **ولم يُغيَّر استعلامٌ منها.**
var All = []Check{
	// ═══════════════════════════════════════════════════════════════════
	// FI-01 — سلامةُ مرجعِ الدفتر
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-01.a", Family: FI01, Status: ProvableNow, Ops: true,
		Name: "لا قيدَ بصفر",
		Why:  "قيدٌ بمبلغِ صفرٍ — ضجيجٌ في الكشف بلا معنى",
		SQL:  `SELECT id, user_id, kind FROM wallet_transactions WHERE amount = 0`,
	},
	{
		ID: "FI-01.b", Family: FI01, Status: ProvableNow, Ops: true,
		Name: "كلُّ قيدٍ له محفظةٌ قائمة",
		Why: "قيدٌ لصاحبٍ بلا محفظةٍ لا يظهر في كشفٍ ولا في رصيد — " +
			"**مالٌ تحرّك ولا أحدَ يراه.**",
		SQL: `
			SELECT t.id, t.user_id::text, t.kind, t.amount
			FROM wallet_transactions t
			LEFT JOIN wallets w ON w.user_id = t.user_id
			WHERE w.user_id IS NULL`,
	},
	{
		ID: "FI-01.c", Family: FI01, Status: ProvableNow, Ops: true,
		Name:  "كلُّ نوعِ قيدٍ له عقد",
		Why:   "نوعٌ في القاعدة بلا عقدٍ في المنظومة — **مالٌ يتحرّك بدلالةٍ لا يعرفها أحد.**",
		Kinds: []string{"*"},
		SQL: `
			SELECT DISTINCT t.kind
			FROM wallet_transactions t
			WHERE t.kind <> ALL (ARRAY[` + contractedKindsSQL + `])`,
	},
	{
		ID: "FI-01.d", Family: FI01, Status: ProvableNow, Ops: true,
		Name: "قيدُ الطلبِ يشير إلى طلبٍ قائم",
		Why: "قيدٌ مرجعُه فارغٌ أو يشير إلى طلبٍ لا وجودَ له — " +
			"**فلا يُعرَف من أين جاء المال ولا كيف يُعكَس.**",
		Flows: []string{"F-14", "F-15"},
		Kinds: []string{"order_payment", "refund", "merchant_earning", "driver_earning", "commission", "tip"},
		SQL: `
			SELECT t.id, t.kind, t.ref, t.amount
			FROM wallet_transactions t
			WHERE t.kind IN ('order_payment','refund','merchant_earning','driver_earning','commission','tip')
			  AND (t.ref = '' OR NOT EXISTS (
					SELECT 1 FROM orders o WHERE o.id::text = t.ref))`,
	},
	{
		ID: "FI-01.e", Family: FI01, Status: ProvableNow, Ops: true,
		Name:  "قيدُ السحبِ يشير إلى طلبِ سحبٍ قائم",
		Why:   "خصمُ سحبٍ بلا طلبٍ يقابله — **مالٌ خرج ولا ورقةَ تسنده.**",
		Flows: []string{"F-24"},
		Kinds: []string{"payout"},
		// **والمرجعُ الفارغُ مسموح** — الإدارةُ تسوّي بيدها بلا طلبٍ
		// (admin_wallet_handlers.go:64 تمرّر مرجعاً فارغاً)، **وذاك بابٌ
		// آخرُ له تدقيقُه.** ونُسأل هنا عمّا ادّعى مرجعاً فكذب.
		SQL: `
			SELECT t.id, t.ref, t.amount
			FROM wallet_transactions t
			WHERE t.kind = 'payout' AND t.ref <> ''
			  AND NOT EXISTS (SELECT 1 FROM payout_requests p WHERE p.id::text = t.ref)`,
	},
	{
		ID: "FI-01.g", Family: FI01, Status: ProvableNow, Ops: true,
		Name: "قيدُ إرجاعِ السحب يشير إلى سحبٍ مرتجعٍ بقيمته",
		Why: "مالٌ رجع إلى محفظةٍ باسم «إرجاع سحب» ولا سحبَ ارتدّ بهذا المبلغ — " +
			"**مالٌ دخل بلا ورقةٍ تسنده.**",
		Flows: []string{"F-24"},
		Kinds: []string{"payout_reversal"},
		SQL: `
			SELECT t.id, t.ref, t.amount
			FROM wallet_transactions t
			WHERE t.kind = 'payout_reversal'
			  AND NOT EXISTS (SELECT 1 FROM payout_requests p
			                   WHERE p.id::text = t.ref AND p.status = 'reversed'
			                     AND p.user_id = t.user_id AND p.amount = t.amount)`,
	},
	{
		ID: "FI-01.f", Family: FI01, Status: ProvableNow, Ops: true,
		Name:      "قيدُ المصروفِ يشير إلى مصروفٍ قائم",
		Why:       "خصمُ خزينةٍ بلا مصروفٍ يسنده — **خسارةٌ بلا سبب.**",
		Flows:     []string{"F-26"},
		Registers: []string{"D5"},
		Kinds:     []string{"operating_expense"},
		SQL: `
			SELECT t.id, t.ref, t.amount
			FROM wallet_transactions t
			WHERE t.kind = 'operating_expense'
			  AND NOT EXISTS (SELECT 1 FROM expenses e WHERE e.id::text = t.ref)`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-02 — مطابقةُ رصيدِ المحفظة
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-02.a", Family: FI02, Status: ProvableNow, Ops: true,
		Name: "رصيدُ المحفظة = مجموعُ حركاتها",
		Why:  "رصيدٌ لا يطابق قيودَه — فكشفُ الحساب يقول غيرَ ما في الجيب",
		// **والصيغةُ مقيسةٌ لا مفترَضة** (wallet.go:251): لا رصيدَ افتتاحيٌّ
		// ولا مُرحَّل — الرصيدُ يبدأ صفراً ويُزاد بكلّ قيد، **فمجموعُ
		// القيود هو الرصيدُ نفسُه.**
		// **والطرفُ هو المحفظة، ومفتاحُها `user_id`** — `XG-43`:
		// **الاسمُ المعروضُ كان مفتاحَ التجميع**، فمتشابها الاسمِ يُدمجان
		// **فيُنذَر على سليمين، وأسوأُ منه أن يستر رصيدٌ بلا قيدٍ واحدٍ
		// خلفَ متشابهٍ سليم.** **والاسمُ يبقى وصفاً في الجواب لا حكماً.**
		SQL: `
			SELECT w.user_id::text, u.full_name, w.balance,
			       COALESCE(SUM(t.amount), 0)::bigint AS مجموع_القيود
			FROM wallets w
			JOIN users u ON u.id = w.user_id
			LEFT JOIN wallet_transactions t ON t.user_id = w.user_id
			GROUP BY w.user_id, u.full_name, w.balance
			HAVING w.balance <> COALESCE(SUM(t.amount), 0)`,
	},
	{
		ID: "FI-02.b", Family: FI02, Status: ProvableNow, Ops: true,
		Name: "لا رصيدَ سالبٌ إلّا الخزينة — أو سلفةٌ لم تُسدَّد",
		Why: "محفظةٌ بالسالب — ومالٌ صُرف ولم يكن موجوداً. **والسلفةُ وحدَها تُجيز السالب** " +
			"(قرارُ المالك ٢٠٢٦-١٠-٢٦) حتّى قدرِ ما بقي منها، **وما بقي منها لا يتجاوز " +
			"مجموعَ السلف المُوافَق عليها لصاحبها.**",
		Kinds: []string{"advance"},
		SQL: `
			SELECT u.full_name, w.balance, w.advance_owed
			FROM wallets w JOIN users u ON u.id = w.user_id
			WHERE NOT w.is_treasury
			  AND (w.balance < -w.advance_owed
			       OR w.advance_owed > COALESCE((SELECT sum(wr.amount) FROM wallet_requests wr
			                                      WHERE wr.user_id = w.user_id AND wr.kind = 'advance'
			                                        AND wr.status = 'approved'), 0))`,
	},
	{
		ID: "FI-02.c", Family: FI02, Status: ProvableNow, Ops: true,
		Name: "للمنصّة خزينةٌ واحدة",
		Why:  "بلا خزينةٍ يُتجاهَل مصروفُ المنصة بصمت — فتقريرُ الخسائر يبقى فارغاً أبداً",
		SQL: `
			SELECT 'عددُ الخزائن' AS الحالة, count(*)::bigint AS العدد
			FROM wallets WHERE is_treasury
			HAVING count(*) <> 1`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-03 — لا خلقَ للمال
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-03.a", Family: FI03, Status: ProvableNow, Ops: true,
		Name: "المكافأةُ والعقوبةُ تخرجان من الخزينةِ وتعودان إليها",
		Why: "مكافأةٌ أُودعت ولم تُخصَم من خزينةٍ — **مالٌ خُلق من عدم.** " +
			"وعقوبةٌ حُصّلت ولم تدخلها — **مالٌ اختفى.**",
		Flows:     []string{"F-21", "F-23"},
		Kinds:     []string{"reward", "penalty"},
		Registers: []string{"XOB-9"},
		// **المرجعُ لا يُطابَق قيداً بقيد** — فارغٌ في العقوبة والقديم، ومنذ ٢٠٢٦-١٠-١٥
		// صفُّ الحافز في المكافأة (لتصنيف الأرباح) ومعرّفُ الزبون في الهديّة —
		// **والمجموعُ الكلّيُّ هو ما يُسأل عنه.**
		// **وتُشترط خزينةٌ**: بلا خزينةٍ تُتخطّى المرآةُ بصمتٍ وليس ذلك خرقاً
		// هنا — **بل هو FI-02.c بعينه، ولا يُنذَر مرّتين على شيءٍ واحد.**
		SQL: `
			SELECT 'مكافآتٌ وعقوباتٌ غيرُ متوازنة' AS الحالة,
			       COALESCE(sum(t.amount), 0)::bigint AS الفرق
			FROM wallet_transactions t
			WHERE t.kind IN ('reward','penalty')
			  AND EXISTS (SELECT 1 FROM wallets WHERE is_treasury)
			HAVING COALESCE(sum(t.amount), 0) <> 0`,
	},
	{
		ID: "FI-03.b", Family: FI03, Status: ProvableNow, Ops: true,
		Name:  "مجاميعُ الطلب متّسقة",
		Why:   "طلبٌ مجموعُه لا يساوي أجزاءَه — فالفاتورةُ تكذب",
		Flows: []string{"F-01"},
		SQL: `
			SELECT number, subtotal, delivery_fee, discount, total
			FROM orders
			WHERE total <> subtotal + delivery_fee - discount`,
	},
	{
		ID: "FI-03.c", Family: FI03, Status: ProvableNow, Ops: true,
		Name:  "الدفعُ يغطّي المجموع",
		Why:   "طلبٌ مدفوعُه لا يساوي مجموعَه — فرقٌ ضائعٌ لا يعرف أحدٌ أين ذهب",
		Flows: []string{"F-01", "F-14"},
		// **والخاصُّ بـ«التوصيل من المحفظة» داخلٌ فيه** (قرارُ المالك ٢٠٢٦-١١-٠٩): الحجزُ يُسوّى
		// فيُكتب `wallet_paid` = الأجرة، والبضاعةُ `cash_due` — فمجموعُهما المجموع. **وسائرُ
		// الخاصّ خارجٌ كما كان** (طلباتٌ قديمةٌ قبل كتابة المدفوع).
		SQL: `
			SELECT number, total, wallet_paid, cash_due
			FROM orders
			WHERE status = 'delivered'
			  AND (kind <> 'custom' OR wallet_scope = 'delivery')
			  AND wallet_paid + cash_due <> total`,
	},
	{
		ID: "FI-03.e", Family: FI03, Status: ProvableNow, Ops: true,
		Name: "«التوصيل من المحفظة» لا يدفع البضاعة من المحفظة",
		Why: "زبونٌ اختار الأجرةَ وحدَها من محفظته وخُصم منه أو حُجز أكثرُ منها — " +
			"**فدفع البضاعةَ مرّتين: من محفظته ونقداً للكابتن.**",
		Flows: []string{"F-01", "F-14"},
		Kinds: []string{"order_payment"},
		// **والحصّةُ من الدالّة الواحدة** (`orders.WalletPortion`): أجرةُ التوصيل المدفوعةُ ولا
		// تتجاوز المجموع. **والمدفوعُ والمحجوزُ معاً** — العاديُّ يُخصم والخاصُّ يُحجز.
		// **والخاصُّ الذي ينتظر إعادةَ تأكيدٍ بعد الاستلام يُستثنى** — محجوزُه القديمُ قائمٌ
		// بتأكيده حتّى يؤكّد الزبونُ الجديد (FI-11.m).
		SQL: `
			SELECT number, kind, status, wallet_paid, custom_reserved_amount, delivery_fee, total
			FROM orders
			WHERE wallet_scope = 'delivery'
			  AND NOT (kind = 'custom' AND quote_confirmed_version IS DISTINCT FROM quote_version)
			  AND wallet_paid + custom_reserved_amount > GREATEST(LEAST(delivery_fee, total), 0)`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-04 — لا ضياعَ للمال
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-04.a", Family: FI04, Status: ProvableNow, Ops: true,
		Name:  "كلُّ طلبٍ مسلَّمٍ له مستحقُّ متجر",
		Why:   "طلبٌ سُلّم ولم يُقيَّد مستحقُّ متجره — فالمتجرُ لم يُدفع له",
		Flows: []string{"F-12", "F-14"},
		Kinds: []string{"merchant_earning", "merchant_cash_accrued"},
		// **والمتجرُ المُسوّى نقداً مستحقُّه قيدُ احتباسٍ لا قيدُ محفظة**
		// (`merchant_cash_accrued`، تسويةُ ٢٠٢٦-٠٩-٢٧) — كان الفحصُ لا يعرفه، فكلُّ
		// طلبٍ نقديِّ التسوية سُلّم يُقرأ خرقاً. (كشفه قسمُ النقد ٢٠٢٦-١٠-٠٤.)
		// **وتوصيلةُ المتجر لا بضاعةَ فيها فلا مستحقَّ لها** — كانت كلُّ
		// توصيلةٍ مسلَّمةٍ تُقرأ خرقاً. (كشفته الدورةُ الحيّة ٢٠٢٦-١٠-٠٥.)
		SQL: `
			SELECT o.number, o.total, o.status
			FROM orders o
			WHERE o.status = 'delivered' AND o.kind NOT IN ('custom', 'merchant_delivery')
			  -- **والنموذج ٢ البضاعةُ فيه خارجَ الدفتر** (خطّةُ المال ٢٠٢٦-١١-١٠) — يحرسه FI-17.
			  AND o.money_model = 1
			  AND NOT EXISTS (
				SELECT 1 FROM wallet_transactions t
				WHERE t.ref = o.id::text
				  AND t.kind IN ('merchant_earning', 'merchant_cash_accrued'))`,
	},
	{
		ID: "FI-04.b", Family: FI04, Status: ProvableNow, Ops: true,
		Name:  "كلُّ طلبٍ من المحفظة له خصمٌ مقابل",
		Why:   "طلبٌ دُفع من المحفظة ولم يُخصم — فالزبونُ أخذ بلا مقابل",
		Flows: []string{"F-01", "F-14"},
		Kinds: []string{"order_payment"},
		SQL: `
			SELECT o.number, o.wallet_paid
			FROM orders o
			WHERE o.wallet_paid > 0 AND o.status = 'delivered'
			  AND NOT EXISTS (
				SELECT 1 FROM wallet_transactions t
				WHERE t.ref = o.id::text AND t.kind = 'order_payment')`,
	},
	{
		ID: "FI-04.c", Family: FI04, Status: ProvableNow, Ops: true,
		Name:  "كلُّ سحبٍ مدفوعٍ له خصم",
		Why:   "سحبٌ حالتُه «مدفوع» ولا خصمَ له — فالمالُ خرج من الورق لا من المحفظة",
		Flows: []string{"F-24"},
		Kinds: []string{"payout"},
		SQL: `
			SELECT p.amount, u.full_name
			FROM payout_requests p JOIN users u ON u.id = p.user_id
			WHERE p.status = 'paid'
			  AND NOT EXISTS (
				SELECT 1 FROM wallet_transactions t
				WHERE t.ref = p.id::text AND t.kind = 'payout')`,
	},
	{
		ID: "FI-04.d", Family: FI04, Status: ProvableNow, Ops: true,
		Name: "كلُّ مصروفٍ قائمٍ له خصمُ خزينة",
		Why: "مصروفٌ سُجّل ولم يُخصَم من الخزينة — **فتقريرُ الأرباح يقول ربحاً " +
			"لم يقع.** وهذا وجهُ D5 الذي يُثبَت بلا حقنِ عطل.",
		Flows:     []string{"F-26"},
		Registers: []string{"D5"},
		Kinds:     []string{"operating_expense"},
		SQL: `
			SELECT e.id::text, e.amount, e.spent_at
			FROM expenses e
			WHERE e.voided_at IS NULL
			  AND EXISTS (SELECT 1 FROM wallets WHERE is_treasury)
			  AND NOT EXISTS (
				SELECT 1 FROM wallet_transactions t
				WHERE t.ref = e.id::text AND t.kind = 'operating_expense' AND t.amount < 0)`,
	},
	{
		ID: "FI-04.e", Family: FI04, Status: ProvableNow, Ops: true,
		Name: "المصروفُ المُلغى يتوازن إلى صفر",
		Why: "مصروفٌ أُلغي وبقي خصمُه — **خسارةٌ دائمةٌ لعمليّةٍ رُجع عنها.** " +
			"(handleVoidExpense يقيّد الردَّ بالنوع نفسِه والمرجع نفسِه.)",
		Flows:     []string{"F-26"},
		Registers: []string{"D5"},
		Kinds:     []string{"operating_expense"},
		SQL: `
			SELECT e.id::text, e.amount, COALESCE(sum(t.amount), 0)::bigint AS صافي_القيود
			FROM expenses e
			LEFT JOIN wallet_transactions t
			       ON t.ref = e.id::text AND t.kind = 'operating_expense'
			WHERE e.voided_at IS NOT NULL
			  AND EXISTS (SELECT 1 FROM wallets WHERE is_treasury)
			GROUP BY e.id, e.amount
			HAVING COALESCE(sum(t.amount), 0) <> 0`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-05 — أثرٌ ماليٌّ مرّةً واحدةً بالضبط
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-05.a", Family: FI05, Status: ProvableNow, Ops: true,
		Name: "لا تعويضَ مكرَّرٌ لمستحقٍّ عن طلب",
		// **والوحدةُ (طلب، مستحقّ) لا (طلب) وحدَه**: طلبٌ حُظر عند المتجر يعود
		// إلى `accepted` ويُعاد توزيعُه (`merchant_blocked.go`)، **فسائقٌ ثانٍ
		// يقود مشوارَه ويُحظَر يستحقُّ تعويضَه** — سطران بمرجعٍ واحدٍ لسائقَين
		// حقٌّ لا خطأ. **والخطأُ أن يُعوَّض السائقُ نفسُه مرّتين** عن الطلب
		// نفسِه (يمنعه حارسُ الباب اليدويّ `driver_already_compensated` — وهو
		// بابُ التعويض الوحيدُ منذ ٢٠٢٦-١٠-٠٢)، وهو ما يمسكه هذا الثابت.
		Why:   "المستحقُّ عُوِّض عن الطلب نفسِه أكثرَ من مرّة — تكرارٌ ماليّ",
		Flows: []string{"F-16"},
		Kinds: []string{"compensation"},
		SQL: `
			SELECT t.ref, t.user_id, count(*)::bigint AS مرّات
			FROM wallet_transactions t
			WHERE t.kind = 'compensation' AND t.ref <> ''
			GROUP BY t.ref, t.user_id HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.b", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا تعويضَ شكوى مكرَّر",
		Why:   "شكوى عُوِّضت أكثرَ من مرّة — وهو ما أُصلح ٢٠٢٦-٠٨-٠٧",
		Flows: []string{"F-31"},
		Kinds: []string{"compensation"},
		SQL: `
			SELECT tk.number, count(*)::bigint AS مرّات
			FROM tickets tk
			JOIN wallet_transactions t ON t.ref = tk.id::text AND t.kind = 'compensation'
			GROUP BY tk.number HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.c", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا مستحقَّ متجرٍ مكرَّر",
		Why:   "طلبٌ قُيّد مستحقُّه مرّتين — فالمتجرُ قُبض له ضِعف",
		Flows: []string{"F-12"},
		Kinds: []string{"merchant_earning"},
		// **والسالبُ لا يُعَدّ** — العكسُ واقتطاعُ الدَّين يكتبان بالنوع نفسِه
		// والمرجع نفسِه (transitions.go:1089 و:923)، **والسؤالُ عن استحقاقٍ
		// قُيّد مرّتين لا عن قيدٍ ثانٍ يُنقص.**
		// **وقيدُ تصحيحٍ بتعديل الطلب بعد الاستلام ليس تكراراً** (٢٠٢٦-١١-٠٣) — يُعرف بسطره
		// في merchant_settlement_adjustments، **ويحرسه FI-14.h بمقداره.**
		//
		// **والمسموحُ قيدٌ لكلّ صفِّ تسويةٍ محفظيٍّ للمالك في الطلب** (الطلبُ من عدّة متاجر،
		// موافقةُ المالك Q2 ٢٠٢٦-١١-٠٦): متجران لمالكٍ واحدٍ يكتبان قيدين حقّاً. **وطلبٌ له صفوفٌ
		// ولا صفَّ محفظيّاً للمالك فيه** — فقيدُه الموجبُ مالٌ فوق ما سُوّي (نقداً أو لا شيء).
		// **والطلبُ التراثيُّ بلا صفوفٍ يبقى على قيدٍ واحد.**
		SQL: `
			WITH e AS (
				SELECT t.ref, t.user_id, count(*) AS n
				FROM wallet_transactions t
				WHERE t.kind = 'merchant_earning' AND t.amount > 0
				  AND NOT EXISTS (SELECT 1 FROM merchant_settlement_adjustments a
				                  WHERE a.earning_tx_id = t.id)
				GROUP BY t.ref, t.user_id
			), s AS (
				SELECT ms.order_id::text AS ref, ms.owner_user_id AS user_id,
				       count(*) FILTER (WHERE ms.method = 'wallet') AS n
				FROM merchant_settlements ms
				GROUP BY ms.order_id, ms.owner_user_id
			), so AS (
				SELECT DISTINCT ms.order_id::text AS ref FROM merchant_settlements ms
			)
			SELECT e.ref, e.user_id::text, e.n::bigint AS مرّات,
			       (CASE WHEN so.ref IS NULL THEN 1 ELSE COALESCE(s.n, 0) END)::bigint AS المسموح
			FROM e
			LEFT JOIN s ON s.ref = e.ref AND s.user_id = e.user_id
			LEFT JOIN so ON so.ref = e.ref
			WHERE e.n > CASE WHEN so.ref IS NULL THEN 1 ELSE COALESCE(s.n, 0) END`,
	},
	{
		ID: "FI-05.d", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا خصمَ سحبٍ مكرَّر",
		Why:   "طلبُ سحبٍ خُصم مرّتين — **والسائقُ دفع ثمنَ سحبٍ واحدٍ مرّتين.**",
		Flows: []string{"F-24"},
		Kinds: []string{"payout"},
		SQL: `
			SELECT t.ref, count(*)::bigint AS مرّات
			FROM wallet_transactions t
			WHERE t.kind = 'payout' AND t.ref <> ''
			GROUP BY t.ref HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.k", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا إرجاعَ سحبٍ مكرَّر",
		Why:   "سحبٌ ارتدّ فرجع مالُه مرّتين — **وصاحبُه قبض ضعفَ ما خرج منه.**",
		Flows: []string{"F-24"},
		Kinds: []string{"payout_reversal"},
		SQL: `
			SELECT t.ref, count(*)::bigint AS مرّات
			FROM wallet_transactions t
			WHERE t.kind = 'payout_reversal'
			GROUP BY t.ref HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.e", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا عمولةَ مندوبٍ مكرَّرةٌ لطلب",
		Why:   "طلبٌ دفع عمولتَه مرّتين — **والمنصّةُ خسرت ضعفَ ما قرّرت.**",
		Flows: []string{"F-23"},
		Kinds: []string{"commission"},
		// **لكلّ (طلب، مندوب)** — طلبٌ بعدّة محطّات يكتب عمولةً لكلّ مندوبٍ من متاجره
		// (قرارُ المالك ٢٠٢٦-١١-٠٦، ٢أ). **ومندوبٌ واحدٌ لمتجرين يأخذ سطراً واحداً.**
		SQL: `
			SELECT t.ref, count(*)::bigint AS مرّات
			FROM wallet_transactions t
			WHERE t.kind = 'commission' AND t.ref <> '' AND t.amount > 0
			GROUP BY t.ref, t.user_id HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.f", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا أجرَ سائقٍ مكرَّرٌ لطلب",
		Why:   "طلبٌ دُفع أجرُه مرّتين — **والخزينةُ خسرت أجرةً بلا توصيل.**",
		Flows: []string{"F-14"},
		Kinds: []string{"driver_earning"},
		SQL: `
			SELECT t.ref, count(*)::bigint AS مرّات
			FROM wallet_transactions t
			WHERE t.kind = 'driver_earning' AND t.ref <> '' AND t.amount > 0
			GROUP BY t.ref HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.g", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا استردادَ مكرَّرٌ لطلب",
		Why:   "طلبٌ رُدَّ ثمنُه مرّتين — **والزبونُ قبض ضعفَ ما دفع.**",
		Flows: []string{"F-15"},
		Kinds: []string{"refund"},
		// **والطلبُ العاديُّ يُسأل عن المقدار لا عن العدد** (موافقةُ المالك Q2 ٢٠٢٦-١١-٠٦):
		// صنفٌ غيرُ متوفّرٍ أو متجرٌ أُزيل أو تعديلٌ يردّ جزءاً، ثمّ إلغاءٌ يردّ الباقي — كلُّها
		// `refund` بمرجع الطلب ولا علامةَ تفرّقها. **فالخرقُ أن يُردّ أكثرُ ممّا دُفع من المحفظة**،
		// ومعه النقدُ إن استُرجع الطلبُ بعد التسليم (transitions.go: يُردّ المحفظةُ + `cash_due`).
		// **وغيرُ العاديّ على العدّ كما كان** — استردادُ التوصيلة يضيف نقداً قُبض عند الاستلام
		// (merchant_delivery_money.go).
		SQL: `
			SELECT t.ref, count(*)::bigint AS مرّات, sum(t.amount)::bigint AS المردود
			FROM wallet_transactions t
			LEFT JOIN orders o ON o.id::text = t.ref
			WHERE t.kind = 'refund' AND t.ref <> ''
			GROUP BY t.ref, o.kind, o.status, o.cash_due, o.party_fee_paid_by
			-- **والتوصيلةُ التي دفع مستلمُها أجرتَها من محفظته بالمقدار كذلك** (orders/party_fee.go):
			-- تعديلُ المكتب يردّ نقصاً ثمّ الإلغاءُ يردّ الباقي — سطران حقٌّ لا خطأ.
			HAVING CASE WHEN o.kind = 'standard' OR o.party_fee_paid_by IS NOT NULL THEN
			         sum(t.amount) > COALESCE((SELECT -sum(p.amount) FROM wallet_transactions p
			                                   WHERE p.ref = t.ref AND p.kind = 'order_payment'), 0)
			                       + CASE WHEN o.status = 'refunded' THEN o.cash_due ELSE 0 END
			       ELSE count(*) > 1 END`,
	},
	{
		ID: "FI-05.h", Family: FI05, Status: ProvableNow, Ops: true,
		Name: "لا مكافأةَ هدفٍ مكرَّرةٌ في مرحلةٍ واحدة",
		Why: "مكافأةُ مرحلةٍ صُرفت مرّتين — **والفهرسُ الفريد " +
			"(0089_target_reward.sql:35) يمنعها، وهذا يثبت أنّه يعمل.**",
		Flows: []string{"F-21"},
		Kinds: []string{"reward"},
		SQL: `
			SELECT user_id::text, period, count(*)::bigint AS مرّات
			FROM incentives
			WHERE for_target AND period IS NOT NULL
			GROUP BY user_id, period HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.i", Family: FI05, Status: ProvableNow, Ops: true,
		Name:  "لا تحصيلَ نقدٍ مكرَّرٌ لطلب",
		Why:   "طلبٌ حُصّل نقدُه مرّتين — **وصندوقُ السائق يحمل ضِعفَ ما قبض.**",
		Flows: []string{"F-14", "F-27"},
		// **مرّةً لكلّ كابتن** (قرارُ المالك ٢٠٢٦-١٢-١١): طلبٌ انتقل بعد الاستلام في النموذج ٢ له سطرا
		// تحصيل — عمولةُ مَن دفع للمتجر، وأجرةُ من سلّم. والمكرَّرُ سطران للكابتن نفسِه.
		SQL: `
			SELECT e.ref, e.driver_id::text, count(*)::bigint AS مرّات
			FROM driver_cash_entries e
			WHERE e.kind = 'order_collection' AND e.ref <> ''
			GROUP BY e.ref, e.driver_id HAVING count(*) > 1`,
	},
	{
		ID: "FI-05.m", Family: FI05, Status: ProvableNow, Ops: true,
		Name: "شحن شام كاش المقبول: قيد واحد بالمحفظة وحركة وحدة بالسجلّ",
		Why: "شحن انقبل بلا قيد أو بقيدين، أو بلا حركة داخلة بسجلّ شام كاش، أو طلب مو مقبول إلو أثر — " +
			"**مال بمحفظة زبون ما دخل حساب المنصة، أو دخل ومحفظته ما زادت** (قرار المالك ٢٠٢٦-١١-٢٥).",
		Kinds: []string{"topup"},
		SQL: `
			SELECT t.id::text, t.status, t.amount,
			       (SELECT count(*) FROM wallet_transactions w
			         WHERE w.kind = 'topup' AND w.ref = t.id::text)::bigint AS القيود,
			       (SELECT count(*) FROM shamcash_movements m
			         WHERE m.kind = 'customer_topup' AND m.topup_id = t.id)::bigint AS الحركات
			FROM shamcash_topups t
			WHERE (t.status = 'approved' AND (
			         (SELECT count(*) FROM wallet_transactions w
			           WHERE w.kind = 'topup' AND w.ref = t.id::text) <> 1
			      OR NOT EXISTS (SELECT 1 FROM wallet_transactions w
			           WHERE w.kind = 'topup' AND w.ref = t.id::text
			             AND w.amount = t.amount AND w.user_id = t.user_id)
			      OR (SELECT count(*) FROM shamcash_movements m
			           WHERE m.kind = 'customer_topup' AND m.topup_id = t.id) <> 1
			      OR NOT EXISTS (SELECT 1 FROM shamcash_movements m
			           WHERE m.kind = 'customer_topup' AND m.topup_id = t.id
			             AND m.amount = t.amount AND m.currency = 'SYP' AND m.voided_at IS NULL)))
			   OR (t.status <> 'approved' AND (
			         EXISTS (SELECT 1 FROM wallet_transactions w WHERE w.kind = 'topup' AND w.ref = t.id::text)
			      OR EXISTS (SELECT 1 FROM shamcash_movements m WHERE m.topup_id = t.id)))`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-06 — حفظُ اقتصاد الطلب
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-06.a", Family: FI06, Status: ProvableNow, Ops: true,
		Name: "صافي دفترِ الطلب = نقدُ السائق منه",
		Why: "**قانونُ الحفظ الأكبر.** كلُّ ما دخل الدفترَ باسم هذا الطلب " +
			"وخرج منه يجب أن يساوي بالضبط النقدَ الذي بيد السائق عنه — " +
			"**فما زاد مالٌ خُلق، وما نقص مالٌ ضاع.**",
		Flows: []string{"F-01", "F-12", "F-14", "F-15", "F-16"},
		// # الاشتقاق — **ولا صيغةَ مخترَعة**
		//
		// قيودُ طلبٍ مسلَّم: الزبونُ سالبُ المدفوع من المحفظة · المتجرُ
		// مستحقُّه · السائقُ أجرتُه · المندوبُ عمولتُه · والخزينةُ
		// المدفوعُ ناقص المسترجَع ناقص أنصبةِ الأطراف (treasury.go:146).
		// فالمجموع:
		//
		//	−wp + الأطراف + (wp + نقد − 0 − الأطراف) = النقد
		//
		// **والاستردادُ لا يكسرها**: creditTreasury تُعيد الحسابَ بعد
		// العكس فتقرأ ما بقي مقيَّداً، والمجموعُ يبقى النقدَ نفسَه.
		// **والطلبُ الخاصُّ**: خصمٌ ثمّ إيداعٌ بالمقدار نفسِه ⇒ صفرٌ،
		// ونقدُه صفر.
		//
		// **و«لدي توصيلة» تقرأ نقدَها من الصندوق** (قرارُ المالك ٢٠٢٦-١٠-١٥): «أنا نقداً»
		// يُقيَّد عند الاستلام، **والخزينةُ تحسب ما قُبض فعلاً لا ما يعد به `cash_due`**
		// (`creditTreasury`) — فتوصيلةٌ فشلت بعد الاستلام بذنب المستلِم تحفظ معادلتَها:
		// أجرُ السائق + حصّةُ المنصّة = النقدُ الذي في صندوقه.
		// **وبغير ذنبه يُردّ نقدُه** (قرارُ المالك ٢٠٢٦-١٠-٢٧): سطرُ `recipient_cash_returned`
		// يُنقص النقدَ، والخزينةُ تطرحه من المقبوض — فالطرفان صفر.
		//
		// **وتُشترط خزينة**: بلا خزينةٍ لا يُقيَّد نصيبُ المنصّة أصلاً
		// (treasuryOn تردّ فارغاً) — فالسؤالُ لا معنى له، **وهو FI-02.c.**
		SQL: `
			SELECT o.number, o.status,
			       COALESCE(l.net, 0)::bigint  AS صافي_الدفتر,
			       COALESCE(c.cash, 0)::bigint AS نقدُ_الصندوق
			FROM orders o
			-- **وثمنُ بضاعة المشتريات خارجَ الدفتر** (٢٠٢٦-١٠-١٣) — نقدُ المكتب يعود إليه.
			--
			-- **وصار الصندوقُ لا يقبضه أصلاً** (قرارُ المالك ٢٠٢٦-١٠-١٥): ما دفعه السائقُ للمتجر
			-- (custom_store_paid) يُطرح من المقبوض أو يُردّ سلفةً، **فلا يُطرح هنا ثانيةً.**
			-- والطلباتُ القديمةُ بلا العمود قبض صندوقُها المجموعَ كلَّه — فيُطرح الثمنُ كما كان.
			CROSS JOIN LATERAL (
				SELECT CASE WHEN o.kind = 'custom' AND o.custom_mode = 'purchase'
				             AND o.custom_store_paid IS NULL
				            THEN COALESCE(o.custom_goods_amount, 0) ELSE 0 END AS goods
			) g
			LEFT JOIN LATERAL (
				-- **وقيدُ الدفع النقديّ من الدرج تسويةُ التزامٍ لا توزيعُ طلب** —
				-- ينقل نقداً من الاحتباس إلى المتجر خارجَ معادلة «التوزيع = نقدُ
				-- السائق». يحرسه FI-14.f (المدفوعُ = المستحقُّ) وFI-14.a
				-- (الاحتباس = القائم)، فيُستثنى هنا كي لا يُقرأ خرقاً.
				--
				-- **إلّا ما دفعه السائقُ عند الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٥):
				-- خرج من نقد الطلب نفسِه، **فصندوقُه يقبض الباقي وحدَه** — فيُحسب.
				SELECT sum(t.amount) AS net FROM wallet_transactions t
				WHERE t.ref = o.id::text
				  AND (t.kind <> 'merchant_cash_paid'
				       OR EXISTS (SELECT 1 FROM merchant_settlements ms
				                  WHERE ms.paid_tx_id = t.id AND ms.paid_via = 'driver')
				       -- **وعمولةٌ محيت أخذها المتجرُ من السائق** (٢٠٢٦-١٠-٢٦) — من نقد الطلب كذلك.
				       OR EXISTS (SELECT 1 FROM merchant_settlements ms
				                  WHERE ms.waived_paid_tx_id = t.id)
				       -- **وفرقُ حقّ المتجر بتعديل الطلب** (٢٠٢٦-١١-٠٣) — دفعه السائقُ أو ردّه المتجرُ له.
				       OR EXISTS (SELECT 1 FROM merchant_settlement_adjustments a
				                  WHERE a.paid_tx_id = t.id AND a.paid_via = 'driver'))
			) l ON true
			-- **وسطرُ «ما استلمت العمولة» يُنقص نقدَ الطلب في صندوقه** (قرارُ المالك ٢٠٢٦-١٠-٢٦):
			-- المتجرُ أخذها منه فلم تبقَ بيده — ومقابلُها في الدفتر دفعُها للمتجر وعكسُ الخزينة.
			-- **وكذا نقدُ المستلِم المردودُ له** في «إحضار» فشلت بغير ذنبه (٢٠٢٦-١٠-٢٧).
			LEFT JOIN LATERAL (
				SELECT sum(e.amount) AS cash FROM driver_cash_entries e
				WHERE e.ref = o.id::text
				  AND e.kind IN ('order_collection', 'commission_waived', 'recipient_cash_returned',
				                 'collection_reversed', 'store_commission_fix',
				                 -- **وأجرُ الكابتن اليوميّ بقي بجيبه** (٢٠٢٦-١٢-٠٧) — يقابله driver_fee_cash بالدفتر.
				                 'driver_fee_kept')
			) c ON true
			-- **وما لم يغطّه نقدُ الزبون سلفةٌ ردّها المكتبُ من الدرج** (advance_return)
			-- — فالنقدُ المقابلُ للدفتر = المحصَّلُ ناقصَها.
			-- **وتصحيحُ تسليمٍ سُجّل خطأً** (قرارُ المالك ٢٠٢٦-١٠-٢٨): يُعكَس التحصيلُ في الصندوق
			-- (collection_reversed)، ويردّ الدرجُ باقيَ السلفة وما سلّمه السائقُ عنه (undelivered_return).
			LEFT JOIN LATERAL (
				SELECT sum(oc.amount) AS adv FROM office_cash_entries oc
				WHERE oc.ref = o.id::text AND oc.source IN ('advance_return', 'undelivered_return')
			) a ON true
			-- **وطلبٌ في الطريق دفع سائقُه للمتجر ولم يُختم بعد** — المدفوعُ سلفةٌ
			-- قائمةٌ بيده لا نقدٌ محصَّل؛ تُحسم عند الختام (تحصيلٌ أو ردُّ سلفة).
			LEFT JOIN LATERAL (
				SELECT -sum(x.amount) AS paid FROM (
					SELECT t.amount FROM merchant_settlements ms
					JOIN wallet_transactions t ON t.id = ms.paid_tx_id
					WHERE ms.order_id = o.id AND ms.paid_via = 'driver'
					UNION ALL
					SELECT t.amount FROM merchant_settlement_adjustments a
					JOIN wallet_transactions t ON t.id = a.paid_tx_id
					WHERE a.order_id = o.id AND a.paid_via = 'driver'
				) x
				WHERE o.status NOT IN ('delivered', 'refunded', 'failed', 'cancelled', 'rejected')
			) d ON true
			WHERE EXISTS (SELECT 1 FROM wallets WHERE is_treasury)
			  -- **والنموذج ٢ له صيغتُه الأبسط** (FI-17.e) — لا سلفةَ ولا بضاعةَ فيه.
			  AND o.money_model = 1
			  AND EXISTS (SELECT 1 FROM wallet_transactions p
			              WHERE p.ref = o.id::text AND p.kind = 'platform_profit')
			  AND COALESCE(l.net, 0) <> COALESCE(c.cash, 0) - COALESCE(a.adv, 0)
			                            - COALESCE(d.paid, 0) - g.goods`,
	},
	{
		ID: "FI-06.d", Family: FI06, Status: ProvableNow, Ops: true,
		Name: "الطلبُ قبل المحاسبة يحمل خصمَه وحدَه",
		Why: "**قرينةُ FI-06.a للمرحلة السابقة.** طلبٌ لم تُحاسِبه الخزينةُ " +
			"بعدُ يجب ألّا يحمل في الدفتر إلّا خصمَ محفظةِ الزبون — " +
			"**فأيُّ قيدٍ آخرَ هناك مالٌ تحرّك قبل أن يستحقّ أحدٌ شيئاً.**",
		Flows: []string{"F-01", "F-07"},
		// # لماذا مرحلتان لا ثابتٌ واحد
		//
		// **الخزينةُ لا تُحاسِب قبل الاستلام** (`settle` تناديها من
		// `StPickedUp` فصاعداً)، **فالمالُ المدفوعُ مسبقاً محبوسٌ ولم
		// يُنسَب بعد.** وصيغةُ `net = cash` تعطي عندئذٍ `−wallet_paid ≠ 0`
		// **وهو الصوابُ لا خرق.**
		//
		// **فقُسمت الحياةُ بموضع المحاسبة**: ما قبلَها له ثابتُه، وما بعدها
		// له ثابتُه. **وهذا أقوى من ثابتٍ واحدٍ يستثني نصفَ الطلبات.**
		SQL: `
			SELECT o.number, o.status, o.wallet_paid,
			       COALESCE(l.net, 0)::bigint AS صافي_الدفتر
			FROM orders o
			LEFT JOIN LATERAL (
				-- **واسترجاعُ طلبٍ انتهى قبل الاستلام يُجمَع مع خصمه** — فصافيه صفر
				-- (الحالةُ تحت)، **وغيابُه يُقرأ خرقاً**: زبونٌ لم يُردّ له مالُه.
				SELECT sum(t.amount) AS net FROM wallet_transactions t
				WHERE t.ref = o.id::text
			) l ON true
			WHERE NOT EXISTS (SELECT 1 FROM wallet_transactions p
			                  WHERE p.ref = o.id::text AND p.kind = 'platform_profit')
			  -- **وطلبٌ بلغ موضعَ المحاسبة محاسَبٌ ولو بلا قيدِ ربح** (٢٠٢٦-١٠-١٥):
			  -- creditTreasury لا تكتب فرقاً صفريّاً — **فمشترياتٌ سُلّمت بلا ربحٍ
			  -- للمنصّة لا قيدَ لها، وكانت تُقرأ «قبل المحاسبة» فخرقاً.** والعلامةُ
			  -- حالُه: سُلّم أو استُرجع، أو انتهى بعد الاستلام (لحظةُ ختامه في
			  -- order_events). **وما قبل الاستلام يبقى على صرامته.**
			  AND o.status NOT IN ('delivered', 'refunded')
			  AND NOT (o.status IN ('failed', 'cancelled') AND EXISTS (
			        SELECT 1 FROM order_events ev
			        WHERE ev.order_id = o.id AND ev.to_status = o.status
			          AND ev.from_status IN ('picked_up', 'on_the_way', 'at_dropoff')))
			  -- **والمنتهي قبل المحاسبة يُستردّ له خصمُه** فصافيه صفر — وعمودُ wallet_paid
			  -- يبقى شاهداً على ما دُفع. (كشفته الدورةُ الحيّة ٢٠٢٦-١٠-٠٥: كلُّ إلغاءٍ
			  -- سليمٍ من المحفظة كان يُقرأ خرقاً.)
			  AND COALESCE(l.net, 0) <> CASE
			        WHEN o.status IN ('cancelled', 'rejected', 'failed', 'refunded') THEN 0
			        ELSE -o.wallet_paid END`,
	},
	{
		ID: "FI-06.b", Family: FI06, Status: ProvableNow, Ops: true,
		Name: "عمولةُ المنصّة = المقيَّدُ على الطلب",
		Why: "العمودُ platform_commission تقرؤه التقاريرُ ويحسب منه settleRep " +
			"— **ورقمٌ فيه لا يطابق ما قُيّد يجعل عمولةَ المندوب تُبنى على وهم.**",
		Flows: []string{"F-14", "F-23"},
		// **الصيغةُ من settleMerchant:822**: العمولةُ مجموعُ نسبةِ كلّ متجرٍ
		// من كلفته، **ثمّ تُكتب في العمود.** والمستحقُّ المقيَّدُ = الكلفةُ
		// ناقص العمولة، فالعمولةُ = الكلفةُ ناقص المستحقِّ الموجبِ المقيَّد.
		//
		// **وطلبٌ له صفوفُ تسويةٍ يُقرأ مستحقُّه من صفوفه** (الطلبُ من عدّة متاجر، موافقةُ المالك Q2
		// ٢٠٢٦-١١-٠٦): متجرٌ بالمحفظة مستحقُّه `merchant_earning` ومتجرٌ بالنقد مستحقُّه
		// `merchant_cash_accrued` — **والمستحقُّ = قيدُ الصفّ الموصولُ به** (`earning_tx_id` أو
		// `accrued_tx_id`)، أي المقدارُ الأصليُّ قبل اقتطاع الدَّين (القيدُ السالبُ لا يُحسب).
		// **وقيدا المحو موصولان بـ`waived_*_tx_id` فلا يدخلان**، والمحوُّ يُقرأ من عموده:
		// `platform_commission + commission_waived = الكلفة − المستحقّ − التصحيح` (التصحيحُ للطريقتين).
		// **وطلبٌ بلا صفوفٍ (تراثيّ) على القاعدة القديمة.**
		SQL: `
			SELECT o.number, o.platform_commission, o.commission_waived,
			       (COALESCE(k.cost, 0) - CASE WHEN s.n > 0 THEN COALESCE(s.due, 0) ELSE COALESCE(m.due, 0) END
			                            - COALESCE(j.adj, 0))::bigint AS المحسوبة
			FROM orders o
			LEFT JOIN LATERAL (
				SELECT sum(oi.merchant_price * oi.qty) AS cost
				FROM order_items oi WHERE oi.order_id = o.id
			) k ON true
			LEFT JOIN LATERAL (
				-- **وصفُّ السجلّ في النموذج ٢ (off_ledger) مستحقُّه مبلغُه** — لا قيدَ له.
				SELECT count(*) AS n, sum(CASE WHEN ms.off_ledger THEN ms.amount
				                              ELSE COALESCE(te.amount, 0) + COALESCE(ta.amount, 0) END) AS due
				FROM merchant_settlements ms
				LEFT JOIN wallet_transactions te ON te.id = ms.earning_tx_id
				LEFT JOIN wallet_transactions ta ON ta.id = ms.accrued_tx_id
				WHERE ms.order_id = o.id
			) s ON true
			-- **والمستحقُّ التراثيُّ بلا قيود التصحيح، ثمّ التصحيحُ بمقداره** (تعديلُ الطلب بعد الاستلام،
			-- ٢٠٢٦-١١-٠٣): قيدُ النقص سالبٌ، وما لم يكفِه رصيدُ المتجر دينٌ لا قيد — فيُقرأ الفرقُ
			-- من سطر التصحيح لا من الدفتر.
			LEFT JOIN LATERAL (
				SELECT sum(t.amount) AS due FROM wallet_transactions t
				WHERE t.ref = o.id::text AND t.kind = 'merchant_earning' AND t.amount > 0
				  AND NOT EXISTS (SELECT 1 FROM merchant_settlement_adjustments a
				                  WHERE a.earning_tx_id = t.id)
			) m ON true
			LEFT JOIN LATERAL (
				SELECT sum(a.delta) AS adj FROM merchant_settlement_adjustments a
				WHERE a.order_id = o.id
			) j ON true
			WHERE o.status = 'delivered' AND o.kind <> 'custom'
			  AND CASE WHEN s.n > 0 THEN
			        o.platform_commission + o.commission_waived
			          <> COALESCE(k.cost, 0) - COALESCE(s.due, 0) - COALESCE(j.adj, 0)
			      ELSE COALESCE(m.due, 0) > 0
			        AND o.platform_commission <> COALESCE(k.cost, 0) - COALESCE(m.due, 0) - COALESCE(j.adj, 0)
			      END`,
	},
	{
		ID: "FI-06.c", Family: FI06, Status: ProvableNow, Ops: true,
		Name:  "أجرُ السائقِ المقيَّد = أجرُ السائقِ المعتمَد",
		Why:   "أجرٌ يخالف الأجرَ المحفوظَ في الطلب — **والسائقُ قبض غيرَ ما اتُّفق.**",
		Flows: []string{"F-14"},
		Kinds: []string{"driver_earning"},
		// payDriver يقيّد `driver_fee` — **أجرَ السائقِ المعتمَدَ المحفوظَ في
		// العمود لحظةَ الإنشاء، لا `delivery_fee`** (ما يدفعه الزبون؛ قد يصفّره
		// عرضُ «توصيلٍ مجّانيّ»). **فالطلبُ المجّانيُّ سائقُه يقبض أجرَه كاملاً
		// والخزينةُ تموّله** (٢٠٢٦-٠٩-٢٧) — والمقارنةُ إذن مع `driver_fee`.
		//
		// **وسطرُ اقتطاع الدين ليس أجراً** (قرارُ المالك ٢٠٢٦-١٠-١٥): `offsetDriverDebt`
		// يكتب `driver_earning` سالباً بمرجع الطلب ويوصله بسطر تسوية — **فيُستثنى**،
		// والأجرُ المعتمَدُ يبقى ما قُيّد له.
		//
		// **وطلبٌ سُجّل تسليمُه خطأً ثمّ صُحّح إلى «ملغى»** (قرارُ المالك ٢٠٢٦-١٠-٢٨): أجرُه يُعكَس —
		// **فالباقي منه = ما صار ديناً على السائق** (`undelivered_order`) لأنّ متاحَه لم يحتمله.
		SQL: `
			SELECT o.number, o.driver_fee, sum(t.amount)::bigint AS المقيَّد
			FROM orders o
			JOIN wallet_transactions t
			  ON t.ref = o.id::text AND t.kind = 'driver_earning'
			 AND NOT EXISTS (SELECT 1 FROM obligation_settlements s WHERE s.ledger_tx_id = t.id)
			WHERE o.kind <> 'custom'
			GROUP BY o.id, o.number, o.driver_fee, o.status
			HAVING sum(t.amount) <> CASE WHEN o.status = 'cancelled'
			         THEN COALESCE((SELECT sum(f.amount) FROM financial_obligations f
			                         WHERE f.order_id = o.id AND f.party_kind = 'driver'
			                           AND f.cause = 'undelivered_order'), 0)
			         ELSE o.driver_fee END`,
	},
	{
		ID: "FI-06.e", Family: FI06, Status: ProvableNow, Ops: true,
		Name: "طلبُ الواتساب لا يحرّك إلّا الأجرة — وعمولةَ متجرنا",
		Why: "**ثمنُ بضاعته خارجَ الدفتر** (قرارُ المالك ٢٠٢٦-١١-٠٥): السائقُ يدفعه للمتجر ويقبضه " +
			"من المستلِم. **فقيدٌ آخرُ عليه — مستحقُّ متجرٍ أو دفعُ محفظةٍ أو استرجاع — مالٌ " +
			"قُيّد لطرفٍ لم يُبَع منه شيء**، ومتجرٌ غيرُ تابعٍ يصير دائناً للمنصّة. " +
			"**إلّا عمولةَ متجرٍ من متاجرنا** (قرارُ المالك ٢٠٢٦-١١-٠٨): خصمُها وردُّها ونصيبُ مندوبه، " +
			"**و`platform_commission` = المخصومُ + الدينُ بسببها** في المسلَّم، وصفرٌ في غيره.",
		Flows: []string{"F-14"},
		Kinds: []string{"driver_earning", "platform_profit", "compensation", "platform_expense",
			"order_payment", "refund", "commission", "driver_fee_cash"},
		// **أجرُ السائق وحصّةُ المنصّة عند التسليم، وتعويضُه ومصروفُه إن فشل بغير ذنبه** — وما
		// سواها خرق. **وتسويةُ متجرٍ عليه خرقٌ كذلك** (لا متجرَ مربوطاً).
		SQL: `
			SELECT o.number, t.kind, t.amount
			FROM orders o
			JOIN wallet_transactions t ON t.ref = o.id::text
			WHERE o.origin = 'whatsapp'
			  AND t.kind NOT IN ('driver_earning', 'platform_profit', 'compensation', 'platform_expense',
			                     -- **وأجرُ الكابتن اليوميّ انصرف كاش** (٢٠٢٦-١٢-٠٧) — من أجره لا ثمنُ بضاعة.
			                     'driver_fee_cash')
			  -- **والمستلِمُ دفع الأجرةَ من محفظته** (قرارُ المالك ٢٠٢٦-١١-٢٨، orders/party_fee.go) — خصمُه
			  -- وردُّه باسمه هو (party_fee_paid_by)، لا ثمنُ بضاعة.
			  AND NOT (o.party_fee_paid_by IS NOT NULL AND t.user_id = o.party_fee_paid_by
			           AND ((t.kind = 'order_payment' AND t.amount < 0) OR (t.kind = 'refund' AND t.amount > 0)))
			  AND NOT (o.pickup_merchant_id IS NOT NULL
			           AND ((t.kind = 'order_payment' AND t.amount < 0)
			             OR (t.kind = 'refund' AND t.amount > 0 AND o.status = 'refunded')
			             -- **ونصيبُ مندوب متجرنا منها** (قرارُ المالك ٢٠٢٦-١١-٠٨) — واقتطاعُ دينه.
			             OR t.kind = 'commission'))
			UNION ALL
			SELECT o.number, 'merchant_settlement', ms.amount
			FROM orders o
			JOIN merchant_settlements ms ON ms.order_id = o.id
			WHERE o.origin = 'whatsapp'
			UNION ALL
			SELECT o.number, 'platform_commission', o.platform_commission
			FROM orders o
			WHERE o.origin = 'whatsapp'
			  -- **والنموذج ٢: العمولةُ عبر الصندوق** (القرار ٢) — ما قبضه فوق نقد الأجرة، لا خصمٌ ولا دين،
			  -- **ويبقى بعد الاسترجاع** (لا شيءَ يُردّ في التطبيق — جوابُ المالك).
			  AND o.platform_commission <> CASE WHEN o.status IN ('delivered', 'refunded') AND o.money_model = 2 THEN
			        COALESCE((SELECT sum(e.amount) FROM driver_cash_entries e
			                   WHERE e.ref = o.id::text AND e.kind IN ('order_collection', 'store_commission_fix')), 0)
			        - o.cash_due
			        -- **ودينُ المتجر القديمُ المقتطَعُ من دفعته** (٢٠٢٦-١٢-٠٢) — قبضه الصندوقُ معها.
			        - COALESCE((SELECT sc.debt_taken FROM order_store_commissions sc WHERE sc.order_id = o.id), 0)
			      WHEN o.status = 'delivered' THEN
			        COALESCE((SELECT -sum(t.amount) FROM wallet_transactions t
			                   WHERE t.ref = o.id::text AND t.kind = 'order_payment'
			                     AND t.user_id IS DISTINCT FROM o.party_fee_paid_by), 0)
			      + COALESCE((SELECT sum(f.amount) FROM financial_obligations f
			                   WHERE f.order_id = o.id AND f.cause = 'whatsapp_order_commission'), 0)
			      ELSE 0 END`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-10 — مطابقةُ نقدِ السائق
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-10.a", Family: FI10, Status: ProvableNow, Ops: true,
		Name:  "محتجَزُ الصندوق = مجموعُ قيوده",
		Why:   "صندوقٌ لا يطابق قيودَه — فتسويةُ السائق تُبنى على رقمٍ خاطئ",
		Flows: []string{"F-27"},
		// **والطرفُ هو الصندوق، ومفتاحُه `driver_id`** — `XG-43`،
		// **كسابقه في `FI-02.a`.**
		SQL: `
			SELECT b.driver_id::text, u.full_name, b.held,
			       COALESCE(SUM(e.amount), 0)::bigint AS مجموع_القيود
			FROM driver_cash_boxes b
			JOIN users u ON u.id = b.driver_id
			LEFT JOIN driver_cash_entries e ON e.driver_id = b.driver_id
			GROUP BY b.driver_id, u.full_name, b.held
			HAVING b.held <> COALESCE(SUM(e.amount), 0)`,
	},
	{
		ID: "FI-10.b", Family: FI10, Status: ProvableNow, Ops: true,
		Name: "تحصيلُ النقدِ = نقدُ الطلب المستحقّ",
		Why: "قيدُ تحصيلٍ يخالف نقدَ الطلب — **والسائقُ يدين بغيرِ ما قبض.** " +
			"**ولا يُكتفى بالمحتجَز** (البند ١٠): الرصيدُ يُخفي قيدين خاطئين " +
			"يلغي أحدهما الآخر.",
		Flows: []string{"F-14", "F-27"},
		// **والسائقُ يقبض نقدَ الطلب ناقصَ ما دفعه هو للمتاجر عند الاستلام** (قرارُ
		// المالك ٢٠٢٦-١٠-١٥) — **ولا يهبط تحت الصفر.** والمدفوعُ من قيد الدفع نفسِه.
		//
		// **و«أنا نقداً» في «لدي توصيلة» يُقيَّد عند الاستلام لا التسليم** (قرارُ المالك
		// ٢٠٢٦-١٠-١٥) — **والتسليمُ لا يقبضه ثانيةً** (`collectMerchantDeliveryCash`)، فالتحصيلُ
		// قيدٌ واحدٌ بمقدار `cash_due` أيّاً كانت ساعتُه: **والمساواةُ نفسُها تحرسه.**
		SQL: `
			SELECT o.number, o.cash_due, sum(e.amount)::bigint AS المحصَّل
			FROM orders o
			JOIN driver_cash_entries e
			  ON e.ref = o.id::text AND e.kind = 'order_collection'
			-- **والنموذج ٢ له صيغتُه** (FI-17.d) — بلا دولارٍ ولا قيدِ دفع.
			WHERE o.money_model = 1
			GROUP BY o.id, o.number, o.cash_due, o.custom_store_paid, o.goods_usd_syp, e.driver_id
			-- **وثمنُ مشترياتٍ بالدولار نقدٌ مرّ بيده بمعادله** (قرارُ المالك ٢٠٢٦-١١-٠٩) — يُضاف للمستحقّ.
			HAVING sum(e.amount) <> GREATEST(o.cash_due + o.goods_usd_syp - COALESCE((
			         SELECT -sum(t.amount) FROM merchant_settlements ms
			         JOIN wallet_transactions t ON t.id = ms.paid_tx_id
			         WHERE ms.order_id = o.id AND ms.paid_via = 'driver'
			           AND ms.paid_by = e.driver_id), 0)
			       -- **وفرقُ حقّ المتجر بتعديل الطلب** (٢٠٢٦-١١-٠٣) — دفعه هذا السائقُ أو قبضه.
			       - COALESCE((
			         SELECT -sum(t.amount) FROM merchant_settlement_adjustments a
			         JOIN wallet_transactions t ON t.id = a.paid_tx_id
			         WHERE a.order_id = o.id AND a.paid_via = 'driver'
			           AND a.paid_by = e.driver_id), 0)
			       -- **وما دفعه للمتجر في المشتريات** (قرارُ المالك ٢٠٢٦-١٠-١٥) — والقديمُ بلاه.
			       - COALESCE(o.custom_store_paid, 0), 0)`,
	},
	{
		ID: "FI-10.d", Family: FI10, Status: ProvableNow, Ops: true,
		Name: "عمولةٌ محيت = سطرُ صندوق السائق = ما أخذه المتجر",
		Why: "**«ما استلمت العمولة»** (قرارُ المالك ٢٠٢٦-١٠-٢٦): مقدارُ المحو على الطلب، وما " +
			"نقص من صندوق السائق، وما كُتب أنّ المتجرَ قبضه — **ثلاثتُها رقمٌ واحد.** " +
			"وافتراقُها سائقٌ يُعفى من غير ما أُعفي منه، أو عمولةٌ ضاعت بلا أثر.",
		Flows: []string{"F-14", "F-27"},
		SQL: `
			SELECT o.number, o.commission_waived,
			       COALESCE(d.amt, 0)::bigint AS الصندوق, COALESCE(m.amt, 0)::bigint AS المتاجر
			FROM orders o
			LEFT JOIN LATERAL (SELECT -sum(e.amount) AS amt FROM driver_cash_entries e
			                    WHERE e.ref = o.id::text AND e.kind = 'commission_waived') d ON true
			LEFT JOIN LATERAL (SELECT sum(ms.commission_waived) AS amt FROM merchant_settlements ms
			                    WHERE ms.order_id = o.id) m ON true
			WHERE (o.commission_waived > 0 OR d.amt IS NOT NULL OR COALESCE(m.amt, 0) > 0)
			  AND (o.commission_waived <> COALESCE(d.amt, 0)
			    OR o.commission_waived <> COALESCE(m.amt, 0)
			    OR (o.status = 'delivered' AND o.platform_commission <> 0))`,
	},
	{
		ID: "FI-10.e", Family: FI10, Status: ProvableNow, Ops: true,
		Name: "نقدُ المستلِم المردودُ = ما قُبض منه، وعلى توصيلةٍ لم تُسلَّم",
		Why: "**«إحضار» فشلت بغير ذنب المستلِم** (قرارُ المالك ٢٠٢٦-١٠-٢٧): السائقُ يردّ له " +
			"ما قبضه منه عند الاستلام. **وردٌّ يزيد على المقبوض مالٌ خرج من صندوقٍ بلا أصل، " +
			"وردٌّ على توصيلةٍ سُلّمت نقدٌ ضاع من المنصّة.**",
		Flows: []string{"F-14", "F-27"},
		SQL: `
			SELECT o.number, o.status,
			       COALESCE(r.amt, 0)::bigint AS المردود, COALESCE(c.amt, 0)::bigint AS المقبوض
			FROM orders o
			JOIN LATERAL (SELECT -sum(e.amount) AS amt FROM driver_cash_entries e
			              WHERE e.ref = o.id::text AND e.kind = 'recipient_cash_returned') r
			  ON r.amt IS NOT NULL
			LEFT JOIN LATERAL (SELECT sum(e.amount) AS amt FROM driver_cash_entries e
			                   WHERE e.ref = o.id::text AND e.kind = 'order_collection') c ON true
			WHERE r.amt <= 0 OR r.amt > COALESCE(c.amt, 0)
			   OR o.kind <> 'merchant_delivery' OR o.status = 'delivered'`,
	},
	{
		ID: "FI-10.c", Family: FI10, Status: ProvableNow, Ops: true,
		Name: "لا محتجَزَ سالبٌ في صندوق",
		Why: "صندوقٌ بالسالب — **تسويةٌ فاقت المحصَّل، والمنصّةُ تدين للسائق " +
			"من حيث تحسبه مديناً.**",
		Flows: []string{"F-27"},
		SQL:   `SELECT driver_id::text, held FROM driver_cash_boxes WHERE held < 0`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-11 — حفظُ السحب
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-11.a", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "السحبُ المرفوضُ لا يُخصَم",
		Why: "طلبُ سحبٍ رُفض وخُصم — **مالٌ أُخذ مقابلَ لا شيء.** " +
			"(handleDecidePayout:244 يقيّد الخصمَ للمدفوع وحدَه.)",
		Flows: []string{"F-24"},
		Kinds: []string{"payout"},
		SQL: `
			SELECT p.id::text, p.amount, p.status
			FROM payout_requests p
			WHERE p.status = 'rejected'
			  AND EXISTS (SELECT 1 FROM wallet_transactions t
			              WHERE t.ref = p.id::text AND t.kind = 'payout')`,
	},
	{
		ID: "FI-11.b", Family: FI11, Status: ProvableNow, Ops: true,
		Name:      "السحبُ المعلَّقُ لا يُخصَم",
		Why:       "خصمٌ قبل القرار — **مالٌ حُجز بلا حجزٍ معلَن** (XG-12: لا طبقاتِ رصيد).",
		Flows:     []string{"F-24"},
		Kinds:     []string{"payout"},
		Registers: []string{"XG-12"},
		SQL: `
			SELECT p.id::text, p.amount
			FROM payout_requests p
			WHERE p.status = 'pending'
			  AND EXISTS (SELECT 1 FROM wallet_transactions t
			              WHERE t.ref = p.id::text AND t.kind = 'payout')`,
	},
	{
		ID: "FI-11.c", Family: FI11, Status: ProvableNow, Ops: true,
		Name:  "مقدارُ الخصمِ = مقدارُ السحب",
		Why:   "سحبٌ خُصم بغيرِ مقداره — **فرقٌ بين الورقة والجيب.**",
		Flows: []string{"F-24"},
		Kinds: []string{"payout"},
		SQL: `
			SELECT p.id::text, p.amount, sum(t.amount)::bigint AS المخصوم
			FROM payout_requests p
			JOIN wallet_transactions t ON t.ref = p.id::text AND t.kind = 'payout'
			WHERE p.status = 'paid'
			GROUP BY p.id, p.amount
			HAVING sum(t.amount) <> -p.amount`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-12 — الخزينةُ والمصروف
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-12.a", Family: FI12, Status: ProvableNow, Ops: true,
		Name: "لا قيدَ خزينةٍ لغيرِ الخزينة",
		Why: "أنواعُ المنصّة الثلاثةُ تُكتب للخزينة وحدَها (treasury.go " +
			"وexpenses_handlers.go) — **وقيدٌ منها في محفظةِ شخصٍ يعني " +
			"مسارَ كتابةٍ لا يعرفه أحد.**",
		Flows:     []string{"F-26"},
		Registers: []string{"XOB-9"},
		Kinds:     []string{"platform_profit", "platform_expense", "operating_expense", "treasury_withdrawal"},
		SQL: `
			SELECT t.id, t.kind, t.user_id::text, t.amount
			FROM wallet_transactions t
			JOIN wallets w ON w.user_id = t.user_id
			WHERE t.kind IN ('platform_profit','platform_expense','operating_expense','treasury_withdrawal')
			  AND NOT w.is_treasury`,
	},
	{
		ID: "FI-12.b", Family: FI12, Status: ProvableNow, Ops: true,
		Name: "مصروفُ التشغيلِ خصمٌ لا إيداع",
		Why: "قيدُ مصروفٍ موجبٌ لا يقابل إلغاءَ مصروف — " +
			"**إيداعٌ في الخزينة باسم مصروف.**",
		Flows:     []string{"F-26"},
		Registers: []string{"D5"},
		Kinds:     []string{"operating_expense"},
		SQL: `
			SELECT t.id, t.ref, t.amount
			FROM wallet_transactions t
			WHERE t.kind = 'operating_expense' AND t.amount > 0
			  AND NOT EXISTS (
				SELECT 1 FROM expenses e
				WHERE e.id::text = t.ref AND e.voided_at IS NOT NULL)`,
	},

	// **سحبُ الأدمن من رصيد الخزينة** (قرارُ المالك ٢٠٢٦-١٠-٠٤): خصمٌ من الخزينة
	// وحدَها، بمقدار ورقته، **وورقةٌ بلا قيدٍ أو قيدٌ بلا ورقة خرق.**
	{
		ID: "FI-12.d", Family: FI12, Status: ProvableNow, Ops: true,
		Name: "سحبُ الأدمن خصمٌ من الخزينة بمقدار ورقته",
		Why: "قيدُ سحبٍ في غير الخزينة أو موجبٌ أو بلا ورقةٍ أو بغير مقدارها — " +
			"**مالٌ خرج باسم مدير المنصّة ولا يطابق ما وقّعه.**",
		Kinds: []string{"treasury_withdrawal"},
		SQL: `
			SELECT t.id, t.user_id::text, t.amount, t.ref
			FROM wallet_transactions t
			JOIN wallets w ON w.user_id = t.user_id
			LEFT JOIN treasury_withdrawals tw ON tw.id::text = t.ref
			WHERE t.kind = 'treasury_withdrawal'
			  AND (NOT w.is_treasury OR t.amount >= 0 OR tw.id IS NULL OR tw.amount <> -t.amount)`,
	},
	{
		ID: "FI-12.e", Family: FI12, Status: ProvableNow, Ops: true,
		Name:  "كلُّ ورقةِ سحبٍ من الخزينة لها قيدٌ واحد",
		Why:   "ورقةُ سحبٍ بلا قيدٍ أو بقيدين — **الكشفُ يقول غيرَ ما وقع.**",
		Kinds: []string{"treasury_withdrawal"},
		SQL: `
			SELECT tw.id::text, tw.amount, count(t.id)::int AS القيود
			FROM treasury_withdrawals tw
			LEFT JOIN wallet_transactions t
			       ON t.kind = 'treasury_withdrawal' AND t.ref = tw.id::text
			GROUP BY tw.id, tw.amount
			HAVING count(t.id) <> 1`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-15 — صندوقُ المكتب (قرارُ المالك ٢٠٢٦-١٠-٠٤)
	// ═══════════════════════════════════════════════════════════════════
	//
	// **كلُّ نقدٍ دخل الدرجَ أو خرج منه له سطرٌ بمرجع قيده** — وإلّا لم يطابق
	// الإغلاقُ اليوميُّ ما في اليد. **والقديمُ قبل الهجرة `0300` لا يُحاسَب**:
	// لم يكن للصندوق وجودٌ يومَها.
	{
		ID: "FI-15.a", Family: FI15, Status: ProvableNow, Ops: true,
		Name: "نقدٌ سلّمه سائقٌ دخل صندوقَ المكتب",
		Why:  "تسليمٌ من صندوق السائق بلا سطرٍ داخلٍ بمقداره — **مالٌ خرج من يده ولم يصل الدرج.**",
		SQL: `
			SELECT e.id, e.driver_id::text, -e.amount AS المبلغ
			FROM driver_cash_entries e
			WHERE e.kind = 'settlement'
			  AND e.created_at >= ` + officeCashSince + `
			  AND NOT EXISTS (SELECT 1 FROM office_cash_entries c
			                  WHERE c.source = 'driver_settle' AND c.direction = 'in'
			                    AND c.ref = e.id::text AND c.amount = -e.amount)`,
	},
	{
		ID: "FI-15.b", Family: FI15, Status: ProvableNow, Ops: true,
		Name:  "مستحقٌّ نقديٌّ دُفع لمتجرٍ خرج من الصندوق",
		Why:   "تأكيدُ دفعٍ نقديٍّ لمتجرٍ بلا سطرٍ خارج — **الدرجُ يقول أكثرَ ممّا فيه.**",
		Kinds: []string{"merchant_cash_paid"},
		SQL: `
			SELECT ms.id::text, ms.paid_at
			FROM merchant_settlements ms
			WHERE ms.state = 'cash_paid'
			  AND ms.paid_at >= ` + officeCashSince + `
			  -- **وما دفعه السائقُ عند الاستلام لم يمرّ بالدرج** (٢٠٢٦-١٠-١٥).
			  AND ms.paid_via IS DISTINCT FROM 'driver'
			  AND NOT ms.off_ledger
			  AND NOT EXISTS (SELECT 1 FROM office_cash_entries c
			                  WHERE c.source = 'merchant_cash_paid' AND c.direction = 'out'
			                    AND c.ref = ms.id::text)`,
	},
	{
		ID: "FI-15.c", Family: FI15, Status: ProvableNow, Ops: true,
		Name:  "سحبٌ صُرف نقداً خرج من الصندوق بمقداره",
		Why:   "سحبٌ مدفوعٌ بلا سطرٍ خارجٍ بمقداره — **الإغلاقُ اليوميُّ لا يطابق.**",
		Flows: []string{"F-24"},
		Kinds: []string{"payout"},
		SQL: `
			SELECT t.ref, -t.amount AS المبلغ
			FROM wallet_transactions t
			WHERE t.kind = 'payout' AND t.ref <> ''
			  AND t.created_at >= ` + officeCashSince + `
			  -- **والحوالةُ لا سطرَ لها في الدرج** — النقدُ وحدَه (paid_via).
			  AND EXISTS (SELECT 1 FROM payout_requests p
			              WHERE p.id::text = t.ref AND p.paid_via = 'cash')
			  AND NOT EXISTS (SELECT 1 FROM office_cash_entries c
			                  WHERE c.source = 'payout_paid' AND c.direction = 'out'
			                    AND c.ref = t.ref AND c.amount = -t.amount)`,
	},
	{
		ID: "FI-15.d", Family: FI15, Status: ProvableNow, Ops: true,
		Name:  "سحبُ الأدمن من الدرج خرج من الصندوق",
		Why:   "سحبٌ من الخزينة نقداً بلا سطرٍ خارج — **أو سطرٌ لسحبٍ لم يكن من الدرج.**",
		Kinds: []string{"treasury_withdrawal"},
		SQL: `
			SELECT tw.id::text, tw.amount, tw.from_cashbox
			FROM treasury_withdrawals tw
			LEFT JOIN office_cash_entries c
			       ON c.source = 'treasury_withdrawal' AND c.ref = tw.id::text
			WHERE (tw.from_cashbox AND (c.id IS NULL OR c.direction <> 'out' OR c.amount <> tw.amount))
			   OR (NOT tw.from_cashbox AND c.id IS NOT NULL)`,
	},
	{
		ID: "FI-15.e", Family: FI15, Status: ProvableNow, Ops: true,
		Name: "مصدرُ كلّ سطرٍ في الصندوق معروفٌ باتّجاهه",
		Why:  "سطرٌ بمصدرٍ لا يعرفه أحدٌ أو باتّجاهٍ يخالف معناه — **نقدٌ تحرّك بلا تفسير.**",
		SQL: `
			SELECT c.id::text, c.source, c.direction, c.amount
			FROM office_cash_entries c
			WHERE (c.source, c.direction) NOT IN (` + officeCashSourcesSQL + `)`,
	},
	{
		ID: "FI-15.f", Family: FI15, Status: ProvableNow, Ops: true,
		Name: "نقصُ الصندوق: الخسارةُ بقيدها والموجودُ بسطره",
		Why: "نقصٌ اعتُمد خسارةً بلا قيدٍ في الخزينة، أو وُجد بلا سطرٍ داخل، " +
			"أو قيدُ خسارةٍ لنقصٍ لم يُعتمَد — **الخسائرُ تقول غيرَ ما قُرّر.**",
		Kinds: []string{"platform_expense"},
		SQL: `
			SELECT s.id::text, s.status, s.amount
			FROM office_cash_shortfalls s
			WHERE (s.status = 'approved' AND NOT EXISTS (
			          SELECT 1 FROM wallet_transactions t
			           WHERE t.kind = 'platform_expense' AND t.ref = s.id::text AND t.amount = -s.amount))
			   OR (s.status = 'resolved' AND NOT EXISTS (
			          SELECT 1 FROM office_cash_entries c
			           WHERE c.source = 'shortfall_found' AND c.ref = s.id::text AND c.amount = s.amount))
			   OR (s.status IN ('pending', 'rejected') AND EXISTS (
			          SELECT 1 FROM wallet_transactions t
			           WHERE t.kind = 'platform_expense' AND t.ref = s.id::text))`,
	},
	{
		ID: "FI-15.g", Family: FI15, Status: ProvableNow, Ops: true,
		Name:  "شحنٌ نقديٌّ مُوافَقٌ عليه دخل الصندوق",
		Why:   "شحنُ محفظةٍ نقداً بلا سطرٍ داخل — **مالٌ في محفظةٍ لم يصل الدرج.**",
		Kinds: []string{"topup"},
		SQL: `
			SELECT wr.id::text, wr.amount
			FROM wallet_requests wr
			WHERE wr.kind = 'topup' AND wr.status = 'approved'
			  AND NOT EXISTS (SELECT 1 FROM office_cash_entries c
			                  WHERE c.source = 'wallet_topup' AND c.direction = 'in'
			                    AND c.ref = wr.id::text AND c.amount = wr.amount)`,
	},
	{
		ID: "FI-15.i", Family: FI15, Status: ProvableNow, Ops: true,
		Name: "سلفةٌ مُوافَقٌ عليها خرجت من الدرج ونقصت بها المحفظة",
		Why: "سلفةٌ بلا سطرٍ خارجٍ بمقدارها أو بلا قيدِ `advance` في محفظة صاحبها، " +
			"أو قيدُ سلفةٍ بلا طلبٍ مُوافَق — **نقدٌ خرج ولم يُكتب على أحد** (قرارُ المالك ٢٠٢٦-١٠-٢٦).",
		Kinds: []string{"advance"},
		SQL: `
			SELECT wr.id::text, wr.amount, 'طلب' AS المصدر
			FROM wallet_requests wr
			WHERE wr.kind = 'advance' AND wr.status = 'approved'
			  AND (NOT EXISTS (SELECT 1 FROM office_cash_entries c
			                   WHERE c.source = 'advance' AND c.direction = 'out'
			                     AND c.ref = wr.id::text AND c.amount = wr.amount
			                     AND c.user_id = wr.user_id)
			    OR NOT EXISTS (SELECT 1 FROM wallet_transactions t
			                   WHERE t.kind = 'advance' AND t.ref = wr.id::text
			                     AND t.amount = -wr.amount AND t.user_id = wr.user_id))
			UNION ALL
			SELECT t.ref, -t.amount, 'قيد'
			FROM wallet_transactions t
			WHERE t.kind = 'advance'
			  AND NOT EXISTS (SELECT 1 FROM wallet_requests wr
			                  WHERE wr.id::text = t.ref AND wr.kind = 'advance'
			                    AND wr.status = 'approved' AND wr.user_id = t.user_id)
			UNION ALL
			SELECT c.ref, c.amount, 'درج'
			FROM office_cash_entries c
			WHERE c.source = 'advance'
			  AND NOT EXISTS (SELECT 1 FROM wallet_requests wr
			                  WHERE wr.id::text = c.ref AND wr.kind = 'advance'
			                    AND wr.status = 'approved')`,
	},
	{
		ID: "FI-15.h", Family: FI15, Status: ProvableNow, Ops: true,
		Name: "مصروفٌ كاشٌ خرج من الدرج، وإلغاؤه رجع إليه",
		Why: "مصروفٌ دُفع من الدرج بلا سطرٍ خارجٍ بمقداره، أو أُلغي بلا سطرٍ يردّه، " +
			"أو سطرٌ لمصروفٍ من برّا الدرج — **الإغلاقُ اليوميُّ لا يطابق** (قرارُ المالك ٢٠٢٦-١٠-١٥).",
		Kinds: []string{"operating_expense"},
		SQL: `
			SELECT e.id::text, e.paid_from, e.amount, e.voided_at IS NOT NULL AS ملغى
			FROM expenses e
			LEFT JOIN office_cash_entries o ON o.source = 'expense_cash' AND o.ref = e.id::text
			LEFT JOIN office_cash_entries v ON v.source = 'expense_cash_void' AND v.ref = e.id::text
			WHERE (e.paid_from = 'cash' AND (o.id IS NULL OR o.direction <> 'out' OR o.amount <> e.amount))
			   OR (e.paid_from = 'cash' AND e.voided_at IS NOT NULL
			       AND (v.id IS NULL OR v.direction <> 'in' OR v.amount <> e.amount))
			   OR (e.paid_from = 'cash' AND e.voided_at IS NULL AND v.id IS NOT NULL)
			   OR (e.paid_from <> 'cash' AND (o.id IS NOT NULL OR v.id IS NOT NULL))`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-14 — تسويةُ المتجر نقداً: الاحتباسُ والهُويّةُ والعكس
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-14.a", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "رصيدُ الاحتباس = المستحقُّ النقديُّ القائم",
		Why: "**محفظةُ الاحتباس ليست مالاً حرّاً** — رصيدُها التزامٌ نقديٌّ لم " +
			"يُدفَع بعد. **فإن خالف مجموعَ (`amount − reversed`) للمستحقّات " +
			"القائمة فإمّا قيدٌ بلا صفٍّ أو صفٌّ بلا قيد** — والالتزامُ ضاع أو خُلق.",
		Kinds: []string{"merchant_cash_accrued", "merchant_cash_paid"},
		SQL: `
			SELECT w.user_id, w.balance,
			       COALESCE((SELECT sum(amount + adjusted_amount - reversed_amount)
			                 FROM merchant_settlements
			                 WHERE method = 'cash' AND state = 'cash_due' AND NOT off_ledger), 0) AS outstanding
			FROM wallets w
			WHERE w.is_cash_holding
			  -- **وصفُّ السجلّ في النموذج ٢ (off_ledger) لا احتباسَ له** — خارجَ هذه المعادلة.
			  AND w.balance <> COALESCE((SELECT sum(amount + adjusted_amount - reversed_amount)
			                             FROM merchant_settlements
			                             WHERE method = 'cash' AND state = 'cash_due' AND NOT off_ledger), 0)`,
	},
	{
		ID: "FI-14.b", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "المحفظةُ والنقدُ لا يجتمعان لمصدرٍ واحد",
		Why: "**عقدُ XOR**: مستحقُّ (طلب، متجر) يُسوّى محفظةً أو نقداً لا كليهما. " +
			"**فتسويةٌ نقديّةٌ لها قيدُ مستحقٍّ محفظيّ، أو محفظيّةٌ لها قيدُ احتباسٍ " +
			"أو دفعٍ نقديّ، تعني مصدراً قُيّد بطريقتين.**",
		SQL: `
			SELECT id, method, state
			FROM merchant_settlements
			-- **وصفُّ السجلّ (off_ledger) بلا قيودٍ أصلاً** — يحرسه قيدُ الجدول وFI-17.a.
			WHERE (method = 'cash' AND NOT off_ledger
			         AND (accrued_tx_id IS NULL OR earning_tx_id IS NOT NULL))
			   OR (method = 'wallet'
			         AND (earning_tx_id IS NULL
			              OR accrued_tx_id IS NOT NULL
			              OR paid_tx_id IS NOT NULL))`,
	},
	{
		ID: "FI-14.c", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "المعكوسُ المخزَّن = مجموعُ سطورِ العكس",
		Why: "**`reversed_amount` صورةٌ محفوظةٌ لمجموعِ سطورِ العكس** (ردٌّ أو " +
			"اقتطاعُ دَين). **فافتراقُهما يعني معكوساً لا سطرَ له، أو سطراً لم " +
			"يُحدِّث القائم** — فيُدفَع ما استُرِدّ.",
		SQL: `
			SELECT ms.id
			FROM merchant_settlements ms
			WHERE ms.reversed_amount <> COALESCE(
			        (SELECT sum(r.amount) FROM merchant_settlement_reversals r
			          WHERE r.settlement_id = ms.id), 0)`,
	},
	{
		ID: "FI-14.d", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "قيودُ الدفتر تطابق صفَّ التسوية النقديّة",
		Why: "**الصفُّ والدفترُ يقولان الشيءَ نفسَه**: قيدُ الاحتباس (+) = " +
			"`amount`، ومجموعُ قيودِ العكس (−) = `reversed_amount`. **وافتراقُهما " +
			"رقمٌ في الصفّ لا يقابله مالٌ في الدفتر** — وهو أصلُ كلِّ تسريب.",
		Kinds: []string{"merchant_cash_accrued"},
		SQL: `
			SELECT ms.id
			FROM merchant_settlements ms
			WHERE ms.method = 'cash' AND NOT ms.off_ledger
			  AND (
			    ms.amount <> COALESCE((SELECT wt.amount FROM wallet_transactions wt
			                            WHERE wt.id = ms.accrued_tx_id), 0)
			 OR ms.reversed_amount <> COALESCE(
			        (SELECT -sum(wt.amount)
			           FROM merchant_settlement_reversals r
			           JOIN wallet_transactions wt ON wt.id = r.tx_id
			          WHERE r.settlement_id = ms.id), 0)
			  )`,
	},
	{
		ID: "FI-14.e", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "الاحتباسُ لا يُسحَب ولا يُنفَق ولا يهبط تحت الصفر",
		Why: "**حسابٌ نظاميٌّ لا محفظةُ إنسان**: ليس خزينةً فلا يهبط تحت الصفر، " +
			"ولا يُحجَز منه، **ولا يُطلَب منه سحبٌ** — فطلبُ سحبٍ منه مسارٌ يعامله " +
			"كرصيدٍ حرّ.",
		SQL: `
			SELECT w.user_id
			FROM wallets w
			WHERE w.is_cash_holding AND (w.balance < 0 OR w.reserved <> 0)
			UNION ALL
			SELECT pr.user_id
			FROM payout_requests pr
			JOIN wallets w ON w.user_id = pr.user_id
			WHERE w.is_cash_holding`,
	},
	{
		ID: "FI-14.f", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "النقدُ المدفوعُ = مجموعُ المستحقّات المسوّاة",
		Why: "**كلُّ دينارٍ خرج من الاحتباس دفعاً يقابله مستحقٌّ صار `cash_paid`** " +
			"بمقداره. **فافتراقُهما دفعٌ بلا تسويةٍ أو تسويةٌ بلا دفع** — نقدٌ خرج " +
			"لا يُعرَف لمن، أو مستحقٌّ يُدفَع مرّتين.",
		Kinds: []string{"merchant_cash_paid"},
		SQL: `
			SELECT paid.total AS paid_out, due.total AS settled_due
			FROM (SELECT COALESCE(-sum(amount), 0) AS total
			        FROM wallet_transactions WHERE kind = 'merchant_cash_paid') paid,
			     (SELECT COALESCE(sum(amount + adjusted_amount - reversed_amount + commission_waived), 0) AS total
			        FROM merchant_settlements
			       WHERE method = 'cash' AND state = 'cash_paid' AND NOT off_ledger) due
			WHERE paid.total <> due.total`,
	},
	{
		ID: "FI-14.g", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "عمولةٌ محيت على تسويةٍ لها قيدا احتباسٍ ودفعٍ بمقدارها",
		Why: "**«ما استلمت العمولة»** (قرارُ المالك ٢٠٢٦-١٠-٢٦): المتجرُ أخذ العمولةَ نقداً من " +
			"السائق، **فقيدُ احتباسٍ موجبٌ ودفعٌ سالبٌ بمقدارها بالضبط** — وFI-14.f يعدّ الدفعَ " +
			"فوق المستحقّ. وافتراقُهما مالٌ مكتوبٌ للمتجر لم يقبضه، أو مقبوضٌ لا سطرَ له.",
		Kinds: []string{"merchant_cash_accrued", "merchant_cash_paid"},
		SQL: `
			SELECT ms.id::text, ms.commission_waived
			FROM merchant_settlements ms
			WHERE ms.commission_waived > 0 AND NOT ms.off_ledger
			  AND (ms.method <> 'cash' OR ms.state <> 'cash_paid' OR ms.paid_via <> 'driver'
			    OR COALESCE((SELECT wt.amount FROM wallet_transactions wt
			                  WHERE wt.id = ms.waived_accrued_tx_id
			                    AND wt.kind = 'merchant_cash_accrued'), 0) <> ms.commission_waived
			    OR COALESCE((SELECT -wt.amount FROM wallet_transactions wt
			                  WHERE wt.id = ms.waived_paid_tx_id
			                    AND wt.kind = 'merchant_cash_paid'), 0) <> ms.commission_waived)`,
	},
	{
		ID: "FI-14.h", Family: FI14, Status: ProvableNow, Ops: true,
		Name: "تصحيحُ حقّ المتجر بتعديل الطلب = قيودُه",
		Why: "**تعديلُ الطلب بعد الاستلام** (قرارُ المالك ٢٠٢٦-١١-٠٣) يقيّد فرقَ حقّ المتجر بقيدٍ " +
			"جديد. **فمجموعُ التصحيحات على الصفّ = سطورُها، وكلُّ سطرٍ = قيودُه**: محفظةً قيدُ " +
			"مستحقٍّ ودينُ ما لم يكفِه الرصيد، ونقداً قيدُ احتباسٍ بالفرق ودفعٌ بعكسه من السائق. " +
			"**وافتراقُها حقٌّ مكتوبٌ للمتجر لا مالَ يقابله، أو مالٌ خرج بلا سطر.**",
		Kinds: []string{"merchant_earning", "merchant_cash_accrued", "merchant_cash_paid"},
		SQL: `
			SELECT ms.id::text, ms.adjusted_amount, COALESCE(sum(a.delta), 0)::bigint AS السطور
			FROM merchant_settlements ms
			LEFT JOIN merchant_settlement_adjustments a ON a.settlement_id = ms.id
			GROUP BY ms.id, ms.adjusted_amount
			HAVING ms.adjusted_amount <> COALESCE(sum(a.delta), 0)
			UNION ALL
			SELECT a.id::text, a.delta, NULL
			FROM merchant_settlement_adjustments a
			JOIN merchant_settlements ms ON ms.id = a.settlement_id
			WHERE (ms.method = 'wallet'
			        AND (a.accrued_tx_id IS NOT NULL OR a.paid_tx_id IS NOT NULL
			          OR COALESCE((SELECT t.amount FROM wallet_transactions t
			                        WHERE t.id = a.earning_tx_id AND t.kind = 'merchant_earning'), 0)
			             - a.debt <> a.delta))
			   OR (ms.method = 'cash' AND NOT ms.off_ledger
			        AND (a.earning_tx_id IS NOT NULL OR a.debt <> 0
			          OR COALESCE((SELECT t.amount FROM wallet_transactions t
			                        WHERE t.id = a.accrued_tx_id AND t.kind = 'merchant_cash_accrued'), 0)
			             <> a.delta
			          OR COALESCE((SELECT -t.amount FROM wallet_transactions t
			                        WHERE t.id = a.paid_tx_id AND t.kind = 'merchant_cash_paid'), 0)
			             <> a.delta))`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// **ما لا يُثبَت اليوم** — ويُعلَن ولا يُخفى
	// ═══════════════════════════════════════════════════════════════════

	{
		ID: "FI-09.a", Family: FI09, Status: ProvableNow, Ops: true,
		Name: "عمولةُ المندوب تبقى عند الاسترداد ونصيبُه على من اختاره المكتب بمقدارها",
		Why: "**«المندوبُ ما إلو ذنب»** (قرارُ المالك ٢٠٢٦-١٠-١٦، لكلّ أنواع الطلبات): عمولتُه " +
			"لا تُعكَس، **والمنصّةُ تتحمّلها افتراضاً**، والمكتبُ يملك أن يحمّلها المتجرَ أو السائقَ " +
			"ديناً بسبب `refund_rep_share`. **ودينٌ بغير مقدار العمولة الباقية، أو على طلبٍ لم " +
			"يُسترَدّ، دينٌ بلا أصل.** (ونُسخ به `RQ-5` · ٢٠٢٦-٠٩-٠٥: «العمولةُ تُعكَس».)",
		Flows:     []string{"F-15", "F-23"},
		Registers: []string{"XG-10"},
		Kinds:     []string{"commission"},
		// **والالتزاماتُ القديمةُ (`refund_rep_commission`) تبقى كما نشأت** — يحرسها مجموعُها
		// مع الصورة (FI-05) ويُقتطع منها كما كان. **وهذا الفحصُ للجديد وحدَه.**
		//
		// **ومجموعُ ديون الطلب لا كلُّ دين**: في طلبٍ بعدّة محطّات يُقسَم نصيبُ كلِّ مندوبٍ على
		// متاجره (قرارُ المالك ٢٠٢٦-١١-٠٦، ٢أ) — **فدينُ متجرٍ واحدٍ جزءٌ من العمولة لا كلُّها.**
		SQL: `
			SELECT o.number, o.status, f.party_kind, f.amount,
			       COALESCE(c.kept, 0)::bigint AS العمولة
			FROM (SELECT order_id, string_agg(DISTINCT party_kind, ',') AS party_kind,
			             sum(amount)::bigint AS amount
			      FROM financial_obligations
			      WHERE cause = 'refund_rep_share' AND order_id IS NOT NULL
			      GROUP BY order_id) f
			JOIN orders o ON o.id = f.order_id
			LEFT JOIN LATERAL (
				SELECT sum(t.amount) AS kept FROM wallet_transactions t
				WHERE t.ref = o.id::text AND t.kind = 'commission'
			) c ON true
			WHERE o.status <> 'refunded' OR f.amount <> COALESCE(c.kept, 0)`,
	},
	{
		ID: "FI-09.b", Family: FI09, Status: ProvableNow, Ops: true,
		Name: "تفصيلُ عمولة المندوبين على متاجر الطلب يطابق الدفتر",
		Why: "**كلُّ مندوبٍ من ربح متجره هو** (قرارُ المالك ٢٠٢٦-١١-٠٦، ٢أ): طلبٌ بعدّة محطّات يحفظ " +
			"نصيبَ كلِّ متجرٍ (`order_parts.rep_commission`) — **للشاشة ولقسمة نصيب المندوب عند " +
			"الاسترجاع.** **وتفصيلٌ يفترق عن الدفتر يقسم ديناً على أرقامٍ لم تُقيَّد.** فمجموعُه لكلّ " +
			"(طلب، مندوب) = عمولتُه الموجبةُ بمرجع الطلب + المحجوزُ له (قائماً أو ساقطاً). " +
			"**وطلبٌ مُحيت عمولتُه خارجَه** — المحوُ يعكس بسطورٍ سالبةٍ ويُنقص المحجوزَ في مكانه.",
		Flows: []string{"F-23"},
		Kinds: []string{"commission"},
		SQL: `
			WITH ms AS (
				SELECT id, number FROM orders
				WHERE stops > 1 AND status IN ('delivered', 'refunded')
				  AND COALESCE(commission_waived, 0) = 0),
			parts AS (
				SELECT p.order_id, p.rep_id, sum(p.rep_commission)::bigint AS amt
				FROM order_parts p JOIN ms ON ms.id = p.order_id
				WHERE p.rep_id IS NOT NULL GROUP BY 1, 2),
			led AS (
				SELECT ms.id AS order_id, t.user_id AS rep_id, t.amount AS amt
				FROM wallet_transactions t JOIN ms ON t.ref = ms.id::text
				WHERE t.kind = 'commission' AND t.amount > 0
				UNION ALL
				SELECT h.order_id, h.rep_id, h.amount
				FROM rep_held_commissions h JOIN ms ON ms.id = h.order_id
				WHERE h.status IN ('held', 'forfeited')),
			l AS (SELECT order_id, rep_id, sum(amt)::bigint AS amt FROM led GROUP BY 1, 2)
			SELECT ms.number, COALESCE(p.rep_id, l.rep_id)::text AS المندوب,
			       COALESCE(p.amt, 0) AS التفصيل, COALESCE(l.amt, 0) AS الدفتر
			FROM parts p FULL JOIN l ON l.order_id = p.order_id AND l.rep_id = p.rep_id
			JOIN ms ON ms.id = COALESCE(p.order_id, l.order_id)
			WHERE COALESCE(p.amt, 0) <> COALESCE(l.amt, 0)`,
	},
	{
		ID: "FI-12.c", Family: FI12, Status: DeferredP6, Ops: false,
		Name: "المصروفُ وقيدُه يقعان معاً أو لا يقعان",
		Why: "handleCreateExpense:262 يُدخل صفَّ المصروف ثمّ يقيّد الخزينةَ " +
			"**في عمليّتين منفصلتين بلا معاملة** — **فسقوطُ الثانية يترك " +
			"مصروفاً بلا خصم.** والحالُ الناتجةُ يمسكها FI-04.d؛ " +
			"**وإثباتُ وقوعِها يحتاج إسقاطَ الخطوة الثانية عمداً.**",
		Flows:     []string{"F-26"},
		Registers: []string{"D5"},
		SQL:       `SELECT 1 WHERE false`,
	},
	{
		ID: "FI-05.j", Family: FI05, Status: DeferredP5, Ops: false,
		Name: "قرارا سحبٍ متزامنان لا يخصمان مرّتين",
		Why: "handleDecidePayout:221 يقفل بـFOR UPDATE ويشترط pending — " +
			"**والحالُ الناتجةُ يمسكها FI-05.d، وإثباتُ القفلِ نفسِه يحتاج " +
			"خيطين حقيقيّين.**",
		Flows:     []string{"F-24"},
		Registers: []string{"R10"},
		SQL:       `SELECT 1 WHERE false`,
	},
	// ══════════════════════════════════════════════════════════════
	// **طبقاتُ الرصيد** — `XG-12` · `AQ-3` (دورةُ إصلاحٍ ٣٠)
	// ══════════════════════════════════════════════════════════════
	//
	// **والمتاحُ مشتقٌّ لا مخزَّن** — فلا ثابتَ يحرس `available` بذاته،
	// **وإنّما يُحرَس طرفاه.**
	//
	// # ونطاقان لا نطاق
	//
	// **`AQ-3` عقدُ محافظِ الناس** — مندوبٌ وسائقٌ ومتجر: **رصيدٌ غيرُ
	// سالبٍ ومحجوزٌ منه ومتاحٌ غيرُ سالب.**
	//
	// **والخزينةُ حسابٌ محاسبيٌّ للمنصّة لا محفظةُ إنسان** — **تدفع
	// قبل أن تقبض بالقصد** (`0048_treasury.sql`)، **فتُستثنى من
	// «لا سالب» منذ يومها.**
	//
	// **ولا يُضعَّف عقدُ الناس لأنّ الخزينة تخالفه** — **بل يُفصَل
	// النطاقان ويُحرَس كلٌّ بما يخصّه**: `FI-11.d` لمحافظ الناس،
	// **و`FI-11.i` تُثبت أنّ الخزينة خارجَ عقد الحجز أصلاً.**
	{
		ID: "FI-11.d", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "محافظُ الناس: المحجوزُ لا يتجاوز المُقيَّد ولا ينزل عن صفر",
		Why: "**المتاحُ = المُقيَّد − المحجوز** — **وخرقُ هذا يجعل المتاحَ " +
			"سالباً**، فيُنفَق مالٌ محجوزٌ أو يُحجَز مالٌ لا وجودَ له.",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		// **والخزينةُ مستثناةٌ من `balance >= 0` بعقدها** — فتُستثنى
		// هنا كما استُثنيت في القيد. **ولا حجزَ لها أصلاً**، ويحرسه
		// `FI-11.e`.
		// **ومن رصيدُه سالبٌ بسلفةٍ لا محجوزَ له** — والصفرُ لا يُقارَن بالسالب (`0474`).
		SQL: `SELECT user_id::text, balance, reserved
		        FROM wallets
		       WHERE reserved < 0 OR (reserved > 0 AND reserved > balance AND NOT is_treasury)`,
	},
	{
		ID: "FI-11.e", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "محافظُ الناس: المحجوزُ يُصالِح طلباتِ السحب وحجوزَ الطلبات المخصَّصة",
		Why: "**`wallets.reserved` صورةٌ محفوظةٌ لا حقيقةٌ ثانية** — " +
			"**والحقيقةُ طلباتُ السحب `pending`/`processing` وحجوزُ الطلبات " +
			"المخصَّصةِ الحيّةِ من المحفظة** (Batch 2a). **ورقمٌ لا يُنسَب إلى " +
			"مصدرٍ قائمٍ مالٌ مجمَّدٌ بلا سبب.**",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		// **مصدران للحجز يُجمعان**: طلباتُ السحب المعلَّقة، وحجوزُ الطلبات
		// المخصَّصة (`custom_reserved_amount`). **وكلُّ حجزٍ منسوبٌ لطلبه**،
		// فيُصالَح المجموعُ صفّاً بصفّ.
		// **وإكراميةُ الكابتن المحجوزة مصدرٌ تالت** (`tip_reserved`، ٢٠٢٦-١١-٢٥).
		SQL: `SELECT w.user_id::text, w.reserved, COALESCE(a.total, 0) + COALESCE(c.total, 0) + COALESCE(tp.total, 0)
		        FROM wallets w
		        LEFT JOIN (SELECT user_id, sum(amount) AS total
		                     FROM payout_requests
		                    WHERE status IN ('pending','processing')
		                    GROUP BY user_id) a ON a.user_id = w.user_id
		        LEFT JOIN (SELECT customer_id AS user_id, sum(custom_reserved_amount) AS total
		                     FROM orders
		                    WHERE kind = 'custom' AND custom_reserved_amount > 0
		                    GROUP BY customer_id) c ON c.user_id = w.user_id
		        LEFT JOIN (SELECT customer_id AS user_id, sum(tip_reserved) AS total
		                     FROM orders
		                    WHERE tip_reserved > 0
		                    GROUP BY customer_id) tp ON tp.user_id = w.user_id
		       WHERE NOT w.is_treasury
		         AND w.reserved <> COALESCE(a.total, 0) + COALESCE(c.total, 0) + COALESCE(tp.total, 0)`,
	},
	{
		ID: "FI-11.f", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "طلبٌ أُغلق لا يبقى له حجز",
		Why: "**`paid` خُصمت و`rejected`/`failed` لم يقع فيها صرف** — " +
			"**وكلُّها تفكّ الحجز.** **وحجزٌ يبقى لطلبٍ أُغلق يُجمّد مالَ " +
			"صاحبه إلى الأبد.**",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		SQL: `SELECT p.id::text, p.status, p.amount
		        FROM payout_requests p
		       WHERE p.status IN ('paid','rejected','failed','reversed')
		         AND EXISTS (SELECT 1 FROM wallets w
		                      WHERE w.user_id = p.user_id
		                        AND w.reserved > COALESCE((
		                              SELECT sum(a.amount) FROM payout_requests a
		                               WHERE a.user_id = p.user_id
		                                 AND a.status IN ('pending','processing')), 0))`,
	},
	{
		ID: "FI-11.g", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "سحبٌ مدفوعٌ لا يُخصَم مرّتين",
		Why: "**قرارٌ يُكرَّر أو سباقُ موافقتين** — **وقيدُ `payout` " +
			"لطلبٍ واحدٍ يقع مرّةً.** (يحرسه القفلُ ومنعُ التكرار، " +
			"**والثابتُ يقيس النتيجة لا الآليّة.**)",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12", "R10"},
		SQL: `SELECT p.id::text, count(t.id)
		        FROM payout_requests p
		        JOIN wallet_transactions t
		          ON t.ref = p.id::text AND t.kind = 'payout'
		       WHERE p.status IN ('paid','reversed')
		       GROUP BY p.id
		      HAVING count(t.id) <> 1`,
	},
	{
		ID: "FI-11.h", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "سحبٌ ارتدّ له قيدُ «إرجاع سحب» يُعيد المال",
		Why: "**والارتدادُ لا يمحو الخصمَ الأوّل** — **دفترٌ يُمحى منه " +
			"سطرٌ لا يُراجَع.** **فيُقيَّد ردٌّ بقيمته** بنوعه `payout_reversal` " +
			"(قرارُ المالك ٢٠٢٦-١٠-٠٤؛ كان `refund`).",
		Flows:     []string{"F-24"},
		Kinds:     []string{"payout_reversal"},
		Registers: []string{"XG-12"},
		SQL: `SELECT p.id::text, p.amount
		        FROM payout_requests p
		       WHERE p.status = 'reversed'
		         AND NOT EXISTS (SELECT 1 FROM wallet_transactions t
		                          WHERE t.ref = p.id::text AND t.kind = 'payout_reversal'
		                            AND t.amount = p.amount)`,
	},
	// ══════════════════════════════════════════════════════════════
	// **حجزُ الطلب المخصَّص — مملوكٌ للطلب، مصالَحٌ، لا يبقى لطلبٍ ميّت** — Batch 2a
	// ══════════════════════════════════════════════════════════════
	//
	// **`custom_reserved_amount` حجزٌ منسوبٌ لطلبه** — يدخل مصالحةَ `FI-11.e`
	// أعلاه، **وهذه الثوابتُ تحرس شكلَه**: غيرُ سالبٍ، للمخصَّص وحدَه، لا يبقى
	// لطلبٍ انتهى، **وموجبُه يقابل طلبَ محفظةٍ حيّاً أكّده صاحبُه بنسخته الحاليّة.**
	{
		ID: "FI-11.j", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "حجزُ الطلب المخصَّص لا يكون سالباً",
		Why: "**فكٌّ يتجاوز الحجزَ يُنزله تحت الصفر** — **ومالٌ محجوزٌ سالبٌ " +
			"لا معنى له.** (يحرسه القيدُ `orders_custom_reserved_nonneg`، " +
			"**والثابتُ يقيس النتيجة.**)",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		SQL:       `SELECT id::text, custom_reserved_amount FROM orders WHERE custom_reserved_amount < 0`,
	},
	{
		ID: "FI-11.k", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "طلبٌ غيرُ مخصَّصٍ لا يحمل حجزاً مخصَّصاً",
		Why: "**الحجزُ المخصَّصُ بابُه المخصَّصُ وحدَه** — **ورقمٌ فيه على طلبٍ " +
			"عاديٍّ يُجمَّد مالُ صاحبه بلا مصدر.** (يحرسه القيدُ " +
			"`orders_custom_reserved_only_custom`.)",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		SQL:       `SELECT id::text, kind, custom_reserved_amount FROM orders WHERE kind <> 'custom' AND custom_reserved_amount <> 0`,
	},
	{
		ID: "FI-11.l", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "طلبٌ مخصَّصٌ انتهى لا يبقى له حجز",
		Why: "**التسليمُ يُسوّي الحجزَ فيُصفّره، والإلغاءُ/التعذّرُ/الرفضُ " +
			"يفكّه** — **وحجزٌ يبقى لطلبٍ انتهى يُجمّد مالَ صاحبه إلى الأبد.**",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		SQL: `SELECT id::text, status, custom_reserved_amount
		        FROM orders
		       WHERE kind = 'custom' AND custom_reserved_amount <> 0
		         AND status IN ('delivered','cancelled','rejected','failed')`,
	},
	{
		ID: "FI-11.m", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "حجزٌ موجبٌ يقابل طلبَ محفظةٍ حيّاً مؤكَّداً بنسخته الحاليّة",
		Why: "**المالُ لا يُحجَز إلّا لطلبِ محفظةٍ حيٍّ أكّده صاحبُه**، " +
			"**والمحجوزُ = ما أكّده بالضبط** (`quote_confirmed_total`) — " +
			"**وفي «التوصيل من المحفظة» المحجوزُ + النقدُ = ما أكّده** (٢٠٢٦-١١-٠٩) " +
			"**بالنسخة الحاليّة** — **وحجزٌ لا يطابق تأكيداً حيّاً مالٌ مجمَّدٌ " +
			"بلا عقد.** **إلّا بعد الاستلام**: زيادةُ المكتب تنتظر تأكيدَ الزبون " +
			"**والمؤكَّدُ القديمُ قائمٌ بمحجوزه** (قرارُ المالك ٢٠٢٦-١٠-١٥).",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		SQL: `SELECT id::text, status, payment_method, custom_reserved_amount,
		             quote_confirmed_total, quote_confirmed_version, quote_version
		        FROM orders
		       WHERE kind = 'custom' AND custom_reserved_amount > 0
		         AND ( payment_method <> 'wallet'
		            OR quote_confirmed_at IS NULL
		            OR custom_paid_at IS NOT NULL
		            -- **وبعد الاستلام قد تسبق النسخةُ تأكيدَها** — زيادةُ المكتب تنتظر الزبون
		            -- (قرارُ المالك ٢٠٢٦-١٠-١٥) **والمؤكَّدُ القديمُ قائمٌ بمحجوزه.**
		            OR (quote_confirmed_version IS DISTINCT FROM quote_version
		                AND (picked_up_at IS NULL OR quote_confirmed_version > quote_version))
		            -- **وفي «التوصيل من المحفظة» المحجوزُ الأجرةُ والبضاعةُ نقد** (قرارُ المالك
		            -- ٢٠٢٦-١١-٠٩): المحجوزُ + النقدُ = المؤكَّد. **وفي «الكلّ» لا نقدَ أصلاً.**
		            OR quote_confirmed_total IS DISTINCT FROM custom_reserved_amount
		                 + CASE WHEN wallet_scope = 'delivery' THEN cash_due ELSE 0 END
		            OR (wallet_scope = 'full' AND cash_due <> 0)
		            OR status IN ('delivered','cancelled','rejected','failed') )`,
	},
	// ══════════════════════════════════════════════════════════════
	// **لقطةُ اقتصادِ الطلب** — `XQ-2` · `XG-25`…`XG-28` (دورةُ ٣٢)
	// ══════════════════════════════════════════════════════════════
	{
		ID: "FI-07.b", Family: FI07, Status: ProvableNow, Ops: true,
		Name: "كلُّ طلبٍ قائمٍ له لقطةُ اقتصادٍ كاملة",
		Why: "**طلبٌ يُسوّى بلا لقطةٍ يُسوّى بإعدادات اليوم** — " +
			"**واقتصادٌ يُخترَع بعد شهرٍ ليس اقتصادَ الطلب** (`XQ-2`). " +
			"**والمنتهيةُ لا تحتاج لقطة**: اقتصادُها وقع وقُيّد في الدفتر.",
		Flows:     []string{"F-01", "F-02", "F-14"},
		Registers: []string{"XG-25", "XG-26", "XG-27", "XG-28"},
		SQL: `SELECT id::text, status
		        FROM orders
		       WHERE closed_at IS NULL
		         AND status NOT IN ('delivered','cancelled','rejected','failed','refunded')
		         AND (snap_merchant_commission_percent IS NULL
		           OR snap_rep_commission_percent IS NULL
		           OR snap_commission_source IS NULL
		           OR snap_activation_orders IS NULL)`,
	},
	{
		ID: "FI-07.c", Family: FI07, Status: ProvableNow, Ops: true,
		Name: "ولا نصفَ لقطة",
		Why: "**اللقطةُ كلٌّ أو لا شيء** — **ونصفُها يجعل نصفَ الاقتصاد " +
			"من عقدٍ ونصفَه من آخر.** (يحرسه قيدُ الجدول، **والثابتُ " +
			"يقيس النتيجةَ لا الآليّة.**)",
		Flows:     []string{"F-01", "F-02"},
		Registers: []string{"XG-25", "XG-26", "XG-27", "XG-28"},
		SQL: `SELECT id::text
		        FROM orders
		       WHERE num_nulls(snap_merchant_commission_percent, snap_rep_commission_percent,
		                       snap_commission_source, snap_activation_orders) NOT IN (0, 4)`,
	},
	{
		ID: "FI-11.i", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "الخزينةُ خارجَ عقد الحجز — ولا محجوزَ لها",
		Why: "**الخزينةُ تُستثنى من «لا سالب»** — **ودلالةُ المتاح على " +
			"حسابٍ سالبٍ غيرُ معرَّفة.** **فالأمانُ أن تكون خارجَ العقد " +
			"لا أن يُخمَّن لها معنى.** " +
			"**وهو مُثبَتٌ بالبناء**: طلبُ السحب لأدوار الميدان وحدَها " +
			"(`sales` · `driver` · `merchant`)، **وعلَمُ الخزينة على " +
			"محفظة أدمن** — **ودورُ مكتبٍ لا يجتمع بدورِ ميدان** " +
			"(`ADG-2`). **وهذا الثابتُ يقيس النتيجةَ لا الآليّة.**",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		SQL: `SELECT user_id::text, balance, reserved
		        FROM wallets WHERE is_treasury AND reserved <> 0`,
	},
	{
		ID: "FI-07.a", Family: FI07, Status: NotImplemented, Ops: false,
		Name: "اقتصادُ الطلبِ لا يشيخ بتبديل الإعداد",
		Why: "settleRep وsettleMerchant تقرآن الإعدادَ **لحظةَ التسوية** " +
			"لا لحظةَ الإنشاء — **فطلبٌ أُنشئ بنسبةٍ يُسوّى بأخرى.** (XQ-2.)",
		Flows:     []string{"F-14", "F-23", "F-33"},
		Registers: []string{"XG-13"},
		SQL:       `SELECT 1 WHERE false`,
	},
	{
		ID: "FI-08.a", Family: FI08, Status: NotImplemented, Ops: false,
		Name: "حقُّ الزبونِ في الاسترداد غيرُ مشروطٍ برصيدِ غيره",
		Why: "**عقدٌ مقرَّرٌ لا شيفرةٌ قائمة.** اليومَ لا يُعكَس قيدُ المندوب " +
			"أصلاً (XG-10) **فلا يسقط الاستردادُ بسببه** — والنجاحُ عَرَضٌ " +
			"لا التزام. **ويوم يُنفَّذ العكسُ يصير XG-11 حيّاً.**",
		Flows:     []string{"F-15"},
		Registers: []string{"XG-10", "XG-11"},
		SQL:       `SELECT 1 WHERE false`,
	},
	{
		ID: "FI-04.f", Family: FI04, Status: NotImplemented, Ops: false,
		Name: "الدَّينُ المستحقُّ يُسجَّل حين يتعذّر العكس",
		Why: "**لا جدولَ دَينٍ لمندوب** — عمودُ الدَّين للمتاجر وحدَها. " +
			"**فحين لا يُعكَس قيدٌ لا يبقى أثرٌ للمطلوب.** (AQ-3.)",
		Flows:     []string{"F-15", "F-23"},
		Registers: []string{"XG-10", "XG-11"},
		SQL:       `SELECT 1 WHERE false`,
	},
	{
		ID: "FI-03.d", Family: FI03, Status: DeferredP6, Ops: false,
		Name: "مكافأةُ الهدفِ لا تسبق تثبيتَ التحويل",
		Why: "convertLead:811 ينادي grantSalesTargetIfAny **قبل** أن يُثبّت " +
			"حالَ المرشَّح في :813 — **والمكافأةُ تُودَع في معاملتها الخاصّة " +
			"وتُودَع فوراً.** فسقوطُ التثبيت يترك مكافأةً عن تحويلٍ لم يقع. " +
			"**والترتيبُ يُثبَت الآن؛ ووقوعُ الحالِ يحتاج إسقاطَ خطوة.**",
		Flows:     []string{"F-21"},
		Registers: []string{"D2"},
		SQL:       `SELECT 1 WHERE false`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-13 — **تتبّعُ الالتزامات** (`XG-31`)
	// ═══════════════════════════════════════════════════════════════════
	//
	// **الالتزامُ واقعةٌ لا رقم.** **والعمودان صورةٌ محفوظة** — فإن
	// فارقا الوقائعَ فأحدُهما يكذب، **ولا يُعرَف أيُّهما.**

	{
		ID: "FI-13.a", Family: FI13, Status: ProvableNow, Ops: true,
		Name: "دَينُ المتجرِ يطابق وقائعَه",
		Why: "**صورةٌ فارقت أصلَها** — ورقمٌ لا تفسّره وقائعُه لا يُراجَع " +
			"ولا يُنازَع فيه (XG-31).",
		Flows:     []string{"F-14", "F-17"},
		Registers: []string{"XG-31"},
		SQL: `
			SELECT m.id::text, m.name, m.debt AS الصورة,
			       COALESCE(o.الوقائع, 0) AS الوقائع
			FROM merchants m
			LEFT JOIN (SELECT party_id, sum(amount - settled)::bigint AS الوقائع
			             FROM financial_obligations
			            WHERE party_kind = 'merchant' AND closed_at IS NULL
			            GROUP BY party_id) o ON o.party_id = m.id
			WHERE m.debt <> COALESCE(o.الوقائع, 0)`,
	},
	{
		ID: "FI-13.b", Family: FI13, Status: ProvableNow, Ops: true,
		Name:      "التزامُ المندوبِ يطابق وقائعَه",
		Why:       "**كسابقه للمندوب** — والعمودُ `users.commission_debt` صورةٌ لا حقيقة.",
		Flows:     []string{"F-14"},
		Kinds:     []string{"commission"},
		Registers: []string{"XG-31", "XG-10"},
		SQL: `
			SELECT u.id::text, u.full_name, u.commission_debt AS الصورة,
			       COALESCE(o.الوقائع, 0) AS الوقائع
			FROM users u
			LEFT JOIN (SELECT party_id, sum(amount - settled)::bigint AS الوقائع
			             FROM financial_obligations
			            WHERE party_kind = 'rep' AND closed_at IS NULL
			            GROUP BY party_id) o ON o.party_id = u.id
			WHERE u.commission_debt <> COALESCE(o.الوقائع, 0)`,
	},
	{
		ID: "FI-13.e", Family: FI13, Status: ProvableNow, Ops: true,
		Name: "دينُ السائقِ يطابق وقائعَه",
		Why: "**كسابقَيه للسائق** (قرارُ المالك ٢٠٢٦-١٠-١٥) — والعمودُ " +
			"`users.driver_debt` صورةٌ لا حقيقة.",
		Flows:     []string{"F-14"},
		Kinds:     []string{"driver_earning"},
		Registers: []string{"XG-31"},
		SQL: `
			SELECT u.id::text, u.full_name, u.driver_debt AS الصورة,
			       COALESCE(o.الوقائع, 0) AS الوقائع
			FROM users u
			LEFT JOIN (SELECT party_id, sum(amount - settled)::bigint AS الوقائع
			             FROM financial_obligations
			            WHERE party_kind = 'driver' AND closed_at IS NULL
			            GROUP BY party_id) o ON o.party_id = u.id
			WHERE u.driver_debt <> COALESCE(o.الوقائع, 0)`,
	},
	{
		ID: "FI-13.c", Family: FI13, Status: ProvableNow, Ops: true,
		Name: "المسدَّدُ يساوي مجموعَ تسوياته",
		Why: "**عمودُ `settled` صورةٌ ثانية** — وإن فارق سطورَه فالتاريخُ " +
			"ناقصٌ أو مضاعَف.",
		Registers: []string{"XG-31"},
		SQL: `
			SELECT o.id::text, o.cause, o.settled AS الصورة,
			       COALESCE(s.المجموع, 0) AS السطور
			FROM financial_obligations o
			LEFT JOIN (SELECT obligation_id, sum(amount)::bigint AS المجموع
			             FROM obligation_settlements GROUP BY obligation_id) s
			       ON s.obligation_id = o.id
			WHERE o.settled <> COALESCE(s.المجموع, 0)`,
	},
	{
		ID: "FI-13.d", Family: FI13, Status: ProvableNow, Ops: true,
		Name: "كلُّ التزامٍ يُفسَّر بأصله",
		Why: "**التزامٌ بلا طلبٍ ولا سببِ تركة** — **وهو الرقمُ الذي لا " +
			"يُقال من أين** الذي وُجدت `XG-31` لأجله.",
		Registers: []string{"XG-31"},
		SQL: `
			SELECT id::text, party_kind, amount, cause
			FROM financial_obligations
			WHERE order_id IS NULL AND cause <> 'legacy_opening'
			  -- **وباقي العقوبة والنزاع يُفسَّر بمصدره** (هجرة 0439) — العقوبةُ أو النزاع.
			  AND NOT (cause IN ('penalty_remainder', 'dispute_remainder') AND source_ref IS NOT NULL)`,
	},

	// ═══════════════════════════════════════════════════════════════════
	// FI-17 — النموذج ٢: البضاعةُ خارجَ كلّ حساب (خطّةُ المال ٢٠٢٦-١١-١٠)
	// ═══════════════════════════════════════════════════════════════════
	//
	// طلبٌ `money_model = 2`: **الكابتنُ يدفع للمتجر من جيبه ويقبض من الزبون**، والمنصّةُ تلمس
	// الأجرةَ والعمولةَ (مع الهامش) وحدَهما. **فلا قيدَ بضاعةٍ ولا سلفةَ درجٍ ولا دينَ بضاعة**،
	// والمحفظةُ تدفع التوصيلَ وحدَه.

	{
		ID: "FI-17.a", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "لا قيدَ بضاعةٍ على طلبٍ من النموذج ٢",
		Why: "**ثمنُ البضاعة لا يدخل حساباً** — قيدُ مستحقِّ متجرٍ أو احتباسٍ أو دفعٍ أو ردِّ بضاعةٍ " +
			"بمرجع طلبٍ من النموذج ٢ يعني أنّ المنصّةَ اشترت البضاعةَ ثانيةً.",
		Flows: []string{"F-12", "F-14"},
		Kinds: []string{"merchant_earning", "merchant_cash_accrued", "merchant_cash_paid", "custom_goods_return"},
		SQL: `
			SELECT o.number, t.kind, t.amount
			FROM orders o
			JOIN wallet_transactions t ON t.ref = o.id::text
			WHERE o.money_model = 2
			  AND t.kind IN ('merchant_earning', 'merchant_cash_accrued', 'merchant_cash_paid',
			                 'custom_goods_return')`,
	},
	{
		ID: "FI-17.b", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "لا سلفةَ درجٍ لطلبٍ من النموذج ٢",
		Why: "**الكابتنُ دفع للمتجر من جيبه لا من الدرج** — سطرُ «سلفةٌ رجعت للمكتب» بمرجعه نقدٌ خرج " +
			"من الدرج لبضاعةٍ ليست للمنصّة. **وردُّ تسليمٍ خاطئ لا يتجاوز ما سلّمه الكابتنُ من تحصيلٍ** " +
			"(الأجرةُ والعمولة) — وما زاد ثمنُ بضاعة.",
		Flows: []string{"F-14"},
		SQL: `
			SELECT o.number, c.source, c.amount
			FROM orders o
			JOIN office_cash_entries c ON c.ref = o.id::text
			WHERE o.money_model = 2 AND c.source = 'advance_return'
			UNION ALL
			SELECT o.number, 'undelivered_return', sum(c.amount)::bigint
			FROM orders o
			JOIN office_cash_entries c ON c.ref = o.id::text AND c.source = 'undelivered_return'
			WHERE o.money_model = 2
			GROUP BY o.id, o.number
			HAVING sum(c.amount) > COALESCE((SELECT sum(e.amount) FROM driver_cash_entries e
			                                  WHERE e.ref = o.id::text
			                                    AND e.kind IN ('order_collection', 'collection_reversed')), 0)`,
	},
	{
		ID: "FI-17.c", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "المحفظةُ في النموذج ٢ تدفع التوصيلَ وحدَه — إلّا «الكل من المحفظة»",
		Why: "**«التوصيل من المحفظة»** لا يُخصم أو يُحجز له من المحفظة أكثرُ من أجرة توصيله، **و«الكل من " +
			"المحفظة»** (رجع بقرار المالك ٢٠٢٦-١١-٢٠) لا أكثرُ من مجموعه — وإلّا دفعت المحفظةُ ما ليس للطلب.",
		Flows: []string{"F-01"},
		Kinds: []string{"order_payment"},
		// **والخاصُّ الذي ينتظر إعادةَ تأكيدٍ بعد الاستلام يُستثنى** — كـFI-03.e.
		SQL: `
			SELECT number, kind, wallet_scope, wallet_paid, custom_reserved_amount, delivery_fee, total
			FROM orders
			WHERE money_model = 2
			  AND NOT (kind = 'custom' AND quote_confirmed_version IS DISTINCT FROM quote_version)
			  AND wallet_paid + custom_reserved_amount > GREATEST(
			        CASE WHEN wallet_scope = 'full' THEN total ELSE LEAST(delivery_fee, total) END, 0)`,
	},
	{
		ID: "FI-17.d", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "صناديقُ الكباتن تقبض نقدَ الطلب ناقصَ ما دُفع للمتجر — من صفوف السجلّ",
		Why: "**نظيرُ FI-10.b للنموذج ٢**: الكابتنُ يقبض من الزبون ويدفع للمتجر من جيبه، فصندوقُه يحمل " +
			"الأجرةَ والعمولةَ والهامشَ وحدَها. **والمدفوعُ يُقرأ من صفوف السجلّ** (`off_ledger`) لا من قيدٍ. " +
			"**ومجموعُ صناديق الطلب** لا صندوقٌ صندوق: طلبٌ انتقل بعد الاستلام يقسم المقبوضَ — العمولةُ لمن دفع " +
			"للمتجر والأجرةُ لمن سلّم (قرارُ المالك ٢٠٢٦-١٢-١١).",
		Flows: []string{"F-14", "F-27"},
		// **وثمنُ مشترياتٍ بالدولار** يمرّ بيده ويخرج منها للمتجر (`custom_store_paid` بمعادله) —
		// فالمعادلُ يُضاف ويُطرح معاً، **والباقي عمولةُ المتجر التابع بالليرة.**
		SQL: `
			SELECT o.number, o.cash_due, sum(e.amount)::bigint AS المحصَّل
			FROM orders o
			JOIN driver_cash_entries e
			  ON e.ref = o.id::text AND e.kind = 'order_collection'
			WHERE o.money_model = 2
			GROUP BY o.id, o.number, o.cash_due, o.custom_store_paid, o.goods_usd_syp
			HAVING sum(e.amount) <> GREATEST(o.cash_due + o.goods_usd_syp
			       - COALESCE((SELECT sum(ms.amount - ms.reversed_amount) FROM merchant_settlements ms
			                    WHERE ms.order_id = o.id AND ms.off_ledger AND ms.paid_via = 'driver'), 0)
			       - COALESCE((SELECT sum(a.delta) FROM merchant_settlement_adjustments a
			                    JOIN merchant_settlements ms ON ms.id = a.settlement_id
			                    WHERE a.order_id = o.id AND ms.off_ledger AND a.paid_via = 'driver'), 0)
			       - COALESCE(o.custom_store_paid, 0)
			       -- **وعمولةُ متجرنا في طلب الواتساب تُقبض عبر الصندوق** (القرار ٢).
			       + CASE WHEN o.origin = 'whatsapp' THEN o.platform_commission
			              + COALESCE((SELECT sc.debt_taken - sc.box_fix FROM order_store_commissions sc
			                           WHERE sc.order_id = o.id), 0)
			         ELSE 0 END, 0)`,
	},
	{
		ID: "FI-17.e", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "صافي دفترِ طلبٍ من النموذج ٢ = نقدُ الكابتن منه",
		Why: "**نظيرُ FI-06.a بلا بضاعة**: −المدفوعُ من المحفظة + الأطراف + المردود + ربحُ المنصّة = ما قبضه " +
			"الصندوق. **فربحُ المنصّة = المحفظة + الصندوق − المردود − الكابتن − المندوب** — ولا حدَّ " +
			"للبضاعة يُنزله تحت الصفر.",
		Flows: []string{"F-01", "F-14", "F-15"},
		Kinds: []string{"platform_profit"},
		SQL: `
			SELECT o.number, o.status,
			       COALESCE(l.net, 0)::bigint  AS صافي_الدفتر,
			       COALESCE(c.cash, 0)::bigint AS نقدُ_الصندوق
			FROM orders o
			LEFT JOIN LATERAL (
				SELECT sum(t.amount) AS net FROM wallet_transactions t WHERE t.ref = o.id::text
			) l ON true
			LEFT JOIN LATERAL (
				SELECT sum(e.amount) AS cash FROM driver_cash_entries e
				WHERE e.ref = o.id::text
				  AND e.kind IN ('order_collection', 'commission_waived', 'collection_reversed',
				                 'recipient_cash_returned', 'store_commission_fix', 'driver_fee_kept')
			) c ON true
			-- **وما ردّه الدرجُ من تحصيلٍ لم يقع** (تصحيحُ تسليمٍ خاطئ) نقدٌ خرج من المنصّة.
			LEFT JOIN LATERAL (
				SELECT sum(oc.amount) AS back FROM office_cash_entries oc
				WHERE oc.ref = o.id::text AND oc.source = 'undelivered_return'
			) a ON true
			-- **و«ديون الطلبات»** (٢٠٢٦-١١-٢٠): حقُّ البضاعة للكابتن باقٍ بالخزينة وليس ربحاً.
			LEFT JOIN LATERAL (
				SELECT sum(d.amount) AS debt FROM order_driver_debts d
				WHERE d.order_id = o.id AND d.state IN ('open', 'paid')
			) dd ON true
			WHERE o.money_model = 2
			  AND EXISTS (SELECT 1 FROM wallets WHERE is_treasury)
			  AND EXISTS (SELECT 1 FROM wallet_transactions p
			              WHERE p.ref = o.id::text AND p.kind = 'platform_profit')
			  AND COALESCE(l.net, 0) <> COALESCE(c.cash, 0) - COALESCE(a.back, 0) - COALESCE(dd.debt, 0)`,
	},
	{
		ID: "FI-17.f", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "لا دينَ بضاعةٍ على متجرٍ أو كابتنٍ بسبب طلبٍ من النموذج ٢",
		Why: "**البضاعةُ ترجع للمتجر والمنصّةُ لا تخسر** (القرار ٤) — دينُ «بضاعة رجعت» أو «استرجاعٌ بعد " +
			"صرف مستحقّه» أو «تعديلُ طلب» على متجر، أو «خسارةُ طلبٍ فشل» على كابتن، أو عمولةُ واتساب " +
			"دَيناً، بمرجع طلبٍ من النموذج ٢ — مالُ بضاعةٍ دخل حساباً من باب الدين.",
		Flows: []string{"F-15", "F-17"},
		SQL: `
			SELECT o.number, f.party_kind, f.cause, f.amount
			FROM financial_obligations f
			JOIN orders o ON o.id = f.order_id
			WHERE o.money_model = 2
			  AND f.cause IN ('returned_goods', 'refund_merchant_earning', 'order_edit',
			                  'failed_order_driver', 'whatsapp_order_commission')`,
	},
	{
		ID: "FI-17.g", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "صفُّ تسويةِ طلبٍ من النموذج ٢ نقدٌ وسجلٌّ بلا دفتر",
		Why: "**كلُّ المتاجر نقداً** (القرار ٩) **والصفُّ سجلٌّ وحدَه** — صفٌّ بطريقة «محفظة» أو بقيودٍ " +
			"على طلبٍ من النموذج ٢ يعني أنّ البضاعةَ دخلت حساباً من بابٍ خلفيّ.",
		Flows: []string{"F-12"},
		SQL: `
			SELECT o.number, ms.method, ms.off_ledger
			FROM merchant_settlements ms
			JOIN orders o ON o.id = ms.order_id
			WHERE o.money_model = 2 AND (ms.method <> 'cash' OR NOT ms.off_ledger)`,
	},
	{
		ID: "FI-17.h", Family: FI17, Status: ProvableNow, Ops: true,
		Name: "«الكل من المحفظة» المسلَّم له دينُ طلبٍ للكابتن بقدّ ما دفعه للمتجر",
		Why: "**«ديون الطلبات»** (قرار المالك ٢٠٢٦-١١-٢٠): الزبونُ دفع من محفظته والكابتنُ دفع للمتجر من جيبه، " +
			"فما دفعه ناقصَ ما قبضه دينٌ عالمنصّة له. **غيابُه أو اختلافُه** يعني أنّ الكابتنَ خسر مصاريه " +
			"أو أخذ أكثر — والخزينةُ حسبت حقَّ البضاعة ربحاً.",
		Flows: []string{"F-01", "F-14"},
		SQL: `
			SELECT o.number, x.paid, x.collected, COALESCE(d.amount, 0) AS الدين
			FROM orders o
			CROSS JOIN LATERAL (
				SELECT COALESCE((SELECT sum(ms.amount - ms.reversed_amount) FROM merchant_settlements ms
				                  WHERE ms.order_id = o.id AND ms.off_ledger AND ms.paid_via = 'driver'
				                    AND ms.paid_by = o.driver_id), 0)
				     + COALESCE((SELECT sum(a.delta) FROM merchant_settlement_adjustments a
				                  JOIN merchant_settlements ms ON ms.id = a.settlement_id
				                  WHERE a.order_id = o.id AND ms.off_ledger AND a.paid_via = 'driver'
				                    AND a.paid_by = o.driver_id), 0)
				     + CASE WHEN o.kind = 'custom' THEN COALESCE(o.custom_store_paid, 0) ELSE 0 END AS paid,
				       o.cash_due + o.goods_usd_syp AS collected
			) x
			LEFT JOIN order_driver_debts d ON d.order_id = o.id AND d.driver_id = o.driver_id
			WHERE o.money_model = 2 AND o.wallet_scope = 'full' AND o.status = 'delivered'
			  AND o.driver_id IS NOT NULL
			  AND COALESCE(d.amount, 0) <> GREATEST(x.paid - x.collected, 0)`,
	},
	// ══════════════════════════════════════════════════════════════
	// **إكراميةُ الكابتن** — قرارُ المالك ٢٠٢٦-١١-٢٥ (`orders/tip.go`)
	// ══════════════════════════════════════════════════════════════
	{
		ID: "FI-03.f", Family: FI03, Status: ProvableNow, Ops: true,
		Name: "سطورُ إكراميةِ الطلب مجموعُها صفر",
		Why: "**الإكراميةُ مالٌ بيعبر من الزبون للكابتن والمنصّة** — مجموعٌ موجبٌ مالٌ انخلق، " +
			"وسالبٌ مالٌ انخصم من الزبون وما وصل لحدا.",
		Flows: []string{"F-14"},
		Kinds: []string{"tip"},
		SQL: `
			SELECT t.ref, sum(t.amount)::bigint AS المجموع
			FROM wallet_transactions t
			WHERE t.kind = 'tip'
			GROUP BY t.ref
			HAVING sum(t.amount) <> 0`,
	},
	{
		ID: "FI-04.g", Family: FI04, Status: ProvableNow, Ops: true,
		Name: "إكراميةُ طلبٍ مسلَّمٍ انقيّدت كاملةً لكابتنه — وإكراميةُ طلبٍ ما انسلّم رجعت",
		Why: "**المسلَّمُ**: الزبونُ انخصم منه `tip_amount` مرّة، والكابتنُ اللي سلّم أخد حصّتَه " +
			"(`tip_amount − tip_platform_cut`) — غيابُها إكراميةٌ ضاعت. **والملغى**: صافي الزبون صفر " +
			"وما في حجز — وإلّا مالُه انخصم عن طلبٍ ما وصله.",
		Flows: []string{"F-14", "F-15"},
		Kinds: []string{"tip"},
		SQL: `
			SELECT o.number, o.status, o.tip_amount, o.tip_reserved,
			       COALESCE(c.amt, 0)::bigint AS على_الزبون, COALESCE(d.amt, 0)::bigint AS للكابتن
			FROM orders o
			LEFT JOIN LATERAL (
				SELECT sum(t.amount) AS amt FROM wallet_transactions t
				WHERE t.ref = o.id::text AND t.kind = 'tip' AND t.user_id = o.customer_id
			) c ON true
			LEFT JOIN LATERAL (
				SELECT sum(t.amount) AS amt FROM wallet_transactions t
				WHERE t.ref = o.id::text AND t.kind = 'tip' AND t.user_id = o.driver_id
			) d ON true
			WHERE (o.status IN ('delivered', 'refunded') AND o.tip_amount > 0
			       AND (o.tip_paid_at IS NULL OR o.tip_reserved <> 0
			            OR COALESCE(c.amt, 0) <> -o.tip_amount
			            OR COALESCE(d.amt, 0) <> o.tip_amount - o.tip_platform_cut))
			   OR (o.status IN ('cancelled', 'rejected', 'failed')
			       AND (o.tip_reserved <> 0 OR COALESCE(c.amt, 0) <> 0))`,
	},
	{
		ID: "FI-05.l", Family: FI05, Status: ProvableNow, Ops: true,
		Name: "الإكراميةُ تنقيّد مرّة وحدة",
		Why: "**تسليمٌ مكرّر أو سباقُ انتقالين** — خصمان من الزبون أو قيدان للكابتن بنفس الطلب " +
			"إكراميةٌ مدفوعةٌ مرّتين. (يحرسه قفلُ الصفّ و`tip_paid_at`، **والثابتُ يقيس النتيجة.**)",
		Flows: []string{"F-14"},
		Kinds: []string{"tip"},
		SQL: `
			SELECT t.ref, t.user_id::text,
			       count(*) FILTER (WHERE t.amount < 0) AS خصم,
			       count(*) FILTER (WHERE t.amount > 0) AS قيد
			FROM wallet_transactions t
			WHERE t.kind = 'tip'
			GROUP BY t.ref, t.user_id
			HAVING count(*) FILTER (WHERE t.amount < 0) > 1
			    OR count(*) FILTER (WHERE t.amount > 0) > 1`,
	},
	{
		ID: "FI-11.n", Family: FI11, Status: ProvableNow, Ops: true,
		Name: "حجزُ الإكرامية لطلبِ محفظةٍ حيٍّ بس",
		Why: "**الحجزُ بيتسوّى بالتسليم وبينفكّ بأيّ نهاية تانية** — وحجزٌ باقي لطلبٍ انتهى أو " +
			"لطلبٍ كاش مالٌ مجمَّدٌ بمحفظة الزبون بلا سبب.",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		Kinds:     []string{"tip"},
		SQL: `
			SELECT id::text, status, payment_method, wallet_scope, tip_amount, tip_reserved
			FROM orders
			WHERE tip_reserved > 0
			  AND (status IN ('delivered', 'refunded', 'cancelled', 'rejected', 'failed')
			    OR payment_method <> 'wallet' OR wallet_scope NOT IN ('full', 'delivery')
			    OR tip_paid_at IS NOT NULL)`,
	},
	// ═══════════════════════════════════════════════════════════════════
	// FI-16 — رصيدُ شحنِ شام كاش ما بينسحب (قرارُ المالك ٢٠٢٦-١١-٢٦)
	// ═══════════════════════════════════════════════════════════════════
	//
	// **المتجر بيشحن بشام كاش، ومحفظته بتنسحب** — فالمشحون بيدخل `wallets.topup_locked`:
	// جزء من الرصيد بينصرف عالتوصيل والديون بس، وطلب السحب ما بيتجاوز (الرصيد − المحجوز − هوّي).
	// ═══════════════════════════════════════════════════════════════════
	// FI-18 — قبضُ الكابتن اليوميّ (قرارُ المالك ٢٠٢٦-١٢-٠٧، `orders/payout_cycle.go`)
	// ═══════════════════════════════════════════════════════════════════
	{
		ID: "FI-18.a", Family: FI18, Status: ProvableNow, Ops: true,
		Name: "أجرةٌ انصرفت كاش = سطرُ صندوقها، لكلّ طلبٍ وكابتن",
		Why: "**سطرُ المحفظة `driver_fee_cash` وسطرُ الصندوق `driver_fee_kept` وجهان لفعلٍ واحد** — " +
			"افتراقُهما يعني كابتناً أخذ أجرتَه كاشاً ونزلت بمحفظته كمان، أو صندوقاً نقص بلا مقابل.",
		Flows: []string{"F-14", "F-27"},
		Kinds: []string{"driver_fee_cash"},
		SQL: `
			SELECT x.ref, x.driver, x.wallet_side, x.box_side
			FROM (
				SELECT COALESCE(w.ref, b.ref) AS ref, COALESCE(w.uid, b.uid)::text AS driver,
				       COALESCE(w.amt, 0)::bigint AS wallet_side, COALESCE(b.amt, 0)::bigint AS box_side
				FROM (SELECT ref, user_id AS uid, sum(amount) AS amt FROM wallet_transactions
				       WHERE kind = 'driver_fee_cash' GROUP BY ref, user_id) w
				FULL JOIN (SELECT ref, driver_id AS uid, sum(amount) AS amt FROM driver_cash_entries
				            WHERE kind = 'driver_fee_kept' GROUP BY ref, driver_id) b
				  ON b.ref = w.ref AND b.uid = w.uid
			) x
			WHERE x.wallet_side <> x.box_side`,
	},
	{
		ID: "FI-18.b", Family: FI18, Status: ProvableNow, Ops: true,
		Name: "ما انصرف كاش لا يتجاوز صافي الأجر، وعلى طلبٍ يوميٍّ وحدَه",
		Why: "**الكابتنُ اليوميُّ ياخد أجرتَه بعد دينه لا أكثر** — وأجرةٌ انصرفت على طلبٍ دورتُه غيرُ " +
			"يوميّة مالٌ خرج من صندوق المنصّة بلا قرار.",
		Flows: []string{"F-14"},
		Kinds: []string{"driver_fee_cash", "driver_earning"},
		SQL: `
			SELECT o.number, o.payout_cycle, k.kept, COALESCE(e.net, 0)::bigint AS صافي_الأجر
			FROM orders o
			JOIN LATERAL (SELECT user_id, -sum(amount) AS kept FROM wallet_transactions
			               WHERE ref = o.id::text AND kind = 'driver_fee_cash'
			               GROUP BY user_id) k ON true
			LEFT JOIN LATERAL (SELECT sum(amount) AS net FROM wallet_transactions
			                    WHERE ref = o.id::text AND kind = 'driver_earning'
			                      AND user_id = k.user_id) e ON true
			WHERE k.kept <> 0
			  AND (k.kept < 0 OR k.kept > COALESCE(e.net, 0) OR o.payout_cycle IS DISTINCT FROM 'daily')`,
	},
	{
		ID: "FI-16.a", Family: FI16, Status: ProvableNow, Ops: true,
		Name: "رصيدُ الشحن بين الصفر والرصيد",
		Why: "**رصيد الشحن جزء من الرصيد مو فوقه** — أكتر من الرصيد يعني قفل على مال مو موجود، " +
			"وسالب يعني سحبٌ من مال ما بينسحب. (يحرسه القيد `wallets_topup_locked_check`، **والثابت يقيس النتيجة.**)",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		Kinds:     []string{"topup", "payout"},
		SQL: `SELECT user_id::text, balance, topup_locked
		        FROM wallets
		       WHERE topup_locked < 0 OR topup_locked > GREATEST(balance, 0)`,
	},
	{
		ID: "FI-16.b", Family: FI16, Status: ProvableNow, Ops: true,
		Name: "رصيدُ الشحن = مجموعُ أثرِ القيود عليه",
		Why: "**`topup_locked` صورة محفوظة** لمجموع `locked_delta` بقيود الدفتر — افتراقهم يعني رقم " +
			"انقفل أو انفتح بلا قيد، فبينسحب مال شحن أو بينحبس مال شغل.",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		Kinds:     []string{"topup", "order_payment", "adjustment", "refund"},
		SQL: `SELECT w.user_id::text, w.topup_locked, COALESCE(t.total, 0)
		        FROM wallets w
		        LEFT JOIN (SELECT user_id, sum(locked_delta) AS total
		                     FROM wallet_transactions WHERE locked_delta <> 0
		                    GROUP BY user_id) t ON t.user_id = w.user_id
		       WHERE w.topup_locked <> COALESCE(t.total, 0)`,
	},
	{
		ID: "FI-16.c", Family: FI16, Status: ProvableNow, Ops: true,
		Name: "رصيدُ الشحن ما بيتجاوز شحنات شام كاش المقبولة",
		Why: "**رصيد الشحن مصدره الوحيد شحن شام كاش مقبول** — أكتر منه يعني قفلاً من مصدر تاني " +
			"(وقيد `topup` نقديّ بالغلط صار ما بينسحب).",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		Kinds:     []string{"topup"},
		SQL: `SELECT w.user_id::text, w.topup_locked, COALESCE(a.total, 0)
		        FROM wallets w
		        LEFT JOIN (SELECT user_id, sum(amount) AS total FROM shamcash_topups
		                    WHERE status = 'approved' GROUP BY user_id) a ON a.user_id = w.user_id
		       WHERE w.topup_locked > COALESCE(a.total, 0)`,
	},
	{
		ID: "FI-16.d", Family: FI16, Status: ProvableNow, Ops: true,
		Name: "طلبُ سحبٍ مفتوح ما بيحجز من رصيد الشحن",
		Why: "**المحجوز لسحب + رصيد الشحن ≤ الرصيد** — وإلّا طلب السحب ماشي على مال شام كاش، " +
			"وهاد بالضبط اللي بيخلّي المنصّة قناة تصريف.",
		Flows:     []string{"F-24"},
		Registers: []string{"XG-12"},
		Kinds:     []string{"payout"},
		SQL: `SELECT w.user_id::text, w.balance, w.topup_locked, p.total
		        FROM wallets w
		        JOIN (SELECT user_id, sum(amount) AS total FROM payout_requests
		               WHERE status IN ('pending', 'processing') GROUP BY user_id) p ON p.user_id = w.user_id
		       WHERE w.topup_locked > 0 AND p.total + w.topup_locked > w.balance`,
	},
}
