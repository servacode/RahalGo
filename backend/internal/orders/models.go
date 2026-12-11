package orders

import (
	"encoding/json"
	"errors"
	"github.com/servacode/rahalgo/backend/internal/pricing"
	"net/http"
	"time"

	"github.com/servacode/rahalgo/backend/internal/httpx"
)

// drinksGroupName **اسمُ مجموعة المشروبات** — مرآةُ `catalog.DrinksGroupName` وقاعدةِ
// التطبيق والموقع (`isDrinks`): المجموعةُ بهذا الاسم مشروباتٌ بأعدادها ولو صنعها المتجرُ بيده.
const drinksGroupName = "مشروبات"

var (
	ErrMerchantClosed = httpx.NewError(http.StatusConflict, "merchant_closed", "errors.merchant_closed")
	// ErrMultiSource أصنافٌ من مصدرٍ لا وجودَ له.
	ErrMultiSource = httpx.NewError(http.StatusConflict, "multi_source_order", "errors.multi_source_order")
	// ErrTooManySources تجاوزُ سقف المصادر — **والسقفُ في الإعدادات لا الشيفرة.**
	//
	// **ويُردّ صراحةً لا يُقبل صامتاً**: من طلب من ثلاثةِ مطابخَ يُقال له،
	// **ولا يُترك طلبٌ ثلثُه هنا وثلثُه هناك بلا من يجمعه.**
	ErrTooManySources  = httpx.NewError(http.StatusConflict, "too_many_sources", "errors.too_many_sources")
	ErrItemUnavailable = httpx.NewError(http.StatusConflict, "item_unavailable", "errors.item_unavailable")
	ErrBadItems        = httpx.NewError(http.StatusBadRequest, "invalid_items", "errors.validation")
	// ══════════════════════════════════════════════════════════════════
	// **وسبعةُ أسبابٍ كانت ترجع برسالةٍ واحدة**
	// ══════════════════════════════════════════════════════════════════
	//
	// (بلاغُ المالك 2026-08-25: «ليش يعطي تحقّق من البيانات المدخلة؟»)
	//
	// **وكانت ErrBadItems تُردّ من سبعة مواضع**: سلّةٌ فارغة · عنوانٌ
	// فارغ · معرّفُ متجرٍ غيرُ صالح · طريقةُ دفعٍ مجهولة · كمّيّةٌ خارج
	// المدى · صنفٌ غيرُ موجود · خياراتٌ لا تطابق القيود.
	//
	// **ورسالةٌ واحدةٌ لسبعة أسبابٍ لا تقول شيئاً** — والزبونُ يعيد
	// الضغطَ ثمّ يخرج، **ولا يعرف أنّ عنوانَه هو الناقص.**
	//
	// **والخياراتُ وحدَها تبقى على ErrBadItems** — فهي «بياناتٌ مدخلة»
	// حقّاً.
	ErrNoItems     = httpx.NewError(http.StatusBadRequest, "no_items", "errors.no_items")
	ErrNoAddress   = httpx.NewError(http.StatusBadRequest, "no_address", "errors.no_address")
	ErrBadMerchant = httpx.NewError(http.StatusBadRequest, "bad_merchant", "errors.bad_merchant")
	ErrBadPayment  = httpx.NewError(http.StatusBadRequest, "bad_payment", "errors.bad_payment")
	ErrBadQty      = httpx.NewError(http.StatusBadRequest, "bad_qty", "errors.bad_qty")
	ErrItemGone    = httpx.NewError(http.StatusBadRequest, "item_gone", "errors.item_gone")
	ErrOutOfZone   = httpx.NewError(http.StatusBadRequest, "out_of_zone", "errors.out_of_zone")

	// ErrProvinceNotSupported · ErrCityNotSupported · ErrAreaNotSupported
	// **سلطةُ الجغرافيا الإداريّة عند الإنشاء** (Batch 3a) — محافظةٌ مُطفأةٌ،
	// أو مدينةٌ مُطفأةٌ/لم تُطلَق، أو موضعٌ لا مدينةَ تحويه أصلاً.
	//
	// **ومنطقةٌ نشطةٌ تحت مدينةٍ مُطفأةٍ لا تفتح الباب**: الحكمُ للأبِ لا للابن.
	// **وتُشتَقّ من `classifyPlace` نفسِها التي تقرؤها الإتاحة** — فلا يفترق
	// الشرحُ (القراءة) عن الإنشاء. **وكلُّ سببٍ برمزه، لا يُجمَع في خطأٍ عامّ**
	// (قرارُ المالك: أبقِ المعجمَ كما هو).
	ErrProvinceNotSupported = httpx.NewError(http.StatusBadRequest, "province_not_supported", "errors.province_not_supported")
	ErrCityNotSupported     = httpx.NewError(http.StatusBadRequest, "city_not_supported", "errors.city_not_supported")
	ErrAreaNotSupported     = httpx.NewError(http.StatusBadRequest, "area_not_supported", "errors.area_not_supported")

	// ErrCoverageUnavailable **لا إعدادَ تغطيةٍ صالحاً — لا حكمٌ جغرافيّ.**
	//
	// **وهي غيرُ `out_of_zone`**: **تلك «لا نُوصّل إلى هنا» وهذه «لا
	// نعرف إلى أين نُوصّل بعد».** **والأولى يُبدّلها الزبونُ بتبديل
	// عنوانه، والثانية لا يفعل فيها شيئاً** — فتُقال له رسالةٌ تُطلَب
	// إعادتُها لاحقاً.
	//
	// **و٥٠٣ لا ٤٠٠**: **الخدمةُ غيرُ متاحةٍ مؤقّتاً** — **ولا خطأَ في
	// طلبه.** (وهو رمزُ `launch_closed` نفسُه في الحال، **ومفترقٌ عنه
	// في الرمز** فتُقال رسالةٌ غيرُها.)
	ErrCoverageUnavailable = httpx.NewError(http.StatusServiceUnavailable,
		"coverage_unavailable", "errors.coverage_unavailable")
	ErrBelowMinOrder    = httpx.NewError(http.StatusBadRequest, "below_min_order", "errors.below_min_order")
	ErrWhatsAppRequired = httpx.NewError(http.StatusForbidden, "whatsapp_required", "errors.whatsapp_required")
	// ErrTooManyOpen بيده من الطلبات ما يكفي — **وسقفُه في الإعدادات.**
	ErrTooManyOpen  = httpx.NewError(http.StatusConflict, "too_many_open_orders", "errors.too_many_open_orders")
	ErrInvalidPromo = httpx.NewError(http.StatusBadRequest, "invalid_promo", "errors.invalid_promo")
	// ══════════════════════════════════════════════════════════════════
	// **لكلّ سببِ رفضٍ للكود رمزُه** (قرارُ المالك ٢٠٢٦-١٠-١٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **كانت كلُّها «كود الخصم غير صالح أو مستخدم سابقاً»** — فمن طلب بأقلّ من الحدّ
	// الأدنى لا يعرف أنّ طلباً أكبرَ يُصلحه، **ومن انتهى كودُه يجرّبه ثانيةً.**
	// و`invalid_promo` باقٍ للغائب والموقوف وما ينتظر الماليّة: «الكود غير موجود».
	ErrPromoMinOrder = httpx.NewError(http.StatusBadRequest,
		"promo_min_order", "errors.promo_min_order") // details.min_order
	ErrPromoUsed = httpx.NewError(http.StatusBadRequest,
		"promo_already_used", "errors.promo_already_used")
	ErrPromoFirstOrder = httpx.NewError(http.StatusBadRequest,
		"promo_first_order_only", "errors.promo_first_order_only")
	// ErrPromoNotYours **كودٌ مربوطٌ بحسابٍ آخر** (قرارُ المالك ٢٠٢٦-١١-٠٦) — مكافأةُ بلاغٍ
	// لصاحبها وحدَه (`promo_codes.bound_user_id`).
	ErrPromoNotYours = httpx.NewError(http.StatusBadRequest,
		"promo_not_yours", "errors.promo_not_yours")
	ErrPromoExhausted = httpx.NewError(http.StatusBadRequest,
		"promo_exhausted", "errors.promo_exhausted")
	ErrPromoExpired = httpx.NewError(http.StatusBadRequest,
		"promo_expired", "errors.promo_expired")
	ErrBadTransition = httpx.NewError(http.StatusConflict, "invalid_transition", "errors.invalid_transition")
	ErrNeedsDriver   = httpx.NewError(http.StatusConflict, "driver_required", "errors.driver_required")
	// **حرّاسُ الإسناد اليدويّ** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ١٠) — **أخطاءُ
	// نطاقٍ لا ردودٌ**: البابُ بابُ الإدارة وحدَه، **ويترجمها معالِجُه**
	// (`server.handleOrderAssign`) فلا تُطلب لها عربيّةٌ في تطبيقٍ لا يبلغها.
	ErrDriverOffShift     = errors.New("السائقُ خارج الدوام")
	ErrDriverExcluded     = errors.New("السائقُ ترك هذا الطلب من قبل")
	ErrOrderTaken         = errors.New("أخذ سائقٌ الطلبَ قبل لحظة")
	ErrCancelWindowPassed = httpx.NewError(http.StatusConflict, "cancel_window_passed", "errors.cancel_window_passed")
	// ErrFailReasonStage **سببٌ لا يخصّ المرحلة** — «الزبونُ غير موجود» والسائقُ
	// عند المتجر (قرارُ المالك ٢٠٢٦-١٠-٠٢).
	ErrFailReasonStage = httpx.NewError(http.StatusConflict, "fail_reason_wrong_stage", "errors.fail_reason_wrong_stage")
)

// ErrDoorNeedsOps **السائقُ لا يُنهي الطلبَ عند باب الزبون** (قرارُ المالك مساءَ
// ٢٠٢٦-١٠-٠٢): يُبلّغ، **والإدارةُ تُنهي من بابها** (`ResolveDoor`). **ولا بابٌ
// ثانٍ يُفشل الطلبَ من هناك** — ولا انتقالُ اللوحة العامّ.
var ErrDoorNeedsOps = httpx.NewError(http.StatusConflict, "door_needs_ops", "errors.door_needs_ops")

type OptionSnapshot struct {
	// معرّف الخيار — يُحفظ لتصحّ **إعادة الطلب** بخياراته كما كان.
	// كانت اللقطة تحفظ الاسم والفرق فقط، فتعذّر إعادةُ صنفٍ له خيارات إلزامية:
	// لا سبيل لاستنتاج المعرّف من الاسم، وقد يتغيّر الاسم أو يتكرّر.
	// (طلباتٌ قديمة بلا معرّف تبقى صالحةً للعرض وتُستثنى من إعادة الطلب.)
	ID         string `json:"id,omitempty"`
	Group      string `json:"group"`
	Name       string `json:"name"`
	PriceDelta int64  `json:"price_delta"`
}

type OrderItem struct {
	ID         string  `json:"id"`
	MenuItemID *string `json:"menu_item_id"`
	Name       string  `json:"name"`
	UnitPrice  int64   `json:"unit_price"`
	// MerchantPrice سعرُ الشراء لحظةَ الطلب — **لقطةٌ لا قراءةٌ لاحقة**.
	//
	// يرفع المتجرُ سعرَه غداً **فتُعاد قراءةُ طلبات الأمس بتكلفةٍ لم تقع**،
	// فيبدو هامشُنا أصغرَ أو أكبرَ ممّا كان. **وتقريرُ ربحٍ يقرأ أسعارَ اليوم
	// على طلبات الأمس تقريرٌ يكذب بلا أن يخطئ أحد.**
	//
	// **ولا يُرسل إلى الزبون** — انظر `order_breakdown.go`.
	MerchantPrice int64 `json:"-"`
	// MerchantID مصدرُ هذا البند — **لقطةٌ لا قراءةٌ لاحقة.**
	//
	// يُنقل صنفٌ إلى متجرٍ آخر أو يُحذف، **فتُعاد قراءةُ طلبات الأمس بمصدرٍ لم
	// يحضّرها.** ومن حضّره حينها هو من يُقيَّد له، ولو أُغلق متجرُه بعدها.
	//
	// **ولا يصل الزبون.**
	MerchantID string           `json:"-"`
	Qty        int              `json:"qty"`
	Note       string           `json:"note"`
	Options    []OptionSnapshot `json:"options"`
	// ImageMediaID **صورةُ الصنف لحظةَ الطلب** (قرارُ المالك ٢٠٢٦-١١-١٢) — لقطةٌ لا
	// قراءةٌ لاحقة: تبديلُ المتجر لصورة الصنف بعدها لا يغيّر ما طُلب. لا تصل أحداً.
	ImageMediaID *string `json:"-"`
	// ImageURL و ImageThumbURL **رابطا الصورة والمصغّرة** على السطر — للزبون والسائق
	// والمتجر والمكتب. **غيابُهما = طلبٌ قديمٌ أو صنفٌ بلا صورة.**
	ImageURL      *string `json:"image_url,omitempty"`
	ImageThumbURL *string `json:"image_thumb_url,omitempty"`
	// OfferCut و OfferBorneBy **خصمُ العرض على الوحدة ومن يتحمّله** — لقطةٌ
	// تُكتب مع البند ولا تصل الزبون.
	OfferCut     int64  `json:"-"`
	OfferBorneBy string `json:"-"`
	// DrinkFor **بندُ المشروب** (قرارُ المالك ٢٠٢٦-١٠-٣٠): معرّفُ بند الصنف الذي
	// طُلب معه. **وغيابُه يعني بنداً عاديّاً.** وبندُ المشروب سطرٌ كسائر البنود:
	// `name` اسمُ المشروب، `unit_price` سعرُه، `qty` عددُه، `menu_item_id` فارغ.
	DrinkFor *string `json:"drink_for,omitempty"`
	// DrinkOptionID **معرّفُ خيار المشروب** — لإعادة الطلب: يُرسل في `option_qty`
	// لصنف `drink_for`.
	DrinkOptionID *string `json:"drink_option_id,omitempty"`
	// Returned **سطرٌ رجّعه الزبونُ بعد الاستلام والمنصّةُ تتحمّله** (قرارُ المالك ٢٠٢٦-١١-٠٣) —
	// سعرُه للزبون صفر، **ويبقى للمتجر حقُّه فيه.** يُعرض «مرتجع» لا يُحسب.
	Returned bool `json:"returned,omitempty"`
	// drinks **مشروباتُ هذا الصنف** قبل الإدراج — لا تُرسل.
	drinks []OrderItem
}

type Event struct {
	FromStatus string    `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	ActorID    *string   `json:"actor_id"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

type Order struct {
	ID            string `json:"id"`
	Number        int64  `json:"number"`
	CustomerID    string `json:"customer_id"`
	CustomerPhone string `json:"customer_phone"`
	// CustomerPhoneMasked **هاتفُ الزبون مخفيّاً جزئيّاً** (`+963 9•• ••• 123`) — لمن يقرأ
	// السجلَّ ولا يملك `orders.customer_details.read` (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٣).
	// **ويُملأ في ردّ الإدارة وحدَه**، وفارغُه لا يخرج.
	CustomerPhoneMasked string `json:"customer_phone_masked,omitempty"`
	CustomerName        string `json:"customer_name"`
	// ParcelNote **وصفُ الغرض في «لدي توصيلة»** — يقرؤه السائقُ ليعرف ما يحمل.
	// وفي التوصيلة يُقرأ `CustomerName`/`CustomerPhone` اسمَ المستلِم ورقمَه.
	ParcelNote string `json:"parcel_note,omitempty"`
	// FeePayer **من يدفع أجرةَ التوصيلة** — `merchant` أو `recipient` (فارغٌ لغيرها).
	FeePayer string `json:"fee_payer,omitempty"`
	// DeliveryMode **«توصيل» أو «إحضار»** في «لدي توصيلة» (قرارُ المالك ٢٠٢٦-١٠-١٥) — `send`
	// أو `fetch`، **وفارغٌ لغيرها.** وفي الإحضار العنوانُ مكانُ الاستلام والوجهةُ المتجر.
	DeliveryMode string `json:"delivery_mode,omitempty"`
	// CollectAmount **مبلغٌ يقبضه السائقُ من المستلِم للمتجر** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
	// عرضٌ وحدَه: **لا يدخل الدفترَ ولا الصندوق.** للسائق والمتجر (توصيلتُه) والمكتب.
	CollectAmount *int64 `json:"collect_amount,omitempty"`
	// FetchAmount **ما كتبه السائقُ أنّه دفعه بمكان الاستلام في «إحضار»** (قرارُ المالك ٢٠٢٦-١٠-١٦) —
	// والتقديرُ `CollectAmount`. **وخارجَ الدفتر كالتقدير.** وnil: لم يُكتب.
	FetchAmount *int64 `json:"fetch_amount,omitempty"`
	// AmountCurrency **عملةُ المبلغين** — «SYP» أو «USD» (٢٠٢٦-١٠-٢٠). **والدولارُ بالسنتات**:
	// ١٢٥٠ تعني ١٢٫٥٠$. فارغٌ في ردٍّ قديمٍ يعني ليرة.
	AmountCurrency string `json:"amount_currency,omitempty"`
	// FetchAmountVersion **نسختُه** — تزيد مع كلّ كتابة، والموافقةُ تُرسلها فلا تُقفل قديماً.
	FetchAmountVersion int64 `json:"fetch_amount_version,omitempty"`
	// FetchAmountStatus `pending` · `approved` · `rejected` — وفارغٌ: لم يُكتب.
	FetchAmountStatus string `json:"fetch_amount_status,omitempty"`
	// DropoffKnown **أنقطةُ التسليم معروفة؟** — وفي «لدي توصيلة» بلا نقطةٍ يُكتب
	// موقعُ المتجر ويُعلَّم هذا **فلا يُوجَّه السائقُ إلى نقطةٍ كاذبة.**
	DropoffKnown bool `json:"dropoff_known"`
	// PickupNote **أين البضاعةُ إن لم تكن في المتجر** — طارئٌ بعد الاستلام
	// (٢٠٢٦-١٠-٠٢). **وكانت تصل السائقَ التالي حين التُقط موضعٌ وحدَه**، فبلا
	// موضعٍ يذهب إلى مطعمٍ سلّم بضاعتَه وقبض ثمنَها.
	PickupNote string `json:"pickup_note,omitempty"`
	// AmanahPickupLat/Lng **موقعُ الأمانة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — حدّده الزبونُ على الخريطة.
	// **في الأمانة وحدَها** — ويُقرأ من `pickup_override`.
	AmanahPickupLat *float64 `json:"amanah_pickup_lat,omitempty"`
	AmanahPickupLng *float64 `json:"amanah_pickup_lng,omitempty"`
	// HolderName/HolderPhone **صاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — كتبهما الزبونُ،
	// والسائقُ يتّصل به ويطلب موقعَه. **في الأمانة وحدَها** — للزبون والسائق والإدارة.
	HolderName  string `json:"holder_name,omitempty"`
	HolderPhone string `json:"holder_phone,omitempty"`
	// AmanahDirection **«أبعت» أم «أستقبل»** (قرارُ المالك ٢٠٢٦-١١-١٩) — `receive` (الافتراض: من الشخص
	// لعنوان الزبون) أو `send` (من عنوان الزبون للمستلم، و`Holder*` هو المستلم). في الأمانة وحدَها.
	AmanahDirection string `json:"amanah_direction,omitempty"`
	// Kind **نوعُ الطلب** — `standard` من متجر، و`custom` طلبٌ خاصٌّ بلا متجر.
	Kind string `json:"kind"`
	// CustomRequest ما طلبه الزبونُ بلفظه — في الخاصّ وحدَه.
	CustomRequest string `json:"custom_request"`
	// CustomPhotos **صورُ قائمة المشتريات أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١، هجرة ٠٥٤١) —
	// روابطُ موقَّعةٌ من ١ إلى ٣، **و`[]` لا `null` حين لا صور.** (`order_custom_photos`)
	CustomPhotos []string `json:"custom_photos"`
	// CustomGoodsAmount وCustomFee **ما وُثّق ولم يُحاسَب** — خدمةُ السائق.
	// CustomAgreedAt **متى وثّق السائقُ المبلغَ والأجرة.**
	//
	// **وهو ما يفصل «التوثيق» عن «الشراء»** في مسار المكتب — والحالُ
	// يبقى `assigned` قبله وبعده، **فلا يُعرف موضعُه من الحال وحدَه.**
	CustomAgreedAt    *time.Time `json:"custom_agreed_at"`
	CustomGoodsAmount *int64     `json:"custom_goods_amount"`
	CustomFee         *int64     `json:"custom_fee"`
	// CustomGoodsUSD **ثمنُ البضاعة بالدولار — بالسنتات** (قرارُ المالك ٢٠٢٦-١١-٠٩): ١٢٥٠ = ١٢٫٥٠$.
	// **وغيرُ nil يعني أنّ البضاعةَ بالدولار**: `CustomGoodsAmount` صفرٌ، و`Total` الأجرةُ وحدَها —
	// **فيُعرض «البضاعة 12.5$» و«التوصيل X ل.س» منفصلَين ولا يُجمعان.** والزبونُ يراه.
	CustomGoodsUSD *int64 `json:"custom_goods_usd"`
	// GoodsFXRate وGoodsUSDSYP **السعرُ الملقوطُ ومعادلُ الدولار بالليرة** — للمكتب وحدَه:
	// منه العمولةُ والسقوفُ والخسارة. وnil/صفرٌ قبل التأكيد أو بلا سعر.
	GoodsFXRate *float64 `json:"goods_fx_rate"`
	GoodsUSDSYP int64    `json:"goods_usd_syp"`
	// QuoteVersion **نسخةُ العرض** — تتزايد مع كلّ تغييرٍ حقيقيّ في البضاعة
	// أو الأجرة. **وتأكيدُ الزبون مربوطٌ بنسخةٍ بعينها** (`QuoteConfirmedVersion`):
	// **فتغييرٌ بعد التأكيد يُبطله ما لم يُطابق النسختين.** (Batch 2a)
	QuoteVersion int64 `json:"quote_version"`
	// QuoteConfirmedAt وأخواتُها **تأكيدُ الزبون للعرض** — متى، وأيَّ مبلغٍ،
	// وأيَّ نسخة. **ولا يبدأ الشراءُ قبل تأكيدٍ مطابقٍ للنسخة الحاليّة.**
	QuoteConfirmedAt      *time.Time `json:"quote_confirmed_at"`
	QuoteConfirmedTotal   *int64     `json:"quote_confirmed_total"`
	QuoteConfirmedVersion *int64     `json:"quote_confirmed_version"`
	// QuoteRejectedAt **الزبونُ رفض السعرَ الجديد** (قرارُ المالك ٢٠٢٦-١٠-١٥) — والطلبُ
	// باقٍ حيث هو، **والمكتبُ يرى العلامةَ ويقرّر.** تُمحى بتعديلٍ جديدٍ أو بتأكيد.
	QuoteRejectedAt *time.Time `json:"quote_rejected_at"`
	// CustomReservedAmount **ما حُجز من محفظة الزبون لهذا الطلب** — Batch 2b/2c:
	// يراه الزبونُ (مالُه هو) والأدمن. صفرٌ إن لا حجز.
	CustomReservedAmount int64 `json:"custom_reserved_amount"`
	// لقطةُ سياسة الأجرة على الطلب (Batch 2b/2c) — لا تتبع الإعدادَ العامّ:
	// المصدرُ، والقيمةُ الملتقَطةُ للأدمن، وهل يغيّرها السائق. يراها السائقُ والأدمن.
	CustomFeeSource string `json:"custom_fee_source"`
	// CustomMode **أمانةٌ أم مشتريات** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — `amanah` بلا حقِّ بضاعة.
	CustomMode string `json:"custom_mode"`
	// DriverFee **ما يصل السائقَ من الأجرة** — والباقي حصّةُ المنصّة (٢٠٢٦-١٠-١٣). للمكتب وحدَه.
	DriverFee int64 `json:"driver_fee"`
	// CustomGoodsPending **وُثّقت الأجرةُ وثمنُ البضاعة لم يُوثَّق بعد** — خطوةُ المشتريات الثانية.
	CustomGoodsPending       bool   `json:"custom_goods_pending"`
	CustomFeeSnapshot        *int64 `json:"custom_fee_snapshot"`
	CustomDriverMayChangeFee bool   `json:"custom_driver_may_change_fee"`
	// ZoneFeeApplied **أجرتُه أجرةُ منطقة التسليم** (٢٠٢٦-١٢-٠٦) — لحظةَ الإنشاء وحدَها، لا يُخزَّن ولا يُرسَل.
	ZoneFeeApplied bool   `json:"-"`
	MerchantID     string `json:"merchant_id"`
	MerchantName   string `json:"merchant_name"`
	// MerchantPhone **هاتفُ صاحب المتجر** — للمكتب وحدَه (`orderview.go`)، زرُّ اتّصالٍ على البطاقة.
	MerchantPhone string `json:"merchant_phone"`
	// PartnerMerchantID **المتجرُ التابعُ في طلب المشتريات** (قرارُ المالك ٢٠٢٦-١٠-١٥) — يربطه
	// المكتبُ ويأخذ عمولتَه، **وفراغٌ: يشتري السائقُ من حيث شاء.** (`partner_store.go`)
	PartnerMerchantID   string `json:"partner_merchant_id"`
	PartnerMerchantName string `json:"partner_merchant_name"`
	// PartnerCommissionPercent **نسبتُه ملقوطةً لحظةَ الربط** — للمكتب وحدَه.
	//
	// **عددٌ صحيحٌ مقرَّبٌ للعرض القديم**، والدقيقةُ في `partner_commission_percent_exact`
	// (قرارُ المالك ٢٠٢٦-١٠-١٨: نسبٌ بمنزلتين).
	PartnerCommissionPercent *int64 `json:"partner_commission_percent"`
	// PartnerCommission **النسبةُ بمنزلتين** (١٫٥) — ومنها يُحسب.
	PartnerCommission *pricing.Percent2 `json:"partner_commission_percent_exact"`
	// CustomStorePaid **ما دفعه السائقُ للمتجر عن المشتريات** — يُكتب عند التسليم، للمكتب وحدَه.
	CustomStorePaid *int64 `json:"custom_store_paid"`
	// ExtStoreMerchantName **المتجرُ الذي كان الطلبُ منه قبل أن يُقلب «من متجرٍ غير تابع»**
	// (قرارُ المالك ٢٠٢٦-١٠-٢٩، `external_store.go`) — ومتى ولماذا. للمكتب وحدَه.
	ExtStoreMerchantName string     `json:"ext_store_merchant_name"`
	ExtStoreAt           *time.Time `json:"ext_store_at"`
	ExtStoreReason       string     `json:"ext_store_reason"`
	// Origin **أصلُ الطلب** — `app` أو `whatsapp` (قرارُ المالك ٢٠٢٦-١١-٠٥): طلبٌ كتبه الموظّفُ
	// من رسالة واتساب، **ويُعرض «طلب واتساب» للسائق وفي اللوحة.**
	Origin string `json:"origin"`
	// WAAmanah **«أمانة من شخص» بالواتساب** (قرارُ المالك ٢٠٢٦-١١-١١، هجرة ٠٥٣٧) — الاستلامُ من شخص
	// (`merchant_name`/`merchant_phone` منسوخان من `pickup_name`/`pickup_phone`) والتسليمُ للمستلِم.
	// **وموقعُ الاستلام لم يصل ما دام `pickup_lat` فارغاً**، وموقعُ التسليم ما دام `dropoff_known` خطأ.
	// للسائق والمكتب — عرضٌ وحدَه (٢٠٢٦-١١-١٢: «الاستلام من» و«التسليم لـ»).
	WAAmanah bool `json:"wa_amanah,omitempty"`
	// CreatedByName **من كتبه من الموظّفين** — لطلب الواتساب وحدَه، للمكتب.
	CreatedByName string `json:"created_by_name,omitempty"`
	// PickupMerchantID **متجرٌ من متاجرنا نُسخ اسمُه وموقعُه على طلب الواتساب** — أثرٌ لا ربط:
	// لا يُسوّى له شيء ولا يرى الطلب (`whatsapp_order.go`). للمكتب وحدَه.
	PickupMerchantID string `json:"pickup_merchant_id,omitempty"`
	// حلقة المطبخ: كم دقيقة قال المتجر، ومتى أعلن الجاهزية فعلاً
	PrepMinutes *int `json:"prep_minutes"`
	// DeliveryEstimateMin تقديرُ زمن الطريق بالدقائق — **من الإعدادات لا من
	// رقمٍ في الشاشة.**
	//
	// كان مكتوباً `15` في شيفرة الزبون، **والمفتاحُ موجودٌ في اللوحة منذ
	// البداية** — فيغيّره المالكُ ولا يتغيّر شيء. **وإعدادٌ لا يفعل شيئاً أسوأُ
	// من غيابه**: غيابُه يُسأل عنه، **ووجودُه يُصدَّق.**
	DeliveryEstimateMin int        `json:"delivery_estimate_min"`
	ReadyAt             *time.Time `json:"ready_at"`
	AcceptedAt          *time.Time `json:"accepted_at"`
	// PickedUpAt متى خرجت البضاعةُ من يد المتجر — **ومنه يُعرف من وقف عند
	// بابه فعلاً**، فلا يقيّمه من لم يقف.
	PickedUpAt  *time.Time `json:"picked_up_at"`
	DeliveredAt *time.Time `json:"delivered_at"`
	// ClosedAt **متى انتهى الطلبُ إلى غير رجعة** — تسليماً أو إلغاءً أو
	// رفضاً أو تعذّراً.
	//
	// **كان يُكتب في القاعدة ولا يعود في أيّ ردّ** — والشاشاتُ تقسم به:
	// «جارية» و«سابقة» و«ملغاة». **وحقلٌ غائبٌ في JSON يُقرأ في الواجهة
	// `undefined`**، و`!undefined` صوابٌ — **فكلُّ طلبٍ جارٍ أبداً**،
	// والتبويبان الآخران فارغان دائماً.
	//
	// **ولا خطأ ولا سطرٌ في سجلّ**: شرطٌ يعمل ويُجيب بالخطأ.
	// (شهده المالك ٢٠٢٦-٠٨-١٠: «مجرّد ما يتمّ تسليم الطلب ينتقل إلى طلبات
	//  سابقة».)
	ClosedAt *time.Time `json:"closed_at"`
	// شعار المتجر وملخّص الأصناف — لبطاقة الطلب في القوائم
	MerchantLogoThumb *string `json:"merchant_logo_thumb_url"`
	ItemsCount        int     `json:"items_count"`
	ItemsPreview      string  `json:"items_preview"`
	DriverID          *string `json:"driver_id"`
	// DriverAssigned **أسُنِد سائقٌ لهذا الطلب؟** — بلا قولِ مَن هو.
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٦: بابُ شكوى المتجر.)
	//
	// **وبوّابةُ المتجر تُمحى منها هويّةُ السائق** قصداً: «المتجرُ يسلّم
	// لمن يأتي ولا شأنَ له بمن هو» — **ولا تُنقض تلك القاعدةُ لأجل زرّ.**
	//
	// **ولكنّه يعرف أنّ سائقاً جاء** — سلّمه الطلبَ بيده. **فهذه حقيقةٌ
	// عنده لا تسريبٌ إليه**، وبها يُعرض زرُّ البلاغ أو يُخفى.
	//
	// **وزرٌّ يَعِد بما يُعتذر عنه أسوأُ من زرٍّ غائب.**
	DriverAssigned bool    `json:"driver_assigned"`
	DriverPhone    *string `json:"driver_phone"`
	DriverName     *string `json:"driver_name"`
	// DriverSeenAt **آخرُ ظهورٍ للسائق** — متى وصل آخرُ موضعٍ منه.
	//
	// (قرارُ المالك ٢٠٢٦-١٠-٠٣: شارةُ السائق على مسار الطلب — اسمُه واتّصالٌ
	// و«آخرُ ظهورٍ قبل كذا».) **للمكتب وحدَه**: موضعُ السائق ضمناً، ولا يخرج
	// لغير الإدارة (`privacy_contract.go`).
	DriverSeenAt *time.Time `json:"driver_seen_at"`
	// OfferedDriverName **من عُرض عليه الطلبُ ولم يقبل بعد.**
	//
	// كانت العملياتُ ترى «جارٍ إسناد سائق» **ولا تعرف على من** — فلا تعرف من
	// يتأخّر، **ولا تستطيع أن تتّصل بمن بيده القرارُ الآن.** ورقمٌ يتأخّر بلا
	// اسمٍ يُقرأ «النظامُ بطيء»، **وباسمه يُقرأ «فلانٌ لا يردّ».**
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-٠٣: «يجب أن يُكتب اسم السائق الذي أُسندت إليه
	// ويُكتب بانتظار الموافقة — لنعرف من هو السائق الذي يتأخّر».)
	OfferedDriverName *string `json:"offered_driver_name"`
	Status            string  `json:"status"`
	AddressText       string  `json:"address_text"`
	// NearLandmark **«حي X · قرب جامع Y (١٢٠ م)»** — يحسبه مُطلِقٌ في القاعدة عند
	// الإنشاء (هجرة ٠٤٦٧). **لا يُرسَل بحقله**: السائقُ وحدَه يراه ملصقاً بالعنوان
	// (`ViewFor`) — فتعرضه نسختُه الحاليّة بلا تحديث.
	NearLandmark string `json:"-"`
	// LiveRequestedAt/LiveRequestCount **«اطلب موقع الزبون المباشر»** (٢٠٢٦-١٠-٢١، هجرة ٠٤٦٩) —
	// الزبونُ يُسأل ثانيةً حين يتبدّل الوقت، والسائقُ يرى كم بقي له.
	LiveRequestedAt  *time.Time `json:"live_requested_at"`
	LiveRequestCount int        `json:"live_request_count"`
	// EntranceLat/Lng **بابُ البناية** (٢٠٢٦-١٠-٢١، هجرة ٠٤٧٠) — حفظه سائقٌ سابقٌ لعنوان
	// الزبون، فيوصل السائقُ إليه. **للسائق والمكتب لا للزبون.**
	EntranceLat *float64 `json:"entrance_lat"`
	EntranceLng *float64 `json:"entrance_lng"`
	// DropoffSuggestLat/Lng **«موقعك الصح هون؟»** — يُقترَح على الزبون تعديلُ نقطته.
	DropoffSuggestLat *float64 `json:"dropoff_suggest_lat"`
	DropoffSuggestLng *float64 `json:"dropoff_suggest_lng"`
	Lat               float64  `json:"lat"`
	Lng               float64  `json:"lng"`
	ZoneID            *string  `json:"zone_id"`
	ZoneName          *string  `json:"zone_name"`
	PaymentMethod     string   `json:"payment_method"`
	// WalletScope **شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩، هجرة ٠٥٢٦):
	// `none` كاش · `full` الكل · `delivery` التوصيل من المحفظة والباقي كاش.
	WalletScope string `json:"wallet_scope"`
	// PayShamcash **الزبون رح يدفع الباقي (`cash_due`) بشام كاش عند الاستلام** (قرار المالك ٢٠٢٦-١١-٢٥،
	// هجرة ٠٥٦٢) — نيّة وبس: المال متل الكاش تماماً، والكابتن بيأكّد «الزبون دفع شام كاش» بالسجلّ.
	PayShamcash bool  `json:"pay_shamcash"`
	Subtotal    int64 `json:"subtotal"`
	DeliveryFee int64 `json:"delivery_fee"`
	// FreeWaived **ما أُعفي منه الزبونُ بعرض التوصيل المجانيّ** (`promo_delivery_waived`) — و`DeliveryFee`
	// بعده. **يُعرض ليُقال «توصيلٌ مجانيّ»** (قرارُ المالك ٢٠٢٦-١٠-٢٦) لا رقمٌ نازلٌ بلا سبب.
	FreeWaived int64 `json:"free_waived"`
	Discount   int64 `json:"discount"`
	// PrizeDiscount **ما دُفع من رصيد الجوائز** (هجرة ٠٥٥٧) — جزءٌ من `Discount`، ويُعرض
	// «من رصيد الجوائز».
	PrizeDiscount int64 `json:"prize_discount"`
	Total         int64 `json:"total"`
	// Tip **إكراميةُ الكابتن** (هجرة ٠٥٥٩) — خارج `Total`، محجوزةٌ أو مقيّدة. للزبون والمكتب.
	Tip int64 `json:"tip"`
	// TipDriver **حصّةُ الكابتن منها** بعد نسبة المنصّة — للكابتن والمكتب.
	TipDriver  int64 `json:"tip_driver"`
	WalletPaid int64 `json:"wallet_paid"`

	// ══════════════════════════════════════════════════════════════════
	// **شفافيّةُ المتجر — كم بِيع وكم أخذت المنصّة**
	// ══════════════════════════════════════════════════════════════════
	//
	// (بلاغُ المالك 2026-08-26: «سجلّ الطلبات ما فيه شقد المبلغ المباع
	//  فيه المنتج وشقد نسبة العمولة للمنصة — هيك لازم يكون بشفافية».)
	//
	// # ولا تُملأ إلّا لصاحب المتجر
	//
	// **و`omitempty` تُخفيها عمّن سواه** — والزبونُ لا يعنيه كم أخذت
	// المنصّة، **ورقمٌ يظهر لمن لا يخصّه بابُ سؤالٍ لا جواب له.**
	//
	// **وتُملآن في `handleMerchantOrders` بعد المسح** — انظر هناك.
	PlatformCommission int64 `json:"platform_commission,omitempty"`
	// CommissionTaken **العمولةُ كما خُزّنت فعلاً** (`orders.platform_commission`) — للطلب المسلَّم
	// وحدَه وللوحة وحدَها (قرارُ المالك ٢٠٢٦-١٠-٣٠: «أجرة X · عمولة Y» على كرت السجلّ). عرضٌ لا حساب.
	CommissionTaken *int64 `json:"commission_taken,omitempty"`
	// CommissionWaived **ما مُحي من عمولته** («ما استلمت العمولة») — للوحة وحدَها، وصفرٌ يغيب.
	CommissionWaived int64 `json:"commission_waived,omitempty"`
	// PartyFeePaidAt **متى دفع الطرفُ الآخر أجرةَ التوصيل من محفظته** («ادفع الأجرة من محفظتي»، قرارُ المالك
	// ٢٠٢٦-١١-٢٨) — للوحة وحدَها: كرتُ «مين دفع» يقول «من محفظة المستلم — مدفوعة» لا «نقداً». عرضٌ لا حساب،
	// ويُملأ في ردّ الإدارة وحدَه (`server.fillPartyFeePaid`)، وفارغُه لا يخرج.
	PartyFeePaidAt *time.Time `json:"party_fee_paid_at,omitempty"`
	// **صافي المتجر** — `subtotal - commission`. **ويُحسب في المحرّك
	// لا في التطبيق**: أربعةُ تطبيقاتٍ تحسبه أربعَ مرّاتٍ وتختلف.
	MerchantNet int64 `json:"merchant_net,omitempty"`
	// CommissionPct **عددٌ صحيحٌ مقرَّبٌ نصفيّاً** — تطبيقُ المتجر القديم يفكّه `Int`
	// فيسقط على `1.5`. **والدقيقةُ في `commission_percent_exact`** (٢٠٢٦-١٠-١٨).
	CommissionPct   int               `json:"commission_percent,omitempty"`
	CommissionExact *pricing.Percent2 `json:"commission_percent_exact,omitempty"`
	CashDue         int64             `json:"cash_due"`
	// PayMerchant **ما يدفعه السائقُ للمتاجر عند الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
	// مجموعُ `PayMerchants`. **للسائق والإدارة وحدَهما** (`privacy_contract.go`).
	PayMerchant int64 `json:"pay_merchant,omitempty"`
	// StoreCommissionEst **عمولةُ المتجر التابع على طلب المشتريات أو الواتساب** (قرارُ المالك
	// ٢٠٢٦-١٢-٠١) — تقديرٌ قبل التسليم وما قُيّد بعده؛ وفراغٌ: الثمنُ لم يُكتب. للمكتب وحدَه.
	// (`store_commission_est.go`)
	StoreCommissionEst *int64 `json:"store_commission_est,omitempty"`
	// StoreCommissionPct **نسبتُها** — للمكتب وحدَه.
	StoreCommissionPct *pricing.Percent2 `json:"store_commission_pct,omitempty"`
	// StoreCommission **جوابُ الكابتن عن العمولة عند الاستلام وما قُيّد** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — للمكتب وحدَه.
	StoreCommission *StoreCommission `json:"store_commission,omitempty"`
	// PayMerchants **لكلّ متجرٍ ما يدفعه له** — الصافي ناقصَ دَينه (تقديرٌ قبل
	// الاستلام، وما دُفع فعلاً بعده). (`pay_merchant.go`)
	PayMerchants []StorePay `json:"pay_merchants,omitempty"`
	// TakeFromStores **«خد من المتجر X»** (النموذج ٢، خطّةُ المال ٢٠٢٦-١١-١٠، B8): المكتبُ عدّل الطلبَ
	// بعد الاستلام فنقص حقُّ المتجر — **والكابتنُ يسترجع الفرقَ من المتجر لا من درج المكتب.**
	TakeFromStores []StorePay `json:"take_from_stores,omitempty"`
	PromoCode      *string    `json:"promo_code"`
	Notes          string     `json:"notes"`
	CancelReason   string     `json:"cancel_reason"`
	// SentToMerchantAt متى حُوِّل الطلب إلى المتجر — لا «متى وصله».
	//
	// **كان يُكتب ولا يُقرأ**: تكتبه نقطةُ الإبلاغ في القاعدة ولا يعود في
	// الردّ، فوسمُ «حُوِّل» في اللوحة لا يظهر أبداً — **ويُحوَّل الطلبُ مرّتين
	// فيُطبخ مرّتين.** حقلٌ يُكتب ولا يُقرأ ليس حقلاً، هو نيّة.
	SentToMerchantAt *time.Time `json:"sent_to_merchant_at"`
	// DispatchedAt متى نزل إلى طابور السائقين — **ومنه تُقاس مهلةُ ظهور
	// زرّ الإسناد اليدويّ**، فلا تعتمد الشاشةُ على `updated_at` الذي يتغيّر
	// مع كل مسّ.
	DispatchedAt *time.Time `json:"dispatched_at"`
	// ProofURL صورةُ التسليم — **وفارغةٌ إن لم تُلتقط.**
	ProofURL *string `json:"proof_url"`
	// ProofTakenAt متى التُقطت — **آليّاً لا بيد.**
	ProofTakenAt *time.Time `json:"proof_taken_at"`
	// ProofMeters بُعدُ موضع التسليم عن عنوان الزبون بالأمتار.
	//
	// **وهو ما يجعل الصورةَ بيّنة**: صورةُ بابٍ قد تكون لأيّ باب، **وصورةٌ
	// على بُعد أمتارٍ من العنوان بيّنة.** و`-1` تعني «لا موضعَ محفوظ».
	//
	// **ويُحسب ساعةَ السؤال لا يُخزَّن**: رقمٌ محسوبٌ ومخزَّن يفترق عن مصدريه
	// يوماً، **ويُحتجّ به وهو خطأ.**
	ProofMeters float64 `json:"proof_meters"`
	// ProofSkipReason لماذا تعذّرت الصورة — **وفارغٌ حين التُقطت.**
	ProofSkipReason string `json:"proof_skip_reason"`

	// ProofMocked **أكان موضعُ التسليم مزيَّفاً؟**
	//
	// (قِيس 2026-09-02: لا فحصَ للتزييف في المنصّة كلِّها — لا في
	//  التطبيق ولا في المحرّك.)
	//
	// **وتطبيقاتُ التزييف مجّانيّةٌ في المتجر**: يضع السائقُ موضعَه
	// عند بيت الزبون وهو في بيته، **فيكتب `ProofMeters` «على بعد
	// خمسةِ أمتار» من نقطةٍ اخترعها هو.**
	//
	// **فالحارسُ الذي بُني للحماية يشهد لمن يخدعه** — ما لم يُقَل
	// للمكتب أنّ الشهادةَ مزيَّفة.
	ProofMocked bool `json:"proof_mocked"`
	// BlockedReason لماذا لا يلتقط الطلبَ أحد — **وفارغٌ حين لا مشكلة.**
	//
	// **والصمتُ أسوأُ من الرفض**: الرفضُ يُقرأ ويُعالَج، والصمتُ يُنتظَر.
	BlockedReason string `json:"blocked_reason"`
	// Door **حالُ باب الزبون للمكتب** — آخرُ بلاغٍ وكم ينتظر وأمرُ المكتب
	// (`door_view.go`). **يُملأ في ردّ الإدارة وحدَه** لطلبٍ عند الباب، وغائبٌ
	// عن كلّ ما سواه.
	Door *DoorView `json:"door,omitempty"`
	// Board **ما يحتاجه المكتبُ وحدَه** (`board.go`) — سببُ العلوق ومنذ متى، والعرضُ
	// الحيُّ ومن مرّ عليهم، وسقفُ تعويض المتجر. **يُملأ في ردّ الإدارة وحدَه**،
	// فلا يصل سعرُ الشراء تطبيقَ الزبون.
	Board *BoardInfo `json:"board,omitempty"`
	// Drive **المسافةُ كما قادها كلُّ سائقٍ حمله** (قرارُ المالك ٢٠٢٦-١١-٠٥) — من كانس
	// المسافات (`order_drives`). **يُملأ في ردّ الإدارة وحدَه** (قائمةُ اللوحة والسجلّ وملفُّ
	// الطلب)، ولا يصل الزبونَ ولا المتجر.
	Drive []DriveView `json:"drive,omitempty"`
	// EndedBy الدورُ الذي أنهى الطلب: customer · merchant · ops · driver.
	//
	// **كان يُكتب ولا يُقرأ**: ترى العملياتُ «ملغي» ولا تعرف من ألغاه —
	// **وثلاثةُ أخبارٍ يُخفيها لفظٌ واحد**، وأحدُها يستوجب اتّصالاً بالمتجر
	// والآخر لا يستوجب شيئاً.
	EndedBy string `json:"ended_by"`
	// Fault من تسبّب في الفشل — **غيرُ `EndedBy`**: ذاك من ضغط وهذا من تسبّب.
	Fault string `json:"fault"`
	// FailReason رمزُ سبب التعذّر المُصنَّف
	FailReason string `json:"fail_reason"`
	// ReturnedAt متى أُعيدت البضاعةُ إلى متجرها
	ReturnedAt *time.Time `json:"returned_at"`
	// GoodsSettledTo مصيرُ بضاعة طلبٍ فشل: merchant استردّها · platform
	// تحمّلتها المنصةُ ودفعت للمتجر · فارغٌ يعني **لم يُحسم بعد**.
	GoodsSettledTo *string `json:"goods_settled_to"`
	// ReturnTo **إلى أين يُرجع السائقُ البضاعة** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — `office` أو
	// `store`، **وفارغٌ لطلبٍ لم يُعَد بضاعتُه.** (`return_trip.go`)
	ReturnTo *string `json:"return_to"`
	// GoodsHandedAt **متى ضغط السائقُ «سلّمت البضاعة»** — وفارغٌ مع `ReturnTo`: المشوارُ قائم.
	GoodsHandedAt *time.Time `json:"goods_handed_at"`
	// ToStoreETASec كم قالت الخريطةُ إنّ طريقَ السائق إلى المتجر يستغرق.
	//
	// **يُلتقط لحظةَ الإسناد ويُجمَّد** — وفارغٌ يعني «لم يُقَس»، **فيبقى
	// الخطُّ بلا علامة**: لا يُوسَم أحدٌ بتأخيرٍ لم يُقَس.
	ToStoreETASec *int `json:"to_store_eta_sec"`
	// ToDoorETASec وكم من المتجر إلى باب الزبون — يُلتقط لحظةَ الاستلام.
	ToDoorETASec *int `json:"to_door_eta_sec"`
	// LegM طولُ المشوار من المتجر إلى باب الزبون — **بالمتر، وسالبٌ لا يُعرف.**
	//
	// **ومنه يُقرأ لماذا تأخّر طلب**: ثلاثةُ كيلومتراتٍ في الرقّة ليست
	// كأربعمئة متر، **ورقمٌ واحدٌ يُغني عن فتح الخريطة لكلّ سؤال.**
	LegM float64 `json:"leg_m"`
	// DriverToPickupM كم كان بين السائق ونقطة الاستلام لحظةَ السؤال.
	//
	// **وهو جوابُ «لماذا هذا السائق؟»** — سؤالٌ يُسأل حين يتأخّر طلب، ولم
	// يكن له جوابٌ في أيّ شاشة.
	DriverToPickupM float64 `json:"driver_to_pickup_m"`
	// DriverToDropM **كم بين السائق وباب الزبون الآن** — وسالبٌ لا يُعرف (المالك ٢٠٢٦-١٠-٢٥).
	DriverToDropM float64 `json:"driver_to_drop_m"`
	// PickupPt · DriverPt **إحداثيّاتُ الاستلام وآخرُ موضعٍ حديثٍ للسائق** — داخليّةٌ لا تُرسَل
	// (`json:"-"`)؛ تقرؤها اللوحةُ لتحسب المسافاتِ **على الطريق** (المالك ٢٠٢٦-١٠-٢٥).
	PickupPt *[2]float64 `json:"-"`
	DriverPt *[2]float64 `json:"-"`
	// PickupLat · PickupLng · PickupAddress **نقطةُ الاستلام وعنوانُ المتجر المفصّل** — للمكتب وحدَه
	// (`orderview.go`): زرُّ خريطةٍ وعنوانٌ في قسم المتجر على بطاقة اللوحة (قرارُ المالك ٢٠٢٦-١١-٠٣).
	// **من النقطة نفسِها التي تُقاس منها المسافات** (`pickup_override` ثمّ المتجرُ ثمّ التابع).
	PickupLat     *float64 `json:"pickup_lat,omitempty"`
	PickupLng     *float64 `json:"pickup_lng,omitempty"`
	PickupAddress string   `json:"pickup_address,omitempty"`
	// AcceptsReturns أيستردّ كلُّ متاجر هذا الطلب بضاعتَهم؟
	//
	// **سياسةُ متجرٍ لا قاعدةُ منصة** — وعليها يظهر زرُّ «رُدّت للمتجر». وفي
	// طلبٍ من مصدرين **لا يكفي أن يستردّ أحدُهما**: الزرُّ يسترجع من الجميع،
	// ومن لا يستردّ لا يُسترجع منه.
	AcceptsReturns bool        `json:"merchant_accepts_returns"`
	Items          []OrderItem `json:"items,omitempty"`
	Events         []Event     `json:"events,omitempty"`
	Rating         *Rating     `json:"rating,omitempty"`
	CreatedAt      time.Time   `json:"created_at"`

	// ══════════════════════════════════════════════════════════════════
	// **مرحلتُه على المسار — يحسبها المحرّكُ لا الشاشة**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٢: «الأفضل يكون بشكلٍ مركزيّ، مو كلّ صفحةٍ
	//  تاخذ من مكانٍ مختلف».)
	//
	// **وأربعَ عشرةَ حالاً تُطوى في ستّ مراحل** — والطيُّ هو ما يفترق بين
	// الشاشات إن كُتب في كلٍّ منها. **والاسمُ المكتوب يبقى في المعجم**:
	// المحرّكُ لا يعرف لغةَ من يقرأ.
	//
	// **و`StageAt = -1` تعني لا مسارَ له** — انتهى قبل أن يصل.
	Stage   Stage   `json:"stage"`
	Stages  []Stage `json:"stages"`
	StageAt int     `json:"stage_at"`
	// **ومسارُ المكتب أطول** — يفرّق بين «في المطبخ» و«بلا سائق»،
	// **وهما تحت اسمٍ واحدٍ عند الزبون.**
	OpsStages  []Stage `json:"ops_stages"`
	OpsStageAt int     `json:"ops_stage_at"`
	// OpsStageTimes **متى دخل كلَّ مرحلة** — والفارغُ مرحلةٌ لم تُبلَغ.
	//
	// **والوقتُ يُكتب على الخطّ بين نقطتين** (قرارُ المالك ٢٠٢٦-٠٨-١٢):
	// عبورُ الخطّ هو الانتقال، **فالساعةُ عليه تقول متى وقع.**
	OpsStageTimes StageTimes `json:"ops_stage_times"`
	// OpsStageLate **أتجاوز الانتقالُ إلى كلّ مرحلةٍ مهلتَه** — والفارغُ
	// «لا حكم»، وهو غيرُ `false` التي تقول «قُيس فكان سليما».
	OpsStageLate []*bool `json:"ops_stage_late"`
	// CustomerLive **موقعُ الزبون المباشر إن شاركه** (قرارُ المالك ٢٠٢٦-١٠-١٦) — للسائق
	// المُسنَد والمكتب وحدَهما، **وحديثاً لا شائخاً** (`LiveFreshFor`).
	//
	// **ولا يُقرأ من استعلام الطلب** — يُلحَق في ردّ السائق والمكتب بعينهما
	// (`LiveFor`)، **فما لم يُلحَق لا يخرج** (`omitempty`): البثُّ والزبونُ والمتجرُ لا يرونه.
	CustomerLive *LivePoint `json:"customer_live,omitempty"`
	// MapPrecision **دقّةُ الخريطة: الباب المتعلَّم وجودةُ الدبّوس وأقربُ معلم** (قرارُ المالك ٢٠٢٦-١٢-٠٢، هجرة ٠٥٧٦)
	// — للسائق المُسنَد والمكتب وحدَهما، **ويُلحَق في الردّ كـ`CustomerLive`** لا من استعلام الطلب.
	MapPrecision *MapPrecision `json:"map_precision,omitempty"`
	// Stops **عددُ متاجر الطلب لحظةَ إنشائه** (هجرة ٠٥٠٢) — ١ لكلّ طلبٍ من متجرٍ واحد.
	// **داخليٌّ لا يُرسَل**: كلُّ فرعٍ للطلب من عدّة متاجر يُقرأ منه (`Stops > 1`)،
	// **والحمولاتُ لا تتبدّل بحرف** لطلب المتجر الواحد.
	Stops int `json:"-"`
	// Parts · Sections · SharedStops **الطلبُ بعدّة محطّات لكلّ طرفٍ بقدره** (`parts_payload.go`) —
	// **فارغةٌ لطلب المتجر الواحد فلا تُرسَل** (`omitempty`):
	//
	//	parts         للمكتب — كلُّ متجرٍ بقسمه وماله وأحواله
	//	sections      للزبون — «القسم ١ / ٢» بلا اسم متجرٍ ولا معرّفه (`P-1`)
	//	shared_stops  للمتجر — عددُ متاجر الطلب، بلا أسمائها
	Parts       []OpsPart         `json:"parts,omitempty"`
	Sections    []CustomerSection `json:"sections,omitempty"`
	SharedStops int               `json:"shared_stops,omitempty"`
	// GoodsInHand **بيد السائق بضاعةُ محطّة** (§5.3) — للمكتب وحدَه، وللطلب بعدّة محطّات وحدَه:
	// غرفةُ الطوارئ تعرض «كمّل بسائق تاني» و«شيل المحطّات الباقية» حين يكون صحيحاً.
	GoodsInHand *bool `json:"goods_in_hand,omitempty"`
	// partStores **متاجرُ أقسام الطلب بترتيبها** — للطلب من عدّة متاجر وحدَه، وفارغٌ لغيره.
	// **ومنه تُبثّ إشارةُ «تبدّل الطلب» لغرفة كلّ متجرٍ فيه** (`publishOrder`).
	partStores []string
}

// fixedCustomFee **أجرةُ المنصّة مفروضةٌ لا يغيّرها السائق** — فلا «توثيقَ» لها.
func (o *Order) fixedCustomFee() bool {
	// **وإذنُ الكابتن أُلغي** (قرارُ المالك ٢٠٢٦-١٢-١١) — أجرةُ المنصّة مفروضةٌ ولو حمل الطلبُ إذناً قديماً.
	return o.Kind == KindCustom && o.CustomFeeSource == customFeeSourceAdmin
}

// SetStage يملأ مرحلتَه — **يُنادى بعد كلّ قراءةٍ تُعرض لإنسان.**
// SetStageTimes **يملأ أوقاتَ المراحل من أحداث الطلب.**
//
// **ومنفصلةٌ عن `SetStage`** — تلك تُحسب من الحال وحدَه فتصلح لكلّ صفٍّ
// يُقرأ، **وهذه تحتاج أحداثاً** لا تُجلب إلّا حين تُطلب.
func (o *Order) SetStageTimes(evs []Event, lim StageLimits) {
	switch o.Kind {
	case KindCustom:
		o.OpsStageTimes = OpsCustomStageTimesFor(evs, o.CustomAgreedAt,
			OpsCustomStagesFor(o.CustomMode, o.fixedCustomFee()))
	case KindMerchantDelivery:
		o.OpsStageTimes = OpsMerchantDeliveryStageTimes(evs)
	default:
		o.OpsStageTimes = OpsStageTimes(evs)
	}
	// **ومهلةُ المطبخ لهذا الطلب لا لكلّ الطلبات** — كلُّ متجرٍ يُعلن
	// مدّةَ تحضيره، **ومهلةٌ واحدةٌ لمشويٍّ وسندويشة** تظلم أحدَهما.
	if o.PrepMinutes != nil && *o.PrepMinutes > 0 {
		lim.Prep = *o.PrepMinutes
	}
	// **ومهلتا الطريق من خريطة هذا الطلب** — كلُّ طريقٍ بطوله.
	lim.ToStore = routeLimit(o.ToStoreETASec, lim.RouteMarginPct)
	// **وبعدّة محطّاتٍ وقفةُ تسليمٍ عند كلّ متجرٍ بعد الأوّل** (D12) — `parts_stops_eta.go`.
	if lim.ToStore > 0 {
		lim.ToStore += o.stopsStageExtra(lim.Handover)
	}
	lim.ToDoor = routeLimit(o.ToDoorETASec, lim.RouteMarginPct)
	o.OpsStageLate = opsStageLate(o.OpsStages, o.OpsStageTimes, lim)
}

func (o *Order) SetStage() {
	o.Stages, o.StageAt = StagesFor(o.Kind, o.Status)
	// **ومسارُ المكتب يفترق بنوع الطلب** — (قرارُ المالك ٢٠٢٦-٠٨-١٣).
	// **ولا متجرَ في الخاصّ**، فثلاثُ مراحلَ كانت تتحدّث عمّا لا وجودَ له.
	o.OpsStages, o.OpsStageAt = OpsStagesOf(o.Kind, o.Status, o.CustomAgreedAt != nil,
		o.CustomMode, o.fixedCustomFee())
	if o.Kind == "custom" {
		o.Stage = CustomStageOf(o.Status)
	} else {
		o.Stage = StageOf(o.Status)
	}
	// ══════════════════════════════════════════════════════════════════
	// **وتبديلُ المتجر لا يُرى رجوعاً** (قرارُ المالك ٢٠٢٦-١٠-٠٣: «نخلّيها بقيد التحضير»)
	// ══════════════════════════════════════════════════════════════════
	//
	// طلبٌ عاد إلى المكتب لتبديل متجره (`merchant_blocked.go`) حالُه `accepted` — **والزبونُ
	// كان يرى «قيد التحضير» ثمّ «مقبول» واختفاءَ السائق.** فيبقى على «قيد التحضير».
	if o.Kind != "custom" && o.Status == StAccepted && IsStoreProblem(o.FailReason) {
		o.Stage = StagePreparing
		for i, st := range o.Stages {
			if st == StagePreparing {
				o.StageAt = i
			}
		}
	}
}

// IsStoreProblem **سببٌ عند باب المتجر يُعيد الطلبَ إلى المكتب لتبديله.**
func IsStoreProblem(code string) bool {
	return code == "merchant_closed" || code == "merchant_refused" || code == "order_unknown"
}

type OrderPage struct {
	Orders  []Order `json:"orders"`
	Total   int     `json:"total"`
	Page    int     `json:"page"`
	PerPage int     `json:"per_page"`
	// ══════════════════════════════════════════════════════════════════
	// **Counts — كم طلباً في كلّ حال، بغضّ النظر عن الحال المختار**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٢: «بطاقاتٌ ذكيّةٌ أعلى صفحة سجلّ الطلبات،
	//  ونُلغي القائمة المنسدلة ونترك خانة البحث» · «هي سجلُّ طلباتٍ لا
	//  علاقة له بالأمور المالية».)
	//
	// # ولماذا لا تتبع مُرشِّحَ الحال
	//
	// **البطاقاتُ تُرشِّح وتُعَدّ في آن.** ولو تبعت الأعدادُ الحالَ
	// المختار **لصارت البقيّةُ أصفاراً بعد أوّل ضغطة** — فيضغط «ملغى»
	// فيرى «مرفوض ٠» و«فشل التوصيل ٠»، **وهي ليست صفراً بل مخفيّة.**
	//
	// **وصفرٌ يكذب أسوأُ من رقمٍ غائب.**
	//
	// # وتتبع البحثَ لأنّه يحدّ الموضوع
	//
	// **من بحث عن متجرٍ يسأل عن طلباته هو** — وتوزيعُ طلبات المنصّة
	// كلِّها جوابٌ عن سؤالٍ لم يُسأل.
	//
	// **وعدداً لا مبلغاً** — بقرار المالك: **هذا سجلُّ ما وقع، والمالُ
	// دفترُه.**
	//
	// **وتغيب في شاشة العمل** (`omitempty`) — لا حالَ منتهيةً فيها.
	Counts map[string]int `json:"counts,omitempty"`
	// BoardCounts **عدّاداتُ لوحة العمل** — كلٌّ بشرط فلتره (`BoardFilterSQL`)،
	// **ولا تتبع بحثاً ولا فلتراً** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٣).
	BoardCounts map[string]int `json:"board_counts,omitempty"`
}

// CreateInput مدخلات إنشاء الطلب — الأسعار تُحسب في الخادم حصراً، لا تُقبل من العميل.
type CreateInput struct {
	CustomerPhone string      `json:"customer_phone"` // للطلب الهاتفي بالنيابة
	CustomerID    string      `json:"customer_id"`    // أو معرف مباشر
	MerchantID    string      `json:"merchant_id"`
	Items         []ItemInput `json:"items"`
	AddressText   string      `json:"address_text"`
	Lat           float64     `json:"lat"`
	Lng           float64     `json:"lng"`
	PaymentMethod string      `json:"payment_method"` // cash | wallet
	// WalletScope **full | delivery | none** — فارغٌ مع `wallet` يعني `full` (التطبيقُ القديم).
	WalletScope string `json:"wallet_scope"`
	// PayShamcash **«شام كاش عند الاستلام»** — مع `none` أو `delivery` بس، وبمفتاح `shamcash.pay_on_delivery_enabled`.
	PayShamcash bool   `json:"pay_shamcash"`
	PromoCode   string `json:"promo_code"`
	Notes       string `json:"notes"`
	// Tip **إكراميةُ الكابتن** (قرارُ المالك ٢٠٢٦-١١-٢٥) — بتنحجز من المحفظة، وبس مع `full`/`delivery`.
	// صفرٌ أو غيابُه = بلا إكرامية.
	Tip int64 `json:"tip"`
}

type ItemInput struct {
	MenuItemID string   `json:"menu_item_id"`
	Qty        int      `json:"qty"`
	Note       string   `json:"note"`
	OptionIDs  []string `json:"option_ids"`
	// OptionQty **عددُ كلِّ مشروبٍ من قائمة المتجر** (قرارُ المالك ٢٠٢٦-١٠-٣٠):
	// `{"<option_id>": 1}`.
	//
	// **حين يُرسَل الحقل** (ولو `{}`): خيارُ مجموعة المشروبات يُحسب بعدده هنا
	// **لا بعدد الصنف**، ويصير بنداً مستقلّاً في الطلب (`drink_for`). وعددُه
	// ١..٢٠ (وإلّا `quantity_invalid`)، **والصفرُ أو الغيابُ يعني «لم يُختر»** —
	// ولو كان معرّفُه في `option_ids`. **ومفتاحٌ ليس مشروباً لهذا الصنف يُردّ.**
	// والمشروبُ يُعرف من مفتاحه هنا، فلا يلزم تكرارُه في `option_ids`.
	//
	// **وحين يغيب** (العميلُ القديم): **السلوكُ القديمُ كما هو** — المشروبُ في
	// `option_ids` يُضرب بعدد الصنف، فلا يتبدّل سعرٌ على تطبيقٍ لم يُحدَّث.
	// **والخياراتُ الأخرى لا تتأثّر أبداً.**
	OptionQty map[string]int `json:"option_qty,omitempty"`
}

// maxDrinkQty **سقفُ عدد المشروب الواحد في السطر.**
const maxDrinkQty = 20

func marshalOptions(opts []OptionSnapshot) []byte {
	b, _ := json.Marshal(opts)
	return b
}
