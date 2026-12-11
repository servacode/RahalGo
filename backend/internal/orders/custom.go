package orders

// **الطلبُ الخاصّ — ما ليس في المنصّة.**
//
// (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «الزبون يريد أكلاً من مطعمٍ محدَّد أو شيئاً من
//
//	سوقٍ غير موجودٍ بالمتجر».)
//
// # وثلاثةُ فروقٍ عن الطلب العاديّ
//
//  1. **لا متجرَ له** — الزبونُ يصف ما يريد بلفظه.
//  2. **ولا سعرَ عند إنشائه** — يُعرَف حين يشتري السائق.
//  3. **ولا أثرَ ماليَّ في المنصّة** — السائقُ يدفع من جيبه ويستردّ عند
//     التسليم، **والمنصّةُ توثّق ولا تحاسب.**
//
// # وما عدا ذلك فهو طلبٌ كسائر الطلبات
//
// **يُوزَّع بالدور، وتُفتح محادثتُه عند الإسناد، ويمشي مراحلَ الطريق، ويُشتكى
// عليه، ويُقيَّم.** ولو كان كياناً ثانياً لَلزم بناءُ ذلك كلِّه من جديد، **ثمّ
// افتراقُه عنه** — يُصلَح شرطٌ هنا ويُنسى هناك.

import (
	"context"
	"errors"
	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

var (
	// ErrNotCustom **توثيقُ المبلغ للخاصّ وحدَه.**
	ErrNotCustom = httpx.NewError(http.StatusConflict,
		"not_custom_order", "errors.not_custom_order")

	// ErrCustomTooEarly **ولا يُوثَّق قبل أن يكون له سائق** — هو من يتّفق.
	ErrCustomTooEarly = httpx.NewError(http.StatusConflict,
		"custom_not_assigned", "errors.custom_not_assigned")

	// ErrCustomNotAgreed **ولا يبدأ قبل أن يُوثَّق ما اتُّفق عليه.**
	ErrCustomNotAgreed = httpx.NewError(http.StatusConflict,
		"custom_not_agreed", "errors.custom_not_agreed")

	// ErrQuoteChanged **تغيّر العرضُ بين عرضِه وتأكيدِه** — Batch 2a.
	//
	// **الزبونُ يؤكّد مبلغاً ونسخةً بعينهما**: فإن تبدّل أحدُهما قبل أن يصل
	// تأكيدُه رُدّ **ليقرأ العرضَ الجديدَ ويؤكّده** — **ولا يُقفَل سعرٌ لم يره.**
	ErrQuoteChanged = httpx.NewError(http.StatusConflict,
		"quote_changed", "errors.quote_changed")

	// ErrGoodsPending **ولا «تم شراء المطلوب» قبل توثيق ثمن البضاعة** (٢٠٢٦-١٠-٠٣) — في المشتريات.
	ErrGoodsPending = httpx.NewError(http.StatusConflict,
		"goods_not_documented", "errors.goods_not_documented")
	// ErrAgreeStep **خطوةُ توثيقٍ لا تصحّ هنا** — ثمنُ بضاعةٍ في أمانة، أو قبل الأجرة.
	ErrAgreeStep = httpx.NewError(http.StatusConflict,
		"agree_wrong_step", "errors.agree_wrong_step")
	// ErrQuoteNotConfirmed **ولا يبدأ الشراءُ قبل أن يؤكّد الزبونُ العرضَ الحاليّ** — Batch 2a.
	ErrQuoteNotConfirmed = httpx.NewError(http.StatusConflict,
		"quote_not_confirmed", "errors.quote_not_confirmed")

	// ErrCustomLocked **ولا يُعدَّل العرضُ بعد الاستلام** — Batch 2a.
	//
	// **بعد أن يستلم السائقُ البضاعةَ يُقفَل السعر**: لا السائقُ يغيّره ولا
	// يُعاد التأكيد. **وما بعدَه تصحيحٌ أو تعويضٌ بيد الأدمن، موثَّقٌ.**
	ErrCustomLocked = httpx.NewError(http.StatusConflict,
		"custom_locked", "errors.custom_locked")

	// ErrQuoteReconfirmPending **ولا تسليمَ والسعرُ الجديدُ بانتظار تأكيد الزبون**
	// (قرارُ المالك ٢٠٢٦-١٠-١٥) — المكتبُ رفع السعرَ بعد الاستلام، **فالزبونُ يؤكّد
	// ما سيدفعه قبل أن يُسلَّم.** وهو بوّابةُ التسليم كما `ErrQuoteNotConfirmed`
	// بوّابةُ الاستلام.
	ErrQuoteReconfirmPending = httpx.NewError(http.StatusConflict,
		"quote_reconfirm_pending", "errors.quote_reconfirm_pending")

	// ErrQuoteNothingPending **لا سعرَ جديدٌ يُرفض** — العرضُ الحاليُّ مؤكَّدٌ أصلاً.
	ErrQuoteNothingPending = httpx.NewError(http.StatusConflict,
		"quote_nothing_pending", "errors.quote_nothing_pending")

	// ErrGoodsUSDNotPurchase **ثمنٌ بالدولار للمشتريات وحدَها** (٢٠٢٦-١١-٠٩) — الأمانةُ بلا ثمن.
	ErrGoodsUSDNotPurchase = httpx.NewError(http.StatusConflict,
		"goods_usd_not_purchase", "errors.goods_usd_not_purchase")
)

// CustomGoodsUSDMax **أعلى ثمنٍ بالدولار يُوثَّق — بالسنتات** (ألفُ دولار) — كسقف الليرة.
const CustomGoodsUSDMax int64 = 100_000

// ErrCustomGoodsUSDTooHigh **ثمنٌ بالدولار فوق `CustomGoodsUSDMax`** — والحدُّ دولاراتٍ نصّاً.
func ErrCustomGoodsUSDTooHigh() error {
	return &httpx.AppError{
		Status: http.StatusUnprocessableEntity, Code: "custom_goods_usd_too_high",
		MessageKey: "errors.custom_goods_usd_too_high",
		Details:    map[string]any{"max": strconv.FormatInt(CustomGoodsUSDMax/100, 10)},
	}
}

// CustomGoodsMax **أعلى ثمنِ بضاعةٍ يُوثَّق** (تجربةُ القبول ٢٠٢٦-١٠-٠٣) — كان يُقبل أيُّ
// رقمٍ فيجمع المجموعُ ما لا يُدفع ويقترب من فيض العدد. **ومئةُ ألفٍ بالليرة الجديدة
// (عشرةُ ملايين بالقديمة — ٢٠٢٦-١٠-١٥) أكثرُ من أيّ مشوارٍ بدرّاجة.**
const CustomGoodsMax int64 = 100_000

// ErrCustomFeeRange **أجرةُ الطلب الخاصّ خارجَ حدَّيها** (قرارُ المالك ٢٠٢٦-١٠-٠٣ مساءً) —
// قِيس صفرٌ وألفُ مليار مقبولَين. **والحدّان في التفصيل نصّاً** — يقولهما التطبيقُ للسائق.
func ErrCustomFeeRange(lo, hi int64) error {
	return &httpx.AppError{
		Status: http.StatusUnprocessableEntity, Code: "custom_fee_out_of_range",
		MessageKey: "errors.custom_fee_out_of_range",
		Details:    map[string]any{"min": strconv.FormatInt(lo, 10), "max": strconv.FormatInt(hi, 10)},
	}
}

// ErrCustomFeeFixed **الكابتنُ يحاول تغيير أجرة التوصيل** (قرارُ المالك ٢٠٢٦-١٢-١١) — الأجرةُ للإدارة
// والموظّفين وحدَهم. **ورمزُه `forbidden`** فيقول التطبيقُ القديمُ «لا تملك صلاحية هذا الإجراء» بنصّه
// الموجود — لا خطأً عامّاً — والطلبُ لا يتبدّل فيه شيء.
var ErrCustomFeeFixed = httpx.NewError(http.StatusForbidden, "forbidden", "errors.custom_fee_fixed")

// ErrCustomGoodsTooHigh **ثمنُ بضاعةٍ فوق `CustomGoodsMax`.**
func ErrCustomGoodsTooHigh() error {
	return &httpx.AppError{
		Status: http.StatusUnprocessableEntity, Code: "custom_goods_too_high",
		MessageKey: "errors.custom_goods_too_high",
		Details:    map[string]any{"max": strconv.FormatInt(CustomGoodsMax, 10)},
	}
}

// customFeeBounds **حدّا أجرةٍ يكتبها الكابتن** — لطلبٍ خاصٍّ قديمٍ وحدَه أجرتُه «يحدّدها السائق» (وُلد قبل
// ٢٠٢٦-١٢-١١ ولقطتُه عليه). **والجديدُ أجرتُه أجرةُ المنطقة لا يكتبها الكابتن أصلاً.**
func (s *Service) customFeeBounds(context.Context) (lo, hi int64, ok bool) {
	return 1, ManualFeeMax, true
}

// isCustom **أطلبٌ خاصٌّ هو؟** — سؤالٌ يُسأل قبل قرارٍ يخصّه.
//
// **ويردّ `false` عند الشكّ**: خطأُ قراءةٍ يجعله عاديّاً، **وهو الأسلم** —
// العاديُّ مسارُه المبنيّ المختبَر.
func (s *Service) isCustom(ctx context.Context, orderID string) bool {
	var kind string
	if err := s.db.QueryRow(ctx,
		`SELECT kind FROM orders WHERE id = $1`, orderID).Scan(&kind); err != nil {
		return false
	}
	return kind == KindCustom
}

// MaxCustomRequest **حدُّ وصف الطلب.**
//
// **وما يُطلب يُوصف في سطرين**: «شاورما دجاج من مطعم الأصيل، بلا ثوم».
// **وحدٌّ واسعٌ يجعله رسالةً**، والرسالةُ محلُّها المحادثة بعد الإسناد.
const MaxCustomRequest = 600

// ══════════════════════════════════════════════════════════════════════
// **أجرةُ الطلب الخاصّ: أجرةُ منطقة التسليم، والكابتنُ لا يغيّرها** (قرارُ المالك ٢٠٢٦-١٢-١١)
// ══════════════════════════════════════════════════════════════════════
//
// كانت سياسةً في الإعدادات (`delivery.custom_fee_source`: السائقُ أو المنصّة، وأجرةٌ للمشتريات وأخرى
// للأمانة، وإذنٌ للسائق بالتعديل). **وصارت كسائر التوصيلات**: المنصّةُ تحدّدها (`admin_defined`) من
// منطقة نقطة التسليم (أو الافتراضيّة)، **وتُلقَط على الطلب** (`custom_fee_snapshot`) **ولا إذنَ للكابتن**
// (`custom_driver_may_change_fee = false`). والمكتبُ يعدّلها على الطلب الواحد كما كان.
const customFeeSourceAdmin = "admin_defined"

// AmanahSendZoneFeeTx **«أبعت أمانة»: التسليمُ لموقع المستلِم لا لموقع صاحبها** (٢٠٢٦-١٢-٠٦) — فالأجرةُ
// أجرةُ منطقة نقطة المستلِم إن عُرفت، **وبلاها الافتراضيّةُ** (قرارُ المالك ٢٠٢٦-١٢-١١) ولو سُعّر الطلبُ
// بمنطقة صاحبها عند الإنشاء.
func (s *Service) AmanahSendZoneFeeTx(ctx context.Context, q dbtx.Querier, o *Order, lat, lng *float64) error {
	if o == nil {
		return nil
	}
	fee := s.DefaultFee(ctx, q)
	if lat != nil && lng != nil {
		zf, ok, err := s.ZoneFeeAt(ctx, q, *lat, *lng)
		if err != nil {
			return err
		}
		if ok {
			fee = zf
		}
	}
	if _, err := q.Exec(ctx, `
		UPDATE orders SET custom_fee_source = $2, custom_fee_snapshot = $3, custom_driver_may_change_fee = false
		 WHERE id = $1`, o.ID, customFeeSourceAdmin, fee); err != nil {
		return err
	}
	o.CustomFeeSource, o.CustomFeeSnapshot, o.CustomDriverMayChangeFee = customFeeSourceAdmin, &fee, false
	o.ZoneFeeApplied = true
	return nil
}

// CreateCustom **يُنشئ طلباً خاصّاً — بلا متجرٍ ولا سعر.**
//
// **وأعمدةُ المال أصفار**: `subtotal` و`total` و`delivery_fee` و`cash_due`.
// **فيمرّ على الدفتر كأنّه لم يكن** — وهو ما يجب.
//
// **والدفعُ نقدٌ أو محفظة** — (قرارُ المالك ٢٠٢٦-٠٨-٠٩). **ولا يُخصم شيءٌ
// هنا**: المبلغُ مجهولٌ حتّى يتّفقا، **والخصمُ عند التسليم لا عند الطلب.**
func (s *Service) CreateCustom(ctx context.Context, customerID, request,
	addressText, payment, notes string, lat, lng float64) (*Order, error) {
	// **والمحفظةُ خيارٌ** — (قرارُ المالك ٢٠٢٦-٠٨-٠٩). **وما عداهما نقد**:
	// قيمةٌ مجهولةٌ من العميل لا تصير طريقةَ دفع.
	if payment != "wallet" {
		payment = "cash"
	}
	request = strings.TrimSpace(request)
	if request == "" || strings.TrimSpace(addressText) == "" {
		return nil, httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")
	}
	if len([]rune(request)) > MaxCustomRequest {
		request = string([]rune(request)[:MaxCustomRequest])
	}

	// **ومن مُنع النقدَ في العاديّ يُمنعه في الخاصّ** — `D6` (انظر الشرحَ في
	// `CreateCustomTx`). **والحدُّ واحدٌ لكلّ بابٍ يُنشئ طلباً خاصّاً.**
	if payment == "cash" {
		blocked, err := s.cashBlocked(ctx, s.db, customerID)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, ErrCashBlocked
		}
	}

	// **وتوثيقُ واتساب يشمل الخاصَّ كما يشمل العاديّ** — `D8` (انظر الشرحَ في
	// `CreateCustomTx`). **والسياسةُ واحدةٌ لكلّ بابٍ يُنشئ طلباً خاصّاً.**
	if s.settings != nil && s.settings.RequireWhatsApp(ctx, "customers.require_whatsapp") {
		var verified bool
		if err := s.db.QueryRow(ctx,
			`SELECT whatsapp_verified_at IS NOT NULL FROM users WHERE id = $1`,
			customerID).Scan(&verified); err != nil {
			return nil, err
		}
		if !verified {
			return nil, ErrWhatsAppRequired
		}
	}

	// **وسقفُ المفتوح يشمله** — القاعدةُ نفسُها: من بيده ثلاثةٌ لا يفتح رابعاً.
	//
	// **ولو استُثني لَصار باباً يلتفّ به على السقف** — يُنشئ خاصّةً بلا حدّ.
	if err := s.checkOpenLimit(ctx, s.db, customerID); err != nil {
		return nil, err
	}

	// **والطلبُ الخاصُّ يُلتقَط اقتصادُه كغيره** — `XQ-2`: **سعرُه
	// يُتّفق عليه لاحقاً، ونسبُه تُثبَّت اليوم.**
	snap, err := s.snapshotNow(ctx, s.db)
	if err != nil {
		return nil, err
	}
	// **وأجرةُ منطقة التسليم تُلقَط مع الطلب** (قرارُ المالك ٢٠٢٦-١٢-١١) — والكابتنُ لا يغيّرها.
	zf, _, err := s.ZoneFeeAt(ctx, s.db, lat, lng)
	if err != nil {
		return nil, err
	}
	feeSource, feeSnap, feeMayChange := customFeeSourceAdmin, &zf, false
	var id string
	err = s.db.QueryRow(ctx, `
		INSERT INTO orders (kind, customer_id, address_text, dropoff, custom_request,
		                    status, payment_method, subtotal, delivery_fee, total, cash_due,
		                    snap_merchant_commission_percent, snap_rep_commission_percent,
		                    snap_commission_source, snap_activation_orders, notes,
		                    custom_fee_source, custom_fee_snapshot, custom_driver_may_change_fee,
		                    money_model)
		VALUES ('custom', $1, $2, ST_SetSRID(ST_MakePoint($4, $3), 4326)::geography, $5,
		        'pending', $6, 0, 0, 0, 0, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id::text`,
		customerID, addressText, lat, lng, request, payment,
		snap.MerchantCommission, snap.RepCommissionPercent,
		snap.CommissionSource, snap.ActivationOrders, notes,
		feeSource, feeSnap, feeMayChange, int16(MoneyModelGoodsOutside)).Scan(&id)
	if err != nil {
		return nil, err
	}
	// ══════════════════════════════════════════════════════════════════
	// **وإنشاءُ الطلبِ حدثٌ يُسجَّل كالعاديّ** (`D9`، `CUST-CUSTOM-010`)
	// ══════════════════════════════════════════════════════════════════
	//
	// **العاديُّ يقيّد لحظةَ ميلادِه في `order_events`** (`service.go`:
	// `'', 'pending'`)، **والخاصُّ كان لا يقيّدها** — **فيبدأ سجلُّ حالاته
	// من أوّل انتقالٍ لا من الإنشاء**، ويُقرأ الطلبُ بلا لحظةِ نشأة.
	// **والفاعلُ صاحبُه** — هو من أنشأه.
	if _, err := s.db.Exec(ctx, `
		INSERT INTO order_events (order_id, from_status, to_status, actor_id, note)
		VALUES ($1, '', 'pending', $2, '')`, id, customerID); err != nil {
		return nil, err
	}
	o, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	// **ويصل صاحبَه كما يصله العاديّ** — `D22`.
	s.publishOrder(o)
	// ══════════════════════════════════════════════════════════════════
	// **ويُخبَر به المكتبُ كما يُخبَر بالعاديّ**
	// ══════════════════════════════════════════════════════════════════
	//
	// **كان البثُّ وحدَه** — **والبثُّ يصل الشاشاتَ المفتوحةَ فقط**، وهي
	// العلّةُ المكتوبةُ في `watchdog.go`: «فمن أغلق اللوحة ليلاً لم يصله
	// شيء». **فالطلبُ الخاصُّ كان لا يُخبَر به أحدٌ خارجَ شاشةٍ مفتوحةٍ في
	// تلك اللحظة.**
	//
	// (قُيس ٢٠٢٦-٠٩-٢٩: طلبٌ عاديٌّ ولّد ١٨ إشعاراً، **وخاصٌّ في الدقيقة
	//  نفسِها ولّد صفراً** — و`notifyCreated` لها منادٍ واحدٌ في المشروع:
	//  مسارُ العاديّ.)
	//
	// **ولا متجرَ فيه فلا إشعارَ متجر** — تتولّاه `notifyCreated` نفسُها
	// (`p.merchantOwner` غائب).
	s.notifyCreated(ctx, o)
	return o, nil
}

// CreateCustomTx كـ`CreateCustom` **في معاملةٍ مُمرَّرة** — `XG-33`.
//
// **وهو إدخالٌ واحدٌ أصلاً** (`R11` مُنفيّة)، **لكنّه يشارك معاملةَ منع
// التكرار** ليُثبَّت الطلبُ وعلامتُه معاً.
// **ويُرجع ما يقع بعد التثبيت** — البثّ. **ولا يقع داخلَها**:
// **بثٌّ خرج ثمّ ارتدّت المعاملةُ يَعِد بطلبٍ لا وجودَ له**، وهو حدُّ
// `R24`/`XG-44` نفسُه الذي يمشي عليه `CreateTx`.
func (s *Service) CreateCustomTx(ctx context.Context, q dbtx.Querier, customerID, request,
	addressText, payment, notes string, lat, lng float64) (*Order, func(), error) {
	// ══════════════════════════════════════════════════════════════════
	// **ونقطةُ التسليم تحكم هنا كما تحكم في العاديّ** (٢٠٢٦-٠٩-١٣)
	// ══════════════════════════════════════════════════════════════════
	//
	// **وكان المخصَّصُ بلا فحصِ تغطيةٍ إطلاقاً** — **صفرُ ذكرٍ لـ`ZoneAt`
	// في الملفّ كلِّه** (قِيس ٢٠٢٦-٠٩-١٣) — **فيُقبَل طلبٌ إلى أيّ
	// نقطةٍ في العالم**، **ويُطلَب سائقٌ إلى مدينةٍ لا أحدَ فيها.**
	//
	// **وقبلَ كلّ شيء** — قبل اللقطة وقبل الكتابة وقبل سقفِ المفتوح:
	// **فلا يُقيَّد ولا يُحجَز شيءٌ لطلبٍ يُردّ.**
	//
	// **وبالمُنفّذ المُمرَّر لا بالمَسبَح** — **فالفحصُ والكتابةُ في
	// معاملةٍ واحدةٍ**، ولا تتبدّل التغطيةُ بينهما في عين هذه المعاملة.
	// **ووقتُ المنطقة بعد جغرافيتها** (`ZH`) — **والمنطقةُ هي التي
	// ردّتها بوّابةُ القبول نفسُها، لا نتيجةُ استعلامٍ ثانٍ** (`ZH-34`).
	// **سلطةُ الجغرافيا الإداريّة قبل التغطية** (Batch 3a) — كالعاديّ حرفاً:
	// صحّةُ النقطة، ثمّ محافظةٌ/مدينةٌ مُطلَقةٌ (`classifyPlace`)، ثمّ التغطية.
	if !ValidPoint(lat, lng) {
		return nil, nil, ErrBadPoint
	}
	if err := s.requirePlaceLaunched(ctx, q, lat, lng); err != nil {
		return nil, nil, err
	}
	z, err := s.RequireServiceable(ctx, q, lat, lng)
	if err != nil {
		return nil, nil, err
	}
	if err := s.requireZoneOpen(ctx, q, z); err != nil {
		return nil, nil, err
	}

	// **والمحفظةُ خيارٌ** — (قرارُ المالك ٢٠٢٦-٠٨-٠٩). **وما عداهما نقد**:
	// قيمةٌ مجهولةٌ من العميل لا تصير طريقةَ دفع.
	if payment != "wallet" {
		payment = "cash"
	}
	request = strings.TrimSpace(request)
	if request == "" || strings.TrimSpace(addressText) == "" {
		return nil, nil, httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")
	}
	if len([]rune(request)) > MaxCustomRequest {
		request = string([]rune(request)[:MaxCustomRequest])
	}

	// ══════════════════════════════════════════════════════════════════
	// **ومن مُنع النقدَ في العاديّ يُمنعه في الخاصّ** — `D6`
	// ══════════════════════════════════════════════════════════════════
	//
	// **حظرُ النقد يُفحَص في `CreateTx` وحدَها** (`cashBlocked`) — **والخاصُّ
	// كان بابَه المفتوح**: من رفض الاستلامَ فقُفل عليه النقدُ يُنشئ طلباً
	// خاصّاً نقداً ويلتفّ على القفل. **والحدُّ واحدٌ لبابين** — القرارُ نفسُه
	// والرسالةُ نفسُها (`ErrCashBlocked`)، **ولا نسخةَ ثانيةً من المنطق.**
	//
	// **ويُفحَص قبل القفل والكتابة** — فلا يُقيَّد ولا يُحجَز شيءٌ لطلبٍ يُردّ.
	// **والإعدادُ يُقرأ من المعاملة** (`s.on(q)`) — كما في العاديّ.
	if payment == "cash" {
		blocked, err := s.on(q).cashBlocked(ctx, q, customerID)
		if err != nil {
			return nil, nil, err
		}
		if blocked {
			return nil, nil, ErrCashBlocked
		}
	}

	// ══════════════════════════════════════════════════════════════════
	// **وتوثيقُ واتساب يشمل الخاصَّ كما يشمل العاديّ** — `D8`
	// ══════════════════════════════════════════════════════════════════
	//
	// **الشرطُ يُفحَص في `CreateTx` وحدَها** — **والخاصُّ كان بابَه المفتوح**:
	// حين يُشغّل المالكُ التوثيقَ، من لم يوثّق رقمَه يُنشئ طلباً خاصّاً ويلتفّ
	// على الشرط. **والسياسةُ واحدةٌ لبابين** (`RequireWhatsApp`: المفتاحُ العامُّ
	// `auth.require_whatsapp` يعلو مفتاحَ الدور `customers.require_whatsapp`)،
	// والرسالةُ نفسُها (`ErrWhatsAppRequired`)، **ولا نسخةَ ثانيةً من المنطق.**
	//
	// **ولمّا كان العامُّ مطفأً كان كامناً** — `RequireWhatsApp` تردّ `false`،
	// فلا فرقَ بين البابين. **فإن شُغّل ظهر الفرقُ ما لم يُسدّ هنا** — والمفتاحُ
	// مطفأٌ في الإنتاج اليومَ، والحارسُ يمتّنه لِما بعدَ تشغيله.
	//
	// **ويُفحَص قبل القفل والكتابة** — فلا يُكتب شيءٌ لطلبٍ يُردّ.
	if u := s.on(q); u.settings != nil && u.settings.RequireWhatsApp(ctx, "customers.require_whatsapp") {
		var verified bool
		if err := q.QueryRow(ctx,
			`SELECT whatsapp_verified_at IS NOT NULL FROM users WHERE id = $1`,
			customerID).Scan(&verified); err != nil {
			return nil, nil, err
		}
		if !verified {
			return nil, nil, ErrWhatsAppRequired
		}
	}

	// **وسقفُ المفتوح يشمله** — القاعدةُ نفسُها: من بيده ثلاثةٌ لا يفتح رابعاً.
	//
	// **ولو استُثني لَصار باباً يلتفّ به على السقف** — يُنشئ خاصّةً بلا حدّ.
	// **وقفلُ قبولِ الزبون قبل العدّ** — `D4`.
	//
	// **والعدُّ ثمّ الإدراج ليس ذرّيّاً هنا كما لم يكن في العاديّ** —
	// **وقيس: السقفُ واحدٌ وطلبان خاصّان متزامنان ⇒ مفتوحان في ثلاثين
	// جولةً من ثلاثين.**
	//
	// **والقاعدةُ واحدةٌ لبابين** (`checkOpenLimit`) — **فحارسُها
	// واحدٌ كذلك**، **ولا يُترك بابٌ يلتفّ به عليها.**
	//
	// **والفضاءُ نفسُه** (`customer-admit:`) — **فبابا الطلب يتزاحمان
	// على قفلٍ واحدٍ للزبون الواحد**، **ولا يمرّ خاصٌّ وعاديٌّ معاً.**
	if _, err := q.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtext($1))`,
		"customer-admit:"+customerID); err != nil {
		return nil, nil, err
	}
	// **وقراءةُ السقف من المعاملة لا من المَسبَح** — `XG-46`/`XG-48`.
	//
	// **وكانت تُنادى بـ`s`** — **فتقرأ الإعدادَ باتّصالٍ ثانٍ وهي
	// داخلَ معاملة.** **وذاك جذرُ `XG-48` بعينه** (دورةُ ٥٠):
	// **معاملةٌ تمسك اتّصالاً ثمّ تطلب ثانياً** — **ومَسبَحٌ ضيّقٌ
	// تحت حملٍ يجمد عندها حتّى تنفد مهلةُ النداء.**
	//
	// **وقفلُ القبول قبلها يُطيل النافذة** — **فيصير ما كان
	// محتمَلاً واقعاً.**
	if err := s.on(q).checkOpenLimit(ctx, q, customerID); err != nil {
		return nil, nil, err
	}

	// **واللقطةُ مع الطلب في معاملته** — `XQ-2`.
	snap, err := s.snapshotNow(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	// **وأجرةُ منطقة التسليم تُلقَط مع الطلب في معاملته** (قرارُ المالك ٢٠٢٦-١٢-١١، `zone_fee.go`) — المنصّةُ
	// تحدّدها والكابتنُ لا يغيّرها. **وتُقرأ من المنفّذ المُمرَّر** — لا من المَسبَح داخلَ معاملة.
	zoneFee := s.zoneFeeOf(ctx, q, z)
	feeSource, feeSnap, feeMayChange := customFeeSourceAdmin, &zoneFee, false
	var id string
	err = q.QueryRow(ctx, `
		INSERT INTO orders (kind, customer_id, address_text, dropoff, custom_request,
		                    status, payment_method, subtotal, delivery_fee, total, cash_due,
		                    snap_merchant_commission_percent, snap_rep_commission_percent,
		                    snap_commission_source, snap_activation_orders, notes,
		                    custom_fee_source, custom_fee_snapshot, custom_driver_may_change_fee,
		                    money_model)
		VALUES ('custom', $1, $2, ST_SetSRID(ST_MakePoint($4, $3), 4326)::geography, $5,
		        'pending', $6, 0, 0, 0, 0, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id::text`,
		customerID, addressText, lat, lng, request, payment,
		snap.MerchantCommission, snap.RepCommissionPercent,
		snap.CommissionSource, snap.ActivationOrders, notes,
		feeSource, feeSnap, feeMayChange, int16(MoneyModelGoodsOutside)).Scan(&id)
	if err != nil {
		return nil, nil, err
	}
	// **وحدثُ الإنشاء يُقيَّد في المعاملة نفسِها** (`D9`، `CUST-CUSTOM-010`) —
	// **مع الطلبِ أو لا** (لا حدثَ ميلادٍ لطلبٍ ارتدّت معاملتُه). كالعاديّ:
	// `'', 'pending'` والفاعلُ صاحبُه.
	if _, err := q.Exec(ctx, `
		INSERT INTO order_events (order_id, from_status, to_status, actor_id, note)
		VALUES ($1, '', 'pending', $2, '')`, id, customerID); err != nil {
		return nil, nil, err
	}
	o, err := s.getByID(ctx, q, id)
	if err != nil {
		return nil, nil, err
	}
	o.ZoneFeeApplied = true
	// **والإشعارُ بعد التثبيت كالبثّ** — لا داخلَ المعاملة: **إشعارٌ خرج ثمّ
	// ارتدّت المعاملةُ يُخبر عن طلبٍ لا وجودَ له**، وهو حدُّ `R24`/`XG-44`
	// نفسُه. **وبابا الخاصِّ كلاهما يُشعران الآن** — فلا يفترقان بحسب من دخل.
	return o, func() {
		s.publishOrder(o)
		s.notifyCreated(ctx, o)
	}, nil
}

// AgreeCustom **يوثّق ما اتّفق عليه السائقُ والزبون.**
//
// (قرارُ المالك: «يجب على السائق إرسال طلبٍ بالسعر والأجرة لتوثيق ذلك لدى
//
//	الإدارة، ولكنّ السعر والأجرة لن تدخل بالحسابات».)
//
// # ولماذا يُوثَّق أصلاً إن لم يُحاسَب
//
// **حجّةٌ عند الخلاف.** من ادّعى أنّه دفع أكثر، أو أنّ الأجرة كانت أقلّ،
// **يُرجَع إلى ما وُثّق ووقتِه.** ولولاه لبقيت كلمةٌ ضدّ كلمة، **والعملياتُ
// تحكم بين اثنين لا تملك عن أيّهما شيئاً.**
//
// # ولا يُكتب في أعمدة المحاسبة
//
// **`custom_goods_amount` و`custom_fee` عمودان قائمان بذاتهما** — و`subtotal`
// و`total` يقرؤهما الدفترُ والخزينةُ وعمولةُ المندوب. **ورقمٌ يُوثَّق في عمودٍ
// يُحاسَب يصير مالاً للمنصّة بلا أن يقرّر ذلك أحد.**
//
// # ويُكتب مرّةً ويُعدَّل
//
// **الاتّفاقُ قد يتبدّل**: يجد السائقُ الصنفَ أغلى فيعود إلى الزبون. **فيُحدَّث
// ووقتُه معه** — والوقتُ هو ما يُقرأ عند الخلاف: **متى قال ماذا.**
// # ولماذا يُكتب النوعُ في الجمع
//
// (شكوى المالك ٢٠٢٦-٠٨-١٨: «عند توثيق السعر بالطلب الخاصّ يعطي: تعذّر
//
//	الاتصال، حاول بعد قليل».)
//
// **وكان الجمعُ بلا نوع** — وسيطان مجهولان، **فتسأل بوستغرس: أيُّ «+»
// هذا؟** فلا تجد واحداً بعينه ويسقط النداءُ بخمسمئة
// (operator is not unique: unknown + unknown — رُئي في سجلّ الخادم).
//
// **والإسنادُ وحدَه يُعطي النوع** — والجمعُ لا: يُحسب قبل أن يُعرف
// طرفاه.
//
// **ولا خطأَ يفهمه صاحبُ التطبيق**: تصل خمسُمئةٍ فتقول الشاشةُ «تعذّر
// الاتصال» — **فيُتّهم الإنترنتُ وتُعاد المحاولةُ عشراً**، والعطبُ في
// حرفين.
func (s *Service) AgreeCustom(ctx context.Context, orderID, driverID string,
	goods, fee int64) error {
	return s.AgreeCustomStep(ctx, orderID, driverID, "", goods, fee)
}

// أنواعُ الطلب الخاصّ (قرارُ المالك ٢٠٢٦-١٠-٠٣).
const (
	CustomModePurchase = "purchase"
	CustomModeAmanah   = "amanah"
)

// خطواتُ التوثيق — «أوّلَ شي يوثّق أجرةَ التوصيل… وبعد الشراء ثمنَ البضاعة».
const (
	AgreeStepFee   = "fee"
	AgreeStepGoods = "goods"
)

// AgreeCustomStep **توثيقُ خطوة** — `fee` الأجرةُ وحدَها، و`goods` ثمنُ البضاعة بعد الشراء،
// **والفارغُ الاثنان معاً** (النسخُ القديمة). **وكلُّ خطوةٍ نسخةُ عرضٍ يؤكّدها الزبون** —
// فالمالُ يمرّ بالمسار القائم نفسِه (`applyCustomQuoteTx`) قبل الاستلام، **ولا يُمسّ الدفتر.**
func (s *Service) AgreeCustomStep(ctx context.Context, orderID, driverID, step string,
	goods, fee int64) error {
	return s.agreeCustomStep(ctx, orderID, driverID, step, goods, fee, nil, false)
}

// AgreeCustomStepUSD **توثيقُ خطوةٍ بثمنٍ بالدولار** (قرارُ المالك ٢٠٢٦-١١-٠٩) — `usd` بالسنتات،
// **وnil ليرةٌ** كما يرسل التطبيقُ القديم. وفي خطوة الأجرة لا يُقرأ.
func (s *Service) AgreeCustomStepUSD(ctx context.Context, orderID, driverID, step string,
	goods, fee int64, usd *int64) error {
	return s.agreeCustomStep(ctx, orderID, driverID, step, goods, fee, usd, false)
}

// agreeCustomStep **والصامتُ منه** (`quiet`) للأجرة التي تفرضها المنصّة — لا سطرَ في
// الحديث ولا إشعارَ للزبون: **الأجرةُ معروفةٌ للطرفين من لحظة الطلب** (`autoAgreeFixedFee`).
func (s *Service) agreeCustomStep(ctx context.Context, orderID, driverID, step string,
	goods, fee int64, usd *int64, quiet bool) error {
	if goods < 0 || fee < 0 || (usd != nil && *usd <= 0) {
		return httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")
	}

	// **والعملُ في معاملةٍ مقفولة** — Batch 2a: **التغييرُ وضبطُ الحجز
	// والتدقيقُ فعلٌ واحدٌ يتمّ كلُّه أو لا يقع منه شيء.**
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row, err := s.lockCustomRow(ctx, tx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if row.kind != KindCustom {
		return ErrNotCustom
	}
	// **ولا يوثّق إلّا من يحمله** — هو من اتّفق.
	if row.driverID == nil {
		return ErrCustomTooEarly
	}
	if *row.driverID != driverID {
		return httpx.NewError(http.StatusForbidden, "not_your_order", "errors.not_your_order")
	}
	// **ولا يُعدَّل العرضُ بعد الاستلام** — Batch 2a: يُقفَل السعرُ لحظةَ
	// خروجِ البضاعة، **فلا السائقُ يغيّره** (ما بعدَه للأدمن تصحيحاً موثَّقاً).
	if row.pickedUpAt != nil {
		return ErrCustomLocked
	}

	// ── سلطةُ الأجرة من لقطة السياسة، لا من الإعداد العامّ الحاليّ ──────
	//
	// **admin_defined بلا إذنٍ للسائق**: تُفرض قيمةُ اللقطة ويُهمَل ما أرسله
	// السائق — **خادمٌ يُغلق البابَ لا شاشةٌ تُخفي الحقل.** **وما عداه أجرةُ
	// السائق** (سائقيَّ المصدر، أو أدمنيَّه بإذنٍ للتغيير). **والبضاعةُ للسائق
	// دائماً** — هو من اشتراها.
	var mode string
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT custom_mode, custom_goods_pending FROM orders WHERE id = $1`,
		orderID).Scan(&mode, &pending); err != nil {
		return err
	}
	goodsDone := row.hasGoods && !pending
	effGoods, effFee, effUSD := goods, fee, usd
	newPending := false
	// **والدولارُ ثمنُ مشترياتٍ وحدَها** — الأمانةُ بلا ثمن.
	if usd != nil && step != AgreeStepFee && mode != CustomModePurchase {
		return ErrGoodsUSDNotPurchase
	}
	switch step {
	case AgreeStepFee:
		// **الأجرةُ وحدَها** — والبضاعةُ كما وُثّقت إن وُثّقت (بعملتها)، وإلّا صفرٌ ينتظرها.
		effGoods, effUSD = 0, nil
		if goodsDone {
			effGoods, effUSD = row.goods, row.goodsUSD
		}
		newPending = mode == CustomModePurchase && !goodsDone
	case AgreeStepGoods:
		// **ثمنُ البضاعة بعد الأجرة وفي المشتريات وحدَها** — وأجرةٌ موثَّقةٌ تعني عموداً
		// مكتوباً لا خطوةً مرّت: `hasGoods` وحدَه يُكتب صفراً منتظراً مع الأجرة.
		if mode != CustomModePurchase || !row.hasGoods || !row.hasFee {
			return ErrAgreeStep
		}
		effFee = row.fee
	case "":
		if mode == CustomModeAmanah {
			effGoods, effUSD = 0, nil
		}
	default:
		return ErrAgreeStep
	}
	// **والكابتنُ لا يغيّر أجرةً حدّدتها المنصّة** (قرارُ المالك ٢٠٢٦-١٢-١١) — ولو حمل الطلبُ القديمُ إذناً
	// له (`custom_driver_may_change_fee`): الإذنُ أُلغي، والأجرةُ للإدارة والموظّفين وحدَهم.
	forced := row.feeSource == customFeeSourceAdmin
	if forced {
		effFee = 0
		if row.feeSnapshot != nil {
			effFee = *row.feeSnapshot
		}
	}
	// ══════════════════════════════════════════════════════════════════
	// **وأجرةٌ عدّلها المكتبُ لا يُرجعها شيء** (قرارُ المالك ٢٠٢٦-١١-٢٧)
	// ══════════════════════════════════════════════════════════════════
	//
	// كانت خطوةُ ثمن البضاعة وكلُّ إسنادٍ جديد (`autoAgreeFixedFee`) تُعيد اللقطةَ القديمة بصمت:
	// المكتبُ يكتب ٢٠٠ فترجع ١٠٠. **فالأجرةُ الموثَّقةُ نفسُها تبقى** — والسائقُ يوثّق البضاعةَ وحدَها.
	if row.feeManual && row.hasFee {
		effFee = row.fee
		forced = true
	}
	// **ورقمٌ آخرُ يرسله الكابتن يُردّ صراحةً** — «غير مسموح» لا تجاهلٌ صامت. **وصفرٌ أو الأجرةُ نفسُها
	// تمرّ**: التطبيقُ يرسلهما حين لا يعدّل الأجرة (خطوةُ البضاعة، وتعديلُ الثمن)، والطلبُ يبقى كما هو.
	if forced && !quiet && step != AgreeStepGoods && fee != 0 && fee != effFee {
		return ErrCustomFeeFixed
	}
	// ══════════════════════════════════════════════════════════════════
	// **والأجرةُ بين حدَّين والثمنُ تحت سقف** (قرارُ المالك ٢٠٢٦-١٠-٠٣ مساءً)
	// ══════════════════════════════════════════════════════════════════
	//
	// **قِيس في تجربة القبول**: أجرةٌ صفرٌ تُقبل — **فتُفتح خطوةُ الثمن «بعد أجرةٍ»
	// لم توثَّق** — وألفُ مليارٍ تُقبل. **وما يكتبه السائقُ وحدَه يُحدّ**: أجرةُ المنصّة
	// المفروضةُ قرارُ الإدارة (وصفرُها توصيلٌ مجّانيّ)، **وخطوةُ الثمن لا تمسّ الأجرة.**
	if step != AgreeStepGoods && !forced {
		if lo, hi, ok := s.customFeeBounds(ctx); ok && (effFee < lo || effFee > hi) {
			return ErrCustomFeeRange(lo, hi)
		}
	}
	if effGoods > CustomGoodsMax {
		return ErrCustomGoodsTooHigh()
	}
	if effUSD != nil && *effUSD > CustomGoodsUSDMax {
		return ErrCustomGoodsUSDTooHigh()
	}

	// **والجوهرُ في `applyCustomQuoteTx`** — كتابةُ الأعمدة، وتزايدُ النسخة
	// عند تغييرٍ حقيقيٍّ وحدَه، وسياسةُ التأكيد/الحجز، والتدقيق. **بابٌ واحدٌ
	// يشترك فيه السائقُ والأدمن** — ولا نسختان من المنطق الماليّ.
	if _, err := s.applyCustomQuoteTx(ctx, tx, row, effGoods, effFee, effUSD, quoteMutator{
		actorID: driverID, role: "driver", source: "driver_agree",
	}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET custom_goods_pending = $2 WHERE id = $1`,
		orderID, newPending); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// **وما وُثّق يُقال في الحديث** (طلبُ المالك ٢٠٢٦-١٠-٠٣: «بالدردشة لازم يظهر السعرُ كم تمّ
	// توثيقُه»).
	if !quiet {
		s.quoteLine(ctx, orderID, driverID, "driver", agreeLine(step, mode, effGoods, effFee, effUSD))
	}

	// **ويصل صاحبَ الطلب ما وُثّق باسمه** (`D22`) — بعد التثبيت لا داخلَه.
	// **ومحفظتُه إن تحرّك حجزُها.**
	if o, err := s.GetByID(ctx, orderID); err == nil {
		s.publishOrder(o)
		s.publishWalletsOf(ctx, orderID)
	}
	// ══════════════════════════════════════════════════════════════════
	// **والدورُ صار على الزبون — فيُخبَر أنّ الدورَ عليه**
	// ══════════════════════════════════════════════════════════════════
	//
	// **والبثُّ وحدَه لا يكفي**: يصل شاشةً مفتوحةً، **والطلبُ بعد التوثيق لا
	// يتقدّم خطوةً حتّى يؤكّد الزبون** — لا شراءَ ولا طريقَ ولا تسليم.
	//
	// **فمن أغلق التطبيقَ ينتظر ما لن يأتي** — ويظنّ أنّه طلب وأنّ المنصّةَ
	// تعمل. (بلاغُ المالك ٢٠٢٦-٠٩-٢٩.)
	if !quiet {
		// **«توثيق السعر وموافقة الزبون» مطفأ** (قرارُ المالك ٢٠٢٦-١١-٢٧) — يُؤكَّد ما وثّقه الكابتن
		// تلقائيّاً ويمضي الطلب، والزبونُ يُخبَر خبراً. **وإن رُدّ التأكيدُ** (رصيدٌ لا يكفي، سقفُ نقد)
		// عاد البابُ إلى يده كما كان.
		if !s.customQuoteNeedsCustomer(ctx) && s.autoConfirmCustomQuote(ctx, orderID) {
			s.notifyCustomQuotedTitle(ctx, orderID, effGoods+effFee, effUSD, t.customQuotedInfo)
			return nil
		}
		s.notifyCustomQuoted(ctx, orderID, effGoods+effFee, effUSD)
	}
	return nil
}

// customQuoteNeedsCustomer **أيؤكّد الزبونُ ما وثّقه الكابتن؟** — مفتاحُ «توثيق السعر وموافقة الزبون»،
// مشتعلٌ افتراضاً (حالُ اليوم).
func (s *Service) customQuoteNeedsCustomer(ctx context.Context) bool {
	if s.settings == nil {
		return true
	}
	return s.settings.GetBool(ctx, "delivery.custom_quote_customer_confirm")
}

// autoConfirmCustomQuote **يؤكّد العرضَ الحاليَّ بطريقة دفع الطلب** — بالمسار نفسِه (`confirmQuote`)،
// فالحجزُ وحارسا النقد يُفحصان كما بيد الزبون. ويردّ أوقع التأكيد.
func (s *Service) autoConfirmCustomQuote(ctx context.Context, orderID string) bool {
	var customerID, pay, scope string
	if err := s.db.QueryRow(ctx, `
		SELECT customer_id::text, payment_method, wallet_scope FROM orders WHERE id = $1`, orderID).
		Scan(&customerID, &pay, &scope); err != nil {
		s.logger.Error("التأكيدُ التلقائيّ: تعذّرت قراءةُ الطلب", "order", orderID, "error", err)
		return false
	}
	o, err := s.GetByID(ctx, orderID)
	if err != nil {
		return false
	}
	if pay != "wallet" {
		pay, scope = "cash", ""
	}
	if _, err := s.confirmQuote(ctx, orderID, customerID, pay, scope, nil, o.Total, o.QuoteVersion, true); err != nil {
		s.logger.Warn("التأكيدُ التلقائيّ رُدّ — يؤكّده الزبون بيده", "order", orderID, "error", err)
		return false
	}
	return true
}

// ══════════════════════════════════════════════════════════════════════
// **أجرةُ المنصّة لا تُوثَّق ولا تُؤكَّد** (قرارُ المالك ٢٠٢٦-١٠-١٢)
// ══════════════════════════════════════════════════════════════════════
//
// «وقت تكون المنصّة محدّدة السعر أصلاً ما في داعي لتوثيق سعر التوصيل… خطوة
// على الزبون والسائق». **قِيس على #1028**: أجرةٌ مفروضةٌ ١٥٠ لا يغيّرها السائق،
// **ومع ذلك يضغط «وثّق» على رقمٍ لا يملكه، ويضغط الزبونُ «موافق» على رقمٍ رآه حين طلب.**
//
// **فتُثبَّت لحظةَ الإسناد بالمسار نفسِه** (`agreeCustomStep` ثمّ `confirmQuote`) —
// لا عمودَ يُكتب من خارجه، **والحجزُ والسقفُ يُفحصان كما يُفحصان بيد الزبون.**
// **وإن رُدّ التأكيد** (محفظةٌ لا تكفي، سقفُ نقد) **عاد البابُ إلى يده**: سطرُ
// الأجرة في الحديث وإشعارٌ يطلب الموافقة، كما كان. **والمشترياتُ يبقى فيها ثمنُ
// البضاعة** — لا يعرفه أحدٌ قبل الشراء.
func (s *Service) autoAgreeFixedFee(ctx context.Context, orderID, customerID, driverID string) {
	var source, mode, pay, scope string
	if err := s.db.QueryRow(ctx, `
		SELECT custom_fee_source, custom_mode, payment_method, wallet_scope
		FROM orders WHERE id = $1`, orderID).Scan(&source, &mode, &pay, &scope); err != nil {
		s.logger.Error("أجرة المنصّة: تعذّرت قراءةُ الطلب", "order", orderID, "error", err)
		return
	}
	// **وإذنُ الكابتن القديمُ لا يُعيد البابَ إليه** (قرارُ المالك ٢٠٢٦-١٢-١١) — أجرةُ المنصّة تُثبَّت دائماً.
	if source != customFeeSourceAdmin {
		return
	}
	if err := s.agreeCustomStep(ctx, orderID, driverID, AgreeStepFee, 0, 0, nil, true); err != nil {
		s.logger.Error("أجرة المنصّة: تعذّر تثبيتُها", "order", orderID, "error", err)
		return
	}
	o, err := s.GetByID(ctx, orderID)
	if err != nil {
		return
	}
	if pay != "wallet" {
		pay, scope = "cash", ""
	}
	if _, err := s.confirmQuote(ctx, orderID, customerID, pay, scope, nil, o.Total, o.QuoteVersion, true); err != nil {
		s.logger.Warn("أجرة المنصّة: التأكيدُ التلقائيُّ رُدّ — يؤكّدها الزبون بيده", "order", orderID, "error", err)
		fee := int64(0)
		if o.CustomFee != nil {
			fee = *o.CustomFee
		}
		s.quoteLine(ctx, orderID, driverID, "driver", agreeLine(AgreeStepFee, mode, 0, fee, nil))
		s.notifyCustomQuoted(ctx, orderID, o.Total, o.CustomGoodsUSD)
	}
}

// settleCustomWallet **ينقل ما اتُّفق عليه من محفظة الزبون إلى السائق.**
//
// (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «إذا تمّ الدفع من المحفظة يُحوَّل المبلغ بشكلٍ
//
//	تلقائيٍّ إلى السائق».)
//
// # ونقلٌ لا كسب
//
// **لا عمولةَ ولا مستحقَّ متجرٍ ولا خزينة** — المنصّةُ تعبر بلا أن تأخذ.
// **وهي خدمةٌ للسائق كما قال المالك**، والدفعُ من المحفظة تيسيرٌ لا تجارة.
//
// # ولا يقع إلّا بثلاثة
//
// **دفعٌ من محفظة** — ومن اختار النقدَ يقبض السائقُ بيده كما كان.
// **ومبلغٌ موثَّق** — ولا يُخصم ما لم يُتَّفق عليه.
// **ولم يُدفع قبلُ** — والعلامةُ تمنع التكرار: **التسليمُ قد يُنادى مرّتين**
// (شبكةٌ تُعيد الطلب أو موظّفٌ يضغط ثانيةً)، **فيُخصم مرّتين ولا يظهر إلّا في
// شكوى.**
//
// # ويُسوّى الحجزُ لا الرصيدُ المتاح — Batch 2a
//
// **المالُ محجوزٌ منذ تأكيد الزبون** (`custom_reserved_amount`)، **والحجزُ
// يمنع إنفاقَه في غيره**: فرصيدٌ لا يكفي مستحيلٌ هنا — القيدُ `reserved <=
// balance` يرفض أيَّ خصمٍ ينزل بالرصيد تحت المحجوز. **فيُفكّ الحجزُ ويُخصَم
// معاً** (`SettleReservedTx`)، **ويُودَع للسائق.**
//
// **وحجزٌ صفرٌ في طلبِ محفظةٍ بلغ التسليمَ شذوذٌ** — فالاستلامُ مقفولٌ على
// تأكيدٍ يحجز. **فيُقيَّد في السجلّ ولا يُخصَم** (لا حجزَ يُسوّى)، **ولا
// يُبطَل تسليمٌ وقع.**
func (s *Service) settleCustomWallet(ctx context.Context, q wallet.Querier,
	in settlement, out *settled) error {
	if in.driverID == nil {
		return nil
	}
	var method string
	var reserved, waived int64
	var paidAt *time.Time
	if err := q.QueryRow(ctx, `
		SELECT payment_method, custom_reserved_amount, custom_paid_at, promo_delivery_waived
		FROM orders WHERE id = $1 FOR UPDATE`, in.orderID).
		Scan(&method, &reserved, &paidAt, &waived); err != nil {
		return err
	}
	// **دفعٌ من محفظة، ولم يُدفع قبلُ** — والعلامةُ (`custom_paid_at`) تمنع
	// التكرار: **التسليمُ قد يُنادى مرّتين**، فيُخصم مرّتين لولاها.
	if paidAt != nil {
		return nil
	}
	// **ونقدٌ صفرٌ لأنّ المنصّةَ أعفت الأجرةَ كلَّها** (توصيلٌ مجانيّ، ٢٠٢٦-١٠-٢٣) — يُوجَّه
	// إلى مسار النقد فيُدفع أجرُ السائق من المنصّة؛ **وبلا هذا لقاد بلا أجر.**
	if method != "wallet" {
		if waived > 0 {
			return s.settleCustomCash(ctx, q, in, out)
		}
		return nil
	}
	// **والتوصيلُ المجانيّ** (٢٠٢٦-١٠-٢٣): أمانةٌ معفاةٌ كلُّها لا حجزَ لها — والسائقُ
	// يُدفع أجرُه من المنصّة.
	if reserved <= 0 && waived <= 0 {
		s.logger.Warn("الطلب الخاصّ: تسليمٌ بمحفظةٍ بلا حجزٍ حيّ — لا خصم",
			"order", in.orderID)
		return nil
	}

	// ══════════════════════════════════════════════════════════════════
	// **البضاعةُ ردٌّ كاملٌ، والأجرةُ وحدَها تُقسَم** — قرارُ المالك ٢٠٢٦-٠٩-٢٩
	// ══════════════════════════════════════════════════════════════════
	//
	// **كان السائقُ يأخذ المحجوزَ كلَّه** — **والمنصّةُ تعبر بلا أن تأخذ**
	// (قرارُ المالك ٢٠٢٦-٠٨-٠٩). **ثمّ شهد المالكُ خزينتَه صفراً فنقضه.**
	//
	// **وثمنُ البضاعةِ يُردُّ كاملاً**: السائقُ دفعه من جيبه، **فأخذُ نسبةٍ
	// منه اقتطاعٌ من رأس ماله لا من ربحه** (نصُّ المالك: «لا تأخذ نسبة
	// المنصة من goods_amount»).
	//
	// **ويُقرآن من الصفّ لا يُحسبان هنا** — **وحسبةٌ ثانيةٌ في موضعٍ ثانٍ
	// تفترق عن أختها يومَ تتبدّل القاعدة.** و`driver_fee` ملقوطةٌ لحظةَ
	// تثبيت الاتّفاق، **فتغييرُ النسبة بعدها لا يمسّ هذا الطلب.**
	var goods, driverFee int64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(custom_goods_amount, 0), driver_fee
		FROM orders WHERE id = $1`, in.orderID).Scan(&goods, &driverFee); err != nil {
		return err
	}
	driverGets := goods + driverFee
	// **ولا يُعطى أكثرَ من المحجوز** — **لقطةٌ شاخت أو تعديلُ أدمنٍ قد يجعل
	// المجموعَ غيرَ المحجوز، وقيدٌ يتجاوزه يخلق مالاً من عدم.** **وما أعفته المنصّةُ
	// بعرض التوصيل المجانيّ يُضاف** — تدفعه هي (٢٠٢٦-١٠-٢٣).
	//
	// **و«التوصيل من المحفظة والباقي كاش»** (قرارُ المالك ٢٠٢٦-١١-٠٩): المحجوزُ الأجرةُ وحدَها،
	// **والبضاعةُ نقدٌ قبضه السائقُ من الزبون** (`cash_due`) — فيُضاف للسقف، **وإلّا قُصر
	// السائقُ على المحجوز فخسر أجرتَه.** وفي «الكلّ من المحفظة» النقدُ صفرٌ فلا يتبدّل شيء.
	if limit := reserved + waived + in.cashDue; driverGets > limit {
		s.logger.Warn("الطلب الخاصّ: نصيبُ السائق يتجاوز المحجوز — يُقصَر عليه",
			"order", in.orderID, "driver", driverGets, "reserved", reserved, "cash", in.cashDue)
		driverGets = limit
	}

	// **يُفكّ الحجزُ ويُخصَم معاً** — فعلٌ واحدٌ لا يفترق (`SettleReservedTx`).
	if reserved > 0 {
		if _, err := s.wallet.SettleReservedTx(ctx, q, in.customerID, reserved, "order_payment",
			in.orderID, "طلبٌ خاصّ — دفعٌ من المحفظة", &in.actorID); err != nil {
			return err
		}
	}
	if err := s.payCustomDriver(ctx, q, in, driverGets, goods); err != nil {
		return err
	}
	// **ويُصفَّر الحجزُ على الطلب مع علامة الدفع** — فلا يبقى محجوزٌ بعد التسوية.
	//
	// **وما دُفع يُكتب على الطلب**: `creditTreasury` تقرأ الصفَّ لا المحفظة،
	// **فلولاه لقُرئ المدفوعُ صفراً فصارت البقيّةُ سالبةً بمقدار نصيب
	// السائق** — **فتُقيَّد الخزينةُ خسارةً وهي التي كسبت.**
	if _, err := q.Exec(ctx,
		`UPDATE orders SET custom_reserved_amount = 0, custom_paid_at = now(),
		        wallet_paid = $2, updated_at = now() WHERE id = $1`,
		in.orderID, reserved); err != nil {
		return err
	}
	// **وما دفعه السائقُ للمتجر سلفةٌ يردّها المكتبُ من الدرج** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
	// لم يقبض من الزبون نقداً، **وعمولةُ المتجر التابع ونصيبُ مندوبه معها.**
	// **وفي «التوصيل من المحفظة»** قبض ثمنَ البضاعة (`cash_due`): **صندوقُه يقبض المقبوضَ
	// ناقصَ ما دفعه للمتجر، والدرجُ يردّ ما زاد** — الحسبةُ نفسُها في `settleCustomStore`.
	if err := s.settleCustomStore(ctx, q, in, out); err != nil {
		return err
	}
	// **والبقيّةُ تبلغ الخزينةَ من نفسِها** — لا قيدَ مخترَعٌ ولا نسبةٌ تُحسب
	// مرّتين: **مدفوعٌ − مستردٌّ − ما وصل الأطراف.**
	//
	// **وبه تُغلق المعادلةُ على صفرٍ بنيويّاً** (نصُّ المالك: «−17,000 +
	// 16,500 + 500 = 0») — **لا بفحصٍ يُجرى بعدها.**
	return s.creditTreasury(ctx, q, in.orderID, in.actorID)
}

// payCustomDriver **محفظةُ السائق أجرتُه وحدَها — وثمنُ البضاعة لا يدخل الدفترَ أصلاً**
// (قرارا المالك ٢٠٢٦-١٠-١٣: «المصاري أصلاً المنصّة رح تعطيها للسائق يشتري المطلوب ويرجعهن»
// · «المبلغ ١١٠٠ هو مبلغ مستردّ فقط… لهيك لازم ما يفوت بالحسابات»).
//
// **المكتبُ يدفع ثمنَ البضاعة نقداً ويستردّه نقداً** — مالٌ يخرج ويعود خارجَ المحافظ. **وقيدُ
// رجعته وحدَه** (كما كان بين 0433 و0435) **يُظهر الخزينةَ رابحةً بما لم تربح** ويُخفي الخسارةَ
// الحقيقيّة (المكافآت). فلا قيدَ له، و`creditTreasury` تطرحه من المدفوع.
func (s *Service) payCustomDriver(ctx context.Context, q wallet.Querier, in settlement, total, goods int64) error {
	if goods > total {
		goods = total
	}
	fee := total - goods
	if fee <= 0 {
		return nil
	}
	if _, err := s.wallet.ApplyTx(ctx, q, *in.driverID, fee, "driver_earning",
		in.orderID, "طلبٌ خاصّ — أجرةُ التوصيل", &in.actorID); err != nil {
		return err
	}
	// **ودينُه ينقطع من أجرته** (قرارُ المالك ٢٠٢٦-١٠-١٥) — `offsetDriverDebt`.
	return s.offsetDriverDebt(ctx, q, *in.driverID, fee, in.orderID, in.actorID)
}

// settleCustomCash **الطلبُ الخاصُّ نقداً** — قرارُ المالك ٢٠٢٦-٠٩-٢٩.
//
// # وكان فراغاً ماليّاً كاملاً
//
// **قُيس ٢٠٢٦-٠٩-٢٩**: `ConfirmQuote` لا تضبط `cash_due`، والتسويةُ تخرج
// مبكّراً لغير المحفظة — **فلا صندوقَ نقدٍ للسائق، ولا قيدَ في الدفتر، ولا
// نصيبَ للمنصّة.** **يقبض المبلغَ ولا أثرَ له في المنصّة إطلاقاً.**
//
// # وما يقع الآن
//
//	صندوقُ السائق  ← **المقبوضُ ناقصَ ما دفعه للمتجر** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
//	                 الأجرةُ وعمولةُ المتجر التابع إن وُجد
//	محفظةُ السائق  ← **بضاعتُه وأجرُه** — ما يستحقّه
//	الخزينة        ← **البقيّةُ من نفسِها** = نصيبُ المنصّة
//
// **فيبقى في ذمّته نصيبُ المنصّةِ نقداً** — وهو عينُ ما يقع في الطلب
// العاديِّ النقديّ. **ولا مسارَ ماليٌّ موازٍ.**
//
// # ولا خصمَ من الزبون
//
// **دفع نقداً بيده** — **وقيدُ `order_payment` هنا يخصم مرّتين**: مرّةً من
// جيبه ومرّةً من محفظة لا علاقةَ لها.
func (s *Service) settleCustomCash(ctx context.Context, q wallet.Querier, in settlement, out *settled) error {
	if in.driverID == nil {
		return nil
	}
	// **وعلامةُ الدفعِ تحرس التكرار** — كما في المحفظة: **التسليمُ قد
	// يُنادى مرّتين، فيُقيَّد مرّتين لولاها.**
	var paidAt *time.Time
	var goods, driverFee, waived, usdSYP int64
	if err := q.QueryRow(ctx, `
		SELECT custom_paid_at, COALESCE(custom_goods_amount, 0), driver_fee, promo_delivery_waived,
		       goods_usd_syp
		FROM orders WHERE id = $1 FOR UPDATE`, in.orderID).
		Scan(&paidAt, &goods, &driverFee, &waived, &usdSYP); err != nil {
		return err
	}
	// **والتوصيلُ المجانيّ** (٢٠٢٦-١٠-٢٣): أمانةٌ معفاةٌ كلُّها لا نقدَ فيها — والسائقُ
	// يُدفع أجرُه من المنصّة. **وثمنٌ بالدولار نقدٌ مرّ بيده** (٢٠٢٦-١١-٠٩) ولو صفُرت الأجرة.
	if paidAt != nil || (in.cashDue <= 0 && waived <= 0 && usdSYP <= 0) {
		return nil
	}

	// **وصندوقُه يقبض ما يدين به للمكتب وحدَه** (قرارُ المالك ٢٠٢٦-١٠-١٥) — المقبوضُ
	// ناقصَ ما دفعه للمتجر: **عمولةُ المتجر التابع والأجرة.** (`settleCustomStore`)
	if err := s.settleCustomStore(ctx, q, in, out); err != nil {
		return err
	}
	driverGets := goods + driverFee
	// **وما أعفته المنصّةُ يُضاف للمقبوض** — تدفعه هي لا الزبون (٢٠٢٦-١٠-٢٣).
	if driverGets > in.cashDue+waived {
		s.logger.Warn("الطلب الخاصّ نقداً: نصيبُ السائق يتجاوز المقبوض — يُقصَر عليه",
			"order", in.orderID, "driver", driverGets, "cash", in.cashDue)
		driverGets = in.cashDue + waived
	}
	if err := s.payCustomDriver(ctx, q, in, driverGets, goods); err != nil {
		return err
	}
	if _, err := q.Exec(ctx,
		`UPDATE orders SET custom_paid_at = now(), updated_at = now() WHERE id = $1`,
		in.orderID); err != nil {
		return err
	}
	// **والبقيّةُ للخزينة** — `creditTreasury` تقرأ `cash_due` عند التسليم
	// فتجد المقبوضَ، وتطرح ما وصل السائق. **فنصيبُ المنصّة أثرٌ لا قيدٌ
	// مخترَع.**
	return s.creditTreasury(ctx, q, in.orderID, in.actorID)
}

// ══════════════════════════════════════════════════════════════════════
// **نقدُ السائق في المشتريات = ما يدين به للمكتب** — قرارُ المالك ٢٠٢٦-١٠-١٥
// ══════════════════════════════════════════════════════════════════════
//
// **كان صندوقُه يقبض المجموعَ كلَّه** (البضاعةَ والأجرة) — **وثمنُ البضاعة دفعه هو
// للمتجر من سلفة المكتب**، فيُحسب عليه ما لا يحمله. **والقاعدةُ كما في الطلب العاديّ**
// (`collectAndReturnAdvance`): **ما بيد السائق = ما يدين به للمكتب وحدَه.**
//
//	ما دفعه للمتجر  S = الثمنُ (بلا متجرٍ تابع) · الثمنُ ناقصَ العمولة (معه)
//	صندوقُه        يقبض  max(المقبوض − S, 0)
//	الدرج           يردّ  max(S − المقبوض, 0)  سلفةً رجعت للمكتب (`advance_return`)
//
// مثالُ المالك: ثمنٌ ٥٠٠ ونسبةُ المتجر ١٠٪ وأجرةٌ ١٠٠ — **دفع للمتجر ٤٥٠، وقبض من
// الزبون ٦٠٠، فصندوقُه ١٥٠**: عمولةٌ ٥٠ وأجرةٌ ١٠٠. وزبونُ المحفظة لم يعطه شيئاً، **فيردّ
// المكتبُ ٤٥٠ سلفةً من الدرج.**
//
// **و`custom_store_paid` يُكتب هنا** — تقرؤه الخزينةُ (تطرحه لا الثمنَ كلَّه) وحرّاسُ
// المال. **و`platform_commission` العمولةُ** — يقرؤها المندوبُ وصفحةُ الأرباح.
//
// # وثمنٌ بالدولار (قرارُ المالك ٢٠٢٦-١١-٠٩)
//
// **الزبونُ دفع الدولارَ نقداً للسائق، والسائقُ دفع منه للمتجر** — فمعادلُه الملقوطُ (`goods_usd_syp`)
// **نقدٌ مرّ بيده كالمستحقّ النقديّ**: صندوقُه يقبض `max(المستحقّ + المعادل − S, 0)` — **الأجرةَ
// وعمولةَ المتجر التابع** ليرةً، ولا سلفةَ تُردّ (لم يدفع من مال المكتب).
func (s *Service) settleCustomStore(ctx context.Context, q wallet.Querier, in settlement, out *settled) error {
	cut, err := customStoreCutOf(ctx, q, in.orderID)
	if err != nil {
		return err
	}
	storePaid, commission := cut.storePaid, cut.commission
	// **ودينُ المتجر القديمُ المقتطَعُ من دفعته** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — دفع له الكابتنُ أقلَّ، فصندوقُه
	// يقبض الفرق.
	took, err := takeStoreDebt(ctx, q, in.orderID, cut.merchantID, cut.answer, storePaid, in.actorID)
	if err != nil {
		return err
	}
	storePaid -= took
	// **وما لم يدفعه المتجرُ من العمولة دينٌ عليه** — بعد الاقتطاع فلا يسدّ نفسَه.
	if err := bookStoreCommission(ctx, q, in.orderID, cut.merchantID, cut.full, commission, in.actorID); err != nil {
		return err
	}
	var usdSYP int64
	if err := q.QueryRow(ctx, `SELECT goods_usd_syp FROM orders WHERE id = $1`, in.orderID).Scan(&usdSYP); err != nil {
		return err
	}
	cashIn := in.cashDue + usdSYP
	if _, err := q.Exec(ctx, `
		UPDATE orders SET custom_store_paid = $2, platform_commission = $3, updated_at = now()
		 WHERE id = $1`, in.orderID, storePaid, commission); err != nil {
		return err
	}
	// **وطلبٌ انتقل بعد الشراء — النموذج ٢** (قرارُ المالك ٢٠٢٦-١٢-١١): مَن دفع للمتجر التابع صندوقُه
	// يقبض العمولة، والمُسلِّمُ الأجرة — وثمنُ البضاعة بين الاثنين برّا الحسابات (`postGoodsOutsideCash`).
	if in.driverID != nil && in.moneyModel == MoneyModelGoodsOutside && cut.answer != nil &&
		cut.answer.driverID != "" && !strings.EqualFold(cut.answer.driverID, *in.driverID) {
		if err := s.postGoodsOutsideCash(ctx, q, in.orderID, *in.driverID, in.cashDue, usdSYP, 0,
			[]goodsPayer{{driverID: cut.answer.driverID, paid: storePaid, commission: commission + took}},
			in.actorID); err != nil {
			return err
		}
	} else if in.driverID != nil {
		collect := cashIn - storePaid
		if collect < 0 {
			collect = 0
		}
		if collect > 0 {
			if err := s.cashbox.CollectTx(ctx, q, *in.driverID, collect, in.orderID, &in.actorID); err != nil {
				return err
			}
		}
		if err := recordAdvanceReturn(ctx, q, in.orderID, *in.driverID, storePaid-cashIn+collect, in.actorID); err != nil {
			return err
		}
		// **«ديون الطلبات»** (٢٠٢٦-١١-٢٠): النموذج ٢ — ما دفعه للمتجر ولم يقبضه دينٌ عالمنصّة له.
		if err := recordOrderDriverDebt(ctx, q, in.orderID, in.driverID, storePaid, cashIn, in.moneyModel); err != nil {
			return err
		}
	}
	// **ونصيبُ مندوب المتجر التابع من العمولة** — القاعدةُ نفسُها في الطلب العاديّ
	// (`settleRep`): الموقوفُ يُحجز، والمشتري نفسُه لا يأخذ، والكوبونُ يُطرح.
	if commission > 0 && cut.merchantID != "" {
		return s.settleRep(ctx, q, in.orderID, in.actorID, out)
	}
	return nil
}

// ══════════════════════════════════════════════════════════════════════
// **استرجاعُ طلبٍ خاصٍّ بعد التسليم = الأجرةُ المدفوعةُ وحدَها** — قرارُ المالك ٢٠٢٦-١١-١٠ (القرار ٦)
// ══════════════════════════════════════════════════════════════════════
//
// **كان لا يفعل شيئاً** (جردُ المال ٢٠٢٦-١١-١٠، العطب ١): فرعُ الخاصّ لا يعرف `delivered → refunded`.
//
//	محفظةُ الزبون  ← ما دفعه للتوصيل فعلاً: `delivery_fee` (الأجرةُ بعد إعفاء العرض)، مقصورةً
//	                 على ما دفعه أصلاً — **وصفرٌ لا يُقيَّد**
//	ثمنُ البضاعة   ← لا يُردّ من التطبيق — يُسوّى نقداً خارجَه بين الزبون والمتجر
//	السائق         ← أجرُه وصندوقُه كما هما — أدّى الرحلة
//	الخزينة        ← تتحمّل المردود — `creditTreasury` تطرح الـ`refund` من نصيبها
//
// **ولا يُردّ مرّتين**: قيدُ `refund` قائمٌ على الطلب يمنع الثاني (والخارطةُ تمنع
// `refunded → refunded` أصلاً) — و`FI-05.g` يعدّها للخاصّ.
func (s *Service) refundCustomDeliveredFee(ctx context.Context, q wallet.Querier, in settlement, out *settled) error {
	var fee, paid int64
	var already bool
	if err := q.QueryRow(ctx, `
		SELECT delivery_fee, wallet_paid + cash_due,
		       EXISTS(SELECT 1 FROM wallet_transactions WHERE ref = orders.id::text AND kind = 'refund')
		FROM orders WHERE id = $1 FOR UPDATE`, in.orderID).Scan(&fee, &paid, &already); err != nil {
		return err
	}
	if fee > paid {
		fee = paid
	}
	// **ودينُ عمولةٍ ما دفعها المتجرُ يسقط باسترجاع الطلب** (قرارُ المالك ٢٠٢٦-١٢-٠٢).
	if err := voidStoreCommissionDebt(ctx, q, in.orderID, in.actorID); err != nil {
		return err
	}
	if already || fee <= 0 {
		return nil
	}
	if _, err := s.wallet.ApplyTx(ctx, q, in.customerID, fee, "refund",
		in.orderID, "استرجاع أجرة طلب خاصّ مُسلَّم", &in.actorID); err != nil {
		return err
	}
	out.credit(in.customerID, fee, t.refunded2, notifications.AppCustomer)
	return s.creditTreasury(ctx, q, in.orderID, in.actorID)
}

// ══════════════════════════════════════════════════════════════════════
// **مشترياتٌ فشلت بعد الشراء = خسارةٌ على المنصّة** — قرارُ المالك ٢٠٢٦-١٠-١٦
// ══════════════════════════════════════════════════════════════════════
//
// **كانت البضاعةُ «مالَ مكتبٍ» خارجَ الدفتر** — فطلبٌ اشتراه السائقُ ثمّ فشل أو أُلغي لا
// يُقيَّد عليه شيء: **دفع السائقُ للمتجر من سلفة المكتب ولم يقبض من الزبون قرشاً، والأرباحُ
// لا تعرف.** وصار كالطلب العاديّ تماماً:
//
//	ما دفعه للمتجر  S = الثمنُ (بلا متجرٍ تابع) · الثمنُ ناقصَ العمولة (معه) — `custom_store_paid`
//	الخزينة         −S  خسارةً على الطلب (`creditTreasury` تطرحه، فيظهر في الأرباح والخسائر)
//	الدرج           S   سلفةً رجعت للمكتب (`advance_return`) — كما في العاديّ الفاشل بعد الاستلام
//
// **ولماذا `platform_profit` سالباً لا `platform_expense`**: الخسارةُ نتيجةُ الطلب نفسِه لا نفقةٌ
// قرّرها إنسان — **و`creditTreasury` تحسبها بالفرق فلا تُقيَّد مرّتين** في نداءٍ ثانٍ. **ومنها
// يقرأ «من يدفع» عند الباب خسارةَ الطلب** (`chargeDriverLoss`: سالبُ مجموع `platform_profit`) —
// فدينُ السائق بها يقع بلا حسبةٍ ثانية. **وFI-06.a تُغلق**: صافي الدفتر −S = النقدُ صفرٌ − السلفةُ S.
//
// **والأمانةُ لا ثمنَ فيها** (`customStoreCut` صفرٌ لها)، **وما لم يُوثَّق ثمنُه لا خسارةَ فيه.**
func (s *Service) settleCustomLostGoods(ctx context.Context, q wallet.Querier, in settlement) error {
	// **وثمنٌ بالدولار بمعادله** (قرارُ المالك ٢٠٢٦-١١-٠٩) — ولو فشل قبل تأكيد الزبون يُلقط سعرُ
	// الآن: **البضاعةُ اشتُريت ولا يسقط ثمنُها من الحساب.**
	if _, err := s.on(q).snapshotCustomGoodsFXTx(ctx, q, in.orderID, false); err != nil {
		return err
	}
	cut, err := customStoreCutOf(ctx, q, in.orderID)
	if err != nil {
		return err
	}
	storePaid := cut.storePaid
	// **ودينُ المتجر المقتطَعُ من دفعته سُدّ ولو ضاعت البضاعة** — دفع له الكابتنُ أقلَّ بقدره.
	took, err := takeStoreDebt(ctx, q, in.orderID, cut.merchantID, cut.answer, storePaid, in.actorID)
	if err != nil {
		return err
	}
	storePaid -= took
	if storePaid <= 0 {
		return nil
	}
	if _, err := q.Exec(ctx, `
		UPDATE orders SET custom_store_paid = $2, updated_at = now() WHERE id = $1`,
		in.orderID, storePaid); err != nil {
		return err
	}
	if in.driverID != nil {
		if err := recordAdvanceReturn(ctx, q, in.orderID, *in.driverID, storePaid, in.actorID); err != nil {
			return err
		}
	}
	return s.creditTreasury(ctx, q, in.orderID, in.actorID)
}
