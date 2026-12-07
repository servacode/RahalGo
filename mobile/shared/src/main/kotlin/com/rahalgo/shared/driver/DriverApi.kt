package com.rahalgo.shared.driver

import com.rahalgo.shared.model.CashPage
import com.rahalgo.shared.model.CorrelationFix
import com.rahalgo.shared.model.CorrelationVerdict
import com.rahalgo.shared.model.DriverMe
import com.rahalgo.shared.model.Envelope
import com.rahalgo.shared.model.HistoryPage
import com.rahalgo.shared.model.MerchantRatingInput
import com.rahalgo.shared.model.ReportInput
import com.rahalgo.shared.model.ReportReasons
import com.rahalgo.shared.model.DriverOrder
import com.rahalgo.shared.model.FailReasonItem
import com.rahalgo.shared.model.FailReasons
import com.rahalgo.shared.model.OrderRoute
import com.rahalgo.shared.model.TrackPoint
import com.rahalgo.shared.net.Ack
import com.rahalgo.shared.net.ApiClient
import io.ktor.http.HttpMethod
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * **أبواب السائق — كما هي في عقد الـAPI.**
 *
 * (`api/contract.json`: مسارات `driver`.)
 *
 * **ولا منطق عمل هنا** (`GROUND-RULES.md` §7.2 البند ٥): متى يُقبل طلب
 * ومتى تُفتح وردية يقرّره المحرّك — **وهذه تنادي وتُعيد ما قيل.**
 */
class DriverApi(private val api: ApiClient) {

    /** حال السائق — **الوردية والمال واليوم في نداء واحد.** */
    suspend fun me(): DriverMe = api.call("/api/v1/driver/me")

    /** **أفضل أوقات الشغل** — أكثرُ ثلاثِ ساعاتٍ طلباً في المدينة، أرقامٌ مجمَّعة (٢٠٢٦-١١-١١). */
    suspend fun busyHours(): com.rahalgo.shared.model.BusyHours = api.call("/api/v1/driver/busy-hours")

    /** **شروطُ العمل ونسختُها وما وافق عليه** (قرارُ المالك ٢٠٢٦-١١-٠٥). */
    suspend fun terms(): com.rahalgo.shared.model.DriverTerms = api.call("/api/v1/driver/terms")

    /**
     * **«قرأت الشروط وموافق»** — بالنسخة التي قرأها. **ونسخةٌ رُفعت وهو يقرأ تُردّ**
     * (`terms_version_changed`) فتُعاد قراءتُها.
     */
    suspend fun acceptTerms(version: Int) {
        api.call<Ack>(
            "/api/v1/driver/terms/accept",
            HttpMethod.Post,
            com.rahalgo.shared.model.TermsAccept(version),
        )
    }

    /**
     * **سجلُّ ما نفّذه** — المغلقةُ وحدَها، الأحدثُ أوّلاً.
     *
     * (`GET /api/v1/driver/orders/history` — والنداءُ نفسُه الذي تقرؤه
     * شاشةُ الويب.)
     */
    suspend fun history(): HistoryPage = api.call("/api/v1/driver/orders/history")

    /** **صفحةٌ بعينها من السجلّ** — لزرّ «حمّل أقدم» (الخادمُ يقلّب بـ`page`). */
    suspend fun historyPage(page: Int): HistoryPage =
        api.call("/api/v1/driver/orders/history?page=" + page)

    /**
     * **كشفُ صندوقه** — النقدُ الذي قبضه وما سلّمه.
     *
     * (`GET /api/v1/driver/cash` — نداءُ شاشة الويب نفسُه.)
     *
     * **ومالٌ في ذمّة إنسانٍ بلا كشفٍ يقرؤه خلافٌ ينتظر**: يقول
     * «سلّمتُ» وتقول المنصّةُ «لم يصل»، **ولا ورقةَ بينهما.**
     */
    suspend fun cash(page: Int = 1): CashPage =
        api.call("/api/v1/driver/cash?page=" + page)

    /**
     * **«إلك عالمكتب»** — ما دفعه من جيبه للمتاجر عن طلباتٍ دفعها الزبونُ من محفظته، والمنصّةُ
     * مديونةٌ له بها (قرارُ المالك ٢٠٢٦-١١-٢٠). (`GET /api/v1/driver/order-debts`.)
     */
    suspend fun orderDebts(): com.rahalgo.shared.model.OrderDebts =
        api.call("/api/v1/driver/order-debts")

    /**
     * **إعادةُ بضاعةِ طلبٍ تعذّر تسليمُه إلى متجرها.**
     *
     * (`POST /api/v1/driver/orders/{id}/return` — وله الآن زرٌّ في سجلّ
     * السائق يفتحه، `HistoryScreen`؛ كان بلا زرٍّ زمناً.)
     *
     * **وأثرُه مال**: يُعكَس مستحقُّ المتجر وتُعاد الخزينةُ إلى حسابها —
     * **فما دام لم يُسجَّل، الدفترُ يقول إنّ المتجر يستحقّ ثمنَ بضاعةٍ
     * رجعت إليه.**
     */
    suspend fun returnGoods(orderId: String): Ack =
        api.call(
            "/api/v1/driver/orders/" + orderId + "/return",
            HttpMethod.Post,
            mapOf<String, String>(),
        )

    /** **أسبابُ البلاغ** — من الخادم لا من التطبيق. */
    /**
     * **أسبابُ البلاغ لهذا الطلب بعينه.**
     *
     * **والطلبُ الخاصُّ بلا متجر** — فأسبابُ المتجر فيه سؤالٌ عمّا لا
     * وجودَ له، **ومن اختار واحداً منها فُتح بلاغٌ بلا مشتكًى عليه.**
     *
     * **والمحرّكُ هو من يصفّي** — لا الشاشة: قائمةٌ تُصفّى في العرض
     * وحدَه لا تمنع من ينادي الواجهةَ مباشرة.
     */
    suspend fun reportReasons(orderId: String): ReportReasons =
        api.call("/api/v1/driver/orders/report-reasons?order=" + orderId)

    suspend fun reportReasons(): ReportReasons =
        api.call("/api/v1/driver/orders/report-reasons")

    /** **يرفع بلاغاً على طلبٍ نفّذه** — يصل غرفةَ العمليات ويُتابَع. */
    suspend fun report(orderId: String, reason: String, note: String) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/report",
            HttpMethod.Post,
            ReportInput(reason, note),
        )
    }

    /** **يقيّم متجرَ طلبٍ وقف عند بابه** — سرعةً وتعاملا. */
    suspend fun rateMerchant(orderId: String, speed: Int, conduct: Int) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/rate-merchant",
            HttpMethod.Post,
            MerchantRatingInput(speed, conduct),
        )
    }

    /** ما هو معروض عليه الآن — **ولم يأخذه أحد بعد.** */
    suspend fun queue(): List<DriverOrder> = api.call("/api/v1/driver/queue")

    /** طلباته التي في يده — **ما لم يُغلق بعد.** */
    /**
     * **الطارئ** — ضغطةٌ واحدة: موضعُه يُلتقط، والعملياتُ تُنبَّه.
     *
     * **ولا نافذةَ يملؤها**: من كُسرت يدُه أو أُوقف في الطريق لا يكتب
     * شرحا، **وحقلٌ إلزاميٌّ في لحظةٍ كهذه** يجعله يترك الزرَّ ويتّصل.
     */
    suspend fun emergency(
        orderId: String,
        lat: Double?,
        lng: Double?,
        note: String = "",
    ): Ack =
        api.call(
            "/api/v1/driver/orders/" + orderId + "/emergency",
            HttpMethod.Post,
            // ══════════════════════════════════════════════════════════
            // **صنفٌ موسومٌ لا `buildJsonObject`** (بلاغُ المالك ٢٠٢٦-١٠-٠٢ على جهازه: «لم
            // يصل البلاغُ للعمليات») — **قِيس ٢٠٢٦-٠٩-٢٩ أنّ `JsonObject` يسقط في النسخة
            // المضغوطة** (`Serializer for class 'JsonLiteral' is not found`، انظر `sendLocation`)،
            // **ونسخةُ التجهيز مضغوطةٌ منذ ٢٠٢٦-١٠-٠١ — فسقط الطارئُ كلُّه ولم يُرَ في اختبار.**
            // ══════════════════════════════════════════════════════════
            EmergencyBody(lat = lat, lng = lng, note = note),
        )

    /**
     * **مسارُ الطرف الحاليّ** — خطُّ الشوارع ومسافتُه ومدّتُه.
     *
     * ══════════════════════════════════════════════════════════════════
     * **والموضعُ يُرسَل عند إعادة الحساب وحدَها**
     * ══════════════════════════════════════════════════════════════════
     *
     * (المرحلة ٣ب، بموافقة المالك ٢٠٢٦-٠٨-٢٠.)
     *
     * **ولا يُرسَل غيرُه**: لا وجهةَ ولا مسافةَ ولا زمن — **الخادمُ
     * يقرأ الوجهةَ من الطلب ويحسب الباقي.**
     *
     * **وفارغٌ يعني السلوكَ القديمَ حرفاً بحرف**: الخادمُ يبدأ من
     * `users.last_location`. **فالقراءةُ الدوريّةُ لا تتبدّل**، وإنّما
     * يُرسَل الموضعُ حين يخرج السائقُ عن مساره.
     */
    /**
     * **والبدائلُ بطلبٍ لا افتراضاً** — المرحلة ٧، البند ١٦.
     *
     * **من لم يطلب لم يتغيّر له شيء**: العقدُ القديمُ بايتاً ببايت،
     * **ولا يحمل حمولةَ البدائل.**
     */
    suspend fun route(
        orderId: String,
        lat: Double? = null,
        lng: Double? = null,
        alternatives: Boolean = false,
        /**
         * **يطلب معرّفَ المسار** — المرحلة ٨ب، البند ٢.
         *
         * **وبلاه يبقى الردّ كما كان حرفيّاً** (المرحلة ٧):
         * `GET /route` لا يتبدّل لمن لم يطلب.
         */
        correlation: Boolean = false,
        /**
         * **اتّجاهُ السائق بالدرجات** — فلا يُبدأ الطريقُ بالالتفاف خلفه
         * (`heading` في الخادم، ٢٠٢٦-١٠-٠٢). **وفارغٌ: لا يُرسل.**
         */
        heading: Float? = null,
        /** **الطريقُ إلى محطّةٍ بعينها** (طلبٌ متعدّد المحطّات) — وفارغٌ: المحطّةُ التالية. */
        stop: String? = null,
    ): OrderRoute {
        val base = "/api/v1/driver/orders/" + orderId + "/route"
        // **وزوجٌ أو لا شيء** — والخادمُ يردّ نصفَ زوجٍ بخطأِ تحقّق.
        val params = buildList {
            if (lat != null && lng != null) {
                add("lat=$lat")
                add("lng=$lng")
            }
            if (alternatives) add("alternatives=true")
            if (correlation) add("correlation=true")
            if (heading != null && lat != null && lng != null) add("heading=" + heading.toInt())
            if (stop != null) add("stop=$stop")
        }
        val path = if (params.isEmpty()) base else base + "?" + params.joinToString("&")
        return api.call(path)
    }

    suspend fun orders(): List<DriverOrder> = api.call("/api/v1/driver/orders")

    /**
     * **«سلّمت البضاعة» — نهايةُ مشوار الإرجاع** (قرارُ المالك ٢٠٢٦-١٠-٠٣).
     *
     * **يكتب وقتَ التسليم وموضعَه** فتراه الإدارة، **ويخرج المشوارُ من قائمته.** والموضعُ
     * اختياريّ — **وغيابُه يُقرأ من آخر موضعٍ عند الخادم.** وزوجٌ أو لا شيء.
     */
    suspend fun goodsHanded(orderId: String, lat: Double?, lng: Double?) {
        val both = lat != null && lng != null
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/goods-handed",
            HttpMethod.Post,
            HandedBody(lat = if (both) lat else null, lng = if (both) lng else null),
        )
    }

    /**
     * **لماذا خرج طلبٌ من يده** — إلغاءٌ أو إعادةٌ إلى الطابور أو ردٌّ إلى المكتب
     * (٢٠٢٦-١٠-٠٢). **ومن سجلّ الطلب لا من الدفع** — فيصل ولو لم يصل الإشعار.
     */
    suspend fun outcome(orderId: String): com.rahalgo.shared.model.DriverOutcome =
        api.call("/api/v1/driver/orders/" + orderId + "/outcome")

    /**
     * **يأخذ الطلب.**
     *
     * **وقد يرفض المحرّك**: وردية مغلقة · طلبات أكثر من حدّه · نقد بلغ
     * السقف · **أو سبقه غيره إليه** (`order_taken`). **وكلّها أجوبة
     * طبيعيّة لا أعطال** — والشاشة تقولها كما قالها.
     */
    suspend fun accept(orderId: String) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/accept",
            HttpMethod.Post,
        )
    }

    /**
     * **يرفض العرض — فينتقل الدور فورا إلى من بعده.**
     *
     * **وكان الرفض صمتا**: يُترك حتّى تنقضي مهلته. **والزبون يقف دقيقةً
     * بلا سبب**، والسائق يعرف في الثانية الأولى أنّه لا يريده.
     *
     * **وفي «للجميع» لا رفض** — لا دور فيه أصلا، والمحرّك يردّ خطأ.
     */
    suspend fun decline(orderId: String) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/decline",
            HttpMethod.Post,
        )
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **يحرّك الطلب خطوة**
     * ══════════════════════════════════════════════════════════════════
     *
     * **والسلسلة كما في آلة الحالات** (`orders/statuses.go`):
     * `assigned` ثمّ `at_pickup` ثمّ `picked_up` ثمّ `on_the_way` ثمّ
     * `at_dropoff` ثمّ `delivered`.
     *
     * **ولا تُحسب الخطوة هنا** — المحرّك يرفض أيّ قفزة، **وحساب التالي
     * في مكانين يجعلهما يفترقان** يوم يُضاف حال جديد.
     *
     * **والتعذّر يلزمه سبب مصنّف** لا نصّا حرّا: منه يُشتقّ الذنب الذي
     * يقرّر التعويض. (كُتب مرّة «الزبون لا يقبل او رفض او لم اجد احد» —
     * **أربعة أحكام في سطر**، وأحدها يستوجب مراجعة زبون والآخر لا.)
     */
    /**
     * ══════════════════════════════════════════════════════════════
     * **أنا على المسار الذي أعطيتَني أم على غيره؟** — المرحلة ٨ب
     * ══════════════════════════════════════════════════════════════
     *
     * **ويردّ الخادمُ حكماً محايداً** — لا محرّكَ ولا عقدَ ولا ثقةَ
     * خام (البند ١٤). **والتطبيقُ لا يعلم أنّ ثمّة مطابقةَ خرائط.**
     *
     * **ولا يُنادى في حلقة** — عند اشتباهٍ مستمرٍّ لا مع كلّ قراءة.
     */
    suspend fun roadCorrelation(
        orderId: String,
        routeId: String,
        fixes: List<CorrelationFix>,
    ): CorrelationVerdict = api.call<CorrelationVerdict>(
        "/api/v1/driver/orders/" + orderId + "/road-correlation",
        HttpMethod.Post,
        // **وخريطةٌ مختلطةُ الأنواع تسقط في النسخة المضغوطة** — صنفٌ موسوم (٢٠٢٦-١٠-٠٢).
        CorrelationBody(routeId = routeId, fixes = fixes),
    )

    suspend fun transition(
        orderId: String,
        to: String,
        reason: String = "",
        note: String = "",
        /**
         * **مفتاحُ المحاولة** (٢٠٢٦-١٠-٠٢) — يُعاد بعينه حين يضيع الردّ، **فيُجاب
         * بالطلب كما هو لا بـ«انتقالٌ غيرُ جائز» على خطوةٍ ثبتت.** وفارغٌ: كما كان.
         */
        idempotencyKey: String? = null,
        /** **كودُ التسليم** كما أملاه الزبون — يُرسَل مع `delivered` وحدَه. */
        deliveryCode: String = "",
        /** **معرّفُ المتجر في طلبٍ متعدّد المحطّات** — «وصلت»/«استلمت» لتلك المحطّة. وفارغٌ: كما كان. */
        stop: String? = null,
        /** **ما حُوِّل بشام كاش** عند التسليم (قرار المالك 2026-11-10) — `null` = كلّه نقد، والحقل لا يُرسَل. */
        shamcash: ShamcashPay? = null,
        /** **جوابُ العمولة** مع «استلمت» (قرارُ المالك ٢٠٢٦-١٢-٠٢) — `null` = لا سؤال، والحقلُ لا يُرسَل. */
        storeCommission: CommissionAnswer? = null,
    ): String? {
        val body = transitionBody(to, reason, note, deliveryCode, stop, shamcash, storeCommission)
        val reply = api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/transition",
            HttpMethod.Post,
            body,
            idempotencyKey = idempotencyKey,
        )
        // **حالُ الطلب في الردّ** — «انطلقت» لا تُرسَل بعد محطّةٍ غير أخيرة إلّا إن قال `picked_up`.
        return (reply["status"] as? kotlinx.serialization.json.JsonPrimitive)?.content
    }

    /** **يعيد الطلب إلى الطابور** — ولا يبقى معلّقا في يد من لا يقدر. */
    /**
     * **تركُ الطلب قبل الاستلام — بسببٍ وكلمة** (قرارُ المالك ٢٠٢٦-١٠-٠٢: «لا إعادة للطابور»).
     *
     * `reason`: `bike_broken` · `accident` · `force_majeure`. **والدوامُ يُغلَق والطلبُ لا يعود
     * إليه أبداً** (الخادم). وبعد الاستلام يُردّ `release_wrong_stage` — والبديلُ الطارئ.
     */
    suspend fun release(orderId: String, reason: String, note: String) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/release",
            HttpMethod.Post,
            mapOf("reason" to reason, "note" to note),
        )
    }

    /**
     * **«اطلب موقع الزبون المباشر»** (قرارُ المالك ٢٠٢٦-١٠-٢١) — يُسأل الزبونُ ثانيةً ويصله
     * إشعار. **ويردّ كم بقي** (ثلاثٌ للطلب). والردُّ `live_request_too_soon` بـ`retry_after_sec`،
     * و`live_request_limit` حين تنفد.
     */
    /**
     * **«أنا عند باب البناية»** بعد التسليم (قرارُ المالك ٢٠٢٦-١٠-٢١) — يُحفظ مع عنوان الزبون.
     * والردُّ `entrance_too_far` إن بعُد أكثرَ من ٣ كم عن نقطته.
     *
     * **ويعيد `true` إن حُفظ البابُ فعلاً** (٢٠٢٦-١١-١٥): بين ١٥٠ م و٣ كم لا يُحفظ بابٌ، **بل يُسأل
     * الزبونُ أن يصحّح عنوانه** — فلا يُقال للسائق «تم الحفظ» وما حُفظ شيء.
     */
    suspend fun saveEntrance(orderId: String, lat: Double, lng: Double): Boolean {
        val reply = api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/entrance",
            HttpMethod.Post,
            mapOf("lat" to lat, "lng" to lng),
        )
        return (reply["saved"] as? kotlinx.serialization.json.JsonPrimitive)?.content != "false"
    }

    /** **«الطريق مسكّر هون»** (٢٠٢٦-١٠-٢١) — `reason`: works · barrier · market · traffic · other. */
    suspend fun reportRoadClosure(lat: Double, lng: Double, reason: String) {
        api.call<Ack>(
            "/api/v1/driver/road-closures",
            HttpMethod.Post,
            ClosureInput(lat, lng, reason),
        )
    }

    /**
     * **«أضف معلم»** (٢٠٢٦-١٠-٢١) — بانتظار الإدارة. `kind`: mosque · pharmacy · school · hospital · shop · roundabout · other.
     *
     * **ويردّ عدَّه اليوم** (قرارُ المالك ٢٠٢٦-١١-٠٥) — **والمكرَّرُ ٤٠٩ `landmark_exists`** بنصٍّ في
     * `details.notice` يعرضه `apiError` كما هو.
     */
    suspend fun suggestLandmark(name: String, kind: String, lat: Double, lng: Double): LandmarkResult =
        api.call<LandmarkResult>(
            "/api/v1/driver/landmarks",
            HttpMethod.Post,
            LandmarkInput(name, kind, lat, lng),
        )

    /** **معالمُه اليوم من المطلوب** (قرارُ المالك ٢٠٢٦-١١-٠٥) — سطرُ «معالمك اليوم: ٢ من ٥». */
    suspend fun landmarksToday(): LandmarkToday =
        api.call<LandmarkToday>("/api/v1/driver/landmarks/today")

    suspend fun requestLiveLocation(orderId: String): Int =
        api.call<LiveRequestResult>(
            "/api/v1/driver/orders/" + orderId + "/request-live-location",
            HttpMethod.Post,
            emptyMap<String, String>(),
        ).remaining

    /** أسباب التعذّر المسموحة في حال بعينه — **يقولها المحرّك.** */
    suspend fun failReasons(at: String, orderId: String? = null): List<FailReasonItem> =
        api.call<FailReasons>(
            "/api/v1/driver/fail-reasons?at=" + at + (orderId?.let { "&order=$it" } ?: ""),
        ).reasons

    /**
     * **بلاغُ مرحلةٍ لا يُغلق الطلب** — «الطلبُ غيرُ جاهز» · «الزبونُ ألغى بالهاتف» ·
     * «يريد عنواناً آخر» · «لا يردّ». **يصل العمليات والطلبُ باقٍ معه** (٢٠٢٦-١٠-٠٢).
     */
    suspend fun stageReport(orderId: String, code: String, note: String = "") {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/report",
            HttpMethod.Post,
            mapOf("code" to code, "note" to note),
        )
    }

    /**
     * **يرسل نقطة موقع.**
     *
     * **والدقّة والسرعة تُرسلان معها**: المحرّك يتجاهل النقطة الرديئة،
     * **ونقطة بدقّة ٥٠٠ متر تُقرأ حركة وهي وقوف تحت سقف.**
     */
    suspend fun sendLocation(
        lat: Double,
        lng: Double,
        speedMps: Double? = null,
        accuracyM: Double? = null,
        /**
         * **اتّجاهُ السير** — وفارغٌ يعني «لم يقله الجهاز».
         *
         * **ولا يُرسَل حين يغيب** — الحقلُ الغائبُ أصدقُ من صفرٍ
         * يُقرأ شمالا.
         */
        bearingDeg: Double? = null,
        /**
         * **أمزيَّفٌ هذا الموضع؟** — انظر `TrackPoint.mocked`.
         *
         * **ولا يُرسَل حين لا نعلم** — الحقلُ الغائبُ «لم يُقَس»،
         * **و`false` ادّعاءُ صدقٍ لم نفحصه.**
         */
        mocked: Boolean? = null,
        /**
         * **متى التقطها الجهاز** — `ISO-8601`، وفارغٌ: يُختَم بوقت الوصول.
         *
         * (٢٠٢٦-١٠-٠٢.) **كانت تُختَم بوقت وصولها** — فموضعٌ قديمٌ يُكتب حديثاً.
         */
        recordedAt: String? = null,
    ) {
        // ══════════════════════════════════════════════════════════════
        // **وجسمُ النداء `JsonObject` لا `Map<String, Any>`**
        // ══════════════════════════════════════════════════════════════
        //
        // **وقِيس على الجهاز ٢٠٢٦-٠٩-٢٩** — كلُّ إرسالِ موضعٍ كان يسقط:
        //
        //	IllegalStateException: Serializing collections of different
        //	element types is not yet supported.
        //	Selected serializers: [kotlin.Double, kotlin.Boolean]
        //
        // **و`Map<String, Any>` لا نوعَ لعناصرها**، فيستنبط Ktor مُسلسِلاً
        // من أنواعها في زمن التشغيل — **ويسقط حين تختلف**: `lat` عددٌ
        // و`mocked` منطقيّة. **و`mocked` تُرسَل دائماً** (`isMocked()` لا
        // تردّ فراغاً)، **فالسقوطُ في كلّ نقطةٍ لا في حالةٍ نادرة.**
        //
        // # وثمنُه أنّ السائقَ لا يصل إليه طلبٌ أبدا
        //
        // **والخطأُ مُلتقَطٌ في `LocationService`** فيُحفَظ في الطابور
        // ويُقال «تعذّر الإرسال» — **فلا انهيارَ يُرى ولا نقطةَ تصل.**
        // **و`users.last_location_at` يشيخ**، والتوزيعُ بالقرب يشترط
        // موضعاً حديثاً (`drivers.location_fresh_sec`) — **فيصير السائقُ
        // غيرَ مؤهَّلٍ دائماً ولا يُعرَض عليه شيء.** (قِيس: عمرُ الموضع
        // ٩٩٢٠ ثانية وطابورُ العروض فارغ.)
        //
        // ══════════════════════════════════════════════════════════════
        // **ونموذجٌ موسومٌ `@Serializable` — لا خريطةٌ ولا `JsonObject`**
        // ══════════════════════════════════════════════════════════════
        //
        // **و`ApiClient.call` تأخذ الجسمَ `Any?`** — فلا نوعَ يُمرَّر معه،
        // **ويستنبط Ktor المُسلسِلَ من صنفِ زمنِ التشغيل.**
        //
        // **فسقطت خريطةُ الأنواع المختلطة** أوّلاً، **ثمّ سقط
        // `JsonObject`** ثانياً (قِيس ٢٠٢٦-٠٩-٢٩):
        //
        //	SerializationException: Serializer for class 'JsonLiteral'
        //	is not found.
        //
        // **لأنّ عناصرَها أصنافٌ داخليّةٌ في المكتبة** لا مُسلسِلَ لها
        // بالاسم. **والصنفُ الموسومُ وحدَه يجد مُسلسِلَه في زمن التشغيل** —
        // وهو ما تفعله بقيّةُ نداءات هذا الملفّ (`ReportInput`،
        // `TrackPoint`)، **فيُتَّبع ما ثبت لا ما يُظنّ.**
        //
        // **والفارغُ لا يُكتب**: `explicitNulls = false` في `ApiClient`.
        val body = LocationBody(
            lat = lat, lng = lng, mocked = mocked,
            speedMps = speedMps, accuracyM = accuracyM, bearingDeg = bearingDeg,
            recordedAt = recordedAt,
        )
        // **ومعه ساعةُ الجهاز** — فيصحّح المحرّكُ وقتَ هاتفٍ ساعتُه خاطئة (`DEVICE_TIME_HEADER`).
        api.call<Ack>("/api/v1/driver/location", HttpMethod.Post, body, deviceTime = true)
    }

    /**
     * **جسمُ نداء الموضع** — انظر الشرحَ في [sendLocation].
     *
     * **وأسماءُ الحقول كما يقرؤها المحرّك** (`driver_location.go`)، **والفارغُ
     * يُحذَف** لا يُرسَل صفراً: **صفرُ اتّجاهٍ يوجّه الواقفَ شمالاً، وصفرُ
     * `mocked` ادّعاءُ صدقٍ لم يُفحَص.**
     */
    /** **جسمُ «سلّمت البضاعة»** — الموضعُ اختياريّ. */
    @Serializable
    private data class HandedBody(
        val lat: Double? = null,
        val lng: Double? = null,
    )

    /** **جسمُ الطارئ** — انظر [emergency]: لا `buildJsonObject` في النسخة المضغوطة. */
    @Serializable
    private data class EmergencyBody(
        val lat: Double? = null,
        val lng: Double? = null,
        val note: String = "",
    )

    /** **جسمُ مطابقة الطريق** — لا خريطةَ مختلطة. */
    @Serializable
    private data class CorrelationBody(
        @SerialName("route_id") val routeId: String,
        val fixes: List<CorrelationFix>,
    )

    /** **جسمُ دفعة المواضع** — لا قائمةَ داخلَ خريطة. */
    @Serializable
    private data class BatchBody(val points: List<TrackPoint>)

    @Serializable
    private data class LocationBody(
        val lat: Double,
        val lng: Double,
        val mocked: Boolean? = null,
        @SerialName("speed_mps") val speedMps: Double? = null,
        @SerialName("accuracy_m") val accuracyM: Double? = null,
        @SerialName("bearing_deg") val bearingDeg: Double? = null,
        @SerialName("recorded_at") val recordedAt: String? = null,
    )

    /**
     * **يرسل ما تجمّع حين انقطعت الشبكة — دفعة واحدة.**
     *
     * **ولا تُرسل نقطة نقطة**: مئة نقطة مئة نداء، **وحزمة السائق تُدفع
     * من جيبه.** والحجمُ المعتادُ في المحرّك مئتان — **فالطابورُ يُرسَل أجزاءً لا تزيد عليها**
     * (`BATCH_MAX_POINTS`، 0.9.0).
     */
    suspend fun sendBatch(points: List<TrackPoint>) {
        api.call<Ack>(
            "/api/v1/driver/location/batch",
            HttpMethod.Post,
            // **وقائمةُ أصنافٍ داخلَ خريطةٍ تُخمَّن في زمن التشغيل** — صنفٌ موسومٌ لا تخمين.
            BatchBody(points = points),
            // **وساعةُ الجهاز لحظةَ الإرسال** — أوقاتُ الطابور من الساعة نفسِها فتُصحَّح معاً.
            deviceTime = true,
        )
    }

    companion object {
        /** **أكثرُ ما يُرسَل في نداء دفعةٍ واحد** — الحجمُ المعتادُ في المحرّك (`maxBatchPoints`). */
        const val BATCH_MAX_POINTS = 200
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **صورة التسليم — بضغطتين لا أكثر**
     * ══════════════════════════════════════════════════════════════════
     *
     * **وأهمّها الإحداثيات لا الصورة**: صورة بابٍ قد تكون لأيّ باب،
     * **والنقطة تقول أين وقف حين صوّر.**
     *
     * **والمحرّك يمنع «سُلّم» بلا إثبات** حين يُفعَّل الإعداد
     * (`drivers.require_delivery_photo`) — **والحارس فيه لا في الشاشة**:
     * زرّ يُخفى يُلتفّ عليه.
     */
    suspend fun sendProof(
        orderId: String,
        jpeg: ByteArray,
        lat: Double?,
        lng: Double?,
        /**
         * **أمزيَّفٌ موضعُ التسليم؟** — انظر `TrackPoint.mocked`.
         *
         * **والصورةُ تُرفع على كلّ حال** — هي وقعت وقد تكون صادقة،
         * **والموضعُ وحدَه كذب.** فيُرفع الإثباتُ موسوماً، ويرفض
         * المحرّكُ النقطةَ فلا تُقاس منها مسافة.
         */
        mocked: Boolean = false,
        /**
         * **دقّةُ الجوال لحظتَها** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — يضيفها المحرّكُ هامشاً فوق حدّ
         * المسافة (سقفُه ٥٠ م). **وفارغةٌ لا تُرسل** — فيُقاس بالحدّ وحدَه.
         */
        accuracyM: Float? = null,
    ) {
        api.upload(
            "/api/v1/driver/orders/" + orderId + "/proof",
            fileName = "proof.jpg",
            bytes = jpeg,
            fields = buildMap {
                if (lat != null && lng != null) {
                    put("lat", lat.toString())
                    put("lng", lng.toString())
                }
                if (mocked) put("mocked", "true")
                if (accuracyM != null && accuracyM > 0f) put("accuracy", accuracyM.toString())
            },
        )
    }

    // **ولا تخطٍّ للسائق** (قرارُ المالك ٢٠٢٦-٠٩-٢٧): التخطّي إذنُ عملياتٍ
    // مُخوَّلٌ على المسار الإداريّ، لا كلمةُ سائق — فحُذف `skipProof`.

    /**
     * ══════════════════════════════════════════════════════════════════
     * **توثيق ما اتُّفق عليه في الطلب الخاصّ**
     * ══════════════════════════════════════════════════════════════════
     *
     * (البند التاسع في قائمة المالك ٢٠٢٦-٠٨-١٢.)
     *
     * **وثمن البضاعة اختياريّ**: قد تكون أمانةً لا ثمن لها — **فأجرة
     * التوصيل وحدَها.** ومن ألزم بثمنٍ في كلّ طلب **جعل السائق يكتب
     * رقما من رأسه** ليمضي.
     *
     * **والمنصّة توثّق ولا تحاسب**: السائق يدفع من جيبه ويستردّ عند
     * التسليم. **والتوثيق هو ما يُرجع إليه** يوم يختلفان.
     */
    suspend fun agree(
        orderId: String,
        goodsAmount: Double,
        fee: Long,
        step: String = "",
        goodsCurrency: String = "SYP",
    ) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/agree",
            HttpMethod.Post,
            AgreeBody(goodsAmount, fee, step, goodsCurrency),
        )
    }

    /**
     * **«إحضار»: ما دفعه بمكان الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٦) — والمتجرُ يوافق قبل «استلمت».
     * **ويُعاد بعد رفضٍ** بمبلغٍ جديد.
     *
     * **والمبلغُ بعملة الطلب كما يُقرأ** (قرارُ المالك ٢٠٢٦-١٠-٢٠): ١٣٫٢٥ للدولار و٢١٠٠٠ لليرة —
     * **لا سنتات**: الخادمُ يحوّل بنفسه.
     */
    suspend fun fetchAmount(orderId: String, amount: Double, currency: String? = null) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/fetch-amount",
            HttpMethod.Post,
            FetchAmountBody(amount, currency),
        )
    }

    /**
     * **طلب تعديل من الكابتن** (قرار المالك ٢٠٢٦-١١-١٠) — بالطلب العادي، والمكتب يوافق أو يرفض.
     * **ومفتاح المحاولة نفسه يُعاد** حين يضيع الردّ — فلا ينبعت الطلب مرّتين.
     */
    suspend fun editRequest(orderId: String, body: EditRequestBody, idempotencyKey: String? = null): com.rahalgo.shared.model.DriverEditRequest? =
        api.call<com.rahalgo.shared.model.DriverEditRequestReply>(
            "/api/v1/driver/orders/" + orderId + "/edit-request",
            HttpMethod.Post,
            body,
            idempotencyKey = idempotencyKey,
        ).request

    /** **آخر طلب تعديل بعته على هالطلب** — و`null`: ما في. */
    suspend fun editRequestStatus(orderId: String): com.rahalgo.shared.model.DriverEditRequest? =
        api.call<com.rahalgo.shared.model.DriverEditRequestReply>(
            "/api/v1/driver/orders/" + orderId + "/edit-request",
        ).request

    /**
     * **الكابتن يسحب طلب التعديل المعلّق** (قرار المالك ٢٠٢٦-١١-١٠) — فيقدر يسلّم أو يبعت غيره.
     * وإعادة النداء بعد ضياع الردّ نجاح.
     */
    suspend fun withdrawEditRequest(orderId: String, requestId: String) {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/edit-request/withdraw",
            HttpMethod.Post,
            WithdrawEditBody(requestId),
        )
    }

    /**
     * **«اطلب تعديل الأجرة» لطلب الواتساب** (قرار المالك ٢٠٢٦-١١-١٨) — الأجرة الجديدة بالليرة والسبب،
     * والإدارة توافق. طلب جديد بيحلّ محل المعلّق.
     */
    suspend fun feeRequest(orderId: String, fee: Long, reason: String): com.rahalgo.shared.model.DriverFeeRequest? =
        api.call<com.rahalgo.shared.model.DriverFeeRequestReply>(
            "/api/v1/driver/orders/" + orderId + "/fee-request",
            HttpMethod.Post,
            FeeRequestBody(fee, reason),
        ).request

    /** **آخر طلب أجرة بعته على هالطلب** — و`null`: ما في. */
    suspend fun feeRequestStatus(orderId: String): com.rahalgo.shared.model.DriverFeeRequest? =
        api.call<com.rahalgo.shared.model.DriverFeeRequestReply>(
            "/api/v1/driver/orders/" + orderId + "/fee-request",
        ).request

    @kotlinx.serialization.Serializable
    private data class FeeRequestBody(val fee: Long, val reason: String)

    /** **دورةُ قبض المستحقّات** (قرارُ المالك ٢٠٢٦-١٢-٠٧). */
    suspend fun payoutCycle(): com.rahalgo.shared.model.PayoutCycle = api.call("/api/v1/driver/payout-cycle")

    suspend fun setPayoutCycle(cycle: String) {
        api.call<Ack>("/api/v1/driver/payout-cycle", HttpMethod.Put, PayoutCycleBody(cycle))
    }

    @kotlinx.serialization.Serializable
    private data class PayoutCycleBody(val cycle: String)

    /** **«صاروا طلبين»** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — يروح للإدارة، والأجرة ما بتزيد لحتى توافق. */
    suspend fun requestSplit(orderId: String) {
        api.call<Ack>("/api/v1/driver/orders/" + orderId + "/split", HttpMethod.Post, null)
    }

    /** **«رجع طلب واحد»** — بيسحب الطلب المنتظر، أو بيرجّع الأجرة فوراً. */
    suspend fun undoSplit(orderId: String) {
        api.call<Ack>("/api/v1/driver/orders/" + orderId + "/split", HttpMethod.Delete, null)
    }

    @kotlinx.serialization.Serializable
    private data class WithdrawEditBody(@kotlinx.serialization.SerialName("request_id") val requestId: String)

    /** **جسم طلب التعديل** — `qty` بالسطر كم قطعة بتنشال (صفر = السطر كلّه)، و`price` سعر الوحدة بالليرة. */
    @kotlinx.serialization.Serializable
    data class EditRequestBody(
        val lines: List<EditLineBody> = emptyList(),
        val adds: List<EditAddBody> = emptyList(),
        val note: String = "",
    )

    @kotlinx.serialization.Serializable
    data class EditLineBody(
        @kotlinx.serialization.SerialName("item_id") val itemId: String,
        val action: String,
        val qty: Int,
    )

    @kotlinx.serialization.Serializable
    data class EditAddBody(
        val name: String,
        val qty: Int,
        val price: Long,
        /** **المتجر اللي جاب منه الصنف** — لطلب بأكثر من متجر وحده؛ وفاضي: متجر الطلب الرئيسي. */
        @kotlinx.serialization.SerialName("merchant_id") val merchantId: String? = null,
        /** **سعرُ القطعة بالدولار (سنتات)** — الخادمُ يحوّله بسعر صرف المتجر لأقرب ٥ (٢٠٢٦-١١-١٢). */
        @kotlinx.serialization.SerialName("price_usd") val priceUsd: Long? = null,
    )

    /** `currency` لطلب الواتساب وحده (٢٠٢٦-١١-٠٩) — وغيرُه يتجاهله الخادمُ ويُبقي عملةَ المتجر. */
    @kotlinx.serialization.Serializable
    private data class FetchAmountBody(val amount: Double, val currency: String? = null)

    /**
     * **جسمُ التوثيق — صنفٌ موسوم** (الخطوةُ نصٌّ والمبلغان أرقام: خريطةٌ مختلطةٌ تسقط في النسخة
     * المضغوطة، `RequestBodyGuardTest`). و`step`: `fee` ثمّ `goods` (قرارُ المالك ٢٠٢٦-١٠-٠٣).
     */
    /**
     * **بعد الاستلام: طلب تعديل ثمن البضاعة** (قرار المالك ٢٠٢٦-١١-٠٦) — بالمشتريات، والسبب
     * إلزامي. **والزبون يوافق أو يرفض**، والتسليم موقوف لحد ما يرد.
     */
    suspend fun priceRequest(orderId: String, goodsAmount: Double, reason: String, goodsCurrency: String = "SYP") {
        api.call<Ack>(
            "/api/v1/driver/orders/" + orderId + "/price-request",
            HttpMethod.Post,
            PriceRequestBody(goodsAmount, reason, goodsCurrency),
        )
    }

    @kotlinx.serialization.Serializable
    private data class PriceRequestBody(
        @kotlinx.serialization.SerialName("goods_amount")
        @kotlinx.serialization.Serializable(with = WholeOrDecimalSerializer::class)
        val goodsAmount: Double,
        val reason: String,
        @kotlinx.serialization.SerialName("goods_currency") val goodsCurrency: String = "SYP",
    )

    @kotlinx.serialization.Serializable
    private data class AgreeBody(
        @kotlinx.serialization.SerialName("goods_amount")
        @kotlinx.serialization.Serializable(with = WholeOrDecimalSerializer::class)
        val goodsAmount: Double,
        val fee: Long,
        val step: String,
        @kotlinx.serialization.SerialName("goods_currency") val goodsCurrency: String = "SYP",
    )

    /**
     * **رقمٌ صحيحٌ إن كان صحيحاً وعشريٌّ إن لم يكن** (٢٠٢٦-١١-٠٩) — فثمنُ الليرة يصل `12000` لا `12000.0`
     * كما كان، والدولارُ يصل `12.5`.
     */
    internal object WholeOrDecimalSerializer : kotlinx.serialization.KSerializer<Double> {
        override val descriptor = kotlinx.serialization.descriptors.PrimitiveSerialDescriptor(
            "WholeOrDecimal",
            kotlinx.serialization.descriptors.PrimitiveKind.DOUBLE,
        )

        override fun serialize(encoder: kotlinx.serialization.encoding.Encoder, value: Double) {
            if (value % 1.0 == 0.0 && kotlin.math.abs(value) < 1e15) encoder.encodeLong(value.toLong())
            else encoder.encodeDouble(value)
        }

        override fun deserialize(decoder: kotlinx.serialization.encoding.Decoder): Double = decoder.decodeDouble()
    }

    /**
     * يفتح الوردية أو يغلقها.
     *
     * **والنتيجة تُقرأ من المحرّك لا تُفترض**: قد يرفض الفتح (نقد فوق
     * السقف مثلا)، **ومن بدّل الزرّ قبل الجواب** أرى صاحبه «متاح» وهو
     * ليس كذلك — فينتظر طلبا لا يأتي.
     */
    suspend fun setShift(on: Boolean, odometerId: String? = null, via: String? = null): Boolean =
        api.call<ShiftResult>(
            "/api/v1/driver/shift",
            HttpMethod.Post,
            // **صنفٌ موسوم لا `mapOf` مختلط** — نصٌّ ومنطقيٌّ في خريطةٍ واحدة لا يُسلسَل في
            // النسخة المضغوطة (`RequestBodyGuardTest`). والفارغُ لا يُرسَل (`explicitNulls`).
            // **و`odometer_capable` دائماً**: هذا التطبيقُ فيه ورقةُ العدّاد — فيُطبَّق عليه «إلزامي».
            ShiftBody(on, odometerId, via, odometerCapable = true),
        ).onShift ?: on

    /** **حالُ القفل وآخرُ طلبٍ** (`GET driver/shift/close-request`، قرارُ المالك ٢٠٢٦-١٢-٠١). */
    suspend fun shiftCloseState(): com.rahalgo.shared.model.ShiftCloseState =
        api.call("/api/v1/driver/shift/close-request")

    /** **يرسل طلبَ سكّر للإدارة** — السببُ ٢–٥٠٠ حرف، والمعلّقُ يرجع نفسَه. */
    suspend fun sendShiftCloseRequest(reason: String): com.rahalgo.shared.model.ShiftCloseRequest? =
        api.call<com.rahalgo.shared.model.ShiftCloseState>(
            "/api/v1/driver/shift/close-request", HttpMethod.Post, mapOf("reason" to reason),
        ).request

    /** **يلغي طلبَه المعلّق.** */
    suspend fun cancelShiftCloseRequest() {
        api.call<Ack>("/api/v1/driver/shift/close-request", HttpMethod.Delete, null)
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **قراءةُ العدّاد — صورةٌ ورقم** (قرارُ المالك ٢٠٢٦-١١-٠٥)
     * ══════════════════════════════════════════════════════════════════
     *
     * «عند فتح الدوام وعند إغلاقه يصوّر العدّاد ويكتب الرقم.» **الرقمُ عليه الحساب والصورةُ
     * دليلُه** — **ولا موقعَ معهما**: صورةُ الفتح تُؤخذ والدوامُ مسكَّر، ونصُّ الخصوصيّة يَعِد
     * بالموقع ما دامت الورديّةُ مفتوحة وحدَها. وتُرفع قبل `setShift`، **ومعرّفُها يُرسل معه**
     * فيُربط بالدوام.
     *
     * `km` نصٌّ كما كتبه (بعد `OdometerInput`) — والمحرّكُ يقرؤه ويحكم. و`confirm` لقفزةٍ
     * كبيرةٍ أكّدها السائقُ بعد سؤاله.
     */
    suspend fun sendOdometer(
        jpeg: ByteArray,
        km: String,
        phase: String,
        confirm: Boolean = false,
        // **«بدّلت الدرّاجة / العدّاد»** (٢٠٢٦-١١-٠٦) — يُقبل الرقمُ الأقلّ بهالعلامة وحدها.
        bikeChange: Boolean = false,
    ): OdometerReading {
        val raw = api.upload(
            "/api/v1/driver/odometer",
            fileName = "odometer.jpg",
            bytes = jpeg,
            fields = buildMap {
                put("km", km)
                put("phase", phase)
                if (confirm) put("confirm", "true")
                if (bikeChange) put("bike_change", "true")
            },
        )
        return api.json.decodeFromString<Envelope<OdometerReading>>(raw).data ?: OdometerReading()
    }
}

/** **جسمُ مفتاح الدوام** — والفارغان لا يُرسلان، فيبقى جسمُ النسخة القديمة `{"on":…}` كما هو. */
@Serializable
data class ShiftBody(
    val on: Boolean,
    @kotlinx.serialization.SerialName("odometer_id") val odometerId: String? = null,
    /** `logout` حين يُسكَّر الدوام بالخروج من التطبيق. */
    val via: String? = null,
    /**
     * **التطبيقُ فيه ورقةُ العدّاد** — منه وحدَه يُطبّق المحرّكُ «إلزامي»، لا من رقم النسخة
     * (تصليحٌ سريعٌ بلا الورقة قد يأخذ رقماً أكبر فينقفل على السائق دوامُه).
     */
    @kotlinx.serialization.SerialName("odometer_capable") val odometerCapable: Boolean? = null,
)

@Serializable
internal data class ShiftResult(
    @kotlinx.serialization.SerialName("on_shift") val onShift: Boolean? = null,
)

/** **ردُّ قراءة العدّاد** — معرّفُها يُرسل مع `setShift`. */
@Serializable
data class OdometerReading(
    val id: String = "",
    val km: Double = 0.0,
    /** ok · first · jump_confirmed */
    val check: String = "",
    /** **قُبلت تبديلاً** («بدّلت الدرّاجة»). */
    @kotlinx.serialization.SerialName("bike_change") val bikeChange: Boolean = false,
)

/** **ردُّ «اطلب موقع الزبون»** — كم بقي من الثلاث. */
@kotlinx.serialization.Serializable
data class LiveRequestResult(val remaining: Int = 0)

/** **جسمٌ مختلطُ الأنواع يحتاج صنفاً** — `mapOf` بنصٍّ ورقمٍ لا يُسلسَل (شُهد على الجهاز ٢٠٢٦-١٠-٢١). */
@Serializable
internal data class ClosureInput(val lat: Double, val lng: Double, val reason: String)

@Serializable
internal data class LandmarkInput(val name: String, val kind: String, val lat: Double, val lng: Double)

/**
 * **ردُّ «أضف معلم»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — انحسب ومعالمُه اليوم من المطلوب، **ونصُّ الخادم
 * يقولها** (`notice`). **وكلُّها بافتراضٍ** — فخادمٌ أقدمُ يردّ `{id, status}` وحدَهما فلا يسقط الفكّ.
 */
@Serializable
data class LandmarkResult(
    val id: Long = 0,
    val status: String = "",
    val counted: Boolean = false,
    val today: Int = 0,
    val quota: Int = 0,
    val notice: String = "",
)

/** **معالمُه اليوم** — `quota` صفرٌ: العدُّ مطفأ فلا سطر. */
@Serializable
data class LandmarkToday(val today: Int = 0, val quota: Int = 0)

/**
 * **ما قبضه السائق بشام كاش** (قرار المالك 2026-11-10) — العملة `SYP` أو `USD`، والمبلغ بالوحدة الكبرى
 * (150000 ليرة · 12.5 دولار). **قد يكون جزءاً** والباقي نقد.
 */
@Serializable
data class ShamcashPay(val currency: String, val amount: Double)

/** **جوابُ الكابتن عن عمولة المتجر** — `full`/`partial`/`refused`/`forgot`/`other_yes`/`other_no`، والمبلغُ بوحدة السؤال. */
@Serializable
data class CommissionAnswer(val answer: String, val amount: Long = 0)

/**
 * **جسمُ الانتقال** — صنفٌ موسوم لا خريطةٌ مختلطة (تسقط في النسخة المضغوطة).
 * **والحقول الاختياريّة تُحذف حين تغيب** فيبقى الجسم كما كان للتطبيق القديم والخادم.
 */
@Serializable
data class TransitionBody(
    val to: String,
    val reason: String,
    val note: String,
    @SerialName("delivery_code") val deliveryCode: String? = null,
    val stop: String? = null,
    val shamcash: ShamcashPay? = null,
    @SerialName("store_commission") val storeCommission: CommissionAnswer? = null,
)

fun transitionBody(
    to: String,
    reason: String = "",
    note: String = "",
    deliveryCode: String = "",
    stop: String? = null,
    shamcash: ShamcashPay? = null,
    storeCommission: CommissionAnswer? = null,
) = TransitionBody(to, reason, note, deliveryCode.ifEmpty { null }, stop, shamcash, storeCommission)
