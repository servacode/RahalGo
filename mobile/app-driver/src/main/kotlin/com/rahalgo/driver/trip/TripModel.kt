package com.rahalgo.driver.trip

import com.rahalgo.navigation.TripMap
import com.rahalgo.navigation.MarkerIcons
import androidx.compose.animation.AnimatedVisibility
import com.rahalgo.ui.Countdown
import androidx.compose.foundation.layout.IntrinsicSize
import com.rahalgo.design.Rahal
import com.rahalgo.ui.etaText
import com.rahalgo.ui.minutesShort
import com.rahalgo.ui.dist
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.material3.Surface
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.layout.width
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import com.rahalgo.driver.BuildConfig
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.rahalgo.driver.R
import com.rahalgo.ui.money
import com.rahalgo.ui.amountText
import com.rahalgo.ui.isUsd
import com.rahalgo.shared.model.DriverOrder
import com.rahalgo.shared.model.FailReasonItem
import com.rahalgo.ui.RahalButton
import com.rahalgo.ui.Tone
import com.rahalgo.ui.RahalTextButton
import org.maplibre.android.geometry.LatLng

/**
 * ══════════════════════════════════════════════════════════════════════
 * **نموذجُ الرحلة** — حالُها وأفعالُها وجداولُها. **ولا رسمَ فيه.**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **أُخرج من `TripScreen.kt`** (٢٠٢٦-٠٨-٢٣، فحصُ التطبيق):
 * **ألفان ومئتا سطرٍ في ملفٍّ واحدٍ يصعب تعديلُه بلا كسر.**
 */

/**
 * ══════════════════════════════════════════════════════════════════════
 * **خطوات الرحلة السبع — وستّة أحوال في المحرّك**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **والفرق مقصود**: «قبلت الطلب» و«في الطريق إلى المتجر» **حالٌ واحد في
 * المحرّك** (`assigned`) — لكنّهما لحظتان مختلفتان عند السائق: **قَبِل،
 * ثمّ مشى.**
 *
 * # وخطأٌ وقع هنا
 *
 * **كُتب الشريطُ يقرأ خطوتَه من ترتيب القائمة والزرُّ يقرأ التالية منها**
 * — فظهر الشريطُ يقول «قبلت الطلب» والزرُّ يقول «استلمت البضاعة»:
 * **قفزةُ خطوةٍ كاملة.** (قيس على الجهاز ٢٠٢٦-٠٨-١٢.)
 *
 * **فصار كلٌّ منهما يُشتقّ من حال الطلب في المحرّك وحدَه** — لا من
 * الآخر.
 */
enum class TripStep(val label: Int) {
    ACCEPTED(R.string.trip_s_accepted),
    TO_PICKUP(R.string.trip_s_to_pickup),
    AT_PICKUP(R.string.trip_s_at_pickup),
    PICKED_UP(R.string.trip_s_picked_up),
    TO_CUSTOMER(R.string.trip_s_to_customer),
    AT_CUSTOMER(R.string.trip_s_at_customer),
    DELIVERED(R.string.trip_s_delivered),
    ;

    companion object {
        /**
         * **يقرأ الخطوة من حال الطلب.**
         *
         * **و`assigned` تُقرأ «في الطريق إلى المتجر»** لا «قبلت»: **القبول
         * لحظةٌ مضت**، وما يفعله الآن هو المشي.
         */
        fun of(status: String): TripStep = when (status) {
            "assigned" -> TO_PICKUP
            "at_pickup" -> AT_PICKUP
            "picked_up" -> PICKED_UP
            "on_the_way" -> TO_CUSTOMER
            "at_dropoff" -> AT_CUSTOMER
            "delivered" -> DELIVERED
            else -> ACCEPTED
        }
    }
}

/** الفعل التالي — **باسم الحال في المحرّك ونصِّ الزرّ.** */
data class NextAction(val status: String, val label: Int)

/**
 * **ما يفعله الآن** — يُشتقّ من حال الطلب لا من موضعه في الشريط.
 *
 * **والمحرّك يرفض أيّ قفزة** (`orders/statuses.go`) — فلو تأخّرت الشاشة
 * عن حاله الحقيقيّ ردّ خطأً ولم يقع شيء.
 */
fun nextAction(status: String, custom: Boolean = false, fetch: Boolean = false): NextAction? =
    // **«إحضار»: الوصولُ الأوّل لمكان الاستلام والثاني للمتجر** (ملاحظةُ المالك ٢٠٢٦-١٠-١٦).
    when {
        fetch && status == "assigned" -> NextAction("at_pickup", R.string.step_at_pickup_place)
        fetch && status == "on_the_way" -> NextAction("at_dropoff", R.string.step_at_pickup)
        else -> nextActionPlain(status, custom)
    }

private fun nextActionPlain(status: String, custom: Boolean): NextAction? = when (status) {
    // ══════════════════════════════════════════════════════════════════
    // **ولا «وصلتُ إلى المتجر» في الطلب الخاصّ**
    // ══════════════════════════════════════════════════════════════════
    //
    // (تصحيحُ المالك ٢٠٢٦-٠٨-٠٩: «ما في شيء اسمه وصلتُ للمتجر» —
    //  وقرارُه ٢٠٢٦-٠٨-١٣: «نغلق الطلبَ الخاصَّ أوّلاً».)
    //
    // **لا متجرَ يقف عنده** — والمرحلةُ بعد الإسناد محادثةٌ واتّفاقٌ ثمّ
    // شراء. **وخارطةُ المحرّك تقولها صراحة**: الخاصُّ يمضي من «أُسند»
    // إلى «اشتريتُ» رأساً (`orders/statuses.go: customTransitions`).
    //
    // **وكان الزرُّ يرسل `at_pickup`** — وهو انتقالٌ لا تعرفه خارطةُ
    // الخاصّ. **فيضغطه السائقُ فيُردّ ولا يفهم لماذا**: الشاشةُ تعرض
    // خطوةً لا وجودَ لها في المحرّك.
    "assigned" ->
        if (custom) {
            NextAction("picked_up", R.string.step_bought)
        } else {
            NextAction("at_pickup", R.string.step_at_pickup)
        }
    "at_pickup" -> NextAction("picked_up", R.string.step_picked_up)
    "picked_up" -> NextAction("on_the_way", R.string.step_on_the_way)
    "on_the_way" -> NextAction("at_dropoff", R.string.step_at_dropoff)
    "at_dropoff" -> NextAction("delivered", R.string.step_delivered)
    else -> null
}

/** ما تعرضه الرحلة — **ولا تملكه هي.** */
/** **ملخّصُ آخر تسليم** — رقمُ الطلب وما كسبه السائقُ من أجرته. */
data class DeliveredSummary(val number: Long, val fee: Long)

data class TripState(
    val order: DriverOrder? = null,
    /** **آخرُ ما سلّمه** — يُعرض والشاشةُ فارغة (المالك ٢٠٢٦-١١-١٠). */
    val justDelivered: DeliveredSummary? = null,
    /** ما بقي من الطريق بالمتر — **وسالبٌ يعني لا يُعرف.** */
    val remainingM: Double = -1.0,
    // ══════════════════════════════════════════════════════════════════
    // **والمسارُ الحقيقيُّ يسبق المستقيم**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢.)
    //
    // **وفارغٌ يعني أنّ محرّك المسارات لم يردّ** — فيُرسم الخطُّ المستقيمُ
    // وتُقرأ المسافةُ الهوائيّة، **ولا تبقى الخريطةُ بلا خطّ.**
    /** نقاطُ خطّ الشوارع — **وفارغةٌ تعني المستقيم.** */
    val routeLine: List<LatLng> = emptyList(),
    /** طولُ الطريق بالشوارع — **وسالبٌ يعني لا يُعرف.** */
    val routeM: Double = -1.0,
    /** مدّتُه بالثواني كما يحسبها المحرّك بسرعات الشوارع. */
    val routeSec: Double = -1.0,
    // ══════════════════════════════════════════════════════════════════
    // **ومسارُ الملاحة — المرحلة ٣أ**
    // ══════════════════════════════════════════════════════════════════
    //
    // **وحدةٌ واحدةٌ لا حقولٌ متفرّقة**: هندسةٌ وتراكميّةٌ ومناوراتٌ
    // معاً، **فلا لحظةَ تكون فيها جديدةٌ مع قديمة.**
    //
    // **وفارغٌ يعني «لا إرشاد»** — والخريطةُ ترسم `routeLine` كما
    // كانت. (انظر `NavRouteMapper`.)
    val navRoute: com.rahalgo.navigation.NavRoute? = null,
    /** سرعة السائق الوسطى من المحرّك — **وصفر يعني لا تُحسب مدّة.** */
    val avgSpeedKmh: Long = 0,
    /** **هل هو على بُعد خطوات من وجهته؟** — يُقترح ولا يُنفَّذ. */
    val nearDestination: Boolean = false,
    /** **أيُعرف موضعُه أصلاً؟** — وإلّا لا يُخفى عنه زرُّ الوصول. */
    val locationKnown: Boolean = true,
    /** أتلزم صورة تسليم؟ — **يقرّره المحرّك** (`drivers.require_delivery_photo`). */
    val requirePhoto: Boolean = false,
    /** أنافذة الاتّفاق مفتوحة؟ — **للطلب الخاصّ وحدَه.** */
    val agreeOpen: Boolean = false,
    /** **«تعديل السعر» بطلب السائق** (المالك ٢٠٢٦-١٠-٢٢) — النافذةُ بخانتيها لا خطوةُ التوثيق. */
    val agreeEdit: Boolean = false,
    /** **خطأُ التوثيق داخلَ نافذته** — «أجرة التوصيل لازم تكون بين…». */
    val agreeError: String = "",
    /** **نافذة «عدّل سعر البضاعة» بعد الاستلام** (قرار المالك ٢٠٢٦-١١-٠٦) — وخطؤها جوّاها. */
    val priceEditOpen: Boolean = false,
    val priceEditError: String = "",
    /** **«طلب تعديل» بالطلب العادي** (قرار المالك ٢٠٢٦-١١-١٠) — النافذة وخطؤها، وآخر طلب بعته. */
    val editRequestOpen: Boolean = false,
    val editRequestError: String = "",
    val editRequest: com.rahalgo.shared.model.DriverEditRequest? = null,
    /** **«اطلب تعديل الأجرة» لطلب الواتساب** (قرار المالك ٢٠٢٦-١١-١٨). */
    val feeRequestOpen: Boolean = false,
    val feeRequestError: String = "",
    val feeRequest: com.rahalgo.shared.model.DriverFeeRequest? = null,
    /** محطّاته كلّها — **وواحدةٌ منها هي المعروضة.** */
    val stops: List<Stop> = emptyList(),
    /** **أنافذة الطارئ مفتوحة؟** — تُفتح حين لا سببَ يُختار. */
    val emergencyOpen: Boolean = false,
    /** **أيُرسَل البلاغُ الآن؟** — فلا يُغلَق البابُ ولا يُضغط مرّتين. */
    val emergencyBusy: Boolean = false,
    /** **سقط البلاغ؟** — نصُّ الخطأ؛ وفارغُه لا خطأ (`DRV-DEF-001`). */
    val emergencyError: String = "",
    /** عرضٌ نزل وهو في رحلة — **وفارغ يعني لا عرض.** */
    val onRouteOffer: DriverOrder? = null,
    val failReasons: List<FailReasonItem>? = null,
    val problemError: String = "",
    val reasonsAtMs: Long = 0L,
    val problemStatus: String = "",
    val notice: String = "",
    /**
     * **ينتظر قرارَ الإدارة عند المتجر** (قرارُ المالك ٢٠٢٦-١٠-٠٣: «السائقُ ينتظر والمكتبُ يقرّر»)
     * — بلّغ عن المتجر ولم يصل أمر، **فلا «استلمت الطلب» يتخطّى المكتب.**
     */
    val awaitingOffice: Boolean = false,
    val step: TripStep = TripStep.ACCEPTED,
    val driver: LatLng? = null,
    val pickup: LatLng? = null,
    val dropoff: LatLng? = null,
    // ══════════════════════════════════════════════════════════════════
    // **موقعُ الزبون المباشر** (قرارُ المالك ٢٠٢٦-١٠-١٦) — انظر `DoorTarget.kt`
    // ══════════════════════════════════════════════════════════════════
    /** **الزبونُ الآن** — علامةٌ غيرُ الدبّوس، وفارغةٌ إن لم يشارك أو شاخ موقعُه. */
    val customerLive: LatLng? = null,
    /** **عمرُ نقطته بالثواني** — وسالبٌ: لا نقطة. */
    val liveAgeSec: Long = -1L,
    /** **آخرُ موقعٍ معروفٍ أقدمُ من دقيقتين** (٢٠٢٦-١٢-٠١) — يبقى على الخريطة ويُقال «قبل كذا» بالرماديّ. */
    val liveOld: Boolean = false,
    /** **دقّتُها بالمتر** (٢٠٢٦-١٠-١٦) — نصفُ قطر الدائرة حول علامته، وفارغةٌ: لا تُعرف. */
    val liveAccuracyM: Double? = null,
    /** **أدقيقةٌ هي؟** — والتقريبيّةُ يُقال عنها «موقع تقريبي» ولا يتحوّل إليها الطريق. */
    val livePrecise: Boolean = false,
    /** **الطريقُ تحوّل إليه** — بعيدٌ عن الدبّوس فوق حدّ اللوحة. */
    val liveSwitched: Boolean = false,
    /** **كان يُقاد إليه فشاخ موقعُه** — فعاد إلى الدبّوس بكلمة. */
    val liveStale: Boolean = false,
    /** **الزبونُ على التطبيق** (عاديّ أو خاصّ) — فموقعُه المباشر منتظَر؛ و«لدي توصيلة» مستلِمُها ليس عليه. */
    val customerOnApp: Boolean = false,
    /** **البابُ الذي يُقاس عليه الوصول** — الزبونُ الآن إن تحوّل الطريق، وإلّا الدبّوس. */
    val door: LatLng? = null,
    val busy: Boolean = false,
    val error: String = "",
    /** **حسابُه موقوف** — يُكمل هذا الطلبَ وحدَه (٢٠٢٦-١٠-٠٢). */
    val suspended: Boolean = false,
    /** **خطوةٌ لهذا الطلب تنتظر الإنترنت** (٢٠٢٦-١٠-٣٠) — «سيُرسَل عند عودة الإنترنت». */
    val queued: Boolean = false,

    // ══════════════════════════════════════════════════════════════════
    // **خياراتُ المسار — إغلاقُ واجهة ٧، ٢٠٢٦-٠٨-٢١**
    // ══════════════════════════════════════════════════════════════════
    //
    // **وفارغةٌ تعني: لا لوحةَ تُعرض** (البند ٥) — ولا مساحةَ تُؤخذ من
    // شاشةِ سائقٍ يقود.
    val routeChoices: com.rahalgo.navigation.RouteChoices? = null,
    /** **المعايَنُ** — بصريٌّ محضٌ لا ملاحة (البند ١٣). */
    val choicePreview: String? = null,
    /** **وقد بطل** — إشعارٌ قصيرٌ ثمّ يزول (البند ١٩). */
    val choiceStale: Boolean = false,
    /** **مسارٌ اعتُمد وينتظر التسليم** — البند ١٧. */
    val committedRoute: com.rahalgo.navigation.NavRoute? = null,
    /**
     * **هويّةُ المسار النافذ** — المرحلة ٨ب.
     *
     * **معرّفٌ محايدٌ من الخادم** — لا يُخترع في الجوّال.
     */
    val navRouteId: String? = null,

    /** **سببُ آخرِ تركيب** — واختيارُ السائق لا يُطلق جلباً (البند ٦). */
    val installReason: com.rahalgo.navigation.RouteInstallReason =
        com.rahalgo.navigation.RouteInstallReason.INITIAL,
)

data class TripActions(
    val step: (String) -> Unit,
    /** **«وصلت»/«استلمت» على محطّةٍ بعينها** (طلبٌ من عدّة متاجر، ٢٠٢٦-١١-٠٦) — (الحال، معرّفُ المتجر). */
    val stopStep: (String, String) -> Unit = { _, _ -> },
    /** **«سلّمت البضاعة» — نهايةُ مشوار الإرجاع** (قرارُ المالك ٢٠٢٦-١٠-٠٣). */
    val handGoods: () -> Unit = {},
    /** **«اطلب موقع الزبون المباشر»** (قرارُ المالك ٢٠٢٦-١٠-٢١). */
    val requestLive: () -> Unit = {},
    /** **«الطريق مسكّر هون»** بسببه (قرارُ المالك ٢٠٢٦-١٠-٢١). */
    val reportClosure: (String) -> Unit = {},
    /** **كودُ التسليم** من نافذة التأكيد — يُحفظ قبل `step`/`capture`. */
    val setDeliveryCode: (String) -> Unit = {},
    /** **ما قبضه بشام كاش** من نافذة التأكيد — `null` = نقد. يُحفظ قبل `step`/`capture` مع الكود. */
    val setShamcash: (com.rahalgo.shared.driver.ShamcashPay?) -> Unit = {},
    /** **جوابُ العمولة** (معرّفُ الطلب، الجواب) من نافذة السؤال — يُحفظ قبل `step("picked_up")`. */
    val setCommission: (String, com.rahalgo.shared.driver.CommissionAnswer) -> Unit = { _, _ -> },
    /** يفتح الكاميرا لصورة التسليم. */
    val capture: () -> Unit,
    val chat: () -> Unit,
    val askAgree: () -> Unit,
    /** **«تعديل السعر»** — بعد التوثيق وقبل الاستلام (المالك ٢٠٢٦-١٠-٢٢). */
    val askEdit: () -> Unit = {},
    /** (ثمن البضاعة بالوحدة الكبرى، الأجرة، عملة الثمن «SYP»/«USD») — ٢٠٢٦-١١-٠٩. */
    val agree: (Double, Long, String) -> Unit,
    /** **بعد الاستلام: يطلب ثمن بضاعة جديد بسببه** — والزبون يوافق (قرار المالك ٢٠٢٦-١١-٠٦). */
    val askPriceEdit: () -> Unit = {},
    /** (الثمن الجديد بالوحدة الكبرى، السبب، عملة الثمن الموافَق عليه). */
    val priceEdit: (Double, String, String) -> Unit = { _, _, _ -> },
    val dismissPriceEdit: () -> Unit = {},
    /** **«طلب تعديل» بالطلب العادي** — والمكتب يوافق (قرار المالك ٢٠٢٦-١١-١٠). */
    val askEditRequest: () -> Unit = {},
    val sendEditRequest: (EditDraft) -> Unit = {},
    val dismissEditRequest: () -> Unit = {},
    val askFeeRequest: () -> Unit = {},
    /** **«صاروا طلبين» و«رجع طلب واحد»** (قرار المالك ٢٠٢٦-١٢-٠٦). */
    val requestSplit: () -> Unit = {},
    val undoSplit: () -> Unit = {},
    val sendFeeRequest: (Long, String) -> Unit = { _, _ -> },
    val dismissFeeRequest: () -> Unit = {},
    val withdrawEditRequest: () -> Unit = {},
    /** **«إحضار»: ما دفعه بمكان الاستلام** — يصل المتجرَ ليوافق (قرارُ المالك ٢٠٢٦-١٠-١٦). */
    // **بعملة الطلب وبالوحدة الكبرى** (١٣٫٢٥ للدولار) — قرارُ المالك ٢٠٢٦-١٠-٢٠.
    // **والعملةُ لطلب الواتساب وحدَه** (٢٠٢٦-١١-٠٩) — وفارغةٌ تعني عملةَ الطلب كما هي.
    val fetchAmount: (Double, String?) -> Unit = { _, _ -> },
    val dismissAgree: () -> Unit,
    val pickStop: (String) -> Unit,
    val takeOffer: (String) -> Unit,
    val dismissOffer: () -> Unit,
    val askFail: () -> Unit,
    val fail: (String) -> Unit,
    val dismissFail: () -> Unit,
    /** **أعد تحميلَ خيارات «لدي مشكلة»** — بعد سقوطها. */
    val retryProblem: () -> Unit = {},
    /** **مشكلةٌ عند السائق نفسِه** — يُكتب سببُها ويُعاد الطلبُ أو
     *  تُنبَّه العمليات، بحسب موضعه من الرحلة. */
    val problem: (String) -> Unit,
    /** **بلاغُ الطارئ** — العملياتُ تُنبَّه وموضعُه يُقرأ. */
    val emergency: () -> Unit,
    /** **إعادةُ البلاغِ بعد فشلٍ** — بالنقطةِ نفسِها؛ والمحرّكُ يمنع التكرار. */
    val retryEmergency: () -> Unit,
    val dismissEmergency: () -> Unit,
    /** **يقلب الصوت** — (طلبُ المالك ٢٠٢٦-٠٨-٢٤). */
    val toggleVoice: () -> Unit = {},
    /** **«افتح في خرائط غوغل»** — المتجر قبل الاستلام والزبون بعده (٢٠٢٦-١٠-٣٠). */
    val openMaps: () -> Unit = {},
    val toOrders: () -> Unit,

    // ══════════════════════════════════════════════════════════════════
    // **اختيارُ المسار — إغلاقُ واجهة ٧**
    // ══════════════════════════════════════════════════════════════════
    //
    // **ولا اختيارَ بلمسةٍ واحدة** (البند ١١): `previewRoute` تُعاين،
    // **و`confirmRoute` وحدَها تعتمد.**

    /** **يطلب البدائل** — عند حدثٍ لا في حلقة (البند ٤). */
    val loadAlternatives: (
        Long,
        com.rahalgo.navigation.RouteTarget,
        Double,
        Double,
        com.rahalgo.navigation.RouteInstallReason,
        Long,
        List<com.rahalgo.navigation.GeoPoint>,
    ) -> Unit = { _, _, _, _, _, _, _ -> },

    /**
     * **يبحث عن طريقٍ أفضلَ من موضعه الآن** — كلَّ دقيقتين وهو يسير (طلبُ المالك
     * ٢٠٢٦-١٠-٠٢). الجيلُ والوجهةُ وموضعُه.
     */
    val checkBetterRoute: (Long, com.rahalgo.navigation.RouteTarget, Double, Double) -> Unit =
        { _, _, _, _ -> },

    /** **يُعاين** — بصريٌّ محضٌ (البند ١٣)، و`null` يُلغي. */
    val previewRoute: (String?) -> Unit = {},

    /** **يعتمد** — بعد فحصٍ، ويردّ هل قُبل (البندان ١٧ و١٨). */
    val confirmRoute: (Long, com.rahalgo.navigation.RouteTarget, Double, Double, Double, Boolean) -> Boolean =
        { _, _, _, _, _, _ -> false },

    /** **بعد أن تسلّم الشاشةُ المسارَ المعتمد.** */
    val onRouteCommitted: () -> Unit = {},

    /** **مسحٌ صريح** — تبدّلُ وجهةٍ أو نجاحُ إعادةِ حساب (٢٢ و٢٣). */
    val clearChoices: () -> Unit = {},

    /** **يسأل الخادمَ عن ارتباط الأثر بالمسار** — المرحلة ٨ب. */
    val askCorrelation: (
        String,
        List<com.rahalgo.shared.model.CorrelationFix>,
        (com.rahalgo.navigation.RoadCorrelation) -> Unit,
    ) -> Unit = { _, _, _ -> },

    /** **تُخبر نموذجَ العرض بما رُكّب ولماذا** — البند ٧. */
    val onRouteInstalled: (Long, com.rahalgo.navigation.RouteTarget, com.rahalgo.navigation.RouteInstallReason) -> Unit =
        { _, _, _ -> },
)


/**
 * ══════════════════════════════════════════════════════════════════════
 * **إلى أيّ حالٍ يُنقل الوصولُ التلقائيّ — وقرارٌ يُختبر**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-٢٣: «المقصودُ تقليلُ الأزرار والضغط عليها»؛
 *  ثمّ فحصُ التطبيق كشف أنّ هذا القرارَ كان داخلَ الشاشة لا يُختبر.)
 *
 * # ولماذا خرج من الشاشة
 *
 * **هذا القرارُ يفجّر انتقالاً لا رجعةَ فيه**: جدولُ المحرّك
 * (`orders/statuses.go`) لا يعرف `at_pickup → assigned` ولا
 * `at_dropoff → on_the_way`. **فخطأٌ هنا يُسجَّل في دفتر الطلب ولا
 * يُردّ إلّا بيد المكتب.**
 *
 * **ومنطقٌ بهذا الأثر داخلَ `@Composable` لا يُختبر** — يحتاج شاشةً
 * حيّةً وجهازاً. **فأُخرج دالّةً صافية.**
 *
 * # وثلاثُ قواعدَ لا واحدة
 *
 * **١ · لا وصولَ للمتجر في الطلب الخاصّ** — (تصحيحُ المالك
 * ٢٠٢٦-٠٨-٠٩: «ما في شيء اسمه وصلتُ للمتجر»)، **والمحرّكُ يرفضه
 * أصلاً**: جدولُه للطلب الخاصّ يقفز من `assigned` إلى `picked_up`.
 * **فنداءٌ هنا يُردّ بخطأٍ يراه السائقُ ولا يفهمه.**
 *
 * **٢ · ولا وصولَ للزبون في الخاصّ كذلك** — والقاعدةُ واحدةٌ لا
 * قاعدتان: **الخاصُّ خارجَ هذا الباب كلِّه.**
 *
 * **٣ · والحالُ يُطابَق تماماً لا يُقارَب** — `assigned` وحدَها
 * و`on_the_way` وحدَها. **وما بينهما (`at_pickup` · `picked_up`)
 * حالٌ بلغها بيده، ولا يُعاد تسجيلُها.**
 */
fun autoArrivalTarget(
    status: String,
    custom: Boolean,
    dropoffKnown: Boolean = true,
    /** **طلبُ المحطّات:** هل المحطّةُ الحاليّةُ لم يُسجَّل وصولُها؟ — و`null`: ليس متعدّداً (كما كان). */
    stopPending: Boolean? = null,
): String? {
    // **وفي طلب المحطّات «وصلت» لكلّ محطّة** — والباقي (إلى الزبون) كما هو.
    if (stopPending != null && (status == "assigned" || status == "at_pickup")) {
        return if (stopPending) "at_pickup" else null
    }
    // **والخاصُّ يصل الزبونَ وحدَه كالعاديّ** (قرارُ المالك ٢٠٢٦-١٠-٠٣: «وصلت الزبون تظهر فقط وقت
    // يوصل، مثل الطلب العاديّ، وتتحوّل تلقائيّاً بعد ٣٠ ثانية») — **والمتجرُ وحدَه يبقى خارجه.**
    if (custom && status != "on_the_way") return null
    return when (status) {
        "assigned" -> "at_pickup"
        // **٤ · ولا وصولَ تلقائيّاً إلى نقطةٍ غيرِ معروفة** (٢٠٢٦-١٠-٠٢) — «لدي
        // توصيلة» بلا نقطةٍ يُكتب مكانَها موقعُ المتجر، **فيُعلَن وصولُه إلى
        // المستلِم وهو واقفٌ عند المتجر.** فيبقى الزرُّ بيده.
        "on_the_way" -> if (dropoffKnown) "at_dropoff" else null
        else -> null
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **إلى أين يُقاس وصولُه — أو لا يُعرف** (٢٠٢٦-١٠-٠٢)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **ثلاثةُ أجوبةٍ لا جوابان**: ليس في طورِ وصول · نقطةٌ لا تُعرف · نقطةٌ بعينها.
 *
 * **و«لا تُعرف» غيرُ «بعيد»**: بعيدٌ يُخفي زرَّ «وصلت» حتّى يقترب، **ومجهولٌ
 * يُظهره** — ومن أُخفي عنه الزرُّ وهو واقفٌ عند الباب لا يجد ما يضغطه.
 */
sealed interface ArrivalPoint {
    /** ليس في طورٍ يُعلَن فيه وصول. */
    data object NotArriving : ArrivalPoint

    /** **في طورِ وصولٍ والنقطةُ مجهولة** — والزرُّ ظاهرٌ بيده. */
    data object Unknown : ArrivalPoint

    data class At(val lat: Double, val lng: Double) : ArrivalPoint
}

fun arrivalPoint(
    order: DriverOrder,
    /**
     * **بابُ الزبون الآن إن تحوّل الطريقُ إليه** (٢٠٢٦-١٠-١٦) — **فيُعلَن الوصولُ عنده لا عند
     * الدبّوس الخطأ.** وفارغٌ: الدبّوسُ كما كان.
     */
    liveDoor: Pair<Double, Double>? = null,
): ArrivalPoint = when (order.status) {
    "assigned" -> {
        val la = order.navLat
        val ln = order.navLng
        // **ومتجرٌ بلا دبّوسٍ «لا يُعرف» لا «بعيد»** (٢٠٢٦-١٠-٠٢) — كان يُقرأ بعيداً
        // فيُخفى زرُّ «وصلت المتجر» إلى الأبد، **ولا آليّةَ تضغطه عنه.**
        if (la == null || ln == null) ArrivalPoint.Unknown else ArrivalPoint.At(la, ln)
    }
    // **طلبُ المحطّات: وصولٌ لكلّ محطّة** — بين المحطّتين يبقى الطلبُ `at_pickup`، والهدفُ المحطّةُ
    // التالية (الحقولُ المسطّحةُ = هي) حتّى يسجّل وصولَها. وبعده لا شيء.
    "at_pickup" -> {
        val stop = currentStop(order)
        if (stop == null || stop.arrivedAt != null) {
            ArrivalPoint.NotArriving
        } else {
            val la = order.navLat ?: stop.lat
            val ln = order.navLng ?: stop.lng
            if (la == null || ln == null) ArrivalPoint.Unknown else ArrivalPoint.At(la, ln)
        }
    }
    // **«لدي توصيلة» بلا نقطةٍ** — المكتوبُ موقعُ المتجر لا باب المستلِم.
    "on_the_way" -> when {
        !order.dropoffKnown -> ArrivalPoint.Unknown
        liveDoor != null -> ArrivalPoint.At(liveDoor.first, liveDoor.second)
        else -> ArrivalPoint.At(order.lat, order.lng)
    }
    // **ومشوارُ الإرجاع يُغلق بالوصول إلى المكتب** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — لا بزرّ.
    "failed" -> when {
        order.returnTo.isEmpty() -> ArrivalPoint.NotArriving
        order.dropoffKnown -> ArrivalPoint.At(order.lat, order.lng)
        else -> ArrivalPoint.Unknown
    }
    else -> ArrivalPoint.NotArriving
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **مشوارُ إرجاع البضاعة** (قرارُ المالك ٢٠٢٦-١٠-٠٣)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **الزبونُ رفض أو ألغى بعد الاستلام فأعاده المكتبُ بالبضاعة** — الطلبُ أُنهي (`failed`)
 * **ويبقى في قائمته بوجهةٍ هي المكتبُ أو المتجر** (`returnTo`)، حتّى يضغط «سلّمت البضاعة».
 */
fun isReturnTrip(order: DriverOrder): Boolean =
    order.status == "failed" && order.returnTo.isNotEmpty()

/**
 * **خطوةُ الرحلة من الطلب** — ومشوارُ الإرجاع ساقٌ واحدةٌ إلى الوجهة: **«في الطريق»**، فترسم
 * الخريطةُ والملاحةُ طريقَه إلى `lat`/`lng` كما ترسمانه إلى الزبون. **ولا وصولَ تلقائيّاً**:
 * `autoArrivalTarget("failed")` فارغ.
 */
fun tripStepOf(order: DriverOrder): TripStep =
    if (isReturnTrip(order)) TripStep.TO_CUSTOMER else TripStep.of(order.status)

/**
 * **نقطةُ الباب على الخريطة** — وفارغةٌ حين لا تُعرف: **لا دبّوسَ ولا خطَّ إلى
 * موقع المتجر على أنّه بابُ المستلِم.**
 */
fun dropoffPoint(order: DriverOrder): Pair<Double, Double>? = when {
    !order.dropoffKnown -> null
    // **وبابُ البناية أوّلاً إن حفظه سائقٌ سابق** (قرارُ المالك ٢٠٢٦-١٠-٢١) — الدبّوسُ
    // تقريبيٌّ والبابُ حيث وقف من سلّم.
    order.entranceLat != null && order.entranceLng != null -> order.entranceLat!! to order.entranceLng!!
    else -> order.lat to order.lng
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **ممّن يقبض — ومتى** (٢٠٢٦-١٠-٠٢)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **«أنا نقداً» في «لدي توصيلة»**: المتجرُ يدفع الأجرةَ بيد السائق **عند
 * الاستلام** — **وكانت البطاقةُ تقول بعد الاستلام «المطلوب من المستلِم»**
 * فيطلبها من رجلٍ لا يدين بشيء، **وتسكت عند المتجر حيث يجب أن يقبض.**
 */
enum class CashFrom { NONE, STORE, RECIPIENT }

/**
 * ══════════════════════════════════════════════════════════════════════
 * **متى يجهز الطلب في المتجر** (٢٠٢٦-١٠-٠٢)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **كان المحرّكُ يرسل `ready_at` و`prep_minutes` ولا يُقرآن** — فيصل السائقُ
 * فيقف عشرين دقيقةً لا يعرف أكان عليه أن يتأخّر. **و«جاهز» ختمُ المتجر،
 * و«حوالي» القبولُ مضافاً إليه مهلةُ التحضير.**
 */
sealed interface PrepState {
    data object Ready : PrepState
    data class Around(val hhmm: String) : PrepState
    data object Unknown : PrepState
}

// **وبتوقيت سوريا لا بمنطقة الجهاز** — كبقيّة ما يُعرض (`SYRIA_ZONE`). رُئي على
// المحاكي ٢٠٢٦-١٠-٠٥: «يجهز حوالي 02:37» والمحفظةُ في الشاشة نفسِها تقول 05:02.
fun prepState(order: DriverOrder, zone: java.time.ZoneId = com.rahalgo.ui.SYRIA_ZONE): PrepState {
    if (order.kind == "custom") return PrepState.Unknown
    // **«لدي توصيلة» جاهزةٌ من أصلها** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «يجهز ماتلزم لان اكيد
    // المتجر مجهز الطلبية… بس بدو سائق»).
    if (order.kind == "merchant_delivery") return PrepState.Ready
    if (!order.readyAt.isNullOrBlank()) return PrepState.Ready
    val minutes = order.prepMinutes?.takeIf { it > 0 } ?: return PrepState.Unknown
    val accepted = order.acceptedAt?.let {
        runCatching { java.time.OffsetDateTime.parse(it) }.getOrNull()
    } ?: return PrepState.Unknown
    val at = accepted.plusMinutes(minutes.toLong()).atZoneSameInstant(zone)
    return PrepState.Around(String.format(java.util.Locale.ROOT, "%02d:%02d", at.hour, at.minute))
}

/**
 * **نوعُ الطلب بكلمته** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «بدل طلب خاص لازم يكون طلب امانة
 * او مشتريات او توصيلة») — كانت البطاقةُ تقول «طلب خاص» أو «متجر» فلا يعرف ما يقبل.
 */
fun kindLabel(order: DriverOrder): Int = when {
    // **«طلب واتساب»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — كتبه المكتبُ من رسالة واتساب.
    isWhatsApp(order) -> R.string.kind_whatsapp
    isFetch(order) -> R.string.kind_fetch
    order.kind == "merchant_delivery" -> R.string.kind_delivery
    isAmanahSend(order) -> R.string.kind_amanah_send
    order.kind == "custom" && order.customMode == "amanah" -> R.string.kind_amanah
    order.kind == "custom" -> R.string.kind_purchase
    else -> R.string.kind_standard
}

/**
 * **«إحضار»** (قرارُ المالك ٢٠٢٦-١٠-١٥) — يستلم من العنوان ويسلّم للمتجر. **والخادمُ يقلب
 * الوقفتين** فيمشي التطبيقُ طريقَه كما يمشي كلَّ طلب؛ وهنا تُقال الكلماتُ وحدَها.
 */
fun isFetch(order: DriverOrder): Boolean =
    order.kind == "merchant_delivery" && order.deliveryMode == "fetch"

/**
 * **«طلب واتساب»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — طلبٌ كتبه المكتبُ من رسالة واتساب: يشتريه من
 * المتجر ويقبض من المستلِم كـ«لدي توصيلة» تماماً، **والكلماتُ وحدَها تختلف.**
 */
fun isWhatsApp(order: DriverOrder): Boolean = order.origin == "whatsapp"

/**
 * **«أبعت أمانة»** (قرارُ المالك ٢٠٢٦-١١-١٩) — استلمها من الزبون واقبض الأجرة منه، وسلّمها للمستلِم
 * (`holderName`/`holderPhone`). وغيرُها «أستقبل»: من صاحب الأمانة للزبون.
 */
fun isAmanahSend(order: DriverOrder): Boolean =
    order.kind == "custom" && order.customMode == "amanah" && order.amanahDirection == "send"

/**
 * **رقمُ المستلم لزرَّي «اتّصل» و«واتساب»** — في «لدي توصيلة» بعد الاستلام وحدَه (قرارُ المالك
 * ٢٠٢٦-١٠-٠٦). **ولا رقمَ أبداً في طلب الواتساب** (قرارُ المالك ٢٠٢٦-١١-٠٥، البند ٧: «السائق يرجع
 * لموضوع ما فيه ياخذ رقم أي زبون بشكل خارجي») — الخادمُ لا يرسله، **والتطبيقُ لا يعرضه لو وصل.**
 */
fun recipientContactPhone(order: DriverOrder, pickedUp: Boolean): String? =
    order.recipientPhone.takeIf {
        order.kind == "merchant_delivery" && !isWhatsApp(order) && it.isNotBlank() && pickedUp
    }

/** **عنوانُ ما يحمله** — «الطلب» في طلب الواتساب (قائمةُ مشتريات)، و«يحمل» في غيره. */
fun parcelLabel(order: DriverOrder): Int =
    if (isWhatsApp(order)) R.string.detail_parcel_whatsapp else R.string.detail_parcel

/**
 * **«ادفع للمتجر X من جيبك، واقبض من المستلم X»** (قرارُ المالك ٢٠٢٦-١٠-١٥) — خارجَ حساب
 * المنصّة وصندوقه. وفارغٌ لا شيء.
 */
fun collectForStore(order: DriverOrder): Long? {
    if (order.kind != "merchant_delivery") return null
    // **وفي «إحضار» بعد موافقة المتجر: المبلغُ الحقيقيُّ لا التقدير** (قرارُ المالك ٢٠٢٦-١٠-١٦).
    if (isFetch(order) && order.fetchAmountStatus == "approved") return order.fetchAmount?.takeIf { it > 0 }
    // **وطلبُ الواتساب: الثمنُ الذي كتبه السائق** (قرارُ المالك ٢٠٢٦-١١-٠٦).
    if (isWhatsApp(order) && order.fetchAmountStatus == "approved") return order.fetchAmount?.takeIf { it > 0 }
    return order.collectAmount?.takeIf { it > 0 }
}

/**
 * **مبلغُ «لدي توصيلة» و«إحضار» بعملة الطلب** (قرارُ المالك ٢٠٢٦-١٠-٢٠) — ليرة أو دولار.
 * **والدولارُ من الخادم بالسنتات** (١٢٥٠ = ١٢٫٥٠$)، فلا يُعرض بـ`money`.
 */
fun orderAmount(order: DriverOrder, units: Long): String = amountText(units, order.amountCurrency)

/**
 * **ما يقبضه السائقُ من المستلِم في الطلب الخاصّ** (قرارُ المالك ٢٠٢٦-١١-٠٩): البضاعةُ بالدولار تُدفع
 * كاشاً للكابتن، **والأجرةُ ليرةٌ** — فيُقال «12.50$ + 150 ل.س» **ولا يُجمع الاثنان أبداً.**
 * وفارغٌ (`null`) إن لم تكن البضاعةُ بالدولار.
 */
fun usdCollectText(order: DriverOrder): String? {
    val usd = order.customGoodsUsd ?: return null
    val goods = amountText(usd, "USD")
    return if (order.cashDue > 0) goods + " + " + money(order.cashDue) else goods
}

/** **ما يدفعه السائقُ لمتجرٍ** بعملته — «USD» سنتات و«SYP» أو فارغٌ ليرة. */
fun storePayText(p: com.rahalgo.shared.model.StorePay): String = amountText(p.amount, p.currency)

/**
 * **المبلغُ المرفوضُ كما يُكتب من جديد** — بالوحدة الكبرى: «13.25» للدولار لا «1325».
 */
fun fetchAmountDraft(units: Long, currency: String?): String {
    if (!isUsd(currency)) return units.toString()
    val cents = units % 100
    return if (cents == 0L) (units / 100).toString() else (units / 100).toString() + "." + cents.toString().padStart(2, '0')
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **«إحضار»: المبلغُ الحقيقيُّ وموافقةُ المتجر** (قرارُ المالك ٢٠٢٦-١٠-١٦)
 * ══════════════════════════════════════════════════════════════════════
 *
 * بمكان الاستلام يكتب السائقُ ما دفعه فعلاً، **والمتجرُ يوافق قبل «استلمت»** — والخادمُ يحرسها
 * (`orders.FetchAmountBlocks`)، وهنا تُقال الخطوةُ وحدَها:
 *
 *  - `ENTER`    المتجرُ طلب مبلغاً ولم يُكتب بعد ⇒ «اكتب المبلغ اللي دفعته»
 *  - `REJECTED` رفضه المتجر ⇒ يكتب غيره
 *  - `WAITING`  ينتظر المتجر ⇒ لا زرّ
 *  - `APPROVED` وافق ⇒ «استلمت» كالعادة
 *  - `NONE`     ليس «إحضاراً» أو ليس بمكان الاستلام أو لا مبلغ
 */
enum class FetchAmountStep { NONE, ENTER, REJECTED, WAITING, APPROVED }

fun fetchAmountStep(order: DriverOrder): FetchAmountStep {
    // **وطلبُ الواتساب: ثمنُ الطلب بلا موافقة** (قرارُ المالك ٢٠٢٦-١١-٠٦) — يكتبه بمكان الاستلام قبل
    // «استلمت»، **والزبونُ تصله رسالةٌ بالمبالغ.** ولا انتظارَ ولا رفض: الخادمُ يقبله في لحظته.
    if (isWhatsApp(order) && order.kind == "merchant_delivery") {
        if (order.status != "at_pickup") return FetchAmountStep.NONE
        return if (order.fetchAmountStatus == "approved") FetchAmountStep.APPROVED else FetchAmountStep.ENTER
    }
    if (!isFetch(order) || order.status != "at_pickup") return FetchAmountStep.NONE
    return when (order.fetchAmountStatus) {
        "approved" -> FetchAmountStep.APPROVED
        "pending" -> FetchAmountStep.WAITING
        "rejected" -> FetchAmountStep.REJECTED
        else -> if (order.collectAmount != null) FetchAmountStep.ENTER else FetchAmountStep.NONE
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **تعديل ثمن البضاعة بعد الاستلام** (قرار المالك ٢٠٢٦-١١-٠٦)
 * ══════════════════════════════════════════════════════════════════════
 *
 * بالمشتريات، بعد «تم شراء المطلوب» ولحد التسليم: الكابتن بيطلب ثمن جديد بسبب، **والزبون
 * بيوافق أو بيرفض.** `WAITING` سعر جديد بانتظار الزبون (والتسليم موقوف بالمحرّك)، و`REVERTED`
 * الزبون رفض فرجع السعر القديم (والمكتب بيتدخّل) — وبيقدر يطلب من جديد.
 */
enum class PriceEditStep { NONE, CAN_REQUEST, WAITING, REVERTED }

fun priceEditStep(order: DriverOrder): PriceEditStep {
    if (order.kind != "custom" || order.customMode != "purchase") return PriceEditStep.NONE
    if (order.status !in setOf("picked_up", "on_the_way", "at_dropoff")) return PriceEditStep.NONE
    val confirmed = order.quoteConfirmedVersion ?: return PriceEditStep.NONE
    if (order.customGoods == null || order.customGoodsPending) return PriceEditStep.NONE
    return when {
        confirmed != order.quoteVersion -> PriceEditStep.WAITING
        order.quoteRejectedAt != null -> PriceEditStep.REVERTED
        else -> PriceEditStep.CAN_REQUEST
    }
}

/** **أيُحجب «تم التسليم»؟** — سعر جديد بانتظار الزبون (`quote_reconfirm_pending` بالمحرّك). */
fun priceEditBlocksDelivery(order: DriverOrder): Boolean = priceEditStep(order) == PriceEditStep.WAITING

/** **أيُحجب «استلمت»؟** — والمبلغُ لم يُوافَق عليه بعد. */
fun fetchBlocksPickup(order: DriverOrder): Boolean =
    fetchAmountStep(order) in setOf(FetchAmountStep.ENTER, FetchAmountStep.REJECTED, FetchAmountStep.WAITING)

/** **من يُملي كودَ الاستلام** — المتجرُ في «إحضار» (قرارُ المالك ٢٠٢٦-١٠-١٦)، والزبونُ في غيره. */
fun deliverCodeAskRes(order: DriverOrder): Int =
    if (isFetch(order)) R.string.deliver_code_ask_store else R.string.deliver_code_ask

/**
 * **نصُّ المبلغ بوضعه** (قرارُ المالك ٢٠٢٦-١٠-١٦) — «توصيل»: «ادفع للمتجر X من جيبك، واقبض من
 * المستلم X». **و«إحضار» بالعكس**: «ادفع بمكان الاستلام X من جيبك، واقبضه من المتجر لما توصل» —
 * فالمتجرُ هناك هو المستلِم. **ومن موضعٍ واحدٍ لبطاقة العرض وشاشة المشوار.**
 */
fun collectTextRes(order: DriverOrder): Int =
    if (isFetch(order)) R.string.trip_collect_for_store_fetch else R.string.trip_collect_for_store

/** **أجرةُ المنصّة مفروضة** — لا يغيّرها السائق، فتُعرض رقماً لا «تتفق». */
fun fixedCustomFee(order: DriverOrder): Long? =
    if (order.kind == "custom" && order.customFeeSource == "admin_defined" && !order.customDriverMayChangeFee) {
        order.customFee ?: order.customFeeSnapshot
    } else {
        null
    }

/**
 * **الأصنافُ سطراً سطراً بشكل الفاتورة الواحد** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — «شاورما دبل × 2
 * ........ 90 ل.س»، «بندورة × 1 كيلو ........ 600 ل.س»، والمشروباتُ كلُّها تحت الأصناف.
 *
 * **والسائقُ يرى الفاتورةَ كاملة** (قرارُ المالك ٢٠٢٦-١٠-٣٠): سعرُ البيع ومجموعاتُ الخيارات
 * من المحرّك. **وخادمٌ قديمٌ لا يرسلها** — فلا مبلغَ في آخر السطر، والخياراتُ نصٌّ واحدٌ بـ«، »
 * تُطبَّق القاعدةُ على قيمه وحدَها، **كما كان.**
 */
fun driverInvoiceLines(order: DriverOrder): List<com.rahalgo.ui.InvoiceLine> = order.items.map { it ->
    val options = if (it.optionList.isNotEmpty()) {
        it.optionList.map { o -> o.group to o.name }
    } else {
        it.options.split("، ").map { v -> "" to v }.filter { p -> p.second.isNotBlank() }
    }
    com.rahalgo.ui.InvoiceLine(
        id = it.id,
        drinkFor = it.drinkFor,
        text = com.rahalgo.ui.invoiceLineText(it.name, it.qty, options),
        amount = it.unitPrice?.let { p -> p * it.qty },
        name = it.name,
        qty = it.qty,
        options = options,
        returned = it.returned,
        imageUrl = it.imageUrl,
        thumbUrl = it.imageThumbUrl,
    )
}

/** **نصُّ الأصناف سطراً سطراً** — بلا مبالغ، لمن يعرضها نصّاً. */
fun itemsText(order: DriverOrder): String =
    com.rahalgo.ui.invoiceOrder(driverInvoiceLines(order)).joinToString("\n") { it.text }

/**
 * **كتلةُ المال تحت الأصناف** — المجموع · التوصيل · (الخصم) · الإجمالي (قرارُ المالك ٢٠٢٦-١٠-٣٠).
 *
 * **و`null`: لا كتلة** — خادمٌ قديمٌ بلا أسعار، أو طلبٌ ليس من متجر (خاصٌّ أو توصيلة):
 * أرقامٌ مبنيّةٌ على صفرٍ تكذب.
 */
data class DriverInvoiceTotals(
    val subtotal: Long,
    /** **ما دفعه الزبونُ توصيلاً** — وصفرٌ مع `free`: مجانيّ. */
    val delivery: Long,
    val free: Boolean,
    val discount: Long,
    val total: Long,
)

fun driverInvoiceTotals(order: DriverOrder): DriverInvoiceTotals? {
    if (order.kind != "standard" || order.items.isEmpty()) return null
    if (order.items.any { it.unitPrice == null }) return null
    val lines = order.items.sumOf { (it.unitPrice ?: 0) * it.qty }
    // **والسائقُ يقرأ أجرتَه كاملةً في `deliveryFee`** — والزبونُ دفعها ناقصةَ الإعفاء.
    val delivery = (order.deliveryFee - order.freeWaived).coerceAtLeast(0)
    return DriverInvoiceTotals(
        subtotal = if (order.subtotal > 0) order.subtotal else lines,
        delivery = delivery,
        free = order.freeWaived > 0 && delivery == 0L,
        discount = order.discount,
        total = order.total,
    )
}

/**
 * **أجرةُ التوصيل مدفوعةٌ من محفظة الزبون** (قرارُ المالك ٢٠٢٦-١١-٠٩) — «التوصيل من المحفظة والباقي
 * كاش»: السائقُ يقبض البضاعةَ وحدَها (`cashDue`)، **والأجرةُ لا تُطالَب** فالتفصيلُ يقولها مدفوعة.
 */
fun feePaidFromWallet(order: DriverOrder): Boolean = order.walletScope == "delivery"

fun cashFrom(order: DriverOrder, pickedUp: Boolean): CashFrom {
    if (order.cashDue <= 0) return CashFrom.NONE
    // **«أبعت أمانة»: المرسِلُ يدفع وقت تاخدها منه** (قرارُ المالك ٢٠٢٦-١١-١٩) — وعند المستلِم ما بتقبض شي.
    if (isAmanahSend(order)) return if (pickedUp) CashFrom.NONE else CashFrom.STORE
    // **ومن يقف عند نقطة الاستلام يدفع عندها** (قرارُ المالك ٢٠٢٦-١٠-١٥) — المتجرُ في «توصيل»،
    // **والمستلِمُ في «إحضار»** (والخادمُ قلب الوقفتين، فـ`STORE` هنا «عند الاستلام»).
    val fromStore = order.kind == "merchant_delivery" && if (isFetch(order)) {
        order.feePayer == "recipient"
    } else {
        order.feePayer == "merchant_cash"
    }
    return when {
        fromStore && !pickedUp -> CashFrom.STORE
        fromStore -> CashFrom.NONE
        pickedUp -> CashFrom.RECIPIENT
        else -> CashFrom.NONE
    }
}
