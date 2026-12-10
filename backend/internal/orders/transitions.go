package orders

import (
	"context"
	"errors"
	"fmt"
	"github.com/servacode/rahalgo/backend/internal/obligations"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/pricing"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// Transition ينفّذ انتقال حالة بعد التحقق من شرعيته للأدوار الفاعلة،
// ويسجل الحدث، ويطلق التسويات (استرجاع المحفظة، تحرير كود الخصم) عند الإغلاق.
// Transition ينقل الطلبَ في مساره.
//
// `failReason` رمزُ سببٍ من `FailReasons` — يلزم عند `failed` ومنه يُشتقّ
// الذنبُ الذي يقرّر التعويض. **ويُهمَل في غيرها.**
func (s *Service) Transition(ctx context.Context, actorID string, actorRoles []string, orderID, to, note string) (*Order, error) {
	return s.TransitionWithReason(ctx, actorID, actorRoles, orderID, to, note, "")
}

// TransitionWithReason كالسابقة، ومعها سببُ التعذّر المُصنَّف.
func (s *Service) TransitionWithReason(ctx context.Context, actorID string, actorRoles []string, orderID, to, note, failReason string) (*Order, error) {
	return s.transitionTx(ctx, actorID, actorRoles, orderID, to, note, failReason, "", nil)
}

// TransitionWithReasonHook كـ`TransitionWithReason` ومعها **مِعراضٌ يُكتب في معاملة الانتقال نفسِها**
// قبل التثبيت — **وسقوطُه يُسقط الانتقال**. (شام كاش عند التسليم، قرارُ المالك ٢٠٢٦-١١-١٠.)
func (s *Service) TransitionWithReasonHook(ctx context.Context, actorID string, actorRoles []string, orderID, to, note, failReason string, hook func(context.Context, dbtx.Querier) error) (*Order, error) {
	return s.transitionTx(ctx, actorID, actorRoles, orderID, to, note, failReason, "", hook)
}

// TransitionAudited **انتقالٌ يحمل أثرَه في معاملته** — `XG-20` · `AQ-4`.
//
// ══════════════════════════════════════════════════════════════════════
// **ولماذا مِعراضٌ لا نداءٌ بعد التثبيت**
// ══════════════════════════════════════════════════════════════════════
//
// **«تدخّلاتُ الطلبات الحرجة» في نصّ العقد** — **وتدخّلُ موظّفٍ يُطلق
// تسوياتٍ ماليّةً معاكسة**: إلغاءٌ أو استرجاعٌ بيده.
//
// **وتقييدُ الأثر بعد التثبيت يترك النافذةَ نفسَها**: **الانتقالُ ثبت
// والأثرُ سقط** — **فلا يُعرَف من حرّك الطلبَ ولا لماذا.**
//
// **ولا يُبنى انتقالٌ ثانٍ بيد**: **آلةُ الحال واحدة** — والمِعراضُ
// يمرّر منفّذَها ليُكتب الأثرُ تحته.
//
// **و`hook` يقع قبل التثبيت** — فسقوطُه يُسقط الانتقالَ كلَّه.
func (s *Service) TransitionAudited(ctx context.Context, actorID string, actorRoles []string, orderID, to, note string, hook func(context.Context, dbtx.Querier) error) (*Order, error) {
	return s.transitionTx(ctx, actorID, actorRoles, orderID, to, note, "", "", hook)
}

// transitionTx **آلةُ الحال الواحدة.**
//
// `fault` **ذنبٌ يكتبه المكتبُ صراحةً** — وحدَه في إنهاء الإدارة عند باب الزبون
// (`ResolveDoor`)؛ **وفارغُه يعني «من السبب»** كما كان.
func (s *Service) transitionTx(ctx context.Context, actorID string, actorRoles []string, orderID, to, note, failReason, fault string, hook func(context.Context, dbtx.Querier) error) (*Order, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	lo, err := lockOrderTx(ctx, tx, orderID)
	if err != nil {
		return nil, err
	}

	// **الوضعُ يُنقّي الأدوارَ ثم تُسأل الخريطة** — فحكمُ السياسة في الخادم
	// لا في الشاشة. (انظر modes.go)
	//
	// وبلا مخزن إعدادات يُفترض «المتجر يدير»: هو الأصل، **والافتراضُ عند
	// الجهل يجب أن يكون أقلَّ الوضعين تدخّلاً من المنصة**.
	// ══════════════════════════════════════════════════════════════════
	// **وما يُقرأ داخلَ المعاملة يُقرأ منها** — `XG-48`
	// ══════════════════════════════════════════════════════════════════
	//
	// **وكانت هذه القراءاتُ تذهب إلى المَسبَح والمعاملةُ في اليد**:
	// نمطُ الإدارة · ومهلةُ تدارُك الزبون · ونسبةُ عمولة المتجر ·
	// ونسبةُ تعويض السائق. **فالنداءُ يمسك وصلةً ويطلب ثانية.**
	//
	// **وسقفُ المَسبَح في الإنتاج عشرون**: **عشرون انتقالاً متزامناً
	// تمسك العشرين ثمّ يطلب كلٌّ منها ثانيةً** — **جمودٌ لا يفكّه
	// إلّا انتهاءُ ما لا يستطيع أن ينتهي.**
	//
	// **وقيس بمَسبَحٍ سقفُه واحد**: **جمد بابُ الانتزاع حتّى انفجرت
	// مهلتُه** (دورةُ ٤٩).
	//
	// **والآلةُ نفسُها التي أصلحت `CreateTx`** (دورةُ ٣٩): `s.on(tx)`
	// **تبني وحدةً قراءتُها من المعاملة** — **ولا دالّةَ `…Tx`
	// موازيةٌ تُكتب ولا معجمَ إعداداتٍ ثانٍ.**
	unit := s.on(tx)
	ap, err := unit.applyTransitionTx(ctx, tx, lo, transitionReq{
		actorID: actorID, actorRoles: actorRoles, to: to, note: note,
		failReason: failReason, fault: fault, hook: hook,
	})
	if err != nil {
		return nil, err
	}
	if ap.blocked {
		return unit.merchantBlocked(ctx, tx, orderID, actorID, lo.from, lo.kind, failReason, fault, note,
			lo.driverID, lo.deliveryFee)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.afterTransition(ctx, ap)
}

// ══════════════════════════════════════════════════════════════════════
// **الآلةُ ثلاثُ قطع — وطريقُها واحد** (طلبٌ بعدّة محطّات، ٢٠٢٦-١١-٠٥)
// ══════════════════════════════════════════════════════════════════════
//
//	transitionTx = Begin → lockOrderTx → applyTransitionTx → Commit → afterTransition
//
// **والقطعُ هي الشيفرةُ نفسُها حرفاً** — **فلا يتبدّل طلبُ المتجر الواحد**
// (`TestSingleStore_Unchanged`). **وفعلُ القسم** (`parts.go`) يقفل الطلبَ ثمّ
// يكتب قسمَه ثمّ يُجري الانتقالَ الذي يتبعه **في المعاملة نفسِها** — `XG-46`:
// **لا `s.Transition` داخلَ معاملة**، فوصلةٌ ثانيةٌ على صفٍّ مقفولٍ جمود.

// lockedOrder **صفُّ الطلب كما قفلته الآلة** — ما يُقرّر به الانتقال.
type lockedOrder struct {
	id         string
	from       string
	driverID   *string
	walletPaid int64
	cashDue    int64
	// deliveryFee **أجرُ السائق المعتمَد** (`driver_fee`) — انظر `lockOrderTx`.
	deliveryFee    int64
	customReserved int64
	customerID     string
	promoCode      string
	kind           string
	// origin **أصلُ الطلب** — طلبُ الواتساب يُلغيه المكتب (٢٠٢٦-١١-٠٥).
	origin string
	// stops **عددُ متاجر الطلب** — وفوق الواحد فرعُ المحطّات.
	stops int
	// walletScope **شو بيندفع من المحفظة** — none | full | delivery (هجرة ٠٥٢٦).
	walletScope string
	// moneyModel **نموذجُ المال** (هجرة ٠٥٣٢) — ٢: البضاعةُ خارجَ كلّ حساب (`money_model2.go`).
	moneyModel int16
	// tipReserved **إكراميةُ الكابتن المحجوزة** (هجرة ٠٥٥٩) — صفرٌ = لا شي يتسوّى.
	tipReserved int64
}

// lockOrderTx **يقفل صفَّ الطلب ويقرؤه** — أوّلُ ما في كلّ انتقالٍ وكلّ فعلِ قسم.
func lockOrderTx(ctx context.Context, tx pgx.Tx, orderID string) (*lockedOrder, error) {
	lo := &lockedOrder{id: orderID}
	// **و`deliveryFee` هنا أجرُ السائقِ المعتمَد (`driver_fee`) لا ما يدفعه
	// الزبون** (٢٠٢٦-٠٩-٢٧): يُقرأ لتسويةِ أجرِ السائق وتعويضِه وحدَهما، **فعرضُ
	// «توصيلٌ مجّانيّ» يُصفّر `delivery_fee` (دفعُ الزبون) ولا يُصفّر أجرَ من
	// قاد** — والفرقَ تموّله الخزينة. (للطلبات القديمة `driver_fee=delivery_fee`.)
	err := tx.QueryRow(ctx, `
		SELECT status, driver_id, wallet_paid, cash_due, driver_fee,
		       -- **والتوصيلةُ بلا زبون** («لدي توصيلة») — NULL في نصٍّ يُسقط
		       -- كلَّ انتقالٍ لها: قبولَ السائق واستلامَه وتسليمَه.
		       COALESCE(customer_id::text, ''),
		       COALESCE(promo_code,''), kind, custom_reserved_amount, origin, stops, wallet_scope,
		       money_model, tip_reserved
		FROM orders WHERE id = $1 FOR UPDATE`, orderID).
		Scan(&lo.from, &lo.driverID, &lo.walletPaid, &lo.cashDue, &lo.deliveryFee, &lo.customerID,
			&lo.promoCode, &lo.kind, &lo.customReserved, &lo.origin, &lo.stops, &lo.walletScope,
			&lo.moneyModel, &lo.tipReserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return lo, nil
}

// transitionReq **ما طُلب من الآلة.**
type transitionReq struct {
	actorID    string
	actorRoles []string
	to, note   string
	failReason string
	fault      string
	hook       func(context.Context, dbtx.Querier) error
	// fromParts **انتقالٌ تبع فعلَ قسم** (`parts.go`) — أقسامُه كُتبت قبله.
	fromParts bool
	// handover **المكتبُ يرسل سائقاً آخرَ يستلم البضاعةَ من الأوّل** (٥أ) — استثناءُ G5 الوحيد.
	handover bool
}

// appliedTransition **ما وقع في المعاملة** — يقرؤه ما بعد التثبيت.
type appliedTransition struct {
	lo         *lockedOrder
	req        transitionReq
	to, note   string
	endedBy    string
	effFault   string
	done       settled
	codeRt     *codeRoute
	lateCancel bool
	// blocked **تعذّرٌ عند باب المتجر** — `merchantBlocked` يُكمل بنفسه.
	blocked bool
}

// applyTransitionTx **جسمُ الانتقال داخلَ المعاملة** — من فحص الأدوار إلى الحدث والتسوية.
//
// **ولا يثبّت ولا يُخطر** — ذاك لمن ناداه (`transitionTx` وفعلُ القسم).
func (s *Service) applyTransitionTx(ctx context.Context, tx pgx.Tx, lo *lockedOrder, req transitionReq) (*appliedTransition, error) {
	// **والمحرّكُ هنا وحدةُ المعاملة** (`s.on(tx)`) — كلُّ قراءةٍ منها.
	unit := s
	orderID := lo.id
	from, driverID := lo.from, lo.driverID
	walletPaid, cashDue, deliveryFee, customReserved := lo.walletPaid, lo.cashDue, lo.deliveryFee, lo.customReserved
	customerID, promoCode, kind, origin := lo.customerID, lo.promoCode, lo.kind, lo.origin
	actorID, actorRoles, to, note := req.actorID, req.actorRoles, req.to, req.note
	failReason, fault, hook := req.failReason, req.fault, req.hook
	var err error

	selfManage := unit.MerchantsSelfManage(ctx)
	effRoles := rolesUnderMode(selfManage, from, to, actorRoles, driverID != nil)
	// **وفي التوصيلة المتجرُ مُنشئٌ لا بائع** (الخطوة ١٨) — فلا يُسقَط دورُه
	// في وضع «المنصّة تدير» حين يُلغي توصيلتَه هو. **والآلةُ تحصره** قبل
	// الاستلام (`merchantDeliveryEdges`)، **والملكيّةُ يحرسها بابُه**.
	if kind == KindMerchantDelivery && to == StCancelled &&
		slices.Contains(actorRoles, "merchant") && !slices.Contains(effRoles, "merchant") {
		effRoles = append(effRoles, "merchant")
	}
	// **وطلبُ الواتساب منشئُه المكتب** (قرارُ المالك ٢٠٢٦-١١-٠٥) — يولد في الطابور بلا «تحويلٍ لمتجر»،
	// **فلا يُسقَط دورُ العمليّات حين تُلغيه قبل الاستلام** كما لا يُسقَط دورُ المتجر في توصيلته.
	// (وإلّا فـ«بعد التحويل لا تُلغي العمليّات» تجعل طلباً كتبه الموظّفُ لا يلغيه إلّا المالك.)
	if origin == OriginWhatsApp && to == StCancelled && !pastPickup[from] &&
		slices.Contains(actorRoles, "ops") && !slices.Contains(effRoles, "ops") {
		effRoles = append(effRoles, "ops")
	}
	if !canTransition(kind, from, to, effRoles) {
		return nil, ErrBadTransition
	}
	endedBy := authorizingRole(kind, from, to, effRoles)
	// ══════════════════════════════════════════════════════════════════
	// **وطلبٌ بعدّة محطّات: القبولُ والرفضُ لكلّ قسم** (`parts.go`، G1/G2/G6)
	// ══════════════════════════════════════════════════════════════════
	//
	// **ولا تتبدّل الآلةُ لطلب المتجر الواحد بحرف** (`stops = 1`). **وما جاء من
	// فعل قسمٍ** (`fromParts`) كُتبت أقسامُه قبله فلا يُعاد.
	if lo.stops > 1 && !req.fromParts {
		g, err := unit.partGatesTx(ctx, tx, lo, actorID, to, note, endedBy)
		if err != nil {
			return nil, err
		}
		if g.to != to {
			to, note = g.to, g.note
			endedBy = authorizingRole(kind, from, to, effRoles)
		}
	}
	// **ومحطّاتُ السائق** (G3 · G5 · G8، `parts_stops.go`) — للطلب بعدّة محطّات وحدَه.
	if lo.stops > 1 {
		if err := unit.stopGatesTx(ctx, tx, lo, req, to); err != nil {
			return nil, err
		}
	}
	// لا استلام بلا سائق مسند
	if (to == StAtPickup || to == StPickedUp) && driverID == nil {
		return nil, ErrNeedsDriver
	}
	// **وأمانةُ الواتساب لا تنزل للسائقين قبل موقع صاحبها** (قرارُ المالك ٢٠٢٦-١١-١١) — لا بيد المكتب
	// ولا بكنسة: سائقٌ يُرسَل إلى لا مكان. **وتنزل وحدَها حين يصل** (`ApplyWhatsAppPickup`).
	//
	// **إلّا إنزالَ الموظّف بيده** (قرارُ المالك ٢٠٢٦-١١-٢٩: «إذا ما بعتو الموقع فينا ننزّل الطلب
	// للكباتن») — الكابتنُ يتّصل بالطرف الآخر. فالحارسُ للإنزال التلقائيّ وحدَه: بلا فاعل، أو
	// إنزالُ موافقة البوت (`waBotApproveNote`)، أو الإنزالُ التلقائيّ بعد القبول (`autoDispatchNote`).
	if origin == OriginWhatsApp && to == StDispatching && (actorID == "" || note == waBotApproveNote || note == autoDispatchNote) {
		var waiting bool
		if err := tx.QueryRow(ctx,
			`SELECT `+WAHeldSQL("")+` FROM orders WHERE id = $1`, orderID).
			Scan(&waiting); err != nil {
			return nil, err
		}
		if waiting {
			return nil, ErrWAPickupPending
		}
	}
	// **وطلبُ البوت لا يُقبل ولا ينزل بلا أجرة** (قرارُ المالك ٢٠٢٦-١١-٢٧) — يولد معلّقاً بأجرة صفر، والموظّفُ
	// يكتبها عند الموافقة (`ApproveWABotOrder`). فلا زرَّ قبولٍ عامٌّ ولا كنسةٌ تُرسل كابتناً بلا أجر.
	if origin == OriginWhatsApp && from == StPending && (to == StAccepted || to == StDispatching) {
		var bot bool
		var fee int64
		if err := tx.QueryRow(ctx,
			`SELECT wa_bot, delivery_fee FROM orders WHERE id = $1`, orderID).Scan(&bot, &fee); err != nil {
			return nil, err
		}
		if bot && fee <= 0 {
			return nil, ErrWAFeeRequired
		}
	}

	// **ولا يبدأ الخاصُّ قبل أن يُوثَّق ما اتُّفق عليه.**
	//
	// (تصحيحُ المالك ٢٠٢٦-٠٨-٠٩: «لازم فتح دردشة مع الزبون لمعرفة التفاصيل…
	//  وبعد الاتّفاق وتوثيق البيانات يبدأ السائق».)
	//
	// **والتوثيقُ هو الحجّة**: من اشترى بلا اتّفاقٍ مكتوبٍ يقف عند الباب
	// **بكلمةٍ ضدّ كلمة** — لا العملياتُ تحكم ولا هو يستردّ.
	//
	// **وفي المحرّك لا في الشاشة**: زرٌّ يُخفى يُلتفّ عليه.
	if kind == KindCustom && to == StPickedUp {
		var agreed *time.Time
		var confVersion *int64
		var quoteVersion int64
		var goodsPending bool
		if err := tx.QueryRow(ctx,
			`SELECT custom_agreed_at, quote_confirmed_version, quote_version, custom_goods_pending
			 FROM orders WHERE id = $1`, orderID).
			Scan(&agreed, &confVersion, &quoteVersion, &goodsPending); err != nil {
			return nil, err
		}
		if agreed == nil {
			return nil, ErrCustomNotAgreed
		}
		// **وفي المشتريات لا «تم شراء المطلوب» قبل توثيق الثمن** (٢٠٢٦-١٠-٠٣).
		if goodsPending {
			return nil, ErrGoodsPending
		}
		// **ولا يبدأ الشراءُ قبل أن يؤكّد الزبونُ العرضَ الحاليّ** — Batch 2a:
		// **تأكيدٌ لنسخةٍ سابقةٍ لا يُقفِل السعرَ الحاليّ** (قفلُ السعر، قرارُ
		// المالك). **وفي المحرّك لا في الشاشة** — زرٌّ يُخفى يُلتفّ عليه.
		if confVersion == nil || *confVersion != quoteVersion {
			return nil, ErrQuoteNotConfirmed
		}
	}
	// **ولا «استلمت» في «إحضار» قبل موافقة المتجر على المبلغ** (قرارُ المالك ٢٠٢٦-١٠-١٦) —
	// `fetch_amount.go`. **وفي المحرّك**: بابُ السائق وبابُ المكتب يمرّان هنا.
	if kind == KindMerchantDelivery && to == StPickedUp {
		if err := requireFetchAmountApproved(ctx, tx, orderID); err != nil {
			return nil, err
		}
	}
	// ══════════════════════════════════════════════════════════════════
	// **ولا تسليمَ والسعرُ الجديدُ بانتظار تأكيد الزبون** (قرارُ المالك ٢٠٢٦-١٠-١٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **المكتبُ يرفع سعرَ الخاصّ بعد الاستلام** (`AdminOverrideCustomQuote`) — والطلبُ
	// يمضي في طريقه، **لكنّ الزبونَ لا يُسلَّم ما لم يؤكّد ما سيدفعه.** وهي أختُ بوّابة
	// الاستلام أعلاه، **وفي المحرّك لا في الشاشة**: بابُ المكتب وبابُ السائق يمرّان هنا.
	if kind == KindCustom && to == StDelivered {
		var confVersion *int64
		var quoteVersion int64
		if err := tx.QueryRow(ctx,
			`SELECT quote_confirmed_version, quote_version FROM orders WHERE id = $1`, orderID).
			Scan(&confVersion, &quoteVersion); err != nil {
			return nil, err
		}
		// **وتأكيدٌ قائمٌ بنسخةٍ سبقتها أخرى** هو علامةُ «بانتظار إعادة التأكيد»:
		// الزيادةُ بعد الاستلام تُبقي القديمَ وتزيد النسخة (`applyCustomQuoteTx`).
		if confVersion != nil && *confVersion != quoteVersion {
			return nil, ErrQuoteReconfirmPending
		}
	}

	// ══════════════════════════════════════════════════════════════════
	// **والسببُ يخصّ مرحلتَه — وإلّا رُدّ** (قرارُ المالك ٢٠٢٦-١٠-٠٢)
	// ══════════════════════════════════════════════════════════════════
	//
	// **قِيس على التجهيز**: «الزبونُ غير موجود» قُبل والسائقُ عند المتجر،
	// و«المتجرُ مغلق» قُبل وهو عند باب الزبون — **وكلُّ واحدةٍ دفعت تعويضاً.**
	// **وفي المحرّك لا في المعالِج**: بابٌ ثانٍ يُفشل طلباً يمرّ من هنا أيضاً.
	//
	// **والفراغُ يمرّ** — التدخّلُ اليدويُّ الموقَّع لا رمزَ له، وسببُه نصٌّ
	// إلزاميٌّ في بابه.
	//
	// ══════════════════════════════════════════════════════════════════
	// **وعند باب الزبون لا يُنهي إلّا المكتبُ بذنبٍ يكتبه** (مساءَ ٢٠٢٦-١٠-٠٢)
	// ══════════════════════════════════════════════════════════════════
	//
	// «ويبقى الطلبُ مع السائق إلى أن تُحلّ القصّة… وقتها الإدارةُ هي تُنهي
	// الطلبَ من عندها.» **والخارطةُ لا تعطي السائقَ هذا الانتقال**، **وانتقالُ
	// اللوحة العامّ لا يمرّ أيضاً** — بابُه `ResolveDoor` وحدَه، **فذنبٌ لا يُكتب
	// يُنهي طلباً لا يُعرف على من خسارتُه ولا أيُعوَّض سائقُه.**
	if to == StFailed && OfficeDecides(from) && fault == "" {
		return nil, ErrDoorNeedsOps
	}
	if fault != "" {
		if !IsFault(fault) || to != StFailed {
			return nil, ErrBadTransition
		}
		// **والسببُ إن قيل فبلاغُ بابٍ** — لا رمزٌ من مرحلةٍ أخرى.
		if failReason != "" && !OfficeReasonAt(failReason, from) {
			return nil, ErrFailReasonStage
		}
	} else if to == StFailed && failReason != "" {
		if _, ok := failReasonAt(failReason, from); !ok {
			return nil, ErrFailReasonStage
		}
	}

	// **وتعذّرٌ عند باب المتجر ليس فشلَ تسليم.**
	//
	// # المسألة
	//
	// السائقُ يقف عند المطعم فيجده مغلقاً أو يرفض التسليم، فيضغط «تعذّر».
	// **فيُغلق الطلبُ ويصل الزبونَ إشعارُ «فشل التسليم»** — وهو لم يُخطئ، ولم
	// يخرج من المطبخ شيءٌ بعد، **وللمنصة بديلٌ في يدها: تبديلُ المتجر.**
	//
	// **وزبونٌ يُقال له «فشل» وثمّة حلٌّ زبونٌ خسرناه بلا سبب.** (شهده المالك
	// ٢٠٢٦-٠٨-٠٥: «يجب أن يصل التنبيهُ للمنصة، والزبونُ يبقى طبيعياً ولا
	// يتأثّر بشيء لأنّه يوجد حلٌّ بديل».)
	//
	// # فيعود إلى المكتب لا يُغلق
	//
	// الحالةُ `accepted` — **حيث يظهر زرّا التحويل وتبديل المتجر.** ويُحرَّر
	// السائقُ ويُصفَّر وسمُ الإبلاغ، **فيبدأ التحويلُ من أوّله إلى متجرٍ آخر.**
	//
	// **والسائقُ يُعوَّض عن مشواره** — قاد وعاد بلا شيء، **والذنبُ ليس ذنبَه.**
	// **وبعد موافقة العمليات لا لحظتَها** (٢٠٢٦-١٠-٠٢): يُكتب طلباً معلَّقاً.
	if to == StFailed && from == StAtPickup {
		return &appliedTransition{lo: lo, req: req, to: to, note: note, blocked: true}, nil
	}

	// **ومدّةُ تحضير الطلب من أبطأ أقسامه** (`partsPrepTx`) — تُكتب قبل `COALESCE`
	// أدناه فتبقى.
	if lo.stops > 1 && to == StAccepted {
		if err := partsPrepTx(ctx, tx, orderID); err != nil {
			return nil, err
		}
	}

	set := `status = $2, updated_at = now()`
	switch to {
	case StAccepted:
		set += `, accepted_at = now()`
		// **ومدّةُ التحضير تُكتب هنا لا في معالجٍ بعينه.**
		//
		// (كشفه جردُ لوحة السائق ٢٠٢٦-٠٨-٠٩: `prep_minutes` فارغةٌ في كلّ
		//  طلبٍ في القاعدة.)
		//
		// **كانت تُكتب في مسار قبول المتجر وحدَه** — **والمنصةُ تعمل بوضع
		// «المنصة تدير»**، فالمتجرُ لا يقبل أصلاً: يقبل المكتب. **فلم تُكتب
		// المدّةُ لطلبٍ قطّ.**
		//
		// **وأثرُه ثلاثةُ أشياء صامتة**: السائقُ لا يرى متى يجهز الطلب ·
		// والزبونُ لا يرى وقتاً متوقَّعاً أصلاً (`hasEta` تشترطها) · وبطاقةُ
		// «طلبات قادمة» تُخفي شارةَ الجهوز. **وثلاثُ شاشاتٍ تصمت لأنّ عموداً
		// لم يُكتب.**
		//
		// **ولا يُكتب في المعالجات**: كلُّ من يقبل يجب أن يكتبها — **وقاعدةٌ
		// في معالجٍ تُنسى في المعالج الثاني**، وهو ما وقع بعينه.
		//
		// **والمكتوبُ لا يُدهَس**: من مرّر مدّةً صريحةً (المتجرُ يضبطها قبل
		// النداء) تبقى له.
		set += `, prep_minutes = COALESCE(prep_minutes,
			(SELECT m.default_prep_minutes FROM merchants m WHERE m.id = orders.merchant_id))`
	case StPickedUp:
		set += `, picked_up_at = now()`
	case StDelivered:
		set += `, delivered_at = now(), closed_at = now()`
	case StDispatching:
		// **متى نزل إلى الطابور** — ومنه يُقاس انتظارُ الإسناد.
		//
		// **ويُعاد كتابتُه عند فكّ الإسناد**: طلبٌ أخذه سائقٌ ثمّ تركه **عاد
		// إلى أوّل الصفّ لا إلى وسطه** — فمهلةُ انتظاره تبدأ من جديد، ولا
		// يُنبَّه عنه فوراً لأن أوّلَ نزولٍ له كان قبل ساعة.
		set += `, dispatched_at = now()`
		// **وطلبُ واتسابٍ نزل لا ينتظر موقعَ زبونه بعد** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — نزل بموقعه أو بيد
		// الموظّف، فلا يُحبس ثانيةً إن عاد للطابور.
		set += `, wa_location_hold = false`
		// **فكُّ الإسناد من أيّ موضعٍ قبل الاستلام** — لا من `assigned` وحدَها.
		//
		// ولو بقي الشرطُ على الأولى **لَعاد الطلبُ إلى الطابور وسائقُه ملتصقٌ
		// به**: يظهر للجميع مسنَداً فلا يأخذه أحد، ويبقى في سقف الأوّل النقديِّ
		// وهو لا يعمل عليه. **طلبٌ في الطابور وله سائق أسوأُ من طلبٍ لا سائق
		// له** — ذاك يُرى فارغاً فيُلتقط، وهذا يُرى مأخوذاً فيُترك.
		// **وكلُّ عودةٍ إلى الطابور تُصفّي سائقَها** — لا الأولَيَين وحدَهما.
		//
		// وقد صار للطلب مخرجٌ بعد الاستلام (طارئُ السائق، أو اختفاؤه)، **ولو
		// بقي الشرطُ على حالِه لَعاد إلى الطابور وسائقُه الغائبُ ملتصقٌ به.**
		if from != StPreparing && from != StAccepted {
			set += `, driver_id = NULL`
		}
	}
	// **وأمرُ الإدارة عند الباب يخصّ وقفةً واحدة** (مساءَ ٢٠٢٦-١٠-٠٢): وصولٌ
	// جديدٌ إلى الباب أو عودةٌ إلى الطابور يمحوانه — **فلا يقرأ سائقٌ ثانٍ «سلّم
	// الآن» قيلت لغيره.**
	// **وكلُّ مرحلةٍ وقفةٌ جديدة** (٢٠٢٦-١٠-٠٣): «أكمل الطلب» قبل المتجر لا تُقرأ عنده
	// «استلم الطلب»، **فيُمحى الأمرُ بكلّ انتقال.**
	if to != from {
		set += `, door_instruction = '', door_instruction_note = '', door_instruction_at = NULL`
	}
	if terminal(to) && to != StDelivered {
		set += `, closed_at = now(), cancel_reason = ` + "$3"
	}

	args := []any{orderID, to}
	if terminal(to) && to != StDelivered {
		args = append(args, note)
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET `+set+` WHERE id = $1`, args...); err != nil {
		return nil, err
	}
	// **وما يُشتقّ من الأقسام يُعاد حسابُه** — الجهوزُ والإرسالُ للطلب كلِّه (`parts.go`).
	if lo.stops > 1 {
		if err := syncPartFieldsTx(ctx, tx, orderID); err != nil {
			return nil, err
		}
		if err := stopsAfterTransitionTx(ctx, tx, orderID, to); err != nil {
			return nil, err
		}
	}

	// **سببُ التعذّر وذنبُه** — يُكتبان قبل التسوية لأن التعويضَ يقرأهما.
	//
	// **والذنبُ من القائمة لا من تقدير أحد**: كلُّ سببٍ يحمل ذنبَه
	// (`failreasons.go`)، **فلا يُترك حكمٌ ماليٌّ لاجتهادٍ في لحظة.**
	//
	// **وذنبُ المكتب يسبق ذنبَ السبب** — حين يُنهي عند باب الزبون (`ResolveDoor`).
	effFault := fault
	if effFault == "" {
		effFault = FaultOf(failReason)
	}
	if to == StFailed && (failReason != "" || fault != "") {
		if _, err := tx.Exec(ctx,
			`UPDATE orders SET fail_reason = NULLIF($2, ''), fault = NULLIF($3, '') WHERE id = $1`,
			orderID, failReason, effFault); err != nil {
			return nil, err
		}
	}

	// **من أنهى الطلب** — يُسجَّل مع الإغلاق ويُقرأ في عدّ المخالفات.
	//
	// وبتحديثٍ ثانٍ لا بحشره في الأوّل: الأوّلُ يبني نصَّه بالتركيب، **ودمجُ
	// قيمةٍ آتيةٍ من رمز الدخول في نصٍّ يُركَّب بابُ حقنٍ لا داعيَ له** — والصفُّ
	// مقفولٌ في المعاملة نفسها فلا يراه أحدٌ بين التحديثين.
	if terminal(to) && endedBy != "" {
		if _, err := tx.Exec(ctx,
			`UPDATE orders SET ended_by = $2 WHERE id = $1`, orderID, endedBy); err != nil {
			return nil, err
		}
	}

	// ══════════════════════════════════════════════════════════════
	// **وفاعلُ النظام لا اسمَ له** — `PF-08`
	// ══════════════════════════════════════════════════════════════
	//
	// **الكانسُ ينادي بفاعلٍ فارغ** (`sweepAutoAccept` وكنسُ التحويل) —
	// **و`actor_id` من نوع `uuid`، والفارغُ ليس معرّفاً** فيسقط
	// الإدخالُ وتسقط المعاملةُ كلُّها.
	//
	// **فكان الكنسُ القائمُ مكسوراً صامتاً**: يلتقط الطلبَ ثمّ يفشل،
	// **وخطؤه في سجلٍّ لا يقرؤه أحد.** (مقيسٌ ٢٠٢٦-٠٩-٠٧: التُقط=1
	// وتقدّم=0.)
	//
	// **والفارغُ يصير `NULL`** — **وهو ما يعنيه: لا إنسانَ فعلها.**
	// **ولا يُختلَق معرّفٌ لحسابِ نظامٍ وهميّ** — من فعلها النظامُ،
	// والعمودُ يقبل الخلوّ.
	// **والفراغُ يصير `NULL` في `Go` لا في `SQL`**: **`NULLIF` يقلب
	// استنباطَ النوع** — يصير الوسيطُ نصّاً بدل `uuid` — **فتتبدّل
	// خططُ استعلاماتٍ لا علاقةَ لها.** (قِيس: فحصٌ بعيدٌ عَلِق ٦٣ ثانية.)
	var actor any
	if actorID != "" {
		actor = actorID
	}
	// **وحاملُ الطلب ساعتَها يُكتب مع الحدث** (٠١٧٢) — **فيُعرف عند الإسناد
	// أكان للطلب سائقٌ غيرُه قبلَه** (`driverChanged`)، **والفاعلُ لا يقوله**:
	// يُسند المكتبُ فيكون الفاعلُ موظّفاً.
	if _, err := tx.Exec(ctx, `
		INSERT INTO order_events (order_id, from_status, to_status, actor_id, note, driver_id)
		VALUES ($1, $2, $3, $4, $5, $6)`, orderID, from, to, actor, note, driverID); err != nil {
		return nil, err
	}

	// **والمتجرُ يُلغي توصيلتَه والسائقُ عنده** (قرارُ المالك ٢٠٢٦-١٠-١٥) — إنذارٌ له وأثرٌ
	// للمكتب في المعاملة نفسِها، **ولا تعويضَ آليّ.** انظر `merchant_late_cancel.go`.
	lateCancel := kind == KindMerchantDelivery && to == StCancelled && from == StAtPickup &&
		endedBy == "merchant"
	if lateCancel {
		if err := markMerchantLateCancel(ctx, tx, orderID, actor, driverID); err != nil {
			return nil, err
		}
	}

	// تحرير كود الخصم عند الإلغاء/الرفض/الفشل (لا عند refunded — الخدمة قُدمت)
	if (to == StCancelled || to == StRejected || to == StFailed) && promoCode != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE promo_codes SET used_count = greatest(used_count - 1, 0) WHERE code = $1`,
			promoCode); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM promo_redemptions WHERE order_id = $1`, orderID); err != nil {
			return nil, err
		}
	}

	// نافذة إلغاء الزبون بعد القبول — تُفرض هنا لا في الخارطة لأنها **زمنية**
	// لا دورية: الخارطة تقول من يملك الانتقال، والزمن يقول متى.
	if to == StCancelled && from == StAccepted && slices.Contains(actorRoles, "customer") &&
		!slices.Contains(actorRoles, "ops") && !slices.Contains(actorRoles, "admin") {
		// **الافتراضيُّ من الفهرس لا من الاستعلام.**
		//
		// كان `COALESCE(..., 120)` مكتوباً هنا **والفهرسُ يحمل افتراضَه أيضاً**
		// — رقمان لمعنًى واحد. ولو غيّر المالكُ الافتراضَ في الفهرس لبقي هذا
		// الاستعلامُ يعمل بالقديم عند غياب الصفّ. **وافتراضٌ في موضعين
		// افتراضٌ لا يُعتمد عليه.**
		var withinWindow bool
		if lo.stops > 1 {
			// **وفي الطلب بعدّة محطّات المهلةُ من أوّل قسمٍ قُبل** (G7) — لا من `accepted_at`
			// الذي يُكتب حين يجيب آخرُ متجر، **فتنفتح المهلةُ من جديد والأوّلُ يطبخ.**
			if withinWindow, err = partCancelWithinWindowTx(ctx, tx, orderID, unit.cancelWindowSec(ctx)); err != nil {
				return nil, err
			}
		} else if err := tx.QueryRow(ctx, `
			SELECT accepted_at IS NOT NULL
			   AND accepted_at > now() - make_interval(secs => $2)
			FROM orders WHERE id = $1`,
			orderID, unit.cancelWindowSec(ctx)).Scan(&withinWindow); err != nil {
			return nil, err
		}
		if !withinWindow {
			return nil, ErrCancelWindowPassed
		}
	}
	// **ومهلةُ الإلغاء في الطلب بعدّة محطّات تبدأ من أوّل قبول** (G7) — والطلبُ ما زال
	// «بانتظار» حتّى يجيب كلُّ متجر.
	if lo.stops > 1 && to == StCancelled && from == StPending && slices.Contains(actorRoles, "customer") &&
		!slices.Contains(actorRoles, "ops") && !slices.Contains(actorRoles, "admin") {
		ok, err := partCancelWithinWindowTx(ctx, tx, orderID, unit.cancelWindowSec(ctx))
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrCancelWindowPassed
		}
	}

	// كل التسويات المالية **داخل** معاملة الانتقال: إمّا تتم الحالة والمال معاً
	// أو لا يتم شيء. كانت تُنفَّذ بعد الإيداع وأخطاؤها تُبتلع في السجل، فيصير
	// الطلب مُسلَّماً بلا عمولة ولا نقد مقيَّد — خلل مالي صامت لا أثر له.
	var done settled
	if err := unit.settle(ctx, tx, settlement{
		orderID: orderID, from: from, to: to, actorID: actorID,
		customerID: customerID, driverID: driverID,
		walletPaid: walletPaid, cashDue: cashDue, deliveryFee: deliveryFee,
		custom: kind == KindCustom, customReserved: customReserved,
		walletScope:      lo.walletScope,
		merchantDelivery: kind == KindMerchantDelivery,
		moneyModel:       lo.moneyModel,
		tipReserved:      lo.tipReserved,
	}, &done); err != nil {
		return nil, err
	}
	// **وقبضُ الكابتن اليوميّ** (قرارُ المالك ٢٠٢٦-١٢-٠٧، `payout_cycle.go`) — بعد كلّ التسوية: أجرُه
	// المقيَّدُ ينصرف كاشاً من نقد الطلب، وصندوقُه يطالبه بحصّة المنصّة بس. وغيرُ اليوميّ لا يُمسّ.
	if err := unit.applyDailyKeepTx(ctx, tx, orderID, driverID, actorID, &done); err != nil {
		return nil, err
	}

	// **وكودُ التسليم يُولَّد لحظةَ الاستلام** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — داخلَ
	// المعاملة، **ويُرسَل بعد التثبيت** (`delivery_code.go`).
	var codeRt *codeRoute
	if to == StPickedUp {
		if codeRt, err = unit.issueDeliveryCode(ctx, tx, orderID, kind, customerID); err != nil {
			return nil, err
		}
	}

	// **وأثرُ التدخّل قبل التثبيت** — `XG-20`.
	if hook != nil {
		if err := hook(ctx, tx); err != nil {
			return nil, err
		}
	}

	return &appliedTransition{
		lo: lo, req: req, to: to, note: note, endedBy: endedBy, effFault: effFault,
		done: done, codeRt: codeRt, lateCancel: lateCancel,
	}, nil
}

// afterTransition **ما بعد التثبيت** — البثُّ والإشعاراتُ والخطواتُ التلقائيّة التالية.
func (s *Service) afterTransition(ctx context.Context, ap *appliedTransition) (*Order, error) {
	orderID, from, driverID := ap.lo.id, ap.lo.from, ap.lo.driverID
	customerID, kind := ap.lo.customerID, ap.lo.kind
	actorID, actorRoles := ap.req.actorID, ap.req.actorRoles
	to, note, endedBy := ap.to, ap.note, ap.endedBy
	failReason, fault, effFault := ap.req.failReason, ap.req.fault, ap.effFault
	done, codeRt, lateCancel := ap.done, ap.codeRt, ap.lateCancel

	updated, err := s.GetByID(ctx, orderID)
	if err != nil {
		return updated, err
	}
	// **وحديثُ الطلب الخاصّ يبدأ بنفسه لحظةَ الإسناد** — (قرارُ المالك
	// ٢٠٢٦-٠٨-١٠). **وقناةٌ تُفتح ولا يقول فيها أحدٌ شيئاً تُبقي الطرفين
	// ينتظر كلٌّ منهما الآخر.**
	//
	// **وقبل النشر** — فالفقّاعةُ تُحدَّث بحدث الطلب، **ولو كُتب الحديثُ بعده
	// لَبقيت الشارةُ صفراً حتّى الحدث التالي.**
	// ══════════════════════════════════════════════════════════════════
	// **ولا حديثَ في «لدي توصيلة»** (قرارُ المالك ٢٠٢٦-١٠-٠٣)
	// ══════════════════════════════════════════════════════════════════
	//
	// «الزبونُ مو مشتركٌ بتطبيقنا، معناه الرسائلُ ما لها معنى». **وقِيس**: ثلاثُ رسائلَ
	// تلقائيّةٍ كُتبت لزبونٍ لا وجودَ له (#1342). **فاتّصالٌ وواتساب** في شاشة السائق.
	chatty := kind != KindMerchantDelivery
	if chatty && to == StAssigned && driverID != nil {
		if kind == KindCustom {
			s.openCustomChat(ctx, orderID, customerID, *driverID)
			// **وأجرةُ المنصّة تُثبَّت هنا** (٢٠٢٦-١٠-١٢) — ويُقرأ الطلبُ بعدها لينشر حالَه الجديد.
			s.autoAgreeFixedFee(ctx, orderID, customerID, *driverID)
			if o, err := s.GetByID(ctx, orderID); err == nil {
				updated = o
			}
		} else {
			// **والعاديُّ يُفتح كذلك** — (قرارُ المالك ٢٠٢٦-٠٨-١١).
			s.openPlainChat(ctx, orderID, *driverID)
		}
	}

	// **وسطرٌ في الحديث عند كلّ خطوةٍ تهمّ الزبون** — (قرارُ المالك
	// ٢٠٢٦-٠٨-١٢). **والإشعارُ يمرّ ويُمحى، والحديثُ يبقى.**
	if chatty && driverID != nil {
		s.stepLine(ctx, orderID, *driverID, kind, to)
	}
	// **وفي «لدي توصيلة» الحديثُ مع المتجر** (قرارُ المالك ٢٠٢٦-١١-٢٧) — سطرٌ رسميٌّ لكلّ مرحلة.
	if kind == KindMerchantDelivery && driverID != nil {
		s.storeStepLine(ctx, orderID, *driverID, to)
	}

	// ══════════════════════════════════════════════════════════════════
	// **وزمنُ الطريق يُسأل عنه هنا لأنّ هنا وقعت اللحظة**
	// ══════════════════════════════════════════════════════════════════
	//
	// **موضعُ السائق يتحرّك** — فمن سأل الخريطةَ بعد يومين قاس من بيته.
	//
	// **وبعد أن يتمّ كلُّ شيء، في خيطٍ مستقلّ**: نداءٌ خارجيٌّ في طريق
	// الإسناد يجعل تعطّلَ الخريطة تعطّلاً في المنصّة — **سائقٌ يضغط
	// «أقبل» فينتظر مهلةَ اتّصالٍ ثمّ يُردّ بخطأ.**
	switch to {
	case StAssigned:
		s.captureToStoreETA(orderID)
	case StPickedUp:
		s.captureToDoorETA(orderID)
	}

	s.publishOrder(updated)
	// **وكودُ التسليم يصل الزبونَ** — بعد الإيداع: تعثّرُه لا يُسقط استلاماً وقع.
	// **وخبرُ «تم استلام أمانتك» للمستلِم** (قرارُ المالك ٢٠٢٦-١١-١٢) — ولو الكودُ مطفأ.
	if to == StPickedUp {
		codeRt = s.withWAPickupNotice(ctx, orderID, codeRt)
	}
	s.sendDeliveryCode(ctx, orderID, codeRt)
	// **وكلُّ من تحرّكت محفظتُه يُبلَّغ** — بعد الإيداع لا داخلَه.
	s.publishWalletsOf(ctx, orderID)
	// بعد الإيداع: فشل الإشعار لا يُبطل تسليماً وقع فعلاً
	s.notifyTransition(ctx, orderID, to, note, endedBy)
	// **وحاملُ الطلب يُخبَر حين يُؤخذ منه بفعل غيره** — إلغاءٌ أو إعادةٌ أو
	// إنهاءٌ يدويّ (`driver_lost.go`). **وكان يُغلَق عليه الطلبُ صامتاً.**
	if driverID != nil && (to == StCancelled || to == StDispatching || to == StFailed) {
		code := DriverLossCodeFrom(from, to, endedBy, actorID == *driverID, actorID == "")
		s.notifyDriverLost(ctx, orderID, *driverID, code)
	}
	for _, rp := range done.reps {
		s.notifyCommission(ctx, rp.repID, orderID, rp.amount, rp.store)
	}
	// **وكلُّ من تحرّكت محفظتُه يعرف عمّاذا** — (قرارُ المالك ٢٠٢٦-٠٨-١١:
	// «الرصيد يتغيّر وما حدا بيعرف ليش»).
	//
	// **بعد الإيداع لا داخلَه**: معاملةٌ تُرجَع بعد أن أُرسل إشعارُها
	// **تُخبر صاحبَها بمالٍ لم يصله.**
	s.notifyCredits(ctx, orderID, done.credits)
	s.notifyTip(ctx, orderID, done.tip)
	// **وطلبُ تعويضٍ ينتظر يصل المكتبَ** — لا يُقيَّد حتّى يوافق إنسان.
	if done.compensationRequested {
		s.alertCompensationPending(ctx, orderID)
	}

	// **ومكافأةُ من دعا هذا الزبون** — عند أوّل طلبٍ يُسلَّم له.
	//
	// **بعد الإيداع لا داخلَه**: مكافأةُ دعوةٍ لا تُبطل تسليماً وقع، **وقيدٌ
	// يُضاف إلى معاملة التسليم يجعل خطأً في الترويج يُسقط طلباً.**
	//
	// **وتخرج صامتةً إن لم يكن ثمّة ما يُصرف** — والحارسُ في موضعٍ واحدٍ خيرٌ
	// من شرطٍ يُكتب في كلّ نداء.
	if to == StDelivered && s.referrals != nil && customerID != "" {
		s.referrals.SettleFirstOrder(ctx, customerID, orderID, actorID)
	}

	// **ومكافأةُ هدف الشهر إن بلغه بهذا الطلب.**
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «تُدفع بشكل آليّ عند إتمام الهدف».)
	//
	// **وهنا لأنّها اللحظةُ الوحيدةُ التي يتبدّل فيها العدّاد** — ونداؤها في
	// كلّ فتحةِ شاشةٍ يجعل القراءةَ تكتب، **وشاشةٌ تصرف مالاً بمجرّد أن تُفتح
	// لا تُراجَع.**
	//
	// **وبعد الإيداع لا داخلَه**: مكافأةٌ لا تُبطل تسليماً وقع فعلاً.
	// **والتكرارُ تمنعه القاعدةُ لا هذا السطر** — فهرسٌ فريدٌ لكلّ شهر.
	if to == StDelivered && driverID != nil && s.targets != nil {
		// **ومن نال مكافأتَه يُبشَّر بها**
		//
		// (قِيس 2026-09-02: تُقيَّد في محفظته آليّاً **ولا شيءَ يقول
		//  له** — فيراها رقماً زاد بلا سبب.)
		//
		// **وصفرٌ يعني «لم يبلغ أو نالها من قبل»** — ولا يُبشَّر أحدٌ
		// بمالٍ لم يُقيَّد.
		if paid := s.targets.GrantTargetIfReached(ctx, *driverID, "driver"); paid > 0 {
			s.notifyTargetReached(ctx, *driverID, paid,
				s.targets.TargetTitle(ctx, *driverID, "driver"))
		}
	}

	// ══════════════════════════════════════════════════════════════════
	// **ولا هدفَ للمندوب هنا — ومكانُه تبدّل**
	// ══════════════════════════════════════════════════════════════════
	//
	// **كان يُنادى هنا** حين كان هدفُ المندوب يعدّ طلبات متاجره
	// المسلَّمة. **وصار يعدّ ما فتح من متاجر** (قرارُ المالك
	// ٢٠٢٦-٠٨-٣١)، **فالتسليمُ لا يحرّك عدّادَه بحرف.**
	//
	// **ونداءٌ لا يغيّر شيئاً أسوأُ من غيابه**: يقرؤه من بعدَنا فيظنّ
	// أنّ للتسليم أثراً في هدف المندوب، **فيبني عليه.**
	//
	// **وموضعُه الآن حيث يقع الفعل**: `grantSalesTargetIfAny` عند إنشاء
	// المتجر — من تحويل الطلب أو من لوحة الإدارة.
	// **أوّلُ عرضٍ في نمط «بالترتيب»** — لحظةَ نزول الطلب إلى الطابور.
	//
	// وبعد الإيداع: العرضُ ترتيبٌ لا مال، **وتعثّرُه يترك الطلبَ مشاعاً للجميع
	// لا يُلغي نزولَه.**
	if to == StDispatching {
		// **ومن حرّره لا يُعرض عليه ثانيةً في اللحظة نفسها.**
		//
		// كان يُمرَّر `nil` دائماً — **فالسائقُ الذي فكّ إسنادَه يجده أمامه من
		// جديد قبل أن يُغلق الشاشة**: يرفضه فيعود، ويرفضه فيعود. **ودورةٌ لا
		// تتقدّم أسوأُ من طابورٍ لا يُخدَم** — هذه تُشغل الطلبَ وتوهم أنّه
		// يُعرض.
		//
		// **ومن أعاده بنفسه لا يُحرم منه أبداً**: الاستثناءُ لهذه الجولة وحدَها،
		// فإن دار الطابورُ ولم يأخذه أحد عاد إليه مع الجميع. **إلّا من تركه
		// بمشكلةٍ أو طارئ** (مساءَ ٢٠٢٦-١٠-٠٢): ذاك مستثنى أبداً
		// (`excluded_drivers` — `OfferNext` يقرؤه).
		//
		// **ومن كلّ حالٍ لا من الأوليَين وحدَهما** (٢٠٢٦-١٠-٠٢): كان الشرطُ
		// `assigned` و`at_pickup` — **فطارئٌ بعد الاستلام يُعيد الطلبَ إلى من
		// أبلغ عنه نفسِه**، والمالكُ قال «لا يُعرض على السائق نفسِه ثانيةً».
		var skip []string
		if driverID != nil {
			skip = []string{*driverID}
		}
		if err := s.OfferNext(ctx, orderID, skip); err != nil {
			s.logger.Error("الترتيب: تعذّر أوّل عرض", "order", orderID, "error", err)
		}
	}

	// **حظرُ المتجر كثيرِ الإلغاء** — بعد الإيداع لا داخله.
	//
	// الحظرُ قرارٌ قائمٌ بذاته، وتعثّرُه يجب ألّا يُلغي إلغاءً وقع فعلاً:
	// **وطلبٌ أُلغي ثم رُدَّ إلغاؤه لأن الحظر تعثّر يترك الزبونَ ينتظر طعاماً
	// لن يأتي.**
	if endedBy == "merchant" && (to == StCancelled || to == StRejected) {
		s.enforceMerchantViolations(ctx, orderID)
	}

	// **وامتناعُ المتجر يُنذَر كما يُنذَر إلغاؤه.**
	//
	// كان الفشلُ بذنبه يمرّ بلا أثر: إشعارٌ يُقرأ ويُنسى، **ولا عدٌّ ولا سجلّ.**
	// فمن أغلق بابَه عشر مرّاتٍ والسائقُ عنده بقي بلا مخالفةٍ واحدة.
	if to == StFailed && (failReason != "" || fault != "") {
		s.warnMerchantOnFault(ctx, orderID, effFault, failReason)
	}

	// ══════════════════════════════════════════════════════════════════
	// **والتوصيلةُ تنزل الطابورَ بعد قبول المكتب** (قرارُ المالك ٢٠٢٦-١٠-٠٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **لا تحضيرَ ولا إبلاغَ متجر** — المتجرُ هو من طلبها والغرضُ جاهز.
	// **فالقبولُ يُنزلها بنفسه** إن كان `orders.auto_dispatch` مشتعلاً (كسائر
	// الطلبات)، **وإلّا بقيت «مقبولة» ينزلها المكتبُ بيده.** وتعثّرُ الإنزال
	// لا يُبطل قبولاً وقع — كالإنزال العامّ أدناه.
	if kind == KindMerchantDelivery {
		if lateCancel {
			s.alertMerchantLateCancel(ctx, updated)
		}
		if to == StAccepted && s.settings != nil && s.settings.GetBool(ctx, "orders.auto_dispatch") {
			dispatched, derr := s.Transition(ctx, actorID, []string{"ops"},
				orderID, StDispatching, autoDispatchNote)
			if derr != nil {
				s.logger.Warn("التوصيلة: الإنزالُ بعد القبول تعثّر — تنتظر المكتب",
					"order", orderID, "error", derr)
			} else {
				return dispatched, nil
			}
		}
		return updated, nil
	}

	// ══════════════════════════════════════════════════════════════════
	// **وبلا إرسالٍ للمتجر يُنزَل الطلبُ بعد القبول فوراً** (طلبُ المالك ٢٠٢٦-١٠-١٢)
	// ══════════════════════════════════════════════════════════════════
	//
	// «بمجرد قبول الطلب يروح للسائق بدون تحويل الطلب للمتجر» — متى أُطفئ
	// `orders.notify_merchant`. **في وضع المنصّة وحدَه**: متجرٌ يدير طلباته يقبلها
	// بيده ثمّ يحضّرها، **وإنزالُها عند قبوله يُرسل السائقَ قبل أن يبدأ المطبخ.**
	if to == StAccepted && kind != KindCustom && s.settings != nil &&
		!s.settings.GetBool(ctx, "orders.notify_merchant") && !s.MerchantsSelfManage(ctx) {
		dispatched, derr := s.Transition(ctx, actorID, []string{"ops"},
			orderID, StDispatching, autoDispatchNote)
		if derr != nil {
			s.logger.Warn("القبولُ بلا إرسالٍ للمتجر: الإنزالُ تعثّر — ينتظر المكتب",
				"order", orderID, "error", derr)
			return updated, nil
		}
		return dispatched, nil
	}

	// **الإنزال التلقائيّ إلى طابور السائقين.**
	//
	// **خارج المعاملة عمداً، وبعد بثّ الأوّل وإشعاره**: هو انتقالٌ ثانٍ قائمٌ
	// بذاته له تسوياتُه وإشعاراتُه. وحشرُه في معاملة الأوّل يجعل تعثّرَه يُلغي
	// انتقالاً وقع فعلاً — **وطلبٌ قُبل ثم رُدَّ قبولُه لأن الطابور تعثّر أسوأ
	// من طلبٍ ينتظر ضغطةً يدوية.**
	//
	// فإن تعثّر: يبقى الطلبُ حيث هو، وتراه العملياتُ بزرّ «طلب سائق» كما كان.
	// **تعطُّلُ الأتمتة يعيدنا إلى اليد، لا إلى لا شيء.**
	// ══════════════════════════════════════════════════════════════════
	// **وفي وضع المتاجر: القبولُ يدخل التحضيرَ بنفسه**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-٢٩: «بعدما يتمّ استلامُ الطلب يدخل بمرحلة
	//  التحضير بشكل تلقائيّ، لا داعيَ أن يقول بدأتُ التحضير».)
	//
	// **وصاحبُ المطعم يقبل الطلبَ وهو يقف على النار** — والقبولُ عنده
	// يعني أنّه بدأ. **وزرٌّ ثانٍ يقول ما فعله فعلاً ضريبةُ ضغطةٍ بلا
	// معنى**، ومن نسيه بقي طلبُه «مقبولاً» لا يُنزَل عليه سائق.
	//
	// **وفي وضع المنصّة تبقى الخطوتان**: المكتبُ يقبل، **والمتجرُ هو من
	// يقول متى بدأ** — وهما شخصان لا واحد.
	//
	// **ويُنفَّذ هنا لا في التطبيق**: نداءان متتاليان من الجهاز يقعان
	// نصفَهما على شبكةٍ منقطعة، **فيبقى الطلبُ في حالةٍ لا زرَّ لها.**
	if s.autoPreparing(ctx, to) {
		started, serr := s.Transition(ctx, actorID, actorRoles, orderID, StPreparing, "")
		if serr != nil {
			s.logger.Warn("التحضيرُ التلقائيُّ تعثّر — الطلب يبقى مقبولاً",
				"order", orderID, "error", serr)
		} else {
			return started, nil
		}
	}
	if s.autoDispatch(ctx, to) {
		dispatched, derr := s.Transition(ctx, actorID, []string{"ops"},
			orderID, StDispatching, autoDispatchNote)
		if derr != nil {
			s.logger.Warn("الإنزال التلقائي تعثّر — الطلب ينتظر إسناداً يدوياً",
				"order", orderID, "from", to, "error", derr)
		} else {
			return dispatched, nil
		}
	}
	return updated, nil
}

// autoDispatchNote يُكتب في أثر الأحداث — **فيُعرف أن الآلة نقلته لا الموظّف.**
const autoDispatchNote = "إنزالٌ تلقائيّ إلى طابور السائقين"

// autoDispatch أيُنزَّل الطلبُ إلى الطابور بعد هذا الانتقال؟
//
// **ومن أيّ حالةٍ يُنزَّل يتبع من يدير الطلبات:**
//
//   - **المتجر يدير**: من `preparing` — وهنا. المتجرُ قال «بدأتُ الطبخ»،
//     فيُنادى السائق ليصل مع الجاهزية لا بعدها بربع ساعة.
//   - **المنصة تدير**: **بعد إبلاغ المتجر بالرسالة** — لا هنا، بل في
//     `server.handleSendOrderToMerchant`. **فالقبولُ وحده لا يعني أن المطعم
//     يعلم**، واستدعاءُ سائقٍ قبل أن يعلم يرسله إلى بابٍ لم يُطبخ خلفه شيء.
//
// ولا يُنزَّل من `accepted` هنا البتّة: في وضع «المتجر يدير» يعني ذلك أن
// السائق يسبق الطبخَ فيقف عند الباب، وفي وضع «المنصة تدير» يسبق الإبلاغ.
// autoPreparing **أيدخل الطلبُ التحضيرَ فورَ قبوله؟**
//
// **في وضع المتاجر وحدَه** — انظر النداء.
func (s *Service) autoPreparing(ctx context.Context, to string) bool {
	if s.settings == nil || to != StAccepted {
		return false
	}
	return s.MerchantsSelfManage(ctx)
}

func (s *Service) autoDispatch(ctx context.Context, to string) bool {
	if s.settings == nil || to != StPreparing {
		return false
	}
	return s.settings.GetBool(ctx, "orders.auto_dispatch") &&
		s.MerchantsSelfManage(ctx)
}

// AutoDispatch ينزل الطلبَ إلى الطابور باسم النظام — يُنادى بعد إبلاغ المتجر.
func (s *Service) AutoDispatch(ctx context.Context, actorID, orderID string) error {
	_, err := s.Transition(ctx, actorID, []string{"ops"}, orderID,
		StDispatching, autoDispatchNote)
	return err
}

// pastPickup حالاتٌ صار الطعامُ فيها بيد السائق — والمتجرُ قبض ثمنَه.
var pastPickup = map[string]bool{
	StPickedUp: true, StOnTheWay: true, StAtDropoff: true,
}

// settled ما وقع فعلاً من تسويات — يُملأ داخل المعاملة ويُقرأ بعد نجاحها
// لإطلاق الإشعارات. متغيّر محلي لكل طلب: الخدمة مشتركة بين كل الطلبات المتزامنة
// فلا يجوز أن تحمل حالة طلب بعينه.
type settled struct {
	// reps **كلُّ مندوبٍ قُيّدت له عمولةٌ ومبلغُها** — واحدٌ لطلب المتجر الواحد،
	// **ولكلّ مندوبٍ سطرُه في طلبٍ بعدّة محطّات** (قرارُ المالك ٢٠٢٦-١١-٠٦، ٢أ).
	reps []repPaid
	// ══════════════════════════════════════════════════════════════════
	// **مندوبُ المتجر — ولو لم يقبض عمولةً عن هذا الطلب**
	// ══════════════════════════════════════════════════════════════════
	//
	// **و`reps` أعلاه لا يصلح لهذا**: يُملأ فقط حين تُقيَّد عمولة،
	// **فيبقى فارغاً إن كانت النسبةُ صفراً** — وهي صفرٌ اليوم.
	//
	// ══════════════════════════════════════════════════════════════════
	// **credits ما تحرّكت به محفظةُ كلّ طرفٍ في هذه المعاملة**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١١: «الرصيد يتغيّر وما حدا بيعرف ليش».)
	//
	// **الأجرُ والمستحقُّ والاسترجاعُ والتعويض كانت تُقيَّد بلا إشعار.**
	// السائقُ يوصّل ويقبض، **فيرى الرقمَ في شريطه يزيد ولا يعرف عمّاذا**
	// — إلّا إن فتح المحفظةَ وقرأ السطر.
	//
	// **وتُجمَع هنا ولا تُرسَل في موضعها**: كلُّ هذه القيود داخلَ معاملةِ
	// الانتقال، **ومعاملةٌ تُرجَع بعد أن أُرسل إشعارُها تُخبر صاحبَها
	// بمالٍ لم يصله.** فتُجمَع، ثمّ تُرسَل بعد الإيداع.
	//
	// **وهو النمطُ نفسُه الذي تسير عليه `reps` منذ زمن.**
	credits []walletCredit
	// compensationRequested **كُتب طلبُ تعويضٍ معلَّق** — فيُنبَّه المكتبُ بعد الإيداع.
	compensationRequested bool
	// tip **إكراميةٌ انقيّدت للكابتن** (قرارُ المالك ٢٠٢٦-١١-٢٥) — يُخبَر بعد الإيداع.
	tip *tipNotice
}

// walletCredit حركةُ محفظةٍ واحدةٌ تستحقّ أن يُخبَر بها صاحبُها.
type walletCredit struct {
	userID string
	amount int64
	// title العنوانُ كما يُقرأ — لا اسمُ النوع في القاعدة.
	title string
	// app التطبيقُ الذي يخصّه — فصاحبُ المتجر يحمل تطبيقين.
	app string
}

// credit يُسجّل حركةً للإخبار بها بعد الإيداع — **والصفرُ لا يُسجَّل.**
func (d *settled) credit(userID string, amount int64, title, app string) {
	if userID == "" || amount == 0 {
		return
	}
	d.credits = append(d.credits, walletCredit{userID: userID, amount: amount, title: title, app: app})
}

// settlement مدخلات التسوية المالية لانتقال واحد.
type settlement struct {
	orderID, from, to, actorID, customerID string
	driverID                               *string
	walletPaid, cashDue, deliveryFee       int64
	// custom **طلبٌ خاصّ — لا أثرَ ماليَّ له في المنصّة.**
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «السعر والأجرة لن تدخل بالحسابات، لأنّها
	//  خدمة للسائق فقط».)
	custom bool
	// customReserved **ما حُجز من محفظة الزبون لهذا الطلب المخصَّص** — Batch 2a.
	//
	// **يُمرَّر ليقرّر `settle` بلا قراءةٍ ثانية**: نهايةٌ إلى غير التسليم تفكّ
	// الحجزَ **إن وُجد وحدَه** — **فطلبٌ نقديٌّ (لا حجزَ له) لا يمسّ شيئاً.**
	customReserved int64
	// walletScope **شو انحجز من المحفظة** — none | full | delivery (هجرة ٠٥٢٦).
	walletScope string
	// merchantDelivery **«لدي توصيلة» — لا بضاعةَ ولا زبونَ ولا عمولةَ مبيعات.**
	merchantDelivery bool
	// moneyModel **نموذجُ المال** — ٢: البضاعةُ خارجَ كلّ حساب (`money_model2.go`).
	moneyModel int16
	// tipReserved **إكراميةُ الكابتن المحجوزة** (`tip.go`) — من اللقطة المقفولة، فطلبٌ بلاها ما بيقرأ شي.
	tipReserved int64
}

// settle ينفّذ كل الأثر المالي لانتقال الحالة داخل معاملة المستدعي.
//
// القاعدة المحاسبية المعتمدة — الاسترجاع يعكس ما قيّده التسليم بالضبط:
//   - نهاية غير التسليم **قبل** التسليم: يُعاد المدفوع من المحفظة فقط
//     (النقد لم يُحصَّل أصلاً).
//   - استرجاع **بعد** التسليم: يُعاد **كامل المبلغ** إلى محفظة الزبون — لأنه
//     دفع النقد فعلاً للسائق — وتُصفَّر عمولة المنصة، **وعمولةُ المندوب تبقى له**
//     (قرارُ المالك ٢٠٢٦-١٠-١٦) ويتحمّلها من يختاره المكتب (`ChargeRefundRepShareTx`).
//     صندوق السائق يبقى كما هو عن قصد: النقد الذي قبضه ما زال بحوزته ويدين به
//     للمنصة، والمنصة هي من ردّت للزبون. هكذا يتوازن الطرفان بلا رصيد سالب.
func (s *Service) settle(ctx context.Context, q wallet.Querier, in settlement, out *settled) error {
	// (0) **والطلبُ الخاصّ لا يمرّ من هنا.**
	//
	// **السائقُ يدفع من جيبه ويستردّ عند التسليم** — والمنصّةُ توثّق ولا
	// تقبض: لا مستحقَّ متجرٍ ولا عمولةَ ولا أجرَ توصيلٍ ولا قيدَ صندوق.
	//
	// **وخروجٌ صريحٌ لا اعتمادٌ على أنّ الأعمدةَ أصفار**: هي أصفارٌ اليوم،
	// **وعمودٌ يُملأ غداً بسهوٍ يجعل مالاً يتحرّك بلا قرار.** والصمتُ في المال
	// أخطرُ منه في غيره.

	// (0-أ) **ورصيدُ الجوائز يعود بنهايةٍ إلى غير التسليم** — `prize_order.go` (قرارُ المالك
	// ٢٠٢٦-١١-٢٣): ملغى أو مرفوضٌ أو متعذّرٌ قبل التسليم يردّ ما صُرف بانتهاء شهره، **والردُّ
	// من الدفتر فلا يتكرّر.** وطلبٌ بلا جوائز لا يجد ما يردّه.
	if refundOnEnter(in.to) && in.from != StDelivered && s.prizes != nil && !in.custom && !in.merchantDelivery {
		if _, err := s.prizes.RefundOrderTx(ctx, q, in.orderID, 0); err != nil {
			return err
		}
	}

	// (0-إ) **إكراميةُ الكابتن** (`tip.go`، قرارُ المالك ٢٠٢٦-١١-٢٥): التسليمُ يقيّدها لمين سلّم،
	// **وكلُّ نهايةٍ تانية تفكّ حجزها.** سطورُها مجموعها صفر فما بتمسّ باقي التسوية.
	if !in.merchantDelivery && in.tipReserved > 0 {
		if in.to == StDelivered {
			if err := s.settleTipTx(ctx, q, in.orderID, in.driverID, in.actorID, out); err != nil {
				return err
			}
		} else if terminal(in.to) {
			if err := s.releaseTipTx(ctx, q, in.orderID); err != nil {
				return err
			}
		}
	}

	// (0-ب) **والتوصيلةُ مسارٌ ثالثٌ لا يمرّ بالعامّ** — انظر `settleMerchantDelivery`.
	if in.merchantDelivery {
		return s.settleMerchantDelivery(ctx, q, in, out)
	}

	if in.custom {
		// **إلّا نقلَ المحفظة عند التسليم** — إن اختار الزبونُ الدفعَ منها.
		//
		// (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «إذا تمّ الدفع من المحفظة يُحوَّل المبلغ
		//  بشكلٍ تلقائيٍّ إلى السائق».)
		//
		// **وصارت المنصّةُ تأخذ نصيبَها من الأجرة** (قرارُ المالك النهائيُّ
		// ٢٠٢٦-٠٩-٢٩، ناقضاً قرارَ ٢٠٢٦-٠٨-٠٩): **البضاعةُ ردٌّ كاملٌ
		// للسائق، والأجرةُ وحدَها تُقسَم.**
		if in.to == StDelivered {
			// **والنقدُ مسارٌ ثانٍ لا فرعٌ في الأوّل**: في المحفظةِ يُفكّ
			// حجزٌ ويُخصَم، **وفي النقدِ لا شيءَ يُخصَم — المالُ في يد
			// السائق أصلاً**، ويُقيَّد في صندوقه ويُقاصّ نصيبُ المنصّة.
			// **ويُميَّز بالمستحقِّ النقديِّ نفسِه لا بحقلٍ جديد**: المحفظةُ
			// تُصفّره عند التأكيد، **والنقدُ يكتبه.** ولقطةٌ واحدةٌ تُقرأ
			// أصدقُ من اثنتين تفترقان.
			//
			// **إلّا «التوصيل من المحفظة والباقي كاش»** (قرارُ المالك ٢٠٢٦-١١-٠٩): نقدٌ
			// وحجزٌ معاً — **مسارُ المحفظة يسوّي الحجزَ ويقبض النقدَ معاً**، ومسارُ النقد
			// وحدَه كان يقصر السائقَ على المقبوض فيخسر أجرتَه ويبقى الحجزُ مجمَّداً
			// (FI-11.l). **وحجزٌ صفرٌ** (أجرةٌ معفاةٌ كلُّها) نقدٌ محض.
			// **و«الكل من المحفظة» مثلُه** حين رفع المكتبُ الأجرةَ فوق الرصيد (٢٠٢٦-١١-٢٧): الباقي نقد.
			if (in.walletScope == ScopeDelivery || in.walletScope == ScopeFull) && in.customReserved > 0 {
				return s.settleCustomWallet(ctx, q, in, out)
			}
			if in.cashDue > 0 {
				return s.settleCustomCash(ctx, q, in, out)
			}
			// **النموذج ٢: ثمنٌ بالدولار نقدٌ ولو صفُر المستحقُّ بالليرة** (جردُ المال، العطب ٣) —
			// كان يذهب لمسار المحفظة فيخرج بلا عمولة المتجر التابع.
			if in.moneyModel == MoneyModelGoodsOutside {
				var usd int64
				if err := q.QueryRow(ctx, `SELECT goods_usd_syp FROM orders WHERE id = $1`,
					in.orderID).Scan(&usd); err != nil {
					return err
				}
				if usd > 0 {
					return s.settleCustomCash(ctx, q, in, out)
				}
			}
			return s.settleCustomWallet(ctx, q, in, out)
		}
		// **واسترجاعٌ بعد التسليم يردّ الأجرةَ المدفوعةَ وحدَها** (قرارُ المالك ٢٠٢٦-١١-١٠، القرار ٦) —
		// وكان يخرج صامتاً بلا أثر. انظر `refundCustomDeliveredFee`.
		if in.to == StRefunded && in.from == StDelivered {
			return s.refundCustomDeliveredFee(ctx, q, in, out)
		}
		// **ونهايةٌ فاشلةٌ بعد الشراء خسارةٌ على المنصّة** (قرارُ المالك ٢٠٢٦-١٠-١٦) —
		// السائقُ دفع ثمنَ البضاعة من سلفة المكتب ولم يقبض شيئاً. انظر `settleCustomLostGoods`.
		if refundOnEnter(in.to) && in.from != StDelivered && pastPickup[in.from] {
			if err := s.settleCustomLostGoods(ctx, q, in); err != nil {
				return err
			}
		}
		// **ونهايةٌ إلى غير التسليم تُطلق حجزَ المحفظة** — Batch 2a: **مالٌ
		// حُجز عند التأكيد لا يبقى محجوزاً لطلبٍ أُلغي أو تعذّر** (وإلّا سقط
		// الحارسُ الماليّ). **والنقدُ لا حجزَ له — فلا شيءَ يُفكّ ولا يُمَسّ**
		// (يُقرَّر باللقطة المُمرَّرة بلا استعلامٍ ثانٍ).
		if terminal(in.to) && in.customReserved > 0 {
			return s.releaseCustomReservationOnTerminal(ctx, q, in.orderID, in.customerID)
		}
		return nil
	}

	// (1) نهاية غير التسليم قبل التسليم — استرجاع ما دُفع من المحفظة
	// **وفاعلُ النظام `NULL`** (`PF-08`) — رفضُ الطلب بعدّة محطّات حين يرفض آخرُ متجرٍ قسمَه.
	if refundOnEnter(in.to) && in.from != StDelivered && in.walletPaid > 0 {
		var by *string
		if in.actorID != "" {
			by = &in.actorID
		}
		if _, err := s.wallet.ApplyTx(ctx, q, in.customerID, in.walletPaid, "refund",
			in.orderID, fmt.Sprintf("استرجاع طلب %s", statusAr(in.to)), by); err != nil {
			return err
		}
		out.credit(in.customerID, in.walletPaid, t.refunded2, notifications.AppCustomer)
	}

	// (2) **الاستلامُ من المتجر — وهنا يقبض المتجر.**
	//
	// **المتجرُ ليس طرفاً في التوصيل**: باع وسلّم وانتهى، وما يجري بعد ذلك
	// بين المنصة والسائق والزبون لا يخصّه. **فمستحقُّه لحظةَ خروج البضاعة من
	// يده لا لحظةَ وصولها.**
	//
	// وأثرُه أن **الخزينةَ تهبط تحت الصفر بين الاستلام والتسليم** — دفعت ولم
	// تقبض. **والسالبُ هناك ليس خطأً، هو الواقع**: مقدارُه ما في يد المتجر
	// من مال المنصة.
	//
	// **وهذا يُسقط سؤالاً كنّا نبنيه**: «أاستردّ المتجرُ بضاعتَه أم تتحمّلها
	// المنصة؟» — فالمنصةُ **اشترت** الطعامَ لحظةَ خروجه، **وهو ملكُها**،
	// والخسارةُ تقع تلقائياً حيث يجب بلا قرارٍ من أحد.
	if in.to == StPickedUp {
		if err := s.settleMerchant(ctx, q, in.orderID, in.actorID, in.driverID, out); err != nil {
			return err
		}
		// **النموذج ٢: لا مالَ تحرّك في حساب** — الكابتنُ دفع للمتجر من جيبه، والصفُّ سجلّ.
		// فلا خزينةَ تُحسب هنا، **ولا تهبط تحت الصفر بثمن البضاعة.**
		if in.moneyModel == MoneyModelGoodsOutside {
			return nil
		}
		return s.creditTreasury(ctx, q, in.orderID, in.actorID)
	}

	// (3) التسليم — تحصيل النقد وأجرُ السائق ونصيبُ المندوب
	//
	// **ولا مستحقَّ متجرٍ هنا**: قُيّد عند الاستلام. ولو أُعيد لَقُيّد مرّتين.
	if in.to == StDelivered {
		// **احتياطٌ لا تكرار**: تُهمل إن قُيّد المتجرُ عند الاستلام، وتُدرك
		// ما فات إن قُفز فوقه.
		//
		// **وقبل تحصيل النقد لا بعده** (قرارُ المالك ٢٠٢٦-١٠-١٥): السائقُ دفع للمتجر
		// عند الاستلام، **فصندوقُه يقبض نقدَ الطلب ناقصَ ما دفعه** — والمدفوعُ يُقرأ
		// من الدفتر، فيُقيَّد أوّلاً إن فات.
		if err := s.settleMerchant(ctx, q, in.orderID, in.actorID, in.driverID, out); err != nil {
			return err
		}
		if err := s.collectAndReturnAdvance(ctx, q, in.orderID, in.driverID, in.cashDue, in.actorID); err != nil {
			return err
		}
		// **«ديون الطلبات»** (قرارُ المالك ٢٠٢٦-١١-٢٠): النموذج ٢ والزبونُ دفع من محفظته ما دفعه
		// الكابتنُ للمتجر ⇒ دينٌ عالمنصّة للكابتن بالفرق — لا ينزل بمحفظته.
		if in.moneyModel == MoneyModelGoodsOutside && in.driverID != nil {
			_, mine, err := driverPaidFor(ctx, q, in.orderID, *in.driverID)
			if err != nil {
				return err
			}
			var usd int64
			if err := q.QueryRow(ctx, `SELECT goods_usd_syp FROM orders WHERE id = $1`,
				in.orderID).Scan(&usd); err != nil {
				return err
			}
			if err := recordOrderDriverDebt(ctx, q, in.orderID, in.driverID, mine,
				in.cashDue+usd, in.moneyModel); err != nil {
				return err
			}
		}
		if err := s.payDriver(ctx, q, in, out); err != nil {
			return err
		}
		if err := s.settleRep(ctx, q, in.orderID, in.actorID, out); err != nil {
			return err
		}
		// **الطرفُ الرابع** — بعد أن تُقيَّد أنصبةُ الجميع، فيقرأ ما وقع
		// لا ما نُوي. (treasury.go)
		return s.creditTreasury(ctx, q, in.orderID, in.actorID)
	}

	// (4) تعذّرُ التسليم — **طلبُ تعويضٍ معلَّقٌ لا قيد** (قرارُ المالك ٢٠٢٦-١٠-٠٢)
	//
	// **كان تلقائيّاً بلا يد — ونُسخ**: قِيس على التجهيز ٥٬٠٠٠ تُدفع فوراً في
	// كلّ ضغطة، حتّى لـ«تأخّرتُ أنا». **فالذنبُ يقرّر أيستحقّ، والعملياتُ
	// توافق** من الباب اليدويّ القائم (`server/failure_aftermath.go`).
	//
	// **وذنبُ السائق لا تعويضَ فيه** — فلا يُكتب له طلبٌ أصلاً.
	if in.to == StFailed && in.driverID != nil {
		var fault, reason string
		if err := q.QueryRow(ctx,
			`SELECT COALESCE(fault, ''), COALESCE(fail_reason, '') FROM orders WHERE id = $1`,
			in.orderID).Scan(&fault, &reason); err != nil {
			return err
		}
		created, err := s.requestDriverCompensation(ctx, q, in.orderID, in.driverID,
			fault, reason, in.deliveryFee)
		if err != nil {
			return err
		}
		out.compensationRequested = out.compensationRequested || created
	}

	// (5) نهايةٌ فاشلةٌ بعد الاستلام — **الخسارةُ تُقيَّد بلا قرارٍ من أحد**
	//
	// المتجرُ قبض عند الاستلام والزبونُ لم يدفع (أو رُدّ له). **فالفرقُ على
	// المنصة** — وتقيّده الخزينةُ وحدها حين تُعيد الحساب.
	if refundOnEnter(in.to) && in.from != StDelivered && pastPickup[in.from] {
		// **والسائقُ دفع للمتجر ولم يقبض من الزبون شيئاً** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
		// **فالسلفةُ كلُّها تُردّ من الدرج.** والمتجرُ قبض كما كان يقبض.
		if in.driverID != nil {
			all, _, err := driverPaidFor(ctx, q, in.orderID, *in.driverID)
			if err != nil {
				return err
			}
			if err := recordAdvanceReturn(ctx, q, in.orderID, *in.driverID, all, in.actorID); err != nil {
				return err
			}
		}
		return s.creditTreasury(ctx, q, in.orderID, in.actorID)
	}
	// وقبل الاستلام: لا مالَ تحرّك، فلا خزينةَ تُحدَّث — **والنداءُ احتياطٌ
	// لا يكتب شيئاً إن لم يتغيّر شيء** (التعويضُ صار بعد الموافقة).
	if in.to == StFailed {
		return s.creditTreasury(ctx, q, in.orderID, in.actorID)
	}

	// (6) استرجاع بعد التسليم — عكس كل ما سبق
	//
	// **النموذج ٢: أجرةُ التوصيل المدفوعةُ وحدَها** (القرار ٦) — والبضاعةُ بين الزبون والمتجر
	// برّا الحسابات، **والكابتنُ يبقى بأجره** (أدّى المشوار). انظر `refundDeliveredFeeOnly`.
	if refundOnEnter(in.to) && in.from == StDelivered && in.moneyModel == MoneyModelGoodsOutside {
		return s.refundDeliveredFeeOnly(ctx, q, in, out)
	}
	if refundOnEnter(in.to) && in.from == StDelivered {
		if total := in.walletPaid + in.cashDue; total > 0 {
			if _, err := s.wallet.ApplyTx(ctx, q, in.customerID, total, "refund",
				in.orderID, "استرجاع طلب مُسلَّم", &in.actorID); err != nil {
				return err
			}
			out.credit(in.customerID, total, t.refunded2, notifications.AppCustomer)
		}
		if err := s.reverseCommissions(ctx, q, in.orderID, in.actorID); err != nil {
			return err
		}
		// **وعكسُ المستحقّات النقديّة** (طريقةُ التسوية «نقد»): القائمُ يُعكَس
		// في الاحتباس، والمدفوعُ يصير التزامَ متجرٍ للمنصة — لا يُعاد كتابةُ دفع.
		if err := s.reverseCashSettlements(ctx, q, in.orderID, in.actorID); err != nil {
			return err
		}
		// **بعد عكس الأنصبة لا قبله**: الخزينةُ تقرأ ما بقي مقيَّداً، فلو
		// قُرئت قبل العكس لحسبت أنصبةً ستُلغى بعد سطر.
		return s.creditTreasury(ctx, q, in.orderID, in.actorID)
	}
	return nil
}

// settleMerchant يقيّد مستحقَّ المتجر وعمولةَ المنصة — **عند الاستلام**.
//
// **المتجرُ ليس طرفاً في التوصيل**: باع وسلّم وانتهى. فمستحقُّه لحظةَ خروج
// البضاعة من يده، **وما يجري بعدها لا يخصّه** — لا فشلُ تسليمٍ ولا رفضُ زبون.
//
// **والعمولةُ معه**: هي تكلفةُ بيعته، والبيعةُ وقعت. (السياسة §٣-١)
func (s *Service) settleMerchant(ctx context.Context, q wallet.Querier, orderID, actorID string, driverID *string, out *settled) error {
	return s.settleMerchantFor(ctx, q, orderID, actorID, driverID, "", out)
}

// settleMerchantFor **مستحقُّ المتاجر — أو متجرٍ واحدٍ بعينه** (`only`): **الطلبُ بعدّة محطّات
// يُسوّى عند كلّ محطّةٍ لمتجرها وحدَه** (قرارُ المالك ٢٠٢٦-١١-٠٦، ٣أ — `StopPickup`). وفارغُه الكلّ.
func (s *Service) settleMerchantFor(ctx context.Context, q wallet.Querier, orderID, actorID string, driverID *string,
	only string, out *settled) error {
	// **لا يُقيَّد مرّتين.**
	//
	// تُنادى عند الاستلام، **وتُنادى ثانيةً عند التسليم احتياطاً**: الخريطةُ
	// تمنع بلوغَ التسليم بلا استلام، **لكنّ تجاوزَ أدمنٍ أو إصلاحَ بياناتٍ قد
	// يقفز فوقه** — وحينها يبقى المتجرُ بلا مستحقّ وعمولةُ المنصة صفراً،
	// **فيُقرأ الطلبُ ربحاً كاملاً وهو لم يُدفع ثمنُه.**
	//
	// **ومنعُ التكرار بالدفتر لا بالحالة**: يُسأل عن قيدٍ وقع، لا عن حالةٍ
	// يُظنّ أنها مرّت.
	// ══════════════════════════════════════════════════════════════
	// **الحارسُ الرجعيُّ للتراث** — طلبٌ سُوّي محفظةً قبل الترحيل (البند ١).
	// ══════════════════════════════════════════════════════════════
	//
	// **الهُويّةُ الآن `merchant_settlements` لكلّ (طلب، متجر)**، والطلباتُ
	// التاريخيّةُ لا صفَّ لها. فطلبٌ قُيّد له `merchant_earning` قبل الترحيل ثمّ
	// عاد إلى هنا (نداءُ التسليم الاحتياطيّ أو إصلاحُ بيانات) **لا يُقيَّد
	// ثانيةً**: لا صفَّ تسويةٍ + قيدُ محفظةٍ تاريخيٌّ ⇒ سُوّي سابقاً.
	var hasSettlements bool
	if err := q.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM merchant_settlements WHERE order_id = $1)`,
		orderID).Scan(&hasSettlements); err != nil {
		return err
	}
	if !hasSettlements {
		var legacy bool
		if err := q.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM wallet_transactions
			               WHERE ref = $1 AND kind = 'merchant_earning')`,
			orderID).Scan(&legacy); err != nil {
			return err
		}
		if legacy {
			return nil
		}
	}

	// **الأساسُ سعرُ الشراء لا سعرُ البيع.**
	//
	// `o.subtotal` صار **ما يدفعه الزبون** — سعرَ الشراء زائدَ هامشِنا.
	// **والمتجرُ لا يبيع بذلك السعر ولا يراه**، فمستحقُّه منه يعطيه هامشَنا،
	// **وعمولتُنا عليه تخصم منه على مالٍ لم يقبضه.**
	//
	// **وعمولةٌ على سعرٍ لا يراه المتجرُ عمولةٌ لا يفهمها**: يُقال له «٢٪»
	// فيحسبها على رقمه، فإن حُسبت على رقمنا **وجد خصماً لم يتوقّعه ولم
	// يُخبَر به** — والثقةُ تنكسر هكذا لا بالهامش المُعلَن.
	//
	// و`merchant_price` لقطةٌ في بند الطلب: **تكلفةُ الأمس تُقرأ كما كانت.**
	// **ولكلِّ مصدرٍ مستحقُّه وعمولتُه.**
	//
	// كان الطلبُ من مصدرٍ واحد فيُقرأ `orders.merchant_id`. **وبعد مصدرين صار
	// ذلك يدفع لصاحب المحطّة الأولى ثمنَ بضاعةِ الثاني** — فيربح من لم يبع،
	// **ويُحرم من باع.**
	//
	// **والعمولةُ لكلِّ متجرٍ بنسبته**: متجرٌ اتُّفق معه على ٢٪ وآخرُ على ٥٪
	// **لا تجمعهما نسبةٌ واحدة**، ونسبةُ صاحب المحطّة الأولى ليست عقداً على
	// غيره.
	//
	// وتُجمع البنودُ بمصدرها من **لقطةِ البند** لا من `menu_items` اليوم:
	// **يُنقل صنفٌ فتُعاد قراءةُ طلبات الأمس بمصدرٍ لم يحضّرها.**
	// ══════════════════════════════════════════════════════════════
	// **والنسبُ من لقطة الطلب لا من إعدادات اليوم** — `XQ-2` · `XG-25`
	// ══════════════════════════════════════════════════════════════
	//
	// **وكانت `merchants.commission_percent` تُقرأ لحظةَ التسليم** —
	// **فطلبٌ أُنشئ بخمسةٍ يُسوّى بخمسةَ عشرَ إن بُدّل الإعداد بينهما**،
	// **والمنصّةُ تدفع على اقتصادٍ لم يُوافَق عليه يومَ البيع.**
	//
	// **وتجاوزُ المتجر يبقى تجاوزاً**: صفةُ متجرٍ لا إعدادٌ عامّ —
	// **واللقطةُ تحلّ محلَّ العامِّ وحدَه.**
	shares, totalCommission, err := s.merchantShares(ctx, q, orderID)
	if err != nil {
		return err
	}
	// **النموذج ٢: صفُّ سجلٍّ بلا دفتر لكلّ متجر** (`settleMerchantRecord`) — نقداً دائماً.
	outside, err := goodsOutside(ctx, q, orderID)
	if err != nil {
		return err
	}

	if _, err := q.Exec(ctx,
		`UPDATE orders SET platform_commission = $2 WHERE id = $1`,
		orderID, totalCommission); err != nil {
		return err
	}

	// مستحقّ كلِّ متجر: **سعرُ شرائه ناقصَ عمولته** — لا سعرُ البيع.
	//
	// **لا `total`**: رسم التوصيل أجرُ خدمةٍ تؤدّيها المنصة بسائقها فليس من
	// نصيبه — والعمولة نفسها محسوبة على بضاعته، فالأساسان متسقان.
	for _, sh := range shares {
		// **صافٍ صفريٌّ أو سالبٌ لا يُسوّى** (§Z): عمولةُ ١٠٠٪ تُنتج صفراً —
		// لا صفَّ ولا قيدَ ولا مستحقّ، ومرّةً واحدةً بداهةً (لا شيءَ يقع).
		if sh.ownerID == nil || sh.due <= 0 {
			continue
		}
		if only != "" && !strings.EqualFold(sh.merchantID, only) {
			continue
		}
		if outside {
			if err := s.settleMerchantRecord(ctx, q, orderID, sh, driverID, actorID); err != nil {
				return err
			}
			continue
		}
		// **بوّابةُ الهُويّة لكلّ (طلب، متجر)** — «مرّةً واحدة» للطريقتين، وXOR بنيويّ.
		//
		// **والنسبةُ التي سُوّي بها تُكتب في الصفّ** (خلل PD-1، الهجرة 0506) — فتُقرأ منه في
		// كلّ نداءٍ بعده (`merchantShares`) ولو بُدّلت نسبةُ المتجر.
		var settleID string
		err := q.QueryRow(ctx, `
			INSERT INTO merchant_settlements
			       (order_id, merchant_id, owner_user_id, method, amount, state, commission_percent)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (order_id, merchant_id) DO NOTHING
			RETURNING id::text`,
			orderID, sh.merchantID, *sh.ownerID, sh.method, sh.due, initialState(sh.method), sh.pct).
			Scan(&settleID)
		if errors.Is(err, pgx.ErrNoRows) {
			// **تعارضٌ = تسويةٌ قائمة ⇒ تُتحقَّق ولا تُتجاوَز عمياءَ** (البند ١).
			if err := s.validateSettlement(ctx, q, orderID, sh.merchantID, sh.method, sh.due); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if sh.method == "wallet" {
			out.credit(*sh.ownerID, sh.due, t.merchantEarned, notifications.AppMerchant)
			_, txID, err := s.wallet.ApplyTxID(ctx, q, *sh.ownerID, sh.due, "merchant_earning",
				orderID, "مستحقّ عن بضاعةٍ سُلّمت للسائق", &actorID)
			if err != nil {
				return err
			}
			if _, err := q.Exec(ctx,
				`UPDATE merchant_settlements SET earning_tx_id = $2 WHERE id = $1`,
				settleID, txID); err != nil {
				return err
			}
			// **ودَينُ بضاعةٍ رُدّت يُقتطع من أوّل مستحقٍّ قادم** (قرارُ المالك ٢٠٢٦-٠٨-٠٤).
			if err := s.offsetMerchantDebt(ctx, q, sh.merchantID, *sh.ownerID,
				sh.due, orderID, actorID); err != nil {
				return err
			}
		} else {
			// **نقداً**: لا قيدَ في محفظة المتجر — التزامٌ في الاحتباس + اقتطاعُ دَين.
			if err := s.accrueCashSettlement(ctx, q, settleID, orderID, sh.merchantID,
				*sh.ownerID, sh.due, actorID); err != nil {
				return err
			}
			// **ثمّ يدفعه السائقُ للمتجر في الحال** (قرارُ المالك ٢٠٢٦-١٠-١٥) — القائمُ
			// بعد الاقتطاع، **ولا سطرَ في الدرج**. (`payCashByDriver`)
			if driverID != nil {
				if err := s.payCashByDriver(ctx, q, settleID, orderID, sh.merchantID, *driverID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// sourceShare **مستحقُّ مصدرٍ واحدٍ في الطلب** — متجرُه ومالكُه وعمولتُه وصافيه وطريقتُه.
type sourceShare struct {
	merchantID string
	ownerID    *string
	commission int64
	due        int64
	method     string
	// pct **النسبةُ التي حُسبت بها العمولة** — تُكتب في صفّ التسوية فتتثبّت (PD-1).
	pct pricing.Percent2
}

// settledPct **نسبةُ عمولة المتجر في هذا الطلب كما يُسوّى بها.**
//
// **ومتجرٌ له صفُّ تسويةٍ يحمل نسبتَه يُسوّى بها** (خلل PD-1، ٢٠٢٦-١١-٠٥): سُوّي عند الاستلام،
// **فيُطابَق عند التسليم ويُصحَّح بعد تعديل الطلب بنسبة استلامه** — ولو بدّلها المندوبُ أو الأدمنُ
// بينهما. **والنسبةُ الجديدةُ تسري على كلّ طلبٍ لم يُستلم من المتجر بعد.** وما لا صفَّ له، أو صفٌّ
// أقدمُ من الهجرة 0506 بلا نسبة، **على `orderPct` كما كان** (تجاوزُ المتجر ثمّ لقطةُ الطلب).
//
// **ولا تردّ عدماً أبداً** — فلا تُبلَغ قراءةُ الإعداد من معاملة الانتقال (`XG-48`).
func settledPct(override, frozen *pricing.Percent2, snap EconomicsSnapshot) *pricing.Percent2 {
	if frozen != nil {
		return frozen
	}
	return orderPct(override, snap)
}

// merchantShares **حصصُ المتاجر من الطلب كما تُسوّى** — مصدرٌ واحدٌ لـ`settleMerchant`
// ولما يُعرَض على السائق قبل الاستلام (`PayMerchants`)، **فلا يفترق رقمُ الشاشة عن
// رقم الدفتر.** (والشرحُ في `settleMerchant`.)
func (s *Service) merchantShares(ctx context.Context, q wallet.Querier, orderID string) ([]sourceShare, int64, error) {
	snap, err := s.snapshotOf(ctx, q, orderID)
	if err != nil {
		return nil, 0, err
	}

	// **ولقطةُ طريقةِ التسوية لكلّ مصدرٍ من `order_items`** — كلُّ بنودِ مصدرٍ
	// تحمل طريقتَه نفسَها (تُكتب في الإنشاء)، فـ`max` تلتقطها، وإعدادُ المتجر
	// اليومَ احتياطٌ لطلبٍ قديمٍ بلا لقطة.
	//
	// **ونسبةُ صفّ التسوية إن وُجد** (`ms.commission_percent`) — انظر `settledPct`.
	rows, err := q.Query(ctx, `
		SELECT COALESCE(oi.merchant_id, o.merchant_id)::text,
		       m.commission_percent, m.owner_user_id::text,
		       sum(oi.merchant_price * oi.qty),
		       COALESCE(max(oi.merchant_settlement_method), m.settlement_method),
		       ms.commission_percent
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN merchants m ON m.id = COALESCE(oi.merchant_id, o.merchant_id)
		LEFT JOIN merchant_settlements ms ON ms.order_id = oi.order_id AND ms.merchant_id = m.id
		WHERE oi.order_id = $1
		GROUP BY 1, 2, 3, m.settlement_method, ms.commission_percent`, orderID)
	if err != nil {
		return nil, 0, err
	}
	shares := []sourceShare{}
	var totalCommission int64
	for rows.Next() {
		var merchantID string
		// **وعمودُ العمولة تجاوزٌ لا نسخة** — فراغُه «اتبع العامّ».
		var pct, frozen *pricing.Percent2
		var owner *string
		var cost int64
		var method string
		if err := rows.Scan(&merchantID, &pct, &owner, &cost, &method, &frozen); err != nil {
			rows.Close()
			return nil, 0, err
		}
		p := settledPct(pct, frozen, snap)
		c := pricing.MerchantCommission(ctx, s.settings, p).Of(cost)
		totalCommission += c
		shares = append(shares, sourceShare{merchantID: merchantID, ownerID: owner, commission: c,
			due: cost - c, method: method, pct: *p})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	// **وطلبٌ بلا بنود يقع على القديم** — طلباتُ ما قبل السعرين، أو ما أُنشئ
	// بلا `order_items`. **وصفرٌ هنا يعني «لا مستحقّ» وهو أسوأُ من الخطأ.**
	if len(shares) == 0 {
		var fallbackID string
		var subtotal int64
		var pct, frozen *pricing.Percent2
		var owner *string
		var method string
		if err := q.QueryRow(ctx, `
			SELECT m.id::text, o.subtotal, m.commission_percent, m.owner_user_id::text, m.settlement_method,
			       ms.commission_percent
			FROM orders o JOIN merchants m ON m.id = o.merchant_id
			LEFT JOIN merchant_settlements ms ON ms.order_id = o.id AND ms.merchant_id = m.id
			WHERE o.id = $1`, orderID).Scan(&fallbackID, &subtotal, &pct, &owner, &method, &frozen); err != nil {
			return nil, 0, err
		}
		p := settledPct(pct, frozen, snap)
		c := pricing.MerchantCommission(ctx, s.settings, p).Of(subtotal)
		totalCommission = c
		shares = append(shares, sourceShare{merchantID: fallbackID, ownerID: owner, commission: c,
			due: subtotal - c, method: method, pct: *p})
	}

	return shares, totalCommission, nil
}

// offsetMerchantDebt يقتطع من مستحقٍّ جديدٍ ما بقي من دَينِ بضاعةٍ رُدّت.
//
// # ولماذا قيدان لا مبلغٌ منقوص
//
// كان يمكن أن يُقيَّد المستحقُّ ناقصاً من أوّله. **ومتجرٌ يرى رقماً أصغرَ بلا
// سطرٍ يقول لماذا يظنّ أنّه غُبن** — ويسأل، ولا يجد في كشفه ما يجيبه.
//
// **فسطرٌ يُعطي وسطرٌ يستردّ**، وكلاهما بمرجع طلبه.
//
// # وبالنوع نفسِه سالباً
//
// الخزينةُ تجمع `merchant_earning` لتعرف ما خرج للأطراف (`treasury.go`).
// **ونوعٌ لا تعرفه يجعلها تحسب أنّ المالَ خرج وهو عاد** — فتُقرأ خاسرةً وقد
// استُرِدّ لها.
func (s *Service) offsetMerchantDebt(ctx context.Context, q wallet.Querier,
	merchantID, ownerID string, available int64, orderID, actorID string) error {
	// **يُقرأ من الوقائع لا من الصورة** — `XG-31`.
	debt, err := obligations.Balance(ctx, q, obligations.PartyMerchant, merchantID)
	if err != nil {
		return err
	}
	if debt <= 0 {
		return nil
	}
	take, err := s.offsetRoom(ctx, q, ownerID, min(debt, available))
	if err != nil || take <= 0 {
		return err
	}
	// **والوصفُ من أسباب ما يُسدَّد فعلاً** — لا «بضاعةٌ رُدّت» لكلّ دين.
	note, err := obligations.OffsetNote(ctx, q, obligations.PartyMerchant, merchantID, take)
	if err != nil {
		return err
	}
	_, txID, err := s.wallet.ApplyTxID(ctx, q, ownerID, -take, "merchant_earning",
		orderID, note, &actorID)
	if err != nil {
		return err
	}
	// **وسطرُ تسويةٍ لكلّ التزامٍ مسّه الاقتطاع** — الأقدمُ أوّلاً.
	// **ويُوصَل بقيدِه في الدفتر**، فلا يبقى الاثنان متجاورَين بلا رابط.
	applied, err := obligations.Settle(ctx, q, obligations.PartyMerchant,
		merchantID, take, orderID, txID, &actorID)
	if err != nil {
		return err
	}
	if applied != take {
		return fmt.Errorf("تسويةُ دَينِ متجرٍ لم تُطابق: اقتُطع %d وسُوّي %d", take, applied)
	}
	return nil
}

// settleRep يقيّد نصيبَ المندوب — **عند التسليم**.
//
// **وعند الفشل لا يُقيَّد شيء**: عمولتُه على طلبٍ وصل، لا على طلبٍ خرج من
// المطبخ. (وهو قرارُ المالك: «عند الفشل يُشطب ويُكتب ملغي».)
func (s *Service) settleRep(ctx context.Context, q wallet.Querier, orderID, actorID string, out *settled) error {
	// **وطلبٌ بعدّة محطّات: كلُّ مندوبٍ من ربح متجره هو** (قرارُ المالك ٢٠٢٦-١١-٠٦، ٢أ) —
	// `settleRepParts`. **وطلبُ المتجر الواحد على مساره اليوم حرفاً.**
	if multi, err := stopsAbove1(ctx, q, orderID); err != nil || multi {
		if err != nil {
			return err
		}
		return s.settleRepParts(ctx, q, orderID, actorID, out)
	}
	var platformCommission, promoCost int64
	var repID *string
	var repIsBuyer bool
	var origin string
	// **وكلفةُ الكود معها** — خصمُه وإعفاءُ توصيله (قرارُ المالك ٢٠٢٦-١٠-١٥): الكوبونُ
	// من حصّة المنصّة، **فيُطرح من القاعدة قبل نصيب المندوب.** (`RepCommissionBase`)
	if err := q.QueryRow(ctx, `
		-- **وعرضُ التوصيل المجانيّ لا يُطرح** (قرارُ المالك ٢٠٢٦-١٠-٢٦: «المندوب ما له علاقة، ياخذ عمولته
		-- طبيعي مثل السائق، المنصّة تتحمّل») — يُستثنى إعفاءُ الحملة (free_delivery_claims) ويبقى الكوبون.
		SELECT o.platform_commission,
		       o.discount + o.promo_delivery_waived
		         - COALESCE((SELECT c.waived FROM free_delivery_claims c WHERE c.order_id = o.id), 0)
		         - COALESCE((SELECT l.waived FROM loyalty_rewards l WHERE l.order_id = o.id), 0),
		       m.sales_rep_user_id,
		       COALESCE(m.sales_rep_user_id = o.customer_id, false), o.origin
		FROM orders o
		-- **والمتجرُ التابعُ في المشتريات متجرُ الطلب هنا** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
		-- مندوبُه يأخذ نصيبَه من عمولته كما في الطلب العاديّ. **ومتجرُنا في طلب الواتساب كذلك**
		-- (قرارُ المالك ٢٠٢٦-١١-٠٨: «المندوب ياخذ عمولة طبعا اذا المتجر تابع للمندوب»).
		JOIN merchants m ON m.id = COALESCE(o.merchant_id, o.partner_merchant_id, o.pickup_merchant_id)
		WHERE o.id = $1`, orderID).Scan(&platformCommission, &promoCost, &repID, &repIsBuyer, &origin); err != nil {
		return err
	}

	// ══════════════════════════════════════════════════════════════
	// **ولا بوّابةَ مثبَّتةٌ في الشيفرة** — `XG-14` · `RQ-6`
	// ══════════════════════════════════════════════════════════════
	//
	// **كان هنا `platformCommission == 0` يمنع كلَّ شيء** — **ثمّ
	// يُحسَب من الهامش بعد أسطر.** **فيُبوَّب بوضعٍ ويُحسَب بآخر**،
	// **وهو أضيقُ من الوضعين معاً**: متجرٌ عمولتُه صفرٌ وهامشُه ألفٌ
	// **لا يُعطي مندوبَه شيئاً** — **واستحقاقٌ يضيع بلا أن يُقال.**
	//
	// **والباقي شرطٌ حقيقيّ**: **لا مندوبَ ⇒ لا مستحِقّ.**
	if repID == nil {
		return nil
	}

	// **واقتصادُ الطلب من لقطته** — `XQ-2`.
	snap, err := s.snapshotOf(ctx, q, orderID)
	if err != nil {
		return err
	}

	// المندوب لا يقبض عمولةً على شرائه هو.
	//
	// العمولة أُنشئت لتكافئ **جلب الزبائن**، وشراءُ المندوب من متجره ليس ترويجاً
	// بل استهلاك. دفعُها له يعني مالاً يخرج من المنصة بلا قيمة مقابلة، ويضخّم
	// أرقامه فتصير مقاييس أدائه تقيس إنفاقه لا عمله.
	//
	// وعمولة المنصة تبقى كاملة: المتجر باع فعلاً ويدين بها — الملغى هو **نصيب
	// المندوب** منها لا العمولة نفسها.
	if repIsBuyer {
		return nil
	}
	// عتبة التفعيل: لا عمولة عن عميلٍ لم يُثبت أنه يعمل.
	activated, err := s.merchantActivated(ctx, q, orderID, snap.ActivationOrders)
	if err != nil || !activated {
		return err
	}

	// **نصيبُه من الهامش لا من العمولة.**
	//
	// **الـ٢٪ مالٌ مرصودٌ لخسارة** — للطلبات التي تفشل فتتحمّلها المنصة. ولو
	// أخذ منها **لربح على متجرٍ هامشُه صفر والمنصةُ تدفع له من جيبها.**
	//
	// **وبالهامش يربح حين تربح ولا يربح حين لا تربح** — وهو أعدلُ حافزٍ
	// بينهما. ومتجرٌ جلبه ثمّ لم يُوضع على أصنافه هامشٌ لا يُنتج عمولة،
	// **وهو الصدق: لم تربح المنصةُ منه شيئاً.**
	//
	// والهامشُ **يُحسب من اللقطتين لا يُخزَّن** — فلا يفترق عن مصدريه.
	var margin int64
	if err := q.QueryRow(ctx,
		`SELECT `+OrderMarginSQL("$1"), orderID).Scan(&margin); err != nil {
		return err
	}
	// **وطلبُ الواتساب بلا أصنافٍ ولا هامش** — ربحُ المنصّة منه عمولتُه وحدَها، فهي قاعدتُه بكلّ وضع
	// (و«الاثنان» لا يعدّها مرّتين).
	source := pricing.CommissionSource(snap.CommissionSource)
	if origin == OriginWhatsApp {
		source, margin = pricing.SourcePlatformCommission, 0
	}
	// **والقاعدةُ بحسب الوضع المعتمد** — `RQ-6`. **ولا يُقرأ مجهولٌ
	// افتراضاً**: **وضعٌ فاسدٌ يُسقط التسويةَ ولا يدفع مالاً بالتخمين.**
	// **والوضعُ والنسبةُ من لقطة الطلب** — `XG-26` · `XG-27`.
	base := pricing.RepCommissionBase(source, platformCommission, margin, promoCost)
	repCommission := pricing.Amount{Mode: "percent", Value: snap.RepCommissionPercent}.Of(base)
	if repCommission <= 0 {
		return nil
	}
	// **والمندوبُ الموقوفُ تُحجَز عمولتُه ولا تُدفع** (قرارُ المالك ٢٠٢٦-١٠-٠٤) — تُصرف
	// إن عاد فعّالاً (`ReleaseHeldCommissions`). **وتبقى في ربح المنصّة حتّى ذلك.**
	if held, err := s.holdRepCommissionIfInactive(ctx, q, *repID, orderID, repCommission); err != nil || held {
		return err
	}
	if _, err := s.wallet.ApplyTx(ctx, q, *repID, repCommission, "commission",
		orderID, "عمولة عن طلب تم تسليمه", &actorID); err != nil {
		return err
	}
	// **ثمّ يُقتطَع ما عليه من التزامِ استردادٍ سابق** — `XG-10` · `PG-6`.
	//
	// **وبعد القيد لا قبله**: **العمولةُ تُقيَّد كاملةً فيرى المندوبُ في
	// كشفه ما استحقّه**، **ثمّ سطرٌ يقول كم اقتُطع ولماذا.** **ومن قيّد
	// ناقصاً ترك صاحبَه يظنّ أنّه غُبن ولا يجد في كشفه ما يجيبه.**
	if err := s.offsetRepDebt(ctx, q, *repID, repCommission, orderID, actorID); err != nil {
		return err
	}
	out.reps = append(out.reps, repPaid{repID: *repID, amount: repCommission})
	return nil
}

// **ومتجرٌ بلا مندوبٍ لا يُسقط استرجاعاً.**
//
// المقارنةُ `sales_rep_user_id = customer_id` تُنتج NULL لا false حين لا مندوبَ
// للمتجر، **فيسقط المسحُ في bool ويعود الاسترجاعُ بخطأ** — ولا يُردّ للزبون
// شيء. **ولم يظهر في التجربة الحيّة لأنّ متجرَ الميدان له مندوب**، وكلُّ متجرٍ
// بلا مندوبٍ كان استرجاعُ طلبه مستحيلاً. كشفه أوّلُ اختبارٍ نادى هذا المسار.
//
// reverseCommissions يعكس أثر التسليم المالي عند استرجاع طلب مُسلَّم:
// قيدٌ مضادٌّ لمستحقّ المتجر (الدفاتر لا تُعدَّل ولا تُحذف — تُصحَّح بقيد مقابل)
// وتصفيرُ لقطة عمولة المنصة كي لا تتضخّم التقارير وفواتير المتاجر.
// **وعمولةُ المندوب لا تُمسّ** (قرارُ المالك ٢٠٢٦-١٠-١٦) — انظر آخرَ الدالّة.
func (s *Service) reverseCommissions(ctx context.Context, q wallet.Querier, orderID, actorID string) error {

	// عكس مستحقّ المتجر أولاً: المنصة ردّت للزبون ثمن البضاعة، فلا يبقى للمتجر
	// مستحقٌّ عن بيعٍ لم يتمّ. وبلا هذا العكس يبقى مالٌ في دفتره عن طلب مُسترجَع —
	// وهو نفس تسريب R-14 من باب المتجر.
	//
	// **ويُعكس ما قُيّد فعلاً لا ما تقول المعادلة.**
	//
	// كان يُحسب `subtotal - platform_commission`، **و`subtotal` صار سعرَ البيع
	// لا سعرَ الشراء** — فلو بقيت الحسبةُ لَخُصم من المتجر هامشُنا معه: **مالٌ
	// لم يقبضه يُسترَدّ منه.** وفوقها تتغيّر النسبةُ بين القيد والعكس فيبقى
	// فرقٌ في محفظته بلا سبب.
	//
	// **والدفترُ يقول كم دُفع** — ولا يحتاج أن يُسأل مرّتين.
	// **ولكلِّ مطبخٍ عكسُه هو — لا مجموعُهما على واحد.**
	//
	// كشفته التجربةُ الحيّة (طلب #1009): كان يجمع قيودَ `merchant_earning`
	// كلَّها ثمّ **يخصم المجموعَ من صاحب المحطّة الأولى وحدَه**. ففي طلبٍ من
	// مطبخين قبض الأوّلُ ٤٣٬٢٠٠ **وخُصم منه ٥٠٬٨٠٠** — فصار رصيدُه سالباً
	// بسبعة آلافٍ لم يقبضها قطّ، **والثاني احتفظ بماله كاملاً على طلبٍ
	// مُسترَدّ.**
	//
	// **وهي علّةُ التسوية الأمامية نفسُها في مرآتها**: أُصلحت هناك ونُسيت هنا.
	// **والقيدُ يُعكس إلى المحفظة التي خرج منها**، لا إلى محفظةٍ يُظنّ أنها
	// صاحبتُه.
	mrows, err := q.Query(ctx, `
		SELECT user_id::text, sum(amount) FROM wallet_transactions
		WHERE ref = $1 AND kind = 'merchant_earning'
		GROUP BY user_id`, orderID)
	if err != nil {
		return err
	}
	type paidTo struct {
		userID string
		amount int64
	}
	paidList := []paidTo{}
	for mrows.Next() {
		var x paidTo
		if err := mrows.Scan(&x.userID, &x.amount); err != nil {
			mrows.Close()
			return err
		}
		paidList = append(paidList, x)
	}
	mrows.Close()
	if err := mrows.Err(); err != nil {
		return err
	}
	// ══════════════════════════════════════════════════════════════
	// **ولا يُشترَط حقُّ الزبون برصيدِ من بعده** — `XG-11`
	// ══════════════════════════════════════════════════════════════
	//
	// **العقدُ المعتمد** (قرارُ المالك في إغلاق ما قبل `P-5`):
	//
	//	CUSTOMER REFUND ENTITLEMENT MUST NOT DEPEND ON CURRENT
	//	DOWNSTREAM ACTOR BALANCES
	//
	// # وما كان يقع
	//
	// **كان يُخصم المستحقُّ كاملاً بلا سؤالٍ عن الرصيد** — **فإن كان
	// المتجرُ قد سحبه أسقط `CHECK (balance >= 0)` المعاملةَ كلَّها**:
	// يُردّ النداءُ `409`، **ولا يصل الزبونَ قرشٌ واحد.**
	//
	// **والزبونُ لم يفعل شيئاً** — دفع وانتظر ولم يصله طلبُه، **ثمّ
	// حُرم مالَه لأنّ طرفاً ثالثاً سحب مستحقَّه.**
	//
	// # ولماذا هذا الحلُّ لا غيرُه
	//
	// **الآليّةُ قائمةٌ ومُثبَتةٌ في مسار ردّ البضاعة** (`goods.go:160`):
	// **يُؤخذ ما تحتمله المحفظة، ويبقى الباقي ديناً** يُقتطَع من أوّل
	// مستحقٍّ قادم (`offsetMerchantDebt`). **وهي عينُ الحالة**: مالٌ
	// قُيّد للمتجر عن بيعٍ لم يتمّ.
	//
	// **فالعلّةُ أنّ المسارين افترقا** — أُصلح أحدُهما ونُسي الآخر.
	// **ولا آليّةَ جديدةٌ تُخترَع**: النوعُ نفسُه (`merchant_earning`
	// سالباً) فتراه الخزينة، **والدَّينُ في العمود الذي يعرفه التحصيل.**
	//
	// # ولا يُعفى المتجر
	//
	// **ما عجز عنه رصيدُه يبقى عليه** — **ولا يمحوه عجزُه.**
	// **ودَينُ تعديل الطلب يُطرح** (٢٠٢٦-١١-٠٣) — قائمٌ على المتجر أصلاً، فلا يُسترَدّ مرّتين.
	editDebts, err := editDebtsByOwner(ctx, q, orderID)
	if err != nil {
		return err
	}
	for i := range paidList {
		paidList[i].amount -= editDebts[paidList[i].userID]
	}
	for _, p := range paidList {
		if p.amount <= 0 {
			continue
		}
		// **ولا يُخصم إلّا ما تحتمله المحفظة** — والقيدُ يرفض السالبَ
		// **كلَّه لا جزأه.**
		// **وما تحتمله المحفظةُ هو المتاحُ لا الرصيد** — `XG-12`.
		var balance int64
		if err := q.QueryRow(ctx,
			`SELECT COALESCE((SELECT balance  FROM wallets WHERE user_id = $1), 0)
			      - COALESCE((SELECT reserved FROM wallets WHERE user_id = $1), 0)`,
			p.userID).Scan(&balance); err != nil {
			return err
		}
		take := p.amount
		if balance < take {
			take = balance
		}
		if rest := p.amount - take; rest > 0 {
			// **واقعةُ نشأةٍ لا زيادةُ عمود** — `XG-31`.
			//
			// **والالتزامُ على المتجر لا على مالكه**: **المالكُ قد
			// يتبدّل والدَّينُ يبقى للمتجر.** **والتحصيلُ يقرؤه من
			// `merchants` عند أوّل مستحقٍّ قادم.**
			//
			// **ومتجرُ الطلب لا أوّلُ متاجر المالك** (قرارُ المالك ٢٠٢٦-١٠-١٥): كان
			// يُقرأ `WHERE owner_user_id = $1` بلا طلب — **فمالكُ متجرين يُحمَّل دينَ
			// أحدهما على الآخر.** فيُقرأ من مصادر الطلب نفسِه (بنوده ومتجره) كما
			// يقرؤها ردُّ البضاعة (`goodsShares`)، **والأقدمُ احتياطاً إن غاب.**
			var mID string
			if err := q.QueryRow(ctx, `
				SELECT m.id::text FROM merchants m
				 WHERE m.owner_user_id = $1
				 ORDER BY EXISTS (
				           SELECT 1 FROM order_items oi JOIN orders o ON o.id = oi.order_id
				            WHERE oi.order_id = $2
				              AND COALESCE(oi.merchant_id, o.merchant_id) = m.id
				           UNION ALL
				           SELECT 1 FROM orders WHERE id = $2 AND merchant_id = m.id) DESC,
				          m.created_at, m.id
				 LIMIT 1`,
				p.userID, orderID).Scan(&mID); err != nil {
				return err
			}
			if _, err := obligations.Create(ctx, q, obligations.PartyMerchant,
				mID, rest, obligations.CauseRefundMerchant,
				orderID, &actorID); err != nil {
				return err
			}
		}
		if take <= 0 {
			continue
		}
		p.amount = take
		// **والقيدُ المضادُّ يُكتب في الحساب الذي يعكسه.**
		//
		// كان يُكتب `adjustment` — **نوعاً جامعاً** يكتبه أيضاً التعديلُ
		// اليدويُّ من لوحة المحفظة ومطالبةُ المنصة على المتجر. **وحسبةُ نصيب
		// المنصة تجمع `merchant_earning` و`driver_earning` و`commission` ولا
		// ترى `adjustment`** — فيبقى في دفترها أنّها دفعت للمتجر وقد استردّت.
		//
		// وقع فعلاً في `#1003`: خسرت الخزينةُ ٣٩٬٨٠٠ على طلبٍ قدرُه ٢٢٬٠٠٠،
		// **وعشرةُ آلافٍ وثمانمئةٍ منها عكسٌ مكتوبٌ لا تراه.**
		//
		// **وضمُّ `adjustment` إلى الجمع يفتح باباً أسوأ**: تعديلٌ يدويٌّ
		// بمرجع طلبٍ يُحرّك أرباحَه بلا قصد. **والصوابُ أن يعود القيدُ إلى
		// حسابه** — فتصير كلُّ حسبةٍ تجمع بالنوع صحيحةً من نفسها، **ولا
		// يبقى نوعٌ يُنسى.**
		//
		// **وفائدةٌ ثانيةٌ تأتي معه**: من يقرأ `sum(merchant_earning)` يقرأ
		// **الصافي** — فعكسٌ ثانٍ يجد صفراً فلا يقع، **والتكرارُ يمتنع من
		// نفسه** بدل أن يُخصم من متجرٍ مرّتين.
		if _, err := s.wallet.ApplyTx(ctx, q, p.userID, -p.amount, "merchant_earning",
			orderID, "عكس مستحقّ متجر — طلب مُسترجَع", &actorID); err != nil {
			return err
		}
	}

	if _, err := q.Exec(ctx,
		`UPDATE orders SET platform_commission = 0 WHERE id = $1`, orderID); err != nil {
		return err
	}
	// ══════════════════════════════════════════════════════════════
	// **وعمولةُ المندوب لا تُعكَس** — قرارُ المالك ٢٠٢٦-١٠-١٦ (لكلّ أنواع الطلبات)
	// ══════════════════════════════════════════════════════════════
	//
	// «المندوبُ ما إلو ذنب» — **جلب المتجرَ ووقع البيعُ، والاسترجاعُ بعد التسليم خلافٌ بين
	// المنصّة والزبون لا يخصّه.** فتبقى عمولتُه في محفظته، **ويتحمّلها الخزينةُ افتراضاً**:
	// `creditTreasury` تقرأ `commission` نصيبَ طرفٍ باقياً، فيكبر سالبُ الطلب بمقدارها.
	// **والمكتبُ يملك أن يحمّلها المتجرَ أو السائق** — دينٌ بسبب `refund_rep_share` بابُه
	// `ChargeRefundRepShareTx` في معاملة الاسترجاع نفسِها.
	//
	// **وكان يُعكَس** (`RQ-5` · قرارُ ٢٠٢٦-٠٩-٠٥: «ORDER REVENUE REVERSED → RELATED REP
	// COMMISSION REVERSED») — **فنُسخ.** والتزاماتُ `refund_rep_commission` القديمةُ تبقى كما
	// نشأت ويُقتطع منها كما كان (`offsetRepDebt`)، **ولا يُكتب جديدٌ منها.**
	return nil
}

// offsetRepDebt يقتطع التزامَ المندوب من عمولةٍ قادمة.
//
// **ومرآةُ `offsetMerchantDebt`** — **والتزامٌ يُقيَّد ولا يُحصَّل دفترٌ
// يتضخّم بلا معنى.**
//
// **ولا يُقتطَع إلّا ما تحتمله العمولةُ الجديدة** — **فمن عليه ألفٌ
// وعمولتُه مئةٌ يُقتطَع منه مئةٌ ويبقى تسعُمئة**، ولا يصير رصيدُه سالباً.
func (s *Service) offsetRepDebt(ctx context.Context, q wallet.Querier,
	repID string, available int64, orderID, actorID string) error {
	debt, err := obligations.Balance(ctx, q, obligations.PartyRep, repID)
	if err != nil {
		return err
	}
	if debt <= 0 {
		return nil
	}
	take, err := s.offsetRoom(ctx, q, repID, min(debt, available))
	if err != nil || take <= 0 {
		return err
	}
	note, err := obligations.OffsetNote(ctx, q, obligations.PartyRep, repID, take)
	if err != nil {
		return err
	}
	_, txID, err := s.wallet.ApplyTxID(ctx, q, repID, -take, "commission",
		orderID, note, &actorID)
	if err != nil {
		return err
	}
	applied, err := obligations.Settle(ctx, q, obligations.PartyRep,
		repID, take, orderID, txID, &actorID)
	if err != nil {
		return err
	}
	if applied != take {
		return fmt.Errorf("تسويةُ التزامِ مندوبٍ لم تُطابق: اقتُطع %d وسُوّي %d", take, applied)
	}
	return nil
}

// ══════════════════════════════════════════════════════════════════════
// **وحُذفت `repShare` و`repCommissionBase`** — `XQ-2`
// ══════════════════════════════════════════════════════════════════════
//
// **كانتا تقرآن النسبةَ والوضعَ من المخزن لحظةَ التسوية** — **وصار
// كلاهما في لقطة الطلب.**
//
// **ودالّةٌ ميّتةٌ تقرأ إعدادَ اليوم بابٌ يُفتَح بلا قصد** — **ومن
// ناداها غداً أعاد الحقيقةَ الثانية.** **فحُذفت ولم تُترَك.**

// AssignDriver إسناد يدوي من العمليات: يتحقق أن الحساب سائق نشط ثم يسند وينقل الحالة.
func (s *Service) AssignDriver(ctx context.Context, actorID string, actorRoles []string, orderID, driverID, note string) (*Order, error) {
	var isDriver bool
	err := s.db.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_roles ur JOIN users u ON u.id = ur.user_id
			WHERE ur.user_id = $1 AND ur.role_code = 'driver' AND u.status = 'active')`,
		driverID).Scan(&isDriver)
	if err != nil {
		return nil, err
	}
	if !isDriver {
		return nil, ErrNeedsDriver
	}

	var from string
	var cashDue int64
	var hasDriver bool
	err = s.db.QueryRow(ctx, `
		SELECT status, cash_due, driver_id IS NOT NULL
		FROM orders WHERE id = $1`, orderID).
		Scan(&from, &cashDue, &hasDriver)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// الإسناد اليدوي مسموح من التحضير أو البحث عن سائق
	if from != StPreparing && from != StDispatching {
		return nil, ErrBadTransition
	}
	// ══════════════════════════════════════════════════════════════════
	// **وحرّاسُ الإسناد اليدويّ في المحرّك لا في الشاشة** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ١٠)
	// ══════════════════════════════════════════════════════════════════
	//
	// **كانت الشاشةُ وحدَها تُرشِّح** — فمن نادى المسارَ مباشرةً أسند طلباً:
	//
	//	لسائقٍ خارج دوامه  ← يُخفى عن الطابور ولا يوصله أحد
	//	لطلبٍ أخذه سائق    ← يكتب فوق من قبله في الثانية نفسِها
	if hasDriver {
		return nil, ErrOrderTaken
	}
	// **ومن ترك الطلبَ يُرجَع إليه بيد العمليّات** (قرارُ المالك ٢٠٢٦-١١-٠٨: «ترك الطلب نفسه
	// بس عادي بدي ارجعو الو») — الاستثناءُ يحكم العرضَ التلقائيّ وحدَه، **والإسنادُ اليدويّ قرارُ
	// إنسانٍ يراه**: يُمحى من قائمة التاركين في الكتابة نفسِها، فإن تركه ثانيةً عاد إليها.
	var onShift bool
	if err := s.db.QueryRow(ctx,
		`SELECT COALESCE(on_shift, false) FROM users WHERE id = $1`, driverID).Scan(&onShift); err != nil {
		return nil, err
	}
	if !onShift {
		return nil, ErrDriverOffShift
	}
	// ══════════════════════════════════════════════════════════════════
	// **السقفُ النقديُّ — والفحصُ والإسنادُ في معاملةٍ واحدة**
	// ══════════════════════════════════════════════════════════════════
	//
	// **وكان `OverLimit` يقارن `held >= limit` وحدَه** — **فلا نقدُ
	// الطلب الداخل يُحسَب ولا ما بيده من طلباتٍ لم تُسلَّم.**
	// **قيس: ٢٧٠٬٠٠٠ مرّت والسقفُ ١٠٠٬٠٠٠**، **وثلاثةُ طلباتٍ
	// بأربعين ألفاً مرّت كلُّها.**
	//
	// **وصار الحكمُ من مصدرٍ واحد** (`cashbox.GuardTx`) — **يناديه
	// بابُ القبول كذلك، فلا صيغتان تنحرفان.**
	//
	// **والفحصُ والكتابةُ في معاملةٍ واحدةٍ بقفلِ سائق** — **وإسنادان
	// متزامنان كانا يقرآن صفراً معاً فيمرّان معاً.**
	// **والسقوفُ تُقرأ قبل فتح المعاملة** — **وقراءتُها داخلَها تطلب
	// اتّصالاً ثانياً والأوّلُ في اليد** (`XG-46`/`XG-48`).
	cashLimit := s.cashbox.Limit(ctx)
	activeMax := s.settingInt(ctx, "drivers.max_active_orders")

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// **وسقفُ الطلبات النشطة لم يكن يُسأل هنا أصلاً** (`D24`):
	// **ثلاثةُ طلباتٍ والسقفُ واحدٌ وكلُّها مرّت.** **والحكمان صارا
	// تحت قفلٍ واحدٍ لصاحبهما.**
	if err := s.AdmitDriverTx(ctx, tx, driverID, Admission{
		CashDue: cashDue, CashLimit: cashLimit, ActiveMax: activeMax, OrderID: orderID,
	}); err != nil {
		return nil, err
	}
	// **والكتابةُ مشروطةٌ — لا تكتب فوق سائقٍ قبل في الثانية نفسِها** (البند ١٣).
	//
	// **والعرضُ الحيُّ لغيره يُمحى معها**: سائقٌ ثانٍ يرنّ هاتفُه بطلبٍ أُسند —
	// يضغط «قبول» فيُردّ، **ويقرأ المنصّةَ تعبث به.**
	tag, err := tx.Exec(ctx, `
		UPDATE orders SET driver_id = $2, updated_at = now(),
		       offered_driver_id = NULL, offer_expires_at = NULL,
		       excluded_drivers = array_remove(excluded_drivers, $2::uuid)
		 WHERE id = $1 AND driver_id IS NULL
		   AND status IN ('preparing','dispatching')`,
		orderID, driverID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrOrderTaken
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	// من التحضير: نمر عبر dispatching ثم assigned لسجل أحداث سليم
	if from == StPreparing {
		if _, err := s.Transition(ctx, actorID, actorRoles, orderID, StDispatching, note); err != nil {
			return nil, err
		}
	}
	return s.Transition(ctx, actorID, []string{"ops"}, orderID, StAssigned, note)
}

// payDriver يقيّد أجر السائق عن طلبٍ سلّمه.
//
// **الأجر خارج مبلغ الدَّين عمداً**: يُقيَّد في محفظته مستقلاً ويسلّم النقد كاملاً
// للمكتب. لو سلّم المبلغ ناقصاً أجره لما عاد مجموع ما حصّله يساوي مجموع ما
// سلّمه، فتصير تسوية الصندوق غير قابلة للمطابقة — وهي آخر ما يُراجَع عند الخلاف.
//
// والنمط من الإعدادات لا من الشيفرة: نسبةً من رسم التوصيل أو مبلغاً مقطوعاً،
// يُبدَّل بلا نشر. (ونمطٌ ثالث حسب المسافة حين تتوفّر مواقع السائقين الحيّة.)
// **وحصّةُ السائق هي أجرةُ التوصيل — كلُّها.**
//
// (قرارُ المالك ٢٠٢٦-٠٨-٠٤: «حصّةُ السائق هي أجرة التوصيل».)
//
// # ولا نسبةَ ولا نمطَ ولا مفتاح
//
// كانت ثلاثةَ مفاتيح: نمطٌ ونسبةٌ ومقطوع. **وحُذفت مع الإعدادات ولم تُعَد** —
// فقُرئت أصفاراً، **فسلّم السائقُ ولم يُقيَّد له قرش**، وابتلعت الخزينةُ
// أجرةَ التوصيل كاملة. (وقع في `#1001`.)
//
// **والقاعدةُ الآن لا تحتاج مفتاحاً**: ما يدفعه الزبونُ توصيلاً يقبضه من
// أوصل. **ورقمٌ لا يُشتقّ لا يفترق.**
//
// # وربحُ المنصة من غيره
//
//	الهامشُ         ←  يُضاف على الزبون فوق سعر الشراء
//	عمولةُ المتاجر  ←  تُقتطع من سعر شراء المتجر
//	التوصيلُ        ←  **يمرّ إلى السائق ولا يبقى منه شيء**
//
// **والمنصةُ لا تربح من مشوارٍ لم تقده.**

func (s *Service) payDriver(ctx context.Context, q wallet.Querier, in settlement, out *settled) error {
	if in.driverID == nil {
		return nil
	}
	if in.deliveryFee <= 0 {
		return nil
	}
	if _, err := s.wallet.ApplyTx(ctx, q, *in.driverID, in.deliveryFee, "driver_earning",
		in.orderID, "أجر توصيل طلب مُسلَّم", &in.actorID); err != nil {
		return err
	}
	out.credit(*in.driverID, in.deliveryFee, t.driverEarned, notifications.AppDriver)
	// **ودينُه ينقطع من أجره** (قرارُ المالك ٢٠٢٦-١٠-١٥) — بعد القيد لا قبله.
	return s.offsetDriverDebt(ctx, q, *in.driverID, in.deliveryFee, in.orderID, in.actorID)
}

// offsetRoom **ما يجوز اقتطاعُه من المحفظة الآن لسداد دين** — لا أكثرَ من الرصيد الموجب.
//
// (بلاغُ الإنتاج ٢٠٢٦-١١-٠٧، الطلب ١٢٤٤.) **سائقٌ عليه سلفةٌ ودين**: الأجرةُ تُقيَّد فيُنقص
// المُطلِقُ `advance_owed` بقدرها، **ثمّ يُقتطع الدينُ منها فينزل الرصيدُ تحت حدّ السلفة**
// ويسقط `wallets_balance_check` — فيُردّ التسليمُ كلُّه بـ`insufficient_balance`.
// **فالأجرةُ تسدّ السلفةَ أوّلاً، والدينُ يبقى التزاماً مفتوحاً** يُسدَّد حين يصير الرصيدُ موجباً.
func (s *Service) offsetRoom(ctx context.Context, q wallet.Querier, userID string, want int64) (int64, error) {
	if want <= 0 {
		return 0, nil
	}
	room, err := s.wallet.AvailableTx(ctx, q, userID)
	if err != nil {
		return 0, err
	}
	return max(0, min(want, room)), nil
}

// offsetDriverDebt يقتطع دينَ السائق من أجرٍ جديد — **كاملاً ما احتمله الأجر.**
//
// **ومرآةُ `offsetRepDebt`** (قرارُ المالك ٢٠٢٦-١٠-١٥): **الأجرُ يُقيَّد كاملاً
// فيرى السائقُ ما استحقّه، ثمّ سطرٌ بالنوع نفسِه سالباً يقول كم انقطع ولماذا.**
// **وبمرجع الطلب** — فتقرأ الخزينةُ صافيَ الأجر حين تُعيد حسابَ نصيبها
// (`creditTreasury`)، **فيعود المقتطَعُ إليها ويبقى دفترُ الطلب متوازناً**
// (`FI-06.a`). **وأجرُ الطلب المعتمَدُ يُقرأ بلا سطور الاقتطاع** (`FI-06.c`).
func (s *Service) offsetDriverDebt(ctx context.Context, q wallet.Querier,
	driverID string, available int64, orderID, actorID string) error {
	debt, err := obligations.Balance(ctx, q, obligations.PartyDriver, driverID)
	if err != nil {
		return err
	}
	take, err := s.offsetRoom(ctx, q, driverID, min(debt, available))
	if err != nil || take <= 0 {
		return err
	}
	note, err := obligations.OffsetNote(ctx, q, obligations.PartyDriver, driverID, take)
	if err != nil {
		return err
	}
	_, txID, err := s.wallet.ApplyTxID(ctx, q, driverID, -take, "driver_earning",
		orderID, note, &actorID)
	if err != nil {
		return err
	}
	applied, err := obligations.Settle(ctx, q, obligations.PartyDriver,
		driverID, take, orderID, txID, &actorID)
	if err != nil {
		return err
	}
	if applied != take {
		return fmt.Errorf("تسويةُ دينِ سائقٍ لم تُطابق: اقتُطع %d وسُوّي %d", take, applied)
	}
	return nil
}

// merchantActivated هل بلغ عميلُ هذا الطلب عتبةَ التفعيل؟
//
// **طلبات المندوب نفسه لا تُحتسب في العتبة**. ولولا هذا الاستثناء لصارت العتبة
// بلا معنى: يشتري المندوب خمس مرّات من متجره فيُفعّله بيده، ثم يقبض عمّا بعدها.
// وقد مُنع من العمولة على شرائه فلا يُترك له بابٌ يفتحه بها.
//
// والعدّ **يشمل الطلب الحالي**: هو طلبٌ مُسلَّم فعلاً، فاستثناؤه يؤخّر التفعيل
// طلباً بلا سبب.
// **والعتبةُ من لقطة الطلب لا من المخزن** — `XG-28` · `XQ-2`:
// **عتبةٌ تُرفَع اليومَ لا تُبطل استحقاقاً نشأ أمس.**
func (s *Service) merchantActivated(ctx context.Context, q wallet.Querier, orderID string, threshold int64) (bool, error) {
	if threshold <= 1 {
		return true, nil
	}
	var delivered int64
	if err := q.QueryRow(ctx, `
		SELECT count(*)
		FROM orders o
		JOIN merchants m ON m.id = COALESCE(o.merchant_id, o.partner_merchant_id, o.pickup_merchant_id)
		WHERE COALESCE(o.merchant_id, o.partner_merchant_id, o.pickup_merchant_id) =
		      (SELECT COALESCE(merchant_id, partner_merchant_id, pickup_merchant_id) FROM orders WHERE id = $1)
		  AND o.status = 'delivered'
		  AND o.customer_id IS DISTINCT FROM m.sales_rep_user_id`, orderID).Scan(&delivered); err != nil {
		return false, err
	}
	return delivered >= threshold, nil
}

// cancelWindowSec مهلةُ تدارُك الزبون بالثواني.
//
// **تُقرأ من موضعين**: المحرّكُ يفرضها، والشاشةُ تعدّها تنازلياً. ولو حسبها
// كلٌّ بنفسه **لعدّ الزبونُ ثانيةً والخادمُ ثانيةً أخرى** — فيضغط على زرٍّ
// يراه حيّاً ويُردّ عليه بـ«انقضت المهلة».
func (s *Service) cancelWindowSec(ctx context.Context) int64 {
	if s.settings == nil {
		return 120
	}
	return s.settings.GetInt(ctx, "orders.customer_cancel_window_sec")
}

// CancelSecondsLeft ما بقي للزبون من مهلة الإلغاء — وصفرٌ إن لم يبقَ شيء.
//
// **يُرسل رقماً نسبياً لا موعداً مطلقاً**: ساعةُ الهاتف قد تسبق ساعةَ الخادم
// بدقائق، **فموعدٌ مطلقٌ يُقرأ عند المستخدم منقضياً وهو حيّ** أو حيّاً وهو
// منقضٍ. والنسبيُّ لا يعرف الساعتين.
func (s *Service) CancelSecondsLeft(ctx context.Context, o *Order) int {
	// **والطلبُ الخاصُّ بلا مهلةٍ إلى أن يُشترى** — (٢٠٢٦-٠٨-١٠).
	//
	// **حدُّه حدثٌ لا ساعة**: خروجُ المال من جيب السائق. **ورقمٌ ينقص
	// على الشاشة يستعجل صاحبَه بلا سبب** — لا مطبخَ بدأ يطبخ.
	if o.Kind == KindCustom {
		// **وبعد انطلاق السائق لا إلغاء** (٢٠٢٦-١٠-٠٣) — `assigned` خرجت من هنا.
		switch o.Status {
		case StPending, StDispatching:
			return -1
		default:
			return 0
		}
	}
	// **والطلبُ بعدّة محطّات «بانتظار» حتّى يجيب كلُّ متجر** — ومهلتُه من أوّل قبول (G7).
	if o.Stops > 1 && (o.Status == StPending || o.Status == StAccepted) {
		first := s.firstPartAcceptedAt(ctx, o.ID)
		if first == nil {
			if o.Status == StAccepted {
				return 0
			}
			return -1
		}
		left := s.cancelWindowSec(ctx) - int64(time.Since(*first).Seconds())
		if left < 0 {
			return 0
		}
		return int(left)
	}
	if o.Status != StAccepted || o.AcceptedAt == nil {
		if o.Status == StPending {
			// **قبل قبول المتجر لا مهلة أصلاً** — يُلغي متى شاء.
			return -1
		}
		return 0
	}
	left := s.cancelWindowSec(ctx) - int64(time.Since(*o.AcceptedAt).Seconds())
	if left < 0 {
		return 0
	}
	return int(left)
}
