package orders

// خزينةُ المنصة — الطرفُ الرابع في كل طلب.
//
// # القاعدة
//
// **لا يُدفع لأحدٍ إلّا وخرج من الخزينة، ولا يدخل مالٌ إلّا ودخلها.** فما خرج
// بلا مصدرٍ لا يُقرأ لاحقاً، ومنصةٌ تعرف ما دفعت ولا تعرف من أين لا تعرف شيئاً.
//
// # وحسبتُها في سطرٍ واحد
//
//	ربحُ الطلب = ما دفعه الزبون − (المتجر + السائق + المندوب)
//
// وهو عمولةُ المنصة زائدَ رسم التوصيل ناقصَ أجر السائق ونصيب المندوب. **ومالُ
// المتجر ليس مصروفاً عليها، هو مالٌ يعبر.**
//
// # ولماذا يُحسب بالطرح لا بالجمع
//
// **الطرحُ لا يكذب.** لو جُمعت الأجزاء (عمولة + توصيل − سائق − مندوب) لَبقيت
// حسبةً ثانيةً بجانب الحسبة الأولى، **وحسبتان تفترقان يوماً**: يُغيَّر نصيبُ
// السائق في موضعٍ ويُنسى في الآخر، فيظهر ربحٌ لا وجود له.
//
// والطرحُ يقرأ **ما قُيّد فعلاً في الدفتر** لا ما كان يُفترض أن يُقيَّد — فإن
// رُفض قيدٌ لنقص رصيد ظهر أثرُه في الربح فوراً.

import (
	"context"

	"github.com/servacode/rahalgo/backend/internal/obligations"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// treasuryID حسابُ الخزينة، أو فراغٌ إن لم تُوسَم محفظةٌ بعد.
//
// # ولماذا من المحفظة لا من الإعدادات
//
// كان مفتاحاً في `app_settings` يحمل معرّفَ مستخدم. **والعمودُ `is_treasury`
// قائمٌ في `wallets` أيضاً** — فصار للخزينة مصدران: مفتاحٌ يقول من هي،
// وعمودٌ يقول من هي. **وإن افترقا فأيُّهما يُصدَّق؟**
//
// **والعمودُ أصدقُ**: عليه الفهرسُ الفريد الذي يمنع خزينتين، وعليه شرطُ
// `balance >= 0 OR is_treasury` الذي يسمح لها وحدَها بالسالب. **فالقاعدةُ
// تحرسه ولا تحرس المفتاح.**
//
// **وصفةٌ في حسابٍ ليست إعداداً**: هي كالدور — تُمنح لحسابٍ بعينه، ولا تُضبط
// برقمٍ في شاشة. (قرارُ المالك ٢٠٢٦-٠٨-٠٤: «كلُّ المبالغ تُضاف وتُخصم من
// محفظة الأدمن فقط» — بعد «لا أريد أن يبقى أيُّ إعداد».)
//
// **وفراغُه لا يُعطّل تسليماً**: يُسلَّم الطلبُ ويبقى الدفترُ ناقصَ طرفٍ حتى
// تُوسَم محفظة. **وطلبٌ يُرفض لأنّ صفةً لم تُمنح خسارةٌ لا تُحتمَل.**
// TreasuryID **مكشوفةٌ لمن يدفع من خارج الطلبات** — الحوافزُ مثلاً.
//
// **ومصدرٌ واحدٌ لمن هي الخزينة**: قراءةٌ ثانيةٌ في حزمةٍ أخرى تفترق يوماً،
// **فتدفع مكافأةً من حسابٍ وتُقيّد ربحاً في آخر.**
func (s *Service) TreasuryID(ctx context.Context) string {
	return s.treasuryOn(ctx, s.db)
}

// ══════════════════════════════════════════════════════════════════════
//
//	**وتُقرأ من المعاملة لا من بِركةٍ ثانية**
//
// ══════════════════════════════════════════════════════════════════════
//
// (كشفه `TestCompensateDriverOnlyOnce` ٢٠٢٦-٠٨-٢٣ — **جمودٌ حقيقيّ**.)
//
// # العطبُ الذي كان
//
// `treasuryID` كانت تقرأ من `s.db` — **أي تطلب اتّصالاً جديداً من
// البِركة**. وهي تُنادى **داخل معاملةٍ قائمةٍ** (تعويضُ السائق، وتسويةُ
// الخزينة، ونصيبُ المنصّة).
//
// **فحين ازدحمت البِركة جمد كلُّ شيء**: ثمانيةُ نداءاتٍ متزامنة، كلٌّ
// يمسك اتّصالاً بمعاملته، **ثمّ يطلب اتّصالاً تاسعاً لا يأتي** — ولا
// يُفرَج عن اتّصاله حتّى يأتي. **حلقةٌ مقفلةٌ لا تنفكّ.**
//
// **والقاعدةُ لا تراه عطباً**: تقول `idle in transaction · ClientRead`
// — أي «أنتظر أمراً من العميل». **والعميلُ ينتظر اتّصالاً من نفسه.**
//
// # ولماذا لم يظهر في الإنتاج بعد
//
// **بِركةُ الإنتاج عشرون** (`database/postgres.go`)، **والضغطُ اليوم
// طلبٌ في الدقيقة.** فالجمودُ ينتظر يومَ يزدحم — **وذلك أسوأُ يومٍ
// يظهر فيه.**
//
// # والدواءُ أن تُقرأ من نفس اليد
//
// **كلُّ من ينادي يملك `q` أصلاً** — المعاملةَ التي هو فيها. **فلا
// اتّصالَ ثانيَ ولا انتظار.**
func (s *Service) treasuryOn(ctx context.Context, q wallet.Querier) string {
	var id string
	if err := q.QueryRow(ctx,
		`SELECT user_id::text FROM wallets WHERE is_treasury LIMIT 1`).Scan(&id); err != nil {
		return ""
	}
	return id
}

// creditTreasury يُسوّي نصيبَ المنصة من الطلب — **بالفرق لا بالمجموع**.
//
// # لماذا الفرق
//
// التسويةُ تقع على مرحلتين: **مستحقُّ المتجر عند الاستلام**، وأجرُ السائق
// ونصيبُ المندوب عند التسليم. **فتُنادى هذه مرّتين للطلب الواحد.**
//
// ولو قيّدت المجموعَ في كلِّ مرّةٍ **لتضاعف ربحُ الطلب** — فتقرأ المنصةُ ضعفَ
// ما كسبت وتبني عليه قراراً.
//
// **فتُقيّد ما بقي**: تحسب النصيبَ كاملاً بحاله الآن، وتطرح ما قُيّد سابقاً،
// وتضع الفرق. **ونداءٌ ثالثٌ بلا تغيّرٍ يضع صفراً ولا يكتب شيئاً.**
//
// # وما دفعه الزبونُ يُقرأ من واقعه لا من عمود
//
//   - **النقديُّ لا يُحسب حتى يُسلَّم**: `cash_due` وعدٌ لا قبض. وحسبانُه عند
//     الاستلام يجعل الخزينةَ رابحةً قبل أن يُدفع لها شيء.
//   - **وما رُدَّ يُطرح**: طلبٌ استُرجع ثمنُه لم يُدفع للمنصة، **وإبقاؤه في
//     الحساب يُظهر ربحاً من طلبٍ خسرته.**
func (s *Service) creditTreasury(ctx context.Context, q wallet.Querier, orderID, actorID string) error {
	tid := s.treasuryOn(ctx, q)
	if tid == "" {
		return nil
	}
	// **النموذج ٢: من الوقائع بلا حدٍّ للبضاعة** (`creditTreasuryGoodsOutside`) — والتوصيلةُ
	// على مسارها (لا بضاعةَ فيها أصلاً، ونقدُها يُقبض عند الاستلام).
	var model int16
	var mkind string
	if err := q.QueryRow(ctx, `SELECT money_model, kind FROM orders WHERE id = $1`, orderID).
		Scan(&model, &mkind); err != nil {
		return err
	}
	if model == MoneyModelGoodsOutside && mkind != KindMerchantDelivery {
		return s.creditTreasuryGoodsOutside(ctx, q, tid, orderID, actorID)
	}
	var walletPaid, cashDue, goods, collected, lost, usdSYP int64
	var status, kind string
	if err := q.QueryRow(ctx,
		`SELECT wallet_paid, cash_due, status, kind,
		        -- **ونقدُ التوصيلة ما قُبض فعلاً** (قرارُ المالك ٢٠٢٦-١٠-١٥) — «أنا نقداً»
		        -- يُقبض عند الاستلام لا التسليم، فيُقرأ من الصندوق لا من الحال.
		        -- **وما ردّه السائقُ للمستلِم يُطرح** (قرارُ المالك ٢٠٢٦-١٠-٢٧) — سطرٌ سالب.
		        CASE WHEN kind = 'merchant_delivery'
		             THEN COALESCE((SELECT sum(e.amount) FROM driver_cash_entries e
		                            WHERE e.ref = orders.id::text
		                              AND e.kind IN ('order_collection', 'recipient_cash_returned')), 0)
		             ELSE 0 END,
		        -- **وما دفعه السائقُ للمتجر لا الثمنُ كلُّه** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
		        -- مع متجرٍ تابعٍ يدفع الثمنَ ناقصَ العمولة، **فتبقى العمولةُ للمنصّة.**
		        -- وعمودُ custom_store_paid فارغٌ في الطلبات القديمة: الثمنُ كلُّه كما كان.
		        CASE WHEN kind = 'custom' AND custom_mode = 'purchase'
		             THEN COALESCE(custom_store_paid, custom_goods_amount, 0) ELSE 0 END,
		        -- **ومشترياتٌ انتهت بلا تسليمٍ بعد الشراء: ما دفعه السائقُ للمتجر خسارة**
		        -- (قرارُ المالك ٢٠٢٦-١٠-١٦). **ولا يُكتب custom_store_paid إلّا بعد شراءٍ وقع**
		        -- (settleCustomLostGoods) — فطلبٌ فشل قبل الشراء لا خسارةَ فيه.
		        CASE WHEN kind = 'custom' AND custom_mode = 'purchase'
		              AND status IN ('failed', 'cancelled', 'rejected')
		             THEN COALESCE(custom_store_paid, 0) ELSE 0 END,
		        -- **وثمنٌ بالدولار نقدٌ مرّ بيد السائق بمعادله** (قرارُ المالك ٢٠٢٦-١١-٠٩).
		        goods_usd_syp
		 FROM orders WHERE id = $1`, orderID).
		Scan(&walletPaid, &cashDue, &status, &kind, &collected, &goods, &lost, &usdSYP); err != nil {
		return err
	}
	// ══════════════════════════════════════════════════════════════════
	// **والمدفوعُ من المحفظة يُقرأ من قيود الدفع لا من العمود** (قرارُ المالك ٢٠٢٦-١٠-٢٧)
	// ══════════════════════════════════════════════════════════════════
	//
	// **`wallet_paid` ينزل حين يُحذف صنفٌ غيرُ متوفّر** (`MarkItemUnavailable` — الخطوة ٦)
	// **ويُكتب الفرقُ قيدَ `refund` معه.** فلو أُخذ العمودُ مدفوعاً ثمّ طُرح كلُّ `refund`
	// لَطُرح الردُّ مرّتين: طلبٌ ٣٥٠٠ رُدّ منه ٦٠٠ قُيّد ربحُه ٤٠ لا ٦٤٠، واختلّ `FI-06.a`.
	//
	// **والقيدُ لا ينزل**: `order_payment` هو ما خرج من المحفظة فعلاً، والردودُ كلُّها
	// تُطرح تحت مرّةً واحدة. **والعمودُ يبقى لما بقي مدفوعاً** — فيُردّ عند الإلغاء
	// الباقي لا الأصل. وفي سائر الطلبات (العاديّ والخاصّ والتوصيلة) القيدُ = العمود.
	//
	// **وطلبٌ بلا قيدِ دفعٍ أصلاً يبقى على عموده** — شاهدُه الوحيد (وغيابُ القيد خرقٌ
	// يقرؤه `FI-04.b`، لا تُعيد الخزينةُ كتابتَه بصمت).
	var ledgerPaid int64
	var payments int
	if err := q.QueryRow(ctx, `
		SELECT -COALESCE(sum(amount), 0), count(*) FROM wallet_transactions
		WHERE ref = $1 AND kind = 'order_payment'`, orderID).Scan(&ledgerPaid, &payments); err != nil {
		return err
	}
	if payments > 0 {
		walletPaid = ledgerPaid
	}
	// **والاسترجاعُ لا يُلغي قبضاً وقع.**
	//
	// كان الشرطُ `status == StDelivered` وحدَه — **فطلبٌ نقديٌّ سُلّم ثمّ
	// استُرجع تُقرأ حالتُه `refunded` فيصير المقبوضُ صفراً**، والزبونُ قبضه
	// السائقُ فعلاً وهو في صندوقه الآن. **فتُقيَّد الخسارةُ مرّتين**: مرّةً
	// بأنّ المالَ لم يدخل، ومرّةً بأنّه رُدّ.
	//
	// وقع فعلاً في `#1003`: طلبٌ قدرُه ٢٢٬٠٠٠ خسرت فيه الخزينةُ ٣٩٬٨٠٠،
	// **وأجرُ السائق وحدَه سبعةُ آلاف.**
	//
	// **و`refunded` لا تأتي إلّا من `delivered`** (خارطةُ `statuses.go`) —
	// فوجودُها إقرارٌ بأنّ المالَ قُبض. **والالتزامُ المقابلُ يُقيَّد وحدَه
	// في `refund`**، وهذا هو التمييزُ المحاسبيُّ بين قبضٍ وقع والتزامٍ نشأ.
	paid := walletPaid
	if status == StDelivered || status == StRefunded {
		paid += cashDue
		// **ومعادلُ ثمنٍ بالدولار مقبوضٌ كالنقد** (٢٠٢٦-١١-٠٩) — ثمّ يُطرح ما دُفع للمتجر منه تحت،
		// **فيبقى للخزينة عمولةُ المتجر التابع** كما في الليرة تماماً.
		paid += usdSYP
	}
	// ══════════════════════════════════════════════════════════════════
	// **والتوصيلةُ تقرأ نقدَها من الصندوق لا من حالها** (قرارُ المالك ٢٠٢٦-١٠-١٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **«أنا نقداً» يُقبض عند الاستلام** — وتوصيلةٌ فشلت بعده بذنب المستلِم قُبض نقدُها
	// وهي `failed`: **لو قُرئ بالحال لَحُسب صفراً فخسرت الخزينةُ أجرَ السائق وهي قبضت.**
	// والمسلَّمةُ قبضت نقدَها كلَّه فالرقمُ هو هو.
	if kind == KindMerchantDelivery {
		paid = walletPaid + collected
	}
	// **وثمنُ بضاعة المشتريات مالُ المكتب يعود إليه** (قرارُ المالك ٢٠٢٦-١٠-١٣) — دفعه نقداً
	// للسائق واستردّه، **فليس ربحاً ولا يُقيَّد.** يُطرح من المدفوع، ويبقى نصيبُ المنصّة من الأجرة.
	if goods > 0 && paid > 0 && lost == 0 {
		if goods > paid {
			goods = paid
		}
		paid -= goods
	}
	// **وتصحيحُ جواب العمولة بعد التسليم** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — سطرُ صندوقٍ بالفرق.
	var fix int64
	if err := q.QueryRow(ctx, `SELECT COALESCE(sum(amount), 0)::bigint FROM driver_cash_entries
		WHERE ref = $1 AND kind = 'store_commission_fix'`, orderID).Scan(&fix); err != nil {
		return err
	}
	paid += fix
	// **والبضاعةُ الضائعةُ خرجت من سلفة المكتب ولم يقبضها أحد** — تُطرح فيصير الربحُ سالباً بها.
	paid -= lost

	// **ما قُيّد للأطراف وما رُدَّ للزبون وما سبق أن أخذته الخزينة** — ثلاثةٌ
	// تُقرأ من الدفتر في نداءٍ واحد. **والقراءةُ من الدفتر لا من المعادلة**:
	// قيدٌ رُفض لنقص رصيدٍ يظهر أثرُه هنا فوراً.
	// **و`merchant_cash_accrued` نصيبُ طرفٍ لا ربحُ منصة** — التزامٌ نقديٌّ نشأ
	// للمتجر (طريقةُ تسويته «نقد»). **فيُجمَع مع أنصبةِ الأطراف** كي لا تحسبه
	// الخزينةُ ربحاً وهو مالٌ تدين به المنصةُ للمتجر (قرارٌ ماليٌّ ٢٠٢٦-٠٩-٢٧).
	// **وعكسُه بالنوع نفسِه سالباً** فيتصافى في المجموع نفسِه.
	// **و`merchant_cash_paid` تسويةُ التزامٍ لا نصيبُ طرف** — فلا تدخل هنا (تُحسَب
	// خروجَ نقدٍ خارجيّاً في مصالحة FI-12 العامّة لا في ربح الطلب).
	var toParties, refunded, posted int64
	if err := q.QueryRow(ctx, `
		SELECT
			COALESCE(sum(amount) FILTER (WHERE kind IN
				('merchant_earning','driver_earning','commission','merchant_cash_accrued',
				 'custom_goods_return')), 0),
			COALESCE(sum(amount) FILTER (WHERE kind = 'refund'), 0),
			COALESCE(sum(amount) FILTER (WHERE kind = 'platform_profit'), 0)
		FROM wallet_transactions WHERE ref = $1`, orderID).
		Scan(&toParties, &refunded, &posted); err != nil {
		return err
	}

	delta := (paid - refunded - toParties) - posted
	if delta == 0 {
		return nil
	}
	_, err := s.wallet.ApplyTx(ctx, q, tid, delta, "platform_profit",
		orderID, "تسويةُ نصيب المنصة", &actorID)
	return err
}

// DebitTreasury يخصم من الخزينة مالاً خرج منها خارج تسوية الطلب.
//
// **تعويضُ سائقٍ أو بضاعةٍ لم تُسترَدّ مالٌ من جيب المنصة** — ولو قُيّد للطرف
// وحده لظهرت المنصةُ رابحةً وهي تدفع. وهو ما كان يقع: الأرباحُ جمعُ عمولات،
// **والعمولةُ لا تعرف أن شيئاً خرج.**
func (s *Service) DebitTreasury(ctx context.Context, q wallet.Querier, amount int64, ref, note, actorID string) error {
	tid := s.treasuryOn(ctx, q)
	if tid == "" || amount <= 0 {
		return nil
	}
	// **`platform_expense` لا `platform_profit`**: هذه نفقةٌ قرّرها إنسان،
	// **والمحرّكُ يجمع أرباحَه ليعرف كم بقي عليه** — فلو وجدها بينها لحسبها
	// من عمله وصحّحها، **فيمحو تعويضاً وقع فعلاً.**
	_, err := s.wallet.ApplyTx(ctx, q, tid, -amount, "platform_expense",
		ref, note, &actorID)
	return err
}

// CreditTreasuryTx يُعيد حسابَ نصيب المنصة من خارج المحرّك — بعد إرجاعٍ أو
// تعويضٍ يقرّره إنسان.
//
// **ويُنادى داخل معاملة المستدعي**: قيدُ الإرجاع ونصيبُ الخزينة إمّا يقعان
// معاً أو لا يقع أحدُهما — **ودفترٌ نصفُه مكتوبٌ أسوأُ من دفترٍ لم يُكتب.**
func (s *Service) CreditTreasuryTx(ctx context.Context, q wallet.Querier, orderID, actorID string) error {
	return s.creditTreasury(ctx, q, orderID, actorID)
}

// CreditTreasuryDirect يقيّد مبلغاً موجباً للخزينة بمرجعٍ حرّ.
//
// **وتختلف عن `CreditTreasuryTx`**: تلك تحسب نصيبَ المنصة من طلبٍ بعينه
// **فرقاً بين ما قُبض وما دُفع**، وهذه **تقيّد مبلغاً بعينه** جاء من خارج
// الطلب — استردادُ مطالبةٍ من متجر مثلاً.
//
// **ولولاها لَخُصم من المتجر ولم يعد شيءٌ إلى الخزينة** — فتبدو المنصةُ خاسرةً
// وقد استُرِدّ لها. **والربحُ الذي لا يعرف ما عاد إليه ليس ربحاً.**
func (s *Service) CreditTreasuryDirect(ctx context.Context, q wallet.Querier,
	amount int64, ref, note, actorID string) error {
	if amount <= 0 {
		return nil
	}
	tid := s.treasuryOn(ctx, q)
	if tid == "" {
		return nil
	}
	_, err := s.wallet.ApplyTx(ctx, q, tid, amount, "platform_profit", ref, note, &actorID)
	return err
}

// CreditTreasuryDirectID كـ`CreditTreasuryDirect` **ويُرجع رقمَ القيد** — صفرٌ إن
// لم تكن خزينة.
//
// (قسمُ الديون ٢٠٢٦-١٠-٠٤: دينٌ يُسدَّد بالمكتب أو من شحنٍ يعود إلى الخزينة،
// **وسطرُ تسويته يُوصَل بقيدِه** كما يُوصَل اقتطاعُ المستحقّ.)
func (s *Service) CreditTreasuryDirectID(ctx context.Context, q wallet.Querier,
	amount int64, ref, note, actorID string) (int64, error) {
	if amount <= 0 {
		return 0, nil
	}
	tid := s.treasuryOn(ctx, q)
	if tid == "" {
		return 0, nil
	}
	_, txID, err := s.wallet.ApplyTxID(ctx, q, tid, amount, "platform_profit", ref, note, &actorID)
	return txID, err
}

// PayDebtFromCreditTx **مالٌ دخل محفظةَ صاحبه يسدّ دينَه أوّلاً** — مكافأةٌ أو تعويض
// (قرارُ المالك ٢٠٢٦-١٠-١٥). يُقتطع ويعود إلى الخزينة بمرجع المصدر، **ويُخبَر
// صاحبُه في المعاملة نفسِها.** `from` كلمةُ الكشف: «مكافأة» · «تعويض».
//
// **والمرجعُ لا يكون رقمَ طلب** — `creditTreasury` تجمع `platform_profit` بمرجعه
// فتمحو قيداً لم تكتبه.
func (s *Service) PayDebtFromCreditTx(ctx context.Context, q wallet.Querier,
	userID string, credit int64, ref, from, actorID string) (int64, error) {
	var actor *string
	if actorID != "" {
		actor = &actorID
	}
	return obligations.PayFromCredit(ctx, q, userID, credit, ref, actor, obligations.CreditPay{
		Wallet: s.wallet, TreasuryID: s.treasuryOn(ctx, q),
		Method: obligations.MethodEarning, From: from,
	})
}
