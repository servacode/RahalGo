package com.rahalgo.shared.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * ══════════════════════════════════════════════════════════════════════
 * **حال السائق — كما يقوله المحرّك لا كما نتخيّله**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (`GET /api/v1/driver/me` — `server/driver_handlers.go`.)
 *
 * **وكلّ حقل هنا له مقابل هناك بالاسم نفسه.** والاسم في الشبكة غير الاسم
 * في Kotlin (`on_shift` هناك و`onShift` هنا)، **ومن كتبه من رأسه بنى
 * حقلا لا وجود له** — ولا خطأ في بناء ولا سطر في سجلّ، **إنّما شاشة
 * تعرض صفرا.**
 *
 * # والمبالغ أعداد صحيحة
 *
 * **لا كسور في الليرة** — والمحرّك يرسلها `int64`. **ومن قرأها عشريّة**
 * أظهر «12500.0» في شاشة لا كسر فيها.
 */
@Serializable
data class DriverMe(
    @SerialName("full_name") val fullName: String = "",

    // ── الوردية ──
    /** **مفتاح كلّ شيء**: من ليس على وردية لا يصله طلب. */
    @SerialName("on_shift") val onShift: Boolean = false,
    @SerialName("shift_started_at") val shiftStartedAt: String? = null,

    // ── المال ──
    /** النقد الذي بذمّته — **يجمعه من الزبائن ويسلّمه للمكتب.** */
    @SerialName("cash_held") val cashHeld: Long = 0,
    /** **سقفه**: من بلغه لا يصله طلب نقدي حتّى يسلّم. */
    @SerialName("cash_limit") val cashLimit: Long = 0,
    val balance: Long = 0,

    // ── اليوم ──
    @SerialName("today_delivered") val todayDelivered: Int = 0,
    @SerialName("today_failed") val todayFailed: Int = 0,
    @SerialName("today_earned") val todayEarned: Long = 0,
    @SerialName("today_compensated") val todayCompensated: Long = 0,

    // ── الطلبات ──
    @SerialName("active_orders") val activeOrders: Int = 0,
    @SerialName("max_active_orders") val maxActiveOrders: Long = 0,

    // ── ما يحكم سلوك التطبيق ──
    /** أيلزم إثبات تسليم بصورة؟ — **يقرّره المحرّك لا التطبيق.** */
    @SerialName("require_photo") val requirePhoto: Boolean = false,
    /** **كلّ كم ثانية يُرسل الموقع** — رقم من الإعدادات لا من الشيفرة. */
    @SerialName("location_ping_sec") val locationPingSec: Long = 0,
    /** **نبضتُه ما دام معه طلبٌ شغّال** (٢٠٢٦-١٠-١٩) — وصفرٌ من محرّكٍ قديمٍ يعني «كالعادة». */
    @SerialName("location_ping_active_sec") val locationPingActiveSec: Long = 0,
    /** **نبضتُه ودوامُه مسكّر** (قرارُ المالك ٢٠٢٦-١١-٢٢) — بيضل يبعت طالما مسجّل دخول. وصفر = ٦٠. */
    @SerialName("location_ping_off_sec") val locationPingOffSec: Long = 0,
    @SerialName("avg_speed_kmh") val avgSpeedKmh: Long = 0,

    // ── تقييمه ──
    /** **متوسّط نجومه** — وصفر يعني لم يُقيَّم بعد. */
    val rating: Double = 0.0,
    /** **كم قيّمه** — به يُفرَّق «لا تقييم» عن «تقييم منخفض». */
    @SerialName("rating_count") val ratingCount: Int = 0,

    /** **صورته** — ومسار نسبيّ (`/media/...`) لا عنوان كامل. */
    @SerialName("avatar_url") val avatarUrl: String? = null,
    /**
     * **أحسابُه موقوف؟** (٢٠٢٦-١٠-٠٢) — يُكمل طلبَه القائمَ وحدَه، **ويُقال له
     * ذلك** بدل أن تُردّ الأبوابُ عليه بلا سبب.
     */
    val suspended: Boolean = false,

    // ── المسافة والعدّاد (قرارُ المالك ٢٠٢٦-١١-٠٥) ──
    /**
     * **مسافةُ طلباته اليوم بالمتر** — تبدأ بصفرٍ أوّلَ يومه وتزيد مع كلّ طلب، من القيادة
     * الفعليّة كما يحسبها المحرّك. **وصفرٌ من محرّكٍ قديم.**
     */
    @SerialName("today_drive_m") val todayDriveM: Long = 0,
    @SerialName("today_drive_orders") val todayDriveOrders: Int = 0,
    /**
     * **صورةُ العدّاد ورقمُه عند فتح الدوام وسكّره** — `off` لا تُطلب · `ask` تُطلب ويُسمح
     * بالتخطّي · `require` لا يُفتح الدوامُ ولا يُسكَّر بلاها. **يقرّره المحرّك لنسختنا.**
     */
    @SerialName("odometer_mode") val odometerMode: String = "off",
    /** **سمحت العمليّاتُ بفتح الدوام بلا صورةٍ مرّةً واحدة.** */
    @SerialName("odometer_exempt") val odometerExempt: Boolean = false,
    /** **آخرُ رقمٍ سجّله** — يُعرض له تحت الحقل، وفارغٌ قبل أوّل قراءة. */
    @SerialName("odometer_last_km") val odometerLastKm: Double? = null,
    // ── شروطُ العمل (قرارُ المالك ٢٠٢٦-١١-٠٥) ──
    /** **نسخةُ الشروط المطلوبة** — وصفرٌ من محرّكٍ قديمٍ يعني «لا موافقةَ مطلوبة». */
    @SerialName("terms_version") val termsVersion: Int = 0,
    /** **أعليه أن يوافق قبل فتح الدوام؟** — فتُعرض لوحةُ الشروط بدل نداءٍ يُردّ. */
    @SerialName("terms_required") val termsRequired: Boolean = false,
    // ── قفلُ الدوام حتّى نهاية دوام المنصّة (قرارُ المالك ٢٠٢٦-١٢-٠١) ──
    /** **لا يُسكَّر الدوامُ قبل هذه الساعة** (`RFC3339`) — وغيابُه لا قفل (محرّكٌ قديم أو المنصّةُ مسكّرة). */
    @SerialName("shift_locked_until") val shiftLockedUntil: String? = null,
    /** **آخرُ طلب سكّرٍ له** (معلّقٌ أو قرارُه خلالَ ١٢ ساعة) — وغيابُه لا طلب. */
    @SerialName("shift_close_request") val shiftCloseRequest: ShiftCloseRequest? = null,
)

/** **طلبُ سكّر الدوام قبل وقته** — `status`: pending · approved · rejected · cancelled. */
@Serializable
data class ShiftCloseRequest(
    val id: String = "",
    val status: String = "",
    val reason: String = "",
    val note: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("decided_at") val decidedAt: String? = null,
) {
    val pending: Boolean get() = status == "pending"
}

/** **ردُّ `GET/POST driver/shift/close-request`.** */
@Serializable
data class ShiftCloseState(
    val locked: Boolean = false,
    val until: String? = null,
    val request: ShiftCloseRequest? = null,
)

/**
 * **شروطُ العمل كما يوقّعها السائق** (`GET /api/v1/driver/terms`، قرارُ المالك ٢٠٢٦-١١-٠٥).
 *
 * **والبندُ الجديدُ يُرسَل وحدَه** (`clause`) — فيُعرض فوق النصّ في بطاقةٍ ملوّنة.
 * **و`name`/`phone` لقوالب النصّ** (`{name}` و`{phone}`).
 */
@Serializable
data class DriverTerms(
    val version: Int = 0,
    @SerialName("accepted_version") val acceptedVersion: Int = 0,
    val required: Boolean = false,
    val text: String = "",
    val clause: String = "",
    val name: String = "",
    val phone: String = "",
)

/** **ساعةٌ (٠–٢٣ بتوقيت دمشق) وعددُ الطلبات المنشأة فيها** — «أفضل أوقات الشغل». */
@Serializable
data class BusyHour(val hour: Int = 0, val orders: Int = 0)

/** **أكثرُ الساعات طلباً في آخر `days` يوماً** — وفارغٌ إن قلّت البيانات. */
@Serializable
data class BusyHours(val days: Int = 14, val top: List<BusyHour> = emptyList())

/** **جسمُ الموافقة — صنفٌ موسوم** لا `mapOf` (يسقط المختلطُ في النسخة المضغوطة). */
@Serializable
data class TermsAccept(val version: Int)

/**
 * **نقطة مسار** — كما يقبلها `driver/location/batch`.
 *
 * **ووقتها من الجهاز لا من الخادم**: الدفعة تصل بعد أن تعود الشبكة،
 * **ولو خُتمت بوقت الوصول** لظهر السائق قافزاً من مكان إلى مكان في
 * لحظة واحدة.
 *
 * **والمحرّك يرفض ما جاوز ساعتين** أو ما كان في المستقبل بأكثر من خمس
 * دقائق (`batchMaxAge` و`futureSkew`).
 */
@Serializable
data class TrackPoint(
    val lat: Double = 0.0,
    val lng: Double = 0.0,
    /** وقت الالتقاط بصيغة `ISO-8601` — **لا وقت الإرسال.** */
    val at: String = "",
    @SerialName("speed_mps") val speedMps: Double? = null,
    @SerialName("accuracy_m") val accuracyM: Double? = null,
    /**
     * ══════════════════════════════════════════════════════════════════
     * **أقالها الجهازُ أم قالها تطبيقُ تزييف؟**
     * ══════════════════════════════════════════════════════════════════
     *
     * **(قِيس ٢٠٢٦-٠٩-٠٢: لا سطرَ في المنصّة كلِّها يفحص التزييف.)**
     *
     * **وتطبيقاتُ تزييف الموقع مجّانيّةٌ في المتجر** — يضع السائقُ
     * موضعَه عند بيت الزبون وهو في بيته، ثمّ يضغط «تمّ التسليم».
     *
     * **وإثباتُ التسليم يكتب «على بعد خمسةِ أمتار»** محسوبةً من
     * الموضع المزيَّف نفسِه — **فالحارسُ يشهد لمن يخدعه.**
     *
     * **وأندرويد يقولها بنفسه** — `isFromMockProvider`. **فمن لم
     * يُخدع بذكاءٍ بل بسؤالٍ لم يسأله.**
     */
    val mocked: Boolean? = null,
    /**
     * ══════════════════════════════════════════════════════════════════
     * **واتّجاهُ السير — درجةٌ من الشمال**
     * ══════════════════════════════════════════════════════════════════
     *
     * (المرحلة ١ من الملاحة، تصحيحُ المالك ٢٠٢٦-٠٨-٢٠: «أيّ نقاط
     *  تُجمع أثناء انقطاع الشبكة تفقد الاتجاه نهائيًا».)
     *
     * **وفارغٌ يعني «لم يقله الجهاز»** — لا شمالاً. **ومن قرأ الصفرَ
     * حين يغيب وجّه الدرّاجةَ شمالاً وهي تسير جنوبا.**
     *
     * **وله افتراضٌ فارغ**: طابورُ نقاطٍ كُتب على القرص قبل هذا الحقل
     * **يُقرأ كما هو ولا ينكسر** — والحقلُ الغائبُ يأخذ افتراضَه.
     */
    @SerialName("bearing_deg") val bearingDeg: Double? = null,
)
