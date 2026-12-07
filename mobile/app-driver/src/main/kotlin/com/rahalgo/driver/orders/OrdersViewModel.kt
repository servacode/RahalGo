package com.rahalgo.driver.orders

import com.rahalgo.driver.trip.toBody
import android.app.Application
import com.rahalgo.ui.apiError
import android.os.SystemClock
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.rahalgo.driver.R
import com.rahalgo.driver.data.Backend
import com.rahalgo.ui.Refresh
import kotlinx.coroutines.flow.drop
import com.rahalgo.ui.LastPoint
import com.rahalgo.driver.location.LocationPermission
import com.rahalgo.driver.trip.ChatState
import com.rahalgo.driver.trip.Stop
import com.rahalgo.driver.trip.TripState
import com.rahalgo.shared.model.DriverOrder
import com.rahalgo.shared.model.OrderRoute
import com.rahalgo.driver.trip.TripStep
import org.maplibre.android.geometry.LatLng
import com.rahalgo.shared.net.ApiClient
import io.ktor.client.plugins.HttpRequestTimeoutException
import java.io.IOException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock

/**
 * ══════════════════════════════════════════════════════════════════════
 * **حال الطلبات**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **وثلاثة نداءات في واحد**: المعروض · ما في يده · وحال ورديّته. **وهي
 * تُقرأ معا** لأنّ قائمة عروض فارغة معناها مختلف تماما حسب الوردية:
 * **راكد، أو مغلق على نفسه.**
 */
class OrdersViewModel(app: Application) : AndroidViewModel(app) {

    private companion object {
        // ══════════════════════════════════════════════════════════════
        // **حدّ «وصلت» — خمسةَ عشرَ مترا**
        // ══════════════════════════════════════════════════════════════
        //
        // (قرار المالك ٢٠٢٦-٠٨-١٢: «ثمانون كثيرٌ جدّا… خمسةَ عشرَ
        //  ممتازة، المسافات في الرقّة قريبة، مدينةٌ صغيرة».)
        //
        // **وثمانون شارعٌ كامل** — يقف على إشارةٍ قربَ المتجر فيُعدّ
        // واصلا، **ووقتُ الوصول يدخل في حساب التأخّر.**
        //
        // # وخمسةَ عشرَ هو حدُّ الجهاز نفسِه
        //
        // **دقّةُ الـGPS في هاتفٍ بمدينةٍ خمسةَ عشرَ متراً في أحسن
        // حالاتها** — فهذا أضيقُ ما يمكن أن يُطلب **وهو لا يزال يعمل.**
        // **وما دونه حظّ**: يقف السائقُ ينتظر إعلاناً لا يأتي، **وميزةٌ
        // لا تعمل أسوأُ من ميزةٍ لا توجد.**
        //
        // **ومدينةٌ صغيرةٌ تحتمله**: بيوتُ الرقّة متلاصقة، **وخمسةٌ
        // وعشرون فيها قد تكون بيتَ الجار.**
        //
        // ══════════════════════════════════════════════════════════════
        // **ومصدرُه واحدٌ منذ ٢٠٢٦-٠٨-٢١ — البند ١٤**
        // ══════════════════════════════════════════════════════════════
        //
        // **ولا يجوز أن تقول الشاشةُ «قريب» عند خمسةَ عشرَ
        // ويقول الصوتُ «وصلت» عند مئة.** فالرقمُ هنا وهناك واحد.
        //
        // **والفرقُ في الشهادة لا في المسافة**: هذا **اقتراحٌ لا فعل**
        // (نصُّ الشاشة)، **ودعوى الصوت تحتاج قراءةً مقبولةً
        // وسماحاً مسقوفاً للدقّة** — انظر `BusinessArrival`.
        const val ARRIVAL_M = com.rahalgo.navigation.BusinessArrival.RADIUS_M.toFloat()

        /**
         * **نصفُ قطر «وصلت» للزرّ** — طلبُ المالك ٢٠٢٦-١٠-٠٢: «زرُّ وصلت المتجر لا يظهر
         * إلّا عند الوصول فعلاً، وبعد ٣٠ ثانيةً يتحوّل وحدَه كأنّه ضُغط».
         *
         * **وخمسون لا خمسةَ عشر**: دقّةُ الهاتف في السوق ١٠–٣٠م، **وزرٌّ لا يظهر
         * أمام باب المتجر أسوأُ من زرٍّ يظهر قبله ببيتين.**
         */
        const val ARRIVAL_SHOW_M = 50f

        /** **أبعدُ دبّوسٍ عن نهاية الطريق يُعدّ وصولاً عندها.** */
        const val ROUTE_END_ARRIVAL_M = 150f

        /** **وكم من نهاية الطريق يُعدّ وقوفاً عندها.** */
        const val ARRIVAL_AT_ROUTE_END_M = 30f

        /** **كم بين نظرةٍ وأخرى** — والوقوفُ يُقاس بالثواني لا بالنبضات. */
        const val ARRIVAL_TICK_MS = 2_000L

        /** **كم بين سؤالين حين تنقطع الوصلة.** */
        const val POLL_WHEN_DOWN_MS = 15_000L

        /**
         * **كم بين نظرتين إلى عمر موقع الزبون** (٢٠٢٦-١٠-١٦) — **فيشيخ في يد السائق ولو سكتت
         * الوصلة**: زبونٌ أطفأ هاتفَه لا يُقاد إليه بعد دقيقتين.
         */
        const val LIVE_TICK_MS = 10_000L

        /** **آخرُ ٣٠٠ م من الباب: قراءةٌ كلَّ ٣٫٥ ثانية** (٢٠٢٦-١٢-٠٢) — انظر `watchLastMeters`. */
        const val LAST_METERS_TICK_MS = 3_500L
        const val LAST_METERS_FAST_M = 300f

        /**
         * **كم يتحرّك الزبونُ قبل أن يُعاد حسابُ الطريق إليه** — بالمتر.
         *
         * **ونقطةٌ كلَّ عشر ثوانٍ لا تعني طريقاً كلَّ عشر ثوان**: رجفةُ قمرٍ أو خطواتٌ في
         * بيته تُبقي الطريقَ كما هو، **وطريقٌ يُعاد بلا سببٍ يُعيد تعليماتِ الصوت من أوّلها.**
         */
        const val LIVE_REANCHOR_M = 50f

        /** **كم يقف حتّى يُعدّ واصلا** — (قرارُ المالك ٢٠٢٦-١٠-٠٦: «نزّلها لـ١٥ ثانية»؛ كانت ٣٠). */
        const val ARRIVAL_HOLD_MS = 15_000L

        /** **علامةُ نهاية مشوار الإرجاع** في مراقب الوصول — ليست حالةً في المحرّك. */
        private const val RETURN_DONE = "goods_handed"
    }


    var state by mutableStateOf(OrdersState())
        private set

    // ══════════════════════════════════════════════════════════════════
    // **وما يقرؤه `init` يُعلَن قبله**
    // ══════════════════════════════════════════════════════════════════
    //
    // **وخصائصُ `by mutableStateOf` تُهيَّأ بترتيب كتابتها**: و`init`
    // ينادي `refresh()` **فيقرأ خاصّيّةً لم تُهيَّأ بعد** — ويسقط
    // التطبيق عند الإقلاع بـ`NullPointerException`، **لا عند الاستعمال
    // فيُعرف سببُه.** (وقع ٢٠٢٦-٠٨-١٢ حين صار `load()` يقرأ `openId`.)
    //
    // **والمترجم لا يمسكها**: النوعُ غيرُ فارغٍ في التوقيع، **والفراغ
    // يقع في الزمن لا في النوع.**

    /**
     * **الطلب المفتوح** — وفارغ يعني القائمة معروضة.
     *
     * **ويُحدَّث من القائمة نفسها** بعد كلّ خطوة — فلا نسختان لطلب
     * واحد تفترقان.
     */
    var openId by mutableStateOf<String?>(null)
        private set

    /** **كم رسالةً تنتظره في حديث طلبه** — وصفرٌ يعني لا شارة. */
    var chatUnread by mutableStateOf(0)
        private set

    // ══════════════════════════════════════════════════════════════════
    // **مسارُ الطرف الحاليّ** — بالشوارع لا بالهواء
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢.)
    //
    // **وفارغٌ يعني «لا مسار»**: محرّكُ المسارات قد ينام، **والخريطة
    // ترسم خطَّها المستقيم كما كانت** ولا تقف.
    var route by mutableStateOf<OrderRoute?>(null)

    // ══════════════════════════════════════════════════════════════════
    // **اختيارُ المسار — إغلاقُ واجهة ٧، ٢٠٢٦-٠٨-٢١**
    // ══════════════════════════════════════════════════════════════════
    //
    // **والحالُ هنا لا في الشاشة** (البند ١٢): «تبقى في ViewModel، لا في
    // local Composable state الذي يضيع بالتدوير». **والسائقُ يدير جهازَه
    // في الحامل وهو يقود.**

    /** **الخياراتُ المجلوبة** — أو `null` إن لم تُطلب أو سقط الجلب. */
    var routeChoices by mutableStateOf<com.rahalgo.navigation.RouteChoices?>(null)
        private set

    /** **المعايَنُ الآن** — بصريٌّ محضٌ لا ملاحة (البند ١٣). */
    var choicePreview by mutableStateOf<String?>(null)
        private set

    /** **وقد بطل المسارُ المعايَن** — يُعرض إشعارٌ قصير (البند ١٩). */
    var choiceStale by mutableStateOf(false)
        private set

    /**
     * **مسارٌ اعتُمد وينتظر التسليم** — البند ١٧.
     *
     * **ولا يُسلَّم من هنا**: `NavigationSession` تعيش في الشاشة.
     * **فيُوضع هنا بعد الفحص**، والشاشةُ تسلّمه ثمّ تُخليه.
     *
     * **والترتيبُ محفوظ** (البند ١٨): **فحصٌ ثمّ تسليمٌ ثمّ تعكس
     * الواجهة** — ولا تفاؤلَ يسبق الفحص.
     */
    var committedRoute by mutableStateOf<com.rahalgo.navigation.NavRoute?>(null)
        private set

    /** **متى جُلبت** — به يُقاس العمر. */
    private var choicesAtMs = 0L

    /** **وجهةُ الجلبة** — فلا تُخلط بجلبةٍ لوجهةٍ أخرى (البند ٢٢). */
    private var choicesTarget: com.rahalgo.navigation.RouteTarget? = null

    // ══════════════════════════════════════════════════════════════════
    // **حارسُ النشر — إغلاقُ صحّة الواجهة، ٢٠٢٦-٠٨-٢١**
    // ══════════════════════════════════════════════════════════════════
    //
    // **أمرُ المالك نصّاً**: «أريد حماية صريحة، لا الاعتماد فقط على
    // validation عند Confirm».
    //
    // **والسباقُ حقيقيّ**: طلبٌ إلى المتجر ينطلق، ثمّ يُستلم الطلب،
    // **ثمّ يصل ردُّ الأوّل متأخّراً** — فيعود خطٌّ إلى متجرٍ فارقه
    // السائق. **والفحصُ عند الاعتماد لا يمنع رسمَ الخطّ.**

    /** **تسلسلُ الطلبات** — الأحدثُ وحدَه يُنشَر (البند ٢). */
    private var altSeq = 0L

    /**
     * **مهمّةُ الجلب الحاليّة** — تُلغى عند إطلاق جديدة.
     *
     * **والإلغاءُ وحدَه ليس حمايةً** (البند ٤): **لا يصل الخادمَ**،
     * **وقد يكون الردُّ في الطريق.** فالتسلسلُ يبقى حارساً فوقه.
     */
    private var altJob: kotlinx.coroutines.Job? = null

    /** **سببُ آخرِ تركيبٍ للمسار** — البنود ٦ و٧ و٩. */
    var lastInstallReason by mutableStateOf(
        com.rahalgo.navigation.RouteInstallReason.INITIAL,
    )
        private set

    /** **آخرُ رفضٍ لردٍّ** — للتشخيص لا للعرض (البند ٣). */
    var lastGateReject by mutableStateOf(
        com.rahalgo.navigation.RouteChoiceGate.Reject.NONE,
    )
        private set

    private val backend = Backend.of(getApplication())

    // ══════════════════════════════════════════════════════════════════
    // **وصلةُ الدورة بالمحرّك — وموضعُها فوقَ `init` قصداً**
    // ══════════════════════════════════════════════════════════════════
    //
    // **الوجهُ الوحيدُ الذي يُزيَّف في الاختبار.** **ولا تُزيَّف
    // الشبكةُ بل العقد** — **ومزيِّفٌ على مستوى HTTP يمسك الترميزَ ولا
    // يمسك الترتيب**، وهو ما نحرسه.
    //
    // # وموضعُها ليس تجميلاً — وقع الانهيارُ مرّتين
    //
    // **رآه المالكُ على شاشته** (٢٠٢٦-٠٨-٢٣): «تعذّر إتمام الطلب
    // (NullPointerException)»، **ثمّ انهيارٌ كاملٌ عند الإقلاع.**
    //
    // **وكوتلن يهيّئ الخصائصَ بترتيب كتابتها**: `init` ينادي التحديثَ
    // **وهذه كانت مكتوبةً بعده بمئةٍ وأربعين سطراً** — فتُقرأ فارغة.
    //
    // **و`by lazy` لم تُصلحها** — **كائنُ الكسل نفسُه يُهيَّأ بترتيب
    // الكتابة**، فيبقى فارغاً حين يُسأل. **فالموضعُ هو الحلّ لا
    // الحيلة.**
    //
    // # ولم يمسكه اختبارٌ ولا مترجم
    //
    // **الاختباراتُ تنادي `loadOnce` بمزيِّفٍ تصنعه هي** — فلا تمرّ
    // بترتيب تهيئة الصنف أصلاً. **والدرسُ أنّ اختبارَ الدالّة الصافية
    // لا يختبر توصيلَها**، وأنّ الجهازَ يبقى الحكمَ الأخير.
    private val feed = object : OrdersFeed {
        override suspend fun queue() = backend.driver.queue()
        override suspend fun orders() = backend.driver.orders()
        override suspend fun me() = backend.driver.me()

        // **ويُطلب معرّفُ المسار ضمنَ النداء القائم** — المرحلة ٨ب،
        // البند ٣: لا بنداءٍ ثانٍ.
        override suspend fun route(orderId: String): com.rahalgo.shared.model.OrderRoute {
            // **ولا يُطلب طريقٌ نملكه** (قِيس: ثلاثةُ طلباتٍ في ثانيةٍ عند القبول —
            // `NAVIGATION-BASELINE.md` ١). **والقائمةُ لا تستبدل طريقَ الساق نفسِها**
            // (`keepRoute`)، فطلبُه كلَّ تحديثٍ شبكةٌ تُرمى.
            val have = route
            val leg = routeLeg
            if (have != null && leg != null && leg.startsWith("$orderId:") && leg == legOf(state.mine)) {
                return have
            }
            val t0 = android.os.SystemClock.elapsedRealtime()
            // **والأصلُ موضعُ السائق لا ما في الخادم** (فحصُ الملاحة ١.٣ و١.٥): بلاه
            // يأخذ الخادمُ `last_location` القديم قبل الاستلام، **ويبدأ من المتجر بعده.**
            val here = routeOrigin()
            val r = backend.driver.route(
                orderId, lat = here?.first, lng = here?.second, correlation = true,
                heading = routeHeading(),
            )
            Log.i(
                "RahalGo/perf",
                "route reply ${android.os.SystemClock.elapsedRealtime() - t0}ms available=${r.available}",
            )
            return r
        }
    }


    // ══════════════════════════════════════════════════════════════════
    // **الرحلةُ بلا إنترنت** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — انظر `TripStore` و`StepQueue`
    // ══════════════════════════════════════════════════════════════════

    private val dataDir: java.io.File get() = getApplication<Application>().filesDir

    /** **خطواتٌ تنتظر الشبكة** — تُقرأ من القرص عند الإقلاع، وتُرسَل بترتيبها حين تعود. */
    var pending by mutableStateOf(StepQueue.read(getApplication<Application>().filesDir))
        private set

    private val pendingLock = kotlinx.coroutines.sync.Mutex()

    /** **كاتبٌ واحدٌ للقرص** — فلا تتسابق كتابتان على ملفٍّ واحد. */
    private val diskWriter = kotlinx.coroutines.Dispatchers.IO.limitedParallelism(1)

    /** **آخرُ ما كُتب بلا وقته** — فلا يُكتب الملفُّ نفسُه كلَّ عشر ثوان. */
    private var savedBody: String? = null
    private var savedAtMs = 0L

    /** **جُرّبت الاستعادةُ مرّةً** — عند أوّل قراءةٍ فاشلةٍ بعد الإقلاع وحدَها. */
    private var restoreTried = false

    init {
        refresh()
        // **وعودةُ الشبكة تُرسل ما انتظر** — لا ينتظر نبضةَ الخمسَ عشرةَ ثانية.
        viewModelScope.launch {
            androidx.compose.runtime.snapshotFlow { com.rahalgo.ui.Net.online }.drop(1).collect { up ->
                if (up) refresh()
            }
        }
        // ══════════════════════════════════════════════════════════════
        // **والقائمة تتحدّث بنفسها**
        // ══════════════════════════════════════════════════════════════
        //
        // (البند الثالث في قائمة المالك ٢٠٢٦-٠٨-١٢: «القائمة تتحدّث
        //  لحالها» — وكان يلزم أن يخرج من التبويب ويعود.)
        //
        // **والإشارة بلا حمولة**: يقول المحرّك «تغيّر شيء»، **وما يراه
        // هذا السائق تقرّره نقطة الطابور** بحسب ورديّته ونمط التوزيع.
        watchArrival()
        pollWhileDown()
        watchLive()
        watchLastMeters()
        // **وفتحُ الورديّة يُعيد قراءةَ الطابور** — انظر `QueuePulse`.
        viewModelScope.launch { QueuePulse.flow.collect { refresh() } }
        // **والإشعارُ يُجدّد الرحلةَ والطابور** (٢٠٢٦-١٠-٠٦) — كانت النبضةُ تُجدّد الشاشاتِ الأخرى
        // وحدَها، **فعرضٌ جديدٌ وصل إشعارُه والوصلةُ منقطعةٌ لا يظهر حتّى السؤال التالي.**
        // **وما جاء من الوصلة نفسِها قبل لحظةٍ لا يُعاد.**
        viewModelScope.launch {
            Refresh.tick.drop(1).collect {
                if (android.os.SystemClock.elapsedRealtime() - lastLiveAt > 1_500) {
                    refresh()
                    if (chat != null) reloadChat()
                }
            }
        }
        backend.live.start(
            scope = viewModelScope,
            onState = { up ->
                Log.i("RahalGo/live", if (up) "الوصلة قامت" else "الوصلة انقطعت")
                liveUp = up
                // **وعودةُ الوصلة تُعيد القراءة** (فحصُ دورة السائق ٢٠٢٦-١٠-٠٢): ما وقع وهي
                // منقطعةٌ لم يصل — عرضٌ بخمسٍ وأربعين ثانيةً قد يفوت وإشعارُه وصل.
                if (up) {
                    lastLiveAt = android.os.SystemClock.elapsedRealtime()
                    refresh()
                    Refresh.bump()
                    if (chat != null) reloadChat()
                }
            },
            // **وموقعُ الزبون يُعيد الطلباتِ وحدَها** (٢٠٢٦-١٠-١٦) — يصل كلَّ عشر ثوانٍ،
            // **ومن أعاد به كلَّ الشاشات أيقظ الراديو بلا خبر.**
            onLight = { type ->
                when (type) {
                    "customer_live" -> {
                        lastLiveAt = android.os.SystemClock.elapsedRealtime()
                        refresh()
                        true
                    }
                    // **«عدّادُك زاد»** (كانسُ المسافات بعد كلّ طلبٍ ينتهي — ٢٠٢٦-١١-٠٥) يُعيد
                    // `driver/me` وحدَه: الطلباتُ لم تتغيّر، **فلا تُعاد الشاشاتُ كلُّها لأجله.**
                    "me" -> {
                        Refresh.bump()
                        true
                    }
                    else -> false
                }
            },
            onEvent = {
                lastLiveAt = android.os.SystemClock.elapsedRealtime()
                refresh()
                // **وما وصل الوصلةَ يُبَثّ للجميع** — (شكوى المالك
                // ٢٠٢٦-٠٨-١٣: «لا يحدث تحديثٌ لحظيٌّ تلقائيٌّ لكثيرٍ من
                // الأمور بالتطبيق»).
                //
                // **والوصلةُ واحدةٌ ويبدؤها هذا المحرّك** — فكان
                // يُنعش الطلباتِ وحدَها، **والرصيدُ والتقييمُ والورديّةُ
                // تبقى قديمةً حتّى يخرج من التبويب ويعود.**
                Refresh.bump()
                // **والحديثُ المفتوح يُعاد قراءته** — الإشارةُ تقول
                // «تغيّر شيء»، **ومن أعاد القائمة وحدَها** ترك صاحبَه
                // ينظر إلى حديثٍ لا يتحرّك وقد وصلته رسالة.
                if (chat != null) reloadChat()
            },
        )
    }

    /** **أقائمةٌ الوصلةُ الحيّة؟** — وبلاها يُسأل المحرّكُ بنفسه. */
    @Volatile private var liveUp = false

    /** **متى أعادت الوصلةُ القراءةَ آخرَ مرّة** — فلا تُعاد مرّتين لنبضةٍ واحدة. */
    @Volatile private var lastLiveAt = 0L

    /**
     * **وحين تنقطع الوصلةُ يُسأل المحرّكُ كلَّ خمسَ عشرةَ ثانية** — شبكةُ السوق تنقطع
     * كثيراً، **والوصلةُ وحدَها كانت مصدرَ كلِّ تحديث**: فإن انقطعت بقيت الشاشةُ قديمةً
     * حتّى يضغط السائقُ التبويب. (فحصُ دورة السائق ٢٠٢٦-١٠-٠٢.)
     */
    private fun pollWhileDown() {
        viewModelScope.launch {
            while (true) {
                delay(POLL_WHEN_DOWN_MS)
                if (!liveUp) {
                    refresh()
                    // **وتُجدَّد سائرُ الشاشات معها** (٢٠٢٦-١٠-٠٦) — الرصيدُ والسجلُّ والدردشات.
                    Refresh.bump()
                    if (chat != null) reloadChat()
                }
            }
        }
    }

    /**
     * **عاد التطبيقُ إلى الواجهة** — أو فُتح من إشعار. **يُقرأ من جديد**: ما فاته وهو
     * في الخلفية لا يصله إلّا هكذا.
     */
    fun onForeground() {
        refresh()
        Refresh.bump()
    }

    // ══════════════════════════════════════════════════════════════════
    // **والوصولُ يُعلن نفسَه — لا يُضغط**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢: «يكون ذكيّاً بمجرّد أن الموقع أصبح عند
    //  المتجر… في حال السائق توقّف بين الـ٣٠ والـ٦٠ ثانية».)
    //
    // **و«وصلت» حقيقةٌ يعرفها الجهازُ أدقَّ من ذاكرة سائقٍ يقود** —
    // وكلُّ ضغطةٍ تُرفع عنه ربحٌ خالص.
    //
    // # ولماذا وقوفٌ لا لمسةُ دائرة
    //
    // **الموضعُ ينطّ**: يمرّ بجانب المتجر وهو ذاهبٌ إلى غيره فيُسجَّل
    // «وصل» ولم يصل. **ووقتُ الوصول يدخل في حساب التأخّر والشكاوى** —
    // فلا يُكتب بقراءةٍ عابرة.
    //
    // **فثلاثون ثانيةً داخل الدائرة** — من وقف عندها وقف حقّا.
    //
    // # ولماذا هذه الخطوة وحدَها
    //
    // **«وصلت» لا مالَ فيها ولا إثبات** — أسوأُ ما يقع أن تتقدّم دقيقة.
    // **و«استلمت» و«سلّمت» فيهما مالٌ وذمّة** — فتبقيان بيده وحدَه.
    //
    // **والزرُّ باقٍ**: سوقٌ مسقوفٌ يُضعف الموضع، **ومن انتظر آليّةً لا
    // تأتي** وقف عند الباب لا يعرف ماذا يفعل.
    private var nearSince: Long = 0L

    private fun watchArrival() {
        viewModelScope.launch {
            while (true) {
                delay(ARRIVAL_TICK_MS)
                val order = state.mine.firstOrNull { it.id == openId }
                    ?: state.mine.firstOrNull()
                val to = when {
                    // **وطلبُ المحطّات: وصولٌ لكلّ محطّة** — الهدفُ أوّلُ محطّةٍ لم أصلها، ثمّ لا شيء حتّى تُستلم.
                    order != null && com.rahalgo.driver.trip.isMultiStop(order) &&
                        (order.status == "assigned" || order.status == "at_pickup") ->
                        if (com.rahalgo.driver.trip.currentStop(order)?.arrivedAt == null &&
                            com.rahalgo.driver.trip.currentStop(order) != null
                        ) "at_pickup" else null
                    order?.status == "assigned" -> "at_pickup"
                    order?.status == "on_the_way" -> "at_dropoff"
                    // **والإرجاعُ ينتهي بالوصول** (قرارُ المالك ٢٠٢٦-١٠-٠٦: «ما في تمّ التسليم… خلص
                    // يُعتبر الطلب منتهي») — يُسجَّل تسليمُ البضاعة عند المكتب وحدَه.
                    order != null && com.rahalgo.driver.trip.isReturnTrip(order) -> RETURN_DONE
                    else -> null
                }
                if (order == null || to == null || (order.kind == "custom" && to == "at_pickup") ||
                    near(LastPoint.value, order) != true
                ) {
                    nearSince = 0L
                    continue
                }
                val now = SystemClock.elapsedRealtime()
                if (nearSince == 0L) {
                    nearSince = now
                } else if (now - nearSince >= ARRIVAL_HOLD_MS) {
                    nearSince = 0L
                    Log.i("RahalGo/وصول", "وقوفٌ عند الوجهة — تُعلَن " + to)
                    if (to == RETURN_DONE) {
                        if (openId == null) openId = order.id
                        if (currentId() == order.id) handGoods()
                    } else {
                        step(to)
                    }
                }
            }
        }
    }

    override fun onCleared() {
        // **ولا تبقى وصلة بلا شاشة** — تستنزف البطارية وتوقظ الجهاز.
        backend.live.stop()
        // **وموتُ نموذج العرض هو مغادرةُ الرحلة حقّاً** — لا تبديلُ
        // تبويب. **ومحرّكُ موقعٍ يبقى بعده يستنزف بطّاريّةً في جيب.**
        if (navBuilt) closeNav()
        super.onCleared()
    }

    /** **أبُنيت الجلسةُ أصلاً؟** — فلا تُبنى لتُغلق. */
    private var navBuilt = false

    // ══════════════════════════════════════════════════════════════════
    // **ودورةٌ واحدةٌ في الطريق، لا ثلاث** (قِيس على الجهاز ٢٠٢٦-٠٩-٢٩)
    // ══════════════════════════════════════════════════════════════════
    //
    // **وقِيس عند قبول الطلب ١٢١٩**: ثلاثُ ردودِ مسارٍ في مئةٍ وثلاثين
    // ملّي (`route reply 536ms · 361ms · 581ms`) — **ثلاثُ دوراتٍ كاملةٍ
    // متوازية**، كلُّ واحدةٍ `queue`+`orders`+`me`+`route`: **اثنا عشرَ
    // نداءً حيث يكفي أربعة.**
    //
    // **ولها ثلاثةُ أبوابٍ تُنادى منها في اللحظة نفسِها**: القبولُ نفسُه،
    // والوصلةُ الحيّةُ تُبلّغ بالتبدّل، ونبضةُ الاستقصاء.
    //
    // **ولا تُهمَل طلبةُ تحديثٍ وصلت أثناء دورة**: الدورةُ الجارية قد
    // بدأت قبل الحدث فلا تحمله — **فتُعلَّم ويُعاد بعدها مرّةً واحدة.**
    // وذاك يمنع التكرارَ ولا يمنع الخبر.
    private var loadJob: kotlinx.coroutines.Job? = null
    private var loadAgain = false

    fun refresh() {
        if (loadJob?.isActive == true) {
            loadAgain = true
            return
        }
        loadJob = viewModelScope.launch {
            do {
                loadAgain = false
                load()
            } while (loadAgain)
        }
    }

    /**
     * **القراءة نفسها — وتُنتظَر.**
     *
     * **ومن قبِل طلبا يُنقل إلى رحلته فورا**، ولو نُقل قبل أن تصل
     * القائمة **لرأى شاشة رحلة فارغة لحظة** ثمّ امتلأت أمامه.
     */
    private suspend fun load() {
        // **وشارةُ الحديث تُقرأ مع كلّ تحديث** — والوصلةُ الحيّة تنادي
        // التحديث، **فما يصل يُرى في ثانيته لا في فتحةٍ تالية.**
        loadChatBadge()
        // **وما انتظر الشبكةَ يُرسَل قبل القراءة** — فلا تُعيد القراءةُ الشاشةَ خطوةً إلى الوراء.
        if (pending.isNotEmpty()) flushPending()
        // ══════════════════════════════════════════════════════════════
        // **والدورةُ نفسُها في `OrdersLoader` — لتُختبر**
        // ══════════════════════════════════════════════════════════════
        //
        // (منظومةُ الاختبار، الطبقةُ الأولى — ٢٠٢٦-٠٨-٢٣.)
        //
        // **وكان ترتيبُ نداءاتها هنا** — فلا يُختبر بلا شبكةٍ ولا
        // جهاز، **وهو الذي انكسر يومَ سبق نداءُ المسار وصولَ
        // الطلبات.**
        //
        // **والنموذجُ يبقى صاحبَ الحال** — يترجم الحصيلةَ إلى شاشة،
        // **والترتيبُ صار في موضعٍ يُقاس.**
        // **والطلبُ المفتوحُ الحيُّ وحدَه** — `openId` لطلبٍ خرج من يده يطلب طريقَه القديم.
        val out = loadOnce(feed, liveOpenId() ?: openId?.takeIf { state.mine.isEmpty() })
        state = if (out.error != null) {
            state.copy(loading = false, error = describe(out.error as Exception))
        } else {
            state.copy(
                offers = out.offers,
                // **وما زال ينتظر الشبكةَ يبقى ظاهراً** — انظر `StepQueue.overlay`.
                mine = StepQueue.overlay(out.mine, pending),
                // **والحال كاملا لا الوردية وحدها** — شاشة «لماذا
                // لا تصلني طلبات» تُبنى منه.
                me = out.me ?: state.me,
                // **وخدمةُ الموقع تُسأل مع الإذن** — انظر `Readiness`.
                locationOn = com.rahalgo.driver.location.Readiness.canWork(getApplication()),
                loading = false,
                error = "",
            )
        }
        // **والوجهةُ بعد الاستلام قبل حفظ الطريق** — فإن تحوّلت إلى الزبون أو عادت إلى
        // الدبّوس رأى `keepRoute` ساقاً جديدةً فطلب طريقَها.
        if (out.error == null) updateLiveTarget(state.mine)
        // **ودورةٌ فشلت لا تمسّ الطريق** (٢٠٢٦-١٠-٣٠) — انظر `routeKeep`.
        keepRoute(out)
        if (out.error == null) {
            restoreTried = true
            forgetNetworkError()
            forgetStaleNotice(state.mine)
            autoFollow(state.mine)
            trackDepartures(state.mine)
            persistTrip()
            // **وحالة «طلب التعديل» مع كل تحديث** — موافقة المكتب أو رفضه بيوصلوا بالوصلة الحيّة.
            loadEditRequest()
            loadFeeRequest()
        } else {
            restoreTrip()
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **الرحلةُ تُحفظ وتُستعاد** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — انظر `TripStore`
    // ══════════════════════════════════════════════════════════════════

    /** **يكتب الرحلةَ القائمةَ على القرص** — أو يمحوها إن لم تبقَ رحلة. */
    private fun persistTrip() {
        val active = state.mine.filter { it.status !in FINISHED || com.rahalgo.driver.trip.isReturnTrip(it) }
        val dir = dataDir
        if (active.isEmpty()) {
            if (savedBody == "") return
            savedBody = ""
            viewModelScope.launch(diskWriter) { java.io.File(dir, TripStore.FILE).delete() }
            return
        }
        val now = System.currentTimeMillis()
        val trip = SavedTrip(active, route, routeLeg, liveOpenId(), now)
        val body = TripStore.encode(trip.copy(savedAtMs = 0L))
        if (body == savedBody && now - savedAtMs < 5 * 60_000L) return
        savedBody = body
        savedAtMs = now
        val text = TripStore.encode(trip)
        viewModelScope.launch(diskWriter) {
            runCatching { TripStore.write(dir, text) }.onFailure { Log.w("RahalGo/offline", "تعذّر حفظ الرحلة", it) }
        }
    }

    /**
     * **أوّلُ قراءةٍ فشلت والقائمةُ فارغة** — تُستعاد آخرُ رحلةٍ محفوظة: الطلبُ ووجهتُه وطريقُه،
     * **فيُكمل السائقُ طريقَه ولو فُتح التطبيقُ بلا إنترنت.**
     */
    private suspend fun restoreTrip() {
        if (restoreTried || state.mine.isNotEmpty()) return
        restoreTried = true
        val dir = dataDir
        val t = kotlinx.coroutines.withContext(diskWriter) {
            TripStore.read(dir, System.currentTimeMillis())
        } ?: return
        Log.i("RahalGo/offline", "استُعيدت رحلةٌ محفوظة: " + t.mine.size + " طلب")
        state = state.copy(mine = StepQueue.overlay(t.mine, pending), loading = false)
        if (route == null && t.route != null && t.leg != null && t.leg == legOf(state.mine)) {
            route = t.route
            routeLeg = t.leg
        }
        autoFollow(state.mine)
    }

    // ══════════════════════════════════════════════════════════════════
    // **الخطواتُ بلا إنترنت** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — انظر `StepQueue`
    // ══════════════════════════════════════════════════════════════════

    private fun savePending() {
        val dir = dataDir
        val snapshot = pending
        viewModelScope.launch(diskWriter) {
            runCatching { StepQueue.write(dir, snapshot) }.onFailure { Log.w("RahalGo/offline", "تعذّر حفظ الخطوات", it) }
        }
    }

    /** **يحفظ الخطوةَ وتتقدّم الشاشةُ** — و«استلمت» يتبعها «انطلقت» كما في الشبكة. */
    private fun queueStep(id: String, to: String, key: String, at: Pair<Double, Double>? = null, stop: String? = null,
        commission: com.rahalgo.shared.driver.CommissionAnswer? = null) {
        val add = mutableListOf(PendingStep(id, to, key, at?.first, at?.second, stop, commission))
        // **و«انطلقت» بعد المحطّة الأخيرة وحدَها** في طلب المحطّات (`state.mine` فيه المنتظرُ سابقاً).
        val order = state.mine.firstOrNull { it.id == id }
        val last = stop == null || order == null || StepQueue.finalAfter(order, stop)
        if (to == "picked_up" && last) add += PendingStep(id, "on_the_way", StepRetry.newKey())
        pending = pending + add
        Log.i("RahalGo/offline", "خطوةٌ محفوظةٌ حتّى تعود الشبكة: " + to)
        savePending()
        val before = legOf(state.mine)
        state = state.copy(mine = StepQueue.overlay(state.mine, pending))
        state.mine.firstOrNull { it.id == openId }?.let { detail = detail.copy(order = it) }
        if (state.mine.none { it.id == openId }) openId = null
        // **وساقٌ جديدةٌ بلا طريقها** — طريقُ المتجر لا يُقاد به إلى الزبون؛ فيُرسم المستقيم.
        if (legOf(state.mine) != before) {
            route = null
            routeLeg = null
        }
        persistTrip()
    }

    /** **يُرسل ما انتظر بترتيبه وبمفاتيحه** — ورفضُ الخادم يُقال للسائق. */
    private suspend fun flushPending() {
        pendingLock.withLock {
            val snapshot = pending
            if (snapshot.isEmpty()) return@withLock
            val r = StepQueue.replay(snapshot) { p ->
                if (p.to == StepQueue.GOODS) {
                    backend.driver.goodsHanded(p.orderId, p.lat, p.lng)
                } else {
                    backend.driver.transition(p.orderId, p.to, idempotencyKey = p.key, stop = p.stop, storeCommission = p.commission)
                }
            }
            val dead = r.rejected.map { it.first.orderId }.toSet()
            // **وما أُضيف أثناء الإرسال يبقى** — يُضاف في آخر الطابور.
            pending = r.remaining + pending.drop(snapshot.size).filterNot { it.orderId in dead }
            savePending()
            r.rejected.firstOrNull()?.let { (_, e) ->
                Log.w("RahalGo/offline", "رفض الخادم خطوةً محفوظة", e)
                state = state.copy(
                    actionError = getApplication<Application>().getString(R.string.step_queued_rejected, describe(e)),
                )
            }
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **وطلبٌ خرج من يده يُقال لماذا** (٢٠٢٦-١٠-٠٢) — انظر `Departures`
    // ══════════════════════════════════════════════════════════════════

    /** **ما كان في يده في آخر قراءة** — وفارغٌ قبل الأولى: لا مقارنةَ بلا أصل. */
    private var knownIds: List<String>? = null

    /** **طلبٌ لم يعد معه وسببُه** — نافذةٌ تُقرأ ثمّ تُغلق. */
    var lostTrip by mutableStateOf<LostTrip?>(null)
        private set

    fun dismissLost() {
        lostTrip = null
    }

    /**
     * **«وصل بلاغك» يُمحى حين يتبدّل طلبُه** (`ReportNotice`) — تحويلٌ لمتجرٍ آخر يُعيده إلى
     * الطريق، **فلا يلحقه الخبرُ إلى المتجر الجديد ولا يُخبّئ «استلمت الطلب».**
     */
    /**
     * ══════════════════════════════════════════════════════════════════
     * **«لا اتصال بالإنترنت» تُمحى حين تعود الشبكة** (تجربةُ القبول ٢٠٢٦-١٠-٠٣)
     * ══════════════════════════════════════════════════════════════════
     *
     * **قِيس**: عادت الشبكةُ وضُغط «حاول مرة ثانية» أربعَ مرّات — **وبقيت الرسالة** حتّى أُعيد
     * تشغيلُ التطبيق. **خطأُ الفعل** (`actionError` · `detail.error`) **لا يمحوه نجاحُ القراءة**
     * — وذاك صحيحٌ لـ«سبقك غيرُك» — **وخطأُ الشبكة وحدَه يجيب عنه نجاحُ أيّ نداء** (`NetworkNotice`).
     */
    private fun forgetNetworkError() {
        val net = getApplication<android.app.Application>().getString(com.rahalgo.ui.R.string.err_network)
        if (NetworkNotice.clears(state.actionError, net)) state = state.copy(actionError = "")
        if (NetworkNotice.clears(detail.error, net)) detail = detail.copy(error = "")
    }

    private fun forgetStaleNotice(mine: List<DriverOrder>) {
        if (ReportNotice.stale(detail.noticeFor, mine)) {
            detail = detail.copy(notice = "", noticeFor = "")
        }
    }

    private fun trackDepartures(mine: List<DriverOrder>) {
        val prev = knownIds
        knownIds = mine.map { it.id }
        if (prev == null) return
        for (id in Departures.departed(prev, mine)) {
            viewModelScope.launch {
                val o = try {
                    backend.driver.outcome(id)
                } catch (e: kotlinx.coroutines.CancellationException) {
                    throw e
                } catch (e: Exception) {
                    Log.w("RahalGo/lost", "تعذّرت قراءةُ مآل الطلب", e)
                    return@launch
                }
                // **وفارغٌ: فعلُه هو** — سلّم أو أعاد، ولا نافذةَ بما فعله للتوّ.
                if (o.reason.isNotEmpty()) {
                    lostTrip = LostTrip(id, o.number, o.reason, o.message)
                }
            }
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **والطريقُ النشطُ لا يكتب فوقه تحديثٌ ولا يمسحه فشل** — فحصُ الملاحة ١.٣–١.٥
    // ══════════════════════════════════════════════════════════════════
    //
    // **كان `route = out.route` بلا شرط**: كلُّ تحديثٍ للقائمة يأتي بطريقٍ محسوبٍ من موضعٍ
    // آخر فيُصفّر التقدّمَ والكاشفات، **وكلُّ ردٍّ فاشلٍ يجعله فارغاً فيختفي الخطُّ والإرشاد.**
    // **فالطريقُ يُستبدل حين تتبدّل الساقُ وحدَها** (طلبٌ آخر، أو من المتجر إلى الزبون)،
    // **وإعادةُ الحساب أثناء السير من شأن المحرّك لا القائمة.**
    private var routeLeg: String? = null

    private fun legOf(mine: List<com.rahalgo.shared.model.DriverOrder>): String? {
        val id = openId?.takeIf { oid -> mine.any { it.id == oid } } ?: mine.firstOrNull()?.id ?: return null
        val o = mine.firstOrNull { it.id == id } ?: return null
        return routeLegOf(o, liveAnchor?.takeIf { liveFor == id })
    }

    // ══════════════════════════════════════════════════════════════════
    // **موقعُ الزبون المباشر** (قرارُ المالك ٢٠٢٦-١٠-١٦) — انظر `trip/DoorTarget.kt`
    // ══════════════════════════════════════════════════════════════════

    /** **النقطةُ التي يُقاد إليها الآن** — وفارغةٌ: الدبّوس. */
    private var liveAnchor: Pair<Double, Double>? = null

    /** **لأيّ طلبٍ هي** — لا تتبع السائقَ إلى طلبه التالي. */
    private var liveFor: String? = null

    /** **كان يُقاد إلى الزبون فشاخ موقعُه** — فيُقال له «رجعنا للعنوان». */
    private var liveStaleFor: String? = null

    /** **نبضةُ العمر** — تُقرأ في `trip()` فيتجدّد «قبل كم» على الشاشة. */
    private var liveTick by mutableStateOf(0L)

    /**
     * **يقرّر الوجهةَ بعد الاستلام** — ويردّ `true` إن تبدّلت ساقُ الطريق.
     *
     * **والحكمُ في دالّةٍ صافيةٍ تُختبر** (`doorTarget`) — وهنا ما يُحفظ بين قراءتين وحدَه.
     */
    private fun updateLiveTarget(mine: List<com.rahalgo.shared.model.DriverOrder>): Boolean {
        val before = legOf(mine)
        val id = openId?.takeIf { oid -> mine.any { it.id == oid } } ?: mine.firstOrNull()?.id
        val o = mine.firstOrNull { it.id == id }
        if (o == null || o.status !in TO_CUSTOMER || com.rahalgo.driver.trip.isReturnTrip(o) || !o.dropoffKnown) {
            liveAnchor = null
            liveFor = null
            liveStaleFor = null
            return legOf(mine) != before
        }
        val had = liveFor == o.id && liveAnchor != null
        when (val t = com.rahalgo.driver.trip.doorTarget(o.customerLive, had, System.currentTimeMillis())) {
            is com.rahalgo.driver.trip.DoorTarget.Live -> {
                val a = liveAnchor?.takeIf { liveFor == o.id }
                val moved = a == null || FloatArray(1).also {
                    android.location.Location.distanceBetween(a.first, a.second, t.lat, t.lng, it)
                }[0] > LIVE_REANCHOR_M
                if (moved) liveAnchor = t.lat to t.lng
                liveFor = o.id
                liveStaleFor = null
            }
            is com.rahalgo.driver.trip.DoorTarget.Pin -> {
                // **والكلمةُ تبقى حتّى يعود موقعٌ حديث** — لا تومض مرّةً وتختفي.
                if (t.staleLive) {
                    liveStaleFor = o.id
                } else if (liveStaleFor == o.id && com.rahalgo.driver.trip.liveFresh(o.customerLive, System.currentTimeMillis())) {
                    liveStaleFor = null
                }
                liveAnchor = null
                liveFor = o.id
            }
        }
        return legOf(mine) != before
    }

    /** **بابُ الزبون الذي يُقاس عليه الوصول** — نقطةُ الزبون الآن إن قِيد إليها. */
    private fun liveDoor(order: com.rahalgo.shared.model.DriverOrder): Pair<Double, Double>? =
        liveAnchor?.takeIf { liveFor == order.id && order.status in TO_CUSTOMER }

    /**
     * **ينظر إلى عمر الموقع كلَّ عشر ثوانٍ** — فيشيخ ولو لم تصل قراءة، **ويُطلب الطريقُ إلى
     * الدبّوس حين يعود إليه.** **ولا يعمل حيث لا موقعَ مشارَك** — نظرةٌ في ذاكرةٍ لا نداء.
     */
    private fun watchLive() {
        viewModelScope.launch {
            while (true) {
                delay(LIVE_TICK_MS)
                if (liveAnchor == null && state.mine.none { it.customerLive != null }) continue
                liveTick++
                if (updateLiveTarget(state.mine)) refresh()
            }
        }
    }

    /**
     * **في آخر ٣٠٠ م من الزبون تُقرأ طلباتُه كلَّ ٣٫٥ ثانية** (قرارُ المالك ٢٠٢٦-١٢-٠٢) بدل انتظار نبضة الوصلة وحدَها —
     * فيرى الكابتنُ موقعَ الزبون الحيَّ أسرعَ حين يهمّ. **ولا يعمل بعيداً عن الباب ولا بلا موقعٍ معروف** (لا نداءَ بلا لزوم).
     */
    private fun watchLastMeters() {
        viewModelScope.launch {
            while (true) {
                delay(LAST_METERS_TICK_MS)
                val fix = navSession.lastGoodFix ?: continue
                val o = state.mine.firstOrNull { it.status in TO_CUSTOMER && !com.rahalgo.driver.trip.isReturnTrip(it) && it.dropoffKnown }
                    ?: continue
                val door = liveDoor(o) ?: com.rahalgo.driver.trip.dropoffPoint(o) ?: continue
                val d = FloatArray(1)
                android.location.Location.distanceBetween(fix.lat, fix.lng, door.first, door.second, d)
                if (d[0] <= LAST_METERS_FAST_M) refresh()
            }
        }
    }

    private fun keepRoute(out: LoadOutcome) {
        // **وساقُ قراءةٍ فاشلةٍ لا تُحسب** — قائمتُها فارغةٌ لأنّ الشبكةَ سقطت.
        val leg = if (out.error == null) legOf(state.mine) else routeLeg
        when (val k = routeKeep(out, leg, routeLeg, route)) {
            RouteKeep.Hold -> Unit
            // **وطريقُ الساق القديمة لا يُركَّب على الجديدة** — إن كان المُعادُ هو
            // المحفوظَ نفسَه (لم يُطلب لأنّ الحالَ المحلّيّ لم يتبدّل بعد) يُطلب من جديد.
            RouteKeep.Refetch -> {
                route = null
                routeLeg = null
                refresh()
            }
            is RouteKeep.Swap -> {
                route = k.route
                routeLeg = k.leg
            }
            is RouteKeep.Fill -> route = k.route
        }
    }

    /**
     * **اتّجاهُ السائق لطلب الطريق** — وهو يسير وحدَه (≥ ٣م/ث): **اتّجاهُ الواقف رجفةُ
     * بوصلةٍ** لا يُبنى عليها طريق.
     */
    private fun routeHeading(): Float? {
        if (!following) return null
        val nav = navSession.nav ?: return null
        if (nav.speedMps < 3.0) return null
        return nav.bearingDeg
    }

    /** **موضعُ السائق لطلب الطريق** — آخرُ قراءةٍ مقبولةٍ للملاحة، وإلّا موقعُ الدوام. */
    private fun routeOrigin(): Pair<Double, Double>? {
        if (following) navSession.lastGoodFix?.let { return it.lat to it.lng }
        return LastPoint.value?.let { it.lat to it.lng }
    }

    // ══════════════════════════════════════════════════════════════════
    // **والملاحةُ تبدأ مع كلّ رحلةٍ قائمة — لا مع القبول من القائمة وحدَه**
    // ══════════════════════════════════════════════════════════════════
    //
    // **(بلاغُ المالك ٢٠٢٦-١٠-٠٢:** «ركبت متور وأخذت طلب ولكن لم يتحرّك
    // المؤشّر ولا الخريطة، بقيت ثابتة».)
    //
    // **قِيس**: «اتبعني» كان يُشغَّل في `accept` وحدَه — **فالطلبُ المعروضُ
    // عليه أو المسنَدُ إليه أو رحلةٌ قائمةٌ بعد إعادة فتح التطبيق** تبقى
    // خريطتُها ثابتةً بلا موقعٍ ولا صوتٍ حتّى يضغط الزرّ. **وسجلُّ الجهاز لم
    // يحمل «بدأت الملاحة» قطّ**، والموقعُ يُقرأ كلَّ دقيقتين للمكتب لا للخريطة.
    //
    // **فكلُّ تحميلٍ فيه رحلةٌ قائمةٌ يشغّلها — ولا إيقافَ باليد** (قرارُ المالك
    // ٢٠٢٦-١٠-٠٢: «مافي شي اسمو ابدأ أو توقّف، تعتمد على حركة الجهاز: وقت يوقف
    // تتوقّف ووقت يمشي يبدأ… مثل غوغل»). **والجوالُ الواقفُ لا يحرّك السهم**
    // بطبعه — فلا حاجةَ لمفتاح.
    private fun autoFollow(mine: List<com.rahalgo.shared.model.DriverOrder>) {
        // **ومشوارُ الإرجاع رحلةٌ قائمة** (٢٠٢٦-١٠-٠٣) — وإن كان طلبُه `failed`.
        val active = mine.any { it.status !in FINISHED || com.rahalgo.driver.trip.isReturnTrip(it) }
        if (active && !following) follow(true)
        // **وتنطفئ حين لا رحلة** — فلا يبقى الموقعُ كلَّ ثانيةٍ يستنزف البطّاريّة.
        if (!active && following) follow(false)
    }

    /**
     * **وصلةُ الدورة بالمحرّك** — الوجهُ الوحيدُ الذي يُزيَّف في الاختبار.
     *
     * **ولا تُزيَّف الشبكةُ بل العقد** — **ومزيِّفٌ على مستوى HTTP يمسك
     * الترميزَ ولا يمسك الترتيب**، وهو ما نحرسه.
     */

    // ══════════════════════════════════════════════════════════════════
    // **والرحلة تبدأ بنفسها — لا بضغطة**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢: «برنامج ذكيّ، ما في داعي السائق يظلّ
    //  يضغط على الشاشة وألف كبسة — مجرّد ما وافق على طلب تبدأ الرحلة
    //  بشكل تلقائيّ».)
    //
    // **والقبول نفسه هو البدء**: من ضغط «موافق» لا ينتظر شيئا آخر —
    // **وضغطةٌ ثانية تقول ما قالته الأولى** خطوةٌ زائدة في يد رجل يقود.
    //
    // **ورايةٌ لا حالٌ محفوظ**: تُرفع مرّة وتُنزَل حين يُنقل، **ولو
    // بقيت مرفوعة** لأعادته إلى الرحلة كلّما فتح الطلبات.
    var startTrip by mutableStateOf(false)
        private set

    fun tripOpened() {
        startTrip = false
        // **ورحلةٌ جديدةٌ أولويّةٌ جديدة** — من أخذ طلباً بدأ طريقاً
        // آخر، **وما رفضه على الطريق الأوّل لا يُحسب عليه في الثاني.**
        offerSpent = false
    }

    /**
     * **يأخذ الطلب — ثمّ يعيد قراءة القائمتين.**
     *
     * **ولا يُنقل من قائمة إلى قائمة في الشاشة تفاؤلا**: القبول قد يُرفض
     * (**سبقه غيره** أو بلغ حدّه)، **ومن نقله قبل الجواب** أرى صاحبه
     * طلبا في يده وهو ليس له.
     */
    fun accept(orderId: String) {
        if (state.acceptingId != null) return
        state = state.copy(acceptingId = orderId, error = "", actionError = "")
        viewModelScope.launch {
            try {
                backend.driver.accept(orderId)
            } catch (e: Exception) {
                state = state.copy(acceptingId = null, actionError = describe(e))
                // **والقائمة تُعاد قراءتها حتّى بعد الرفض**: «سبقك غيره»
                // يعني أنّ البطاقة لم تعد موجودة، **ومن أبقاها** جعله
                // يضغطها ثانية.
                refresh()
                return@launch
            }
            state = state.copy(acceptingId = null)
            // **والخريطةُ تُنزَّل قبل الطريق** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — لافتةٌ لا حاجز.
            launch { com.rahalgo.driver.trip.MapPackageWorker.ensureForTrip(getApplication()) }
            // **والقائمة أوّلا ثمّ النقل** — لا شاشةَ رحلةٍ فارغة.
            load()
            openId = orderId
            startTrip = true
            // ══════════════════════════════════════════════════════════
            // **والملاحةُ تبدأ من نفسها — لا تنتظر زرّا**
            // ══════════════════════════════════════════════════════════
            //
            // **(بلاغُ المالك ٢٠٢٦-٠٩-٠٢:** «زرُّ اتبعني لم أعرف ما
            // فائدتُه إلى الآن، لم أرَ فائدةً واضحةً له».)
            //
            // **وفائدتُه أنّه الملاحةُ نفسُها**: بلا ضغطه **لا صوتَ ولا
            // تقدّمَ في المسار، ولا يعرف التطبيقُ أنّك تحرّكت.**
            //
            // **والخريطةُ تُرى وتُحرَّك بدونه** — فيظنّ صاحبُها أنّ كلَّ
            // شيءٍ يعمل. **وزرٌّ لا يُعرف أثرُه لا يُضغط.**
            //
            // **وسائقٌ ينسى أن يضغطه يفقد الصوتَ كلَّه ولا يعرف لماذا**
            // — فيبدأ عند القبول، **ويبقى الزرُّ لإيقافه لمن أراد.**
            follow(true)
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **الطلب المفتوح — في النموذج لا في الشاشة**
    // ══════════════════════════════════════════════════════════════════
    //
    // **وفارغ يعني القائمة معروضة.** ولماذا هنا: بعد كلّ خطوة تُعاد
    // قراءة القائمتين، **والطلب المفتوح يُحدَّث من القائمة نفسها** —
    // فلا نسختان لطلب واحد تفترقان.

    var detail by mutableStateOf(DetailState(order = com.rahalgo.shared.model.DriverOrder()))
        private set

    /** **آخرُ تسليمٍ في هذه الجلسة** — يُعرض في شاشة الرحلة الفارغة حتّى يبدأ طلبًا آخر. */
    private var justDelivered by mutableStateOf<com.rahalgo.driver.trip.DeliveredSummary?>(null)

    fun open(orderId: String) {
        justDelivered = null
        openId = orderId
        detail = DetailState(order = state.mine.firstOrNull { it.id == orderId } ?: return)
    }

    fun close() {
        openId = null
    }

    // ══════════════════════════════════════════════════════════════════
    // **الطلبُ الذي يعمل عليه — موضعٌ واحدٌ يقرّره**
    // ══════════════════════════════════════════════════════════════════
    //
    // **وشاشةُ الرحلة تعرض `mine.first()` إن لم يُفتح شيء** (`trip()`)،
    // **وكانت الأفعالُ تشترط `openId`** — فتُقرأ البطاقةُ ويُضغط زرُّها
    // **ولا يقع شيء ولا تُقال كلمة.**
    //
    // **ويقع بعد كلّ إقلاق للتطبيق**: `openId` رايةٌ في الذاكرة تُمحى مع
    // العملية، **والطلبُ باقٍ في يده** — فيفتح تطبيقَه ويضغط «وصلت
    // المتجر» فلا يستجيب. (أمسكه المالك ٢٠٢٦-٠٨-١٢.)
    //
    // **وأسوأُ ما فيه أنّه صامت**: لا خطأَ ولا دوّارة — **وزرٌّ لا يفعل
    // ولا يقول** يُقرأ تطبيقاً معطوباً.
    // ══════════════════════════════════════════════════════════════════
    // **والطلبُ المفتوحُ ما دام معه — وإلّا فأوّلُ ما في يده** (قِيس على جهاز المالك ٢٠٢٦-١٠-٠٣)
    // ══════════════════════════════════════════════════════════════════
    //
    // **أُنهي #1357 من المكتب وبقي `openId` عليه** — فطُلب طريقُه هو (إلى زبونه) لكلّ طلبٍ تلاه:
    // «الطريق إلى رحال» والخطُّ الأزرقُ إلى زبونٍ آخر، **و«انتهى المسار» ولا «وصلت» ولا وصولٌ تلقائيّ.**
    private fun currentId(): String? = liveOpenId() ?: state.mine.firstOrNull()?.id

    /** **`openId` إن كان الطلبُ ما زال في يده** — وإلّا لا شيء. */
    private fun liveOpenId(): String? = openId?.takeIf { id -> state.mine.any { it.id == id } }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **بابُ إعادة الحساب — يُبنى هنا لأنّ هنا يُعرف الطلب**
     * ══════════════════════════════════════════════════════════════════
     *
     * (المرحلة ٣ب، ٢٠٢٦-٠٨-٢٠.)
     *
     * **ووحدةُ الملاحة لا تعرف طلباً ولا خادما** — تعرف دالّةً واحدة.
     *
     * **ورقمُ الطلب يُقرأ لحظةَ النداء لا لحظةَ البناء**: الطلبُ
     * يتبدّل والباب واحد.
     */
    val routeSource: com.rahalgo.navigation.RouteSource by lazy {
        com.rahalgo.driver.trip.BackendRouteSource(
            backend, viewModelScope, orderId = { currentId() }, heading = { routeHeading() },
        )
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **والصوتُ يعيش هنا لا في التركيب**
     * ══════════════════════════════════════════════════════════════════
     *
     * (المرحلة ٤، أمرُ المالك ٢٠٢٦-٠٨-٢٠، البند ٢١.)
     *
     * **`NavigationSession` تُبنى بـ`remember` فتموت بدوران الجهاز** —
     * ويُصفَّر معها عبورُ العتبات، **فتُعاد تعليماتٌ قيلت.**
     *
     * **وهذان في `ViewModel` فيتجاوزان ذلك**: سجِلُّ ما قيل باقٍ،
     * **ومحرّكُ النطق لا يُبنى مرّتين فيتسرّب.**
     */
    val speaker: com.rahalgo.driver.trip.AndroidSpeaker by lazy {
        com.rahalgo.driver.trip.AndroidSpeaker(getApplication()).also { it.init() }
    }

    /**
     * **الناطقُ المستعمَل** — مقاطعُ `rahalgo2` أوّلاً.
     *
     * (قرارُ المالك ٢٠٢٦-٠٨-٢٤: «نعتمد الصوت».)
     *
     * **والآليُّ احتياطٌ لا أصل** — يُنادى حين يغيب مقطع، **و
     * `ClipSpeaker.fallbacks` تعدّ ذلك.** فإن كانت صفراً بعد رحلةٍ
     * كاملةٍ **حُذف المحرّكُ الآليُّ كلُّه.**
     */
    /**
     * ══════════════════════════════════════════════════════════════════
     * **وجلسةُ الملاحة تعيش هنا — لا في الشاشة**
     * ══════════════════════════════════════════════════════════════════
     *
     * (بلاغُ المالك ٢٠٢٦-٠٨-٢٤: «لو كان السائق بالرحلة وذهب وعاد إلى
     *  الرحلة، هل تستمرّ الرحلة أو تتوقّف؟ المفروض الرحلة تبقى
     *  مستمرّة مهما حصل وأينما ذهب».)
     *
     * # وكانت في التركيب فتموت بمغادرة الشاشة
     *
     * **وقِيس ٢٠٢٦-٠٨-٢٤ على جهاز المالك**: فُتحت الملاحةُ ومشت،
     * **ثمّ فُتح تبويبُ «الطلبات» فطُبعت خلاصةُ الملاحة** — أي أنّها
     * أُغلقت. **وعند العودة لم تعد**، ورجع الزرُّ إلى «ابدأ».
     *
     * **والنيّةُ كانت سليمة**: ألّا يبقى محرّكُ موقعٍ يعمل بلا شاشةٍ
     * تقرؤه. **لكنّ التبويبَ ليس مغادرة** — السائقُ يفتح «الطلبات»
     * ليرى طلباً ويعود، **فيجد ملاحتَه ماتت.**
     *
     * # والفرقُ الذي غاب
     *
     * **مغادرةُ الرحلة تسليمٌ أو إلغاء** — وتلك تُغلق الجلسة.
     * **وتصفّحُ تبويبٍ نظرةٌ** — ولا تُغلق شيئاً.
     *
     * **فتُغلق بانتهاء الطلب لا بانتهاء النظر إليها** — [closeNav]،
     * و[onCleared] عند موت نموذج العرض نفسِه.
     */
    val navSession: com.rahalgo.navigation.NavigationSession by lazy {
        navBuilt = true
        val app = getApplication<android.app.Application>()
        com.rahalgo.navigation.NavigationSession(
            app,
            source = routeSource,
            // **والمخطِّطُ يُبنى مع الجلسة** — حالتُه عبورُ عتباتٍ
            // لا سجِلُّ ما قيل، **وذاك في المنسّق.**
            voice = com.rahalgo.navigation.VoicePlanner(),
            // **ومسجّلُ الرحلة في بناء التطوير وحدَه** — أمرُ المالك
            // ٢٠٢٦-٠٨-٢٠: **تسجيلُ مسارِ كلّ سائقٍ في كلّ رحلةٍ ليس
            // فحصاً بل تتبّعا.**
            recorder = if (com.rahalgo.driver.BuildConfig.DEBUG) {
                com.rahalgo.navigation.TraceRecorder(
                    dir = java.io.File(app.filesDir, "nav-traces"),
                    sessionId = java.util.UUID.randomUUID().toString().take(8),
                )
            } else {
                null
            },
        ).also { session ->
            // ══════════════════════════════════════════════════════════
            // **والتعليماتُ تُسلَّم من الجلسة إلى المنسّق مباشرة**
            // ══════════════════════════════════════════════════════════
            //
            // (بلاغُ المالك ٢٠٢٦-٠٨-٢٤.)
            //
            // **وكانت شاشةُ الرحلة هي الناقل** — تقرأ الحالَ وتنادي
            // `offer`. **فإذا فُتح تبويبٌ آخرُ انقطع الناقل**: الجلسةُ
            // تعمل والمحرّكُ يولّد تعليماتٍ **ولا أحدَ يقولها.**
            session.onNav = { state ->
                voice.offer(
                    state.cues,
                    state.progress?.progressM ?: 0.0,
                    navigating = session.running,
                )
            }
        }
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **ومفتاحُ «اتبعني» يعيش هنا كذلك**
     * ══════════════════════════════════════════════════════════════════
     *
     * (بلاغُ المالك ٢٠٢٦-٠٨-٢٤.)
     *
     * **وكان `rememberSaveable` في الشاشة** — فيعود `false` حين تُبنى
     * الشاشةُ من جديد، **و`LaunchedEffect` تنفّذ `stop()` فوراً.**
     *
     * **فنجت الجلسةُ من المغادرة وماتت عند العودة** — وقِيس ذلك على
     * جهاز المالك ٢٠٢٦-٠٨-٢٤: نطق الصوتُ في تبويب «الطلبات»، **ثمّ
     * طُبعت خلاصةُ الملاحة في اللحظة التي رجع فيها إلى «الرحلة».**
     *
     * **والحالُ التي تحكم شيئاً باقياً تعيش حيث يعيش** — لا في شاشةٍ
     * تُبنى وتُهدم.
     */
    var following by mutableStateOf(false)
        private set

    fun follow(on: Boolean) {
        if (following == on) return
        following = on
        if (on) navSession.start() else navSession.stop()
        // ══════════════════════════════════════════════════════════════
        // **ويُقال إنّه بدأ — لا يُضاء وحسب**
        // ══════════════════════════════════════════════════════════════
        //
        // **(بلاغُ المالك ٢٠٢٦-٠٩-٠٢:** «لم أرَ فائدةً واضحةً له».)
        //
        // **وكان يُضاء الزرُّ ولا شيءَ سواه** — **ومن لم يلحظ الإضاءةَ
        // ظنّه بلا أثر.** وسائقٌ يقود لا يفحص ألوانَ الأزرار.
        //
        // **والإيقافُ يُقال أيضاً** — **ومن أطفأ الصوتَ سهواً يبحث عن
        // عطبٍ ليس في التطبيق.**
        val app = getApplication<Application>()
        com.rahalgo.ui.Flash.ok(
            app.getString(if (on) R.string.nav_started else R.string.nav_stopped),
        )
    }

    /**
     * **يُشغّل الرحلةَ التجريبيّة** — في بناء التطوير وحدَه.
     *
     * **ومجالُها هنا لا في الشاشة** — **و`rememberCoroutineScope`
     * تُلغى بخروج الشاشة من التركيب**، فتتوقّف الإعادةُ بمجرّد فتح
     * تبويبٍ آخر. **والملاحةُ الحقيقيّةُ تُغذّى من `routeSource` في
     * نموذج العرض فلا يمسّها ذلك** — لكنّ المختبَر يجب أن يشبه
     * الميدان، **وإلّا اختُبر شيءٌ وشُحن آخر.**
     */
    /**
     * **الرحلةُ التجريبيّةُ تكمل وحدَها بعد الاستلام** (طلبُ المالك ٢٠٢٦-١٠-٠٣: «وقت أوصل
     * المتجر تتوقّف بشكلٍ مؤقّت، بمجرّد ما أستلم الطلب تكمل المسار لحالها») — **تبقى مشغولةً
     * للطلب كلِّه** حتّى يوقفها أو ينتهي الطلب.
     */
    var demoTrip by mutableStateOf(false)
        private set

    /** **نهايةُ الساق التي مشتها التجربة** — فلا تُعاد هي نفسُها حين يُعاد تركيبُ طريقها. */
    var demoLegEnd by mutableStateOf<com.rahalgo.navigation.GeoPoint?>(null)
        private set

    fun startReplay(fixes: List<com.rahalgo.navigation.NavFix>) {
        demoTrip = true
        fixes.lastOrNull()?.let { demoLegEnd = com.rahalgo.navigation.GeoPoint(it.lat, it.lng) }
        navSession.startReplay(fixes, viewModelScope)
        // **وحين تنتهي تعود الأقمارُ وحدَها** — الإعادةُ تُسكت مجرى الموقع
        // الحقيقيّ ما دامت تمشي، **ورحلةٌ قائمةٌ لا تبقى بلا موقعٍ بعدها.**
        viewModelScope.launch {
            androidx.compose.runtime.snapshotFlow { navSession.replaying }
                .first { !it }
            // **والتجربةُ المشغولةُ تقف عند المتجر ولا تعود إلى الأقمار** — وإلّا قفز السهمُ إلى
            // موضع الهاتف الحقيقيّ فأُعيد الحسابُ وبدأت الرحلةُ من أوّلها (قِيس ٢٠٢٦-١٠-٠٣).
            if (!demoTrip) resumeRealGps()
        }
    }

    /**
     * **تُشغَّل التجربةُ قبل أن يوجد طريق** — الطلبُ الخاصّ قبل الشراء (طلبُ المالك ٢٠٢٦-١٠-٠٣:
     * «زرُّ تجربة الرحلة لنشاهد كلَّ شيءٍ وكأنّه طلبٌ حقيقيّ»). **فتبدأ وحدَها حين يُرسم.**
     */
    fun armDemo() {
        demoTrip = true
    }

    fun stopReplay() {
        demoTrip = false
        demoLegEnd = null
        navSession.stopReplay()
        resumeRealGps()
    }

    /** **الرحلةُ التجريبيّةُ تتبع الطريقَ الجديد** — انظر `NavigationSession.retargetReplay`. */
    fun retargetReplay(fixes: List<com.rahalgo.navigation.NavFix>) {
        navSession.retargetReplay(fixes, viewModelScope)
    }

    private fun resumeRealGps() {
        if (following) navSession.start()
    }

    /**
     * **تُغلق الملاحةُ بانتهاء الطلب.**
     *
     * **ولا تُغلق بمغادرة الشاشة** — انظر [navSession].
     */
    fun closeNav() {
        following = false
        demoTrip = false
        demoLegEnd = null
        navSession.stopReplay()
        navSession.stop()
        voice.stop()
    }

    val clipSpeaker: com.rahalgo.driver.trip.ClipSpeaker by lazy {
        com.rahalgo.driver.trip.ClipSpeaker(getApplication(), speaker)
    }

    val voice: com.rahalgo.driver.trip.VoiceOrchestrator by lazy {
        // **ويُبنى مكتوماً** — **ومحرّكُ نطقٍ يُهيّأ ثمّ يُكتم يحجز
        // خدمةَ النظام ويطلب بؤرةَ الصوت بلا أن يقول شيئاً.**
        com.rahalgo.driver.trip.VoiceOrchestrator(clipSpeaker)
            .also {
                it.muted = !voiceEnabled
                // **وبابُ السجلّ يُوصَل هنا** — المنسّقُ لا يعرف أندرويد.
                it.log = { line -> android.util.Log.i("RahalGo/voice", line) }
            }
    }

    // ══════════════════════════════════════════════════════════════════
    // **والصوتُ مكتومٌ حتّى يُوجَد صوتٌ يُرضي**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-٢٣: «ألغِ الصوت، ما بدّنا صوت، انسَ
    //  موضوعَه — واحذف الصوتَ والصوتيّات أيضاً. لاحقاً إذا وجدنا
    //  صوتاً مناسباً أضفناه، وإن لم نجد نلغي الصوتَ بالكامل».)
    //
    // # وما جُرّب قبل هذا القرار
    //
    // **ثلاثةُ أصواتٍ قِيست على جهازه**: مصريٌّ مضغوط (`arz-local`)،
    // ثمّ شاميٌّ عصبيٌّ شبكيّ (`arc-network`)، ثمّ مقاطعُ Piper
    // العصبيّةُ الأردنيّة. **ولم يرضَ عن واحدٍ منها.**
    //
    // **وطلب صوتَ غوغل ماب بعينه** — وهو ملكُ غوغل لا يُشحن، **وصوتُ
    // إنسانٍ بعينه لا يُستنسخ بلا إذنه.**
    //
    // # ولماذا كتمٌ لا حذفٌ للشيفرة
    //
    // **قال «لاحقاً إذا وجدنا صوتاً مناسباً أضفناه»** — فالطريقُ يبقى
    // مفتوحاً بسطرٍ واحدٍ يُقلب. **وحذفُ محرّكِ نطقٍ كاملٍ ثمّ إعادةُ
    // بنائه بعد أسبوعٍ عملٌ يُعاد بلا سبب.**
    //
    // **والمقاطعُ حُذفت فعلاً** (٤٣ ملفّاً) — **وهي وحدَها ما يثقل
    // الحزمة**، والشيفرةُ نصٌّ لا وزنَ له.
    //
    // ══════════════════════════════════════════════════════════════════
    // **وفُتح ٢٠٢٦-٠٨-٢٤ — وُجد الصوت**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك: «نعتمد الصوت».)
    //
    // **و`rahalgo2` من ElevenLabs مسجَّلٌ مسبقاً** — ٥٣١ مقطعاً في
    // `res/raw`، **لا نطقاً آليّاً يتبدّل من هاتفٍ إلى هاتف.**
    //
    // **وهو السطرُ الذي وُعد بقلبه** — والوعدُ مكتوبٌ فوقَه منذ أمس.
    private val voiceEnabled = true

    /** **الكتم** — حالٌ مستقلّةٌ عن الملاحة. */
    var voiceMuted by mutableStateOf(!voiceEnabled)
        private set

    fun toggleVoice() {
        // **ولا يُفتح ما أُغلق بقرار** — الزرُّ يبقى ولا يعمل حتّى
        // يُقلب `voiceEnabled`.
        if (!voiceEnabled) return
        voiceMuted = !voiceMuted
        voice.muted = voiceMuted
    }

    /**
     * **كودُ التسليم كما أملاه الزبون** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — يُكتب في نافذة التأكيد
     * ويُرسَل مع `delivered` وحدَه، **في المسار المباشر ومسار الصورة معاً.**
     */
    var deliveryCode: String = ""

    /**
     * **ما قبضه بشام كاش** (قرار المالك 2026-11-10) — من نافذة التأكيد، `null` = نقد. يُرسَل مع `delivered`
     * وحدَه في المسارين. **و«سلّمت» لا تُحفظ في الطابور** فلا يُحفظ معها؛ والإعادة بنفس المفتاح تحمله.
     */
    var shamcash: com.rahalgo.shared.driver.ShamcashPay? = null

    /** **جوابُ العمولة** من نافذة السؤال (قرارُ المالك ٢٠٢٦-١٢-٠٢) — يُرسَل مع «استلمت» لطلبه وحدَه. */
    var commission: Pair<String, com.rahalgo.shared.driver.CommissionAnswer>? = null

    /** يحرّك الطلب خطوة — **ثمّ يعيد قراءة كلّ شيء.** */
    fun step(to: String) = stepStop(to, null)

    /**
     * **خطوةٌ على محطّةٍ بعينها** (طلبٌ من عدّة متاجر) — وبلا `stop` تُشتقّ المحطّةُ الحاليّة
     * لـ«وصلت»/«استلمت» (**والخادمُ يردّ ٤٢٦ على طلبٍ متعدّدٍ بلا محطّة**).
     */
    fun stepStop(to: String, stopArg: String?) {
        val id = currentId() ?: return
        if (detail.busy) return
        val cur = state.mine.firstOrNull { it.id == id }
        val stop = stopArg ?: if (cur != null && com.rahalgo.driver.trip.isMultiStop(cur) &&
            (to == "at_pickup" || to == "picked_up")
        ) {
            com.rahalgo.driver.trip.currentStop(cur)?.merchantId
        } else {
            null
        }
        detail = detail.copy(busy = true, error = "")
        val code = if (to == "delivered") deliveryCode else ""
        val sham = if (to == "delivered") shamcash else null
        val comm = if (to == "picked_up") commission?.takeIf { it.first == id }?.second else null
        viewModelScope.launch {
            // ══════════════════════════════════════════════════════════
            // **بلا إنترنت: الخطوةُ تُحفظ والشاشةُ تتقدّم** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
            // ══════════════════════════════════════════════════════════
            //
            // **وما سبقها ينتظر يُرسَل أوّلاً** — فلا تصل خطوةٌ قبل التي قبلها.
            val queueable = to in StepQueue.QUEUEABLE
            if (pending.isNotEmpty()) flushPending()
            if (pending.any { it.orderId == id } || (queueable && !com.rahalgo.ui.Net.online)) {
                if (queueable) {
                    queueStep(id, to, StepRetry.newKey(), stop = stop, commission = comm)
                    detail = detail.copy(busy = false)
                } else {
                    detail = detail.copy(
                        busy = false,
                        error = if (to == "delivered") {
                            offlineDeliverText()
                        } else {
                            getApplication<Application>().getString(com.rahalgo.ui.R.string.err_network)
                        },
                    )
                }
                return@launch
            }
            val stepKey = StepRetry.newKey()
            // **حالُ الطلب في ردّ الخادم** — في طلب المحطّات هي التي تقرّر «انطلقت».
            var replied: String? = null
            try {
                // **بمفتاحٍ يُعاد بعينه إن ضاع الردّ** — انظر `StepRetry`.
                StepRetry.send(stepKey) { key ->
                    replied = backend.driver.transition(id, to, idempotencyKey = key, deliveryCode = code, stop = stop, shamcash = sham, storeCommission = comm)
                }
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                // **والانقطاعُ يحفظ الخطوةَ بمفتاحها نفسِه** — فإن كانت ثبتت وضاع ردُّها ردّ
                // الخادمُ على الإعادة بالطلب كما هو. **و«سلّمت» لا تُحفظ** — كودُ الزبون يُفحص هناك.
                if (StepRetry.retriable(e)) {
                    if (queueable) {
                        queueStep(id, to, stepKey, stop = stop, commission = comm)
                        detail = detail.copy(busy = false)
                        return@launch
                    }
                    if (to == "delivered") {
                        detail = detail.copy(busy = false, error = offlineDeliverText())
                        return@launch
                    }
                }
                detail = detail.copy(busy = false, error = describe(e))
                // **وبعد الخطأ تُقرأ الحالُ من المحرّك** (٢٠٢٦-١٠-٠٢) — قد تكون
                // الخطوةُ ثبتت، أو أُلغي الطلبُ، **وشاشةٌ تبقى على ما كان تُضغط ثانيةً.**
                refresh()
                return@launch
            }
            // **والشاشةُ تتبدّل لحظةَ قبول الخطوة** (بلاغُ المالك ٢٠٢٦-١٠-٠٦: «الشاشة بقيت ثواني
            // تقول وصلت إلى وجهتك») — لا بعد إعادة القائمة وجلب الطريق.
            // **وفي طلب المحطّات «استلمت» غيرُ الأخيرة تُبقيه `at_pickup`** — والردُّ هو الحكَم.
            val chain = to == "picked_up" && (stop == null || replied == "picked_up")
            if (to != "delivered" && openId == id) {
                detail = detail.copy(
                    order = detail.order.copy(
                        status = when {
                            to != "picked_up" -> to
                            chain -> "on_the_way"
                            else -> "at_pickup"
                        },
                    ),
                    busy = false,
                )
            }
            // ══════════════════════════════════════════════════════════
            // **ومن استلم انطلق — لا يُسأل عنه**
            // ══════════════════════════════════════════════════════════
            //
            // (قرار المالك ٢٠٢٦-٠٨-١٢: «ما في داعي يضغط انطلقت للزبون —
            //  لأنّه شو بدّو يعمل، ياخد حمّام بعد ما استلم الطلب؟».)
            //
            // **وضغطةٌ لا اختيارَ فيها ليست خطوة**: ما بين «استلمت»
            // و«انطلقت» لا يفعل السائقُ شيئا إلّا أن يركب، **وزرٌّ
            // جوابُه معروفٌ سلفا** يُسأل عبثا.
            //
            // **والحالُ في المحرّك يبقى كما هو**: خطوتان في الخطّ
            // الزمنيّ لا واحدة — **ووقتُ الانطلاق يُقرأ في الشكوى**،
            // إنّما تقعان بضغطةٍ واحدة.
            if (chain) {
                val goKey = StepRetry.newKey()
                try {
                    StepRetry.send(goKey) { key ->
                        backend.driver.transition(id, "on_the_way", idempotencyKey = key)
                    }
                } catch (e: kotlinx.coroutines.CancellationException) {
                    throw e
                } catch (e: Exception) {
                    // **وانقطعت بين الخطوتين** — «انطلقت» تُحفظ وتُرسَل حين تعود.
                    if (StepRetry.retriable(e)) {
                        pending = pending + PendingStep(id, "on_the_way", goKey)
                        savePending()
                    }
                }
            }
            // **والتسليم يُغلق الطلب** — فيُعاد إلى القائمة لا إلى شاشة
            // طلب لم يعد له وجود فيها.
            if (to == "delivered") {
                // **ملخّصُ التسليم** (المالك ٢٠٢٦-١١-١٠) — «تمّ التسليم · كسبت X» قبل الشاشة الفارغة.
                state.mine.firstOrNull { it.id == id }?.let { done ->
                    justDelivered = com.rahalgo.driver.trip.DeliveredSummary(done.number, done.deliveryFee)
                }
                openId = null
                // **«انت عند باب البناية؟»** (قرارُ المالك ٢٠٢٦-١٠-٢١) — لطلبٍ له زبونٌ وعنوان.
                val delivered = state.mine.firstOrNull { it.id == id }
                if (delivered != null && delivered.kind != "merchant_delivery") askEntranceFor = id
            }
            detail = detail.copy(busy = false)
            reload()
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **«سلّمت البضاعة» — نهايةُ مشوار الإرجاع** (قرارُ المالك ٢٠٢٦-١٠-٠٣)
    // ══════════════════════════════════════════════════════════════════
    //
    // **يُرسل موضعَه إن عُرف** — والخادمُ يكتب الوقتَ والموضعَ فتراهما الإدارة.
    // **ثمّ يخرج الطلبُ من قائمته** فيُعاد إلى الطلبات.
    fun handGoods() {
        val id = currentId() ?: return
        if (detail.busy) return
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            val at = navSession.lastGoodFix?.let { it.lat to it.lng }
                ?: LastPoint.value?.let { it.lat to it.lng }
            if (pending.isNotEmpty()) flushPending()
            val offlineNow = pending.any { it.orderId == id } || !com.rahalgo.ui.Net.online
            try {
                if (offlineNow) throw java.io.IOException("offline")
                backend.driver.goodsHanded(id, at?.first, at?.second)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                // **بلا إنترنت يُحفظ ويُرسَل حين تعود** (٢٠٢٦-١٠-٣٠) — والمشوارُ يُغلق أمامه.
                if (StepRetry.retriable(e)) {
                    queueStep(id, StepQueue.GOODS, StepRetry.newKey(), at)
                    detail = detail.copy(busy = false)
                    return@launch
                }
                detail = detail.copy(busy = false, error = describe(e))
                refresh()
                return@launch
            }
            openId = null
            // **ويخرج المشوارُ من يده الآن لا بعد القراءة** (تجربةُ القبول ٢٠٢٦-١٠-٠٣): سائقٌ
            // موقوفٌ بقي على «جاري حساب الطريق…» ستَّ عشرةَ ثانية والخادمُ قد كتب التسليم.
            state = state.copy(mine = state.mine.filterNot { it.id == id })
            detail = detail.copy(busy = false)
            reload()
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **ما يضيفه السائقُ للخريطة** (قرارات المالك ٢٠٢٦-١٠-٢١)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كلُّها من موقعه الآن** — هو واقفٌ عند الباب أو الطريق أو المعلم، **وموقعُه أدقُّ من
    // إصبعٍ على خريطة.** والنتيجةُ تُقال له بسطرٍ قصير.

    /** **بعد التسليم: «انت عند باب البناية؟»** — فارغٌ لا سؤال. */
    var askEntranceFor by mutableStateOf<String?>(null)
        private set

    /**
     * **مكانُه الآن** — قراءةُ الملاحة ما دامت شغّالة، وإلّا موضعُ الدوام إن كان حديثاً (`pickHere`).
     * **كانت قراءةُ الملاحة تُؤخذ وهي مطفأة** فيُحفظ المعلمُ بين طلبين عند آخر زبون (٢٠٢٦-١١-٠٥).
     */
    private fun hereNow(): Pair<Double, Double>? = pickHere(
        following = following,
        nav = navSession.lastGoodFix?.let { it.lat to it.lng },
        last = LastPoint.value,
        nowElapsedMs = android.os.SystemClock.elapsedRealtime(),
    )

    /**
     * **وموضعٌ جديدٌ من النظام إن لم يكن عندنا** — خارجَ الورديّة لا يُتتبَّع السائق (شُهد
     * على الجهاز ٢٠٢٦-١٠-٢١: «أضف معلم» لم يُرسَل). **عشرُ ثوانٍ ثمّ لا شيء.**
     */
    @android.annotation.SuppressLint("MissingPermission")
    private suspend fun hereFresh(): Pair<Double, Double>? = hereNow() ?: runCatching {
        kotlinx.coroutines.withTimeoutOrNull(10_000) {
            kotlinx.coroutines.suspendCancellableCoroutine<android.location.Location?> { cont ->
                val cancel = com.google.android.gms.tasks.CancellationTokenSource()
                cont.invokeOnCancellation { cancel.cancel() }
                com.rahalgo.map.RgLocation.client(getApplication<Application>())
                    .getCurrentLocation(com.google.android.gms.location.Priority.PRIORITY_HIGH_ACCURACY, cancel.token)
                    .addOnCompleteListener { t ->
                        if (cont.isActive) cont.resumeWith(Result.success(if (t.isSuccessful) t.result else null))
                    }
            }
        }?.let { it.latitude to it.longitude }
    }.getOrNull()

    /**
     * **موضعُ المعلم يُقاس الآن** (مراجعة ٢٠٢٦-١١-٠٥، `pickLandmarkHere`) — `LastPoint` وقتُ
     * وصولٍ لا قياس، وبين الطلبات تُجمَّع القراءاتُ حتّى دقيقتين. **فالملاحةُ ما دامت شغّالة،
     * وإلّا قراءةٌ عمرُها عشرُ ثوانٍ فأقلّ في مهلة عشر ثوانٍ، وإلّا آخرُ موضعٍ حديث.**
     */
    @android.annotation.SuppressLint("MissingPermission")
    private suspend fun landmarkHere(): Pair<Double, Double>? {
        val nav = navSession.lastGoodFix?.let { it.lat to it.lng }
        val fresh = if (following && nav != null) null else runCatching {
            kotlinx.coroutines.withTimeoutOrNull(HERE_FRESH_TIMEOUT_MS) {
                kotlinx.coroutines.suspendCancellableCoroutine<android.location.Location?> { cont ->
                    val cancel = com.google.android.gms.tasks.CancellationTokenSource()
                    cont.invokeOnCancellation { cancel.cancel() }
                    val req = com.google.android.gms.location.CurrentLocationRequest.Builder()
                        .setPriority(com.google.android.gms.location.Priority.PRIORITY_HIGH_ACCURACY)
                        .setMaxUpdateAgeMillis(HERE_FRESH_MAX_AGE_MS)
                        .setDurationMillis(HERE_FRESH_TIMEOUT_MS)
                        .build()
                    com.rahalgo.map.RgLocation.client(getApplication<Application>())
                        .getCurrentLocation(req, cancel.token)
                        .addOnCompleteListener { t ->
                            if (cont.isActive) cont.resumeWith(Result.success(if (t.isSuccessful) t.result else null))
                        }
                }
            }?.takeIf {
                measuredJustNow(it.elapsedRealtimeNanos, android.os.SystemClock.elapsedRealtimeNanos())
            }?.let { it.latitude to it.longitude }
        }.getOrNull()
        return pickLandmarkHere(
            following = following,
            nav = nav,
            fresh = fresh,
            last = LastPoint.value,
            nowElapsedMs = android.os.SystemClock.elapsedRealtime(),
        )
    }

    fun saveEntrance() {
        val id = askEntranceFor ?: return
        askEntranceFor = null
        val app = getApplication<Application>()
        viewModelScope.launch {
            val at = hereFresh()
            if (at == null) {
                com.rahalgo.ui.Flash.fail(app.getString(R.string.map_need_location))
                return@launch
            }
            try {
                val saved = backend.driver.saveEntrance(id, at.first, at.second)
                com.rahalgo.ui.Flash.ok(app.getString(if (saved) R.string.entrance_saved else R.string.entrance_asked_customer))
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: com.rahalgo.shared.net.ApiClient.ApiException) {
                com.rahalgo.ui.Flash.fail(
                    if (e.body.code == "entrance_too_far") app.getString(R.string.entrance_too_far) else describe(e),
                )
            } catch (e: Exception) {
                com.rahalgo.ui.Flash.fail(describe(e))
            }
        }
    }

    fun skipEntrance() {
        // **وزرُّ «إي، احفظ الباب» يُغلق النافذةَ قبل الحفظ** (`ConfirmDialog`: onDismiss ثمّ
        // onConfirm) — فكان الحفظُ لا يجد طلباً ولا يُرسَل شيء (شُهد على الجهاز ٢٠٢٦-١٠-٢١).
        // **فالتراجعُ ينتظر دورةً**: إن تبعه حفظٌ في الضغطة نفسها أخذ الطلبَ قبله.
        val id = askEntranceFor ?: return
        viewModelScope.launch {
            kotlinx.coroutines.yield()
            if (askEntranceFor == id) askEntranceFor = null
        }
    }

    /** **«الطريق مسكّر هون»** — من موقعه. */
    fun reportRoadClosure(reason: String) {
        val app = getApplication<Application>()
        viewModelScope.launch {
            val at = hereFresh()
            if (at == null) {
                com.rahalgo.ui.Flash.fail(app.getString(R.string.map_need_location))
                return@launch
            }
            try {
                backend.driver.reportRoadClosure(at.first, at.second, reason)
                com.rahalgo.ui.Flash.ok(app.getString(R.string.closure_sent))
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                com.rahalgo.ui.Flash.fail(describe(e))
            }
        }
    }

    /** **«أضف معلم»** — من موقعه، بانتظار الإدارة. */
    /** **المعلمُ في الطريق** — والزرُّ معطَّلٌ حتّى يجيء الردّ، فلا يصل مرّتين. */
    var landmarkSending by mutableStateOf(false)
        private set

    /**
     * **معالمُه اليوم من المطلوب** (قرارُ المالك ٢٠٢٦-١١-٠٥: «كل سائق باليوم اقل شي 5 معالم») —
     * سطرٌ فوق صفحة «أضف معلماً»، **ويُحدَّث من ردّ كلّ إرسال.** وفارغٌ قبل أن يُقرأ.
     */
    var landmarkToday by mutableStateOf<com.rahalgo.shared.driver.LandmarkToday?>(null)
        private set

    /** **يُقرأ عند فتح الصفحة** — وتعذُّرُه لا يمنع الإرسال: السطرُ يغيب وحسب. */
    fun loadLandmarkToday() {
        viewModelScope.launch {
            try {
                landmarkToday = backend.driver.landmarksToday()
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                android.util.Log.w("RahalGo/معالم", "تعذّر عدُّ معالم اليوم", e)
            }
        }
    }

    fun suggestLandmark(name: String, kind: String, done: () -> Unit) {
        if (landmarkSending) return
        landmarkSending = true
        val app = getApplication<Application>()
        viewModelScope.launch {
            try {
                val at = landmarkHere()
                if (at == null) {
                    com.rahalgo.ui.Flash.fail(app.getString(R.string.map_need_location))
                    return@launch
                }
                val r = backend.driver.suggestLandmark(name.trim(), kind, at.first, at.second)
                if (r.quota > 0 || r.today > 0) {
                    landmarkToday = com.rahalgo.shared.driver.LandmarkToday(today = r.today, quota = r.quota)
                }
                // **ونصُّ الخادم يقول «انحسب ✓ — معالمك اليوم: ٣ من ٥»** — وغيابُه يقع على نصّنا.
                com.rahalgo.ui.Flash.ok(r.notice.trim().ifEmpty { app.getString(R.string.landmark_sent) })
                done()
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                com.rahalgo.ui.Flash.fail(describe(e))
            } finally {
                landmarkSending = false
            }
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **«اطلب موقع الزبون المباشر»** (قرارُ المالك ٢٠٢٦-١٠-٢١)
    // ══════════════════════════════════════════════════════════════════
    //
    // **يُسأل الزبونُ ثانيةً ويصله إشعار** — وإن رفض أوّلَ مرّةٍ بالخطأ. **ويُقال للسائق
    // كم بقي له**، **ولماذا رُدّ** (انتظرْ دقيقتين · نفدت الثلاث).
    fun requestLive() {
        val id = currentId() ?: return
        viewModelScope.launch {
            val app = getApplication<Application>()
            try {
                val left = backend.driver.requestLiveLocation(id)
                com.rahalgo.ui.Flash.ok(app.getString(R.string.trip_live_requested, left))
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: com.rahalgo.shared.net.ApiClient.ApiException) {
                com.rahalgo.ui.Flash.fail(
                    when (e.body.code) {
                        "live_request_too_soon" -> app.getString(R.string.trip_live_request_wait)
                        "live_request_limit" -> app.getString(R.string.trip_live_request_limit)
                        else -> describe(e)
                    },
                )
            } catch (e: Exception) {
                com.rahalgo.ui.Flash.fail(describe(e))
            }
        }
    }

    /** يسأل المحرّك أيّ الأسباب تصلح في هذا الحال. */
    fun askFail() {
        val order = state.mine.firstOrNull { it.id == openId }
            ?: state.mine.firstOrNull()
            ?: detail.order
        // ══════════════════════════════════════════════════════════════
        // **والنافذةُ تُفتح دائماً — لا الطارئُ بدلَها** (فحصُ زرّ «لدي مشكلة» ٢٠٢٦-١٠-٠٢)
        // ══════════════════════════════════════════════════════════════
        //
        // **كانت القائمةُ الفارغةُ تفتح الطارئَ مباشرةً** — قبل الاستلام وبعده — فلا يرى
        // السائقُ «تعطّلت الدرّاجة» ولا سواها، **ويُرسل فينتهي دوامُه صامتاً.** وسقوطُ الشبكة
        // كان يفعل الشيءَ نفسَه عند المتجر والباب. **فتُفتح النافذةُ بما وُجد، وسقوطُها يُقال.**
        detail = detail.copy(
            order = order, failReasons = emptyList(), problemError = "",
            problemStatus = order.status, notice = "",
        )
        viewModelScope.launch {
            try {
                val reasons = backend.driver.failReasons(order.status, order.id)
                detail = detail.copy(
                    failReasons = reasons,
                    reasonsAtMs = android.os.SystemClock.elapsedRealtime(),
                )
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                if (detail.failReasons != null) detail = detail.copy(problemError = describe(e))
            }
        }
    }

    fun dismissFail() {
        detail = detail.copy(failReasons = null, problemError = "")
    }

    private fun stageReport(id: String, code: String) {
        val key = state.mine.firstOrNull { it.id == id }?.let(ReportNotice::key) ?: (id + "/")
        detail = detail.copy(failReasons = null, busy = true, error = "", notice = "")
        viewModelScope.launch {
            detail = try {
                backend.driver.stageReport(id, code)
                detail.copy(
                    busy = false,
                    notice = getApplication<android.app.Application>()
                        .getString(com.rahalgo.driver.R.string.report_sent),
                    noticeFor = key,
                )
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                detail.copy(busy = false, error = describe(e))
            }
        }
    }

    fun fail(reason: String) {
        val id = currentId() ?: return
        val kind = detail.failReasons?.firstOrNull { it.code == reason }?.kind
        // **والبلاغُ لا يمسّ الطلب** — يصل العمليات ويبقى الطلبُ معه.
        if (kind == "report") {
            stageReport(id, reason)
            return
        }
        // **والتركُ قبل الاستلام بسببه** — يذهب الطلبُ لغيره ويُغلَق دوامُه (الخادم).
        if (kind == "release") {
            detail = detail.copy(failReasons = null)
            releaseWith(reason)
            return
        }
        detail = detail.copy(failReasons = null, busy = true, error = "")
        viewModelScope.launch {
            try {
                StepRetry.send(StepRetry.newKey()) { key ->
                    backend.driver.transition(id, "failed", reason = reason, idempotencyKey = key)
                }
                openId = null
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                detail = detail.copy(busy = false, error = describe(e))
                refresh()
                return@launch
            }
            detail = detail.copy(busy = false)
            reload()
        }
    }


    /**
     * ══════════════════════════════════════════════════════════════════
     * **حال الرحلة — مشتقّ لا محفوظ**
     * ══════════════════════════════════════════════════════════════════
     *
     * **والخطوة تُقرأ من حال الطلب في المحرّك** لا من راية في الجهاز:
     * **من حفظها عنده** رأى «استلمت» وقد أُلغي الطلب من المكتب.
     *
     * **والطلب المعروض هو المفتوح** — وإن لم يُفتح شيء فأوّل ما في يده:
     * **من له طلب واحد لا يُطلب منه أن يختاره.**
     */
    fun trip(driver: LastPoint.Point?): TripState {
        val order = state.mine.firstOrNull { it.id == openId } ?: state.mine.firstOrNull()
            ?: return TripState(justDelivered = justDelivered)
        val line = route?.points.orEmpty().mapNotNull {
            if (it.size >= 2) LatLng(it[0], it[1]) else null
        }
        return TripState(
            order = order,
            // **والمسار يُفضَّل على الخطّ المستقيم** — وفارغٌ يعني أنّ
            // المحرّك لم يردّ، **فيُرسم المستقيمُ ولا تبقى الخريطةُ
            // بلا خطّ.**
            routeLine = line,
            routeM = route?.takeIf { it.available }?.distanceM ?: -1.0,
            routeSec = route?.takeIf { it.available }?.durationS ?: -1.0,
            // **وبياناتُ الملاحة تُحوَّل هنا مرّةً** — المرحلة ٣أ.
            navRoute = com.rahalgo.driver.trip.NavRouteMapper.toNavRoute(route),
            // **وهويّتُه معه** — فلا يُقاد مسارٌ لا يُعرف بماذا يُقارَن.
            navRouteId = route?.routeId?.takeIf { it.isNotEmpty() },
            // **وخياراتُ المسار** — إغلاقُ واجهة ٧.
            routeChoices = routeChoices,
            choicePreview = choicePreview,
            choiceStale = choiceStale,
            committedRoute = committedRoute,
            installReason = lastInstallReason,
            step = com.rahalgo.driver.trip.tripStepOf(order),
            // ══════════════════════════════════════════════════════════
            // **وما بقي يتبدّل بتبدّل الوجهة**
            // ══════════════════════════════════════════════════════════
            //
            // **قبل الاستلام المسافةُ إلى المتجر، وبعده طولُ المشوار
            // إلى الزبون.**
            //
            // **والأولى كانت تغيب دائماً** (شكوى المالك ٢٠٢٦-٠٨-١٥:
            // «المسافةُ إلى المتجر لا تظهر أبداً، فقط المسافةُ إلى
            // الزبون»).
            //
            // **وسببُها أنّ المحرّك يقيسها من موضعٍ مخزَّنٍ في القاعدة**
            // (`to_pickup_m`) **يشترط ألّا يزيد عمرُه على ربع ساعة** —
            // ومن لم تُرسل خدمتُه موضعَه بعدُ **يُردّ له `-1`.**
            //
            // **والثانيةُ لا تحتاج موضعَه أصلاً** — من المتجر إلى الباب،
            // نقطتان ثابتتان. **فتظهر دائماً وتغيب الأولى دائما.**
            //
            // **والجهازُ يعرف موضعَه الآن** — أدقَّ ممّا في القاعدة
            // وأحدث. **فيُحسب عليه**، ولا يبقى السائقُ بلا رقمٍ وهو
            // يقود إلى المتجر.
            //
            // ══════════════════════════════════════════════════════════
            // **والثانيةُ كانت تكذب — وهي أخطرُ من الغياب**
            // ══════════════════════════════════════════════════════════
            //
            // (شكوى المالك ٢٠٢٦-٠٨-١٥: «هناك خطأٌ فادحٌ بالمسافات».)
            //
            // **`leg_m` طولُ المشوار من المتجر إلى الباب** — **نقطتان
            // ثابتتان لا تتبدّلان بحركة السائق.** فكانت الشاشةُ تقول
            // «٢٫٩ كم» وهو ينطلق، **وتقول «٢٫٩ كم» وهو أمام الباب.**
            //
            // **ورقمٌ لا ينقص لا يُقرأ مسافةً باقية** — يُقرأ عطباً في
            // التطبيق، **أو يُصدَّق فيُخطئ في وقتِ وصولٍ يقوله للزبون.**
            //
            // **وما بقي يُقاس من حيث هو الآن** — وهذا ما يعرفه الجهازُ
            // وحدَه.
            remainingM = when (order.status) {
                "assigned", "at_pickup" ->
                    away(driver, order.navLat, order.navLng)
                        .takeIf { it >= 0 } ?: order.toPickupM

                // **ونقطةٌ مجهولةٌ لا مسافةَ إليها** — المكتوبُ موقعُ المتجر.
                else -> com.rahalgo.driver.trip.dropoffPoint(order)?.let { (la, ln) ->
                    away(driver, la, ln).takeIf { it >= 0 } ?: order.legM
                } ?: -1.0
            },
            // **والسرعة من المحرّك لا من الشيفرة** — تُضبط للمدينة كلّها.
            avgSpeedKmh = state.me?.avgSpeedKmh ?: 0,
            requirePhoto = state.me?.requirePhoto ?: false,
            agreeOpen = agreeOpen,
            agreeEdit = agreeEdit,
            agreeError = agreeError,
            priceEditOpen = priceEditOpen,
            priceEditError = priceEditError,
            editRequestOpen = editRequestOpen,
            editRequestError = editRequestError,
            editRequest = editRequest?.takeIf { editRequestOrder == order.id },
            feeRequestOpen = feeRequestOpen,
            feeRequestError = feeRequestError,
            feeRequest = feeRequest?.takeIf { feeRequestOrder == order.id },
            emergencyOpen = emergencyOpen,
            emergencyBusy = emergencyBusy,
            emergencyError = emergencyError,
            stops = state.mine.map { Stop(it.id, it.number) },
            // **وأوّل عرضٍ معروضٍ عليه وهو في رحلة** — وما رُفض لا يعود.
            // ══════════════════════════════════════════════════════════
            // **وعرضٌ واحدٌ في الرحلة لا خمسة**
            // ══════════════════════════════════════════════════════════
            //
            // (قرارُ المالك ٢٠٢٦-٠٨-١٥: «في خمسةُ طلباتٍ على نفس طريق
            //  السائق — مسموحٌ يظهر له طلبٌ واحدٌ فقط يأخذه أو يتركه،
            //  ما في داعٍ تظلّ تظهر له كلَّ الطلبات التي على طريقه».)
            //
            // **وكان يُعرض التالي كلّما رفض** — خمسةُ طلباتٍ على طريقه
            // تعني خمسَ لافتاتٍ متتاليةً وهو يقود. **ورفضٌ يُجيب عنه
            // سؤالٌ آخرُ ليس رفضا، هو مساومة.**
            //
            // **وأولويّتُه طلبٌ واحد**: يُعرض، فإن أخذه انتهى الأمر،
            // **وإن تركه لم يُسأل ثانيةً حتّى تنتهي هذه الرحلة.**
            //
            // **والباقي في الطابور لغيره** — لا يضيع شيء.
            onRouteOffer = if (offerSpent) {
                null
            } else {
                state.offers.firstOrNull { it.id !in dismissedOffers }
            },
            // ══════════════════════════════════════════════════════════
            // **يعرف بنفسه أنّك وصلت**
            // ══════════════════════════════════════════════════════════
            //
            // (البند الخامس في قائمة المالك ٢٠٢٦-٠٨-١٢.)
            //
            // **ولا يُحرّك الطلب بنفسه**: قربٌ ليس وصولا — قد يمرّ من
            // الشارع، **وطلبٌ يمشي خطوةً بلا أن يضغطها صاحبه** يُفقده
            // الثقة بالتطبيق كلِّه. **فيُقترح ويُضغط.**
            nearDestination = near(driver, order) == true,
            locationKnown = near(driver, order) != null,
            failReasons = detail.failReasons,
            problemError = detail.problemError,
            reasonsAtMs = detail.reasonsAtMs,
            problemStatus = detail.problemStatus,
            // **والخبرُ لطلبه ومرحلته وحدَهما** — لا يتبع السائقَ إلى الطلب التالي.
            awaitingOffice = order.status == "at_pickup" && order.doorInstruction.isEmpty() &&
                detail.noticeFor == ReportNotice.key(order) && detail.notice.isNotEmpty(),
            // **وردُّ الإدارة يُنهي «وصل بلاغك»** (٢٠٢٦-١٠-٠٣) — كان يبقى فوق أمرها.
            notice = if (detail.noticeFor == ReportNotice.key(order) && order.doorInstruction.isEmpty()) {
                detail.notice
            } else {
                ""
            },
            driver = driver?.let { LatLng(it.lat, it.lng) },
            // **ونقطة المتجر قد تغيب** — متجرٌ قديمٌ بلا دبّوس:
            // **فتُرسم الرحلة بنقطتين** بدل أن تسقط الشاشة.
            pickup = order.navLat?.let { la -> order.navLng?.let { ln -> LatLng(la, ln) } },
            // **ولا دبّوسَ لبابٍ لا يُعرف** — «لدي توصيلة» بلا نقطة.
            dropoff = com.rahalgo.driver.trip.dropoffPoint(order)?.let { (la, ln) -> LatLng(la, ln) },
            // **وموقعُ الزبون الآن** (٢٠٢٦-١٠-١٦) — علامةٌ ثانيةٌ بعد الاستلام، **وآخرُ موقعٍ معروفٍ يبقى
            // ولو شاخ** (قرارُ المالك ٢٠٢٦-١٢-٠١). **و`liveTick` يُقرأ هنا** فتُعاد قراءةُ العمر كلَّ نبضة.
            customerLive = order.customerLive
                ?.takeIf { liveTick >= 0 }
                ?.let { LatLng(it.lat, it.lng) },
            liveOld = order.customerLive?.let {
                !com.rahalgo.driver.trip.liveFresh(it, System.currentTimeMillis())
            } == true,
            liveAgeSec = order.customerLive
                ?.let { com.rahalgo.driver.trip.liveAgeSec(it, System.currentTimeMillis()) } ?: -1L,
            liveAccuracyM = order.customerLive?.accuracyM,
            livePrecise = order.customerLive?.precise == true,
            liveSwitched = liveDoor(order) != null,
            liveStale = liveStaleFor == order.id && liveDoor(order) == null,
            customerOnApp = order.kind == "standard" || order.kind == "custom",
            door = (liveDoor(order) ?: com.rahalgo.driver.trip.dropoffPoint(order))
                ?.let { (la, ln) -> LatLng(la, ln) },
            busy = detail.busy,
            // ══════════════════════════════════════════════════════════
            // **وخطأُ قبولِ العرض يصل الرحلةَ أيضاً**
            // ══════════════════════════════════════════════════════════
            //
            // (كشفته دورةٌ حقيقيّةٌ على المحاكي ٢٠٢٦-٠٨-١٣.)
            //
            // **ضُغط «موافق» في لافتة «طلبٌ على طريقك» فرُدَّ**
            // بـ`too_many_active_orders` — **ولم يظهر شيء**: اللافتةُ
            // تبقى، والزرُّ يُضغط ولا يقع فعلٌ ولا كلمة.
            //
            // **والسببُ أنّ القبولَ يكتب خطأه في حال القائمة**
            // (`state.error`) **والرحلةُ تقرأ حال التفصيل وحدَه** —
            // فيضيع بين حالين.
            //
            // **وزرٌّ يُضغط فلا يقع شيءٌ ولا يُقال لماذا يُقرأ عطباً في
            // التطبيق** — ثمّ يُعاد الضغطُ ويُعاد.
            error = detail.error.ifEmpty { state.actionError },
            suspended = state.me?.suspended == true,
            queued = pending.any { it.orderId == order.id },
        )
    }

    /**
     * **أهو على بُعد خطواتٍ من وجهته؟**
     *
     * **وثمانون مترا لا عشرة**: دقّة القمر في المدينة بين خمسة وعشرين
     * مترا، **ومن ضيّق الحدّ** لم يقترح شيئا على من يقف عند الباب.
     *
     * **والمسافة من دالّة النظام** — لا حساب مثلّثات بأيدينا: **خطأ في
     * سطر منه يزيح الوصول مئات الأمتار.**
     */
    /**
     * **كم بينه وبين وجهته — من موضعه الآن.**
     *
     * **وهو خطٌّ مستقيمٌ لا طريق** — أقصرُ من الواقع، **ولا يُدّعى غيرَ
     * ذلك**: الرقمُ الصحيحُ يأتي من محرّك المسارات حين يُضبط.
     *
     * **لكنّه ينقص وهو يقود** — **وهو ما يجعله مسافةً باقية.**
     *
     * **وسالبٌ يعني «لا يُعرف»** — لا صفر: **صفرٌ يقول «أنت هناك»،
     * والجهلُ ليس قربا.**
     */
    private fun away(driver: LastPoint.Point?, lat: Double?, lng: Double?): Double {
        if (driver == null || lat == null || lng == null) return -1.0
        val out = FloatArray(1)
        android.location.Location.distanceBetween(driver.lat, driver.lng, lat, lng, out)
        return out[0].toDouble()
    }

    /**
     * **أهو عند وجهته؟** — `null`: لا موضعَ يُعرف (فلا يُخفى عنه الزرّ).
     *
     * **والموضعُ الأحدثُ أوّلاً**: قراءةُ الملاحة المقبولة (ثانيةً بثانية) قبل
     * موضع الدوام (قد يكون عمرُه دقيقة).
     */
    private fun near(shift: LastPoint.Point?, order: DriverOrder): Boolean? {
        val fix = if (following) navSession.lastGoodFix else null
        val driver = fix?.let { LastPoint.Point(it.lat, it.lng) } ?: shift ?: return null
        // **والوجهةُ من دالّةٍ صافيةٍ تُختبر** (`arrivalPoint`) — ونقطةٌ مجهولةٌ
        // («لدي توصيلة» بلا نقطة) «لا يُعرف» لا «بعيد»: **الزرُّ يبقى ظاهراً.**
        val target = when (val p = com.rahalgo.driver.trip.arrivalPoint(order, liveDoor(order))) {
            com.rahalgo.driver.trip.ArrivalPoint.NotArriving -> return false
            com.rahalgo.driver.trip.ArrivalPoint.Unknown -> return null
            is com.rahalgo.driver.trip.ArrivalPoint.At -> p
        }
        val out = FloatArray(1)
        android.location.Location.distanceBetween(driver.lat, driver.lng, target.lat, target.lng, out)
        if (out[0] <= ARRIVAL_SHOW_M) return true
        // ══════════════════════════════════════════════════════════════
        // **ونهايةُ الطريق قربَ الدبّوس وصولٌ أيضاً** (بلاغُ المالك ٢٠٢٦-١٠-٠٣: «لا زرّ وصلت ولم يتحوّل
        // تلقائيّاً»)
        // ══════════════════════════════════════════════════════════════
        //
        // **دبّوسُ المتجر قد يقع داخلَ بناءٍ أو خلفَه** — والطريقُ ينتهي على أقرب شارعٍ إليه. **ومن وقف
        // عند نهاية الطريق وصل**، ولو بقي بينه وبين الدبّوس مئةُ متر. **وما زاد على ذلك نهايةُ طريقٍ
        // لا تخصّ هذه الوجهة.**
        val end = navSession.route?.geometry?.lastOrNull() ?: return false
        val endToTarget = FloatArray(1)
        android.location.Location.distanceBetween(end.lat, end.lng, target.lat, target.lng, endToTarget)
        if (endToTarget[0] > ROUTE_END_ARRIVAL_M) return false
        val toEnd = FloatArray(1)
        android.location.Location.distanceBetween(driver.lat, driver.lng, end.lat, end.lng, toEnd)
        return toEnd[0] <= ARRIVAL_AT_ROUTE_END_M
    }

    /**
     * **يرسل صورة التسليم** — ثمّ يحرّك الطلب إلى «سُلّم».
     *
     * **والخطوة بعدها لا قبلها**: المحرّك يرفض «سُلّم» بلا إثبات حين
     * يُفعَّل الإعداد، **ومن حرّك أوّلا** ردّه بخطأ وهو يحمل الصورة.
     */
    fun sendProof(jpeg: ByteArray, point: LastPoint.Point?) {
        val id = currentId() ?: return
        if (detail.busy) return
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                backend.driver.sendProof(
                    id, jpeg, point?.lat, point?.lng, point?.mocked == true,
                    accuracyM = point?.accuracyM,
                )
                StepRetry.send(StepRetry.newKey()) { key ->
                    backend.driver.transition(id, "delivered", idempotencyKey = key, deliveryCode = deliveryCode, shamcash = shamcash)
                }
                openId = null
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                // **«سلّمت» لا تُحفظ** — تحتاج الخادمَ يفحص الكود. فيُقال للسائق بوضوح.
                detail = detail.copy(
                    busy = false,
                    error = if (StepRetry.retriable(e)) offlineDeliverText() else describe(e),
                )
                refresh()
                return@launch
            }
            detail = detail.copy(busy = false)
            reload()
        }
    }

    private fun offlineDeliverText(): String =
        getApplication<Application>().getString(R.string.deliver_needs_net)


    // ══════════════════════════════════════════════════════════════════
    // **حديث الطلب**
    // ══════════════════════════════════════════════════════════════════
    //
    // **وفارغ يعني أنّه غير مفتوح** — لا حديث بلا طلب.
    var chat by mutableStateOf<ChatState?>(null)
        private set

    // ══════════════════════════════════════════════════════════════════
    // **جلبُ البدائل — ولا تنتظره الملاحة**
    // ══════════════════════════════════════════════════════════════════
    //
    // (البنود ٢ و٣ و٤.)
    //
    // **أمرُ المالك نصّاً**: «Primary navigation must not wait for
    // alternative computation».
    //
    // **فـ`loadRoute` تبقى كما هي** — تجلب الموصى به وتُسلّمه، **والملاحةُ
    // تعمل.** ثمّ تُطلب البدائلُ في نداءٍ مستقلٍّ عند أحداثٍ بعينها.
    //
    // **ولا تُطلب في حلقةِ الهرتز** ولا أثناء إعادة الحساب (البند ٤).

    /**
     * **يطلب البدائل** — عند حدثٍ لا في حلقة.
     *
     * **ولا يُنشَر ردٌّ إلّا إن كان سياقُه هو الحاضر** (البند ٢):
     * التسلسلُ، والطلبُ، والوجهةُ، والجيلُ، **وتوافقُ الموصى به.**
     *
     * @param reason **لماذا نطلب** — واختيارُ السائق لا يطلب (البند ٦).
     * @param navRouteFingerprint **بصمةُ ما تقوده الملاحةُ الآن.**
     */
    /**
     * ══════════════════════════════════════════════════════════════════
     * **طريقٌ أفضلُ أثناء السير** — يُعرض ولا يُفرض
     * ══════════════════════════════════════════════════════════════════
     *
     * (طلبُ المالك ٢٠٢٦-١٠-٠٢: «يطلع طريقاً أزرقَ باهتاً والشخصُ يختار أو يبقى على مساره».)
     *
     * **يُسأل الخادمُ من موضعه الآن**، ويُقاس كلُّ ما ردّه على **ما بقي من طريقه** (`BetterRoute`):
     * ما يوفّر ٣٠ ثانيةً وعُشرَ الباقي يُعرض بديلاً بنقطة افتراقه على طريقه، **وما سواه يُترك.**
     */
    fun checkBetterRoute(
        generation: Long,
        target: com.rahalgo.navigation.RouteTarget,
        lat: Double,
        lng: Double,
    ) {
        val id = currentId() ?: return
        val current = navSession.route ?: return
        val nav = navSession.nav ?: return
        val progressM = nav.progress?.progressM ?: return
        val remainingSec = nav.remainingSec
        if (remainingSec <= 0) return
        altJob?.cancel()
        altJob = viewModelScope.launch {
            val fetched = try {
                backend.driver.route(id, lat, lng, alternatives = true, heading = routeHeading())
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                null
            }
            if (fetched == null || !fetched.available) return@launch
            // **والجيلُ تبدّل أثناء الطلب ⇒ الردُّ لطريقٍ لم يعد طريقَه.**
            if (navGeneration != generation || currentId() != id) return@launch
            val built = com.rahalgo.driver.trip.RouteChoicesMapper.toChoices(
                route = fetched,
                setId = id + ":" + generation + ":" + target.name + ":better:" + (++altSeq),
                generation = generation,
                originLat = lat,
                originLng = lng,
            ) ?: return@launch
            val better = com.rahalgo.navigation.BetterRoute.evaluate(
                current, progressM, remainingSec, built.all,
            )
            Log.i(
                "RahalGo/بدائل",
                "بحثٌ أثناء السير: مرشّحون=" + built.all.size + " أفضل=" + better.size +
                    " باقٍ=" + remainingSec.toInt() + "ث",
            )
            if (better.isEmpty()) return@launch
            val remainingM = (current.totalM - progressM).coerceAtLeast(0.0)
            routeChoices = built.copy(
                recommended = com.rahalgo.navigation.RouteOption(
                    routeId = java.lang.Long.toHexString(com.rahalgo.navigation.RouteFingerprint.of(current)),
                    route = current,
                    engineDurationS = remainingSec,
                    distanceM = remainingM,
                ),
                alternatives = better,
                selectedRouteId = null,
            )
            choicesAtMs = android.os.SystemClock.elapsedRealtime()
            choicesTarget = target
            choicePreview = null
            choiceStale = false
        }
    }

    fun loadAlternatives(
        generation: Long,
        target: com.rahalgo.navigation.RouteTarget,
        originLat: Double,
        originLng: Double,
        reason: com.rahalgo.navigation.RouteInstallReason =
            com.rahalgo.navigation.RouteInstallReason.INITIAL,
        navRouteFingerprint: Long = 0L,
        currentGeometry: List<com.rahalgo.navigation.GeoPoint> = emptyList(),
    ) {
        // **واختيارُ السائق لا يُطلق جلباً** — البند ٦.
        if (!reason.fetchesAlternatives) return

        val id = currentId() ?: return

        val request = com.rahalgo.navigation.RouteChoiceGate.RequestContext(
            seq = ++altSeq,
            orderId = id,
            target = target,
            generation = generation,
            navRouteFingerprint = navRouteFingerprint,
        )

        // **وتُلغى السابقةُ** — ولا يُعتمد عليها وحدَها.
        altJob?.cancel()
        altJob = viewModelScope.launch {
            val fetched = try {
                backend.driver.route(id, originLat, originLng, alternatives = true)
            } catch (e: kotlinx.coroutines.CancellationException) {
                /**
                 * **والإلغاءُ يُمرَّر لا يُبتلع** — البند ٥.
                 *
                 * **`runCatching` تلتقط `Throwable`** ومنه
                 * `CancellationException`. **فمهمّةٌ أُلغيت تبدو
                 * ساقطةً**، والكوروتينُ لا يعلم أنّه أُلغي.
                 */
                throw e
            } catch (e: Exception) {
                // **وسقوطُ الجلب صامت** — البند ٣٠: لا شاشةَ خطأ.
                null
            }

            if (fetched == null || !fetched.available) return@launch

            val built = com.rahalgo.driver.trip.RouteChoicesMapper.toChoices(
                route = fetched,
                setId = id + ":" + generation + ":" + target.name + ":" + request.seq,
                generation = generation,
                originLat = originLat,
                originLng = originLng,
            ) ?: return@launch

            /**
             * **والبوّابةُ قبل النشر** — البندان ٢ و٣.
             *
             * **ولا يظهر ولو للحظة**: الفحصُ قبل أن تُسنَد
             * `routeChoices`، **لا بعدها.**
             */
            val now = com.rahalgo.navigation.RouteChoiceGate.RequestContext(
                seq = altSeq,
                orderId = currentId() ?: "",
                target = choicesTargetNow(),
                generation = navGeneration,
                navRouteFingerprint = navRouteFingerprint,
            )
            val verdict = com.rahalgo.navigation.RouteChoiceGate.verdict(
                request = request,
                latestSeq = altSeq,
                now = now,
                recommendedFingerprint =
                    com.rahalgo.navigation.RouteFingerprint.of(built.recommended.route),
                alternativeCount = built.alternatives.size,
                recommendedGeometry = built.recommended.route.geometry,
                currentGeometry = currentGeometry.ifEmpty { null },
            )
            lastGateReject = verdict
            if (!com.rahalgo.navigation.RouteChoiceGate.accepted(verdict)) {
                // **ويُسجّل لماذا طُرح** — البند ٣.
                //
                // **فردٌّ يُطرح صامتاً لا يُفهم في الميدان** — ولا فرقَ
                // في الشاشة بين «لا بدائل» و«وصلت متأخّرة».
                Log.i(
                    "RahalGo/بدائل",
                    "طُرح ردٌّ: " + verdict.name +
                        " · تسلسل=" + request.seq + "/" + altSeq +
                        " · جيل=" + request.generation + "/" + now.generation +
                        " · وجهة=" + request.target.name + "/" + now.target.name,
                )
                return@launch
            }

            routeChoices = built
            // **وعمرُ الجلبة بساعةٍ لا ترجع** (`AB-06`).
            choicesAtMs = android.os.SystemClock.elapsedRealtime()
            choicesTarget = target
            choicePreview = null
            choiceStale = false
        }
    }

    /**
     * **جيلُ الملاحة الحاضر** — تكتبه الشاشةُ عند كلّ تبدّل.
     *
     * **ولا يُقرأ من `NavigationSession`** — هي في التركيب، **ونموذجُ
     * العرض لا يراها.**
     */
    var navGeneration: Long = 0L
        private set

    private var navTarget: com.rahalgo.navigation.RouteTarget? = null

    private fun choicesTargetNow(): com.rahalgo.navigation.RouteTarget =
        navTarget ?: choicesTarget ?: com.rahalgo.navigation.RouteTarget.PICKUP

    /**
     * **تُخبر الشاشةُ نموذجَ العرض بما تركّب ولماذا** — البند ٧.
     *
     * **والسببُ يُمسك هنا حيث يُعرف من ناداه** — **ولا يُعدَّل
     * `NavEngine`.**
     */
    fun onRouteInstalled(
        generation: Long,
        target: com.rahalgo.navigation.RouteTarget,
        reason: com.rahalgo.navigation.RouteInstallReason,
    ) {
        navGeneration = generation
        navTarget = target
        lastInstallReason = reason
    }

    /** **عمرُ الجلبة** — تقرؤه الشاشةُ لتبني السياق. */
    fun choicesAgeMs(): Long =
        if (choicesAtMs == 0L) {
            Long.MAX_VALUE
        } else {
            android.os.SystemClock.elapsedRealtime() - choicesAtMs
        }

    /**
     * **معاينةُ بديل** — البند ١١.
     *
     * **ولا `setRoute`** — تغييرٌ بصريٌّ محض.
     */
    fun previewRoute(routeId: String?) {
        choiceStale = false
        val c = routeChoices ?: return
        // **والموصى به يُلغي المعاينة** — فهو الفعّالُ أصلاً (البند ١٦).
        choicePreview = routeId?.takeIf { it != c.recommended.routeId }
    }

    fun cancelPreview() {
        choicePreview = null
        choiceStale = false
    }

    /**
     * **اعتمادُ المعايَن** — البندان ١٧ و١٨.
     *
     * **يُفحص هنا ثمّ يُوضع في `committedRoute`** — والشاشةُ تسلّمه.
     * **ولا تعكس الواجهةُ شيئاً قبل الفحص.**
     *
     * @return **صحيحٌ إن قُبل** — وإلّا فالمسارُ الحاليُّ لم يُمسّ.
     */
    fun confirmRoute(
        generation: Long,
        target: com.rahalgo.navigation.RouteTarget,
        originLat: Double,
        originLng: Double,
        progressM: Double,
        healthy: Boolean,
    ): Boolean {
        val c = routeChoices ?: return false
        val previewId = choicePreview ?: return false

        val ctx = com.rahalgo.navigation.RouteChoiceMachine.Context(
            generation = generation,
            target = target,
            originLat = originLat,
            originLng = originLng,
            progressM = progressM,
            ageMs = choicesAgeMs(),
            healthy = healthy,
        )
        val ui = com.rahalgo.navigation.RouteChoiceUi.Previewing(c, previewId)

        return when (val out = com.rahalgo.navigation.RouteChoiceMachine.commit(ui, ctx)) {
            is com.rahalgo.navigation.RouteChoiceMachine.Commit.Accept -> {
                committedRoute = out.option.route
                true
            }
            is com.rahalgo.navigation.RouteChoiceMachine.Commit.Reject -> {
                /**
                 * **والمرفوضُ يُزال ولا يُمسّ المسارُ الحاليّ**
                 * (البند ١٩): «ألغِ Preview · أزل Alternative
                 * المنتهية · لا تغيّر Current navigation».
                 */
                choicePreview = null
                choiceStale = true
                routeChoices = c.copy(
                    alternatives = c.alternatives.filter { it.routeId != previewId },
                )
                false
            }
        }
    }

    /**
     * **بعد أن تسلّمه الشاشةُ** — فلا يُسلَّم مرّتين.
     *
     * **ويُعلَن السببُ `USER_SELECTION`** (البند ٦) — **فالجيلُ الذي
     * سبّبه الاختيارُ لا يُطلق جلباً جديداً**، ولا تعود اللوحةُ فورَ
     * ما اختار السائق.
     */
    /**
     * ══════════════════════════════════════════════════════════════
     * **يسأل الخادمَ: أنا على المسار أم على غيره؟** — المرحلة ٨ب
     * ══════════════════════════════════════════════════════════════
     *
     * **ولا يُنادى في حلقة** (البند ٢٠ من التحليل): تناديه الشاشةُ
     * حين يُخرج المُحلِّلُ طلباً — **وذلك عند اشتباهٍ مستمرٍّ لا مع
     * كلّ قراءة.**
     *
     * **وسقوطُه صامت**: لا شبكةَ يعني `INSUFFICIENT_DATA`
     * (البند ١٩ من التنفيذ) — **ولا إعادةَ محاولةٍ ولا حلقة.**
     */
    fun askCorrelation(
        routeId: String,
        fixes: List<com.rahalgo.shared.model.CorrelationFix>,
        done: (com.rahalgo.navigation.RoadCorrelation) -> Unit,
    ) {
        val id = currentId() ?: return done(
            com.rahalgo.navigation.RoadCorrelation.INSUFFICIENT_DATA,
        )
        viewModelScope.launch {
            val verdict = try {
                backend.driver.roadCorrelation(id, routeId, fixes)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                null
            }
            done(
                when (verdict?.status) {
                    "ON_PLANNED_ROUTE" -> com.rahalgo.navigation.RoadCorrelation.ON_PLANNED_ROUTE
                    "PARALLEL_ROUTE" -> com.rahalgo.navigation.RoadCorrelation.PARALLEL_ROUTE
                    "AMBIGUOUS" -> com.rahalgo.navigation.RoadCorrelation.AMBIGUOUS
                    // **وحالةٌ لا نعرفها تُقرأ نقصاً لا حكماً.**
                    else -> com.rahalgo.navigation.RoadCorrelation.INSUFFICIENT_DATA
                },
            )
        }
    }

    fun onRouteCommitted() {
        committedRoute = null
        lastInstallReason = com.rahalgo.navigation.RouteInstallReason.USER_SELECTION
        clearChoices()
    }

    /**
     * **مسحٌ صريح** — البندان ٢٢ و٢٣.
     *
     * **عند تبدّل الوجهة، أو نجاح إعادة الحساب، أو نهاية الرحلة.**
     * **والمجموعةُ القديمةُ انتهت بنيويّاً** لأنّ الجيلَ زاد.
     */
    fun clearChoices() {
        routeChoices = null
        choicePreview = null
        choiceStale = false
        choicesAtMs = 0L
        choicesTarget = null
    }

    /** **يقرأ ما ينتظره في طلبه الحاليّ** — وفشلُه صامت. */
    private suspend fun loadChatBadge() {
        val id = currentId() ?: return
        runCatching { backend.chat.threads().threads }
            .onSuccess { rows -> chatUnread = rows.firstOrNull { it.orderId == id }?.unread ?: 0 }
    }

    /** **يعيد قراءة الحديث المفتوح** — بلا وميضِ تحميلٍ ولا فقدِ ما كُتب. */
    private fun reloadChat() {
        val id = currentId() ?: return
        viewModelScope.launch {
            runCatching { backend.chat.thread(id) }.onSuccess { th ->
                chat = ChatState(
                    messages = th.messages,
                    peerName = th.peerName,
                    open = th.open,
                    // **وخطأُ إرسالٍ قائمٌ لا تمحوه قراءةٌ حيّة** — يبقى حتّى يُرسَل غيرُه.
                    error = chat?.error.orEmpty(),
                    unsent = chat?.unsent.orEmpty(),
                )
                // **وما قُرئ لا يبقى في الشارة** — فتحُ الحديث يوسمه.
                chatUnread = 0
            }
        }
    }

    fun openChat() {
        val id = currentId() ?: return
        chat = ChatState(busy = true)
        viewModelScope.launch { loadChat(id) }
    }

    fun closeChat() {
        chat = null
    }

    fun sendMessage(body: String) {
        val id = currentId() ?: return
        if (body.isBlank()) return
        // **ومشغولٌ حتّى يردّ الخادم** — وإلّا فضغطتان سريعتان على رسالةٍ
        // جاهزةٍ تُرسلانها مرّتين: حارسُ الشاشة (`busy`) لم يكن يُرفع.
        if (chat?.busy == true) return
        chat = chat?.copy(busy = true, error = "", unsent = "")
        viewModelScope.launch {
            try {
                backend.chat.send(id, body)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                // **ولا يُبتلع** (٢٠٢٦-١٠-٠٢) — يُقال بنصّ الخادم («أسرعت» ·
                // «الحديثُ مغلق») ويعود النصُّ إلى الحقل.
                Log.w("RahalGo/chat", "تعذّر إرسال الرسالة", e)
                chat = (chat ?: ChatState()).copy(busy = false, error = describe(e), unsent = body)
                return@launch
            }
            loadChat(id)
        }
    }

    /** **صورةٌ في الحديث** (قرارُ المالك ٢٠٢٦-١١-١٢). */
    fun sendChatPhoto(jpeg: ByteArray) = sendChatAttachment { id -> backend.chat.sendPhoto(id, jpeg) }

    /** **رسالةٌ صوتيّة** — حتّى دقيقة. */
    fun sendChatVoice(m4a: ByteArray, durationMs: Long) =
        sendChatAttachment { id -> backend.chat.sendVoice(id, m4a, durationMs) }

    private fun sendChatAttachment(call: suspend (String) -> Unit) {
        val id = currentId() ?: return
        if (chat?.busy == true) return
        chat = chat?.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                call(id)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                Log.w("RahalGo/chat", "تعذّر إرسال المرفق", e)
                chat = (chat ?: ChatState()).copy(busy = false, error = describe(e))
                return@launch
            }
            loadChat(id)
        }
    }

    private suspend fun loadChat(id: String) {
        chatUnread = 0
        chat = try {
            val thread = backend.chat.thread(id)
            ChatState(
                messages = thread.messages,
                peerName = thread.peerName,
                open = thread.open,
            )
        } catch (e: Exception) {
            Log.w("RahalGo/chat", "تعذّرت قراءة الحديث", e)
            chat?.copy(busy = false) ?: ChatState(busy = false)
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **«لدي مشكلة» — وليس لكلّ حالٍ سببٌ يُختار**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢.)
    //
    // **والمحرّك يقبل أسبابَ تعذّرٍ عند بابين فقط**: عند المتجر وعند
    // باب الزبون — **وهو صواب**: «الزبون غائب» لا تُقال وأنت في الطريق.
    //
    // **وما بينهما ليس بلا مشاكل**: عطلٌ في الدرّاجة، أو إيقافٌ في
    // الطريق. **فيُفتح بابُ الطارئ** — تُنبَّه العمليات ويُقرأ موضعُه.
    var emergencyOpen by mutableStateOf(false)
        private set

    // **حالُ إرسالِ البلاغ** — **لا نجاحَ كاذب**: لا يُغلَق البابُ إلّا بعد
    // إقرارِ الخادم، وسقوطُه يُقال صراحةً وتُتاح الإعادة (`DRV-DEF-001`).
    var emergencyBusy by mutableStateOf(false)
        private set
    var emergencyError by mutableStateOf("")
        private set

    // **آخرُ محاولةٍ** — لتُعاد بالنقطةِ والسببِ نفسِهما بلا التباس.
    private var lastEmergencyPoint: LastPoint.Point? = null
    private var lastEmergencyNote: String = ""

    fun dismissEmergency() {
        // **ولا يُغلَق وهو يُرسِل** — إغلاقٌ أثناء الإرسال يُقرأ إلغاءً كاذبا.
        if (emergencyBusy) return
        emergencyOpen = false
        emergencyError = ""
    }

    // ══════════════════════════════════════════════════════════════════
    // **بلاغُ الطوارئ لا يُنتِج نجاحاً غامضاً** (`DRV-DEF-001`)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كان يُغلق البابَ ثمّ يبتلع الخطأ في `Log.w`** — فمن سقطت شبكتُه
    // ظنّ العملياتِ أُبلغت وهي لم تُبلَّغ، **وهي الحركةُ الوحيدةُ التي وُجد
    // الزرُّ لأجلها.** **والآن**: البابُ يبقى، والحالُ يُقرأ (يُرسِل…)، ونجاحٌ
    // لا يُعرَض إلّا بعد إقرارِ الخادم، وفشلٌ يُقال صراحةً مع زرِّ إعادة.
    // **والمحرّكُ يمنع التكرار** (`0158`: بلاغٌ مفتوحٌ واحدٌ لكلّ طلب)،
    // فالإعادةُ آمنةٌ لا تُنشئ بلاغاً ثانياً.
    fun emergency(point: LastPoint.Point?, note: String = "") {
        val id = currentId() ?: return
        lastEmergencyPoint = point
        lastEmergencyNote = note
        emergencyOpen = true
        emergencyBusy = true
        emergencyError = ""
        viewModelScope.launch {
            try {
                backend.driver.emergency(id, point?.lat, point?.lng, note)
            } catch (e: Exception) {
                // **لا نجاحَ كاذب** — البابُ يبقى، ويُقال إنّ العملياتِ لم تُبلَّغ.
                emergencyBusy = false
                emergencyError = describe(e)
                return@launch
            }
            // **نجاحٌ بعد إقرارِ الخادمِ لا قبله.**
            emergencyBusy = false
            emergencyOpen = false
            emergencyError = ""
            load()
        }
    }

    /** **إعادةُ المحاولةِ بالنقطةِ والسببِ نفسِهما** — والمحرّكُ يمنع التكرار. */
    fun retryEmergency() {
        emergency(lastEmergencyPoint, lastEmergencyNote)
    }

    // ══════════════════════════════════════════════════════════════════
    // **ومشكلةُ السائق فعلٌ يختلف بحسب موضعه من الرحلة**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢.)
    //
    //	قبل الاستلام  ←  يعود الطلبُ للطابور، ويأخذه سائقٌ ثانٍ في دقيقة
    //	بعد الاستلام  ←  البضاعةُ في يده، **فتُنبَّه العملياتُ ولا تُترك**
    //
    // **والسببُ يُكتب في الحالين**: «تعطّلت درّاجتي» تُقرأ في المكتب
    // ويُعرف بها لماذا تأخّر الطلب، **وإعادةٌ بلا سبب تُقرأ تردّدا.**
    fun reportProblem(reason: String, point: LastPoint.Point?) {
        val order = state.mine.firstOrNull { it.id == openId }
            ?: state.mine.firstOrNull()
            ?: return
        detail = detail.copy(failReasons = null)
        // **وقبل الاستلام تأتي أسبابُ التركِ من الخادم** (`kind = release`) فلا تمرّ من هنا؛
        // **وبعده «مشكلتي» طارئٌ** — الطلبُ معه والعملياتُ تُنبَّه بموضعه.
        emergency(point, reason)
    }

    private fun releaseWith(reason: String) {
        val id = currentId() ?: return
        detail = detail.copy(busy = true, error = "")
        val app = getApplication<android.app.Application>()
        // **والكلمةُ إلزاميّة** — نصُّ السبب نفسُه بالعربية.
        val note = app.getString(
            when (reason) {
                "bike_broken" -> com.rahalgo.driver.R.string.problem_bike
                "accident" -> com.rahalgo.driver.R.string.problem_crash
                else -> com.rahalgo.driver.R.string.problem_force
            },
        )
        viewModelScope.launch {
            try {
                backend.driver.release(id, reason, note)
                openId = null
            } catch (e: Exception) {
                detail = detail.copy(busy = false, error = describe(e))
                refresh()
                return@launch
            }
            detail = detail.copy(busy = false)
            reload()
        }
    }

    var agreeOpen by mutableStateOf(false)
        private set

    /**
     * **خطأُ التوثيق داخلَ نافذته** (قرارُ المالك ٢٠٢٦-١٠-٠٣ مساءً: حدّا الأجرة) — كانت النافذةُ
     * تُغلق قبل الردّ **فيُكتب الخطأُ خلفها** ويُعاد فتحُها فارغةَ الخطأ. **فتبقى مفتوحةً ويُقال فيها.**
     */
    var agreeError by mutableStateOf("")
        private set

    fun askAgree() {
        agreeError = ""
        agreeEdit = false
        agreeOpen = true
    }

    /**
     * **«تعديل السعر» بطلبه** (المالك ٢٠٢٦-١٠-٢٢: «السائق لازم يطلعله زر تعديل السعر») — بعد
     * التوثيق وقبل الاستلام: غلطةٌ في رقمٍ أو اتّفاقٌ جديدٌ مع الزبون، **ويُرسَل له ليؤكّده ثانيةً.**
     */
    var agreeEdit by mutableStateOf(false)
        private set

    fun askEdit() {
        agreeError = ""
        agreeEdit = true
        agreeOpen = true
    }

    fun dismissAgree() {
        agreeError = ""
        agreeOpen = false
        agreeEdit = false
    }

    /** **يوثّق ما اتُّفق عليه** — ثمّ يعيد قراءة الطلب بسعره الجديد. */
    fun agree(goods: Double, fee: Long, currency: String) {
        val id = currentId() ?: return
        agreeError = ""
        // **والخطوةُ من حال الطلب** (قرارُ المالك ٢٠٢٦-١٠-٠٣): الأجرةُ أوّلاً، ثمّ ثمنُ البضاعة.
        val order = state.mine.firstOrNull { it.id == id }
        // **وبعد رفض الزبون يُعدَّل السعر** (شُهد على الجهاز ٢٠٢٦-١٠-٢١: كان يُرسَل «goods» فيُهمَل
        // الرقمُ الجديد) — الأجرةُ وحدَها إن لم يُشترَ بعد، والاثنان معاً بعد الشراء.
        val rejected = order?.quoteRejectedAt != null && order.quoteConfirmedVersion != order.quoteVersion
        val step = when {
            order?.customFee == null -> "fee"
            rejected || agreeEdit -> if (order.customGoodsPending) "fee" else ""
            order.customGoodsPending -> "goods"
            else -> ""
        }
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                backend.driver.agree(id, goods, fee, step, currency)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                agreeError = describe(e)
                detail = detail.copy(busy = false)
                refresh()
                return@launch
            }
            agreeOpen = false
            agreeEdit = false
            detail = detail.copy(busy = false)
            reload()
        }
    }

    /** **نافذة «عدّل سعر البضاعة» بعد الاستلام** (قرار المالك ٢٠٢٦-١١-٠٦). */
    var priceEditOpen by mutableStateOf(false)
        private set
    var priceEditError by mutableStateOf("")
        private set

    fun askPriceEdit() {
        priceEditError = ""
        priceEditOpen = true
    }

    fun dismissPriceEdit() {
        priceEditError = ""
        priceEditOpen = false
    }

    /** **يطلب الثمن الجديد بسببه** — والنافذة بتضل مفتوحة إذا ردّ المحرّك بخطأ (السقف، معلّق…). */
    fun priceEdit(goods: Double, reason: String, currency: String) {
        val id = currentId() ?: return
        if (detail.busy) return
        priceEditError = ""
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                backend.driver.priceRequest(id, goods, reason, currency)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                priceEditError = describe(e)
                detail = detail.copy(busy = false)
                refresh()
                return@launch
            }
            priceEditOpen = false
            detail = detail.copy(busy = false)
            reload()
        }
    }

    /** **«طلب تعديل» بالطلب العادي** (قرار المالك ٢٠٢٦-١١-١٠) — والمكتب يوافق أو يرفض. */
    var editRequestOpen by mutableStateOf(false)
        private set
    var editRequestError by mutableStateOf("")
        private set
    /** **آخر طلب بعته على الطلب المفتوح** — ومعرّف الطلب اللي انقرا إله. */
    private var editRequest by mutableStateOf<com.rahalgo.shared.model.DriverEditRequest?>(null)
    private var editRequestOrder: String? = null

    /**
     * **مفتاح المحاولة لنفس المسودّة** — ردّ ضايع بيعيد بنفس المفتاح فما ينبعت الطلب مرّتين؛
     * ومسودّة جديدة مفتاح جديد.
     */
    private var editRequestKey: Pair<com.rahalgo.driver.trip.EditDraft, String>? = null

    fun askEditRequest() {
        editRequestError = ""
        editRequestOpen = true
    }

    fun dismissEditRequest() {
        editRequestError = ""
        editRequestOpen = false
    }

    fun sendEditRequest(draft: com.rahalgo.driver.trip.EditDraft) {
        val id = currentId() ?: return
        if (detail.busy) return
        editRequestError = ""
        val key = editRequestKey?.takeIf { it.first == draft }?.second
            ?: java.util.UUID.randomUUID().toString().also { editRequestKey = draft to it }
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                val got = backend.driver.editRequest(id, draft.toBody(), key)
                editRequest = got
                editRequestOrder = id
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                editRequestError = describe(e)
                detail = detail.copy(busy = false)
                return@launch
            }
            editRequestKey = null
            editRequestOpen = false
            detail = detail.copy(busy = false)
            reload()
        }
    }

    /**
     * **الكابتن يسحب طلب التعديل المعلّق** (قرار المالك ٢٠٢٦-١١-١٠) — بيفك منع التسليم. وبعدها
     * بيرجع يقرا الحالة (`withdrawn` ما بيبيّن شي).
     */
    fun withdrawEditRequest() {
        val id = currentId() ?: return
        val req = editRequest?.takeIf { editRequestOrder == id && it.status == "pending" } ?: return
        if (detail.busy) return
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                backend.driver.withdrawEditRequest(id, req.id)
                editRequest = null
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                detail = detail.copy(busy = false, error = describe(e))
                return@launch
            }
            detail = detail.copy(busy = false)
            reload()
        }
    }

    /** **«اطلب تعديل الأجرة» لطلب الواتساب** (قرار المالك ٢٠٢٦-١١-١٨) — والإدارة توافق أو ترفض. */
    var feeRequestOpen by mutableStateOf(false)
        private set
    var feeRequestError by mutableStateOf("")
        private set
    private var feeRequest by mutableStateOf<com.rahalgo.shared.model.DriverFeeRequest?>(null)
    private var feeRequestOrder: String? = null

    fun askFeeRequest() {
        feeRequestError = ""
        feeRequestOpen = true
    }

    fun dismissFeeRequest() {
        feeRequestError = ""
        feeRequestOpen = false
    }

    fun sendFeeRequest(fee: Long, reason: String) {
        val id = currentId() ?: return
        if (detail.busy) return
        feeRequestError = ""
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                feeRequest = backend.driver.feeRequest(id, fee, reason)
                feeRequestOrder = id
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                feeRequestError = describe(e)
                detail = detail.copy(busy = false)
                return@launch
            }
            feeRequestOpen = false
            detail = detail.copy(busy = false)
            reload()
        }
    }

    /**
     * **«صاروا طلبين» و«رجع طلب واحد»** (قرار المالك ٢٠٢٦-١٢-٠٦) — الأول بيروح للإدارة والأجرة ما بتزيد
     * لحتى توافق، والتاني بيسحب الطلب المنتظر أو بيرجّع الأجرة فوراً. والحالة بتوصل مع الطلب (`split`).
     */
    fun requestSplit() = splitCall { backend.driver.requestSplit(it) }

    fun undoSplit() = splitCall { backend.driver.undoSplit(it) }

    private fun splitCall(call: suspend (String) -> Unit) {
        val id = currentId() ?: return
        if (detail.busy) return
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                call(id)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                detail = detail.copy(busy = false, error = describe(e))
                return@launch
            }
            detail = detail.copy(busy = false)
            reload()
        }
    }

    /** **يقرأ آخر طلب أجرة للطلب المفتوح** — طلب الواتساب بين القبول والتسليم بس. */
    private suspend fun loadFeeRequest() {
        val id = currentId() ?: return
        val order = state.mine.firstOrNull { it.id == id } ?: return
        if (!com.rahalgo.driver.trip.canRequestFee(order)) {
            if (feeRequestOrder == id) feeRequest = null
            return
        }
        try {
            feeRequest = backend.driver.feeRequestStatus(id)
            feeRequestOrder = id
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (_: Exception) {
            // **قراءة فاشلة ما بتمسح الحالة المعروضة** — بتنعاد بالتحديث الجاي.
        }
    }

    /** **يقرأ آخر طلب تعديل للطلب المفتوح** — بالطلب العادي بين القبول والتسليم بس. */
    private suspend fun loadEditRequest() {
        val id = currentId() ?: return
        val order = state.mine.firstOrNull { it.id == id } ?: return
        if (!com.rahalgo.driver.trip.canRequestEdit(order)) {
            if (editRequestOrder == id) editRequest = null
            return
        }
        try {
            editRequest = backend.driver.editRequestStatus(id)
            editRequestOrder = id
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (_: Exception) {
            // **قراءة فاشلة ما بتمسح الحالة المعروضة** — بتنعاد بالتحديث الجاي.
        }
    }

    /**
     * **«إحضار»: يكتب ما دفعه بمكان الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٦) — ثمّ ينتظر موافقةَ المتجر،
     * **والخطأُ يُقال في البطاقة** كخطأ أيّ خطوة. **والمبلغُ بعملة الطلب وبالوحدة الكبرى**
     * (قرارُ المالك ٢٠٢٦-١٠-٢٠) — لا يُضرب بمئة: الخادمُ يحوّل.
     */
    fun fetchAmount(amount: Double, currency: String?) {
        val id = currentId() ?: return
        if (detail.busy) return
        detail = detail.copy(busy = true, error = "")
        viewModelScope.launch {
            try {
                backend.driver.fetchAmount(id, amount, currency)
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                detail = detail.copy(busy = false, error = describe(e))
                refresh()
                return@launch
            }
            detail = detail.copy(busy = false)
            reload()
        }
    }

    /**
     * **عروضٌ تركها وهو في رحلة** — فلا تعود لافتتُها.
     *
     * **وفي الذاكرة لا على القرص**: العرض يفوت خلال دقائق، **وقائمةٌ
     * تعيش بعد إقلاعٍ جديدٍ تخفي عرضاً جديدا.**
     */
    private val dismissedOffers = mutableSetOf<String>()

    /**
     * **أاستُعملت أولويّتُه في هذه الرحلة؟**
     *
     * **وتُستهلك بالرفض كما تُستهلك بالقبول** — (قرارُ المالك
     * ٢٠٢٦-٠٨-١٥): **عرضٌ واحدٌ لا خمسة.**
     *
     * **وتُصفَّر حين تبدأ رحلةٌ جديدة** — وهو ما يفعله `openTrip`.
     */
    private var offerSpent by mutableStateOf(false)

    /**
     * **«رفض» من بطاقة العرض في الطابور** (قرارُ المالك ٢٠٢٦-١١-١٠) — يُخفى فوراً
     * **ويُقال للخادم** (`/decline`) فينتقل الدورُ. **وسقوطُه صامت**: عرضٌ انقضى أو أخذه غيرُه.
     */
    fun declineOffer(id: String) {
        dismissedOffers += id
        state = state.copy(offers = state.offers.filter { it.id != id })
        viewModelScope.launch {
            runCatching { backend.driver.decline(id) }
                .onFailure { Log.i("RahalGo/offer", "رفضُ العرض لم يُقبل: " + it.message) }
        }
    }

    fun dismissOffer() {
        state.offers.firstOrNull { it.id !in dismissedOffers }?.let { offer ->
            dismissedOffers += offer.id
            // ══════════════════════════════════════════════════════════
            // **والتركُ يُقال للخادم** (٢٠٢٦-١٠-٠٢)
            // ══════════════════════════════════════════════════════════
            //
            // **كان إخفاءً محلّيّاً وحدَه** — فيبقى الطلبُ معروضاً عليه في دوره
            // خمساً وأربعين ثانيةً لا يراها، **والطلباتُ التاليةُ تُعرَض عليه
            // كذلك** وهو مشغولٌ لا يقرؤها. **والرفضُ ينقل الدورَ فوراً**، وفي
            // «للجميع» يُخفيه عنه. **وسقوطُه صامت**: عرضٌ انقضى أو أخذه غيرُه.
            viewModelScope.launch {
                runCatching { backend.driver.decline(offer.id) }
                    .onFailure { Log.i("RahalGo/offer", "رفضُ العرض لم يُقبل: " + it.message) }
            }
        }
        // **ورفضةٌ واحدةٌ تُنهي عرضَ الرحلة** — لا تنقله إلى التالي.
        offerSpent = true
        // **ولمسةٌ للحالة** — لتُعاد قراءة الشاشة.
        state = state.copy()
    }

    /** يعيد القراءة **ويحدّث الطلب المفتوح من القائمة نفسها.** */
    private fun reload() {
        viewModelScope.launch {
            try {
                val (offers, served) = reloadLists(feed)
                val mine = StepQueue.overlay(served, pending)
                state = state.copy(
                    offers = offers,
                    mine = mine,
                    loading = false,
                    error = "",
                )
                persistTrip()
                forgetNetworkError()
                val id = openId
                if (id != null) {
                    val found = mine.firstOrNull { it.id == id }
                    // **وطلب اختفى من القائمة يُغلق** — أُلغي من المكتب
                    // أو فُكّ إسناده، **ومن أبقى شاشته** جعله يضغط خطوة
                    // على طلب لم يعد له.
                    if (found == null) openId = null else detail = detail.copy(order = found)
                }
                trackDepartures(mine)
                forgetStaleNotice(mine)
                // **وساقٌ جديدةٌ تطلب طريقَها الآن** (فحصُ الملاحة ١.٥) — كان طريقُ المتجر
                // يُعاد تركيبُه بعد الاستلام حتّى تحديثٍ لاحق.
                if (legOf(mine) != routeLeg) refresh()
            } catch (e: Exception) {
                state = state.copy(error = describe(e))
            }
        }
    }

    /**
     * **رفض المحرّك ليس عطبا** — والشاشة تقول سببه كما قاله.
     *
     * (رموز `driver_handlers.go`: `order_taken` · `not_on_shift` ·
     * `cash_limit_reached` · `too_many_active_orders`.)
     */
    /** **الرمزُ بعربيّة** — من الخريطة المركزيّة (`data/ApiErrors.kt`). */
    private fun describe(e: Exception): String = apiError(getApplication(), e)
}

/** **حالاتُ الطلب التي لا ملاحةَ بعدها.** */
private val FINISHED = setOf("delivered", "failed", "cancelled", "returned", "closed")

/** **حالاتُ الساق الثانية** — بعد الاستلام يُوجَّه إلى الزبون. */
private val TO_CUSTOMER = setOf("picked_up", "on_the_way", "at_dropoff")

/**
 * **مفتاحُ ساق الطريق** — إن تبدّل طُلب الطريقُ من جديد، وإلّا بقي المحفوظ (`routeKeep`).
 */
internal fun routeLegOf(o: com.rahalgo.shared.model.DriverOrder, live: Pair<Double, Double>?): String {
    val id = o.id
    // **ومشوارُ الإرجاع ساقٌ ثالثة** — وجهتُه غيرُ باب الزبون، فيُطلب طريقُه من جديد.
    if (com.rahalgo.driver.trip.isReturnTrip(o)) return "$id:return"
    // **وطلبُ المحطّات: ساقٌ لكلّ محطّة** — فيتبدّل الطريقُ المحفوظ من أ إلى ب حين تُستلم أ.
    if (o.status !in TO_CUSTOMER) {
        val stop = com.rahalgo.driver.trip.currentStop(o)
        return if (stop != null) "$id:stop:" + stop.merchantId else "$id:merchant"
    }
    // **والزبونُ الآن ساقٌ غيرُ الدبّوس** (٢٠٢٦-١٠-١٦) — فإن تحوّلت الوجهةُ أو تحرّك
    // الزبونُ فوق `LIVE_REANCHOR_M` طُلب الطريقُ من جديد، **والخادمُ يحسبه إليه.**
    // **ونقطةُ الباب في المفتاح** (طلبُ المالك ٢٠٢٦-١١-٠٦) — موقعُ المستلِم يصل بالواتساب والسائقُ
    // في الطريق: **كانت الساقُ «customer» قبله وبعده** فيبقى الطريقُ المحفوظُ إلى النقطة القديمة
    // (والدبّوسُ في الجديدة). **وبلا نقطةٍ «nopoint»** — المكتوبُ موقعُ المتجر لا الباب.
    val a = live ?: return "$id:customer:" + if (o.dropoffKnown) "${o.lat},${o.lng}" else "nopoint"
    return "$id:customer:live:" + a.first + "," + a.second
}
